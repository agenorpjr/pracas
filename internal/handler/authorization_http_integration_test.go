package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// HTTPIntegrationTestSuite testa as rotas HTTP com autorização real
type HTTPIntegrationTestSuite struct {
	suite.Suite
	db         *pgxpool.Pool
	q          *querier.Queries
	h          *Handler
	router     *chi.Mux
	jwtManager *auth.JWTManager
	ctx        context.Context
	// Fixtures
	empresaA      uuid.UUID
	empresaB      uuid.UUID
	lojaA1        uuid.UUID
	lojaA2        uuid.UUID
	lojaA3        uuid.UUID // loja extra na empresaA sem vínculo com usuario3
	lojaB1        uuid.UUID
	pracaA1       uuid.UUID
	pracaA2       uuid.UUID
	pracaA3       uuid.UUID // praça extra na empresaA (lojaA2) sem vínculo com usuario3
	pracaA4       uuid.UUID // praça na lojaA3 sem vínculo com usuario3
	pracaB1       uuid.UUID
	usuario1      uuid.UUID // admin global empresa A
	usuario2      uuid.UUID // admin loja A1
	usuario3      uuid.UUID // funcionário ticket.operar global
	usuario4      uuid.UUID // funcionário ticket.operar loja A1
	usuario5      uuid.UUID // funcionário ticket.operar loja A2
	usuario6      uuid.UUID // funcionário sem ticket.operar
	usuario7      uuid.UUID // usuário empresa B
	ticketID      uuid.UUID // ticket de teste na loja A1
	ticketIDLoja3 uuid.UUID // ticket de teste na loja A3 (para cenário sem vínculo)
}

const POSTGRES_DB_TEST = "chamada_pracas_test"

func (s *HTTPIntegrationTestSuite) SetupSuite() {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		s.T().Fatal("TEST_DATABASE_URL não definido; execute via scripts/test-auth-integration.sh")
	}

	u, err := url.Parse(dbURL)
	require.NoError(s.T(), err, "TEST_DATABASE_URL inválido: %s", dbURL)
	if u.Path != "/"+POSTGRES_DB_TEST {
		s.T().Fatalf("banco de destino não é o banco de teste esperado: %s (path=%q)", dbURL, u.Path)
	}

	s.ctx = context.Background()

	s.db, err = pgxpool.New(s.ctx, dbURL)
	require.NoError(s.T(), err, "falha ao conectar no banco de teste")

	if err := s.db.Ping(s.ctx); err != nil {
		s.T().Fatalf("falha ao fazer ping no banco de teste: %v", err)
	}

	s.q = querier.New(s.db)

	// Configura JWT manager igual ao da aplicação
	s.jwtManager = auth.NewJWTManager("chamada-pracas-secret-key-change-in-production", 15*time.Minute, 7*24*time.Hour)

	// Configura handler e router
	s.h = NewHandler(s.q, s.jwtManager, s.db)
	s.router = chi.NewRouter()
	s.router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Logger silencioso para testes
			next.ServeHTTP(w, r)
		})
	})

	// Rotas protegidas com AuthMiddleware + RequirePracaAccess
	s.router.Group(func(r chi.Router) {
		r.Use(auth.AuthMiddleware(s.jwtManager))

		// Ticket operations (require ticket.operar with scope)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePracaAccess(s.h.AuthSvc()))
			r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/pronto", s.h.TicketPronto)
			r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/rechamar", s.h.TicketRechamar)
			r.Post("/api/v1/tickets/{ticket_id}/pracas/{praca_id}/retirar", s.h.TicketRetirar)
		})
	})

	// Prepara fixtures
	s.seedDataHTTP()

	// Cria um ticket de teste na loja A1 com pracaA1
	s.createTestTicket()

	// Cria ticket de teste na loja A3 com pracaA4 (para cenário sem vínculo)
	s.createTestTicketLoja3()
}

func (s *HTTPIntegrationTestSuite) TearDownSuite() {
	if s.db != nil {
		s.cleanup()
		s.db.Close()
	}
}

func (s *HTTPIntegrationTestSuite) cleanup() {
	tables := []string{
		"usuario_pracas",
		"ticket_pracas",
		"tickets",
		"pracas",
		"lojas",
		"usuario_papeis",
		"papeis",
		"usuarios",
		"empresas",
	}
	for _, t := range tables {
		_, _ = s.db.Exec(s.ctx, "TRUNCATE TABLE "+t+" CASCADE")
	}
}

func (s *HTTPIntegrationTestSuite) seedDataHTTP() {
	s.empresaA = uuid.New()
	s.empresaB = uuid.New()

	_, err := s.q.CreateEmpresa(s.ctx, querier.CreateEmpresaParams{
		Nome: "Empresa A",
		Cnpj: "11.111.111/0001-11",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateEmpresa(s.ctx, querier.CreateEmpresaParams{
		Nome: "Empresa B",
		Cnpj: "22.222.222/0001-22",
	})
	require.NoError(s.T(), err)

	empA, err := s.q.GetEmpresaByCNPJ(s.ctx, "11.111.111/0001-11")
	require.NoError(s.T(), err)
	s.empresaA = empA.ID

	empB, err := s.q.GetEmpresaByCNPJ(s.ctx, "22.222.222/0001-22")
	require.NoError(s.T(), err)
	s.empresaB = empB.ID

	_, err = s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaA,
		Nome:      "Loja A1",
		Codigo:    "A1",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaA,
		Nome:      "Loja A2",
		Codigo:    "A2",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaB,
		Nome:      "Loja B1",
		Codigo:    "B1",
	})
	require.NoError(s.T(), err)

	// Loja extra na empresaA onde usuario3 não tem vínculo
	_, err = s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaA,
		Nome:      "Loja A3",
		Codigo:    "A3",
	})
	require.NoError(s.T(), err)

	lojasA, err := s.q.ListLojas(s.ctx, querier.ListLojasParams{EmpresaID: s.empresaA, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, l := range lojasA {
		if l.Codigo == "A1" {
			s.lojaA1 = l.ID
		} else if l.Codigo == "A2" {
			s.lojaA2 = l.ID
		} else if l.Codigo == "A3" {
			s.lojaA3 = l.ID
		}
	}

	lojasB, err := s.q.ListLojas(s.ctx, querier.ListLojasParams{EmpresaID: s.empresaB, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, l := range lojasB {
		if l.Codigo == "B1" {
			s.lojaB1 = l.ID
		}
	}

	_, err = s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaA1,
		Nome:          "Praça A1-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja A1", Valid: true},
		Cor:           pgtype.Text{String: "#FF0000", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaA2,
		Nome:          "Praça A2-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja A2", Valid: true},
		Cor:           pgtype.Text{String: "#00FF00", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaB1,
		Nome:          "Praça B1-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja B1", Valid: true},
		Cor:           pgtype.Text{String: "#0000FF", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)

	// Praça extra na empresaA (lojaA2) sem vínculo com usuario3
	_, err = s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaA2,
		Nome:          "Praça A3-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja A3", Valid: true},
		Cor:           pgtype.Text{String: "#FFFF00", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)

	// Praça na lojaA3 (empresaA) sem vínculo com usuario3 - para cenário de teste sem vínculo
	_, err = s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaA3,
		Nome:          "Praça A4-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja A4", Valid: true},
		Cor:           pgtype.Text{String: "#FF00FF", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)

	pracasA1, err := s.q.ListPracasByLoja(s.ctx, querier.ListPracasByLojaParams{LojaID: s.lojaA1, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, p := range pracasA1 {
		if p.Nome == "Praça A1-1" {
			s.pracaA1 = p.ID
		}
	}

	pracasA2, err := s.q.ListPracasByLoja(s.ctx, querier.ListPracasByLojaParams{LojaID: s.lojaA2, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, p := range pracasA2 {
		if p.Nome == "Praça A2-1" {
			s.pracaA2 = p.ID
		}
	}

	pracasA3, err := s.q.ListPracasByLoja(s.ctx, querier.ListPracasByLojaParams{LojaID: s.lojaA2, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, p := range pracasA3 {
		if p.Nome == "Praça A3-1" {
			s.pracaA3 = p.ID
		}
	}

	pracasA4, err := s.q.ListPracasByLoja(s.ctx, querier.ListPracasByLojaParams{LojaID: s.lojaA3, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, p := range pracasA4 {
		if p.Nome == "Praça A4-1" {
			s.pracaA4 = p.ID
		}
	}

	pracasB1, err := s.q.ListPracasByLoja(s.ctx, querier.ListPracasByLojaParams{LojaID: s.lojaB1, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, p := range pracasB1 {
		if p.Nome == "Praça B1-1" {
			s.pracaB1 = p.ID
		}
	}

	senhaHash := "hash123"

	_, err = s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Admin Global A",
		Email:     "admin.global@a.com",
		SenhaHash: senhaHash,
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Admin Loja A1",
		Email:     "admin.loja@a.com",
		SenhaHash: senhaHash,
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Func Global",
		Email:     "func.global@a.com",
		SenhaHash: senhaHash,
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Func Loja A1",
		Email:     "func.loja@a.com",
		SenhaHash: senhaHash,
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Func Loja A2",
		Email:     "func.loja2@a.com",
		SenhaHash: senhaHash,
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Func Sem Perm",
		Email:     "func.sem@a.com",
		SenhaHash: senhaHash,
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaB,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Usuario B",
		Email:     "user@b.com",
		SenhaHash: senhaHash,
	})
	require.NoError(s.T(), err)

	usuariosA, err := s.q.ListUsuarios(s.ctx, querier.ListUsuariosParams{EmpresaID: s.empresaA, Limit: 20, Offset: 0})
	require.NoError(s.T(), err)
	for _, u := range usuariosA {
		switch u.Email {
		case "admin.global@a.com":
			s.usuario1 = u.ID
		case "admin.loja@a.com":
			s.usuario2 = u.ID
		case "func.global@a.com":
			s.usuario3 = u.ID
		case "func.loja@a.com":
			s.usuario4 = u.ID
		case "func.loja2@a.com":
			s.usuario5 = u.ID
		case "func.sem@a.com":
			s.usuario6 = u.ID
		}
	}

	usuariosB, err := s.q.ListUsuarios(s.ctx, querier.ListUsuariosParams{EmpresaID: s.empresaB, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, u := range usuariosB {
		if u.Email == "user@b.com" {
			s.usuario7 = u.ID
		}
	}

	// O papel ADMIN é criado pelo trigger create_empresa_fixed_roles
	// (migration 000011/000016) junto com a empresa, então não é criado aqui.
	papelAdmin := uuid.New()
	papelFuncGlobal := uuid.New()
	papelFuncLoja := uuid.New()
	papelFuncLoja2 := uuid.New()
	papelViewer := uuid.New()

	_, err = s.q.CreatePapel(s.ctx, querier.CreatePapelParams{
		EmpresaID: s.empresaA,
		Nome:      "FUNC_GLOBAL",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreatePapel(s.ctx, querier.CreatePapelParams{
		EmpresaID: s.empresaA,
		Nome:      "FUNC_LOJA_A1",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreatePapel(s.ctx, querier.CreatePapelParams{
		EmpresaID: s.empresaA,
		Nome:      "FUNC_LOJA_A2",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreatePapel(s.ctx, querier.CreatePapelParams{
		EmpresaID: s.empresaA,
		Nome:      "VIEWER",
	})
	require.NoError(s.T(), err)

	papeis, err := s.q.ListPapeis(s.ctx, querier.ListPapeisParams{EmpresaID: s.empresaA, Limit: 20, Offset: 0})
	require.NoError(s.T(), err)
	for _, p := range papeis {
		switch p.Nome {
		case "ADMIN":
			papelAdmin = p.ID
		case "FUNC_GLOBAL":
			papelFuncGlobal = p.ID
		case "FUNC_LOJA_A1":
			papelFuncLoja = p.ID
		case "FUNC_LOJA_A2":
			papelFuncLoja2 = p.ID
		case "VIEWER":
			papelViewer = p.ID
		}
	}

	perms := map[string]uuid.UUID{}
	rows, err := s.q.ListPermissoes(s.ctx, querier.ListPermissoesParams{Limit: 100, Offset: 0})
	require.NoError(s.T(), err)
	for _, p := range rows {
		perms[p.Chave] = p.ID
	}

	for _, chave := range []string{"empresa.gerenciar", "loja.gerenciar", "usuario.gerenciar", "praca.gerenciar", "ticket.gerenciar", "ticket.operar"} {
		if pid, ok := perms[chave]; ok {
			_ = s.q.AddPermissaoToPapel(s.ctx, querier.AddPermissaoToPapelParams{
				PapelID:     papelAdmin,
				PermissaoID: pid,
			})
		}
	}

	if pid, ok := perms["ticket.operar"]; ok {
		_ = s.q.AddPermissaoToPapel(s.ctx, querier.AddPermissaoToPapelParams{
			PapelID:     papelFuncGlobal,
			PermissaoID: pid,
		})
	}

	if pid, ok := perms["ticket.operar"]; ok {
		_ = s.q.AddPermissaoToPapel(s.ctx, querier.AddPermissaoToPapelParams{
			PapelID:     papelFuncLoja,
			PermissaoID: pid,
		})
	}

	if pid, ok := perms["ticket.operar"]; ok {
		_ = s.q.AddPermissaoToPapel(s.ctx, querier.AddPermissaoToPapelParams{
			PapelID:     papelFuncLoja2,
			PermissaoID: pid,
		})
	}

	if pid, ok := perms["ticket.visualizar"]; ok {
		_ = s.q.AddPermissaoToPapel(s.ctx, querier.AddPermissaoToPapelParams{
			PapelID:     papelViewer,
			PermissaoID: pid,
		})
	}

	// Admin global: papel ADMIN com loja NULL
	err = s.q.AddPapelGlobalToUsuario(s.ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: s.usuario1,
		PapelID:   papelAdmin,
	})
	require.NoError(s.T(), err, "falha ao vincular papel ADMIN global ao usuario1")

	// Admin loja A1: papel ADMIN escopado na loja A1
	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: s.usuario2,
		PapelID:   papelAdmin,
		LojaID:    pgtype.UUID{Bytes: s.lojaA1, Valid: true},
	})
	require.NoError(s.T(), err, "falha ao vincular papel ADMIN escopado ao usuario2")

	err = s.q.AddPapelGlobalToUsuario(s.ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: s.usuario3,
		PapelID:   papelFuncGlobal,
	})
	require.NoError(s.T(), err, "falha ao vincular papel FUNC_GLOBAL ao usuario3")

	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: s.usuario4,
		PapelID:   papelFuncLoja,
		LojaID:    pgtype.UUID{Bytes: s.lojaA1, Valid: true},
	})
	require.NoError(s.T(), err, "falha ao vincular papel FUNC_LOJA_A1 ao usuario4")

	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: s.usuario5,
		PapelID:   papelFuncLoja2,
		LojaID:    pgtype.UUID{Bytes: s.lojaA2, Valid: true},
	})
	require.NoError(s.T(), err, "falha ao vincular papel FUNC_LOJA_A2 ao usuario5")

	err = s.q.AddPapelGlobalToUsuario(s.ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: s.usuario6,
		PapelID:   papelViewer,
	})
	require.NoError(s.T(), err, "falha ao vincular papel VIEWER ao usuario6")

	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA1,
	})
	require.NoError(s.T(), err, "falha ao criar vinculo usuario3-pracaA1")
	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA2,
	})
	require.NoError(s.T(), err, "falha ao criar vinculo usuario3-pracaA2")
	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario4,
		PracaID:   s.pracaA1,
	})
	require.NoError(s.T(), err, "falha ao criar vinculo usuario4-pracaA1")
	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario5,
		PracaID:   s.pracaA2,
	})
	require.NoError(s.T(), err, "falha ao criar vinculo usuario5-pracaA2")
}

func (s *HTTPIntegrationTestSuite) createTestTicket() {
	// Cria ticket na loja A1 com pracaA1
	today := pgtype.Date{Time: time.Now().UTC().Truncate(24 * time.Hour), Valid: true}
	ticket, err := s.q.CreateTicket(s.ctx, querier.CreateTicketParams{
		LojaID:         s.lojaA1,
		NumeroSenha:    "A001",
		DataReferencia: today,
	})
	require.NoError(s.T(), err)
	s.ticketID = ticket.ID

	// Cria ticket_praca para pracaA1
	_, err = s.q.CreateTicketPraca(s.ctx, querier.CreateTicketPracaParams{
		TicketID: s.ticketID,
		PracaID:  s.pracaA1,
	})
	require.NoError(s.T(), err)
}

func (s *HTTPIntegrationTestSuite) createTestTicketLoja3() {
	// Cria ticket na loja A3 com pracaA4 (para cenário sem vínculo)
	today := pgtype.Date{Time: time.Now().UTC().Truncate(24 * time.Hour), Valid: true}
	ticket, err := s.q.CreateTicket(s.ctx, querier.CreateTicketParams{
		LojaID:         s.lojaA3,
		NumeroSenha:    "A002",
		DataReferencia: today,
	})
	require.NoError(s.T(), err)
	s.ticketIDLoja3 = ticket.ID

	// Cria ticket_praca para pracaA4
	_, err = s.q.CreateTicketPraca(s.ctx, querier.CreateTicketPracaParams{
		TicketID: s.ticketIDLoja3,
		PracaID:  s.pracaA4,
	})
	require.NoError(s.T(), err)
}

func (s *HTTPIntegrationTestSuite) generateToken(usuarioID, empresaID uuid.UUID, lojaID *uuid.UUID, papeis, permissoes []string) string {
	token, err := s.jwtManager.Generate(usuarioID, empresaID, lojaID, papeis, permissoes)
	require.NoError(s.T(), err)
	return token
}

func (s *HTTPIntegrationTestSuite) makeRequest(method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, req)
	return w
}

func (s *HTTPIntegrationTestSuite) getTicketPracaStatus(ticketID, pracaID uuid.UUID) string {
	tp, err := s.q.GetTicketPraca(s.ctx, querier.GetTicketPracaParams{
		TicketID: ticketID,
		PracaID:  pracaID,
	})
	if err != nil {
		return ""
	}
	return tp.Status
}

// TestTicketPronto_HTTP testa POST /tickets/{ticket_id}/pracas/{praca_id}/pronto
func (s *HTTPIntegrationTestSuite) TestTicketPronto_HTTP() {
	tests := []struct {
		name           string
		usuarioID      uuid.UUID
		empresaID      uuid.UUID
		lojaID         *uuid.UUID
		papeis         []string
		permissoes     []string
		pracaID        uuid.UUID
		expectedStatus int
		checkReason    string
		checkStatus    string // status esperado do ticket_praca após sucesso
	}{
		{
			name:           "ADMIN global da empresa do ticket: autorizado",
			usuarioID:      s.usuario1,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "CHAMADO",
		},
		{
			name:           "ADMIN da loja correta: autorizado",
			usuarioID:      s.usuario2,
			empresaID:      s.empresaA,
			lojaID:         &s.lojaA1,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "CHAMADO",
		},
		{
			name:           "ADMIN de outra loja: 403",
			usuarioID:      s.usuario2,
			empresaID:      s.empresaA,
			lojaID:         &s.lojaA1,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA2,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem ticket.operar no escopo alvo",
		},
		{
			name:           "Funcionário com ticket.operar e vínculo na praça: autorizado",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "CHAMADO",
		},
		{
			name:           "Funcionário ticket.operar de outra empresa: 403",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaB1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "usuario e praca de empresas diferentes",
		},
		{
			name:           "Funcionário sem ticket.operar: 403",
			usuarioID:      s.usuario6,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"VIEWER"},
			permissoes:     []string{"ticket.visualizar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem ticket.operar no escopo alvo",
		},
		{
			name:           "Usuário de outra empresa: 403",
			usuarioID:      s.usuario7,
			empresaID:      s.empresaB,
			lojaID:         nil,
			papeis:         []string{},
			permissoes:     []string{},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "usuario e praca de empresas diferentes",
		},
		{
			name:           "Funcionário ticket.operar sem vínculo na mesma empresa: 403",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA4,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem vinculo explicito na praca",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// Determina qual ticket usar baseado na praça
			ticketID := s.ticketID
			if tt.pracaID == s.pracaA4 {
				ticketID = s.ticketIDLoja3
			}

			// Recria ticket_praca para cada subteste (status PENDENTE)
			_, _ = s.db.Exec(s.ctx, "DELETE FROM ticket_pracas WHERE ticket_id = $1 AND praca_id = $2", ticketID, tt.pracaID)
			_, err := s.q.CreateTicketPraca(s.ctx, querier.CreateTicketPracaParams{
				TicketID: ticketID,
				PracaID:  tt.pracaID,
			})
			require.NoError(s.T(), err)

			token := s.generateToken(tt.usuarioID, tt.empresaID, tt.lojaID, tt.papeis, tt.permissoes)
			path := "/api/v1/tickets/" + ticketID.String() + "/pracas/" + tt.pracaID.String() + "/pronto"
			w := s.makeRequest(http.MethodPost, path, token)

			assert.Equal(s.T(), tt.expectedStatus, w.Code, "status code: %s", w.Body.String())

			if tt.expectedStatus == http.StatusForbidden {
				assert.Contains(s.T(), w.Body.String(), "Forbidden")
				if tt.checkReason != "" {
					assert.Contains(s.T(), w.Body.String(), tt.checkReason)
				}
			}

			if tt.expectedStatus == http.StatusOK && tt.checkStatus != "" {
				status := s.getTicketPracaStatus(ticketID, tt.pracaID)
				assert.Equal(s.T(), tt.checkStatus, status)
			}
		})
	}
}

// TestTicketRechamar_HTTP testa POST /tickets/{ticket_id}/pracas/{praca_id}/rechamar
func (s *HTTPIntegrationTestSuite) TestTicketRechamar_HTTP() {
	tests := []struct {
		name           string
		usuarioID      uuid.UUID
		empresaID      uuid.UUID
		lojaID         *uuid.UUID
		papeis         []string
		permissoes     []string
		pracaID        uuid.UUID
		expectedStatus int
		checkReason    string
		checkStatus    string
	}{
		{
			name:           "ADMIN global da empresa do ticket: autorizado",
			usuarioID:      s.usuario1,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "CHAMADO",
		},
		{
			name:           "ADMIN da loja correta: autorizado",
			usuarioID:      s.usuario2,
			empresaID:      s.empresaA,
			lojaID:         &s.lojaA1,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "CHAMADO",
		},
		{
			name:           "ADMIN de outra loja: 403",
			usuarioID:      s.usuario2,
			empresaID:      s.empresaA,
			lojaID:         &s.lojaA1,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA2,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem ticket.operar no escopo alvo",
		},
		{
			name:           "Funcionário com ticket.operar e vínculo na praça: autorizado",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "CHAMADO",
		},
		{
			name:           "Funcionário ticket.operar de outra empresa: 403",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaB1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "usuario e praca de empresas diferentes",
		},
		{
			name:           "Funcionário sem ticket.operar: 403",
			usuarioID:      s.usuario6,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"VIEWER"},
			permissoes:     []string{"ticket.visualizar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem ticket.operar no escopo alvo",
		},
		{
			name:           "Usuário de outra empresa: 403",
			usuarioID:      s.usuario7,
			empresaID:      s.empresaB,
			lojaID:         nil,
			papeis:         []string{},
			permissoes:     []string{},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "usuario e praca de empresas diferentes",
		},
		{
			name:           "Funcionário ticket.operar sem vínculo na mesma empresa: 403",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA4,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem vinculo explicito na praca",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// Determina qual ticket usar baseado na praça
			ticketID := s.ticketID
			if tt.pracaID == s.pracaA4 {
				ticketID = s.ticketIDLoja3
			}

			// Prepara ticket_praca em status CHAMADO (pré-requisito para rechamar)
			_, _ = s.db.Exec(s.ctx, "DELETE FROM ticket_pracas WHERE ticket_id = $1 AND praca_id = $2", ticketID, tt.pracaID)
			_, err := s.q.CreateTicketPraca(s.ctx, querier.CreateTicketPracaParams{
				TicketID: ticketID,
				PracaID:  tt.pracaID,
			})
			require.NoError(s.T(), err)
			// Muda para CHAMADO via query direta
			_, _ = s.q.UpdateTicketPracaPronto(s.ctx, querier.UpdateTicketPracaProntoParams{
				TicketID: ticketID,
				PracaID:  tt.pracaID,
			})

			token := s.generateToken(tt.usuarioID, tt.empresaID, tt.lojaID, tt.papeis, tt.permissoes)
			path := "/api/v1/tickets/" + ticketID.String() + "/pracas/" + tt.pracaID.String() + "/rechamar"
			w := s.makeRequest(http.MethodPost, path, token)

			assert.Equal(s.T(), tt.expectedStatus, w.Code, "status code: %s", w.Body.String())

			if tt.expectedStatus == http.StatusForbidden {
				assert.Contains(s.T(), w.Body.String(), "Forbidden")
				if tt.checkReason != "" {
					assert.Contains(s.T(), w.Body.String(), tt.checkReason)
				}
			}

			if tt.expectedStatus == http.StatusOK && tt.checkStatus != "" {
				status := s.getTicketPracaStatus(ticketID, tt.pracaID)
				assert.Equal(s.T(), tt.checkStatus, status)
			}
		})
	}
}

// TestTicketRetirar_HTTP testa POST /tickets/{ticket_id}/pracas/{praca_id}/retirar
func (s *HTTPIntegrationTestSuite) TestTicketRetirar_HTTP() {
	tests := []struct {
		name           string
		usuarioID      uuid.UUID
		empresaID      uuid.UUID
		lojaID         *uuid.UUID
		papeis         []string
		permissoes     []string
		pracaID        uuid.UUID
		expectedStatus int
		checkReason    string
		checkStatus    string
	}{
		{
			name:           "ADMIN global da empresa do ticket: autorizado",
			usuarioID:      s.usuario1,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "RETIRADO",
		},
		{
			name:           "ADMIN da loja correta: autorizado",
			usuarioID:      s.usuario2,
			empresaID:      s.empresaA,
			lojaID:         &s.lojaA1,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "RETIRADO",
		},
		{
			name:           "ADMIN de outra loja: 403",
			usuarioID:      s.usuario2,
			empresaID:      s.empresaA,
			lojaID:         &s.lojaA1,
			papeis:         []string{"ADMIN"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA2,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem ticket.operar no escopo alvo",
		},
		{
			name:           "Funcionário com ticket.operar e vínculo na praça: autorizado",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusOK,
			checkStatus:    "RETIRADO",
		},
		{
			name:           "Funcionário ticket.operar de outra empresa: 403",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaB1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "usuario e praca de empresas diferentes",
		},
		{
			name:           "Funcionário sem ticket.operar: 403",
			usuarioID:      s.usuario6,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"VIEWER"},
			permissoes:     []string{"ticket.visualizar"},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem ticket.operar no escopo alvo",
		},
		{
			name:           "Usuário de outra empresa: 403",
			usuarioID:      s.usuario7,
			empresaID:      s.empresaB,
			lojaID:         nil,
			papeis:         []string{},
			permissoes:     []string{},
			pracaID:        s.pracaA1,
			expectedStatus: http.StatusForbidden,
			checkReason:    "usuario e praca de empresas diferentes",
		},
		{
			name:           "Funcionário ticket.operar sem vínculo na mesma empresa: 403",
			usuarioID:      s.usuario3,
			empresaID:      s.empresaA,
			lojaID:         nil,
			papeis:         []string{"FUNC_GLOBAL"},
			permissoes:     []string{"ticket.operar"},
			pracaID:        s.pracaA4,
			expectedStatus: http.StatusForbidden,
			checkReason:    "funcionario sem vinculo explicito na praca",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// Determina qual ticket usar baseado na praça
			ticketID := s.ticketID
			if tt.pracaID == s.pracaA4 {
				ticketID = s.ticketIDLoja3
			}

			// Prepara ticket_praca em status CHAMADO (pré-requisito para retirar)
			_, _ = s.db.Exec(s.ctx, "DELETE FROM ticket_pracas WHERE ticket_id = $1 AND praca_id = $2", ticketID, tt.pracaID)
			_, err := s.q.CreateTicketPraca(s.ctx, querier.CreateTicketPracaParams{
				TicketID: ticketID,
				PracaID:  tt.pracaID,
			})
			require.NoError(s.T(), err)
			// Muda para CHAMADO via query direta
			_, _ = s.q.UpdateTicketPracaPronto(s.ctx, querier.UpdateTicketPracaProntoParams{
				TicketID: ticketID,
				PracaID:  tt.pracaID,
			})

			token := s.generateToken(tt.usuarioID, tt.empresaID, tt.lojaID, tt.papeis, tt.permissoes)
			path := "/api/v1/tickets/" + ticketID.String() + "/pracas/" + tt.pracaID.String() + "/retirar"
			w := s.makeRequest(http.MethodPost, path, token)

			assert.Equal(s.T(), tt.expectedStatus, w.Code, "status code: %s", w.Body.String())

			if tt.expectedStatus == http.StatusForbidden {
				assert.Contains(s.T(), w.Body.String(), "Forbidden")
				if tt.checkReason != "" {
					assert.Contains(s.T(), w.Body.String(), tt.checkReason)
				}
			}

			if tt.expectedStatus == http.StatusOK && tt.checkStatus != "" {
				status := s.getTicketPracaStatus(ticketID, tt.pracaID)
				assert.Equal(s.T(), tt.checkStatus, status)
			}
		})
	}
}

// TestHTTPIntegrationSuite executa a suíte de testes HTTP de integração
func TestHTTPIntegrationSuite(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL não definido, pulando testes de integração HTTP PostgreSQL")
	}
	suite.Run(t, new(HTTPIntegrationTestSuite))
}
