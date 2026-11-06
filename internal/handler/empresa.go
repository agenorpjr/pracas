package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"chamada-pracas/internal/querier"

	"github.com/rs/zerolog/log"
)

type CreateEmpresaRequest struct {
	Nome string `json:"nome"`
	Cnpj string `json:"cnpj"`
}

func toEmpresaResponse(e querier.Empresa) EmpresaResponse {
	return EmpresaResponse{
		ID:           e.ID,
		Nome:         e.Nome,
		Cnpj:         e.Cnpj,
		Ativo:        e.Ativo,
		CriadoEm:     e.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm: e.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *Handler) CreateEmpresa(w http.ResponseWriter, r *http.Request) {
	var req CreateEmpresaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create empresa request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Nome == "" || req.Cnpj == "" {
		http.Error(w, "Nome and cnpj are required", http.StatusBadRequest)
		return
	}

	empresa, err := h.querier.CreateEmpresa(r.Context(), querier.CreateEmpresaParams{
		Nome: req.Nome,
		Cnpj: req.Cnpj,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create empresa")
		http.Error(w, "Failed to create empresa", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toEmpresaResponse(empresa))
}

func (h *Handler) ListEmpresas(w http.ResponseWriter, r *http.Request) {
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

	empresas, err := h.querier.ListEmpresas(r.Context(), querier.ListEmpresasParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list empresas")
		http.Error(w, "Failed to list empresas", http.StatusInternalServerError)
		return
	}

	response := make([]EmpresaResponse, len(empresas))
	for i, e := range empresas {
		response[i] = toEmpresaResponse(e)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
