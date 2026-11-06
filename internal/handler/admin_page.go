package handler

import (
	_ "embed"
	"net/http"

	"github.com/go-chi/chi/v5"
)

//go:embed static/admin.html
var adminHTML string

// AdminPage serve a página HTML do painel administrativo
func (h *Handler) AdminPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(adminHTML))
}

// RegisterAdminRoutes registra as rotas do painel administrativo
func (h *Handler) RegisterAdminRoutes(r chi.Router) {
	r.Get("/admin", h.AdminPage)
}
