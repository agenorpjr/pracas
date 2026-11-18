package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"chamada-pracas/internal/events"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

// PublicoPracaResponse representa uma praça no painel público
type PublicoPracaResponse struct {
	ID            uuid.UUID                    `json:"id"`
	Nome          string                       `json:"nome"`
	Cor           string                       `json:"cor"`
	OrdemExibicao int32                        `json:"ordem_exibicao"`
	Tickets       []PublicoTicketPracaResponse `json:"tickets"`
}

// PublicoTicketPracaResponse representa um ticket-praca no painel público
type PublicoTicketPracaResponse struct {
	TicketID      uuid.UUID `json:"ticket_id"`
	TicketPracaID uuid.UUID `json:"ticket_praca_id"`
	NumeroSenha   string    `json:"numero_senha"`
	Status        string    `json:"status"`
	ChamadoEm     *string   `json:"chamado_em,omitempty"`
	RechamadoEm   *string   `json:"rechamado_em,omitempty"`
}

// PublicoPainelResponse representa o estado inicial do painel público
type PublicoPainelResponse struct {
	Loja   PublicoLojaResponse    `json:"loja"`
	Pracas []PublicoPracaResponse `json:"pracas"`
}

// PublicoLojaResponse representa os dados da loja no painel público
type PublicoLojaResponse struct {
	ID   uuid.UUID `json:"id"`
	Nome string    `json:"nome"`
}

// GetPublicoPainel retorna o estado inicial do painel público
func (h *Handler) GetPublicoPainel(w http.ResponseWriter, r *http.Request) {
	lojaIDStr := chi.URLParam(r, "loja_id")
	lojaID, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	// Get loja
	loja, err := h.querier.GetLoja(r.Context(), lojaID)
	if err != nil {
		log.Debug().Err(err).Str("loja_id", lojaIDStr).Msg("Loja not found")
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}

	// Get active pracas ordered by ordem_exibicao
	pracas, err := h.querier.ListPracasByLoja(r.Context(), querier.ListPracasByLojaParams{
		LojaID: lojaID,
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list pracas")
		http.Error(w, "Failed to list pracas", http.StatusInternalServerError)
		return
	}

	// Filter only active pracas
	activePracas := make([]querier.Praca, 0)
	for _, p := range pracas {
		if p.Ativa {
			activePracas = append(activePracas, p)
		}
	}

	// Build response
	response := PublicoPainelResponse{
		Loja: PublicoLojaResponse{
			ID:   loja.ID,
			Nome: loja.Nome,
		},
		Pracas: make([]PublicoPracaResponse, 0, len(activePracas)),
	}

	// For each praca, get tickets with status CHAMADO
	for _, praca := range activePracas {
		pracaResp := PublicoPracaResponse{
			ID:            praca.ID,
			Nome:          praca.Nome,
			Cor:           praca.Cor.String,
			OrdemExibicao: praca.OrdemExibicao,
			Tickets:       make([]PublicoTicketPracaResponse, 0),
		}

		// Get tickets for this praca with status CHAMADO
		// We need to query ticket_pracas with status CHAMADO for this praca
		tickets, err := h.getChamadosByPraca(r.Context(), praca.ID)
		if err != nil {
			log.Error().Err(err).Str("praca_id", praca.ID.String()).Msg("Failed to get chamados for praca")
			continue
		}

		pracaResp.Tickets = tickets
		response.Pracas = append(response.Pracas, pracaResp)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// getChamadosByPraca busca tickets com status CHAMADO para uma praça
func (h *Handler) getChamadosByPraca(ctx context.Context, pracaID uuid.UUID) ([]PublicoTicketPracaResponse, error) {
	// Query ticket_pracas with status CHAMADO for this praca
	rows, err := h.querier.GetChamadosByPraca(ctx, pracaID)
	if err != nil {
		return nil, err
	}

	result := make([]PublicoTicketPracaResponse, 0, len(rows))
	for _, row := range rows {
		var chamadoEm, rechamadoEm *string
		if row.ChamadoEm.Valid {
			s := row.ChamadoEm.Time.Format("2006-01-02T15:04:05Z07:00")
			chamadoEm = &s
		}
		if row.RechamadoEm.Valid {
			s := row.RechamadoEm.Time.Format("2006-01-02T15:04:05Z07:00")
			rechamadoEm = &s
		}

		result = append(result, PublicoTicketPracaResponse{
			TicketID:      row.TicketID,
			TicketPracaID: row.ID,
			NumeroSenha:   row.NumeroSenha,
			Status:        row.Status,
			ChamadoEm:     chamadoEm,
			RechamadoEm:   rechamadoEm,
		})
	}

	return result, nil
}

// StreamPublicoPainel faz streaming SSE do painel público
func (h *Handler) StreamPublicoPainel(w http.ResponseWriter, r *http.Request) {
	lojaIDStr := chi.URLParam(r, "loja_id")
	lojaID, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	// Verify loja exists
	_, err = h.querier.GetLoja(r.Context(), lojaID)
	if err != nil {
		log.Debug().Err(err).Str("loja_id", lojaIDStr).Msg("Loja not found")
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}

	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	// CORS is handled by the global CORS middleware; do not set wildcard here.

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	// Add client to SSE hub
	client := h.sseHub.AddClient(lojaID)
	defer h.sseHub.RemoveClient(client)

	// Send initial state
	initialState, err := h.buildInitialState(r.Context(), lojaID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to build initial state")
	} else {
		eventData, err := events.InitialStateEvent(initialState)
		if err != nil {
			log.Error().Err(err).Msg("Failed to encode initial state")
		} else {
			w.Write([]byte(eventData))
			flusher.Flush()
		}
	}

	// Heartbeat ticker
	heartbeatTicker := time.NewTicker(15 * time.Second)
	defer heartbeatTicker.Stop()

	// Client disconnect detection
	ctx := r.Context()
	clientGone := ctx.Done()

	for {
		select {
		case event := <-client.Channel:
			// Canal fechado por Unsubscribe: encerra o stream em vez de girar.
			if event == nil {
				return
			}
			client.LastEvent = time.Now()
			eventData, err := events.EventToSSE(event)
			if err != nil {
				log.Error().Err(err).Msg("Failed to encode event")
				continue
			}
			w.Write([]byte(eventData))
			flusher.Flush()

		case <-heartbeatTicker.C:
			// Heartbeat também conta como atividade: sem isso, painéis ociosos
			// seriam removidos pelo cleanupRoutine após 2 minutos.
			client.LastEvent = time.Now()
			w.Write([]byte(events.HeartbeatEvent()))
			flusher.Flush()

		case <-client.Done:
			// Cliente removido pelo cleanupRoutine.
			return

		case <-clientGone:
			return
		}
	}
}

// buildInitialState constrói o estado inicial para o SSE
func (h *Handler) buildInitialState(ctx context.Context, lojaID uuid.UUID) (interface{}, error) {
	loja, err := h.querier.GetLoja(ctx, lojaID)
	if err != nil {
		return nil, err
	}

	pracas, err := h.querier.ListPracasByLoja(ctx, querier.ListPracasByLojaParams{
		LojaID: lojaID,
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		return nil, err
	}

	type initialPraca struct {
		ID            uuid.UUID                    `json:"id"`
		Nome          string                       `json:"nome"`
		Cor           string                       `json:"cor"`
		OrdemExibicao int32                        `json:"ordem_exibicao"`
		Tickets       []PublicoTicketPracaResponse `json:"tickets"`
	}

	type initialState struct {
		Loja   PublicoLojaResponse `json:"loja"`
		Pracas []initialPraca      `json:"pracas"`
	}

	state := initialState{
		Loja: PublicoLojaResponse{
			ID:   loja.ID,
			Nome: loja.Nome,
		},
		Pracas: make([]initialPraca, 0),
	}

	for _, praca := range pracas {
		if !praca.Ativa {
			continue
		}

		tickets, err := h.getChamadosByPraca(ctx, praca.ID)
		if err != nil {
			log.Error().Err(err).Str("praca_id", praca.ID.String()).Msg("Failed to get chamados for praca")
			continue
		}

		state.Pracas = append(state.Pracas, initialPraca{
			ID:            praca.ID,
			Nome:          praca.Nome,
			Cor:           praca.Cor.String,
			OrdemExibicao: praca.OrdemExibicao,
			Tickets:       tickets,
		})
	}

	return state, nil
}
