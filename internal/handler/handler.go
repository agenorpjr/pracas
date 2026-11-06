package handler

import (
	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/events"
	"chamada-pracas/internal/querier"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	querier    querier.Querier
	jwtManager *auth.JWTManager
	db         *pgxpool.Pool
	eventHub   *events.EventHub
	sseHub     *events.SSEHub
	authSvc    *auth.AuthorizationService
}

func NewHandler(q querier.Querier, jwtManager *auth.JWTManager, db *pgxpool.Pool) *Handler {
	eventHub := events.NewEventHub()
	sseHub := events.NewSSEHub(eventHub)
	return &Handler{
		querier:    q,
		jwtManager: jwtManager,
		db:         db,
		eventHub:   eventHub,
		sseHub:     sseHub,
		authSvc:    auth.NewAuthorizationService(q),
	}
}

// GetEventHub retorna o hub de eventos
func (h *Handler) GetEventHub() *events.EventHub {
	return h.eventHub
}

// GetSSEHub retorna o hub SSE
func (h *Handler) GetSSEHub() *events.SSEHub {
	return h.sseHub
}

// AuthSvc retorna o serviço de autorização
func (h *Handler) AuthSvc() *auth.AuthorizationService {
	return h.authSvc
}
