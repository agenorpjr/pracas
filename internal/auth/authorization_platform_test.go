package auth

import (
	"context"
	"testing"

	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestAuthorizePlatformAdmin cobre a autorização do super-admin de plataforma
// (cross-tenant), usada para criar/listar empresas e o admin de cada empresa.
func TestAuthorizePlatformAdmin(t *testing.T) {
	usuarioID := uuid.New()
	empresaID := uuid.New()

	t.Run("platform admin ativo é autorizado", func(t *testing.T) {
		q := &mockAuthorizationQuerier{
			usuario: &querier.Usuario{ID: usuarioID, EmpresaID: empresaID, Ativo: true, IsPlatformAdmin: true},
		}
		svc := NewAuthorizationService(q)
		require.NoError(t, svc.AuthorizePlatformAdmin(context.Background(), usuarioID))
	})

	t.Run("usuário comum é rejeitado", func(t *testing.T) {
		q := &mockAuthorizationQuerier{
			usuario: &querier.Usuario{ID: usuarioID, EmpresaID: empresaID, Ativo: true, IsPlatformAdmin: false},
		}
		svc := NewAuthorizationService(q)
		require.ErrorIs(t, svc.AuthorizePlatformAdmin(context.Background(), usuarioID), ErrSemPermissaoPlataforma)
	})

	t.Run("platform admin inativo é rejeitado", func(t *testing.T) {
		q := &mockAuthorizationQuerier{
			usuario: &querier.Usuario{ID: usuarioID, EmpresaID: empresaID, Ativo: false, IsPlatformAdmin: true},
		}
		svc := NewAuthorizationService(q)
		require.ErrorIs(t, svc.AuthorizePlatformAdmin(context.Background(), usuarioID), ErrSemPermissaoPlataforma)
	})

	t.Run("usuário inexistente é rejeitado", func(t *testing.T) {
		q := &mockAuthorizationQuerier{}
		svc := NewAuthorizationService(q)
		require.ErrorIs(t, svc.AuthorizePlatformAdmin(context.Background(), usuarioID), ErrSemPermissaoPlataforma)
	})
}
