package auth

import (
	"context"
	"testing"
	"time"

	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockAuthorizationQuerier implementa as interfaces necessárias para testar AuthorizationService
type mockAuthorizationQuerier struct {
	usuario            *querier.Usuario
	praca              *querier.Praca
	loja               *querier.Loja
	empresa            *querier.Empresa
	papeisPermissoes   []querier.GetUsuarioPapeisWithPermissoesRow
	pracasByUsuario    []querier.Praca
	pracasByLoja       []querier.Praca
	lojas              []querier.Loja
	usuarioPracaExists bool
	err                error
}

func (m *mockAuthorizationQuerier) GetUsuario(ctx context.Context, id uuid.UUID) (querier.Usuario, error) {
	if m.err != nil {
		return querier.Usuario{}, m.err
	}
	if m.usuario != nil && m.usuario.ID == id {
		return *m.usuario, nil
	}
	return querier.Usuario{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) GetPraca(ctx context.Context, id uuid.UUID) (querier.Praca, error) {
	if m.err != nil {
		return querier.Praca{}, m.err
	}
	if m.praca != nil && m.praca.ID == id {
		return *m.praca, nil
	}
	return querier.Praca{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) GetLoja(ctx context.Context, id uuid.UUID) (querier.Loja, error) {
	if m.err != nil {
		return querier.Loja{}, m.err
	}
	if m.loja != nil && m.loja.ID == id {
		return *m.loja, nil
	}
	// Also check the lojas slice
	for _, l := range m.lojas {
		if l.ID == id {
			return l, nil
		}
	}
	return querier.Loja{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) GetEmpresa(ctx context.Context, id uuid.UUID) (querier.GetEmpresaRow, error) {
	if m.err != nil {
		return querier.GetEmpresaRow{}, m.err
	}
	if m.empresa != nil && m.empresa.ID == id {
		return querier.GetEmpresaRow{
			ID:           m.empresa.ID,
			Nome:         m.empresa.Nome,
			Cnpj:         m.empresa.Cnpj,
			Codigo:       m.empresa.Codigo,
			Ativo:        m.empresa.Ativo,
			CriadoEm:     m.empresa.CriadoEm,
			AtualizadoEm: m.empresa.AtualizadoEm,
		}, nil
	}
	return querier.GetEmpresaRow{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) GetUsuarioPapeisWithPermissoes(ctx context.Context, usuarioID uuid.UUID) ([]querier.GetUsuarioPapeisWithPermissoesRow, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.papeisPermissoes, nil
}

func (m *mockAuthorizationQuerier) GetPapel(ctx context.Context, id uuid.UUID) (querier.Papei, error) {
	if m.err != nil {
		return querier.Papei{}, m.err
	}
	// Para testes, assumimos que o papel pertence à empresa correta se não houver erro
	var empresaID uuid.UUID
	if m.empresa != nil {
		empresaID = m.empresa.ID
	}
	return querier.Papei{ID: id, EmpresaID: empresaID}, nil
}

func (m *mockAuthorizationQuerier) CheckUsuarioPraca(ctx context.Context, arg querier.CheckUsuarioPracaParams) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	return m.usuarioPracaExists, nil
}

func (m *mockAuthorizationQuerier) ListPracasByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.Praca, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.pracasByUsuario, nil
}

func (m *mockAuthorizationQuerier) ListPracasAtivasByLoja(ctx context.Context, lojaID uuid.UUID) ([]querier.Praca, error) {
	return m.pracasByLoja, m.err
}

func (m *mockAuthorizationQuerier) ListPracasByLoja(ctx context.Context, arg querier.ListPracasByLojaParams) ([]querier.Praca, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.pracasByLoja, nil
}

func (m *mockAuthorizationQuerier) ListLojas(ctx context.Context, arg querier.ListLojasParams) ([]querier.Loja, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.lojas, nil
}

// Implementar métodos restantes da interface Querier (stubs)
func (m *mockAuthorizationQuerier) CreateEmpresa(ctx context.Context, arg querier.CreateEmpresaParams) (querier.CreateEmpresaRow, error) {
	return querier.CreateEmpresaRow{}, nil
}
func (m *mockAuthorizationQuerier) GetEmpresaByCNPJ(ctx context.Context, cnpj string) (querier.GetEmpresaByCNPJRow, error) {
	return querier.GetEmpresaByCNPJRow{}, nil
}
func (m *mockAuthorizationQuerier) GetEmpresaByCodigo(ctx context.Context, lower string) (querier.GetEmpresaByCodigoRow, error) {
	return querier.GetEmpresaByCodigoRow{}, nil
}
func (m *mockAuthorizationQuerier) ListEmpresas(ctx context.Context, arg querier.ListEmpresasParams) ([]querier.ListEmpresasRow, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) UpdateEmpresa(ctx context.Context, arg querier.UpdateEmpresaParams) (querier.UpdateEmpresaRow, error) {
	return querier.UpdateEmpresaRow{}, nil
}
func (m *mockAuthorizationQuerier) UpdateEmpresaAtivo(ctx context.Context, arg querier.UpdateEmpresaAtivoParams) (querier.UpdateEmpresaAtivoRow, error) {
	return querier.UpdateEmpresaAtivoRow{}, nil
}
func (m *mockAuthorizationQuerier) SetPlatformAdmin(ctx context.Context, arg querier.SetPlatformAdminParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) DeleteEmpresa(ctx context.Context, id uuid.UUID) error { return nil }
func (m *mockAuthorizationQuerier) GetUsuariosByEmail(ctx context.Context, lower string) ([]querier.GetUsuariosByEmailRow, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) CreateSessao(ctx context.Context, arg querier.CreateSessaoParams) (querier.Sesso, error) {
	return querier.Sesso{}, nil
}
func (m *mockAuthorizationQuerier) GetSessaoByJTI(ctx context.Context, jti string) (querier.Sesso, error) {
	return querier.Sesso{}, nil
}
func (m *mockAuthorizationQuerier) GetSessoesByUsuario(ctx context.Context, arg querier.GetSessoesByUsuarioParams) ([]querier.Sesso, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) RevogarSessao(ctx context.Context, arg querier.RevogarSessaoParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) RevogarTodasSessoesUsuario(ctx context.Context, usuarioID uuid.UUID) error {
	return nil
}
func (m *mockAuthorizationQuerier) DeleteSessoesExpiradas(ctx context.Context) error {
	return nil
}
func (m *mockAuthorizationQuerier) CreateLoja(ctx context.Context, arg querier.CreateLojaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockAuthorizationQuerier) GetLojaByCodigoAndEmpresa(ctx context.Context, arg querier.GetLojaByCodigoAndEmpresaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockAuthorizationQuerier) UpdateLoja(ctx context.Context, arg querier.UpdateLojaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockAuthorizationQuerier) DeleteLoja(ctx context.Context, arg querier.DeleteLojaParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) CreateUsuario(ctx context.Context, arg querier.CreateUsuarioParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockAuthorizationQuerier) GetUsuarioByEmail(ctx context.Context, arg querier.GetUsuarioByEmailParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockAuthorizationQuerier) GetUsuarioByEmailOnly(ctx context.Context, email string) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockAuthorizationQuerier) ListUsuarios(ctx context.Context, arg querier.ListUsuariosParams) ([]querier.Usuario, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) UpdateUsuario(ctx context.Context, arg querier.UpdateUsuarioParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockAuthorizationQuerier) UpdateUsuarioSenha(ctx context.Context, arg querier.UpdateUsuarioSenhaParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) RemovePapelByNomeFromUsuario(ctx context.Context, arg querier.RemovePapelByNomeFromUsuarioParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) DeleteUsuario(ctx context.Context, arg querier.DeleteUsuarioParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) CreatePapel(ctx context.Context, arg querier.CreatePapelParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockAuthorizationQuerier) GetPapelByNome(ctx context.Context, arg querier.GetPapelByNomeParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockAuthorizationQuerier) ListPapeis(ctx context.Context, arg querier.ListPapeisParams) ([]querier.Papei, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) UpdatePapel(ctx context.Context, arg querier.UpdatePapelParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockAuthorizationQuerier) DeletePapel(ctx context.Context, arg querier.DeletePapelParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) CreatePermissao(ctx context.Context, arg querier.CreatePermissaoParams) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockAuthorizationQuerier) GetPermissao(ctx context.Context, id uuid.UUID) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockAuthorizationQuerier) GetPermissaoByChave(ctx context.Context, chave string) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockAuthorizationQuerier) ListPermissoes(ctx context.Context, arg querier.ListPermissoesParams) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) GetPermissoesByPapel(ctx context.Context, papelID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) GetPermissoesByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) AddPermissaoToPapel(ctx context.Context, arg querier.AddPermissaoToPapelParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) RemovePermissaoFromPapel(ctx context.Context, arg querier.RemovePermissaoFromPapelParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) ListPermissoesByPapel(ctx context.Context, papelID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) AddPapelGlobalToUsuario(ctx context.Context, arg querier.AddPapelGlobalToUsuarioParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) AddPapelScopedToUsuario(ctx context.Context, arg querier.AddPapelScopedToUsuarioParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) RemovePapelFromUsuario(ctx context.Context, arg querier.RemovePapelFromUsuarioParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) ListPapeisByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.ListPapeisByUsuarioRow, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) CreatePraca(ctx context.Context, arg querier.CreatePracaParams) (querier.Praca, error) {
	return querier.Praca{}, nil
}
func (m *mockAuthorizationQuerier) GetPracaByLojaAndNome(ctx context.Context, arg querier.GetPracaByLojaAndNomeParams) (querier.Praca, error) {
	return querier.Praca{}, nil
}
func (m *mockAuthorizationQuerier) UpdatePraca(ctx context.Context, arg querier.UpdatePracaParams) (querier.Praca, error) {
	return querier.Praca{}, nil
}
func (m *mockAuthorizationQuerier) DeletePraca(ctx context.Context, arg querier.DeletePracaParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) CheckAllPracasRetiradas(ctx context.Context, ticketID uuid.UUID) (bool, error) {
	return false, nil
}
func (m *mockAuthorizationQuerier) CreateTicket(ctx context.Context, arg querier.CreateTicketParams) (querier.CreateTicketRow, error) {
	return querier.CreateTicketRow{}, nil
}
func (m *mockAuthorizationQuerier) GetTicketWithPracas(ctx context.Context, id uuid.UUID) (querier.GetTicketWithPracasRow, error) {
	return querier.GetTicketWithPracasRow{}, nil
}
func (m *mockAuthorizationQuerier) ListTicketsByLoja(ctx context.Context, arg querier.ListTicketsByLojaParams) ([]querier.ListTicketsByLojaRow, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) CountTicketsByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}
func (m *mockAuthorizationQuerier) ListTicketPracasByTicketIDs(ctx context.Context, ticketIDs []uuid.UUID) ([]querier.ListTicketPracasByTicketIDsRow, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) GetTicketHistoryByPraca(ctx context.Context, arg querier.GetTicketHistoryByPracaParams) ([]querier.GetTicketHistoryByPracaRow, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) GetTicket(ctx context.Context, id uuid.UUID) (querier.GetTicketRow, error) {
	return querier.GetTicketRow{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) GetTicketForUpdate(ctx context.Context, id uuid.UUID) (querier.GetTicketForUpdateRow, error) {
	return querier.GetTicketForUpdateRow{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) CancelTicket(ctx context.Context, id uuid.UUID) (querier.CancelTicketRow, error) {
	return querier.CancelTicketRow{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) FinalizeTicket(ctx context.Context, id uuid.UUID) (querier.FinalizeTicketRow, error) {
	return querier.FinalizeTicketRow{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) GetNextSenhaNumberTyped(ctx context.Context, arg querier.GetNextSenhaNumberTypedParams) (int32, error) {
	return 0, nil
}

func (m *mockAuthorizationQuerier) AcquireSenhaGenerationLock(ctx context.Context, hashtext string) error {
	return nil
}
func (m *mockAuthorizationQuerier) CreateTicketPraca(ctx context.Context, arg querier.CreateTicketPracaParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockAuthorizationQuerier) GetTicketPraca(ctx context.Context, arg querier.GetTicketPracaParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockAuthorizationQuerier) ListTicketPracasByTicket(ctx context.Context, ticketID uuid.UUID) ([]querier.TicketPraca, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) UpdateTicketPracaPronto(ctx context.Context, arg querier.UpdateTicketPracaProntoParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockAuthorizationQuerier) UpdateTicketPracaRechamar(ctx context.Context, arg querier.UpdateTicketPracaRechamarParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockAuthorizationQuerier) UpdateTicketPracaRetirar(ctx context.Context, arg querier.UpdateTicketPracaRetirarParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockAuthorizationQuerier) GetNextSenhaNumber(ctx context.Context, arg querier.GetNextSenhaNumberParams) (interface{}, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) GetPracasByIds(ctx context.Context, arg querier.GetPracasByIdsParams) ([]querier.Praca, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) GetChamadosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.GetChamadosByPracaRow, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) CreateUsuarioPraca(ctx context.Context, arg querier.CreateUsuarioPracaParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) DeleteUsuarioPracasByUsuario(ctx context.Context, usuarioID uuid.UUID) error {
	return nil
}
func (m *mockAuthorizationQuerier) DeleteUsuarioPraca(ctx context.Context, arg querier.DeleteUsuarioPracaParams) error {
	return nil
}
func (m *mockAuthorizationQuerier) GetUsuarioPraca(ctx context.Context, arg querier.GetUsuarioPracaParams) (querier.UsuarioPraca, error) {
	return querier.UsuarioPraca{}, nil
}
func (m *mockAuthorizationQuerier) CountUsuarioPracas(ctx context.Context, usuarioID uuid.UUID) (int64, error) {
	return 0, nil
}
func (m *mockAuthorizationQuerier) ListUsuarioPracasWithDetails(ctx context.Context, usuarioID uuid.UUID) ([]querier.ListUsuarioPracasWithDetailsRow, error) {
	return nil, nil
}
func (m *mockAuthorizationQuerier) ListUsuariosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.ListUsuariosByPracaRow, error) {
	return nil, nil
}

func (m *mockAuthorizationQuerier) GetOpenTicketForPracaByNumero(ctx context.Context, arg querier.GetOpenTicketForPracaByNumeroParams) (querier.GetOpenTicketForPracaByNumeroRow, error) {
	return querier.GetOpenTicketForPracaByNumeroRow{}, pgx.ErrNoRows
}

func (m *mockAuthorizationQuerier) CountActivePracasByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockAuthorizationQuerier) CountActiveTicketsByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockAuthorizationQuerier) CountActiveTicketPracasByPraca(ctx context.Context, pracaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockAuthorizationQuerier) GetLojaByCodigoAndEmpresaExclude(ctx context.Context, arg querier.GetLojaByCodigoAndEmpresaExcludeParams) (querier.Loja, error) {
	return querier.Loja{}, pgx.ErrNoRows
}

var _ querier.Querier = (*mockAuthorizationQuerier)(nil)

func makeUsuario(id, empresaID, lojaID uuid.UUID, ativo bool) *querier.Usuario {
	var lID pgtype.UUID
	if lojaID != uuid.Nil {
		lID = pgtype.UUID{Bytes: lojaID, Valid: true}
	}
	return &querier.Usuario{
		ID:           id,
		EmpresaID:    empresaID,
		LojaID:       lID,
		Nome:         "Test User",
		Email:        "test@example.com",
		SenhaHash:    "hash",
		Ativo:        ativo,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}
}

func makePraca(id, lojaID uuid.UUID, ativa bool) *querier.Praca {
	return &querier.Praca{
		ID:            id,
		LojaID:        lojaID,
		Nome:          "Praça Teste",
		Descricao:     pgtype.Text{Valid: false},
		Cor:           pgtype.Text{Valid: false},
		OrdemExibicao: 0,
		Ativa:         ativa,
		CriadoEm:      time.Now(),
		AtualizadoEm:  time.Now(),
	}
}

func makeLoja(id, empresaID uuid.UUID, ativo bool) *querier.Loja {
	return &querier.Loja{
		ID:           id,
		EmpresaID:    empresaID,
		Nome:         "Loja Teste",
		Codigo:       "TEST001",
		Ativo:        ativo,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}
}

func makeEmpresa(id uuid.UUID, ativo bool) *querier.Empresa {
	return &querier.Empresa{
		ID:           id,
		Nome:         "Empresa Teste",
		Cnpj:         "12.345.678/0001-90",
		Ativo:        ativo,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}
}

func makePapelPermissao(papelNome, permissaoChave string, lojaID uuid.UUID) querier.GetUsuarioPapeisWithPermissoesRow {
	var lID pgtype.UUID
	if lojaID != uuid.Nil {
		lID = pgtype.UUID{Bytes: lojaID, Valid: true}
	}
	papelID := uuid.New()
	return querier.GetUsuarioPapeisWithPermissoesRow{
		PapelID:        papelID,
		PapelNome:      papelNome,
		PermissaoChave: permissaoChave,
		LojaID:         lID,
	}
}

// ============================================================================
// TESTES: CanOperarPraca
// ============================================================================

func TestCanOperarPraca_AdminGlobal_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "empresa.gerenciar", uuid.Nil), // papel ADMIN global
		},
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.NoError(t, err)
	assert.True(t, result.Allowed)
	assert.True(t, result.IsAdminGlobal)
	assert.False(t, result.IsAdminLoja)
	assert.Equal(t, "admin global na empresa (papel ADMIN)", result.Reason)
}

func TestCanOperarPraca_AdminLoja_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "loja.gerenciar", lojaID), // papel ADMIN escopado na loja
		},
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.NoError(t, err)
	assert.True(t, result.Allowed)
	assert.False(t, result.IsAdminGlobal)
	assert.True(t, result.IsAdminLoja)
	assert.Equal(t, "admin de loja no escopo administrativo (papel ADMIN)", result.Reason)
}

func TestCanOperarPraca_Funcionario_TicketOperarGlobal_ComVinculo_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR", "ticket.operar", uuid.Nil), // ticket.operar global
		},
		usuarioPracaExists: true, // vínculo explícito
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.NoError(t, err)
	assert.True(t, result.Allowed)
	assert.False(t, result.IsAdminGlobal)
	assert.False(t, result.IsAdminLoja)
	assert.True(t, result.HasTicketOperarGlobal)
	assert.False(t, result.HasTicketOperarLoja)
	assert.True(t, result.HasExplicitLink)
	assert.Equal(t, "funcionario com ticket.operar no escopo alvo e vinculo explicito", result.Reason)
}

func TestCanOperarPraca_Funcionario_TicketOperarLoja_ComVinculo_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR_LOJA", "ticket.operar", lojaID), // ticket.operar na loja exata
		},
		usuarioPracaExists: true, // vínculo explícito
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.NoError(t, err)
	assert.True(t, result.Allowed)
	assert.False(t, result.HasTicketOperarGlobal)
	assert.True(t, result.HasTicketOperarLoja)
	assert.True(t, result.HasExplicitLink)
	assert.Equal(t, "funcionario com ticket.operar no escopo alvo e vinculo explicito", result.Reason)
}

func TestCanOperarPraca_Funcionario_TicketOperarOutraLoja_ComVinculo_Negado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	outraLojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR_OUTRA", "ticket.operar", outraLojaID), // ticket.operar em OUTRA loja
		},
		usuarioPracaExists: true, // vínculo explícito na praça alvo
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.False(t, result.HasTicketOperarGlobal)
	assert.False(t, result.HasTicketOperarLoja)
	// HasExplicitLink não é verificado pois a função retorna antes (sem permissão no escopo)
	assert.Equal(t, ErrSemPermissaoOperar, err)
	assert.Equal(t, "funcionario sem ticket.operar no escopo alvo (empresa ou loja da praca)", result.Reason)
}

func TestCanOperarPraca_NaoAdminComPermissaoAdministrativaIsolada_SemVinculo_Negado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			// Papel NÃO é ADMIN (nome diferente), mas tem permissão administrativa isolada
			makePapelPermissao("GERENTE_LOJA", "loja.gerenciar", uuid.Nil),
			// Também tem ticket.operar global
			makePapelPermissao("GERENTE_LOJA", "ticket.operar", uuid.Nil),
		},
		usuarioPracaExists: false, // sem vínculo explícito
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.False(t, result.IsAdminGlobal) // papel não se chama ADMIN
	assert.False(t, result.IsAdminLoja)
	assert.True(t, result.HasTicketOperarGlobal)
	assert.False(t, result.HasExplicitLink)
	assert.Equal(t, ErrSemVinculoPraca, err)
	assert.Equal(t, "funcionario sem vinculo explicito na praca", result.Reason)
}

func TestCanOperarPraca_Funcionario_SemTicketOperar_ComVinculo_Negado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("VIEWER", "ticket.visualizar", uuid.Nil), // sem ticket.operar
		},
		usuarioPracaExists: true,
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, ErrSemPermissaoOperar, err)
}

func TestCanOperarPraca_Funcionario_TicketOperarGlobal_SemVinculo_Negado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR", "ticket.operar", uuid.Nil),
		},
		usuarioPracaExists: false, // sem vínculo
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.True(t, result.HasTicketOperarGlobal)
	assert.False(t, result.HasExplicitLink)
	assert.Equal(t, ErrSemVinculoPraca, err)
}

func TestCanOperarPraca_AdminLoja_ForaEscopo_ComVinculo_NegadoComoAdmin_PermitidoComoFuncionario(t *testing.T) {
	// Admin de loja A tentando operar na loja B
	// Como admin, não tem acesso administrativo na loja B
	// Mas se tiver ticket.operar global + vínculo, pode operar como funcionário
	empresaID := uuid.New()
	lojaA := uuid.New()
	lojaB := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaB, true),
		loja:    makeLoja(lojaB, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("GERENTE_A", "loja.gerenciar", lojaA),  // admin na loja A
			makePapelPermissao("OPERADOR", "ticket.operar", uuid.Nil), // ticket.operar global
		},
		usuarioPracaExists: true, // vínculo na praça da loja B
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	// Deve ser permitido como funcionário (tem ticket.operar global + vínculo)
	require.NoError(t, err)
	assert.True(t, result.Allowed)
	assert.False(t, result.IsAdminGlobal)
	assert.False(t, result.IsAdminLoja)
	assert.True(t, result.HasTicketOperarGlobal)
	assert.True(t, result.HasExplicitLink)
	assert.Equal(t, "funcionario com ticket.operar no escopo alvo e vinculo explicito", result.Reason)
}

func TestCanOperarPraca_AdminLoja_ForaEscopo_SemTicketOperar_ComVinculo_Negado(t *testing.T) {
	// Admin de loja A tentando operar na loja B sem ticket.operar válido
	empresaID := uuid.New()
	lojaA := uuid.New()
	lojaB := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaB, true),
		loja:    makeLoja(lojaB, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("GERENTE_A", "loja.gerenciar", lojaA), // admin na loja A
			// sem ticket.operar
		},
		usuarioPracaExists: true,
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, ErrSemPermissaoOperar, err)
}

func TestCanOperarPraca_UsuarioLojaIdIncompativel_Negado(t *testing.T) {
	// Usuário com usuarios.loja_id = lojaA tentando operar na lojaB
	empresaID := uuid.New()
	lojaA := uuid.New()
	lojaB := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, lojaA, true), // restrito à lojaA
		praca:   makePraca(pracaID, lojaB, true),
		loja:    makeLoja(lojaB, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR", "ticket.operar", uuid.Nil),
		},
		usuarioPracaExists: true,
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, ErrLojaRestricao, err)
	assert.Equal(t, "usuario restrito a outra loja", result.Reason)
}

func TestCanOperarPraca_TentativaEntreEmpresas_Negado(t *testing.T) {
	empresaID := uuid.New()
	outraEmpresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, outraEmpresaID, true),
		empresa: makeEmpresa(outraEmpresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "empresa.gerenciar", uuid.Nil),
		},
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, ErrEmpresaDiferente, err)
}

func TestCanOperarPraca_UsuarioInativo_Negado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, false),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "empresa.gerenciar", uuid.Nil),
		},
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, ErrUsuarioInativo, err)
}

func TestCanOperarPraca_PracaInativa_Negado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, false),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "empresa.gerenciar", uuid.Nil),
		},
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, ErrPracaInativa, err)
}

func TestCanOperarPraca_LojaInativa_Negado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, false),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "empresa.gerenciar", uuid.Nil),
		},
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, ErrLojaInativa, err)
}

func TestCanOperarPraca_EmpresaInativa_Negado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		praca:   makePraca(pracaID, lojaID, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, false),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "empresa.gerenciar", uuid.Nil),
		},
	}

	svc := NewAuthorizationService(mockQ)
	result, err := svc.CanOperarPraca(context.Background(), usuarioID, pracaID)

	require.Error(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, ErrEmpresaInativa, err)
}

// ============================================================================
// TESTES: CanListPracasInLoja
// ============================================================================

func TestCanListPracasInLoja_AdminGlobal_ReturnsAll(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	praca1ID := uuid.New()
	praca2ID := uuid.New()
	usuarioID := uuid.New()

	praca1 := makePraca(praca1ID, lojaID, true)
	praca2 := makePraca(praca2ID, lojaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "empresa.gerenciar", uuid.Nil),
		},
		pracasByLoja: []querier.Praca{*praca1, *praca2},
	}

	svc := NewAuthorizationService(mockQ)
	pracas, err := svc.CanListPracasInLoja(context.Background(), usuarioID, lojaID)

	require.NoError(t, err)
	assert.Len(t, pracas, 2)
}

func TestCanListPracasInLoja_AdminLoja_ReturnsAll(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	praca1ID := uuid.New()
	praca2ID := uuid.New()
	usuarioID := uuid.New()

	praca1 := makePraca(praca1ID, lojaID, true)
	praca2 := makePraca(praca2ID, lojaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "loja.gerenciar", lojaID),
		},
		pracasByLoja: []querier.Praca{*praca1, *praca2},
	}

	svc := NewAuthorizationService(mockQ)
	pracas, err := svc.CanListPracasInLoja(context.Background(), usuarioID, lojaID)

	require.NoError(t, err)
	assert.Len(t, pracas, 2)
}

func TestCanListPracasInLoja_Funcionario_TicketOperarGlobal_ComVinculo_ReturnsVinculadas(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	praca1ID := uuid.New()
	usuarioID := uuid.New()

	praca1 := makePraca(praca1ID, lojaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR", "ticket.operar", uuid.Nil),
		},
		pracasByUsuario: []querier.Praca{*praca1}, // apenas praca1 vinculada
	}

	svc := NewAuthorizationService(mockQ)
	pracas, err := svc.CanListPracasInLoja(context.Background(), usuarioID, lojaID)

	require.NoError(t, err)
	assert.Len(t, pracas, 1)
	assert.Equal(t, praca1ID, pracas[0].ID)
}

func TestCanListPracasInLoja_Funcionario_TicketOperarLoja_ComVinculo_ReturnsVinculadas(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	praca1ID := uuid.New()
	usuarioID := uuid.New()

	praca1 := makePraca(praca1ID, lojaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR_LOJA", "ticket.operar", lojaID),
		},
		pracasByUsuario: []querier.Praca{*praca1},
	}

	svc := NewAuthorizationService(mockQ)
	pracas, err := svc.CanListPracasInLoja(context.Background(), usuarioID, lojaID)

	require.NoError(t, err)
	assert.Len(t, pracas, 1)
	assert.Equal(t, praca1ID, pracas[0].ID)
}

func TestCanListPracasInLoja_Funcionario_TicketOperarOutraLoja_ComVinculo_ReturnsEmpty(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	outraLojaID := uuid.New()
	praca1ID := uuid.New()
	usuarioID := uuid.New()

	praca1 := makePraca(praca1ID, lojaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR_OUTRA", "ticket.operar", outraLojaID),
		},
		pracasByUsuario: []querier.Praca{*praca1},
	}

	svc := NewAuthorizationService(mockQ)
	pracas, err := svc.CanListPracasInLoja(context.Background(), usuarioID, lojaID)

	require.NoError(t, err)
	assert.Empty(t, pracas)
}

func TestCanListPracasInLoja_Funcionario_SemTicketOperar_ComVinculo_ReturnsEmpty(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	praca1ID := uuid.New()
	usuarioID := uuid.New()

	praca1 := makePraca(praca1ID, lojaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("VIEWER", "ticket.visualizar", uuid.Nil),
		},
		pracasByUsuario: []querier.Praca{*praca1},
	}

	svc := NewAuthorizationService(mockQ)
	pracas, err := svc.CanListPracasInLoja(context.Background(), usuarioID, lojaID)

	require.NoError(t, err)
	assert.Empty(t, pracas)
}

func TestCanListPracasInLoja_UsuarioLojaIdIncompativel_ReturnsEmpty(t *testing.T) {
	empresaID := uuid.New()
	lojaA := uuid.New()
	lojaB := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, lojaA, true), // restrito à lojaA
		loja:    makeLoja(lojaB, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR", "ticket.operar", uuid.Nil),
		},
	}

	svc := NewAuthorizationService(mockQ)
	pracas, err := svc.CanListPracasInLoja(context.Background(), usuarioID, lojaB)

	require.NoError(t, err)
	assert.Empty(t, pracas)
}

func TestCanListPracasInLoja_SemPermissao_ReturnsEmpty(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		loja:    makeLoja(lojaID, empresaID, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("VIEWER", "ticket.visualizar", uuid.Nil),
		},
	}

	svc := NewAuthorizationService(mockQ)
	pracas, err := svc.CanListPracasInLoja(context.Background(), usuarioID, lojaID)

	require.NoError(t, err)
	assert.Empty(t, pracas)
}

// ============================================================================
// TESTES: CanListLojas
// ============================================================================

func TestCanListLojas_AdminGlobal_ReturnsAll(t *testing.T) {
	empresaID := uuid.New()
	loja1ID := uuid.New()
	loja2ID := uuid.New()
	usuarioID := uuid.New()

	loja1 := makeLoja(loja1ID, empresaID, true)
	loja2 := makeLoja(loja2ID, empresaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "empresa.gerenciar", uuid.Nil),
		},
		lojas: []querier.Loja{*loja1, *loja2},
	}

	svc := NewAuthorizationService(mockQ)
	lojas, err := svc.CanListLojas(context.Background(), usuarioID)

	require.NoError(t, err)
	assert.Len(t, lojas, 2)
}

func TestCanListLojas_AdminLoja_ReturnsOnlyEscopo(t *testing.T) {
	empresaID := uuid.New()
	loja1ID := uuid.New()
	loja2ID := uuid.New()
	usuarioID := uuid.New()

	loja1 := makeLoja(loja1ID, empresaID, true)
	loja2 := makeLoja(loja2ID, empresaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("ADMIN", "loja.gerenciar", loja1ID),
		},
		lojas: []querier.Loja{*loja1, *loja2},
	}

	svc := NewAuthorizationService(mockQ)
	lojas, err := svc.CanListLojas(context.Background(), usuarioID)

	require.NoError(t, err)
	assert.Len(t, lojas, 1)
	assert.Equal(t, loja1ID, lojas[0].ID)
}

func TestCanListLojas_Funcionario_TicketOperarGlobal_ReturnsAll(t *testing.T) {
	empresaID := uuid.New()
	loja1ID := uuid.New()
	loja2ID := uuid.New()
	usuarioID := uuid.New()

	loja1 := makeLoja(loja1ID, empresaID, true)
	loja2 := makeLoja(loja2ID, empresaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR", "ticket.operar", uuid.Nil),
		},
		lojas: []querier.Loja{*loja1, *loja2},
		pracasByUsuario: []querier.Praca{
			{ID: uuid.New(), LojaID: loja1ID, Nome: "P1", Ativa: true},
			{ID: uuid.New(), LojaID: loja2ID, Nome: "P2", Ativa: true},
		},
	}

	svc := NewAuthorizationService(mockQ)
	lojas, err := svc.CanListLojas(context.Background(), usuarioID)

	require.NoError(t, err)
	assert.Len(t, lojas, 2)
}

func TestCanListLojas_Funcionario_TicketOperarLoja_ReturnsOnlyEscopo(t *testing.T) {
	empresaID := uuid.New()
	loja1ID := uuid.New()
	loja2ID := uuid.New()
	usuarioID := uuid.New()

	loja1 := makeLoja(loja1ID, empresaID, true)
	loja2 := makeLoja(loja2ID, empresaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR_LOJA", "ticket.operar", loja1ID),
		},
		lojas: []querier.Loja{*loja1, *loja2},
		pracasByUsuario: []querier.Praca{
			{ID: uuid.New(), LojaID: loja1ID, Nome: "P1", Ativa: true},
		},
	}

	svc := NewAuthorizationService(mockQ)
	lojas, err := svc.CanListLojas(context.Background(), usuarioID)

	require.NoError(t, err)
	assert.Len(t, lojas, 1)
	assert.Equal(t, loja1ID, lojas[0].ID)
}

func TestCanListLojas_Funcionario_TicketOperarOutraLoja_ReturnsEmpty(t *testing.T) {
	empresaID := uuid.New()
	loja1ID := uuid.New()
	loja2ID := uuid.New()
	usuarioID := uuid.New()

	loja1 := makeLoja(loja1ID, empresaID, true)
	loja2 := makeLoja(loja2ID, empresaID, true)

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("OPERADOR_OUTRA", "ticket.operar", loja2ID), // ticket.operar na loja2
		},
		lojas: []querier.Loja{*loja1, *loja2},
		// Sem pracasByUsuario: funcionário sem vínculo não deve ver nenhuma loja
	}

	svc := NewAuthorizationService(mockQ)
	lojas, err := svc.CanListLojas(context.Background(), usuarioID)

	require.NoError(t, err)
	assert.Empty(t, lojas)
}

func TestCanListLojas_SemPermissao_ReturnsEmpty(t *testing.T) {
	empresaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockAuthorizationQuerier{
		usuario: makeUsuario(usuarioID, empresaID, uuid.Nil, true),
		empresa: makeEmpresa(empresaID, true),
		papeisPermissoes: []querier.GetUsuarioPapeisWithPermissoesRow{
			makePapelPermissao("VIEWER", "ticket.visualizar", uuid.Nil),
		},
	}

	svc := NewAuthorizationService(mockQ)
	lojas, err := svc.CanListLojas(context.Background(), usuarioID)

	require.NoError(t, err)
	assert.Empty(t, lojas)
}
