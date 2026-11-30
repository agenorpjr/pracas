package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// EmpresaDeleteIntegrationSuite valida o hard delete de empresa (5.55) contra
// o PostgreSQL descartável provisionado por scripts/test-auth-integration.sh.
//
// Cobre: bloqueio de empresa com loja ativa, cascata completa (loja, praça,
// usuário, ticket e ticket_praca) e bloqueio da própria empresa da plataforma.
type EmpresaDeleteIntegrationSuite struct {
	suite.Suite
	db  *pgxpool.Pool
	q   *querier.Queries
	h   *Handler
	ctx context.Context

	plataformaEmpresa uuid.UUID
	plataformaAdmin   uuid.UUID
	claims            *auth.Claims
}

func (s *EmpresaDeleteIntegrationSuite) SetupSuite() {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		s.T().Fatal("TEST_DATABASE_URL não definido; execute via scripts/test-auth-integration.sh")
	}

	u, err := url.Parse(dbURL)
	require.NoError(s.T(), err, "TEST_DATABASE_URL inválido")
	if u.Path != "/"+POSTGRES_DB_TEST {
		s.T().Fatalf("banco de destino não é o banco de teste esperado: path=%q", u.Path)
	}

	s.ctx = context.Background()
	s.db, err = pgxpool.New(s.ctx, dbURL)
	require.NoError(s.T(), err, "falha ao conectar no banco de teste")
	require.NoError(s.T(), s.db.Ping(s.ctx), "falha ao fazer ping no banco de teste")

	s.q = querier.New(s.db)
	jwtManager := auth.NewJWTManager("chamada-pracas-secret-key-change-in-production", 15*time.Minute, 7*24*time.Hour)
	s.h = NewHandler(s.q, jwtManager, s.db)

	// Empresa "plataforma" com um super-admin (cross-tenant).
	plataforma, err := s.q.CreateEmpresa(s.ctx, querier.CreateEmpresaParams{
		Nome: "Plataforma Delete Test",
		Cnpj: uniqueCnpj(),
	})
	require.NoError(s.T(), err)
	s.plataformaEmpresa = plataforma.ID

	admin, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: plataforma.ID,
		LojaID:    pgtype.UUID{},
		Nome:      "Super Admin Delete",
		Email:     "super.delete." + uuid.NewString()[:8] + "@teste.local",
		SenhaHash: "hash",
	})
	require.NoError(s.T(), err)
	require.NoError(s.T(), s.q.SetPlatformAdmin(s.ctx, querier.SetPlatformAdminParams{
		ID:              admin.ID,
		IsPlatformAdmin: true,
	}))
	s.plataformaAdmin = admin.ID
	s.claims = &auth.Claims{UsuarioID: admin.ID, EmpresaID: plataforma.ID}
}

func (s *EmpresaDeleteIntegrationSuite) TearDownSuite() {
	if s.db == nil {
		return
	}
	if s.plataformaEmpresa != uuid.Nil {
		s.cleanupEmpresa(s.plataformaEmpresa)
	}
	s.db.Close()
}

// createTenant cria empresa + loja + praça + usuário + ticket + ticket_praca.
func (s *EmpresaDeleteIntegrationSuite) createTenant(nome string) (empresaID, lojaID, pracaID, usuarioID, ticketID uuid.UUID) {
	empresa, err := s.q.CreateEmpresa(s.ctx, querier.CreateEmpresaParams{Nome: nome, Cnpj: uniqueCnpj()})
	require.NoError(s.T(), err)
	empresaID = empresa.ID

	loja, err := s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: empresaID,
		Nome:      "Loja " + nome,
		Codigo:    "L" + uuid.NewString()[:8],
	})
	require.NoError(s.T(), err)
	lojaID = loja.ID

	praca, err := s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        lojaID,
		Nome:          "Praça " + nome,
		Descricao:     pgtype.Text{},
		Cor:           pgtype.Text{String: "#2563EB", Valid: true},
		OrdemExibicao: 0,
		Ativa:         true,
	})
	require.NoError(s.T(), err)
	pracaID = praca.ID

	usuario, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: empresaID,
		LojaID:    pgtype.UUID{Bytes: lojaID, Valid: true},
		Nome:      "Admin " + nome,
		Email:     "admin." + uuid.NewString()[:8] + "@teste.local",
		SenhaHash: "hash",
	})
	require.NoError(s.T(), err)
	usuarioID = usuario.ID

	ticket, err := s.q.CreateTicket(s.ctx, querier.CreateTicketParams{
		LojaID:         lojaID,
		NumeroSenha:    "A001",
		DataReferencia: pgtype.Date{Time: time.Now(), Valid: true},
		Sequencia:      1,
	})
	require.NoError(s.T(), err)
	ticketID = ticket.ID

	_, err = s.q.CreateTicketPraca(s.ctx, querier.CreateTicketPracaParams{
		TicketID: ticketID,
		PracaID:  pracaID,
	})
	require.NoError(s.T(), err)

	return empresaID, lojaID, pracaID, usuarioID, ticketID
}

func (s *EmpresaDeleteIntegrationSuite) deleteEmpresa(empresaID uuid.UUID) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.h.DeleteEmpresa(rec, makeEmpresaDeleteRequest(s.T(), empresaID, s.claims))
	return rec
}

// cleanupEmpresa remove qualquer resíduo do teste usando a mesma cascata do
// handler (ordem das FKs RESTRICT).
func (s *EmpresaDeleteIntegrationSuite) cleanupEmpresa(empresaID uuid.UUID) {
	tx, err := s.db.Begin(s.ctx)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback(s.ctx) }()
	for _, stmt := range deleteEmpresaStatements {
		if _, err := tx.Exec(s.ctx, stmt, empresaID); err != nil {
			return
		}
	}
	_ = tx.Commit(s.ctx)
}

func (s *EmpresaDeleteIntegrationSuite) TestDeleteEmpresaRejectsActiveLoja() {
	empresaID, _, _, _, _ := s.createTenant("Ativa " + uuid.NewString()[:8])
	defer s.cleanupEmpresa(empresaID)

	rec := s.deleteEmpresa(empresaID)
	require.Equal(s.T(), http.StatusConflict, rec.Code)

	// A empresa continua existindo.
	_, err := s.q.GetEmpresa(s.ctx, empresaID)
	require.NoError(s.T(), err)
}

func (s *EmpresaDeleteIntegrationSuite) TestDeleteEmpresaCascade() {
	empresaID, lojaID, pracaID, usuarioID, ticketID := s.createTenant("Cascata " + uuid.NewString()[:8])
	defer s.cleanupEmpresa(empresaID)

	// Desativa a loja: o hard delete só é permitido sem lojas ativas.
	loja, err := s.q.GetLoja(s.ctx, lojaID)
	require.NoError(s.T(), err)
	_, err = s.q.UpdateLoja(s.ctx, querier.UpdateLojaParams{
		ID:        loja.ID,
		EmpresaID: empresaID,
		Nome:      loja.Nome,
		Codigo:    loja.Codigo,
		Ativo:     false,
	})
	require.NoError(s.T(), err)

	rec := s.deleteEmpresa(empresaID)
	require.Equal(s.T(), http.StatusNoContent, rec.Code)

	_, err = s.q.GetEmpresa(s.ctx, empresaID)
	require.ErrorIs(s.T(), err, pgx.ErrNoRows)
	_, err = s.q.GetLoja(s.ctx, lojaID)
	require.ErrorIs(s.T(), err, pgx.ErrNoRows)
	_, err = s.q.GetPraca(s.ctx, pracaID)
	require.ErrorIs(s.T(), err, pgx.ErrNoRows)
	_, err = s.q.GetUsuario(s.ctx, usuarioID)
	require.ErrorIs(s.T(), err, pgx.ErrNoRows)
	_, err = s.q.GetTicket(s.ctx, ticketID)
	require.ErrorIs(s.T(), err, pgx.ErrNoRows)
	_, err = s.q.GetTicketPraca(s.ctx, querier.GetTicketPracaParams{TicketID: ticketID, PracaID: pracaID})
	require.ErrorIs(s.T(), err, pgx.ErrNoRows)
}

func (s *EmpresaDeleteIntegrationSuite) TestDeleteEmpresaRejectsPlatformEmpresa() {
	rec := s.deleteEmpresa(s.plataformaEmpresa)
	require.Equal(s.T(), http.StatusConflict, rec.Code)

	_, err := s.q.GetEmpresa(s.ctx, s.plataformaEmpresa)
	require.NoError(s.T(), err)
}

func TestEmpresaDeleteIntegrationSuite(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL não definido; execute via scripts/test-auth-integration.sh")
	}
	suite.Run(t, new(EmpresaDeleteIntegrationSuite))
}

// uniqueCnpj gera um valor único para a coluna cnpj (o schema não valida o
// formato no banco; a validação de dígitos é do handler).
func uniqueCnpj() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")[:14]
}
