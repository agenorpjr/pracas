package handler

import (
	_ "embed"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

//go:embed static/painel.html
var painelHTML string

// PublicoPainelPage serve a página HTML do painel público
func (h *Handler) PublicoPainelPage(w http.ResponseWriter, r *http.Request) {
	lojaIDStr := chi.URLParam(r, "loja_id")
	_, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	// Verify loja exists
	_, err = h.querier.GetLoja(r.Context(), uuid.MustParse(lojaIDStr))
	if err != nil {
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(painelHTML))
}

// RegisterPublicoRoutes registra as rotas públicas
func (h *Handler) RegisterPublicoRoutes(r chi.Router) {
	r.Get("/publico/painel/{loja_id}", h.PublicoPainelPage)
	r.Get("/api/v1/publico/painel/{loja_id}", h.GetPublicoPainel)
	r.Get("/api/v1/publico/painel/{loja_id}/stream", h.StreamPublicoPainel)
}
