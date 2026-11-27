package handler

import (
	"chamada-pracas/internal/auth"

	"github.com/go-chi/chi/v5"
)

// RegisterPublicoRoutes registra os endpoints do painel. O chamador deve
// colocá-los dentro de AuthMiddleware; o grupo abaixo valida concessão e
// escopo de loja em cada snapshot e conexão SSE.
func (h *Handler) RegisterPublicoRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequirePainelAccess(h.authSvc))
		r.Get("/api/v1/publico/painel/{loja_id}", h.GetPublicoPainel)
		r.Get("/api/v1/publico/painel/{loja_id}/stream", h.StreamPublicoPainel)
	})
}
