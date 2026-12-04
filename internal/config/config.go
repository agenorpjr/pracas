package config

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL        string
	APIPort            string
	APIHost            string
	Env                string
	JWTSecret          string
	CORSAllowedOrigins string
	// Timezone define o fuso usado para a data de referência dos tickets.
	// Sem isso, o "dia" virava às 21:00 em America/Sao_Paulo (00:00 UTC).
	Timezone string
	// MetricsToken, quando definido, exige Authorization: Bearer <token> em
	// /metrics. Vazio expõe as métricas sem autenticação (dev).
	MetricsToken string
	// RedisURL habilita o SSE multi-instância (pub/sub + seq global). Vazio
	// mantém o hub in-memory de instância única.
	RedisURL string
	// SSESeqTTL é o TTL das chaves chamada_pracas:sse:seq:* no Redis (renovado
	// a cada evento). Evita que uma chave por loja fique para sempre.
	SSESeqTTL time.Duration
	// MaintenanceInterval é o intervalo das tarefas de limpeza (sessões
	// expiradas e retenção de auditoria). <= 0 desabilita a rotina.
	MaintenanceInterval time.Duration
	// AuditRetention é por quanto tempo os registros de audit_logs são
	// mantidos. <= 0 desabilita a retenção.
	AuditRetention time.Duration
	// LoginRateLimitDisabled desativa o rate limit/lockout de login. Use
	// apenas em desenvolvimento para não travar testes manuais.
	LoginRateLimitDisabled bool
}

func Load() *Config {
	return &Config{
		DatabaseURL:            getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable"),
		APIPort:                getEnv("API_PORT", "8080"),
		APIHost:                getEnv("API_HOST", "0.0.0.0"),
		Env:                    getEnv("ENV", "development"),
		JWTSecret:              getEnv("JWT_SECRET", ""),
		CORSAllowedOrigins:     getEnv("CORS_ALLOWED_ORIGINS", ""),
		Timezone:               getEnv("APP_TIMEZONE", "America/Sao_Paulo"),
		MetricsToken:           getEnv("METRICS_TOKEN", ""),
		RedisURL:               getEnv("REDIS_URL", ""),
		SSESeqTTL:              getDuration("SSE_SEQ_TTL", 24*time.Hour),
		MaintenanceInterval:    getDuration("MAINTENANCE_INTERVAL", 6*time.Hour),
		AuditRetention:         getDuration("AUDIT_RETENTION", 180*24*time.Hour),
		LoginRateLimitDisabled: getEnv("LOGIN_RATE_LIMIT_DISABLED", "") == "true",
	}
}

// Location resolve o fuso configurado, caindo para UTC se inválido.
func (c *Config) Location() *time.Location {
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getDuration lê uma duração no formato do time.ParseDuration (ex.: "24h",
// "30m"). Valor inválido ou vazio cai no default.
func getDuration(key string, defaultValue time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return defaultValue
	}
	return parsed
}

func (c *Config) ServerAddress() string {
	return c.APIHost + ":" + c.APIPort
}

func (c *Config) IsDevelopment() bool {
	return c.Env == "development"
}

func (c *Config) GetAPIPortInt() int {
	port, _ := strconv.Atoi(c.APIPort)
	return port
}

// Validate valida a configuração para produção.
// Em desenvolvimento, usa defaults e não falha.
// Em produção, exige JWT_SECRET forte e CORS_ALLOWED_ORIGINS configurado.
func (c *Config) Validate() error {
	if c.IsDevelopment() {
		return nil
	}

	var errs []string

	// JWT_SECRET: mínimo 32 caracteres em produção
	if len(c.JWTSecret) < 32 {
		errs = append(errs, "JWT_SECRET deve ter pelo menos 32 caracteres em produção")
	}

	// DATABASE_URL: deve ser uma URL válida de postgres
	if c.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL é obrigatório")
	} else {
		u, err := url.Parse(c.DatabaseURL)
		if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" {
			errs = append(errs, "DATABASE_URL deve ser uma URL postgres válida")
		}
	}

	// CORS_ALLOWED_ORIGINS: obrigatório em produção
	if c.CORSAllowedOrigins == "" {
		errs = append(errs, "CORS_ALLOWED_ORIGINS é obrigatório em produção")
	} else {
		// Validar que cada origem é uma URL válida
		origins := strings.Split(c.CORSAllowedOrigins, ",")
		for _, o := range origins {
			o = strings.TrimSpace(o)
			if o == "" {
				continue
			}
			if _, err := url.ParseRequestURI(o); err != nil {
				errs = append(errs, "CORS_ALLOWED_ORIGINS contém origem inválida: "+o)
			}
		}
	}

	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}

	return nil
}
