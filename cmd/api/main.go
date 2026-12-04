package main

import (
	"context"
	"flag"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/config"
	"chamada-pracas/internal/db"
	"chamada-pracas/internal/events"
	"chamada-pracas/internal/handler"
	"chamada-pracas/internal/maintenance"
	"chamada-pracas/internal/metrics"
	"chamada-pracas/internal/middleware"
	"chamada-pracas/internal/querier"
)

func main() {
	// Healthcheck local para o HEALTHCHECK do container (distroless não tem
	// curl/wget). Uso: /api -healthcheck
	healthcheck := flag.Bool("healthcheck", false, "executa um healthcheck local e sai")
	flag.Parse()
	if *healthcheck {
		os.Exit(runHealthcheck())
	}

	// Load .env file if exists
	_ = godotenv.Load()

	// Configure logger
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	cfg := config.Load()
	if cfg.IsDevelopment() {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339})
	}

	// Validate configuration (fails fast in production)
	if err := cfg.Validate(); err != nil {
		log.Fatal().Err(err).Msg("Invalid configuration")
	}

	log.Info().Msg("Starting chamada-pracas API")

	// Initialize database connection
	ctx := context.Background()
	database, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to connect to database")
	}
	defer database.Close()

	log.Info().Msg("Database connected successfully")

	// Initialize querier
	q := querier.New(database.Pool)

	// Initialize JWT manager
	jwtSecret := cfg.JWTSecret
	if jwtSecret == "" {
		jwtSecret = "chamada-pracas-dev-secret-change-in-production"
		log.Warn().Msg("Using default JWT secret for development only")
	}
	// Access token: 15 min, Refresh token: 7 days
	jwtManager := auth.NewJWTManager(jwtSecret, 15*time.Minute, 7*24*time.Hour)

	// Hub de eventos: Redis pub/sub quando REDIS_URL está definido (SSE
	// multi-instância); caso contrário, in-memory (instância única).
	var eventHub *events.EventHub
	if cfg.RedisURL != "" {
		hub, err := events.NewRedisEventHubWithSeqTTL(ctx, cfg.RedisURL, cfg.SSESeqTTL)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to initialize Redis event bus")
		}
		eventHub = hub
		log.Info().Dur("seq_ttl", cfg.SSESeqTTL).Msg("SSE event bus: Redis pub/sub (multi-instância)")
	} else {
		eventHub = events.NewEventHub()
		log.Info().Msg("SSE event bus: in-memory (instância única)")
	}

	// Initialize handler
	h := handler.NewHandlerWithEventHub(q, jwtManager, database.Pool, eventHub)
	h.SetLocation(cfg.Location())
	if cfg.LoginRateLimitDisabled {
		h.SetLoginRateLimitDisabled(true)
		log.Warn().Msg("Login rate limit disabled (development only)")
	}

	// Métricas Prometheus (5.17)
	metricsCollector := metrics.New()
	h.SetMetrics(metricsCollector)

	// Tarefas periódicas de limpeza: sessões expiradas e retenção de auditoria.
	maintenanceCtx, cancelMaintenance := context.WithCancel(context.Background())
	defer cancelMaintenance()
	maintenance.New(database.Pool, cfg.MaintenanceInterval, cfg.AuditRetention).Start(maintenanceCtx)

	// Create router
	r := chi.NewRouter()

	// Middleware
	r.Use(middleware.Recovery)
	r.Use(middleware.Logging)
	r.Use(metricsCollector.Middleware)
	r.Use(middleware.CORS(middleware.NewCORSConfig(cfg.CORSAllowedOrigins, cfg.IsDevelopment())))
	r.Use(middleware.SecurityHeaders(!cfg.IsDevelopment()))

	// Health check endpoints
	r.Get("/health", h.Health)
	r.Get("/ready", h.Ready)

	// Métricas Prometheus (5.17). Protegido por METRICS_TOKEN quando definido.
	r.Get("/metrics", metricsHandler(cfg.MetricsToken, metricsCollector.Handler()))

	// Contrato OpenAPI e documentação (5.19).
	r.Get("/openapi.yaml", h.OpenAPISpec)
	r.Get("/docs", h.DocsPage)

	// Public routes
	r.Post("/api/v1/auth/login", h.Login)
	r.Post("/api/v1/auth/refresh", h.Refresh)
	r.Post("/api/v1/auth/logout", h.Logout)

	// A UI administrativa é servida pelo Next.js; as rotas /admin e o HTML
	// embutido legado foram removidos (5.32).

	// Protected routes
	r.Group(func(r chi.Router) {
		r.Use(auth.AuthMiddleware(jwtManager))

		// Me endpoint
		r.Get("/api/v1/me", h.Me)

		// Empresa (plataforma) — super-admin cross-tenant. A autorização é
		// feita no handler (AuthorizePlatformAdmin), não por permissão de
		// tenant, para que o super-admin não precise de papel em cada empresa.
		r.Post("/api/v1/empresas", h.CreateEmpresa)
		r.Get("/api/v1/empresas", h.ListEmpresas)
		r.Post("/api/v1/empresas/com-admin", h.CreateEmpresaComAdmin)
		r.Patch("/api/v1/empresas/{empresa_id}", h.UpdateEmpresa)
		r.Delete("/api/v1/empresas/{empresa_id}", h.DeleteEmpresa)
		r.Get("/api/v1/empresas/{empresa_id}/admin", h.GetEmpresaAdmin)
		r.Patch("/api/v1/empresas/{empresa_id}/admin", h.UpdateEmpresaAdmin)

		// Loja routes (require loja.gerenciar)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermissao("loja.gerenciar"))
			r.Post("/api/v1/lojas", h.CreateLoja)
			r.Get("/api/v1/lojas", h.ListLojas)
			r.Patch("/api/v1/lojas/{loja_id}", h.UpdateLoja)
			r.Delete("/api/v1/lojas/{loja_id}", h.DeleteLoja)
		})

		// Usuario routes (require usuario.gerenciar)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermissao("usuario.gerenciar"))
			r.Post("/api/v1/usuarios", h.CreateUsuario)
			r.Post("/api/v1/usuarios/operadores", h.CreateOperador)
			r.Post("/api/v1/usuarios/visualizadores", h.CreatePainelViewer)
			r.Patch("/api/v1/usuarios/{usuario_id}", h.UpdateUsuarioAdmin)
			r.Get("/api/v1/usuarios", h.ListUsuarios)
			r.Get("/api/v1/me/lojas-gerenciaveis", h.ListLojasParaGerenciarUsuarios)
			r.Get("/api/v1/lojas/{loja_id}/pracas-para-operador", h.ListPracasParaOperador)
		})

		// The loja context read supports both ticket and praça administration.
		r.Get("/api/v1/lojas/{loja_id}", h.GetLoja)

		// Praca write and detail routes (require praca.gerenciar)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermissao("praca.gerenciar"))
			r.Post("/api/v1/lojas/{loja_id}/pracas", h.CreatePraca)
			r.Get("/api/v1/lojas/{loja_id}/pracas", h.ListPracas)
			r.Get("/api/v1/pracas/{praca_id}", h.GetPraca)
			r.Patch("/api/v1/pracas/{praca_id}", h.UpdatePraca)
			r.Delete("/api/v1/pracas/{praca_id}", h.DeletePraca)
		})

		// Ticket routes
		r.Group(func(r chi.Router) {
			// Ticket creation keeps its existing JWT permission gate.
			r.Group(func(r chi.Router) {
				r.Use(auth.RequirePermissao("ticket.gerenciar"))
				r.Post("/api/v1/lojas/{loja_id}/tickets", h.CreateTicket)
			})
			// Ticket administration listing checks current database grants in the handler.
			r.Get("/api/v1/lojas/{loja_id}/tickets", h.ListTickets)

			// Get ticket checks current ticket.gerenciar grant and loja scope in the handler.
			r.Get("/api/v1/tickets/{ticket_id}", h.GetTicket)

			// Ticket operations (require ticket.operar with scope)
			r.Group(func(r chi.Router) {
				r.Use(auth.RequirePracaAccess(h.AuthSvc()))
				r.Get("/api/v1/lojas/{loja_id}/pracas/{praca_id}/operacao", h.GetPracaOperacaoContext)
				r.Get("/api/v1/lojas/{loja_id}/pracas/{praca_id}/tickets/{numero_senha}", h.LookupOpenTicketForPraca)
				r.Post("/api/v1/lojas/{loja_id}/pracas/{praca_id}/tickets/{numero_senha}/chamar", h.CallTicketForPraca)
				r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/pronto", h.TicketPronto)
				r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/rechamar", h.TicketRechamar)
				r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/retirar", h.TicketRetirar)
			})

			// Ticket history (require ticket.operar with scope)
			r.Group(func(r chi.Router) {
				r.Use(auth.RequirePracaAccess(h.AuthSvc()))
				r.Get("/api/v1/lojas/{loja_id}/pracas/{praca_id}/historico", h.GetTicketHistoryByPraca)
			})

			// Cancel ticket (require ticket.gerenciar)
			r.Group(func(r chi.Router) {
				r.Use(auth.RequirePermissao("ticket.gerenciar"))
				r.Post("/api/v1/tickets/{ticket_id}/cancelar", h.CancelTicket)
			})
		})
		r.Get("/api/v1/me/pracas-operacionais", h.ListMinhasPracasOperacionais)
		h.RegisterPublicoRoutes(r)
	})

	// Create server
	server := &http.Server{
		Addr:         cfg.ServerAddress(),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		log.Info().Str("address", cfg.ServerAddress()).Msg("Server starting")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("Server failed to start")
		}
	}()

	// Wait for interrupt signal to gracefully shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("Shutting down server...")

	// Encerra a rotina de cleanup do hub SSE e o bus de eventos antes de
	// derrubar o servidor.
	h.GetSSEHub().Close()
	_ = h.GetEventHub().Close()

	// Graceful shutdown with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatal().Err(err).Msg("Server forced to shutdown")
	}

	log.Info().Msg("Server exited properly")
}

// runHealthcheck consulta /health no próprio processo e retorna 0 (ok) ou 1.
func runHealthcheck() int {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/health")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

// metricsHandler aplica autenticação bearer opcional ao endpoint /metrics.
func metricsHandler(token string, next http.Handler) http.HandlerFunc {
	if token == "" {
		return next.ServeHTTP
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	}
}
