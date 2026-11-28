package auth

import (
	"context"
	"testing"

	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAuthorizeLojaRead_ActivityIsCheckedByCallers documenta a decisão do 5.16:
// AuthorizeLojaRead valida apenas escopo/empresa (leitura administrativa de
// loja inativa continua possível para reativá-la). A atividade é verificada
// pelos fluxos que exigem loja ativa: AuthorizePainelRead, CanOperarPraca e os
// handlers de escrita.
func TestAuthorizeLojaRead_ActivityIsCheckedByCallers(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: &querier.Usuario{
			ID:        usuarioID,
			EmpresaID: empresaID,
			Ativo:     true,
			LojaID:    pgtype.UUID{Valid: false},
		},
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Loja Inativa",
			Codigo:    "INATIVA",
			Ativo:     false,
		},
		empresa: &querier.Empresa{ID: empresaID, Nome: "Empresa", Ativo: true},
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			{PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "ticket.gerenciar"},
		},
	}
	svc := NewAuthorizationService(mockQ)

	loja, err := svc.AuthorizeLojaRead(context.Background(), usuarioID, lojaID, "ticket.gerenciar")
	require.NoError(t, err)
	assert.Equal(t, lojaID, loja.ID)
	assert.False(t, loja.Ativo, "AuthorizeLojaRead não deve filtrar por atividade")

	_, err = svc.AuthorizePainelRead(context.Background(), usuarioID, lojaID)
	assert.ErrorIs(t, err, ErrLojaInativa, "AuthorizePainelRead deve exigir loja ativa")
}
