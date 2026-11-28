package handler

import (
	"context"
	"time"

	"chamada-pracas/internal/audit"
	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/events"
	"chamada-pracas/internal/metrics"
	"chamada-pracas/internal/querier"
	"chamada-pracas/internal/ratelimit"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// dbPinger is the minimal interface needed for health checks.
type dbPinger interface {
	Ping(ctx context.Context) error
}

type Handler struct {
	querier          querier.Querier
	jwtManager       *auth.JWTManager
	db               *pgxpool.Pool
	dbPinger         dbPinger
	eventHub         *events.EventHub
	sseHub           *events.SSEHub
	authSvc          *auth.AuthorizationService
	loginRateLimiter *ratelimit.LoginRateLimiter
	// metrics e auditRecorder são opcionais: nil em testes unitários.
	metrics       *metrics.Metrics
	auditRecorder audit.Recorder
	// location define o fuso da data de referência dos tickets. Default UTC
	// preserva o comportamento dos testes; main.go injeta o fuso da operação.
	location *time.Location

	// txBeginner e txQueries compõem o protocolo transacional de tickets.
	// Ficam nil quando o handler é construído sem pool (testes unitários),
	// caso em que o caminho transacional responde errTxUnavailable.
	txBeginner txBeginner
	txQueries  txQuerierFactory
}

func NewHandler(q querier.Querier, jwtManager *auth.JWTManager, db *pgxpool.Pool) *Handler {
	return NewHandlerWithEventHub(q, jwtManager, db, events.NewEventHub())
}

// NewHandlerWithEventHub permite injetar um hub de eventos distribuído
// (Redis) para SSE multi-instância. NewHandler usa o hub in-memory.
func NewHandlerWithEventHub(q querier.Querier, jwtManager *auth.JWTManager, db *pgxpool.Pool, eventHub *events.EventHub) *Handler {
	sseHub := events.NewSSEHub(eventHub)

	// Create rate limiters
	ipLimiter := ratelimit.NewMemoryRateLimiter()
	emailLimiter := ratelimit.NewMemoryRateLimiter()
	loginRateLimiter := ratelimit.NewLoginRateLimiter(ipLimiter, emailLimiter)

	h := &Handler{
		querier:          q,
		jwtManager:       jwtManager,
		db:               db,
		eventHub:         eventHub,
		sseHub:           sseHub,
		authSvc:          auth.NewAuthorizationService(q),
		loginRateLimiter: loginRateLimiter,
		location:         time.UTC,
	}
	h.dbPinger = h.db

	if db != nil {
		h.txBeginner = poolTxBeginner{pool: db}
		h.auditRecorder = audit.NewPostgresRecorder(db)
	}
	if cq, ok := q.(*querier.Queries); ok {
		h.txQueries = sqlcTxFactory{q: cq}
	}

	return h
}

// SetLocation define o fuso usado para calcular a data de referência.
func (h *Handler) SetLocation(loc *time.Location) {
	if loc != nil {
		h.location = loc
	}
}

// today retorna a data de referência (meia-noite) no fuso da operação.
func (h *Handler) today() pgtype.Date {
	loc := h.location
	if loc == nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	return pgtype.Date{
		Time:  time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc),
		Valid: true,
	}
}

// SetMetrics injeta o coletor de métricas Prometheus (5.17).
func (h *Handler) SetMetrics(m *metrics.Metrics) {
	h.metrics = m
}

// SetLoginRateLimitDisabled desativa o rate limit/lockout de login (dev).
func (h *Handler) SetLoginRateLimitDisabled(disabled bool) {
	if h.loginRateLimiter != nil {
		h.loginRateLimiter.SetDisabled(disabled)
	}
}

// Metrics retorna o coletor de métricas (pode ser nil em testes).
func (h *Handler) Metrics() *metrics.Metrics {
	return h.metrics
}

// SetAuditRecorder injeta o gravador de auditoria (5.18).
func (h *Handler) SetAuditRecorder(r audit.Recorder) {
	h.auditRecorder = r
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
