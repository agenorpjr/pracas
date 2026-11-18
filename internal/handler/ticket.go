package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/events"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog/log"
)

type CreateTicketRequest struct {
	PracaIDs []uuid.UUID `json:"praca_ids"`
}

type TicketPracaResponse struct {
	ID           uuid.UUID `json:"id"`
	PracaID      uuid.UUID `json:"praca_id"`
	PracaNome    string    `json:"praca_nome"`
	Status       string    `json:"status"`
	ProntoEm     *string   `json:"pronto_em,omitempty"`
	ChamadoEm    *string   `json:"chamado_em,omitempty"`
	RechamadoEm  *string   `json:"rechamado_em,omitempty"`
	RetiradoEm   *string   `json:"retirado_em,omitempty"`
	CriadoEm     string    `json:"criado_em"`
	AtualizadoEm string    `json:"atualizado_em"`
}

type TicketResponse struct {
	ID             uuid.UUID             `json:"id"`
	LojaID         uuid.UUID             `json:"loja_id"`
	NumeroSenha    string                `json:"numero_senha"`
	DataReferencia string                `json:"data_referencia"`
	Status         string                `json:"status"`
	Pracas         []TicketPracaResponse `json:"pracas"`
	CriadoEm       string                `json:"criado_em"`
	AtualizadoEm   string                `json:"atualizado_em"`
	FinalizadoEm   *string               `json:"finalizado_em,omitempty"`
}

type ListTicketsResponse struct {
	Tickets []TicketResponse `json:"tickets"`
	Total   int              `json:"total"`
	Limit   int              `json:"limit"`
	Offset  int              `json:"offset"`
}

func generateSenha(maxSeq int) string {
	// A001 = 0, A999 = 998, B001 = 999, etc.
	letterIndex := maxSeq / 999
	number := (maxSeq % 999) + 1

	if letterIndex >= 26 {
		// If we exceed Z, wrap around (shouldn't happen in practice with 999*26 = 25974 tickets/day)
		letterIndex = letterIndex % 26
	}

	letter := rune('A' + letterIndex)
	return string(letter) + fmt.Sprintf("%03d", number)
}

func (h *Handler) generateNextSenha(ctx context.Context, lojaID uuid.UUID) (string, error) {
	// Get max sequence number for today
	today := pgtype.Date{Time: time.Now().UTC().Truncate(24 * time.Hour), Valid: true}
	maxSeqResult, err := h.querier.GetNextSenhaNumber(ctx, querier.GetNextSenhaNumberParams{
		LojaID:         lojaID,
		DataReferencia: today,
	})
	if err != nil {
		return "", err
	}

	maxSeq := 0
	if maxSeqResult != nil {
		if val, ok := maxSeqResult.(int64); ok {
			maxSeq = int(val)
		} else if val, ok := maxSeqResult.(int32); ok {
			maxSeq = int(val)
		}
	}

	senha := generateSenha(maxSeq)

	return senha, nil
}

func (h *Handler) CreateTicket(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	lojaIDStr := chi.URLParam(r, "loja_id")
	lojaID, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	// Verify loja belongs to user's empresa
	loja, err := h.querier.GetLoja(r.Context(), lojaID)
	if err != nil {
		log.Debug().Err(err).Str("loja_id", lojaIDStr).Msg("Loja not found")
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}
	if loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}

	var req CreateTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create ticket request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if len(req.PracaIDs) == 0 {
		http.Error(w, "At least one praca_id is required", http.StatusBadRequest)
		return
	}

	// Validate all pracas belong to the same loja and are active
	pracas, err := h.querier.GetPracasByIds(r.Context(), querier.GetPracasByIdsParams{
		Column1: req.PracaIDs,
		LojaID:  lojaID,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to get pracas")
		http.Error(w, "Failed to validate pracas", http.StatusInternalServerError)
		return
	}

	// Check if all requested pracas were found and are active
	foundPracaIDs := make(map[uuid.UUID]bool)
	for _, p := range pracas {
		foundPracaIDs[p.ID] = true
	}

	for _, pid := range req.PracaIDs {
		if !foundPracaIDs[pid] {
			http.Error(w, "One or more pracas not found or inactive in this loja", http.StatusBadRequest)
			return
		}
	}

	// Generate next senha
	senha, err := h.generateNextSenha(r.Context(), lojaID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate senha")
		http.Error(w, "Failed to generate senha", http.StatusInternalServerError)
		return
	}

	// Create ticket and ticket_pracas within transaction when db is available
	if h.db != nil {
		tx, err := h.db.Begin(r.Context())
		if err != nil {
			log.Error().Err(err).Msg("Failed to begin transaction")
			http.Error(w, "Failed to create ticket", http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(r.Context())

		// Create ticket within transaction
		today := pgtype.Date{Time: time.Now().UTC().Truncate(24 * time.Hour), Valid: true}
		var ticketID uuid.UUID
		err = tx.QueryRow(r.Context(),
			`INSERT INTO tickets (loja_id, numero_senha, data_referencia, status)
			 VALUES ($1, $2, $3, 'ABERTO')
			 RETURNING id`,
			lojaID, senha, today,
		).Scan(&ticketID)
		if err != nil {
			log.Error().Err(err).Msg("Failed to create ticket")
			http.Error(w, "Failed to create ticket", http.StatusInternalServerError)
			return
		}

		// Create ticket_pracas for each praca within transaction
		for _, pracaID := range req.PracaIDs {
			_, err := tx.Exec(r.Context(),
				`INSERT INTO ticket_pracas (ticket_id, praca_id, status)
				 VALUES ($1, $2, 'PENDENTE')`,
				ticketID, pracaID,
			)
			if err != nil {
				log.Error().Err(err).Str("praca_id", pracaID.String()).Msg("Failed to create ticket_praca")
				http.Error(w, "Failed to create ticket pracas", http.StatusInternalServerError)
				return
			}
		}

		// Commit transaction
		if err := tx.Commit(r.Context()); err != nil {
			log.Error().Err(err).Msg("Failed to commit transaction")
			http.Error(w, "Failed to create ticket", http.StatusInternalServerError)
			return
		}

		// Return full ticket with pracas
		h.getTicketResponse(w, r, ticketID, claims.EmpresaID)
		return
	}

	// Fallback for tests without db connection
	today := pgtype.Date{Time: time.Now().UTC().Truncate(24 * time.Hour), Valid: true}
	ticket, err := h.querier.CreateTicket(r.Context(), querier.CreateTicketParams{
		LojaID:         lojaID,
		NumeroSenha:    senha,
		DataReferencia: today,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create ticket")
		http.Error(w, "Failed to create ticket", http.StatusInternalServerError)
		return
	}

	// Create ticket_pracas for each praca
	for _, pracaID := range req.PracaIDs {
		_, err := h.querier.CreateTicketPraca(r.Context(), querier.CreateTicketPracaParams{
			TicketID: ticket.ID,
			PracaID:  pracaID,
		})
		if err != nil {
			log.Error().Err(err).Str("praca_id", pracaID.String()).Msg("Failed to create ticket_praca")
			http.Error(w, "Failed to create ticket pracas", http.StatusInternalServerError)
			return
		}
	}

	// Return full ticket with pracas
	h.getTicketResponse(w, r, ticket.ID, claims.EmpresaID)
}

func (h *Handler) ListTickets(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	lojaIDStr := chi.URLParam(r, "loja_id")
	lojaID, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	// Verify loja belongs to user's empresa
	loja, err := h.querier.GetLoja(r.Context(), lojaID)
	if err != nil {
		log.Debug().Err(err).Str("loja_id", lojaIDStr).Msg("Loja not found")
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}
	if loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}

	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")

	limit := int32(50)
	offset := int32(0)

	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 100 {
			limit = int32(l)
		}
	}
	if offsetStr != "" {
		if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
			offset = int32(o)
		}
	}

	tickets, err := h.querier.ListTicketsByLoja(r.Context(), querier.ListTicketsByLojaParams{
		LojaID: lojaID,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list tickets")
		http.Error(w, "Failed to list tickets", http.StatusInternalServerError)
		return
	}

	// Total considera todos os tickets da loja, sem limit/offset.
	total, err := h.querier.CountTicketsByLoja(r.Context(), lojaID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to count tickets")
		http.Error(w, "Failed to list tickets", http.StatusInternalServerError)
		return
	}

	// Busca as praças de todos os tickets da página em uma única consulta.
	pracasByTicket := make(map[uuid.UUID][]TicketPracaResponse)
	if len(tickets) > 0 {
		ticketIDs := make([]uuid.UUID, len(tickets))
		for i, t := range tickets {
			ticketIDs[i] = t.ID
		}

		ticketPracas, err := h.querier.ListTicketPracasByTicketIDs(r.Context(), ticketIDs)
		if err != nil {
			log.Error().Err(err).Msg("Failed to list ticket pracas")
			http.Error(w, "Failed to list tickets", http.StatusInternalServerError)
			return
		}

		for _, tp := range ticketPracas {
			pracasByTicket[tp.TicketID] = append(pracasByTicket[tp.TicketID], TicketPracaResponse{
				ID:           tp.ID,
				PracaID:      tp.PracaID,
				PracaNome:    tp.PracaNome,
				Status:       tp.Status,
				ProntoEm:     formatTimePtr(tp.ProntoEm),
				ChamadoEm:    formatTimePtr(tp.ChamadoEm),
				RechamadoEm:  formatTimePtr(tp.RechamadoEm),
				RetiradoEm:   formatTimePtr(tp.RetiradoEm),
				CriadoEm:     tp.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
				AtualizadoEm: tp.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
			})
		}
	}

	response := make([]TicketResponse, len(tickets))
	for i, t := range tickets {
		pracas := pracasByTicket[t.ID]
		if pracas == nil {
			pracas = []TicketPracaResponse{}
		}
		response[i] = h.toTicketResponse(t, pracas)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ListTicketsResponse{
		Tickets: response,
		Total:   int(total),
		Limit:   int(limit),
		Offset:  int(offset),
	})
}

func (h *Handler) GetTicket(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	ticketIDStr := chi.URLParam(r, "ticket_id")
	ticketID, err := uuid.Parse(ticketIDStr)
	if err != nil {
		http.Error(w, "Invalid ticket_id", http.StatusBadRequest)
		return
	}

	h.getTicketResponse(w, r, ticketID, claims.EmpresaID)
}

func (h *Handler) getTicketResponse(w http.ResponseWriter, r *http.Request, ticketID uuid.UUID, empresaID uuid.UUID) {
	row, err := h.querier.GetTicketWithPracas(r.Context(), ticketID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Ticket not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to get ticket")
		http.Error(w, "Failed to get ticket", http.StatusInternalServerError)
		return
	}

	// Verify ticket belongs to user's empresa via loja
	loja, err := h.querier.GetLoja(r.Context(), row.LojaID)
	if err != nil || loja.EmpresaID != empresaID {
		http.Error(w, "Ticket not found", http.StatusNotFound)
		return
	}

	// Build pracas response
	pracas := []TicketPracaResponse{}
	ticketPracas, err := h.querier.ListTicketPracasByTicket(r.Context(), ticketID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to list ticket pracas")
		http.Error(w, "Failed to get ticket pracas", http.StatusInternalServerError)
		return
	}

	for _, tp := range ticketPracas {
		// Get praca details
		praca, err := h.querier.GetPraca(r.Context(), tp.PracaID)
		if err != nil {
			log.Error().Err(err).Str("praca_id", tp.PracaID.String()).Msg("Failed to get praca")
			continue
		}

		pracas = append(pracas, TicketPracaResponse{
			ID:           tp.ID,
			PracaID:      tp.PracaID,
			PracaNome:    praca.Nome,
			Status:       tp.Status,
			ProntoEm:     formatTimePtr(tp.ProntoEm),
			ChamadoEm:    formatTimePtr(tp.ChamadoEm),
			RechamadoEm:  formatTimePtr(tp.RechamadoEm),
			RetiradoEm:   formatTimePtr(tp.RetiradoEm),
			CriadoEm:     tp.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
			AtualizadoEm: tp.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
		})
	}

	response := TicketResponse{
		ID:             row.ID,
		LojaID:         row.LojaID,
		NumeroSenha:    row.NumeroSenha,
		DataReferencia: row.DataReferencia.Time.Format("2006-01-02"),
		Status:         row.Status,
		Pracas:         pracas,
		CriadoEm:       row.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm:   row.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
		FinalizadoEm:   formatTimePtr(row.FinalizadoEm),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *Handler) TicketPronto(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	ticketIDStr := chi.URLParam(r, "ticket_id")
	ticketID, err := uuid.Parse(ticketIDStr)
	if err != nil {
		http.Error(w, "Invalid ticket_id", http.StatusBadRequest)
		return
	}

	pracaIDStr := chi.URLParam(r, "praca_id")
	pracaID, err := uuid.Parse(pracaIDStr)
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}

	// Verify ticket belongs to user's empresa
	ticket, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Ticket not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to get ticket")
		http.Error(w, "Failed to get ticket", http.StatusInternalServerError)
		return
	}

	loja, err := h.querier.GetLoja(r.Context(), ticket.LojaID)
	if err != nil || loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Ticket not found", http.StatusNotFound)
		return
	}

	// Verify praca belongs to same loja
	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil || praca.LojaID != ticket.LojaID {
		http.Error(w, "Praca not found in this ticket's loja", http.StatusNotFound)
		return
	}

	// Update ticket_praca to CHAMADO (pronto + chamado imediato)
	tp, err := h.querier.UpdateTicketPracaPronto(r.Context(), querier.UpdateTicketPracaProntoParams{
		TicketID: ticketID,
		PracaID:  pracaID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || err == pgx.ErrNoRows {
			http.Error(w, "Ticket-praca not found or not in PENDENTE status", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to update ticket praca to chamado")
		http.Error(w, "Failed to update ticket praca", http.StatusInternalServerError)
		return
	}

	// Emit event with timestamps from the updated ticket_praca
	h.eventHub.PublishEvent(
		ticket.LojaID,
		ticketID,
		tp.ID,
		pracaID,
		praca.Nome,
		ticket.NumeroSenha,
		"CHAMADO",
		events.EventPracaChamada,
		&tp.ChamadoEm.Time,
		nil,
	)

	h.getTicketResponse(w, r, ticketID, claims.EmpresaID)
}

func (h *Handler) TicketRechamar(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	ticketIDStr := chi.URLParam(r, "ticket_id")
	ticketID, err := uuid.Parse(ticketIDStr)
	if err != nil {
		http.Error(w, "Invalid ticket_id", http.StatusBadRequest)
		return
	}

	pracaIDStr := chi.URLParam(r, "praca_id")
	pracaID, err := uuid.Parse(pracaIDStr)
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}

	// Verify ticket belongs to user's empresa
	ticket, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Ticket not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to get ticket")
		http.Error(w, "Failed to get ticket", http.StatusInternalServerError)
		return
	}

	loja, err := h.querier.GetLoja(r.Context(), ticket.LojaID)
	if err != nil || loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Ticket not found", http.StatusNotFound)
		return
	}

	// Verify praca belongs to same loja
	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil || praca.LojaID != ticket.LojaID {
		http.Error(w, "Praca not found in this ticket's loja", http.StatusNotFound)
		return
	}

	// Update ticket_praca to CHAMADO (rechamada)
	tp, err := h.querier.UpdateTicketPracaRechamar(r.Context(), querier.UpdateTicketPracaRechamarParams{
		TicketID: ticketID,
		PracaID:  pracaID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || err == pgx.ErrNoRows {
			http.Error(w, "Ticket-praca not found or not in CHAMADO status", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to update ticket praca to rechamar")
		http.Error(w, "Failed to update ticket praca", http.StatusInternalServerError)
		return
	}

	// Emit event with timestamps from the updated ticket_praca
	h.eventHub.PublishEvent(
		ticket.LojaID,
		ticketID,
		tp.ID,
		pracaID,
		praca.Nome,
		ticket.NumeroSenha,
		"CHAMADO",
		events.EventPracaRechamada,
		&tp.ChamadoEm.Time,
		&tp.RechamadoEm.Time,
	)

	h.getTicketResponse(w, r, ticketID, claims.EmpresaID)
}

func (h *Handler) TicketRetirar(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	ticketIDStr := chi.URLParam(r, "ticket_id")
	ticketID, err := uuid.Parse(ticketIDStr)
	if err != nil {
		http.Error(w, "Invalid ticket_id", http.StatusBadRequest)
		return
	}

	pracaIDStr := chi.URLParam(r, "praca_id")
	pracaID, err := uuid.Parse(pracaIDStr)
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}

	// Verify ticket belongs to user's empresa
	ticket, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Ticket not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to get ticket")
		http.Error(w, "Failed to get ticket", http.StatusInternalServerError)
		return
	}

	loja, err := h.querier.GetLoja(r.Context(), ticket.LojaID)
	if err != nil || loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Ticket not found", http.StatusNotFound)
		return
	}

	// Verify praca belongs to same loja
	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil || praca.LojaID != ticket.LojaID {
		http.Error(w, "Praca not found in this ticket's loja", http.StatusNotFound)
		return
	}

	// Update ticket_praca to RETIRADO
	tp, err := h.querier.UpdateTicketPracaRetirar(r.Context(), querier.UpdateTicketPracaRetirarParams{
		TicketID: ticketID,
		PracaID:  pracaID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || err == pgx.ErrNoRows {
			http.Error(w, "Ticket-praca not found or not in CHAMADO status", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to update ticket praca to retirar")
		http.Error(w, "Failed to update ticket praca", http.StatusInternalServerError)
		return
	}

	// Emit PRACA_RETIRADA event
	h.eventHub.PublishEvent(
		ticket.LojaID,
		ticketID,
		tp.ID,
		pracaID,
		praca.Nome,
		ticket.NumeroSenha,
		"RETIRADO",
		events.EventPracaRetirada,
		&tp.ChamadoEm.Time,
		&tp.RechamadoEm.Time,
	)

	// Check if all pracas are RETIRADO
	allRetiradas, err := h.querier.CheckAllPracasRetiradas(r.Context(), ticketID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to check all pracas retiradas")
		http.Error(w, "Failed to check ticket status", http.StatusInternalServerError)
		return
	}

	if allRetiradas {
		// Update ticket to FINALIZADO
		_, err = h.querier.UpdateTicketStatus(r.Context(), querier.UpdateTicketStatusParams{
			ID:     ticketID,
			Status: "FINALIZADO",
		})
		if err != nil {
			log.Error().Err(err).Msg("Failed to finalize ticket")
			http.Error(w, "Failed to finalize ticket", http.StatusInternalServerError)
			return
		}

		// Emit TICKET_FINALIZADO event with the praca just retired
		var chamadoEm *time.Time
		var rechamadoEm *time.Time
		if tp.ChamadoEm.Valid {
			chamadoEm = &tp.ChamadoEm.Time
		}
		if tp.RechamadoEm.Valid {
			rechamadoEm = &tp.RechamadoEm.Time
		}

		h.eventHub.PublishEvent(
			ticket.LojaID,
			ticketID,
			tp.ID,
			tp.PracaID,
			praca.Nome,
			ticket.NumeroSenha,
			"FINALIZADO",
			events.EventTicketFinalizado,
			chamadoEm,
			rechamadoEm,
		)
	}

	h.getTicketResponse(w, r, ticketID, claims.EmpresaID)
}

func (h *Handler) CancelTicket(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Check permission ticket.gerenciar
	if !claims.HasPermissao("ticket.gerenciar") {
		http.Error(w, "Forbidden: insufficient permissions", http.StatusForbidden)
		return
	}

	ticketIDStr := chi.URLParam(r, "ticket_id")
	ticketID, err := uuid.Parse(ticketIDStr)
	if err != nil {
		http.Error(w, "Invalid ticket_id", http.StatusBadRequest)
		return
	}

	// Verify ticket belongs to user's empresa
	ticket, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Ticket not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to get ticket")
		http.Error(w, "Failed to get ticket", http.StatusInternalServerError)
		return
	}

	loja, err := h.querier.GetLoja(r.Context(), ticket.LojaID)
	if err != nil || loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Ticket not found", http.StatusNotFound)
		return
	}

	// Cannot cancel already FINALIZADO ticket
	if ticket.Status == "FINALIZADO" {
		http.Error(w, "Cannot cancel a finalized ticket", http.StatusConflict)
		return
	}

	// Update ticket to CANCELADO
	_, err = h.querier.UpdateTicketStatus(r.Context(), querier.UpdateTicketStatusParams{
		ID:     ticketID,
		Status: "CANCELADO",
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to cancel ticket")
		http.Error(w, "Failed to cancel ticket", http.StatusInternalServerError)
		return
	}

	h.getTicketResponse(w, r, ticketID, claims.EmpresaID)
}

func (h *Handler) toTicketResponse(t querier.Ticket, pracas []TicketPracaResponse) TicketResponse {
	var finalizadoEm *string
	if t.FinalizadoEm.Valid {
		s := t.FinalizadoEm.Time.Format("2006-01-02T15:04:05Z07:00")
		finalizadoEm = &s
	}

	return TicketResponse{
		ID:             t.ID,
		LojaID:         t.LojaID,
		NumeroSenha:    t.NumeroSenha,
		DataReferencia: t.DataReferencia.Time.Format("2006-01-02"),
		Status:         t.Status,
		Pracas:         pracas,
		CriadoEm:       t.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm:   t.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
		FinalizadoEm:   finalizadoEm,
	}
}

func formatTimePtr(t pgtype.Timestamptz) *string {
	if t.Valid {
		s := t.Time.Format("2006-01-02T15:04:05Z07:00")
		return &s
	}
	return nil
}
