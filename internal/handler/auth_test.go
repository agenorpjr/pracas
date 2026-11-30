package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"
)

type mockQuerier struct {
	usuario *querier.Usuario
	empresa *querier.GetEmpresaRow
	err     error
}

func (m *mockQuerier) GetUsuarioByEmailOnly(ctx context.Context, email string) (querier.Usuario, error) {
	if m.err != nil {
		return querier.Usuario{}, m.err
	}
	return *m.usuario, nil
}

func (m *mockQuerier) GetUsuariosByEmail(ctx context.Context, lower string) ([]querier.GetUsuariosByEmailRow, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.usuario != nil {
		return []querier.GetUsuariosByEmailRow{
			{
				ID:              m.usuario.ID,
				EmpresaID:       m.usuario.EmpresaID,
				LojaID:          m.usuario.LojaID,
				Nome:            m.usuario.Nome,
				Email:           m.usuario.Email,
				SenhaHash:       m.usuario.SenhaHash,
				Ativo:           m.usuario.Ativo,
				CriadoEm:        m.usuario.CriadoEm,
				AtualizadoEm:    m.usuario.AtualizadoEm,
				IsPlatformAdmin: m.usuario.IsPlatformAdmin,
				EmpresaCodigo:   "demo",
			},
		}, nil
	}
	return nil, pgx.ErrNoRows
}

func (m *mockQuerier) GetUsuarioPapeisWithPermissoes(ctx context.Context, usuarioID uuid.UUID) ([]querier.GetUsuarioPapeisWithPermissoesRow, error) {
	return []querier.GetUsuarioPapeisWithPermissoesRow{
		{
			PapelNome:      "ADMIN",
			PermissaoChave: "empresa.gerenciar",
		},
		{
			PapelNome:      "ADMIN",
			PermissaoChave: "usuario.gerenciar",
		},
	}, nil
}

func (m *mockQuerier) GetUsuario(ctx context.Context, id uuid.UUID) (querier.Usuario, error) {
	if m.err != nil {
		return querier.Usuario{}, m.err
	}
	return *m.usuario, nil
}

// Implement all required methods from Querier interface
func (m *mockQuerier) CreateEmpresa(ctx context.Context, arg querier.CreateEmpresaParams) (querier.CreateEmpresaRow, error) {
	return querier.CreateEmpresaRow{}, nil
}
func (m *mockQuerier) GetEmpresa(ctx context.Context, id uuid.UUID) (querier.GetEmpresaRow, error) {
	if m.empresa != nil {
		return *m.empresa, nil
	}
	return querier.GetEmpresaRow{}, nil
}
func (m *mockQuerier) GetEmpresaByCNPJ(ctx context.Context, cnpj string) (querier.GetEmpresaByCNPJRow, error) {
	return querier.GetEmpresaByCNPJRow{}, nil
}
func (m *mockQuerier) GetEmpresaByCodigo(ctx context.Context, lower string) (querier.GetEmpresaByCodigoRow, error) {
	return querier.GetEmpresaByCodigoRow{}, nil
}
func (m *mockQuerier) ListEmpresas(ctx context.Context, arg querier.ListEmpresasParams) ([]querier.ListEmpresasRow, error) {
	return nil, nil
}
func (m *mockQuerier) UpdateEmpresa(ctx context.Context, arg querier.UpdateEmpresaParams) (querier.UpdateEmpresaRow, error) {
	return querier.UpdateEmpresaRow{}, nil
}
func (m *mockQuerier) UpdateEmpresaAtivo(ctx context.Context, arg querier.UpdateEmpresaAtivoParams) (querier.UpdateEmpresaAtivoRow, error) {
	return querier.UpdateEmpresaAtivoRow{}, nil
}
func (m *mockQuerier) SetPlatformAdmin(ctx context.Context, arg querier.SetPlatformAdminParams) error {
	return nil
}
func (m *mockQuerier) DeleteEmpresa(ctx context.Context, id uuid.UUID) error { return nil }
func (m *mockQuerier) CreateSessao(ctx context.Context, arg querier.CreateSessaoParams) (querier.Sesso, error) {
	return querier.Sesso{}, nil
}
func (m *mockQuerier) GetSessaoByJTI(ctx context.Context, jti string) (querier.Sesso, error) {
	return querier.Sesso{}, nil
}
func (m *mockQuerier) GetSessoesByUsuario(ctx context.Context, arg querier.GetSessoesByUsuarioParams) ([]querier.Sesso, error) {
	return nil, nil
}
func (m *mockQuerier) RevogarSessao(ctx context.Context, arg querier.RevogarSessaoParams) error {
	return nil
}
func (m *mockQuerier) RevogarTodasSessoesUsuario(ctx context.Context, usuarioID uuid.UUID) error {
	return nil
}
func (m *mockQuerier) DeleteSessoesExpiradas(ctx context.Context) error {
	return nil
}
func (m *mockQuerier) CreateLoja(ctx context.Context, arg querier.CreateLojaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockQuerier) GetLoja(ctx context.Context, id uuid.UUID) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockQuerier) GetLojaByCodigoAndEmpresa(ctx context.Context, arg querier.GetLojaByCodigoAndEmpresaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockQuerier) ListLojas(ctx context.Context, arg querier.ListLojasParams) ([]querier.Loja, error) {
	return nil, nil
}
func (m *mockQuerier) UpdateLoja(ctx context.Context, arg querier.UpdateLojaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockQuerier) DeleteLoja(ctx context.Context, arg querier.DeleteLojaParams) error { return nil }
func (m *mockQuerier) CreateUsuario(ctx context.Context, arg querier.CreateUsuarioParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockQuerier) GetUsuarioByEmail(ctx context.Context, arg querier.GetUsuarioByEmailParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockQuerier) ListUsuarios(ctx context.Context, arg querier.ListUsuariosParams) ([]querier.Usuario, error) {
	return nil, nil
}
func (m *mockQuerier) UpdateUsuario(ctx context.Context, arg querier.UpdateUsuarioParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockQuerier) UpdateUsuarioSenha(ctx context.Context, arg querier.UpdateUsuarioSenhaParams) error {
	return nil
}
func (m *mockQuerier) RemovePapelByNomeFromUsuario(ctx context.Context, arg querier.RemovePapelByNomeFromUsuarioParams) error {
	return nil
}
func (m *mockQuerier) DeleteUsuario(ctx context.Context, arg querier.DeleteUsuarioParams) error {
	return nil
}
func (m *mockQuerier) CreatePapel(ctx context.Context, arg querier.CreatePapelParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockQuerier) GetPapel(ctx context.Context, id uuid.UUID) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockQuerier) GetPapelByNome(ctx context.Context, arg querier.GetPapelByNomeParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockQuerier) ListPapeis(ctx context.Context, arg querier.ListPapeisParams) ([]querier.Papei, error) {
	return nil, nil
}
func (m *mockQuerier) UpdatePapel(ctx context.Context, arg querier.UpdatePapelParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockQuerier) DeletePapel(ctx context.Context, arg querier.DeletePapelParams) error {
	return nil
}
func (m *mockQuerier) CreatePermissao(ctx context.Context, arg querier.CreatePermissaoParams) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockQuerier) GetPermissao(ctx context.Context, id uuid.UUID) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockQuerier) GetPermissaoByChave(ctx context.Context, chave string) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockQuerier) ListPermissoes(ctx context.Context, arg querier.ListPermissoesParams) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockQuerier) GetPermissoesByPapel(ctx context.Context, papelID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockQuerier) GetPermissoesByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockQuerier) AddPermissaoToPapel(ctx context.Context, arg querier.AddPermissaoToPapelParams) error {
	return nil
}
func (m *mockQuerier) RemovePermissaoFromPapel(ctx context.Context, arg querier.RemovePermissaoFromPapelParams) error {
	return nil
}
func (m *mockQuerier) ListPermissoesByPapel(ctx context.Context, papelID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockQuerier) AddPapelGlobalToUsuario(ctx context.Context, arg querier.AddPapelGlobalToUsuarioParams) error {
	return nil
}
func (m *mockQuerier) AddPapelScopedToUsuario(ctx context.Context, arg querier.AddPapelScopedToUsuarioParams) error {
	return nil
}
func (m *mockQuerier) RemovePapelFromUsuario(ctx context.Context, arg querier.RemovePapelFromUsuarioParams) error {
	return nil
}
func (m *mockQuerier) ListPapeisByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.ListPapeisByUsuarioRow, error) {
	return nil, nil
}
func (m *mockQuerier) CreatePraca(ctx context.Context, arg querier.CreatePracaParams) (querier.Praca, error) {
	return querier.Praca{}, nil
}
func (m *mockQuerier) GetPraca(ctx context.Context, id uuid.UUID) (querier.Praca, error) {
	return querier.Praca{}, nil
}
func (m *mockQuerier) GetPracaByLojaAndNome(ctx context.Context, arg querier.GetPracaByLojaAndNomeParams) (querier.Praca, error) {
	return querier.Praca{}, nil
}
func (m *mockQuerier) ListPracasByLoja(ctx context.Context, arg querier.ListPracasByLojaParams) ([]querier.Praca, error) {
	return nil, nil
}

func (m *mockQuerier) ListPracasAtivasByLoja(ctx context.Context, lojaID uuid.UUID) ([]querier.Praca, error) {
	return nil, nil
}
func (m *mockQuerier) UpdatePraca(ctx context.Context, arg querier.UpdatePracaParams) (querier.Praca, error) {
	return querier.Praca{}, nil
}
func (m *mockQuerier) DeletePraca(ctx context.Context, arg querier.DeletePracaParams) error {
	return nil
}

func (m *mockQuerier) CheckAllPracasRetiradas(ctx context.Context, ticketID uuid.UUID) (bool, error) {
	return false, nil
}

func (m *mockQuerier) CreateTicket(ctx context.Context, arg querier.CreateTicketParams) (querier.CreateTicketRow, error) {
	return querier.CreateTicketRow{}, nil
}
func (m *mockQuerier) GetTicket(ctx context.Context, id uuid.UUID) (querier.GetTicketRow, error) {
	return querier.GetTicketRow{}, nil
}
func (m *mockQuerier) GetTicketWithPracas(ctx context.Context, id uuid.UUID) (querier.GetTicketWithPracasRow, error) {
	return querier.GetTicketWithPracasRow{}, nil
}
func (m *mockQuerier) ListTicketsByLoja(ctx context.Context, arg querier.ListTicketsByLojaParams) ([]querier.ListTicketsByLojaRow, error) {
	return nil, nil
}
func (m *mockQuerier) CountTicketsByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}
func (m *mockQuerier) ListTicketPracasByTicketIDs(ctx context.Context, ticketIDs []uuid.UUID) ([]querier.ListTicketPracasByTicketIDsRow, error) {
	return nil, nil
}
func (m *mockQuerier) GetTicketHistoryByPraca(ctx context.Context, arg querier.GetTicketHistoryByPracaParams) ([]querier.GetTicketHistoryByPracaRow, error) {
	return nil, nil
}
func (m *mockQuerier) GetTicketForUpdate(ctx context.Context, id uuid.UUID) (querier.GetTicketForUpdateRow, error) {
	return querier.GetTicketForUpdateRow{}, pgx.ErrNoRows
}

func (m *mockQuerier) CancelTicket(ctx context.Context, id uuid.UUID) (querier.CancelTicketRow, error) {
	return querier.CancelTicketRow{}, pgx.ErrNoRows
}

func (m *mockQuerier) FinalizeTicket(ctx context.Context, id uuid.UUID) (querier.FinalizeTicketRow, error) {
	return querier.FinalizeTicketRow{}, pgx.ErrNoRows
}

func (m *mockQuerier) GetNextSenhaNumberTyped(ctx context.Context, arg querier.GetNextSenhaNumberTypedParams) (int32, error) {
	return 0, nil
}

func (m *mockQuerier) AcquireSenhaGenerationLock(ctx context.Context, hashtext string) error {
	return nil
}
func (m *mockQuerier) CreateTicketPraca(ctx context.Context, arg querier.CreateTicketPracaParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockQuerier) GetTicketPraca(ctx context.Context, arg querier.GetTicketPracaParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockQuerier) ListTicketPracasByTicket(ctx context.Context, ticketID uuid.UUID) ([]querier.TicketPraca, error) {
	return nil, nil
}
func (m *mockQuerier) UpdateTicketPracaPronto(ctx context.Context, arg querier.UpdateTicketPracaProntoParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockQuerier) UpdateTicketPracaRechamar(ctx context.Context, arg querier.UpdateTicketPracaRechamarParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockQuerier) UpdateTicketPracaRetirar(ctx context.Context, arg querier.UpdateTicketPracaRetirarParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockQuerier) GetNextSenhaNumber(ctx context.Context, arg querier.GetNextSenhaNumberParams) (interface{}, error) {
	return nil, nil
}
func (m *mockQuerier) GetPracasByIds(ctx context.Context, arg querier.GetPracasByIdsParams) ([]querier.Praca, error) {
	return nil, nil
}
func (m *mockQuerier) GetChamadosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.GetChamadosByPracaRow, error) {
	return nil, nil
}

func (m *mockQuerier) CheckUsuarioPraca(ctx context.Context, arg querier.CheckUsuarioPracaParams) (bool, error) {
	return false, nil
}

func (m *mockQuerier) CreateUsuarioPraca(ctx context.Context, arg querier.CreateUsuarioPracaParams) error {
	return nil
}
func (m *mockQuerier) DeleteUsuarioPracasByUsuario(ctx context.Context, usuarioID uuid.UUID) error {
	return nil
}

func (m *mockQuerier) DeleteUsuarioPraca(ctx context.Context, arg querier.DeleteUsuarioPracaParams) error {
	return nil
}

func (m *mockQuerier) GetUsuarioPraca(ctx context.Context, arg querier.GetUsuarioPracaParams) (querier.UsuarioPraca, error) {
	return querier.UsuarioPraca{}, nil
}

func (m *mockQuerier) CountUsuarioPracas(ctx context.Context, usuarioID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockQuerier) ListUsuarioPracasWithDetails(ctx context.Context, usuarioID uuid.UUID) ([]querier.ListUsuarioPracasWithDetailsRow, error) {
	return nil, nil
}

func (m *mockQuerier) ListUsuariosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.ListUsuariosByPracaRow, error) {
	return nil, nil
}

func (m *mockQuerier) ListPracasByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.Praca, error) {
	return nil, nil
}

func (m *mockQuerier) GetOpenTicketForPracaByNumero(ctx context.Context, arg querier.GetOpenTicketForPracaByNumeroParams) (querier.GetOpenTicketForPracaByNumeroRow, error) {
	return querier.GetOpenTicketForPracaByNumeroRow{}, pgx.ErrNoRows
}

func (m *mockQuerier) CountActivePracasByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockQuerier) CountActiveTicketsByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockQuerier) CountActiveTicketPracasByPraca(ctx context.Context, pracaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockQuerier) GetLojaByCodigoAndEmpresaExclude(ctx context.Context, arg querier.GetLojaByCodigoAndEmpresaExcludeParams) (querier.Loja, error) {
	return querier.Loja{}, pgx.ErrNoRows
}

var _ querier.Querier = (*mockQuerier)(nil)

func TestLogin_InactiveUser_Returns401(t *testing.T) {
	// Setup
	senhaHash, _ := bcrypt.GenerateFromPassword([]byte("senha123"), bcrypt.DefaultCost)
	usuario := &querier.Usuario{
		ID:           uuid.New(),
		EmpresaID:    uuid.New(),
		LojaID:       pgtype.UUID{Valid: false},
		Nome:         "Test User",
		Email:        "test@example.com",
		SenhaHash:    string(senhaHash),
		Ativo:        false, // INACTIVE USER
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}

	mockQ := &mockQuerier{usuario: usuario}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	h := NewHandler(mockQ, jwtManager, nil)

	// Create request
	reqBody := `{"email":"test@example.com","senha":"senha123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	// Execute
	h.Login(w, req)

	// Assert
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 for inactive user, got %d", w.Code)
	}
}

func TestLogin_ActiveUser_ReturnsTokenAndDates(t *testing.T) {
	// Setup
	senhaHash, _ := bcrypt.GenerateFromPassword([]byte("senha123"), bcrypt.DefaultCost)
	now := time.Now()
	usuario := &querier.Usuario{
		ID:              uuid.New(),
		EmpresaID:       uuid.New(),
		LojaID:          pgtype.UUID{Valid: false},
		Nome:            "Test User",
		Email:           "test@example.com",
		SenhaHash:       string(senhaHash),
		Ativo:           true,
		IsPlatformAdmin: true,
		CriadoEm:        now,
		AtualizadoEm:    now,
	}

	mockQ := &mockQuerier{usuario: usuario}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	h := NewHandler(mockQ, jwtManager, nil)

	// Create request
	reqBody := `{"email":"test@example.com","senha":"senha123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	// Execute
	h.Login(w, req)

	// Assert
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200 for active user, got %d", w.Code)
		return
	}

	var response LoginResponse
	if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if response.AccessToken == "" {
		t.Error("Expected access_token to be present")
	}
	if response.RefreshToken == "" {
		t.Error("Expected refresh_token to be present")
	}

	if !response.Usuario.IsPlatformAdmin {
		t.Error("Expected is_platform_admin to be exposed in the login response")
	}

	if response.Usuario.CriadoEm == "" {
		t.Error("Expected criado_em to be present in response")
	}

	if response.Usuario.AtualizadoEm == "" {
		t.Error("Expected atualizado_em to be present in response")
	}

	// Validate ISO 8601 format
	if _, err := time.Parse(time.RFC3339, response.Usuario.CriadoEm); err != nil {
		t.Errorf("criado_em is not valid RFC3339: %v", err)
	}

	if _, err := time.Parse(time.RFC3339, response.Usuario.AtualizadoEm); err != nil {
		t.Errorf("atualizado_em is not valid RFC3339: %v", err)
	}
}
