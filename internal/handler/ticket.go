package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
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
	Sequencia      int32                 `json:"sequencia"`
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

type TicketPracaLookupResponse struct {
	TicketID      uuid.UUID `json:"ticket_id"`
	LojaID        uuid.UUID `json:"loja_id"`
	TicketPracaID uuid.UUID `json:"ticket_praca_id"`
	PracaID       uuid.UUID `json:"praca_id"`
	PracaNome     string    `json:"praca_nome"`
	NumeroSenha   string    `json:"numero_senha"`
	TicketStatus  string    `json:"ticket_status"`
	Status        string    `json:"status"`
	ProntoEm      *string   `json:"pronto_em,omitempty"`
	ChamadoEm     *string   `json:"chamado_em,omitempty"`
	RechamadoEm   *string   `json:"rechamado_em,omitempty"`
	RetiradoEm    *string   `json:"retirado_em,omitempty"`
}

func generateSenha(maxSeq int) (string, error) {
	// A001 = 0, A999 = 998, B001 = 999, etc.
	letterIndex := maxSeq / 999
	number := (maxSeq % 999) + 1

	if letterIndex >= 26 {
		// 26 letras * 999 = 25.974 senhas por dia/loja. Em vez de repetir
		// senhas (o que violaria a unicidade), falha explicitamente.
		return "", fmt.Errorf("limite diário de senhas atingido (máximo %d)", 26*999)
	}

	letter := rune('A' + letterIndex)
	return string(letter) + fmt.Sprintf("%03d", number), nil
}

// senhaFromResult normaliza o retorno de GetNextSenhaNumber, que o sqlc
// expõe como interface{} por causa do COALESCE/MAX.
func senhaFromResult(maxSeqResult interface{}) int {
	switch val := maxSeqResult.(type) {
	case int64:
		return int(val)
	case int32:
		return int(val)
	case int:
		return val
	default:
		return 0
	}
}

func (h *Handler) generateNextSenha(ctx context.Context, lojaID uuid.UUID) (string, error) {
	maxSeqResult, err := h.querier.GetNextSenhaNumber(ctx, querier.GetNextSenhaNumberParams{
		LojaID:         lojaID,
		DataReferencia: h.today(),
	})
	if err != nil {
		return "", err
	}
	return generateSenha(senhaFromResult(maxSeqResult))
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
	if _, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, lojaID, "ticket.gerenciar"); err != nil {
		status := ticketReadAuthorizationStatus(err)
		if status == http.StatusForbidden {
			http.Error(w, "Forbidden: insufficient permissions", status)
		} else if status == http.StatusNotFound {
			http.Error(w, "Loja not found", status)
		} else {
			http.Error(w, "Internal server error", status)
		}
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
	if !loja.Ativo {
		http.Error(w, "Cannot create tickets for an inactive store", http.StatusConflict)
		return
	}

	var req CreateTicketRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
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

	// Limite defensivo: evita criar um ticket com centenas de praças.
	const maxPracasPerTicket = 20
	if len(req.PracaIDs) > maxPracasPerTicket {
		http.Error(w, fmt.Sprintf("At most %d praca_ids are allowed per ticket", maxPracasPerTicket), http.StatusBadRequest)
		return
	}

	// Create ticket and ticket_pracas within transaction when db is available
	if h.db != nil {
		queries, ok := h.querier.(*querier.Queries)
		if !ok {
			log.Error().Msg("Querier does not support transactions")
			http.Error(w, "Failed to create ticket", http.StatusInternalServerError)
			return
		}

		tx, err := h.db.Begin(r.Context())
		if err != nil {
			log.Error().Err(err).Msg("Failed to begin transaction")
			http.Error(w, "Failed to create ticket", http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(r.Context())

		today := h.today()

		// Serializa a geração de senha por loja+dia. Sem isso, duas
		// requisições concorrentes leem o mesmo MAX e colidem na unicidade.
		lockKey := lojaID.String() + ":" + today.Time.Format("2006-01-02")
		if _, err := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext($1)::bigint)`, lockKey); err != nil {
			log.Error().Err(err).Msg("Failed to acquire senha generation lock")
			http.Error(w, "Failed to create ticket", http.StatusInternalServerError)
			return
		}

		qtx := queries.WithTx(tx)

		// Get next sequence number using typed query
		maxSeq, err := qtx.GetNextSenhaNumberTyped(r.Context(), querier.GetNextSenhaNumberTypedParams{
			LojaID:         lojaID,
			DataReferencia: today,
		})
		if err != nil {
			log.Error().Err(err).Msg("Failed to generate senha")
			http.Error(w, "Failed to generate senha", http.StatusInternalServerError)
			return
		}

		// Generate senha from sequence number
		senha, err := generateSenha(int(maxSeq))
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}

		// Create ticket using sqlc query with sequencia
		ticket, err := qtx.CreateTicket(r.Context(), querier.CreateTicketParams{
			LojaID:         lojaID,
			NumeroSenha:    senha,
			DataReferencia: today,
			Sequencia:      maxSeq + 1,
		})
		if err != nil {
			log.Error().Err(err).Msg("Failed to create ticket")
			http.Error(w, "Failed to create ticket", http.StatusInternalServerError)
			return
		}
		ticketID := ticket.ID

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

		h.Metrics().TicketCreated()

		// Return full ticket with pracas
		h.writeTicketResponse(w, r, ticketID)
		return
	}

	// Fallback for tests without db connection
	senha, err := h.generateNextSenha(r.Context(), lojaID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate senha")
		http.Error(w, "Failed to generate senha", http.StatusInternalServerError)
		return
	}
	ticket, err := h.querier.CreateTicket(r.Context(), querier.CreateTicketParams{
		LojaID:         lojaID,
		NumeroSenha:    senha,
		DataReferencia: h.today(),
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

	h.Metrics().TicketCreated()

	// Return full ticket with pracas
	h.writeTicketResponse(w, r, ticket.ID)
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

	if _, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, lojaID, "ticket.gerenciar"); err != nil {
		status := ticketReadAuthorizationStatus(err)
		message := "Internal server error"
		if status == http.StatusForbidden {
			message = "Forbidden: insufficient permissions"
		} else if status == http.StatusNotFound {
			message = "Loja not found"
		}
		http.Error(w, message, status)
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

// LookupOpenTicketForPraca resolves today's open ticket number only when that
// ticket has an entry for the authorized plaza in the requested store.
func (h *Handler) LookupOpenTicketForPraca(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetClaims(r); !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	lojaID, err := uuid.Parse(chi.URLParam(r, "loja_id"))
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}
	numero, valid := normalizeTicketNumber(chi.URLParam(r, "numero_senha"))
	if !valid {
		http.Error(w, "Invalid numero_senha", http.StatusBadRequest)
		return
	}

	pracaID, err := uuid.Parse(chi.URLParam(r, "praca_id"))
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}

	today := h.today()
	row, err := h.querier.GetOpenTicketForPracaByNumero(r.Context(), querier.GetOpenTicketForPracaByNumeroParams{
		LojaID: lojaID, DataReferencia: today, NumeroSenha: numero, PracaID: pracaID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Open ticket not found for this plaza", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to look up open ticket for plaza")
		http.Error(w, "Failed to look up ticket", http.StatusInternalServerError)
		return
	}
	if row.LojaID != lojaID || row.PracaID != pracaID {
		http.Error(w, "Open ticket not found for this plaza", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(TicketPracaLookupResponse{
		TicketID: row.ID, LojaID: row.LojaID, TicketPracaID: row.TicketPracaID,
		PracaID: row.PracaID, PracaNome: row.PracaNome, NumeroSenha: row.NumeroSenha,
		TicketStatus: row.TicketStatus, Status: row.PracaStatus,
		ProntoEm: formatTimePtr(row.ProntoEm), ChamadoEm: formatTimePtr(row.ChamadoEm),
		RechamadoEm: formatTimePtr(row.RechamadoEm), RetiradoEm: formatTimePtr(row.RetiradoEm),
	}); err != nil {
		log.Error().Err(err).Msg("Failed to encode ticket plaza lookup")
	}
}

// CallTicketForPraca registers an order number at the active plaza and calls
// it on the public panel. Repeating the request for an already-called plaza is
// idempotent; the same order can be added at another plaza later in the day.
func (h *Handler) CallTicketForPraca(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	lojaID, err := uuid.Parse(chi.URLParam(r, "loja_id"))
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}
	pracaID, err := uuid.Parse(chi.URLParam(r, "praca_id"))
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}
	numero, valid := normalizeTicketNumber(chi.URLParam(r, "numero_senha"))
	if !valid {
		http.Error(w, "Invalid numero_senha", http.StatusBadRequest)
		return
	}
	if h.db == nil {
		log.Error().Msg("Database pool unavailable while calling ticket at plaza")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}

	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Plaza not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to load plaza while calling ticket")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}
	if praca.LojaID != lojaID {
		http.Error(w, "Plaza not found in this store", http.StatusNotFound)
		return
	}
	loja, err := h.querier.GetLoja(r.Context(), lojaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Store not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to load store while calling ticket")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}
	if loja.EmpresaID != claims.EmpresaID || !loja.Ativo || !praca.Ativa {
		http.Error(w, "Plaza not found", http.StatusNotFound)
		return
	}

	today := h.today()
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("Failed to begin transaction for plaza ticket call")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())

	// A coluna sequencia é NOT NULL desde a migration 000012. A geração precisa
	// acontecer dentro da transação e sob o mesmo lock por loja+dia usado em
	// CreateTicket, senão duas chamadas concorrentes colidem no índice único.
	lockKey := lojaID.String() + ":" + today.Time.Format("2006-01-02")
	if _, err := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext($1)::bigint)`, lockKey); err != nil {
		log.Error().Err(err).Msg("Failed to acquire senha generation lock for plaza call")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}

	var nextSequencia int32
	if err := tx.QueryRow(r.Context(), `
		SELECT COALESCE(MAX(sequencia), 0)::int + 1
		FROM tickets
		WHERE loja_id = $1 AND data_referencia = $2`, lojaID, today).Scan(&nextSequencia); err != nil {
		log.Error().Err(err).Msg("Failed to compute next sequencia for plaza call")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}

	var ticketID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO tickets (loja_id, numero_senha, data_referencia, status, sequencia)
		VALUES ($1, $2, $3, 'ABERTO', $4)
		ON CONFLICT (loja_id, data_referencia, numero_senha) DO NOTHING
		RETURNING id`, lojaID, numero, today, nextSequencia).Scan(&ticketID)
	if errors.Is(err, pgx.ErrNoRows) {
		var ticketStatus string
		err = tx.QueryRow(r.Context(), `
			SELECT id, status FROM tickets
			WHERE loja_id = $1 AND data_referencia = $2 AND numero_senha = $3
			FOR UPDATE`, lojaID, today, numero).Scan(&ticketID, &ticketStatus)
		if err != nil {
			log.Error().Err(err).Msg("Failed to lock existing ticket for plaza call")
			http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
			return
		}
		if ticketStatus == "CANCELADO" {
			http.Error(w, "Ticket is canceled", http.StatusConflict)
			return
		}
		if ticketStatus == "FINALIZADO" {
			if _, err := tx.Exec(r.Context(), `
				UPDATE tickets SET status = 'ABERTO', finalizado_em = NULL, atualizado_em = NOW()
				WHERE id = $1`, ticketID); err != nil {
				log.Error().Err(err).Msg("Failed to reopen ticket for another plaza")
				http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
				return
			}
		}
	} else if err != nil {
		log.Error().Err(err).Msg("Failed to create ticket for plaza call")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}

	var ticketPracaID uuid.UUID
	var plazaStatus string
	var prontoEm, chamadoEm, rechamadoEm, retiradoEm pgtype.Timestamptz
	err = tx.QueryRow(r.Context(), `
		SELECT id, status, pronto_em, chamado_em, rechamado_em, retirado_em
		FROM ticket_pracas WHERE ticket_id = $1 AND praca_id = $2 FOR UPDATE`, ticketID, pracaID).
		Scan(&ticketPracaID, &plazaStatus, &prontoEm, &chamadoEm, &rechamadoEm, &retiradoEm)
	calledNow := false
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(r.Context(), `
			INSERT INTO ticket_pracas (ticket_id, praca_id, status, pronto_em, chamado_em)
			VALUES ($1, $2, 'CHAMADO', NOW(), NOW())
			RETURNING id, status, pronto_em, chamado_em, rechamado_em, retirado_em`, ticketID, pracaID).
			Scan(&ticketPracaID, &plazaStatus, &prontoEm, &chamadoEm, &rechamadoEm, &retiradoEm)
		calledNow = true
	} else if err == nil {
		switch plazaStatus {
		case "RETIRADO":
			// Re-call a previously withdrawn ticket at the same plaza: re-open it.
			err = tx.QueryRow(r.Context(), `
				UPDATE ticket_pracas
				SET status = 'CHAMADO', chamado_em = NOW(), atualizado_em = NOW()
				WHERE id = $1
				RETURNING status, pronto_em, chamado_em, rechamado_em, retirado_em`, ticketPracaID).
				Scan(&plazaStatus, &prontoEm, &chamadoEm, &rechamadoEm, &retiradoEm)
			calledNow = err == nil
		case "CHAMADO":
			// An automatic retry after a lost response must not create a second call.
		default:
			err = tx.QueryRow(r.Context(), `
				UPDATE ticket_pracas
				SET status = 'CHAMADO', pronto_em = COALESCE(pronto_em, NOW()),
				    chamado_em = NOW(), atualizado_em = NOW()
				WHERE id = $1
				RETURNING status, pronto_em, chamado_em, rechamado_em, retirado_em`, ticketPracaID).
				Scan(&plazaStatus, &prontoEm, &chamadoEm, &rechamadoEm, &retiradoEm)
			calledNow = err == nil
		}
	}
	if err != nil {
		log.Error().Err(err).Msg("Failed to register ticket at plaza")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Error().Err(err).Msg("Failed to commit plaza ticket call")
		http.Error(w, "Failed to call ticket", http.StatusInternalServerError)
		return
	}
	if calledNow {
		h.eventHub.PublishEvent(lojaID, ticketID, ticketPracaID, pracaID, praca.Nome, numero,
			"CHAMADO", events.EventPracaChamada, timePtr(chamadoEm), nil)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(TicketPracaLookupResponse{
		TicketID: ticketID, LojaID: lojaID, TicketPracaID: ticketPracaID, PracaID: pracaID,
		PracaNome: praca.Nome, NumeroSenha: numero, TicketStatus: "ABERTO", Status: plazaStatus,
		ProntoEm: formatTimePtr(prontoEm), ChamadoEm: formatTimePtr(chamadoEm),
		RechamadoEm: formatTimePtr(rechamadoEm), RetiradoEm: formatTimePtr(retiradoEm),
	}); err != nil {
		log.Error().Err(err).Msg("Failed to encode plaza ticket call response")
	}
}

func isTicketNumber(value string) bool {
	if len(value) != 4 || value[0] < 'A' || value[0] > 'Z' {
		return false
	}
	for _, char := range value[1:] {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

// normalizeTicketNumber aceita o formato gerado (A001) e também comandas
// numéricas curtas usadas por algumas operações. O valor é sempre devolvido
// em maiúsculas para que lookup e chamada concordem.
func normalizeTicketNumber(raw string) (string, bool) {
	value := strings.ToUpper(strings.TrimSpace(raw))
	if value == "" || len(value) > 64 {
		return "", false
	}
	if isTicketNumber(value) {
		return value, true
	}
	if len(value) <= 6 {
		for _, char := range value {
			if char < '0' || char > '9' {
				return "", false
			}
		}
		return value, true
	}
	return "", false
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

	h.getTicketResponse(w, r, ticketID, claims.UsuarioID)
}

func ticketReadAuthorizationStatus(err error) int {
	switch {
	case errors.Is(err, auth.ErrSemPermissaoTicket), errors.Is(err, auth.ErrSemPermissaoPraca):
		return http.StatusForbidden
	case errors.Is(err, auth.ErrLojaNaoEncontrada), errors.Is(err, auth.ErrLojaForaEscopo):
		return http.StatusNotFound
	default:
		log.Error().Err(err).Msg("Failed to authorize ticket read")
		return http.StatusInternalServerError
	}
}

func (h *Handler) getTicketResponse(w http.ResponseWriter, r *http.Request, ticketID uuid.UUID, usuarioID uuid.UUID) {
	if err := h.authSvc.CheckTicketManagementPermission(r.Context(), usuarioID); err != nil {
		status := ticketReadAuthorizationStatus(err)
		if status == http.StatusForbidden {
			http.Error(w, "Forbidden: insufficient permissions", status)
		} else {
			http.Error(w, "Internal server error", status)
		}
		return
	}

	row, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Ticket not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to get ticket")
		http.Error(w, "Failed to get ticket", http.StatusInternalServerError)
		return
	}

	if _, err := h.authSvc.AuthorizeLojaRead(r.Context(), usuarioID, row.LojaID, "ticket.gerenciar"); err != nil {
		status := ticketReadAuthorizationStatus(err)
		message := "Internal server error"
		if status == http.StatusForbidden {
			message = "Forbidden: insufficient permissions"
		} else if status == http.StatusNotFound {
			message = "Ticket not found"
		}
		http.Error(w, message, status)
		return
	}
	h.writeTicketResponseFromRow(w, r, row)
}

// writeTicketResponse is for callers that already enforce their own authorization
// policy, such as create and per-plaza operation handlers.
func (h *Handler) writeTicketResponse(w http.ResponseWriter, r *http.Request, ticketID uuid.UUID) {
	row, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Ticket not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to get ticket for response")
		http.Error(w, "Failed to get ticket", http.StatusInternalServerError)
		return
	}
	h.writeTicketResponseFromRow(w, r, row)
}

func (h *Handler) GetTicketHistoryByPraca(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	pracaIDStr := chi.URLParam(r, "praca_id")
	pracaID, err := uuid.Parse(pracaIDStr)
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}

	// Get date range from query params (default to today)
	startDateStr := r.URL.Query().Get("start_date")
	endDateStr := r.URL.Query().Get("end_date")

	today := h.today()
	startDate := today
	endDate := today

	if startDateStr != "" {
		t, err := time.Parse("2006-01-02", startDateStr)
		if err != nil {
			http.Error(w, "start_date must be in YYYY-MM-DD format", http.StatusBadRequest)
			return
		}
		startDate = pgtype.Date{Time: t, Valid: true}
	}

	if endDateStr != "" {
		t, err := time.Parse("2006-01-02", endDateStr)
		if err != nil {
			http.Error(w, "end_date must be in YYYY-MM-DD format", http.StatusBadRequest)
			return
		}
		endDate = pgtype.Date{Time: t, Valid: true}
	}

	// Comparação por data (YYYY-MM-DD) para não depender do fuso do parse.
	if startDate.Time.Format("2006-01-02") > endDate.Time.Format("2006-01-02") {
		http.Error(w, "start_date must be before or equal to end_date", http.StatusBadRequest)
		return
	}

	// Verify access to praca
	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil {
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	// O loja_id do path precisa corresponder à loja real da praça.
	lojaID, err := uuid.Parse(chi.URLParam(r, "loja_id"))
	if err != nil || lojaID != praca.LojaID {
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	loja, err := h.querier.GetLoja(r.Context(), praca.LojaID)
	if err != nil || loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	history, err := h.querier.GetTicketHistoryByPraca(r.Context(), querier.GetTicketHistoryByPracaParams{
		PracaID:          pracaID,
		DataReferencia:   startDate,
		DataReferencia_2: endDate,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to get ticket history")
		http.Error(w, "Failed to get ticket history", http.StatusInternalServerError)
		return
	}

	type HistoryItem struct {
		TicketID       uuid.UUID `json:"ticket_id"`
		TicketPracaID  uuid.UUID `json:"ticket_praca_id"`
		PracaID        uuid.UUID `json:"praca_id"`
		Status         string    `json:"status"`
		NumeroSenha    string    `json:"numero_senha"`
		DataReferencia string    `json:"data_referencia"`
		TicketStatus   string    `json:"ticket_status"`
		ProntoEm       *string   `json:"pronto_em,omitempty"`
		ChamadoEm      *string   `json:"chamado_em,omitempty"`
		RechamadoEm    *string   `json:"rechamado_em,omitempty"`
		RetiradoEm     *string   `json:"retirado_em,omitempty"`
	}

	response := make([]HistoryItem, len(history))
	for i, h := range history {
		response[i] = HistoryItem{
			TicketID:       h.TicketID,
			TicketPracaID:  h.ID,
			PracaID:        h.PracaID,
			Status:         h.Status,
			NumeroSenha:    h.NumeroSenha,
			DataReferencia: h.DataReferencia.Time.Format("2006-01-02"),
			TicketStatus:   h.TicketStatus,
			ProntoEm:       formatTimePtr(h.ProntoEm),
			ChamadoEm:      formatTimePtr(h.ChamadoEm),
			RechamadoEm:    formatTimePtr(h.RechamadoEm),
			RetiradoEm:     formatTimePtr(h.RetiradoEm),
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *Handler) writeTicketResponseFromRow(w http.ResponseWriter, r *http.Request, row interface{}) {
	data := toTicketResponseData(row)
	ticketID := data.ID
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
			log.Error().Err(err).Str("praca_id", tp.PracaID.String()).Msg("Failed to get ticket praca")
			http.Error(w, "Failed to get ticket pracas", http.StatusInternalServerError)
			return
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
		ID:             data.ID,
		LojaID:         data.LojaID,
		NumeroSenha:    data.NumeroSenha,
		DataReferencia: data.DataReferencia.Time.Format("2006-01-02"),
		Status:         data.Status,
		Sequencia:      data.Sequencia,
		Pracas:         pracas,
		CriadoEm:       data.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm:   data.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
		FinalizadoEm:   formatTimePtr(data.FinalizadoEm),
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

	// Fast-fail de UX (não é proteção): a decisão de estado é tomada sob lock.
	ticket, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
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

	if ticket.Status != "ABERTO" {
		http.Error(w, "Ticket is not open", http.StatusConflict)
		return
	}

	var tp querier.TicketPraca
	var pracaNome string

	_, err = h.withTicketTx(r.Context(), ticketID, claims.EmpresaID, func(ctx context.Context, qtx ticketTxQuerier, locked querier.GetTicketForUpdateRow) (querier.GetTicketForUpdateRow, error) {
		if err := requireTicketAberto(locked); err != nil {
			return querier.GetTicketForUpdateRow{}, err
		}

		praca, err := h.validatePracaInTicketLoja(ctx, qtx, locked, pracaID)
		if err != nil {
			return querier.GetTicketForUpdateRow{}, err
		}

		updated, err := qtx.UpdateTicketPracaPronto(ctx, querier.UpdateTicketPracaProntoParams{
			TicketID: ticketID,
			PracaID:  pracaID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return querier.GetTicketForUpdateRow{}, newStateConflict("Ticket-praca not found or not in PENDENTE status")
			}
			return querier.GetTicketForUpdateRow{}, err
		}

		tp = updated
		pracaNome = praca.Nome
		return locked, nil
	})
	if err != nil {
		h.writeTicketError(w, err)
		return
	}

	// Publicação somente após commit.
	h.eventHub.PublishEvent(
		ticket.LojaID,
		ticketID,
		tp.ID,
		pracaID,
		pracaNome,
		ticket.NumeroSenha,
		"CHAMADO",
		events.EventPracaChamada,
		timePtr(tp.ChamadoEm),
		nil,
	)

	h.writeTicketResponse(w, r, ticketID)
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

	// Fast-fail de UX (não é proteção): a decisão de estado é tomada sob lock.
	ticket, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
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

	if ticket.Status != "ABERTO" {
		http.Error(w, "Ticket is not open", http.StatusConflict)
		return
	}

	var tp querier.TicketPraca
	var pracaNome string

	_, err = h.withTicketTx(r.Context(), ticketID, claims.EmpresaID, func(ctx context.Context, qtx ticketTxQuerier, locked querier.GetTicketForUpdateRow) (querier.GetTicketForUpdateRow, error) {
		if err := requireTicketAberto(locked); err != nil {
			return querier.GetTicketForUpdateRow{}, err
		}

		praca, err := h.validatePracaInTicketLoja(ctx, qtx, locked, pracaID)
		if err != nil {
			return querier.GetTicketForUpdateRow{}, err
		}

		updated, err := qtx.UpdateTicketPracaRechamar(ctx, querier.UpdateTicketPracaRechamarParams{
			TicketID: ticketID,
			PracaID:  pracaID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return querier.GetTicketForUpdateRow{}, newStateConflict("Ticket-praca not found or not in CHAMADO status")
			}
			return querier.GetTicketForUpdateRow{}, err
		}

		tp = updated
		pracaNome = praca.Nome
		return locked, nil
	})
	if err != nil {
		h.writeTicketError(w, err)
		return
	}

	// Publicação somente após commit.
	h.eventHub.PublishEvent(
		ticket.LojaID,
		ticketID,
		tp.ID,
		pracaID,
		pracaNome,
		ticket.NumeroSenha,
		"CHAMADO",
		events.EventPracaRechamada,
		timePtr(tp.ChamadoEm),
		timePtr(tp.RechamadoEm),
	)

	h.writeTicketResponse(w, r, ticketID)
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

	// Fast-fail de UX (não é proteção): a decisão de estado é tomada sob lock.
	ticket, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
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

	if ticket.Status != "ABERTO" {
		http.Error(w, "Ticket is not open", http.StatusConflict)
		return
	}

	var tp querier.TicketPraca
	var pracaNome string
	var finalized bool

	_, err = h.withTicketTx(r.Context(), ticketID, claims.EmpresaID, func(ctx context.Context, qtx ticketTxQuerier, locked querier.GetTicketForUpdateRow) (querier.GetTicketForUpdateRow, error) {
		if err := requireTicketAberto(locked); err != nil {
			return querier.GetTicketForUpdateRow{}, err
		}

		praca, err := h.validatePracaInTicketLoja(ctx, qtx, locked, pracaID)
		if err != nil {
			return querier.GetTicketForUpdateRow{}, err
		}

		updated, err := qtx.UpdateTicketPracaRetirar(ctx, querier.UpdateTicketPracaRetirarParams{
			TicketID: ticketID,
			PracaID:  pracaID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return querier.GetTicketForUpdateRow{}, newStateConflict("Ticket-praca not found or not in CHAMADO status")
			}
			return querier.GetTicketForUpdateRow{}, err
		}

		// Retirada e eventual finalização na mesma transação.
		allRetiradas, err := qtx.CheckAllPracasRetiradas(ctx, ticketID)
		if err != nil {
			return querier.GetTicketForUpdateRow{}, err
		}

		if allRetiradas {
			if _, err := qtx.FinalizeTicket(ctx, ticketID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return querier.GetTicketForUpdateRow{}, newStateConflict("Ticket is not open")
				}
				return querier.GetTicketForUpdateRow{}, err
			}
			finalized = true
		}

		tp = updated
		pracaNome = praca.Nome
		return locked, nil
	})
	if err != nil {
		h.writeTicketError(w, err)
		return
	}

	// Publicação somente após commit.
	h.eventHub.PublishEvent(
		ticket.LojaID,
		ticketID,
		tp.ID,
		pracaID,
		pracaNome,
		ticket.NumeroSenha,
		"RETIRADO",
		events.EventPracaRetirada,
		timePtr(tp.ChamadoEm),
		timePtr(tp.RechamadoEm),
	)

	if finalized {
		h.eventHub.PublishEvent(
			ticket.LojaID,
			ticketID,
			tp.ID,
			tp.PracaID,
			pracaNome,
			ticket.NumeroSenha,
			"FINALIZADO",
			events.EventTicketFinalizado,
			timePtr(tp.ChamadoEm),
			timePtr(tp.RechamadoEm),
		)
	}

	h.writeTicketResponse(w, r, ticketID)
}

func (h *Handler) CancelTicket(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Rejeita quem não tem nenhuma concessão administrativa de ticket antes de
	// resolver o ID, para não revelar a existência de tickets arbitrários.
	if err := h.authSvc.CheckTicketManagementPermission(r.Context(), claims.UsuarioID); err != nil {
		status := ticketReadAuthorizationStatus(err)
		if status == http.StatusForbidden {
			http.Error(w, "Forbidden: insufficient permissions", status)
		} else {
			http.Error(w, "Internal server error", status)
		}
		return
	}

	ticketIDStr := chi.URLParam(r, "ticket_id")
	ticketID, err := uuid.Parse(ticketIDStr)
	if err != nil {
		http.Error(w, "Invalid ticket_id", http.StatusBadRequest)
		return
	}

	// Fast-fail de UX (não é proteção): a decisão de estado é tomada sob lock.
	ticket, err := h.querier.GetTicket(r.Context(), ticketID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Ticket not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to get ticket")
		http.Error(w, "Failed to get ticket", http.StatusInternalServerError)
		return
	}

	// Autorização por escopo de loja: um gestor restrito à loja A não pode
	// cancelar tickets da loja B, mesmo dentro da mesma empresa.
	if _, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, ticket.LojaID, "ticket.gerenciar"); err != nil {
		status := ticketReadAuthorizationStatus(err)
		message := "Internal server error"
		if status == http.StatusForbidden {
			message = "Forbidden: insufficient permissions"
		} else if status == http.StatusNotFound {
			message = "Ticket not found"
		}
		http.Error(w, message, status)
		return
	}

	// Cannot cancel already FINALIZADO ticket
	if ticket.Status == "FINALIZADO" {
		http.Error(w, "Cannot cancel a finalized ticket", http.StatusConflict)
		return
	}

	var cancelled bool

	_, err = h.withTicketTx(r.Context(), ticketID, claims.EmpresaID, func(ctx context.Context, qtx ticketTxQuerier, locked querier.GetTicketForUpdateRow) (querier.GetTicketForUpdateRow, error) {
		switch locked.Status {
		case "ABERTO":
			_, err := qtx.CancelTicket(ctx, ticketID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return querier.GetTicketForUpdateRow{}, newStateConflict("Ticket is not open")
				}
				return querier.GetTicketForUpdateRow{}, err
			}
			cancelled = true
			return locked, nil

		case "CANCELADO":
			// Idempotente: sem escrita e sem evento.
			return locked, nil

		default:
			return querier.GetTicketForUpdateRow{}, newStateConflict("Cannot cancel a finalized ticket")
		}
	})
	if err != nil {
		h.writeTicketError(w, err)
		return
	}

	// Publicação somente após commit e somente em transição efetiva.
	if cancelled {
		h.eventHub.PublishEvent(
			ticket.LojaID,
			ticketID,
			uuid.Nil,
			uuid.Nil,
			"",
			ticket.NumeroSenha,
			"CANCELADO",
			events.EventTicketCancelado,
			nil,
			nil,
		)
		h.recordAuditFromRequest(r, "ticket.cancelar", "ticket", &ticketID, map[string]any{
			"numero_senha": ticket.NumeroSenha,
			"loja_id":      ticket.LojaID.String(),
		})
	}

	h.writeTicketResponse(w, r, ticketID)
}

// ticketResponseData holds the common fields needed for ticket response
type ticketResponseData struct {
	ID             uuid.UUID
	LojaID         uuid.UUID
	NumeroSenha    string
	DataReferencia pgtype.Date
	Status         string
	Sequencia      int32
	CriadoEm       time.Time
	AtualizadoEm   time.Time
	FinalizadoEm   pgtype.Timestamptz
}

// toTicketResponseData converts various ticket row types to ticketResponseData
func toTicketResponseData(t interface{}) ticketResponseData {
	switch v := t.(type) {
	case querier.Ticket:
		return ticketResponseData{
			ID:             v.ID,
			LojaID:         v.LojaID,
			NumeroSenha:    v.NumeroSenha,
			DataReferencia: v.DataReferencia,
			Status:         v.Status,
			Sequencia:      v.Sequencia,
			CriadoEm:       v.CriadoEm,
			AtualizadoEm:   v.AtualizadoEm,
			FinalizadoEm:   v.FinalizadoEm,
		}
	case querier.GetTicketRow:
		return ticketResponseData{
			ID:             v.ID,
			LojaID:         v.LojaID,
			NumeroSenha:    v.NumeroSenha,
			DataReferencia: v.DataReferencia,
			Status:         v.Status,
			Sequencia:      v.Sequencia,
			CriadoEm:       v.CriadoEm,
			AtualizadoEm:   v.AtualizadoEm,
			FinalizadoEm:   v.FinalizadoEm,
		}
	case querier.ListTicketsByLojaRow:
		return ticketResponseData{
			ID:             v.ID,
			LojaID:         v.LojaID,
			NumeroSenha:    v.NumeroSenha,
			DataReferencia: v.DataReferencia,
			Status:         v.Status,
			Sequencia:      v.Sequencia,
			CriadoEm:       v.CriadoEm,
			AtualizadoEm:   v.AtualizadoEm,
			FinalizadoEm:   v.FinalizadoEm,
		}
	case querier.GetTicketForUpdateRow:
		return ticketResponseData{
			ID:             v.ID,
			LojaID:         v.LojaID,
			NumeroSenha:    v.NumeroSenha,
			DataReferencia: v.DataReferencia,
			Status:         v.Status,
			Sequencia:      v.Sequencia,
			CriadoEm:       v.CriadoEm,
			AtualizadoEm:   v.AtualizadoEm,
			FinalizadoEm:   v.FinalizadoEm,
		}
	case querier.CreateTicketRow:
		return ticketResponseData{
			ID:             v.ID,
			LojaID:         v.LojaID,
			NumeroSenha:    v.NumeroSenha,
			DataReferencia: v.DataReferencia,
			Status:         v.Status,
			Sequencia:      v.Sequencia,
			CriadoEm:       v.CriadoEm,
			AtualizadoEm:   v.AtualizadoEm,
			FinalizadoEm:   v.FinalizadoEm,
		}
	case querier.CancelTicketRow:
		return ticketResponseData{
			ID:             v.ID,
			LojaID:         v.LojaID,
			NumeroSenha:    v.NumeroSenha,
			DataReferencia: v.DataReferencia,
			Status:         v.Status,
			Sequencia:      0, // CancelTicketRow doesn't have Sequencia
			CriadoEm:       v.CriadoEm,
			AtualizadoEm:   v.AtualizadoEm,
			FinalizadoEm:   v.FinalizadoEm,
		}
	case querier.FinalizeTicketRow:
		return ticketResponseData{
			ID:             v.ID,
			LojaID:         v.LojaID,
			NumeroSenha:    v.NumeroSenha,
			DataReferencia: v.DataReferencia,
			Status:         v.Status,
			Sequencia:      0, // FinalizeTicketRow doesn't have Sequencia
			CriadoEm:       v.CriadoEm,
			AtualizadoEm:   v.AtualizadoEm,
			FinalizadoEm:   v.FinalizadoEm,
		}
	case querier.GetTicketWithPracasRow:
		return ticketResponseData{
			ID:             v.ID,
			LojaID:         v.LojaID,
			NumeroSenha:    v.NumeroSenha,
			DataReferencia: v.DataReferencia,
			Status:         v.Status,
			Sequencia:      v.Sequencia,
			CriadoEm:       v.CriadoEm,
			AtualizadoEm:   v.AtualizadoEm,
			FinalizadoEm:   v.FinalizadoEm,
		}
	default:
		return ticketResponseData{}
	}
}

func (h *Handler) toTicketResponse(t interface{}, pracas []TicketPracaResponse) TicketResponse {
	data := toTicketResponseData(t)
	var finalizadoEm *string
	if data.FinalizadoEm.Valid {
		s := data.FinalizadoEm.Time.Format("2006-01-02T15:04:05Z07:00")
		finalizadoEm = &s
	}

	return TicketResponse{
		ID:             data.ID,
		LojaID:         data.LojaID,
		NumeroSenha:    data.NumeroSenha,
		DataReferencia: data.DataReferencia.Time.Format("2006-01-02"),
		Status:         data.Status,
		Sequencia:      data.Sequencia,
		Pracas:         pracas,
		CriadoEm:       data.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm:   data.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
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

// timePtr converte um timestamptz opcional em *time.Time, preservando nil
// quando o valor não é válido.
func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}
