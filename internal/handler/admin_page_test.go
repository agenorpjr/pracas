package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
)

func TestAdminPage_ReturnsHTML(t *testing.T) {
	// Setup handler with minimal dependencies
	h := &Handler{}

	// Create request
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	// Call handler directly
	h.AdminPage(w, req)

	// Assertions
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Contains(t, w.Body.String(), "<!DOCTYPE html>")
	assert.Contains(t, w.Body.String(), "CHAMADA PRAÇAS")
	assert.Contains(t, w.Body.String(), "Painel Administrativo")
}

func TestAdminPage_NoAuthRequired(t *testing.T) {
	h := &Handler{}

	// Request WITHOUT Authorization header
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	// Should succeed without auth
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRegisterAdminRoutes_RegistersRoute(t *testing.T) {
	h := &Handler{}
	r := chi.NewRouter()
	h.RegisterAdminRoutes(r)

	// Test that the route is registered
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "CHAMADA PRAÇAS")
}

func TestPublicoRoutes_StillAccessible(t *testing.T) {
	// This test verifies that the public panel routes are not affected
	// by the addition of the admin route. We test the route registration
	// pattern, not the full handler (which requires DB).

	h := &Handler{}
	r := chi.NewRouter()

	// Register both admin and publico routes
	h.RegisterAdminRoutes(r)
	h.RegisterPublicoRoutes(r)

	// Test admin route
	reqAdmin := httptest.NewRequest(http.MethodGet, "/admin", nil)
	wAdmin := httptest.NewRecorder()
	r.ServeHTTP(wAdmin, reqAdmin)
	assert.Equal(t, http.StatusOK, wAdmin.Code)

	// Test publico page route (will 400 without valid UUID, but route exists)
	reqPublico := httptest.NewRequest(http.MethodGet, "/publico/painel/invalid-uuid", nil)
	wPublico := httptest.NewRecorder()
	r.ServeHTTP(wPublico, reqPublico)
	// Should not be 404 (route exists), should be 400 (invalid UUID)
	assert.NotEqual(t, http.StatusNotFound, wPublico.Code)
}

func TestAdminRoute_DoesNotRequireAuthMiddleware(t *testing.T) {
	// Verify that /admin is accessible without going through AuthMiddleware
	// by checking it's registered outside the protected group

	h := &Handler{}
	r := chi.NewRouter()

	// Simulate the main.go route registration order
	h.RegisterAdminRoutes(r)
	h.RegisterPublicoRoutes(r)

	// Protected group would be added after
	protected := r.Group(func(r chi.Router) {
		// This would be auth.AuthMiddleware in real app
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				// Simulate auth middleware that requires header
				if req.Header.Get("Authorization") == "" {
					http.Error(w, "Unauthorized", http.StatusUnauthorized)
					return
				}
				next.ServeHTTP(w, req)
			})
		})
		r.Get("/api/v1/me", func(w http.ResponseWriter, req *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	_ = protected

	// /admin should work without Authorization
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code, "/admin should not require Authorization header")
}
