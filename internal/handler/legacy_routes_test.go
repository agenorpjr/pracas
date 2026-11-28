package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
)

// TestLegacyAdminRouteRemoved garante que a rota /admin e o HTML embutido
// legado não voltem: a UI administrativa é servida pelo Next.js (5.32).
func TestLegacyAdminRouteRemoved(t *testing.T) {
	h := &Handler{}
	r := chi.NewRouter()
	h.RegisterPublicoRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// TestPanelRoutesRequireClaimsAndNoLegacyPage garante que o painel público
// exige autenticação e que a página HTML legada não existe mais.
func TestPanelRoutesRequireClaimsAndNoLegacyPage(t *testing.T) {
	h := &Handler{}
	r := chi.NewRouter()
	h.RegisterPublicoRoutes(r)

	reqLegacy := httptest.NewRequest(http.MethodGet, "/publico/painel/00000000-0000-4000-8000-000000000001", nil)
	wLegacy := httptest.NewRecorder()
	r.ServeHTTP(wLegacy, reqLegacy)
	assert.Equal(t, http.StatusNotFound, wLegacy.Code)

	reqPanel := httptest.NewRequest(http.MethodGet, "/api/v1/publico/painel/00000000-0000-4000-8000-000000000001", nil)
	wPanel := httptest.NewRecorder()
	r.ServeHTTP(wPanel, reqPanel)
	assert.Equal(t, http.StatusUnauthorized, wPanel.Code)
}
