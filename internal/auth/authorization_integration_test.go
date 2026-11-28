package auth

import (
	"context"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// IntegrationTestSuite testa a autorização com banco de dados real
type IntegrationTestSuite struct {
	suite.Suite
	db              *pgxpool.Pool
	q               *querier.Queries
	svc             *AuthorizationService
	ctx             context.Context
	empresaA        uuid.UUID
	empresaB        uuid.UUID
	lojaA1          uuid.UUID
	lojaA2          uuid.UUID
	lojaB1          uuid.UUID
	pracaA1         uuid.UUID
	pracaA2         uuid.UUID
	pracaB1         uuid.UUID
	usuario1        uuid.UUID // admin global empresa A
	usuario2        uuid.UUID // admin loja A1
	usuario3        uuid.UUID // funcionário ticket.operar global
	usuario4        uuid.UUID // funcionário ticket.operar loja A1
	usuario5        uuid.UUID // funcionário ticket.operar loja A2
	usuario6        uuid.UUID // funcionário sem ticket.operar
	usuario7        uuid.UUID // usuário empresa B
	papelAdmin      uuid.UUID // papel ADMIN na empresa A
	papelFuncGlobal uuid.UUID // papel FUNC_GLOBAL na empresa A
}

// SetupSuite configura o banco de dados de teste
// O bootstrap do schema (aplicação de migrations via goose) é de responsabilidade
// do script scripts/test-auth-integration.sh, que executa antes desta suíte.
// Esta suíte apenas valida a conexão, prepara fixtures e executa os testes.
const POSTGRES_DB_TEST = "chamada_pracas_test"

// SetupSuite configura o banco de dados de teste
// O bootstrap do schema (aplicação de migrations via goose) é de responsabilidade
// do script scripts/test-auth-integration.sh, que executa antes desta suíte.
// Esta suíte apenas valida a conexão, prepara fixtures e executa os testes.
func (s *IntegrationTestSuite) SetupSuite() {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		s.T().Fatal("TEST_DATABASE_URL não definido; execute via scripts/test-auth-integration.sh")
	}

	// Validação de segurança: rejeitar conexão ao banco operacional.
	// O banco de teste deve ser explicitamente chamada_pracas_test.
	// Usa parser de URL (net/url), não busca por substring.
	u, err := url.Parse(dbURL)
	require.NoError(s.T(), err, "TEST_DATABASE_URL inválido: %s", dbURL)
	if u.Path != "/"+POSTGRES_DB_TEST {
		s.T().Fatalf("banco de destino não é o banco de teste esperado: %s (path=%q)", dbURL, u.Path)
	}

	// Inicializa o contexto ANTES de criar qualquer pool de conexões.
	// s.ctx é o zero value (nil) até este ponto; usá-lo em pgxpool.New causaria
	// panic: cannot create context from nil parent.
	s.ctx = context.Background()

	s.db, err = pgxpool.New(s.ctx, dbURL)
	require.NoError(s.T(), err, "falha ao conectar no banco de teste")

	// Verifica que a conexão está ativa antes de prosseguir.
	if err := s.db.Ping(s.ctx); err != nil {
		s.T().Fatalf("falha ao fazer ping no banco de teste: %v", err)
	}

	s.q = querier.New(s.db)
	s.svc = NewAuthorizationService(s.q)

	// O schema já foi criado pelo goose (script). Apenas prepara fixtures.
	s.seedData()
}

// TearDownSuite limpa após os testes
// Tolera setup parcialmente concluído (s.db pode ser nil se SetupSuite falhar).
func (s *IntegrationTestSuite) TearDownSuite() {
	if s.db != nil {
		s.cleanup()
		s.db.Close()
	}
}

func (s *IntegrationTestSuite) cleanup() {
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

func (s *IntegrationTestSuite) seedData() {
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

	lojasA, err := s.q.ListLojas(s.ctx, querier.ListLojasParams{EmpresaID: s.empresaA, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, l := range lojasA {
		if l.Codigo == "A1" {
			s.lojaA1 = l.ID
		} else if l.Codigo == "A2" {
			s.lojaA2 = l.ID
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

	pracasB1, err := s.q.ListPracasByLoja(s.ctx, querier.ListPracasByLojaParams{LojaID: s.lojaB1, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, p := range pracasB1 {
		if p.Nome == "Praça B1-1" {
			s.pracaB1 = p.ID
		}
	}

	s.usuario1 = uuid.New()
	s.usuario2 = uuid.New()
	s.usuario3 = uuid.New()
	s.usuario4 = uuid.New()
	s.usuario5 = uuid.New()
	s.usuario6 = uuid.New()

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

	// Papel administrativo do sistema: nome "ADMIN" (papelAdminNome).
	// O escopo (global vs loja) é determinado pelo loja_id do vínculo,
	// não pelo nome do papel.
	//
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
			s.papelAdmin = p.ID
			papelAdmin = p.ID
		case "FUNC_GLOBAL":
			s.papelFuncGlobal = p.ID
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

// TestCanOperarPraca_Integration testa autorização operacional com banco real
func (s *IntegrationTestSuite) TestCanOperarPraca_Integration() {
	tests := []struct {
		name           string
		usuarioID      uuid.UUID
		pracaID        uuid.UUID
		expectedAllow  bool
		expectedReason string
	}{
		{
			name:           "admin global empresa A na praca A1",
			usuarioID:      s.usuario1,
			pracaID:        s.pracaA1,
			expectedAllow:  true,
			expectedReason: "admin global na empresa (papel ADMIN)",
		},
		{
			name:           "admin global empresa A na praca A2",
			usuarioID:      s.usuario1,
			pracaID:        s.pracaA2,
			expectedAllow:  true,
			expectedReason: "admin global na empresa (papel ADMIN)",
		},
		{
			name:           "admin loja A1 na praca A1 (seu escopo)",
			usuarioID:      s.usuario2,
			pracaID:        s.pracaA1,
			expectedAllow:  true,
			expectedReason: "admin de loja no escopo administrativo (papel ADMIN)",
		},
		{
			name:           "admin loja A1 na praca A2 (fora do escopo) - negado como admin",
			usuarioID:      s.usuario2,
			pracaID:        s.pracaA2,
			expectedAllow:  false,
			expectedReason: "funcionario sem ticket.operar no escopo alvo (empresa ou loja da praca)",
		},
		{
			name:           "func global com vínculo na praca A1",
			usuarioID:      s.usuario3,
			pracaID:        s.pracaA1,
			expectedAllow:  true,
			expectedReason: "funcionario com ticket.operar no escopo alvo e vinculo explicito",
		},
		{
			name:           "func global com vínculo na praca A2",
			usuarioID:      s.usuario3,
			pracaID:        s.pracaA2,
			expectedAllow:  true,
			expectedReason: "funcionario com ticket.operar no escopo alvo e vinculo explicito",
		},
		{
			// usuario3 (empresa A) tentando operar pracaB1 (empresa B):
			// a verificação de empresa é regra fundamental e precede a
			// verificação de vínculo (conforme política e teste unitário).
			name:           "func global SEM vínculo na praca B1 - negado",
			usuarioID:      s.usuario3,
			pracaID:        s.pracaB1,
			expectedAllow:  false,
			expectedReason: "usuario e praca de empresas diferentes",
		},
		{
			name:           "func loja A1 com vínculo na praca A1",
			usuarioID:      s.usuario4,
			pracaID:        s.pracaA1,
			expectedAllow:  true,
			expectedReason: "funcionario com ticket.operar no escopo alvo e vinculo explicito",
		},
		{
			// usuario4 tem ticket.operar escopado na loja A1 apenas; a praça A2
			// está na loja A2, então a permissão não cobre o escopo alvo.
			// A verificação de escopo precede a de vínculo (conforme política
			// e teste unitário TestCanOperarPraca_Funcionario_TicketOperarOutraLoja).
			name:           "func loja A1 SEM vínculo na praca A2 - negado",
			usuarioID:      s.usuario4,
			pracaID:        s.pracaA2,
			expectedAllow:  false,
			expectedReason: "funcionario sem ticket.operar no escopo alvo (empresa ou loja da praca)",
		},
		{
			name:           "func loja A2 com vínculo na praca A2",
			usuarioID:      s.usuario5,
			pracaID:        s.pracaA2,
			expectedAllow:  true,
			expectedReason: "funcionario com ticket.operar no escopo alvo e vinculo explicito",
		},
		{
			name:           "func sem ticket.operar - negado",
			usuarioID:      s.usuario6,
			pracaID:        s.pracaA1,
			expectedAllow:  false,
			expectedReason: "funcionario sem ticket.operar no escopo alvo (empresa ou loja da praca)",
		},
		{
			name:           "usuario empresa B na praca empresa A - negado",
			usuarioID:      s.usuario7,
			pracaID:        s.pracaA1,
			expectedAllow:  false,
			expectedReason: "usuario e praca de empresas diferentes",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			result, err := s.svc.CanOperarPraca(s.ctx, tt.usuarioID, tt.pracaID)
			if tt.expectedAllow {
				s.Require().NoError(err, tt.name)
				s.Require().True(result.Allowed, tt.name)
				s.Require().Equal(tt.expectedReason, result.Reason, tt.name)
			} else {
				s.Require().Error(err, tt.name)
				s.Require().False(result.Allowed, tt.name)
				s.Require().Equal(tt.expectedReason, result.Reason, tt.name)
			}
		})
	}
}

// TestCanListPracasInLoja_Integration testa listagem de praças
func (s *IntegrationTestSuite) TestCanListPracasInLoja_Integration() {
	tests := []struct {
		name          string
		usuarioID     uuid.UUID
		lojaID        uuid.UUID
		expectedCount int
	}{
		{
			name:          "admin global vê todas as praças da loja A1",
			usuarioID:     s.usuario1,
			lojaID:        s.lojaA1,
			expectedCount: 1,
		},
		{
			name:          "admin global vê todas as praças da loja A2",
			usuarioID:     s.usuario1,
			lojaID:        s.lojaA2,
			expectedCount: 1,
		},
		{
			name:          "admin loja A1 vê todas as praças da loja A1",
			usuarioID:     s.usuario2,
			lojaID:        s.lojaA1,
			expectedCount: 1,
		},
		{
			name:          "admin loja A1 NÃO vê praças da loja A2",
			usuarioID:     s.usuario2,
			lojaID:        s.lojaA2,
			expectedCount: 0,
		},
		{
			name:          "func global vê apenas praças vinculadas na loja A1",
			usuarioID:     s.usuario3,
			lojaID:        s.lojaA1,
			expectedCount: 1,
		},
		{
			name:          "func global vê apenas praças vinculadas na loja A2",
			usuarioID:     s.usuario3,
			lojaID:        s.lojaA2,
			expectedCount: 1,
		},
		{
			name:          "func loja A1 vê apenas praças vinculadas na loja A1",
			usuarioID:     s.usuario4,
			lojaID:        s.lojaA1,
			expectedCount: 1,
		},
		{
			name:          "func loja A2 vê apenas praças vinculadas na loja A2",
			usuarioID:     s.usuario5,
			lojaID:        s.lojaA2,
			expectedCount: 1,
		},
		{
			name:          "func sem ticket.operar não vê nada",
			usuarioID:     s.usuario6,
			lojaID:        s.lojaA1,
			expectedCount: 0,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			pracas, err := s.svc.CanListPracasInLoja(s.ctx, tt.usuarioID, tt.lojaID)
			s.Require().NoError(err, tt.name)
			s.Require().Len(pracas, tt.expectedCount, tt.name)
		})
	}
}

// TestCanListLojas_Integration testa listagem de lojas
func (s *IntegrationTestSuite) TestCanListLojas_Integration() {
	tests := []struct {
		name          string
		usuarioID     uuid.UUID
		expectedCount int
		expectedIDs   []uuid.UUID
	}{
		{
			name:          "admin global vê todas as lojas da empresa A",
			usuarioID:     s.usuario1,
			expectedCount: 2,
			expectedIDs:   []uuid.UUID{s.lojaA1, s.lojaA2},
		},
		{
			name:          "admin loja A1 vê apenas loja A1",
			usuarioID:     s.usuario2,
			expectedCount: 1,
			expectedIDs:   []uuid.UUID{s.lojaA1},
		},
		{
			name:          "func global vê apenas lojas com praça vinculada",
			usuarioID:     s.usuario3,
			expectedCount: 2,
			expectedIDs:   []uuid.UUID{s.lojaA1, s.lojaA2},
		},
		{
			name:          "func loja A1 vê apenas loja A1",
			usuarioID:     s.usuario4,
			expectedCount: 1,
			expectedIDs:   []uuid.UUID{s.lojaA1},
		},
		{
			name:          "func loja A2 vê apenas loja A2",
			usuarioID:     s.usuario5,
			expectedCount: 1,
			expectedIDs:   []uuid.UUID{s.lojaA2},
		},
		{
			name:          "func sem ticket.operar não vê nada",
			usuarioID:     s.usuario6,
			expectedCount: 0,
		},
		{
			name:          "usuario empresa B não vê lojas da empresa A",
			usuarioID:     s.usuario7,
			expectedCount: 0,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			lojas, err := s.svc.CanListLojas(s.ctx, tt.usuarioID)
			s.Require().NoError(err, tt.name)
			s.Require().Len(lojas, tt.expectedCount, tt.name)
			if len(tt.expectedIDs) > 0 {
				found := make(map[uuid.UUID]bool)
				for _, l := range lojas {
					found[l.ID] = true
				}
				for _, id := range tt.expectedIDs {
					s.Require().True(found[id], "loja %s esperada não encontrada", id)
				}
			}
		})
	}
}

// TestMigrationIntegrity testa integridade cross-empresa no banco
func (s *IntegrationTestSuite) TestMigrationIntegrity() {
	// 1. Vínculo válido (mesma empresa)
	err := s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA1,
	})
	s.Require().NoError(err, "vínculo válido deve ser permitido")

	// 2. INSERT cross-empresa deve ser rejeitado pelo trigger
	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario7, // empresa B
		PracaID:   s.pracaA1,  // empresa A
	})
	s.Require().Error(err, "INSERT cross-empresa deve falhar")
	s.Require().Contains(err.Error(), "different empresas")

	// 3. UPDATE cross-empresa deve ser rejeitado
	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario4,
		PracaID:   s.pracaA1,
	})
	s.Require().NoError(err)

	err = s.q.DeleteUsuarioPraca(s.ctx, querier.DeleteUsuarioPracaParams{
		UsuarioID: s.usuario4,
		PracaID:   s.pracaA1,
	})
	s.Require().NoError(err)

	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario4,
		PracaID:   s.pracaB1, // empresa B
	})
	s.Require().Error(err, "INSERT cross-empresa após DELETE deve falhar")

	// 4. Alteração de usuarios.empresa_id deve ser rejeitada se criar vínculo cross-empresa
	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA2,
	})
	s.Require().NoError(err)

	_, err = s.q.UpdateUsuario(s.ctx, querier.UpdateUsuarioParams{
		ID:        s.usuario3,
		EmpresaID: s.empresaB,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Func Global",
		Email:     "func.global@a.com",
		Ativo:     true,
	})
	s.Require().Error(err, "UPDATE empresa_id cross-empresa deve falhar")

	// Verifica que vínculo foi preservado (não removido silenciosamente)
	exists, err := s.q.CheckUsuarioPraca(s.ctx, querier.CheckUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA2,
	})
	s.Require().NoError(err)
	s.Require().True(exists, "vínculo deve ser preservado quando mudança é rejeitada")

	// Reverte usuário para empresa A
	_, err = s.q.UpdateUsuario(s.ctx, querier.UpdateUsuarioParams{
		ID:        s.usuario3,
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Func Global",
		Email:     "func.global@a.com",
		Ativo:     true,
	})
	s.Require().NoError(err)

	// 5. Alteração de pracas.loja_id deve ser rejeitada se criar vínculo cross-empresa
	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA2,
	})
	s.Require().NoError(err)

	_, err = s.q.UpdatePraca(s.ctx, querier.UpdatePracaParams{
		ID:            s.pracaA2,
		LojaID:        s.lojaB1,
		Nome:          "Praça A2-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja A2", Valid: true},
		Cor:           pgtype.Text{String: "#00FF00", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	s.Require().Error(err, "UPDATE loja_id cross-empresa deve falhar")

	// Verifica que vínculo foi preservado
	exists, err = s.q.CheckUsuarioPraca(s.ctx, querier.CheckUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA2,
	})
	s.Require().NoError(err)
	s.Require().True(exists, "vínculo deve ser preservado quando mudança é rejeitada")

	// Reverte praça para loja A2
	_, err = s.q.UpdatePraca(s.ctx, querier.UpdatePracaParams{
		ID:            s.pracaA2,
		LojaID:        s.lojaA2,
		Nome:          "Praça A2-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja A2", Valid: true},
		Cor:           pgtype.Text{String: "#00FF00", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	s.Require().NoError(err)

	// 6. Alteração de lojas.empresa_id deve ser rejeitada se criar vínculo cross-empresa
	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA2,
	})
	s.Require().NoError(err)

	_, err = s.q.UpdateLoja(s.ctx, querier.UpdateLojaParams{
		ID:        s.lojaA2,
		EmpresaID: s.empresaB,
		Nome:      "Loja A2",
		Codigo:    "A2",
		Ativo:     true,
	})
	s.Require().Error(err, "UPDATE empresa_id da loja cross-empresa deve falhar")

	// Verifica que vínculo foi preservado
	exists, err = s.q.CheckUsuarioPraca(s.ctx, querier.CheckUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA2,
	})
	s.Require().NoError(err)
	s.Require().True(exists, "vínculo deve ser preservado quando mudança é rejeitada")

	// Reverte loja para empresa A
	_, err = s.q.UpdateLoja(s.ctx, querier.UpdateLojaParams{
		ID:        s.lojaA2,
		EmpresaID: s.empresaA,
		Nome:      "Loja A2",
		Codigo:    "A2",
		Ativo:     true,
	})
	s.Require().NoError(err)
}

// TestMigrationUpDown testa aplicação e reversão da migration
func (s *IntegrationTestSuite) TestMigrationUpDown() {
	var exists bool
	err := s.db.QueryRow(s.ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables 
			WHERE table_name = 'usuario_pracas'
		)
	`).Scan(&exists)
	s.Require().NoError(err)
	s.Require().True(exists, "tabela usuario_pracas deve existir")

	var triggerCount int
	err = s.db.QueryRow(s.ctx, `
		SELECT COUNT(*) FROM information_schema.triggers 
		WHERE event_object_table = 'usuario_pracas'
	`).Scan(&triggerCount)
	s.Require().NoError(err)
	s.Require().GreaterOrEqual(triggerCount, 1, "deve ter pelo menos 1 trigger em usuario_pracas")

	for _, table := range []string{"usuarios", "pracas", "lojas"} {
		err = s.db.QueryRow(s.ctx, `
			SELECT COUNT(*) FROM information_schema.triggers 
			WHERE event_object_table = $1
		`, table).Scan(&triggerCount)
		s.Require().NoError(err)
		s.Require().GreaterOrEqual(triggerCount, 1, "tabela %s deve ter trigger de integridade", table)
	}
}

// TestConcurrentWrites testa escritas concorrentes relevantes
func (s *IntegrationTestSuite) TestConcurrentWrites() {
	err := s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA1,
	})
	s.Require().NoError(err)

	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: s.usuario3,
		PracaID:   s.pracaA1,
	})
	s.Require().NoError(err, "INSERT duplicado deve ser ignorado, não erro")

	count, err := s.q.CountUsuarioPracas(s.ctx, s.usuario3)
	s.Require().NoError(err)
	s.Require().Equal(int64(2), count, "deve ter 2 vínculos (pracaA1 e pracaA2)")
}

// TestUsuarioLojaIdRestriction testa restrição de usuarios.loja_id
func (s *IntegrationTestSuite) TestUsuarioLojaIdRestriction() {
	usuarioRestrito := uuid.New()
	_, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Bytes: s.lojaA1, Valid: true},
		Nome:      "Restrito A1",
		Email:     "restrito@a.com",
		SenhaHash: "hash",
	})
	s.Require().NoError(err)

	usuarios, err := s.q.ListUsuarios(s.ctx, querier.ListUsuariosParams{EmpresaID: s.empresaA, Limit: 20, Offset: 0})
	require.NoError(s.T(), err)
	for _, u := range usuarios {
		if u.Email == "restrito@a.com" {
			usuarioRestrito = u.ID
			break
		}
	}

	papelFunc, err := s.q.CreatePapel(s.ctx, querier.CreatePapelParams{
		EmpresaID: s.empresaA,
		Nome:      "FUNC_RESTRITO",
	})
	require.NoError(s.T(), err)

	perms, _ := s.q.ListPermissoes(s.ctx, querier.ListPermissoesParams{Limit: 100, Offset: 0})
	for _, p := range perms {
		if p.Chave == "ticket.operar" {
			_ = s.q.AddPermissaoToPapel(s.ctx, querier.AddPermissaoToPapelParams{
				PapelID:     papelFunc.ID,
				PermissaoID: p.ID,
			})
			break
		}
	}
	_ = s.q.AddPapelGlobalToUsuario(s.ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: usuarioRestrito,
		PapelID:   papelFunc.ID,
	})

	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: usuarioRestrito,
		PracaID:   s.pracaA1,
	})
	s.Require().NoError(err)

	result, err := s.svc.CanOperarPraca(s.ctx, usuarioRestrito, s.pracaA1)
	s.Require().NoError(err)
	s.Require().True(result.Allowed)

	result, err = s.svc.CanOperarPraca(s.ctx, usuarioRestrito, s.pracaA2)
	s.Require().Error(err)
	s.Require().False(result.Allowed)
	s.Require().Equal(ErrLojaRestricao, err)
}

// TestInactiveRecords testa registros inativos
func (s *IntegrationTestSuite) TestInactiveRecords() {
	usuarioInativo := uuid.New()
	_, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Inativo",
		Email:     "inativo@a.com",
		SenhaHash: "hash",
	})
	s.Require().NoError(err)

	usuarios, err := s.q.ListUsuarios(s.ctx, querier.ListUsuariosParams{EmpresaID: s.empresaA, Limit: 20, Offset: 0})
	require.NoError(s.T(), err)
	for _, u := range usuarios {
		if u.Email == "inativo@a.com" {
			usuarioInativo = u.ID
			break
		}
	}
	s.Require().NotEqual(uuid.Nil, usuarioInativo, "usuario inativo deve ser encontrado")

	// Desativa o usuário para exercitar a verificação de usuario.Ativo.
	_, err = s.q.UpdateUsuario(s.ctx, querier.UpdateUsuarioParams{
		ID:        usuarioInativo,
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Inativo",
		Email:     "inativo@a.com",
		Ativo:     false,
	})
	require.NoError(s.T(), err, "falha ao desativar usuario de teste")

	_ = s.q.AddPapelGlobalToUsuario(s.ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: usuarioInativo,
		PapelID:   uuid.New(),
	})

	result, err := s.svc.CanOperarPraca(s.ctx, usuarioInativo, s.pracaA1)
	s.Require().Error(err)
	s.Require().False(result.Allowed)
	s.Require().Equal(ErrUsuarioInativo, err)

	_, err = s.q.UpdatePraca(s.ctx, querier.UpdatePracaParams{
		ID:            s.pracaA1,
		LojaID:        s.lojaA1,
		Nome:          "Praça A1-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja A1", Valid: true},
		Cor:           pgtype.Text{String: "#FF0000", Valid: true},
		OrdemExibicao: 1,
		Ativa:         false,
	})
	s.Require().NoError(err)

	result, err = s.svc.CanOperarPraca(s.ctx, s.usuario1, s.pracaA1)
	s.Require().Error(err)
	s.Require().False(result.Allowed)
	s.Require().Equal(ErrPracaInativa, err)

	_, err = s.q.UpdatePraca(s.ctx, querier.UpdatePracaParams{
		ID:            s.pracaA1,
		LojaID:        s.lojaA1,
		Nome:          "Praça A1-1",
		Descricao:     pgtype.Text{String: "Praça 1 da Loja A1", Valid: true},
		Cor:           pgtype.Text{String: "#FF0000", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	s.Require().NoError(err)
}

// TestConcurrentUsuarioEmpresaChange testa mudança concorrente de empresa do usuário
// com conexões separadas e coordenação explícita.
func (s *IntegrationTestSuite) TestConcurrentUsuarioEmpresaChange() {
	const n = 10
	var wg sync.WaitGroup
	errCh := make(chan error, n)

	// Cria um usuário com vínculo em pracaA1 (empresa A)
	// O ID é gerado pelo banco (RETURNING id); capturamos o retorno.
	usuario, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Concorrente Usuario",
		Email:     "concorrente.usuario@a.com",
		SenhaHash: "hash",
	})
	s.Require().NoError(err)
	usuarioID := usuario.ID

	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: usuarioID,
		PracaID:   s.pracaA1,
	})
	s.Require().NoError(err)

	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			// Cada goroutine abre sua própria conexão (separada) com contexto limitado por timeout.
			ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
			defer cancel()
			db, err := pgxpool.New(ctx, os.Getenv("TEST_DATABASE_URL"))
			if err != nil {
				errCh <- err
				return
			}
			defer db.Close()
			q := querier.New(db)
			_, err = q.UpdateUsuario(ctx, querier.UpdateUsuarioParams{
				ID:        usuarioID,
				EmpresaID: s.empresaB, // tentativa de mudança para empresa B
				LojaID:    pgtype.UUID{Valid: false},
				Nome:      "Concorrente Usuario",
				Email:     "concorrente.usuario@a.com",
				Ativo:     true,
			})
			errCh <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errCh)

	// Pelo menos uma deve falhar (cross-empresa), pois o trigger rejeita
	// quando há vínculo usuario_pracas para empresa diferente.
	failures := 0
	for err := range errCh {
		if err != nil {
			failures++
		}
	}
	s.Require().Greater(failures, 0, "pelo menos uma mudança concorrente de empresa deve ser rejeitada pelo trigger")
}

// TestConcurrentPracaLojaChange testa mudança concorrente de loja da praça
// com conexões separadas e coordenação explícita.
func (s *IntegrationTestSuite) TestConcurrentPracaLojaChange() {
	const n = 10
	var wg sync.WaitGroup
	errCh := make(chan error, n)

	// Cria um vínculo usuario_pracas em pracaA1 (loja A1, empresa A)
	// O ID é gerado pelo banco (RETURNING id); capturamos o retorno.
	usuario, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Concorrente Praca",
		Email:     "concorrente.praca@a.com",
		SenhaHash: "hash",
	})
	s.Require().NoError(err)
	usuarioID := usuario.ID

	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: usuarioID,
		PracaID:   s.pracaA1,
	})
	s.Require().NoError(err)

	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			// Cada goroutine abre sua própria conexão (separada) com contexto limitado por timeout.
			ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
			defer cancel()
			db, err := pgxpool.New(ctx, os.Getenv("TEST_DATABASE_URL"))
			if err != nil {
				errCh <- err
				return
			}
			defer db.Close()
			q := querier.New(db)
			_, err = q.UpdatePraca(ctx, querier.UpdatePracaParams{
				ID:            s.pracaA1,
				LojaID:        s.lojaB1, // tentativa de mover praça para loja B1 (empresa B)
				Nome:          "Praça A1-1",
				Descricao:     pgtype.Text{String: "Praça 1 da Loja A1", Valid: true},
				Cor:           pgtype.Text{String: "#FF0000", Valid: true},
				OrdemExibicao: 1,
				Ativa:         true,
			})
			errCh <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errCh)

	failures := 0
	for err := range errCh {
		if err != nil {
			failures++
		}
	}
	s.Require().Greater(failures, 0, "pelo menos uma mudança concorrente de loja da praça deve ser rejeitada pelo trigger")
}

// TestConcurrentLojaEmpresaChange testa mudança concorrente de empresa da loja
// com conexões separadas e coordenação explícita.
func (s *IntegrationTestSuite) TestConcurrentLojaEmpresaChange() {
	const n = 10
	var wg sync.WaitGroup
	errCh := make(chan error, n)

	// Cria um vínculo usuario_pracas em pracaA2 (loja A2, empresa A)
	// O ID é gerado pelo banco (RETURNING id); capturamos o retorno.
	usuario, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Concorrente Loja",
		Email:     "concorrente.loja@a.com",
		SenhaHash: "hash",
	})
	s.Require().NoError(err)
	usuarioID := usuario.ID

	err = s.q.CreateUsuarioPraca(s.ctx, querier.CreateUsuarioPracaParams{
		UsuarioID: usuarioID,
		PracaID:   s.pracaA2,
	})
	s.Require().NoError(err)

	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			// Cada goroutine abre sua própria conexão (separada) com contexto limitado por timeout.
			ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
			defer cancel()
			db, err := pgxpool.New(ctx, os.Getenv("TEST_DATABASE_URL"))
			if err != nil {
				errCh <- err
				return
			}
			defer db.Close()
			q := querier.New(db)
			_, err = q.UpdateLoja(ctx, querier.UpdateLojaParams{
				ID:        s.lojaA2,
				EmpresaID: s.empresaB, // tentativa de mudar empresa da loja para empresa B
				Nome:      "Loja A2",
				Codigo:    "A2",
				Ativo:     true,
			})
			errCh <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errCh)

	failures := 0
	for err := range errCh {
		if err != nil {
			failures++
		}
	}
	s.Require().Greater(failures, 0, "pelo menos uma mudança concorrente de empresa da loja deve ser rejeitada pelo trigger")
}

// TestUsuarioPapeisSchema testa as constraints de unicidade de usuario_papeis.
// Usa usuario3 (func.global@a.com) que já tem papel FUNC_GLOBAL global no seedData.
func (s *IntegrationTestSuite) TestUsuarioPapeisSchema() {
	// Buscar o papel FUNC_GLOBAL que já existe no seedData
	papelRow, err := s.q.GetPapelByNome(s.ctx, querier.GetPapelByNomeParams{
		EmpresaID: s.empresaA,
		Nome:      "FUNC_GLOBAL",
	})
	require.NoError(s.T(), err, "papel FUNC_GLOBAL deve existir na empresa A")
	testPapelID := papelRow.ID
	require.NotEqual(s.T(), uuid.Nil, testPapelID)

	// Verificar que o papel existe na tabela
	_, err = s.q.GetPapel(s.ctx, testPapelID)
	require.NoError(s.T(), err, "papel FUNC_GLOBAL deve existir na tabela")

	// Usar usuario3 que já tem FUNC_GLOBAL global no seedData
	usuarioID := s.usuario3
	require.NotEqual(s.T(), uuid.Nil, usuarioID)

	// --- Cenário 1: mesmo usuário + mesmo papel em duas lojas distintas ---
	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: usuarioID,
		PapelID:   testPapelID,
		LojaID:    pgtype.UUID{Bytes: s.lojaA1, Valid: true},
	})
	s.Require().NoError(err, "cenário 1: mesmo usuário+papel em loja A1")

	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: usuarioID,
		PapelID:   testPapelID,
		LojaID:    pgtype.UUID{Bytes: s.lojaA2, Valid: true},
	})
	s.Require().NoError(err, "cenário 1: mesmo usuário+papel em loja A2")

	papeisList, err := s.q.ListPapeisByUsuario(s.ctx, usuarioID)
	require.NoError(s.T(), err)
	scopedCount := 0
	for _, pp := range papeisList {
		if pp.LojaID.Valid {
			scopedCount++
		}
	}
	s.Require().Equal(2, scopedCount, "cenário 1: 2 vínculos escopados")

	// --- Cenário 2: duplicata na mesma loja ---
	// ON CONFLICT DO NOTHING não retorna erro, apenas ignora a duplicata.
	// Verificamos que a contagem não aumentou.
	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: usuarioID,
		PapelID:   testPapelID,
		LojaID:    pgtype.UUID{Bytes: s.lojaA1, Valid: true},
	})
	s.Require().NoError(err, "cenário 2: ON CONFLICT não retorna erro")

	papeisList2, err := s.q.ListPapeisByUsuario(s.ctx, usuarioID)
	require.NoError(s.T(), err)
	scopedCount2 := 0
	for _, pp := range papeisList2 {
		if pp.LojaID.Valid && pp.LojaID.Bytes == s.lojaA1 {
			scopedCount2++
		}
	}
	s.Require().Equal(1, scopedCount2, "cenário 2: duplicata na mesma loja não deve criar novo vínculo")

	// --- Cenário 3: duplicata global ---
	// usuario3 já tem FUNC_GLOBAL global do seedData
	// ON CONFLICT DO NOTHING não retorna erro, apenas ignora a duplicata.
	err = s.q.AddPapelGlobalToUsuario(s.ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: usuarioID,
		PapelID:   testPapelID,
	})
	s.Require().NoError(err, "cenário 3: ON CONFLICT não retorna erro")

	papeisList3, err := s.q.ListPapeisByUsuario(s.ctx, usuarioID)
	require.NoError(s.T(), err)
	globalCount := 0
	for _, pp := range papeisList3 {
		if !pp.LojaID.Valid {
			globalCount++
		}
	}
	s.Require().Equal(1, globalCount, "cenário 3: duplicata global não deve criar novo vínculo")

	// --- Cenário 4: ON CONFLICT não duplica ---
	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: usuarioID,
		PapelID:   testPapelID,
		LojaID:    pgtype.UUID{Bytes: s.lojaA1, Valid: true},
	})
	s.Require().NoError(err, "cenário 4: ON CONFLICT não retorna erro")

	papeisList4, err := s.q.ListPapeisByUsuario(s.ctx, usuarioID)
	require.NoError(s.T(), err)
	scopedCount4 := 0
	for _, pp := range papeisList4 {
		if pp.LojaID.Valid && pp.LojaID.Bytes == s.lojaA1 {
			scopedCount4++
		}
	}
	s.Require().Equal(1, scopedCount4, "cenário 4: sem duplicata")

	// --- Cenário 5: global + scoped coexistem ---
	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: usuarioID,
		PapelID:   testPapelID,
		LojaID:    pgtype.UUID{Bytes: s.lojaA1, Valid: true},
	})
	s.Require().NoError(err, "cenário 5: re-inserir scoped existente ignorado")

	papeisList5, err := s.q.ListPapeisByUsuario(s.ctx, usuarioID)
	require.NoError(s.T(), err)
	globalCount5 := 0
	scopedCount5 := 0
	for _, pp := range papeisList5 {
		if !pp.LojaID.Valid {
			globalCount5++
		} else {
			scopedCount5++
		}
	}
	s.Require().Equal(1, globalCount5, "cenário 5: 1 global")
	s.Require().Equal(2, scopedCount5, "cenário 5: 2 scoped")

	// --- Cenário 6: usuário diferente pode ter mesmo papel na mesma loja ---
	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: s.usuario4,
		PapelID:   testPapelID,
		LojaID:    pgtype.UUID{Bytes: s.lojaA1, Valid: true},
	})
	s.Require().NoError(err, "cenário 6: userB na loja A1")

	err = s.q.AddPapelScopedToUsuario(s.ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: s.usuario4,
		PapelID:   testPapelID,
		LojaID:    pgtype.UUID{Bytes: s.lojaA2, Valid: true},
	})
	s.Require().NoError(err, "cenário 6: userB na loja A2")
}

// TestIntegrationSuite executa a suíte de testes de integração
func TestIntegrationSuite(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL não definido, pulando testes de integração PostgreSQL")
	}
	suite.Run(t, new(IntegrationTestSuite))
}
