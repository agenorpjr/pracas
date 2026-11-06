package handler

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog/log"
)

type CreatePracaRequest struct {
	Nome          string  `json:"nome"`
	Descricao     *string `json:"descricao,omitempty"`
	Cor           *string `json:"cor,omitempty"`
	OrdemExibicao int     `json:"ordem_exibicao,omitempty"`
	Ativa         *bool   `json:"ativa,omitempty"`
}

type UpdatePracaRequest struct {
	Nome          *string `json:"nome,omitempty"`
	Descricao     *string `json:"descricao,omitempty"`
	Cor           *string `json:"cor,omitempty"`
	OrdemExibicao *int    `json:"ordem_exibicao,omitempty"`
	Ativa         *bool   `json:"ativa,omitempty"`
}

type PracaResponse struct {
	ID            uuid.UUID `json:"id"`
	LojaID        uuid.UUID `json:"loja_id"`
	Nome          string    `json:"nome"`
	Descricao     *string   `json:"descricao,omitempty"`
	Cor           *string   `json:"cor,omitempty"`
	OrdemExibicao int       `json:"ordem_exibicao"`
	Ativa         bool      `json:"ativa"`
	CriadoEm      string    `json:"criado_em"`
	AtualizadoEm  string    `json:"atualizado_em"`
}

var hexColorRegex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func toPracaResponse(p querier.Praca) PracaResponse {
	var descricao, cor *string
	if p.Descricao.Valid {
		descricao = &p.Descricao.String
	}
	if p.Cor.Valid {
		cor = &p.Cor.String
	}
	return PracaResponse{
		ID:            p.ID,
		LojaID:        p.LojaID,
		Nome:          p.Nome,
		Descricao:     descricao,
		Cor:           cor,
		OrdemExibicao: int(p.OrdemExibicao),
		Ativa:         p.Ativa,
		CriadoEm:      p.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm:  p.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *Handler) CreatePraca(w http.ResponseWriter, r *http.Request) {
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

	var req CreatePracaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create praca request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validations
	if req.Nome == "" {
		http.Error(w, "Nome is required", http.StatusBadRequest)
		return
	}
	if len(req.Nome) > 100 {
		http.Error(w, "Nome must be at most 100 characters", http.StatusBadRequest)
		return
	}
	if req.OrdemExibicao < 0 {
		http.Error(w, "Ordem_exibicao must be >= 0", http.StatusBadRequest)
		return
	}
	if req.Cor != nil && *req.Cor != "" && !hexColorRegex.MatchString(*req.Cor) {
		http.Error(w, "Cor must be a valid hex color (e.g., #FF5733)", http.StatusBadRequest)
		return
	}

	ativa := true
	if req.Ativa != nil {
		ativa = *req.Ativa
	}

	// Check for duplicate nome in same loja
	existing, err := h.querier.GetPracaByLojaAndNome(r.Context(), querier.GetPracaByLojaAndNomeParams{
		LojaID: lojaID,
		Nome:   req.Nome,
	})
	if err == nil && existing.ID != uuid.Nil {
		http.Error(w, "Praca with this nome already exists in this loja", http.StatusConflict)
		return
	}

	var descricao, cor pgtype.Text
	if req.Descricao != nil {
		descricao = pgtype.Text{String: *req.Descricao, Valid: true}
	}
	if req.Cor != nil {
		cor = pgtype.Text{String: *req.Cor, Valid: true}
	}

	praca, err := h.querier.CreatePraca(r.Context(), querier.CreatePracaParams{
		LojaID:        lojaID,
		Nome:          req.Nome,
		Descricao:     descricao,
		Cor:           cor,
		OrdemExibicao: int32(req.OrdemExibicao),
		Ativa:         ativa,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create praca")
		http.Error(w, "Failed to create praca", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toPracaResponse(praca))
}

func (h *Handler) ListPracas(w http.ResponseWriter, r *http.Request) {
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

	pracas, err := h.querier.ListPracasByLoja(r.Context(), querier.ListPracasByLojaParams{
		LojaID: lojaID,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list pracas")
		http.Error(w, "Failed to list pracas", http.StatusInternalServerError)
		return
	}

	response := make([]PracaResponse, len(pracas))
	for i, p := range pracas {
		response[i] = toPracaResponse(p)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *Handler) GetPraca(w http.ResponseWriter, r *http.Request) {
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

	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil {
		log.Debug().Err(err).Str("praca_id", pracaIDStr).Msg("Praca not found")
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	// Verify praca belongs to user's empresa via loja
	loja, err := h.querier.GetLoja(r.Context(), praca.LojaID)
	if err != nil || loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toPracaResponse(praca))
}

func (h *Handler) UpdatePraca(w http.ResponseWriter, r *http.Request) {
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

	// Get existing praca
	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil {
		log.Debug().Err(err).Str("praca_id", pracaIDStr).Msg("Praca not found")
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	// Verify praca belongs to user's empresa via loja
	loja, err := h.querier.GetLoja(r.Context(), praca.LojaID)
	if err != nil || loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	var req UpdatePracaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid update praca request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validations
	if req.Nome != nil {
		if *req.Nome == "" {
			http.Error(w, "Nome cannot be empty", http.StatusBadRequest)
			return
		}
		if len(*req.Nome) > 100 {
			http.Error(w, "Nome must be at most 100 characters", http.StatusBadRequest)
			return
		}
	}
	if req.OrdemExibicao != nil && *req.OrdemExibicao < 0 {
		http.Error(w, "Ordem_exibicao must be >= 0", http.StatusBadRequest)
		return
	}
	if req.Cor != nil && *req.Cor != "" && !hexColorRegex.MatchString(*req.Cor) {
		http.Error(w, "Cor must be a valid hex color (e.g., #FF5733)", http.StatusBadRequest)
		return
	}

	// Check for duplicate nome in same loja (if nome is being changed)
	if req.Nome != nil && *req.Nome != praca.Nome {
		existing, err := h.querier.GetPracaByLojaAndNome(r.Context(), querier.GetPracaByLojaAndNomeParams{
			LojaID: praca.LojaID,
			Nome:   *req.Nome,
		})
		if err == nil && existing.ID != uuid.Nil {
			http.Error(w, "Praca with this nome already exists in this loja", http.StatusConflict)
			return
		}
	}

	// Build update params
	nome := praca.Nome
	if req.Nome != nil {
		nome = *req.Nome
	}

	var descricao pgtype.Text
	if req.Descricao != nil {
		descricao = pgtype.Text{String: *req.Descricao, Valid: true}
	} else if praca.Descricao.Valid {
		descricao = praca.Descricao
	}

	var cor pgtype.Text
	if req.Cor != nil {
		cor = pgtype.Text{String: *req.Cor, Valid: true}
	} else if praca.Cor.Valid {
		cor = praca.Cor
	}

	ordemExibicao := praca.OrdemExibicao
	if req.OrdemExibicao != nil {
		ordemExibicao = int32(*req.OrdemExibicao)
	}

	ativa := praca.Ativa
	if req.Ativa != nil {
		ativa = *req.Ativa
	}

	updatedPraca, err := h.querier.UpdatePraca(r.Context(), querier.UpdatePracaParams{
		ID:            pracaID,
		LojaID:        praca.LojaID,
		Nome:          nome,
		Descricao:     descricao,
		Cor:           cor,
		OrdemExibicao: ordemExibicao,
		Ativa:         ativa,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to update praca")
		http.Error(w, "Failed to update praca", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toPracaResponse(updatedPraca))
}

func (h *Handler) DeletePraca(w http.ResponseWriter, r *http.Request) {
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

	// Get existing praca
	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil {
		log.Debug().Err(err).Str("praca_id", pracaIDStr).Msg("Praca not found")
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	// Verify praca belongs to user's empresa via loja
	loja, err := h.querier.GetLoja(r.Context(), praca.LojaID)
	if err != nil || loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	// TODO: Check for future links (tickets, etc.) - skip for now as per requirements

	err = h.querier.DeletePraca(r.Context(), querier.DeletePracaParams{
		ID:     pracaID,
		LojaID: praca.LojaID,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to delete praca")
		http.Error(w, "Failed to delete praca", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
