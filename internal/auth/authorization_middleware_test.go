package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockAuthorizer implementa PracaAuthorizer para testes
type mockAuthorizer struct {
	result *PracaAccessResult
	err    error
}

func (m *mockAuthorizer) CanOperarPraca(ctx context.Context, usuarioID, pracaID uuid.UUID) (*PracaAccessResult, error) {
	return m.result, m.err
}

// mockNextHandler registra se foi chamado
type mockNextHandler struct {
	called bool
}

func (m *mockNextHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.called = true
	w.WriteHeader(http.StatusOK)
}

// newTestRequest cria uma request com chi route context e claims
func newTestRequest(t *testing.T, pracaID string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/tickets/123/pracas/"+pracaID+"/pronto", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("praca_id", pracaID)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	claims := &Claims{
		UsuarioID: uuid.New(),
		EmpresaID: uuid.New(),
	}
	req = req.WithContext(context.WithValue(req.Context(), ContextKeyClaims, claims))
	return req
}

func TestRequirePracaAccess_MissingPracaID(t *testing.T) {
	authorizer := &mockAuthorizer{}
	next := &mockNextHandler{}
	middleware := RequirePracaAccess(authorizer)

	// Request com claims mas sem route context (simula praca_id ausente)
	req := httptest.NewRequest(http.MethodPost, "/tickets/123/pracas/", nil)
	claims := &Claims{
		UsuarioID: uuid.New(),
		EmpresaID: uuid.New(),
	}
	req = req.WithContext(context.WithValue(req.Context(), ContextKeyClaims, claims))
	w := httptest.NewRecorder()

	middleware(next).ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "praca_id is required")
	assert.False(t, next.called)
}

func TestRequirePracaAccess_InvalidPracaID(t *testing.T) {
	authorizer := &mockAuthorizer{}
	next := &mockNextHandler{}
	middleware := RequirePracaAccess(authorizer)

	req := newTestRequest(t, "invalid-uuid")
	w := httptest.NewRecorder()

	middleware(next).ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Invalid praca_id")
	assert.False(t, next.called)
}

func TestRequirePracaAccess_AuthorizationDenied(t *testing.T) {
	authorizer := &mockAuthorizer{
		result: &PracaAccessResult{
			Allowed: false,
			Reason:  "funcionario sem vinculo explicito na praca",
		},
		err: nil,
	}
	next := &mockNextHandler{}
	middleware := RequirePracaAccess(authorizer)

	pracaID := uuid.New().String()
	req := newTestRequest(t, pracaID)
	w := httptest.NewRecorder()

	middleware(next).ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "Forbidden: funcionario sem vinculo explicito na praca")
	assert.False(t, next.called)
}

func TestRequirePracaAccess_AuthorizationAllowed(t *testing.T) {
	authorizer := &mockAuthorizer{
		result: &PracaAccessResult{
			Allowed: true,
			Reason:  "admin global na empresa (papel ADMIN)",
		},
		err: nil,
	}

	var capturedReq *http.Request
	next := &mockNextHandler{}
	middleware := RequirePracaAccess(authorizer)

	pracaID := uuid.New().String()
	req := newTestRequest(t, pracaID)
	w := httptest.NewRecorder()

	// Captura o request passado para o next handler
	capturingNext := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedReq = r
		next.ServeHTTP(w, r)
	})

	middleware(capturingNext).ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, next.called)

	// Verifica que o resultado foi injetado no contexto do request capturado
	require.NotNil(t, capturedReq)
	result, ok := GetPracaAccess(capturedReq)
	require.True(t, ok)
	assert.True(t, result.Allowed)
	assert.Equal(t, "admin global na empresa (papel ADMIN)", result.Reason)
}

func TestRequirePracaAccess_InternalError(t *testing.T) {
	authorizer := &mockAuthorizer{
		result: nil,
		err:    assert.AnError,
	}
	next := &mockNextHandler{}
	middleware := RequirePracaAccess(authorizer)

	pracaID := uuid.New().String()
	req := newTestRequest(t, pracaID)
	w := httptest.NewRecorder()

	middleware(next).ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), "Internal server error")
	assert.False(t, next.called)
}

func TestRequirePracaAccess_NoClaims(t *testing.T) {
	authorizer := &mockAuthorizer{}
	next := &mockNextHandler{}
	middleware := RequirePracaAccess(authorizer)

	pracaID := uuid.New().String()
	req := httptest.NewRequest(http.MethodPost, "/tickets/123/pracas/"+pracaID+"/pronto", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("praca_id", pracaID)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	// Não adiciona claims no contexto

	w := httptest.NewRecorder()

	middleware(next).ServeHTTP(w, req)

	// AuthMiddleware já deveria ter bloqueado, mas middleware trata por segurança
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.False(t, next.called)
}
