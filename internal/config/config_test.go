package config

import (
	"os"
	"testing"
)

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
