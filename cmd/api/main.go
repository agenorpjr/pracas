package main

import (
	"context"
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
	"chamada-pracas/internal/handler"
	"chamada-pracas/internal/middleware"
	"chamada-pracas/internal/querier"
)

func main() {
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
	jwtManager := auth.NewJWTManager(jwtSecret, 24*time.Hour)

	// Initialize handler
	h := handler.NewHandler(q, jwtManager, database.Pool)

	// Create router
	r := chi.NewRouter()

	// Middleware
	r.Use(middleware.Recovery)
	r.Use(middleware.Logging)
	r.Use(middleware.PayloadLimit(middleware.MaxPayloadSize))
	r.Use(middleware.CORS(middleware.NewCORSConfig(cfg.CORSAllowedOrigins, cfg.IsDevelopment())))
	r.Use(middleware.SecurityHeaders(!cfg.IsDevelopment()))

	// Health check endpoints
	r.Get("/health", h.Health)
	r.Get("/ready", h.Ready)

	// Public routes
	r.Post("/api/v1/auth/login", h.Login)

	// Admin page (no auth required - login page)
	h.RegisterAdminRoutes(r)

	// Public panel routes (no auth required)
	h.RegisterPublicoRoutes(r)

	// Protected routes
	r.Group(func(r chi.Router) {
		r.Use(auth.AuthMiddleware(jwtManager))

		// Me endpoint
		r.Get("/api/v1/me", h.Me)

		// Empresa routes (require empresa.gerenciar)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermissao("empresa.gerenciar"))
			r.Post("/api/v1/empresas", h.CreateEmpresa)
			r.Get("/api/v1/empresas", h.ListEmpresas)
		})

		// Loja routes (require loja.gerenciar)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermissao("loja.gerenciar"))
			r.Post("/api/v1/lojas", h.CreateLoja)
			r.Get("/api/v1/lojas", h.ListLojas)
		})

		// Usuario routes (require usuario.gerenciar)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermissao("usuario.gerenciar"))
			r.Post("/api/v1/usuarios", h.CreateUsuario)
			r.Get("/api/v1/usuarios", h.ListUsuarios)
		})

		// Praca routes (require praca.gerenciar)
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
			// Create and list tickets (require ticket.gerenciar)
			r.Group(func(r chi.Router) {
				r.Use(auth.RequirePermissao("ticket.gerenciar"))
				r.Post("/api/v1/lojas/{loja_id}/tickets", h.CreateTicket)
				r.Get("/api/v1/lojas/{loja_id}/tickets", h.ListTickets)
			})

			// Get ticket (any authenticated user in the same empresa)
			r.Get("/api/v1/tickets/{ticket_id}", h.GetTicket)

			// Ticket operations (require ticket.operar with scope)
			r.Group(func(r chi.Router) {
				r.Use(auth.RequirePracaAccess(h.AuthSvc()))
				r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/pronto", h.TicketPronto)
				r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/rechamar", h.TicketRechamar)
				r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/retirar", h.TicketRetirar)
			})

			// Cancel ticket (require ticket.gerenciar)
			r.Group(func(r chi.Router) {
				r.Use(auth.RequirePermissao("ticket.gerenciar"))
				r.Post("/api/v1/tickets/{ticket_id}/cancelar", h.CancelTicket)
			})
		})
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

	// Graceful shutdown with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatal().Err(err).Msg("Server forced to shutdown")
	}

	log.Info().Msg("Server exited properly")
}
