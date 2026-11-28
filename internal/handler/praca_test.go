package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"
)

type mockPracaQuerier struct {
	empresaID           uuid.UUID
	lojaID              uuid.UUID
	usuarioID           uuid.UUID
	praca               *querier.Praca
	pracas              []querier.Praca
	loja                *querier.Loja
	err                 error
	hasPermissao        bool
	usuario             *querier.Usuario
	permissionRows      []querier.GetUsuarioPapeisWithPermissoesRow
	permissionRowsSet   bool
	permissionErr       error
	permissionCalls     int
	lojaErr             error
	duplicateCheckPraca *querier.Praca // For testing duplicate nome
}

func (m *mockPracaQuerier) GetUsuarioByEmailOnly(ctx context.Context, email string) (querier.Usuario, error) {
	if m.err != nil {
		return querier.Usuario{}, m.err
	}
	return querier.Usuario{
		ID:           m.usuarioID,
		EmpresaID:    m.empresaID,
		LojaID:       pgtype.UUID{Valid: false},
		Nome:         "Test User",
		Email:        email,
		SenhaHash:    "hash",
		Ativo:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}, nil
}

func (m *mockPracaQuerier) GetUsuarioPapeisWithPermissoes(ctx context.Context, usuarioID uuid.UUID) ([]querier.GetUsuarioPapeisWithPermissoesRow, error) {
	m.permissionCalls++
	if m.permissionErr != nil {
		return nil, m.permissionErr
	}
	if m.permissionRowsSet {
		return m.permissionRows, nil
	}
	if m.hasPermissao {
		return []querier.GetUsuarioPapeisWithPermissoesRow{
			{PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "praca.gerenciar"},
			{PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "loja.gerenciar"},
		}, nil
	}
	return []querier.GetUsuarioPapeisWithPermissoesRow{}, nil
}

func (m *mockPracaQuerier) GetUsuario(ctx context.Context, id uuid.UUID) (querier.Usuario, error) {
	if m.err != nil {
		return querier.Usuario{}, m.err
	}
	if m.usuario != nil {
		return *m.usuario, nil
	}
	return querier.Usuario{
		ID:           m.usuarioID,
		EmpresaID:    m.empresaID,
		LojaID:       pgtype.UUID{Valid: false},
		Nome:         "Test User",
		Email:        "test@example.com",
		SenhaHash:    "hash",
		Ativo:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}, nil
}

func (m *mockPracaQuerier) GetLoja(ctx context.Context, id uuid.UUID) (querier.Loja, error) {
	if m.lojaErr != nil {
		return querier.Loja{}, m.lojaErr
	}
	if m.loja != nil && m.loja.ID == id {
		return *m.loja, nil
	}
	if m.lojaID != uuid.Nil && id == m.lojaID {
		return querier.Loja{
			ID:           m.lojaID,
			EmpresaID:    m.empresaID,
			Nome:         "Test Loja",
			Codigo:       "TEST001",
			Ativo:        true,
			CriadoEm:     time.Now(),
			AtualizadoEm: time.Now(),
		}, nil
	}
	return querier.Loja{}, pgx.ErrNoRows
}

func (m *mockPracaQuerier) CreatePraca(ctx context.Context, arg querier.CreatePracaParams) (querier.Praca, error) {
	if m.err != nil {
		return querier.Praca{}, m.err
	}
	now := time.Now()
	praca := querier.Praca{
		ID:            uuid.New(),
		LojaID:        arg.LojaID,
		Nome:          arg.Nome,
		Descricao:     arg.Descricao,
		Cor:           arg.Cor,
		OrdemExibicao: arg.OrdemExibicao,
		Ativa:         arg.Ativa,
		CriadoEm:      now,
		AtualizadoEm:  now,
	}
	m.praca = &praca
	return praca, nil
}

func (m *mockPracaQuerier) GetPracaByLojaAndNome(ctx context.Context, arg querier.GetPracaByLojaAndNomeParams) (querier.Praca, error) {
	// Check for duplicate check first (used in update tests)
	if m.duplicateCheckPraca != nil && m.duplicateCheckPraca.LojaID == arg.LojaID && m.duplicateCheckPraca.Nome == arg.Nome {
		return *m.duplicateCheckPraca, nil
	}
	// Check existing praca
	if m.praca != nil && m.praca.LojaID == arg.LojaID && m.praca.Nome == arg.Nome {
		return *m.praca, nil
	}
	return querier.Praca{}, pgx.ErrNoRows
}

func (m *mockPracaQuerier) ListPracasByLoja(ctx context.Context, arg querier.ListPracasByLojaParams) ([]querier.Praca, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.pracas != nil {
		return m.pracas, nil
	}
	if m.praca != nil && m.praca.LojaID == arg.LojaID {
		return []querier.Praca{*m.praca}, nil
	}
	return []querier.Praca{}, nil
}

func (m *mockPracaQuerier) ListPracasAtivasByLoja(ctx context.Context, lojaID uuid.UUID) ([]querier.Praca, error) {
	return m.pracas, m.err
}

func (m *mockPracaQuerier) GetPraca(ctx context.Context, id uuid.UUID) (querier.Praca, error) {
	if m.praca != nil && m.praca.ID == id {
		return *m.praca, nil
	}
	return querier.Praca{}, pgx.ErrNoRows
}

func (m *mockPracaQuerier) UpdatePraca(ctx context.Context, arg querier.UpdatePracaParams) (querier.Praca, error) {
	if m.err != nil {
		return querier.Praca{}, m.err
	}
	if m.praca != nil && m.praca.ID == arg.ID {
		m.praca.Nome = arg.Nome
		m.praca.Descricao = arg.Descricao
		m.praca.Cor = arg.Cor
		m.praca.OrdemExibicao = arg.OrdemExibicao
		m.praca.Ativa = arg.Ativa
		m.praca.AtualizadoEm = time.Now()
		return *m.praca, nil
	}
	return querier.Praca{}, pgx.ErrNoRows
}

func (m *mockPracaQuerier) DeletePraca(ctx context.Context, arg querier.DeletePracaParams) error {
	if m.praca != nil && m.praca.ID == arg.ID {
		m.praca = nil
		return nil
	}
	return pgx.ErrNoRows
}

// Implement all required methods from Querier interface
func (m *mockPracaQuerier) CreateEmpresa(ctx context.Context, arg querier.CreateEmpresaParams) (querier.CreateEmpresaRow, error) {
	return querier.CreateEmpresaRow{}, nil
}
func (m *mockPracaQuerier) GetEmpresa(ctx context.Context, id uuid.UUID) (querier.GetEmpresaRow, error) {
	return querier.GetEmpresaRow{}, nil
}
func (m *mockPracaQuerier) GetEmpresaByCNPJ(ctx context.Context, cnpj string) (querier.GetEmpresaByCNPJRow, error) {
	return querier.GetEmpresaByCNPJRow{}, nil
}
func (m *mockPracaQuerier) GetEmpresaByCodigo(ctx context.Context, lower string) (querier.GetEmpresaByCodigoRow, error) {
	return querier.GetEmpresaByCodigoRow{}, nil
}
func (m *mockPracaQuerier) ListEmpresas(ctx context.Context, arg querier.ListEmpresasParams) ([]querier.ListEmpresasRow, error) {
	return nil, nil
}
func (m *mockPracaQuerier) UpdateEmpresa(ctx context.Context, arg querier.UpdateEmpresaParams) (querier.UpdateEmpresaRow, error) {
	return querier.UpdateEmpresaRow{}, nil
}
func (m *mockPracaQuerier) UpdateEmpresaAtivo(ctx context.Context, arg querier.UpdateEmpresaAtivoParams) (querier.UpdateEmpresaAtivoRow, error) {
	return querier.UpdateEmpresaAtivoRow{}, nil
}
func (m *mockPracaQuerier) SetPlatformAdmin(ctx context.Context, arg querier.SetPlatformAdminParams) error {
	return nil
}
func (m *mockPracaQuerier) DeleteEmpresa(ctx context.Context, id uuid.UUID) error { return nil }
func (m *mockPracaQuerier) GetUsuariosByEmail(ctx context.Context, lower string) ([]querier.GetUsuariosByEmailRow, error) {
	return nil, nil
}
func (m *mockPracaQuerier) CreateSessao(ctx context.Context, arg querier.CreateSessaoParams) (querier.Sesso, error) {
	return querier.Sesso{}, nil
}
func (m *mockPracaQuerier) GetSessaoByJTI(ctx context.Context, jti string) (querier.Sesso, error) {
	return querier.Sesso{}, nil
}
func (m *mockPracaQuerier) GetSessoesByUsuario(ctx context.Context, arg querier.GetSessoesByUsuarioParams) ([]querier.Sesso, error) {
	return nil, nil
}
func (m *mockPracaQuerier) RevogarSessao(ctx context.Context, arg querier.RevogarSessaoParams) error {
	return nil
}
func (m *mockPracaQuerier) RevogarTodasSessoesUsuario(ctx context.Context, usuarioID uuid.UUID) error {
	return nil
}
func (m *mockPracaQuerier) DeleteSessoesExpiradas(ctx context.Context) error {
	return nil
}
func (m *mockPracaQuerier) CreateLoja(ctx context.Context, arg querier.CreateLojaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockPracaQuerier) GetLojaByCodigoAndEmpresa(ctx context.Context, arg querier.GetLojaByCodigoAndEmpresaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockPracaQuerier) ListLojas(ctx context.Context, arg querier.ListLojasParams) ([]querier.Loja, error) {
	return nil, nil
}
func (m *mockPracaQuerier) UpdateLoja(ctx context.Context, arg querier.UpdateLojaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockPracaQuerier) DeleteLoja(ctx context.Context, arg querier.DeleteLojaParams) error {
	return nil
}

func (m *mockPracaQuerier) CountActivePracasByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	return 0, nil
}

func (m *mockPracaQuerier) CountActiveTicketsByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	return 0, nil
}

func (m *mockPracaQuerier) GetLojaByCodigoAndEmpresaExclude(ctx context.Context, arg querier.GetLojaByCodigoAndEmpresaExcludeParams) (querier.Loja, error) {
	if m.err != nil {
		return querier.Loja{}, m.err
	}
	return querier.Loja{}, pgx.ErrNoRows
}

func (m *mockPracaQuerier) CountActiveTicketPracasByPraca(ctx context.Context, pracaID uuid.UUID) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	return 0, nil
}
func (m *mockPracaQuerier) CreateUsuario(ctx context.Context, arg querier.CreateUsuarioParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockPracaQuerier) GetUsuarioByEmail(ctx context.Context, arg querier.GetUsuarioByEmailParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockPracaQuerier) ListUsuarios(ctx context.Context, arg querier.ListUsuariosParams) ([]querier.Usuario, error) {
	return nil, nil
}
func (m *mockPracaQuerier) UpdateUsuario(ctx context.Context, arg querier.UpdateUsuarioParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockPracaQuerier) UpdateUsuarioSenha(ctx context.Context, arg querier.UpdateUsuarioSenhaParams) error {
	return nil
}
func (m *mockPracaQuerier) RemovePapelByNomeFromUsuario(ctx context.Context, arg querier.RemovePapelByNomeFromUsuarioParams) error {
	return nil
}
func (m *mockPracaQuerier) DeleteUsuario(ctx context.Context, arg querier.DeleteUsuarioParams) error {
	return nil
}
func (m *mockPracaQuerier) CreatePapel(ctx context.Context, arg querier.CreatePapelParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockPracaQuerier) GetPapel(ctx context.Context, id uuid.UUID) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockPracaQuerier) GetPapelByNome(ctx context.Context, arg querier.GetPapelByNomeParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockPracaQuerier) ListPapeis(ctx context.Context, arg querier.ListPapeisParams) ([]querier.Papei, error) {
	return nil, nil
}
func (m *mockPracaQuerier) UpdatePapel(ctx context.Context, arg querier.UpdatePapelParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockPracaQuerier) DeletePapel(ctx context.Context, arg querier.DeletePapelParams) error {
	return nil
}
func (m *mockPracaQuerier) CreatePermissao(ctx context.Context, arg querier.CreatePermissaoParams) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockPracaQuerier) GetPermissao(ctx context.Context, id uuid.UUID) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockPracaQuerier) GetPermissaoByChave(ctx context.Context, chave string) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockPracaQuerier) ListPermissoes(ctx context.Context, arg querier.ListPermissoesParams) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockPracaQuerier) GetPermissoesByPapel(ctx context.Context, papelID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockPracaQuerier) GetPermissoesByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockPracaQuerier) AddPermissaoToPapel(ctx context.Context, arg querier.AddPermissaoToPapelParams) error {
	return nil
}
func (m *mockPracaQuerier) RemovePermissaoFromPapel(ctx context.Context, arg querier.RemovePermissaoFromPapelParams) error {
	return nil
}
func (m *mockPracaQuerier) ListPermissoesByPapel(ctx context.Context, papelID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockPracaQuerier) AddPapelGlobalToUsuario(ctx context.Context, arg querier.AddPapelGlobalToUsuarioParams) error {
	return nil
}
func (m *mockPracaQuerier) AddPapelScopedToUsuario(ctx context.Context, arg querier.AddPapelScopedToUsuarioParams) error {
	return nil
}
func (m *mockPracaQuerier) RemovePapelFromUsuario(ctx context.Context, arg querier.RemovePapelFromUsuarioParams) error {
	return nil
}
func (m *mockPracaQuerier) ListPapeisByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.ListPapeisByUsuarioRow, error) {
	return nil, nil
}

func (m *mockPracaQuerier) CheckAllPracasRetiradas(ctx context.Context, ticketID uuid.UUID) (bool, error) {
	return false, nil
}
func (m *mockPracaQuerier) CreateTicket(ctx context.Context, arg querier.CreateTicketParams) (querier.CreateTicketRow, error) {
	return querier.CreateTicketRow{}, nil
}
func (m *mockPracaQuerier) GetTicket(ctx context.Context, id uuid.UUID) (querier.GetTicketRow, error) {
	return querier.GetTicketRow{}, nil
}
func (m *mockPracaQuerier) GetTicketWithPracas(ctx context.Context, id uuid.UUID) (querier.GetTicketWithPracasRow, error) {
	return querier.GetTicketWithPracasRow{}, nil
}
func (m *mockPracaQuerier) ListTicketsByLoja(ctx context.Context, arg querier.ListTicketsByLojaParams) ([]querier.ListTicketsByLojaRow, error) {
	return nil, nil
}
func (m *mockPracaQuerier) CountTicketsByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}
func (m *mockPracaQuerier) ListTicketPracasByTicketIDs(ctx context.Context, ticketIDs []uuid.UUID) ([]querier.ListTicketPracasByTicketIDsRow, error) {
	return nil, nil
}
func (m *mockPracaQuerier) GetTicketHistoryByPraca(ctx context.Context, arg querier.GetTicketHistoryByPracaParams) ([]querier.GetTicketHistoryByPracaRow, error) {
	return nil, nil
}
func (m *mockPracaQuerier) GetTicketForUpdate(ctx context.Context, id uuid.UUID) (querier.GetTicketForUpdateRow, error) {
	return querier.GetTicketForUpdateRow{}, pgx.ErrNoRows
}

func (m *mockPracaQuerier) CancelTicket(ctx context.Context, id uuid.UUID) (querier.CancelTicketRow, error) {
	return querier.CancelTicketRow{}, pgx.ErrNoRows
}

func (m *mockPracaQuerier) FinalizeTicket(ctx context.Context, id uuid.UUID) (querier.FinalizeTicketRow, error) {
	return querier.FinalizeTicketRow{}, pgx.ErrNoRows
}

func (m *mockPracaQuerier) GetNextSenhaNumberTyped(ctx context.Context, arg querier.GetNextSenhaNumberTypedParams) (int32, error) {
	return 0, nil
}

func (m *mockPracaQuerier) AcquireSenhaGenerationLock(ctx context.Context, hashtext string) error {
	return nil
}
func (m *mockPracaQuerier) CreateTicketPraca(ctx context.Context, arg querier.CreateTicketPracaParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockPracaQuerier) GetTicketPraca(ctx context.Context, arg querier.GetTicketPracaParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockPracaQuerier) ListTicketPracasByTicket(ctx context.Context, ticketID uuid.UUID) ([]querier.TicketPraca, error) {
	return nil, nil
}
func (m *mockPracaQuerier) UpdateTicketPracaPronto(ctx context.Context, arg querier.UpdateTicketPracaProntoParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockPracaQuerier) UpdateTicketPracaRechamar(ctx context.Context, arg querier.UpdateTicketPracaRechamarParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockPracaQuerier) UpdateTicketPracaRetirar(ctx context.Context, arg querier.UpdateTicketPracaRetirarParams) (querier.TicketPraca, error) {
	return querier.TicketPraca{}, nil
}
func (m *mockPracaQuerier) GetNextSenhaNumber(ctx context.Context, arg querier.GetNextSenhaNumberParams) (interface{}, error) {
	return nil, nil
}
func (m *mockPracaQuerier) GetPracasByIds(ctx context.Context, arg querier.GetPracasByIdsParams) ([]querier.Praca, error) {
	return nil, nil
}
func (m *mockPracaQuerier) GetChamadosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.GetChamadosByPracaRow, error) {
	return nil, nil
}

func (m *mockPracaQuerier) CheckUsuarioPraca(ctx context.Context, arg querier.CheckUsuarioPracaParams) (bool, error) {
	return false, nil
}

func (m *mockPracaQuerier) CreateUsuarioPraca(ctx context.Context, arg querier.CreateUsuarioPracaParams) error {
	return nil
}
func (m *mockPracaQuerier) DeleteUsuarioPracasByUsuario(ctx context.Context, usuarioID uuid.UUID) error {
	return nil
}

func (m *mockPracaQuerier) DeleteUsuarioPraca(ctx context.Context, arg querier.DeleteUsuarioPracaParams) error {
	return nil
}

func (m *mockPracaQuerier) GetUsuarioPraca(ctx context.Context, arg querier.GetUsuarioPracaParams) (querier.UsuarioPraca, error) {
	return querier.UsuarioPraca{}, nil
}

func (m *mockPracaQuerier) CountUsuarioPracas(ctx context.Context, usuarioID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockPracaQuerier) ListUsuarioPracasWithDetails(ctx context.Context, usuarioID uuid.UUID) ([]querier.ListUsuarioPracasWithDetailsRow, error) {
	return nil, nil
}

func (m *mockPracaQuerier) ListUsuariosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.ListUsuariosByPracaRow, error) {
	return nil, nil
}

func (m *mockPracaQuerier) ListPracasByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.Praca, error) {
	return nil, nil
}

func (m *mockPracaQuerier) GetOpenTicketForPracaByNumero(ctx context.Context, arg querier.GetOpenTicketForPracaByNumeroParams) (querier.GetOpenTicketForPracaByNumeroRow, error) {
	return querier.GetOpenTicketForPracaByNumeroRow{}, pgx.ErrNoRows
}

var _ querier.Querier = (*mockPracaQuerier)(nil)

func makePracaRequest(t *testing.T, method, path string, body interface{}, token string, claims ...*auth.Claims) (*httptest.ResponseRecorder, *http.Request) {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	// Add claims to context if provided (bypass middleware for testing)
	if len(claims) > 0 && claims[0] != nil {
		ctx := context.WithValue(req.Context(), auth.ContextKeyClaims, claims[0])
		req = req.WithContext(ctx)
	}
	// Add chi route context with URL params
	rctx := chi.NewRouteContext()
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	w := httptest.NewRecorder()
	return w, req
}

func setURLParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		rctx = chi.NewRouteContext()
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	}
	rctx.URLParams.Add(key, value)
	return r
}

func TestCreatePraca_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	body := CreatePracaRequest{
		Nome:          "Praça Central",
		Descricao:     strPtr("Praça principal"),
		Cor:           strPtr("#FF5733"),
		OrdemExibicao: 1,
		Ativa:         boolPtr(true),
	}
	w, req := makePracaRequest(t, http.MethodPost, "/api/v1/lojas/"+lojaID.String()+"/pracas", body, token, claims)
	req = setURLParam(req, "loja_id", lojaID.String())
	h.CreatePraca(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp PracaResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.Nome != "Praça Central" {
		t.Errorf("Expected nome 'Praça Central', got %s", resp.Nome)
	}
	if resp.LojaID != lojaID {
		t.Errorf("Expected loja_id %s, got %s", lojaID, resp.LojaID)
	}
	if resp.Cor == nil || *resp.Cor != "#FF5733" {
		t.Errorf("Expected cor #FF5733, got %v", resp.Cor)
	}
	if resp.OrdemExibicao != 1 {
		t.Errorf("Expected ordem_exibicao 1, got %d", resp.OrdemExibicao)
	}
	if !resp.Ativa {
		t.Error("Expected ativa true")
	}
}

// TestCreatePraca_WithoutPermission_Returns403 - Note: Permission check is done by middleware, not handler.
// This test verifies handler behavior when called directly (middleware not invoked).
// Integration tests would test the full middleware chain.
func TestCreatePraca_WithoutPermission_Returns403(t *testing.T) {
	// This test is skipped because permission check is done by middleware.
	// When calling handler directly, middleware is not invoked.
	// Integration tests should verify the full chain.
	t.Skip("Permission check is done by middleware, not handler. Test via integration tests.")
}

func TestCreatePraca_LojaFromOtherEmpresa_Returns404(t *testing.T) {
	empresaID := uuid.New()
	otherEmpresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: otherEmpresaID, // Different empresa!
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	body := CreatePracaRequest{Nome: "Praça Central"}
	w, req := makePracaRequest(t, http.MethodPost, "/api/v1/lojas/"+lojaID.String()+"/pracas", body, token, claims)
	req = setURLParam(req, "loja_id", lojaID.String())
	h.CreatePraca(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestCreatePraca_DuplicateNome_Returns409(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	existingPraca := &querier.Praca{
		ID:           uuid.New(),
		LojaID:       lojaID,
		Nome:         "Praça Central",
		Ativa:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		praca:        existingPraca,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	body := CreatePracaRequest{Nome: "Praça Central"}
	w, req := makePracaRequest(t, http.MethodPost, "/api/v1/lojas/"+lojaID.String()+"/pracas", body, token, claims)
	req = setURLParam(req, "loja_id", lojaID.String())
	h.CreatePraca(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("Expected status 409, got %d", w.Code)
	}
}

func TestCreatePraca_InvalidCor_Returns400(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	body := CreatePracaRequest{Nome: "Praça Central", Cor: strPtr("invalid-color")}
	w, req := makePracaRequest(t, http.MethodPost, "/api/v1/lojas/"+lojaID.String()+"/pracas", body, token, claims)
	req = setURLParam(req, "loja_id", lojaID.String())
	h.CreatePraca(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

func TestCreatePraca_NegativeOrdemExibicao_Returns400(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	body := CreatePracaRequest{Nome: "Praça Central", OrdemExibicao: -1}
	w, req := makePracaRequest(t, http.MethodPost, "/api/v1/lojas/"+lojaID.String()+"/pracas", body, token, claims)
	req = setURLParam(req, "loja_id", lojaID.String())
	h.CreatePraca(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

func TestListPracas_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	pracas := []querier.Praca{
		{ID: uuid.New(), LojaID: lojaID, Nome: "Praça A", OrdemExibicao: 1, Ativa: true, CriadoEm: time.Now(), AtualizadoEm: time.Now()},
		{ID: uuid.New(), LojaID: lojaID, Nome: "Praça B", OrdemExibicao: 2, Ativa: true, CriadoEm: time.Now(), AtualizadoEm: time.Now()},
	}

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		pracas:       pracas,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makePracaRequest(t, http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/pracas", nil, token, claims)
	req = setURLParam(req, "loja_id", lojaID.String())
	h.ListPracas(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp []PracaResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if len(resp) != 2 {
		t.Errorf("Expected 2 pracas, got %d", len(resp))
	}
}

func TestGetPraca_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()

	praca := &querier.Praca{
		ID:            pracaID,
		LojaID:        lojaID,
		Nome:          "Praça Central",
		Descricao:     pgtype.Text{String: "Desc", Valid: true},
		Cor:           pgtype.Text{String: "#FF5733", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
		CriadoEm:      time.Now(),
		AtualizadoEm:  time.Now(),
	}

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		praca:        praca,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makePracaRequest(t, http.MethodGet, "/api/v1/pracas/"+pracaID.String(), nil, token, claims)
	req = setURLParam(req, "praca_id", pracaID.String())
	h.GetPraca(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp PracaResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.Nome != "Praça Central" {
		t.Errorf("Expected nome 'Praça Central', got %s", resp.Nome)
	}
	if resp.ID != pracaID {
		t.Errorf("Expected ID %s, got %s", pracaID, resp.ID)
	}
}

func TestGetPraca_FromOtherEmpresa_Returns404(t *testing.T) {
	empresaID := uuid.New()
	otherEmpresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()

	praca := &querier.Praca{
		ID:           pracaID,
		LojaID:       lojaID,
		Nome:         "Praça Central",
		Ativa:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		praca:        praca,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: otherEmpresaID, // Different empresa!
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makePracaRequest(t, http.MethodGet, "/api/v1/pracas/"+pracaID.String(), nil, token, claims)
	req = setURLParam(req, "praca_id", pracaID.String())
	h.GetPraca(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestUpdatePraca_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()

	praca := &querier.Praca{
		ID:            pracaID,
		LojaID:        lojaID,
		Nome:          "Praça Central",
		Descricao:     pgtype.Text{String: "Desc", Valid: true},
		Cor:           pgtype.Text{String: "#FF5733", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
		CriadoEm:      time.Now(),
		AtualizadoEm:  time.Now(),
	}

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		praca:        praca,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	body := UpdatePracaRequest{
		Nome:          strPtr("Praça Nova"),
		OrdemExibicao: intPtr(5),
		Ativa:         boolPtr(false),
	}
	w, req := makePracaRequest(t, http.MethodPatch, "/api/v1/pracas/"+pracaID.String(), body, token, claims)
	req = setURLParam(req, "praca_id", pracaID.String())
	h.UpdatePraca(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp PracaResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.Nome != "Praça Nova" {
		t.Errorf("Expected nome 'Praça Nova', got %s", resp.Nome)
	}
	if resp.OrdemExibicao != 5 {
		t.Errorf("Expected ordem_exibicao 5, got %d", resp.OrdemExibicao)
	}
	if resp.Ativa {
		t.Error("Expected ativa false")
	}
}

func TestUpdatePraca_DuplicateNome_Returns409(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()
	otherPracaID := uuid.New()

	praca := &querier.Praca{
		ID:           pracaID,
		LojaID:       lojaID,
		Nome:         "Praça Central",
		Ativa:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}

	otherPraca := &querier.Praca{
		ID:           otherPracaID,
		LojaID:       lojaID,
		Nome:         "Praça Outra",
		Ativa:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}

	mockQ := &mockPracaQuerier{
		empresaID:           empresaID,
		lojaID:              lojaID,
		usuarioID:           usuarioID,
		hasPermissao:        true,
		praca:               praca,
		duplicateCheckPraca: otherPraca,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}

	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	body := UpdatePracaRequest{Nome: strPtr("Praça Outra")}
	w, req := makePracaRequest(t, http.MethodPatch, "/api/v1/pracas/"+pracaID.String(), body, token, claims)
	req = setURLParam(req, "praca_id", pracaID.String())
	h.UpdatePraca(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("Expected status 409, got %d", w.Code)
	}
}

func TestDeletePraca_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()

	praca := &querier.Praca{
		ID:           pracaID,
		LojaID:       lojaID,
		Nome:         "Praça Central",
		Ativa:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		praca:        praca,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makePracaRequest(t, http.MethodDelete, "/api/v1/pracas/"+pracaID.String(), nil, token, claims)
	req = setURLParam(req, "praca_id", pracaID.String())
	h.DeletePraca(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("Expected status 204, got %d", w.Code)
	}
}

func TestDeletePraca_FromOtherEmpresa_Returns404(t *testing.T) {
	empresaID := uuid.New()
	otherEmpresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()

	praca := &querier.Praca{
		ID:           pracaID,
		LojaID:       lojaID,
		Nome:         "Praça Central",
		Ativa:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}

	mockQ := &mockPracaQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		hasPermissao: true,
		praca:        praca,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: otherEmpresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.GenerateAccessToken(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"praca.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"praca.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makePracaRequest(t, http.MethodDelete, "/api/v1/pracas/"+pracaID.String(), nil, token, claims)
	req = setURLParam(req, "praca_id", pracaID.String())
	h.DeletePraca(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }
func boolPtr(b bool) *bool    { return &b }
