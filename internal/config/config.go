package config

import (
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL        string
	APIPort            string
	APIHost            string
	Env                string
	JWTSecret          string
	CORSAllowedOrigins string
}

func Load() *Config {
	return &Config{
		DatabaseURL:        getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable"),
		APIPort:            getEnv("API_PORT", "8080"),
		APIHost:            getEnv("API_HOST", "0.0.0.0"),
		Env:                getEnv("ENV", "development"),
		JWTSecret:          getEnv("JWT_SECRET", ""),
		CORSAllowedOrigins: getEnv("CORS_ALLOWED_ORIGINS", ""),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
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
