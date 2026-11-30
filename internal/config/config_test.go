package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestLoadReadsSSESeqTTL cobre o TTL das chaves de seq do SSE (5.46): valor
// válido é aplicado, inválido/ausente cai no default de 24h.
func TestLoadReadsSSESeqTTL(t *testing.T) {
	orig := os.Getenv("SSE_SEQ_TTL")
	t.Cleanup(func() {
		if orig == "" {
			os.Unsetenv("SSE_SEQ_TTL")
		} else {
			os.Setenv("SSE_SEQ_TTL", orig)
		}
	})

	os.Setenv("SSE_SEQ_TTL", "30m")
	if got := Load().SSESeqTTL; got != 30*time.Minute {
		t.Fatalf("SSE_SEQ_TTL=30m: esperado 30m, obtido %s", got)
	}

	os.Setenv("SSE_SEQ_TTL", "invalido")
	if got := Load().SSESeqTTL; got != 24*time.Hour {
		t.Fatalf("SSE_SEQ_TTL inválido: esperado default 24h, obtido %s", got)
	}

	os.Unsetenv("SSE_SEQ_TTL")
	if got := Load().SSESeqTTL; got != 24*time.Hour {
		t.Fatalf("SSE_SEQ_TTL ausente: esperado default 24h, obtido %s", got)
	}
}

func TestLoadRequiresJWTSecretInProduction(t *testing.T) {
	// Save and set ENV=production
	origEnv := os.Getenv("ENV")
	origSecret := os.Getenv("JWT_SECRET")
	t.Cleanup(func() {
		if origEnv == "" {
			os.Unsetenv("ENV")
		} else {
			os.Setenv("ENV", origEnv)
		}
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
	})

	os.Setenv("ENV", "production")
	os.Unsetenv("JWT_SECRET")

	cfg := Load()
	if cfg.JWTSecret != "" {
		t.Errorf("expected JWTSecret to be empty when not set in production, got %q", cfg.JWTSecret)
	}
}

func TestLoadAllowsEmptyJWTSecretInDevelopment(t *testing.T) {
	origEnv := os.Getenv("ENV")
	origSecret := os.Getenv("JWT_SECRET")
	t.Cleanup(func() {
		if origEnv == "" {
			os.Unsetenv("ENV")
		} else {
			os.Setenv("ENV", origEnv)
		}
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
	})

	os.Setenv("ENV", "development")
	os.Unsetenv("JWT_SECRET")

	cfg := Load()
	if cfg.JWTSecret != "" {
		t.Errorf("expected JWTSecret to be empty in development when not set, got %q", cfg.JWTSecret)
	}
}

func TestLoadReadsJWTSecret(t *testing.T) {
	origSecret := os.Getenv("JWT_SECRET")
	t.Cleanup(func() {
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
	})

	os.Setenv("JWT_SECRET", "test-secret-key-123")

	cfg := Load()
	if cfg.JWTSecret != "test-secret-key-123" {
		t.Errorf("expected JWTSecret=test-secret-key-123, got %q", cfg.JWTSecret)
	}
}

func TestLoadReadsCORSAllowedOrigins(t *testing.T) {
	origOrigins := os.Getenv("CORS_ALLOWED_ORIGINS")
	t.Cleanup(func() {
		if origOrigins == "" {
			os.Unsetenv("CORS_ALLOWED_ORIGINS")
		} else {
			os.Setenv("CORS_ALLOWED_ORIGINS", origOrigins)
		}
	})

	os.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com,https://admin.example.com")

	cfg := Load()
	if cfg.CORSAllowedOrigins != "https://app.example.com,https://admin.example.com" {
		t.Errorf("expected CORSAllowedOrigins to contain both origins, got %q", cfg.CORSAllowedOrigins)
	}
}

// Validate tests

func TestValidateDevelopmentAllowsDefaults(t *testing.T) {
	origEnv := os.Getenv("ENV")
	origSecret := os.Getenv("JWT_SECRET")
	origDB := os.Getenv("DATABASE_URL")
	origCORS := os.Getenv("CORS_ALLOWED_ORIGINS")
	t.Cleanup(func() {
		if origEnv == "" {
			os.Unsetenv("ENV")
		} else {
			os.Setenv("ENV", origEnv)
		}
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
		if origDB == "" {
			os.Unsetenv("DATABASE_URL")
		} else {
			os.Setenv("DATABASE_URL", origDB)
		}
		if origCORS == "" {
			os.Unsetenv("CORS_ALLOWED_ORIGINS")
		} else {
			os.Setenv("CORS_ALLOWED_ORIGINS", origCORS)
		}
	})

	os.Setenv("ENV", "development")
	os.Unsetenv("JWT_SECRET")
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("CORS_ALLOWED_ORIGINS")

	cfg := Load()
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate() should not fail in development, got: %v", err)
	}
}

func TestValidateProductionRequiresJWTSecret(t *testing.T) {
	origEnv := os.Getenv("ENV")
	origSecret := os.Getenv("JWT_SECRET")
	origDB := os.Getenv("DATABASE_URL")
	origCORS := os.Getenv("CORS_ALLOWED_ORIGINS")
	t.Cleanup(func() {
		if origEnv == "" {
			os.Unsetenv("ENV")
		} else {
			os.Setenv("ENV", origEnv)
		}
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
		if origDB == "" {
			os.Unsetenv("DATABASE_URL")
		} else {
			os.Setenv("DATABASE_URL", origDB)
		}
		if origCORS == "" {
			os.Unsetenv("CORS_ALLOWED_ORIGINS")
		} else {
			os.Setenv("CORS_ALLOWED_ORIGINS", origCORS)
		}
	})

	os.Setenv("ENV", "production")
	os.Setenv("JWT_SECRET", "short")
	os.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	os.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")

	cfg := Load()
	err := cfg.Validate()
	if err == nil {
		t.Error("Validate() should fail with short JWT_SECRET")
	}
	if !strings.Contains(err.Error(), "JWT_SECRET deve ter pelo menos 32 caracteres") {
		t.Errorf("Expected error about JWT_SECRET length, got: %v", err)
	}
}

func TestValidateProductionRequiresCORSAllowedOrigins(t *testing.T) {
	origEnv := os.Getenv("ENV")
	origSecret := os.Getenv("JWT_SECRET")
	origDB := os.Getenv("DATABASE_URL")
	origCORS := os.Getenv("CORS_ALLOWED_ORIGINS")
	t.Cleanup(func() {
		if origEnv == "" {
			os.Unsetenv("ENV")
		} else {
			os.Setenv("ENV", origEnv)
		}
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
		if origDB == "" {
			os.Unsetenv("DATABASE_URL")
		} else {
			os.Setenv("DATABASE_URL", origDB)
		}
		if origCORS == "" {
			os.Unsetenv("CORS_ALLOWED_ORIGINS")
		} else {
			os.Setenv("CORS_ALLOWED_ORIGINS", origCORS)
		}
	})

	os.Setenv("ENV", "production")
	os.Setenv("JWT_SECRET", "this-is-a-very-long-secret-key-32-chars")
	os.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	os.Unsetenv("CORS_ALLOWED_ORIGINS")

	cfg := Load()
	err := cfg.Validate()
	if err == nil {
		t.Error("Validate() should fail with empty CORS_ALLOWED_ORIGINS")
	}
	if !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS é obrigatório") {
		t.Errorf("Expected error about CORS_ALLOWED_ORIGINS, got: %v", err)
	}
}

func TestValidateProductionRequiresValidDatabaseURL(t *testing.T) {
	origEnv := os.Getenv("ENV")
	origSecret := os.Getenv("JWT_SECRET")
	origDB := os.Getenv("DATABASE_URL")
	origCORS := os.Getenv("CORS_ALLOWED_ORIGINS")
	t.Cleanup(func() {
		if origEnv == "" {
			os.Unsetenv("ENV")
		} else {
			os.Setenv("ENV", origEnv)
		}
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
		if origDB == "" {
			os.Unsetenv("DATABASE_URL")
		} else {
			os.Setenv("DATABASE_URL", origDB)
		}
		if origCORS == "" {
			os.Unsetenv("CORS_ALLOWED_ORIGINS")
		} else {
			os.Setenv("CORS_ALLOWED_ORIGINS", origCORS)
		}
	})

	os.Setenv("ENV", "production")
	os.Setenv("JWT_SECRET", "this-is-a-very-long-secret-key-32-chars")
	os.Setenv("DATABASE_URL", "invalid-url")
	os.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")

	cfg := Load()
	err := cfg.Validate()
	if err == nil {
		t.Error("Validate() should fail with invalid DATABASE_URL")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL deve ser uma URL postgres válida") {
		t.Errorf("Expected error about DATABASE_URL, got: %v", err)
	}
}

func TestValidateProductionAcceptsValidConfig(t *testing.T) {
	origEnv := os.Getenv("ENV")
	origSecret := os.Getenv("JWT_SECRET")
	origDB := os.Getenv("DATABASE_URL")
	origCORS := os.Getenv("CORS_ALLOWED_ORIGINS")
	t.Cleanup(func() {
		if origEnv == "" {
			os.Unsetenv("ENV")
		} else {
			os.Setenv("ENV", origEnv)
		}
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
		if origDB == "" {
			os.Unsetenv("DATABASE_URL")
		} else {
			os.Setenv("DATABASE_URL", origDB)
		}
		if origCORS == "" {
			os.Unsetenv("CORS_ALLOWED_ORIGINS")
		} else {
			os.Setenv("CORS_ALLOWED_ORIGINS", origCORS)
		}
	})

	os.Setenv("ENV", "production")
	os.Setenv("JWT_SECRET", "this-is-a-very-long-secret-key-32-chars")
	os.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	os.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com,https://admin.example.com")

	cfg := Load()
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate() should pass with valid config, got: %v", err)
	}
}

func TestValidateProductionRejectsInvalidCORSOrigin(t *testing.T) {
	origEnv := os.Getenv("ENV")
	origSecret := os.Getenv("JWT_SECRET")
	origDB := os.Getenv("DATABASE_URL")
	origCORS := os.Getenv("CORS_ALLOWED_ORIGINS")
	t.Cleanup(func() {
		if origEnv == "" {
			os.Unsetenv("ENV")
		} else {
			os.Setenv("ENV", origEnv)
		}
		if origSecret == "" {
			os.Unsetenv("JWT_SECRET")
		} else {
			os.Setenv("JWT_SECRET", origSecret)
		}
		if origDB == "" {
			os.Unsetenv("DATABASE_URL")
		} else {
			os.Setenv("DATABASE_URL", origDB)
		}
		if origCORS == "" {
			os.Unsetenv("CORS_ALLOWED_ORIGINS")
		} else {
			os.Setenv("CORS_ALLOWED_ORIGINS", origCORS)
		}
	})

	os.Setenv("ENV", "production")
	os.Setenv("JWT_SECRET", "this-is-a-very-long-secret-key-32-chars")
	os.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	os.Setenv("CORS_ALLOWED_ORIGINS", "not-a-valid-url")

	cfg := Load()
	err := cfg.Validate()
	if err == nil {
		t.Error("Validate() should fail with invalid CORS origin")
	}
	if !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS contém origem inválida") {
		t.Errorf("Expected error about invalid CORS origin, got: %v", err)
	}
}
