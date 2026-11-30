package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func makeEmpresaDeleteRequest(t *testing.T, empresaID uuid.UUID, claims *auth.Claims) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/empresas/"+empresaID.String(), nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("empresa_id", empresaID.String())
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, auth.ContextKeyClaims, claims)
	return req.WithContext(ctx)
}

// TestDeleteEmpresaRequiresPlatformAdmin garante que o hard delete de empresa
// continua restrito ao super-admin de plataforma (5.55).
func TestDeleteEmpresaRequiresPlatformAdmin(t *testing.T) {
	usuarioID := uuid.New()
	empresaID := uuid.New()
	q := &mockQuerier{
		usuario: &querier.Usuario{ID: usuarioID, EmpresaID: empresaID, Ativo: true, IsPlatformAdmin: false},
	}
	h := NewHandler(q, auth.NewJWTManager("test-secret", time.Minute, time.Hour), nil)

	rec := httptest.NewRecorder()
	h.DeleteEmpresa(rec, makeEmpresaDeleteRequest(t, uuid.New(), &auth.Claims{
		UsuarioID: usuarioID,
		EmpresaID: empresaID,
	}))

	require.Equal(t, http.StatusForbidden, rec.Code)
}

// TestDeleteEmpresaRejectsPlatformEmpresa impede apagar a empresa que abriga os
// super-admins (usuarios.empresa_id é NOT NULL).
func TestDeleteEmpresaRejectsPlatformEmpresa(t *testing.T) {
	usuarioID := uuid.New()
	empresaID := uuid.New()
	q := &mockQuerier{
		usuario: &querier.Usuario{ID: usuarioID, EmpresaID: empresaID, Ativo: true, IsPlatformAdmin: true},
		empresa: &querier.GetEmpresaRow{ID: empresaID, Nome: "Plataforma"},
	}
	h := NewHandler(q, auth.NewJWTManager("test-secret", time.Minute, time.Hour), nil)

	rec := httptest.NewRecorder()
	h.DeleteEmpresa(rec, makeEmpresaDeleteRequest(t, empresaID, &auth.Claims{
		UsuarioID: usuarioID,
		EmpresaID: empresaID,
	}))

	require.Equal(t, http.StatusConflict, rec.Code)
}
