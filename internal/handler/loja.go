package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/rs/zerolog/log"
)

type CreateLojaRequest struct {
	Nome   string `json:"nome"`
	Codigo string `json:"codigo"`
}

func toLojaResponse(l querier.Loja) LojaResponse {
	return LojaResponse{
		ID:           l.ID,
		EmpresaID:    l.EmpresaID,
		Nome:         l.Nome,
		Codigo:       l.Codigo,
		Ativo:        l.Ativo,
		CriadoEm:     l.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm: l.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *Handler) CreateLoja(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req CreateLojaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create loja request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Nome == "" || req.Codigo == "" {
		http.Error(w, "Nome and codigo are required", http.StatusBadRequest)
		return
	}

	loja, err := h.querier.CreateLoja(r.Context(), querier.CreateLojaParams{
		EmpresaID: claims.EmpresaID,
		Nome:      req.Nome,
		Codigo:    req.Codigo,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create loja")
		http.Error(w, "Failed to create loja", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toLojaResponse(loja))
}

func (h *Handler) ListLojas(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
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

	lojas, err := h.querier.ListLojas(r.Context(), querier.ListLojasParams{
		EmpresaID: claims.EmpresaID,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list lojas")
		http.Error(w, "Failed to list lojas", http.StatusInternalServerError)
		return
	}

	response := make([]LojaResponse, len(lojas))
	for i, l := range lojas {
		response[i] = toLojaResponse(l)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
