package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// TicketListIntegrationSuite valida a listagem de tickets com o querier real
// conectado ao PostgreSQL descartável provisionado por
// scripts/test-auth-integration.sh.
//
// As fixtures são exclusivas desta suíte e a limpeza remove apenas os IDs
// criados aqui (sem TRUNCATE global).
type TicketListIntegrationSuite struct {
	suite.Suite
	db         *pgxpool.Pool
	q          *querier.Queries
	h          *Handler
	jwtManager *auth.JWTManager
	ctx        context.Context

	empresaA uuid.UUID
	empresaB uuid.UUID
	// A autorização é resolvida no banco: cada empresa precisa de um usuário
	// real com o papel ADMIN global.
	usuarioA uuid.UUID
	usuarioB uuid.UUID
	lojaA1   uuid.UUID
	lojaA2   uuid.UUID
	lojaB1   uuid.UUID
	pracaA1  uuid.UUID
	pracaA2  uuid.UUID
	pracaB1  uuid.UUID
	ticketA1 uuid.UUID // duas praças (Bebidas, Padaria)
	ticketA2 uuid.UUID // uma praça (Bebidas)
	ticketA3 uuid.UUID // uma praça (Padaria)
	ticketB1 uuid.UUID // uma praça (Bebidas B1)
}

func (s *TicketListIntegrationSuite) SetupSuite() {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		s.T().Fatal("TEST_DATABASE_URL não definido; execute via scripts/test-auth-integration.sh")
	}

	// Validação de segurança: rejeitar conexão ao banco operacional.
	u, err := url.Parse(dbURL)
	require.NoError(s.T(), err, "TEST_DATABASE_URL inválido")
	if u.Path != "/"+POSTGRES_DB_TEST {
		s.T().Fatalf("banco de destino não é o banco de teste esperado: path=%q", u.Path)
	}

	s.ctx = context.Background()

	s.db, err = pgxpool.New(s.ctx, dbURL)
	require.NoError(s.T(), err, "falha ao conectar no banco de teste")

	if err := s.db.Ping(s.ctx); err != nil {
		s.T().Fatalf("falha ao fazer ping no banco de teste: %v", err)
	}

	s.q = querier.New(s.db)
	s.jwtManager = auth.NewJWTManager("chamada-pracas-secret-key-change-in-production", 15*time.Minute, 7*24*time.Hour)
	s.h = NewHandler(s.q, s.jwtManager, s.db)

	s.seedData()
}

func (s *TicketListIntegrationSuite) TearDownSuite() {
	if s.db != nil {
		s.cleanup()
		s.db.Close()
	}
}

func (s *TicketListIntegrationSuite) cleanup() {
	ticketIDs := []uuid.UUID{s.ticketA1, s.ticketA2, s.ticketA3, s.ticketB1}
	pracaIDs := []uuid.UUID{s.pracaA1, s.pracaA2, s.pracaB1}
	lojaIDs := []uuid.UUID{s.lojaA1, s.lojaA2, s.lojaB1}
	empresaIDs := []uuid.UUID{s.empresaA, s.empresaB}

	_, _ = s.db.Exec(s.ctx, `DELETE FROM ticket_pracas WHERE ticket_id = ANY($1::uuid[])`, ticketIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM tickets WHERE id = ANY($1::uuid[])`, ticketIDs)
	// usuarios.empresa_id é FK RESTRICT: remove os usuários antes das empresas.
	_, _ = s.db.Exec(s.ctx, `DELETE FROM usuario_papeis WHERE usuario_id IN (SELECT id FROM usuarios WHERE empresa_id = ANY($1::uuid[]))`, empresaIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM usuarios WHERE empresa_id = ANY($1::uuid[])`, empresaIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM pracas WHERE id = ANY($1::uuid[])`, pracaIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM lojas WHERE id = ANY($1::uuid[])`, lojaIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM empresas WHERE id = ANY($1::uuid[])`, empresaIDs)
}

func (s *TicketListIntegrationSuite) seedData() {
	// Empresas
	_, err := s.q.CreateEmpresa(s.ctx, querier.CreateEmpresaParams{
		Nome: "Empresa Listagem A",
		Cnpj: "33.333.333/0001-33",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateEmpresa(s.ctx, querier.CreateEmpresaParams{
		Nome: "Empresa Listagem B",
		Cnpj: "44.444.444/0001-44",
	})
	require.NoError(s.T(), err)

	empA, err := s.q.GetEmpresaByCNPJ(s.ctx, "33.333.333/0001-33")
	require.NoError(s.T(), err)
	s.empresaA = empA.ID

	empB, err := s.q.GetEmpresaByCNPJ(s.ctx, "44.444.444/0001-44")
	require.NoError(s.T(), err)
	s.empresaB = empB.ID

	// Usuários ADMIN globais (o papel ADMIN é criado pelo trigger da empresa).
	s.usuarioA = s.createAdminUsuario(s.empresaA, "admin.listagem.a")
	s.usuarioB = s.createAdminUsuario(s.empresaB, "admin.listagem.b")

	// Lojas
	_, err = s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaA,
		Nome:      "Loja Listagem A1",
		Codigo:    "LA1",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaA,
		Nome:      "Loja Listagem A2 vazia",
		Codigo:    "LA2",
	})
	require.NoError(s.T(), err)

	_, err = s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaB,
		Nome:      "Loja Listagem B1",
		Codigo:    "LB1",
	})
	require.NoError(s.T(), err)

	lojasA, err := s.q.ListLojas(s.ctx, querier.ListLojasParams{EmpresaID: s.empresaA, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, l := range lojasA {
		switch l.Codigo {
		case "LA1":
			s.lojaA1 = l.ID
		case "LA2":
			s.lojaA2 = l.ID
		}
	}

	lojasB, err := s.q.ListLojas(s.ctx, querier.ListLojasParams{EmpresaID: s.empresaB, Limit: 10, Offset: 0})
	require.NoError(s.T(), err)
	for _, l := range lojasB {
		if l.Codigo == "LB1" {
			s.lojaB1 = l.ID
		}
	}

	require.NotEqual(s.T(), uuid.Nil, s.lojaA1, "loja A1 não criada")
	require.NotEqual(s.T(), uuid.Nil, s.lojaA2, "loja A2 não criada")
	require.NotEqual(s.T(), uuid.Nil, s.lojaB1, "loja B1 não criada")

	// Praças: duas em A1, uma em B1
	pracaA1, err := s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaA1,
		Nome:          "Bebidas",
		Descricao:     pgtype.Text{String: "Praça de bebidas", Valid: true},
		Cor:           pgtype.Text{String: "#FF0000", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)
	s.pracaA1 = pracaA1.ID

	pracaA2, err := s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaA1,
		Nome:          "Padaria",
		Descricao:     pgtype.Text{String: "Praça de padaria", Valid: true},
		Cor:           pgtype.Text{String: "#00FF00", Valid: true},
		OrdemExibicao: 2,
		Ativa:         true,
	})
	require.NoError(s.T(), err)
	s.pracaA2 = pracaA2.ID

	pracaB1, err := s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaB1,
		Nome:          "Bebidas B1",
		Descricao:     pgtype.Text{String: "Praça de bebidas da loja B1", Valid: true},
		Cor:           pgtype.Text{String: "#0000FF", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)
	s.pracaB1 = pracaB1.ID

	// Tickets: três em A1 e um em B1
	dataRef := pgtype.Date{Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Valid: true}

	// sequencia é NOT NULL e única por loja+dia (migration 000012).
	ticketA1, err := s.q.CreateTicket(s.ctx, querier.CreateTicketParams{
		LojaID:         s.lojaA1,
		NumeroSenha:    "A001",
		DataReferencia: dataRef,
		Sequencia:      1,
	})
	require.NoError(s.T(), err)
	s.ticketA1 = ticketA1.ID

	ticketA2, err := s.q.CreateTicket(s.ctx, querier.CreateTicketParams{
		LojaID:         s.lojaA1,
		NumeroSenha:    "A002",
		DataReferencia: dataRef,
		Sequencia:      2,
	})
	require.NoError(s.T(), err)
	s.ticketA2 = ticketA2.ID

	ticketA3, err := s.q.CreateTicket(s.ctx, querier.CreateTicketParams{
		LojaID:         s.lojaA1,
		NumeroSenha:    "A003",
		DataReferencia: dataRef,
		Sequencia:      3,
	})
	require.NoError(s.T(), err)
	s.ticketA3 = ticketA3.ID

	ticketB1, err := s.q.CreateTicket(s.ctx, querier.CreateTicketParams{
		LojaID:         s.lojaB1,
		NumeroSenha:    "B001",
		DataReferencia: dataRef,
		Sequencia:      1,
	})
	require.NoError(s.T(), err)
	s.ticketB1 = ticketB1.ID

	// Timestamps distintos para ordenação determinística (criado_em DESC).
	_, err = s.db.Exec(s.ctx, `UPDATE tickets SET criado_em = $2 WHERE id = $1`,
		s.ticketA1, time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	require.NoError(s.T(), err)
	_, err = s.db.Exec(s.ctx, `UPDATE tickets SET criado_em = $2 WHERE id = $1`,
		s.ticketA2, time.Date(2026, 1, 1, 10, 1, 0, 0, time.UTC))
	require.NoError(s.T(), err)
	_, err = s.db.Exec(s.ctx, `UPDATE tickets SET criado_em = $2 WHERE id = $1`,
		s.ticketA3, time.Date(2026, 1, 1, 10, 2, 0, 0, time.UTC))
	require.NoError(s.T(), err)
	_, err = s.db.Exec(s.ctx, `UPDATE tickets SET criado_em = $2 WHERE id = $1`,
		s.ticketB1, time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	require.NoError(s.T(), err)

	// Vínculos ticket-praça
	links := []struct {
		ticketID uuid.UUID
		pracaID  uuid.UUID
	}{
		{s.ticketA1, s.pracaA1},
		{s.ticketA1, s.pracaA2},
		{s.ticketA2, s.pracaA1},
		{s.ticketA3, s.pracaA2},
		{s.ticketB1, s.pracaB1},
	}
	for _, link := range links {
		_, err := s.q.CreateTicketPraca(s.ctx, querier.CreateTicketPracaParams{
			TicketID: link.ticketID,
			PracaID:  link.pracaID,
		})
		require.NoError(s.T(), err)
	}
}

// createAdminUsuario cria um usuário com o papel ADMIN global da empresa.
func (s *TicketListIntegrationSuite) createAdminUsuario(empresaID uuid.UUID, prefixo string) uuid.UUID {
	usuario, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: empresaID,
		LojaID:    pgtype.UUID{},
		Nome:      "Admin " + prefixo,
		Email:     prefixo + "." + uuid.NewString()[:8] + "@teste.local",
		SenhaHash: "hash",
	})
	require.NoError(s.T(), err)
	papel, err := s.q.GetPapelByNome(s.ctx, querier.GetPapelByNomeParams{EmpresaID: empresaID, Nome: "ADMIN"})
	require.NoError(s.T(), err)
	require.NoError(s.T(), s.q.AddPapelGlobalToUsuario(s.ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: usuario.ID,
		PapelID:   papel.ID,
	}))
	return usuario.ID
}

// listTickets chama o handler real com claims da empresa informada.
func (s *TicketListIntegrationSuite) listTickets(lojaID, empresaID uuid.UUID, limit, offset int) (*httptest.ResponseRecorder, ListTicketsResponse) {
	usuarioID := s.usuarioA
	if empresaID == s.empresaB {
		usuarioID = s.usuarioB
	}
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar", "loja.gerenciar"},
	}

	path := fmt.Sprintf("/api/v1/lojas/%s/tickets?limit=%d&offset=%d", lojaID, limit, offset)
	w, req := makeTicketRequest(s.T(), http.MethodGet, path, nil, "", claims)
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	s.h.ListTickets(w, req)

	var resp ListTicketsResponse
	if w.Code == http.StatusOK {
		require.NoError(s.T(), json.NewDecoder(w.Body).Decode(&resp))
	}
	return w, resp
}

func (s *TicketListIntegrationSuite) TestA1FirstPage() {
	w, resp := s.listTickets(s.lojaA1, s.empresaA, 2, 0)

	require.Equal(s.T(), http.StatusOK, w.Code, "body: %s", w.Body.String())
	require.Equal(s.T(), 3, resp.Total, "total deve considerar todos os tickets de A1")
	require.Equal(s.T(), 2, resp.Limit)
	require.Equal(s.T(), 0, resp.Offset)
	require.Len(s.T(), resp.Tickets, 2)

	// Ordem real da query: criado_em DESC → A003, A002
	require.Equal(s.T(), s.ticketA3, resp.Tickets[0].ID)
	require.Equal(s.T(), s.ticketA2, resp.Tickets[1].ID)

	for _, ticket := range resp.Tickets {
		require.Equal(s.T(), s.lojaA1, ticket.LojaID, "listagem não deve trazer tickets de outra loja")
	}
}

func (s *TicketListIntegrationSuite) TestA1SecondPage() {
	w, resp := s.listTickets(s.lojaA1, s.empresaA, 2, 2)

	require.Equal(s.T(), http.StatusOK, w.Code, "body: %s", w.Body.String())
	require.Equal(s.T(), 3, resp.Total, "total deve permanecer 3 na segunda página")
	require.Equal(s.T(), 2, resp.Offset)
	require.Len(s.T(), resp.Tickets, 1)
	require.Equal(s.T(), s.ticketA1, resp.Tickets[0].ID)
	require.Equal(s.T(), s.lojaA1, resp.Tickets[0].LojaID)
}

func (s *TicketListIntegrationSuite) TestPracasPerTicket() {
	w, resp := s.listTickets(s.lojaA1, s.empresaA, 50, 0)

	require.Equal(s.T(), http.StatusOK, w.Code, "body: %s", w.Body.String())
	require.Len(s.T(), resp.Tickets, 3)

	byID := make(map[uuid.UUID]TicketResponse, len(resp.Tickets))
	for _, ticket := range resp.Tickets {
		byID[ticket.ID] = ticket
	}

	// Ticket com duas praças: nomes e ordem (ordem_exibicao, nome)
	t1, ok := byID[s.ticketA1]
	require.True(s.T(), ok, "ticket A1 deve estar na listagem")
	require.Len(s.T(), t1.Pracas, 2)
	require.Equal(s.T(), "Bebidas", t1.Pracas[0].PracaNome)
	require.Equal(s.T(), "Padaria", t1.Pracas[1].PracaNome)
	require.Equal(s.T(), s.pracaA1, t1.Pracas[0].PracaID)
	require.Equal(s.T(), s.pracaA2, t1.Pracas[1].PracaID)

	// Ticket com uma praça
	t2, ok := byID[s.ticketA2]
	require.True(s.T(), ok, "ticket A2 deve estar na listagem")
	require.Len(s.T(), t2.Pracas, 1)
	require.Equal(s.T(), "Bebidas", t2.Pracas[0].PracaNome)
	require.Equal(s.T(), s.pracaA1, t2.Pracas[0].PracaID)

	t3, ok := byID[s.ticketA3]
	require.True(s.T(), ok, "ticket A3 deve estar na listagem")
	require.Len(s.T(), t3.Pracas, 1)
	require.Equal(s.T(), "Padaria", t3.Pracas[0].PracaNome)
	require.Equal(s.T(), s.pracaA2, t3.Pracas[0].PracaID)

	// Nenhuma praça de B1 deve aparecer em tickets de A1
	for _, ticket := range resp.Tickets {
		for _, praca := range ticket.Pracas {
			require.NotEqual(s.T(), s.pracaB1, praca.PracaID, "praça de B1 associada a ticket de A1")
		}
	}
}

func (s *TicketListIntegrationSuite) TestA2Empty() {
	w, resp := s.listTickets(s.lojaA2, s.empresaA, 50, 0)

	require.Equal(s.T(), http.StatusOK, w.Code, "body: %s", w.Body.String())
	require.Equal(s.T(), 0, resp.Total)
	require.NotNil(s.T(), resp.Tickets, "tickets deve ser [] e não null")
	require.Len(s.T(), resp.Tickets, 0)
}

func (s *TicketListIntegrationSuite) TestB1WithEmpresaB() {
	w, resp := s.listTickets(s.lojaB1, s.empresaB, 50, 0)

	require.Equal(s.T(), http.StatusOK, w.Code, "body: %s", w.Body.String())
	require.Equal(s.T(), 1, resp.Total)
	require.Len(s.T(), resp.Tickets, 1)
	require.Equal(s.T(), s.ticketB1, resp.Tickets[0].ID)
	require.Equal(s.T(), s.lojaB1, resp.Tickets[0].LojaID)
	require.Len(s.T(), resp.Tickets[0].Pracas, 1)
	require.Equal(s.T(), "Bebidas B1", resp.Tickets[0].Pracas[0].PracaNome)
	require.Equal(s.T(), s.pracaB1, resp.Tickets[0].Pracas[0].PracaID)
}

func (s *TicketListIntegrationSuite) TestB1WithEmpresaA_Returns404() {
	w, _ := s.listTickets(s.lojaB1, s.empresaA, 50, 0)

	require.Equal(s.T(), http.StatusNotFound, w.Code, "empresa A não pode listar tickets de B1")
	require.NotContains(s.T(), w.Body.String(), "B001", "resposta 404 não deve expor dados de B1")
}

// TestTicketListIntegrationSuite executa a suíte de integração da listagem de tickets.
func TestTicketListIntegrationSuite(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL não definido, pulando testes de integração da listagem de tickets")
	}
	suite.Run(t, new(TicketListIntegrationSuite))
}
