package handler

import (
	"context"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/events"
	"chamada-pracas/internal/querier"

	"github.com/jackc/pgx/v5/pgxpool"
)

// dbPinger is the minimal interface needed for health checks.
type dbPinger interface {
	Ping(ctx context.Context) error
}

type Handler struct {
	querier    querier.Querier
	jwtManager *auth.JWTManager
	db         *pgxpool.Pool
	dbPinger   dbPinger
	eventHub   *events.EventHub
	sseHub     *events.SSEHub
	authSvc    *auth.AuthorizationService
}

func NewHandler(q querier.Querier, jwtManager *auth.JWTManager, db *pgxpool.Pool) *Handler {
	eventHub := events.NewEventHub()
	sseHub := events.NewSSEHub(eventHub)
	h := &Handler{
		querier:    q,
		jwtManager: jwtManager,
		db:         db,
		eventHub:   eventHub,
		sseHub:     sseHub,
		authSvc:    auth.NewAuthorizationService(q),
	}
	h.dbPinger = h.db
	return h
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
