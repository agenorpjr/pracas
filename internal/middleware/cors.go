package middleware

import (
	"net/http"
	"strings"
)

// CORSConfig holds the CORS configuration.
type CORSConfig struct {
	AllowedOrigins []string
	IsDevelopment  bool
}

// NewCORSConfig creates a CORSConfig from a comma-separated origins string.
func NewCORSConfig(origins string, isDevelopment bool) *CORSConfig {
	cfg := &CORSConfig{
		IsDevelopment: isDevelopment,
	}
	if origins == "" {
		if isDevelopment {
			cfg.AllowedOrigins = []string{"http://localhost:3000", "http://localhost:8080", "http://127.0.0.1:8080"}
		}
		return cfg
	}
	for _, o := range strings.Split(origins, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
		}
	}
	return cfg
}

// CORS returns a middleware that handles Cross-Origin Resource Sharing.
// It does not allow credentials with wildcard origin.
func CORS(cfg *CORSConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			// Determine the allowed origin to echo back.
			allowOrigin := ""
			if origin != "" {
				if cfg.isOriginAllowed(origin) {
					allowOrigin = origin
				}
			} else if cfg.IsDevelopment && len(cfg.AllowedOrigins) > 0 {
				// In development, if no Origin header, allow the first configured origin.
				allowOrigin = cfg.AllowedOrigins[0]
			}

			if allowOrigin != "" {
				w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
				w.Header().Set("Vary", "Origin")
				// Send credentials on both preflight AND real responses (item 5.15).
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}

			// Handle preflight requests.
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-CSRF-Token")
				w.Header().Set("Access-Control-Max-Age", "86400")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// isOriginAllowed checks if the given origin is in the allowed list.
func (c *CORSConfig) isOriginAllowed(origin string) bool {
	for _, allowed := range c.AllowedOrigins {
		if allowed == origin {
			return true
		}
	}
	return false
}
