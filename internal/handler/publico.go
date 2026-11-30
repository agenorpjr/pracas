package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/events"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
)

// errLojaNotFound distingue loja inexistente (404) de falha interna (500)
// no builder unificado do painel público.
var errLojaNotFound = errors.New("loja not found")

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

// PublicoPainelResponse representa o estado do painel público.
//
// Seq é o ponto de corte do snapshot: eventos com seq <= Seq já estão
// refletidos neste estado e devem ser descartados pelo cliente.
type PublicoPainelResponse struct {
	Seq    uint64                 `json:"seq"`
	Loja   PublicoLojaResponse    `json:"loja"`
	Pracas []PublicoPracaResponse `json:"pracas"`
}

// PublicoLojaResponse representa os dados da loja no painel público
type PublicoLojaResponse struct {
	ID   uuid.UUID `json:"id"`
	Nome string    `json:"nome"`
}

// buildPainelSnapshot é o único builder do estado do painel público, usado
// tanto pelo REST quanto pelo evento SSE "initial". Qualquer falha ao
// carregar uma praça aborta o snapshot: nunca servimos estado parcial
// silenciosamente.
func (h *Handler) buildPainelSnapshot(ctx context.Context, lojaID uuid.UUID) (PublicoPainelResponse, error) {
	loja, err := h.querier.GetLoja(ctx, lojaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return PublicoPainelResponse{}, errLojaNotFound
		}
		return PublicoPainelResponse{}, err
	}

	pracas, err := h.querier.ListPracasByLoja(ctx, querier.ListPracasByLojaParams{
		LojaID: lojaID,
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		return PublicoPainelResponse{}, err
	}

	response := PublicoPainelResponse{
		Loja: PublicoLojaResponse{
			ID:   loja.ID,
			Nome: loja.Nome,
		},
		Pracas: make([]PublicoPracaResponse, 0, len(pracas)),
	}

	for _, praca := range pracas {
		if !praca.Ativa {
			continue
		}

		tickets, err := h.getChamadosByPraca(ctx, praca.ID)
		if err != nil {
			return PublicoPainelResponse{}, fmt.Errorf("praca %s: %w", praca.ID, err)
		}

		response.Pracas = append(response.Pracas, PublicoPracaResponse{
			ID:            praca.ID,
			Nome:          praca.Nome,
			Cor:           praca.Cor.String,
			OrdemExibicao: praca.OrdemExibicao,
			Tickets:       tickets,
		})
	}

	return response, nil
}

// GetPublicoPainel retorna o estado inicial do painel público
func (h *Handler) GetPublicoPainel(w http.ResponseWriter, r *http.Request) {
	lojaIDStr := chi.URLParam(r, "loja_id")
	lojaID, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	snapshot, err := h.buildPainelSnapshot(r.Context(), lojaID)
	if err != nil {
		if errors.Is(err, errLojaNotFound) {
			log.Debug().Err(err).Str("loja_id", lojaIDStr).Msg("Loja not found")
			http.Error(w, "Loja not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Str("loja_id", lojaIDStr).Msg("Failed to build public panel snapshot")
		http.Error(w, "Failed to build panel", http.StatusInternalServerError)
		return
	}

	snapshot.Seq = h.eventHub.CurrentSeq(lojaID)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(snapshot); err != nil {
		log.Error().Err(err).Msg("Failed to encode public panel snapshot")
	}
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

// StreamPublicoPainel faz streaming SSE do painel público.
//
// Ordem crítica: AddClient -> CurrentSeq -> buildPainelSnapshot. Assim, todo
// evento publicado durante a construção do snapshot tem seq <= snapshotSeq e
// já está refletido no snapshot; o cliente descarta esses eventos e aplica
// apenas os de seq > snapshotSeq.
func (h *Handler) StreamPublicoPainel(w http.ResponseWriter, r *http.Request) {
	claims, hasClaims := auth.GetClaims(r)
	lojaIDStr := chi.URLParam(r, "loja_id")
	lojaID, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	// Verify loja exists
	if _, err := h.querier.GetLoja(r.Context(), lojaID); err != nil {
		log.Debug().Err(err).Str("loja_id", lojaIDStr).Msg("Loja not found")
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}

	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	// CORS is handled by the global CORS middleware; do not set wildcard here.

	if _, ok := w.(http.Flusher); !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	rc := http.NewResponseController(w)
	// SSE é uma resposta longa: remove o deadline de escrita aplicado pelo
	// http.Server (WriteTimeout global permanece inalterado para os demais
	// endpoints). Sem isso, o stream é cortado no WriteTimeout.
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		log.Debug().Err(err).Msg("ResponseController does not support SetWriteDeadline")
	}

	// Add client to SSE hub
	client := h.sseHub.AddClient(lojaID)
	h.Metrics().SSEClientConnected(lojaID.String())
	defer func() {
		h.sseHub.RemoveClient(client)
		h.Metrics().SSEClientDisconnected(lojaID.String())
	}()

	// Ponto de corte do snapshot: capturado após assinar e antes das leituras.
	snapshotSeq := h.eventHub.CurrentSeq(lojaID)

	snapshot, err := h.buildPainelSnapshot(r.Context(), lojaID)
	if err != nil {
		// Sem snapshot não há convergência: encerra o stream para o
		// EventSource reconectar em vez de continuar com estado obsoleto.
		log.Error().Err(err).Str("loja_id", lojaID.String()).Msg("Failed to build initial state")
		return
	}
	snapshot.Seq = snapshotSeq

	eventData, err := events.InitialStateEvent(snapshotSeq, snapshot)
	if err != nil {
		log.Error().Err(err).Msg("Failed to encode initial state")
		return
	}
	if _, err := w.Write([]byte(eventData)); err != nil {
		log.Debug().Err(err).Msg("Failed to write initial state")
		return
	}
	if err := rc.Flush(); err != nil {
		log.Debug().Err(err).Msg("Failed to flush initial state")
		return
	}

	// Heartbeat ticker. Também é o intervalo de revalidação da sessão: cada
	// tick revalida expiração do JWT e acesso ao painel (4 queries). 60s reduz
	// a carga no banco em 4x mantendo a garantia de que uma sessão revogada
	// encerra o stream em até 60s.
	heartbeatTicker := time.NewTicker(60 * time.Second)
	defer heartbeatTicker.Stop()

	// Client disconnect detection
	clientGone := r.Context().Done()

	for {
		select {
		case event := <-client.Channel:
			// O hub nunca fecha o canal; o nil check é defensivo.
			if event == nil {
				return
			}
			client.Touch()
			eventData, err := events.EventToSSE(event)
			if err != nil {
				log.Error().Err(err).Msg("Failed to encode event")
				continue
			}
			if _, err := w.Write([]byte(eventData)); err != nil {
				log.Debug().Err(err).Msg("Failed to write event")
				return
			}
			h.Metrics().SSEEventDelivered()
			if err := rc.Flush(); err != nil {
				log.Debug().Err(err).Msg("Failed to flush event")
				return
			}

		case <-heartbeatTicker.C:
			if hasClaims {
				if claims.ExpiresAt != nil && !time.Now().Before(claims.ExpiresAt.Time) {
					return
				}
				if _, err := h.authSvc.AuthorizePainelRead(r.Context(), claims.UsuarioID, lojaID); err != nil {
					log.Debug().Err(err).Str("loja_id", lojaID.String()).Msg("Panel access changed during SSE session")
					return
				}
			}
			// Heartbeat também conta como atividade: sem isso, painéis ociosos
			// seriam removidos pelo cleanupRoutine.
			client.Touch()
			if _, err := w.Write([]byte(events.HeartbeatEvent())); err != nil {
				log.Debug().Err(err).Msg("Failed to write heartbeat")
				return
			}
			if err := rc.Flush(); err != nil {
				log.Debug().Err(err).Msg("Failed to flush heartbeat")
				return
			}

		case <-client.Done:
			// Cliente removido pelo cleanupRoutine.
			return

		case <-clientGone:
			return
		}
	}
}
