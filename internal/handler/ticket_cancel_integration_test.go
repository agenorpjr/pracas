package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/events"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// TicketCancelIntegrationSuite valida o protocolo transacional de cancelamento
// contra o PostgreSQL descartável provisionado por
// scripts/test-auth-integration.sh.
//
// As fixtures são exclusivas desta suíte e a limpeza remove apenas os IDs
// criados aqui (sem TRUNCATE global).
type TicketCancelIntegrationSuite struct {
	suite.Suite
	db     *pgxpool.Pool
	q      *querier.Queries
	h      *Handler
	server *httptest.Server
	ctx    context.Context

	empresaA uuid.UUID
	lojaA    uuid.UUID
	pracaA1  uuid.UUID
	pracaA2  uuid.UUID
	empresaB uuid.UUID
	lojaB    uuid.UUID
	pracaB1  uuid.UUID

	usuarioID uuid.UUID
	token     string
	claims    *auth.Claims

	createdTickets []uuid.UUID
	senhaSeq       int
}

func (s *TicketCancelIntegrationSuite) SetupSuite() {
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

	s.seedData()

	// A autorização é resolvida no banco (não nos claims do JWT): o usuário
	// precisa existir e ter o papel ADMIN global da empresa. O papel ADMIN é
	// criado pelo trigger create_empresa_fixed_roles (migration 000011/000016).
	usuario, err := s.q.CreateUsuario(s.ctx, querier.CreateUsuarioParams{
		EmpresaID: s.empresaA,
		LojaID:    pgtype.UUID{},
		Nome:      "Admin Cancelamento",
		Email:     "admin.cancel." + uuid.NewString()[:8] + "@teste.local",
		SenhaHash: "hash",
	})
	require.NoError(s.T(), err)
	papelAdmin, err := s.q.GetPapelByNome(s.ctx, querier.GetPapelByNomeParams{EmpresaID: s.empresaA, Nome: "ADMIN"})
	require.NoError(s.T(), err)
	require.NoError(s.T(), s.q.AddPapelGlobalToUsuario(s.ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: usuario.ID,
		PapelID:   papelAdmin.ID,
	}))

	s.usuarioID = usuario.ID
	s.token, err = jwtManager.Generate(s.usuarioID, s.empresaA, nil, []string{"ADMIN"}, []string{"ticket.gerenciar", "ticket.operar"})
	require.NoError(s.T(), err)
	s.claims = &auth.Claims{
		UsuarioID:  s.usuarioID,
		EmpresaID:  s.empresaA,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar", "ticket.operar"},
	}

	publicRouter := chi.NewRouter()
	publicRouter.Get("/api/v1/publico/painel/{loja_id}", s.h.GetPublicoPainel)
	publicRouter.Get("/api/v1/publico/painel/{loja_id}/stream", s.h.StreamPublicoPainel)
	s.server = httptest.NewServer(publicRouter)
}

func (s *TicketCancelIntegrationSuite) TearDownSuite() {
	if s.server != nil {
		s.server.Close()
	}
	if s.db != nil {
		s.cleanup()
		s.db.Close()
	}
}

func (s *TicketCancelIntegrationSuite) SetupTest() {
	s.createdTickets = nil
}

func (s *TicketCancelIntegrationSuite) TearDownTest() {
	if len(s.createdTickets) == 0 {
		return
	}
	_, _ = s.db.Exec(s.ctx, `DELETE FROM ticket_pracas WHERE ticket_id = ANY($1::uuid[])`, s.createdTickets)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM tickets WHERE id = ANY($1::uuid[])`, s.createdTickets)
	s.createdTickets = nil
}

func (s *TicketCancelIntegrationSuite) cleanup() {
	ticketIDs := s.createdTickets
	if len(ticketIDs) > 0 {
		_, _ = s.db.Exec(s.ctx, `DELETE FROM ticket_pracas WHERE ticket_id = ANY($1::uuid[])`, ticketIDs)
		_, _ = s.db.Exec(s.ctx, `DELETE FROM tickets WHERE id = ANY($1::uuid[])`, ticketIDs)
	}

	pracaIDs := []uuid.UUID{s.pracaA1, s.pracaA2, s.pracaB1}
	lojaIDs := []uuid.UUID{s.lojaA, s.lojaB}
	empresaIDs := []uuid.UUID{s.empresaA, s.empresaB}

	// usuarios.empresa_id é FK RESTRICT: remove os usuários antes das empresas.
	_, _ = s.db.Exec(s.ctx, `DELETE FROM usuario_papeis WHERE usuario_id IN (SELECT id FROM usuarios WHERE empresa_id = ANY($1::uuid[]))`, empresaIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM usuarios WHERE empresa_id = ANY($1::uuid[])`, empresaIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM pracas WHERE id = ANY($1::uuid[])`, pracaIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM lojas WHERE id = ANY($1::uuid[])`, lojaIDs)
	_, _ = s.db.Exec(s.ctx, `DELETE FROM empresas WHERE id = ANY($1::uuid[])`, empresaIDs)
}

func (s *TicketCancelIntegrationSuite) seedData() {
	suffix := uuid.NewString()[:8]

	empA, err := s.q.CreateEmpresa(s.ctx, querier.CreateEmpresaParams{
		Nome: "Empresa Cancelamento A",
		Cnpj: "cancel-a-" + suffix,
	})
	require.NoError(s.T(), err)
	s.empresaA = empA.ID

	empB, err := s.q.CreateEmpresa(s.ctx, querier.CreateEmpresaParams{
		Nome: "Empresa Cancelamento B",
		Cnpj: "cancel-b-" + suffix,
	})
	require.NoError(s.T(), err)
	s.empresaB = empB.ID

	lojaA, err := s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaA,
		Nome:      "Loja Cancelamento A",
		Codigo:    "CA-" + suffix,
	})
	require.NoError(s.T(), err)
	s.lojaA = lojaA.ID

	lojaB, err := s.q.CreateLoja(s.ctx, querier.CreateLojaParams{
		EmpresaID: s.empresaB,
		Nome:      "Loja Cancelamento B",
		Codigo:    "CB-" + suffix,
	})
	require.NoError(s.T(), err)
	s.lojaB = lojaB.ID

	pracaA1, err := s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaA,
		Nome:          "Praça A1",
		Descricao:     pgtype.Text{String: "Praça A1", Valid: true},
		Cor:           pgtype.Text{String: "#FF0000", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)
	s.pracaA1 = pracaA1.ID

	pracaA2, err := s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaA,
		Nome:          "Praça A2",
		Descricao:     pgtype.Text{String: "Praça A2", Valid: true},
		Cor:           pgtype.Text{String: "#00FF00", Valid: true},
		OrdemExibicao: 2,
		Ativa:         true,
	})
	require.NoError(s.T(), err)
	s.pracaA2 = pracaA2.ID

	pracaB1, err := s.q.CreatePraca(s.ctx, querier.CreatePracaParams{
		LojaID:        s.lojaB,
		Nome:          "Praça B1",
		Descricao:     pgtype.Text{String: "Praça B1", Valid: true},
		Cor:           pgtype.Text{String: "#0000FF", Valid: true},
		OrdemExibicao: 1,
		Ativa:         true,
	})
	require.NoError(s.T(), err)
	s.pracaB1 = pracaB1.ID
}

// createTicket insere um ticket com as praças e status informados.
func (s *TicketCancelIntegrationSuite) createTicket(status string, pracas map[uuid.UUID]string) uuid.UUID {
	s.senhaSeq++
	senha := fmt.Sprintf("C%03d", s.senhaSeq)

	var id uuid.UUID
	// sequencia é NOT NULL desde a migration 000012.
	err := s.db.QueryRow(s.ctx,
		`INSERT INTO tickets (loja_id, numero_senha, data_referencia, status, sequencia)
		 VALUES ($1, $2, CURRENT_DATE, $3, $4)
		 RETURNING id`,
		s.lojaA, senha, status, s.senhaSeq,
	).Scan(&id)
	require.NoError(s.T(), err)

	for pracaID, pracaStatus := range pracas {
		_, err := s.db.Exec(s.ctx,
			`INSERT INTO ticket_pracas (ticket_id, praca_id, status) VALUES ($1, $2, $3)`,
			id, pracaID, pracaStatus,
		)
		require.NoError(s.T(), err)
	}

	s.createdTickets = append(s.createdTickets, id)
	return id
}

func (s *TicketCancelIntegrationSuite) cancelar(ticketID uuid.UUID) *httptest.ResponseRecorder {
	w, req := makeTicketRequest(s.T(), http.MethodPost, "/api/v1/tickets/"+ticketID.String()+"/cancelar", nil, s.token, s.claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	s.h.CancelTicket(w, req)
	return w
}

func (s *TicketCancelIntegrationSuite) operar(ticketID, pracaID uuid.UUID, acao string) *httptest.ResponseRecorder {
	path := "/api/v1/tickets/" + ticketID.String() + "/pracas/" + pracaID.String() + "/" + acao
	w, req := makeTicketRequest(s.T(), http.MethodPost, path, nil, s.token, s.claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	req = setTicketURLParam(req, "praca_id", pracaID.String())

	switch acao {
	case "pronto":
		s.h.TicketPronto(w, req)
	case "rechamar":
		s.h.TicketRechamar(w, req)
	case "retirar":
		s.h.TicketRetirar(w, req)
	default:
		s.T().Fatalf("ação desconhecida: %s", acao)
	}

	return w
}

func (s *TicketCancelIntegrationSuite) ticketStatus(ticketID uuid.UUID) (string, *time.Time) {
	var status string
	var finalizadoEm *time.Time
	err := s.db.QueryRow(s.ctx, `SELECT status, finalizado_em FROM tickets WHERE id = $1`, ticketID).Scan(&status, &finalizadoEm)
	require.NoError(s.T(), err)
	return status, finalizadoEm
}

func (s *TicketCancelIntegrationSuite) ticketAtualizadoEm(ticketID uuid.UUID) time.Time {
	var atualizadoEm time.Time
	err := s.db.QueryRow(s.ctx, `SELECT atualizado_em FROM tickets WHERE id = $1`, ticketID).Scan(&atualizadoEm)
	require.NoError(s.T(), err)
	return atualizadoEm
}

func (s *TicketCancelIntegrationSuite) pracaStatus(ticketID, pracaID uuid.UUID) string {
	var status string
	err := s.db.QueryRow(s.ctx,
		`SELECT status FROM ticket_pracas WHERE ticket_id = $1 AND praca_id = $2`,
		ticketID, pracaID,
	).Scan(&status)
	require.NoError(s.T(), err)
	return status
}

func (s *TicketCancelIntegrationSuite) publicPanel(lojaID uuid.UUID) PublicoPainelResponse {
	resp, err := http.Get(s.server.URL + "/api/v1/publico/painel/" + lojaID.String())
	require.NoError(s.T(), err)
	defer resp.Body.Close()
	require.Equal(s.T(), http.StatusOK, resp.StatusCode)

	var panel PublicoPainelResponse
	require.NoError(s.T(), json.NewDecoder(resp.Body).Decode(&panel))
	return panel
}

func panelHasTicket(panel PublicoPainelResponse, ticketID uuid.UUID) bool {
	for _, praca := range panel.Pracas {
		for _, ticket := range praca.Tickets {
			if ticket.TicketID == ticketID {
				return true
			}
		}
	}
	return false
}

// readInitialState lê o frame "event: initial" do stream SSE.
func (s *TicketCancelIntegrationSuite) readInitialState(ctx context.Context, lojaID uuid.UUID) *PublicoPainelResponse {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.server.URL+"/api/v1/publico/painel/"+lojaID.String()+"/stream", nil)
	require.NoError(s.T(), err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(s.T(), err)
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	seenInitial := false
	for scanner.Scan() {
		line := scanner.Text()
		if line == "event: initial" {
			seenInitial = true
			continue
		}
		if seenInitial && strings.HasPrefix(line, "data: ") {
			var panel PublicoPainelResponse
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &panel); err != nil {
				return nil
			}
			return &panel
		}
	}
	return nil
}

// readSSEEvent lê o stream até encontrar o evento desejado ou o contexto expirar.
func (s *TicketCancelIntegrationSuite) readSSEEvent(ctx context.Context, lojaID uuid.UUID, want events.EventType) *events.Event {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.server.URL+"/api/v1/publico/painel/"+lojaID.String()+"/stream", nil)
	if err != nil {
		return nil
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var ev events.Event
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err != nil {
			continue
		}
		if ev.Evento == want {
			return &ev
		}
	}
	return nil
}

func (s *TicketCancelIntegrationSuite) subscribe(lojaID uuid.UUID) chan *events.Event {
	return s.h.GetEventHub().Subscribe(lojaID)
}

func (s *TicketCancelIntegrationSuite) unsubscribe(lojaID uuid.UUID, ch chan *events.Event) {
	s.h.GetEventHub().Unsubscribe(lojaID, ch)
}

// ---------------------------------------------------------------------------
// I1–I3: cancelamento preserva o histórico de ticket_pracas
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestI1_CancelPendingPraca() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "PENDENTE"})

	w := s.cancelar(ticketID)
	require.Equal(s.T(), http.StatusOK, w.Code, w.Body.String())

	status, finalizadoEm := s.ticketStatus(ticketID)
	require.Equal(s.T(), "CANCELADO", status)
	require.Nil(s.T(), finalizadoEm)
	require.Equal(s.T(), "PENDENTE", s.pracaStatus(ticketID, s.pracaA1))
}

func (s *TicketCancelIntegrationSuite) TestI2_CancelChamadoPraca() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})

	w := s.cancelar(ticketID)
	require.Equal(s.T(), http.StatusOK, w.Code, w.Body.String())

	status, _ := s.ticketStatus(ticketID)
	require.Equal(s.T(), "CANCELADO", status)
	require.Equal(s.T(), "CHAMADO", s.pracaStatus(ticketID, s.pracaA1))
}

func (s *TicketCancelIntegrationSuite) TestI3_CancelWithPartialRetirada() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{
		s.pracaA1: "RETIRADO",
		s.pracaA2: "CHAMADO",
	})

	w := s.cancelar(ticketID)
	require.Equal(s.T(), http.StatusOK, w.Code, w.Body.String())

	status, _ := s.ticketStatus(ticketID)
	require.Equal(s.T(), "CANCELADO", status)
	require.Equal(s.T(), "RETIRADO", s.pracaStatus(ticketID, s.pracaA1))
	require.Equal(s.T(), "CHAMADO", s.pracaStatus(ticketID, s.pracaA2))
}

// ---------------------------------------------------------------------------
// I4–I5: idempotência e conflito terminal
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestI4_CancelIsIdempotentWithoutWriteOrEvent() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})

	require.Equal(s.T(), http.StatusOK, s.cancelar(ticketID).Code)
	atualizadoAntes := s.ticketAtualizadoEm(ticketID)

	ch := s.subscribe(s.lojaA)
	defer s.unsubscribe(s.lojaA, ch)

	w := s.cancelar(ticketID)
	require.Equal(s.T(), http.StatusOK, w.Code, w.Body.String())

	require.Equal(s.T(), atualizadoAntes, s.ticketAtualizadoEm(ticketID), "segundo cancelamento não deve escrever")
	require.Empty(s.T(), drainEvents(ch), "segundo cancelamento não deve publicar evento")
}

func (s *TicketCancelIntegrationSuite) TestI5_CancelFinalizedReturns409() {
	ticketID := s.createTicket("FINALIZADO", map[uuid.UUID]string{s.pracaA1: "RETIRADO"})

	w := s.cancelar(ticketID)
	require.Equal(s.T(), http.StatusConflict, w.Code)

	status, _ := s.ticketStatus(ticketID)
	require.Equal(s.T(), "FINALIZADO", status)
}

// ---------------------------------------------------------------------------
// I6–I8: retirada/finalização e bloqueio de operações
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestI6_RetirarLastPracaFinalizes() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})

	ch := s.subscribe(s.lojaA)
	defer s.unsubscribe(s.lojaA, ch)

	w := s.operar(ticketID, s.pracaA1, "retirar")
	require.Equal(s.T(), http.StatusOK, w.Code, w.Body.String())

	status, finalizadoEm := s.ticketStatus(ticketID)
	require.Equal(s.T(), "FINALIZADO", status)
	require.NotNil(s.T(), finalizadoEm)

	var finalizado bool
	for _, ev := range drainEvents(ch) {
		if ev.Evento == events.EventTicketFinalizado {
			finalizado = true
		}
	}
	require.True(s.T(), finalizado, "esperado TICKET_FINALIZADO")
}

func (s *TicketCancelIntegrationSuite) TestI7_RetirarOnCancelledDoesNotFinalize() {
	ticketID := s.createTicket("CANCELADO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})

	w := s.operar(ticketID, s.pracaA1, "retirar")
	require.Equal(s.T(), http.StatusConflict, w.Code)

	status, finalizadoEm := s.ticketStatus(ticketID)
	require.Equal(s.T(), "CANCELADO", status)
	require.Nil(s.T(), finalizadoEm)
	require.Equal(s.T(), "CHAMADO", s.pracaStatus(ticketID, s.pracaA1))
}

func (s *TicketCancelIntegrationSuite) TestI8_OperationsOnCancelledReturn409() {
	for _, acao := range []string{"pronto", "rechamar", "retirar"} {
		s.Run(acao, func() {
			pracaStatus := "PENDENTE"
			if acao != "pronto" {
				pracaStatus = "CHAMADO"
			}
			ticketID := s.createTicket("CANCELADO", map[uuid.UUID]string{s.pracaA1: pracaStatus})

			w := s.operar(ticketID, s.pracaA1, acao)
			require.Equal(s.T(), http.StatusConflict, w.Code, w.Body.String())
			require.Equal(s.T(), pracaStatus, s.pracaStatus(ticketID, s.pracaA1))
		})
	}
}

// ---------------------------------------------------------------------------
// I9: rollback sem evento
// ---------------------------------------------------------------------------

type failingCommitBeginner struct {
	inner txBeginner
}

func (b failingCommitBeginner) Begin(ctx context.Context) (ticketTx, error) {
	tx, err := b.inner.Begin(ctx)
	if err != nil {
		return nil, err
	}
	pgxTx, ok := tx.(pgx.Tx)
	if !ok {
		return nil, errors.New("transação não é pgx.Tx")
	}
	return &failingCommitTx{Tx: pgxTx}, nil
}

type failingCommitTx struct {
	pgx.Tx
}

func (t *failingCommitTx) Commit(ctx context.Context) error {
	return errors.New("falha de commit forçada")
}

func (s *TicketCancelIntegrationSuite) TestI9_RollbackOnCommitFailure() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})

	original := s.h.txBeginner
	s.h.txBeginner = failingCommitBeginner{inner: original}
	defer func() { s.h.txBeginner = original }()

	ch := s.subscribe(s.lojaA)
	defer s.unsubscribe(s.lojaA, ch)

	w := s.cancelar(ticketID)
	require.Equal(s.T(), http.StatusInternalServerError, w.Code)

	status, _ := s.ticketStatus(ticketID)
	require.Equal(s.T(), "ABERTO", status, "rollback deve preservar o estado")
	require.Empty(s.T(), drainEvents(ch), "rollback não deve publicar evento")
}

// ---------------------------------------------------------------------------
// I10–I11: painel público e estado inicial SSE excluem cancelados
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestI10_PublicPanelExcludesCancelled() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})

	require.True(s.T(), panelHasTicket(s.publicPanel(s.lojaA), ticketID), "ticket deveria aparecer antes do cancelamento")

	require.Equal(s.T(), http.StatusOK, s.cancelar(ticketID).Code)

	require.False(s.T(), panelHasTicket(s.publicPanel(s.lojaA), ticketID), "ticket cancelado não deve aparecer")
}

func (s *TicketCancelIntegrationSuite) TestI11_InitialStateExcludesCancelled() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})
	require.Equal(s.T(), http.StatusOK, s.cancelar(ticketID).Code)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	panel := s.readInitialState(ctx, s.lojaA)
	require.NotNil(s.T(), panel, "estado inicial não recebido")
	require.False(s.T(), panelHasTicket(*panel, ticketID), "estado inicial não deve conter ticket cancelado")
}

// ---------------------------------------------------------------------------
// I12–I13: evento real no stream e isolamento por loja
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestI12_StreamReceivesCancelEvent() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	received := make(chan *events.Event, 1)
	go func() {
		if ev := s.readSSEEvent(ctx, s.lojaA, events.EventTicketCancelado); ev != nil {
			received <- ev
		}
	}()

	require.Eventually(s.T(), func() bool {
		return s.h.GetSSEHub().GetClientCount(s.lojaA) > 0
	}, 3*time.Second, 10*time.Millisecond, "stream não assinou a loja")

	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})
	require.Equal(s.T(), http.StatusOK, s.cancelar(ticketID).Code)

	select {
	case ev := <-received:
		require.Equal(s.T(), ticketID, ev.TicketID)
		require.Equal(s.T(), s.lojaA, ev.LojaID)
		require.Equal(s.T(), uuid.Nil, ev.PracaID)
		require.Equal(s.T(), "CANCELADO", ev.Status)
	case <-ctx.Done():
		s.T().Fatal("timeout aguardando TICKET_CANCELADO no stream")
	}
}

func (s *TicketCancelIntegrationSuite) TestI13_NoLeakToOtherLoja() {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	leaked := make(chan *events.Event, 1)
	go func() {
		if ev := s.readSSEEvent(ctx, s.lojaB, events.EventTicketCancelado); ev != nil {
			leaked <- ev
		}
	}()

	require.Eventually(s.T(), func() bool {
		return s.h.GetSSEHub().GetClientCount(s.lojaB) > 0
	}, 3*time.Second, 10*time.Millisecond, "stream não assinou a loja B")

	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})
	require.Equal(s.T(), http.StatusOK, s.cancelar(ticketID).Code)

	select {
	case ev := <-leaked:
		s.T().Fatalf("evento vazou para outra loja: %+v", ev)
	case <-ctx.Done():
		// Esperado: nenhum evento para a loja B.
	}
}

// ---------------------------------------------------------------------------
// I14: pronto após cancelamento
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestI14_ProntoAfterCancelReturns409() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "PENDENTE"})
	require.Equal(s.T(), http.StatusOK, s.cancelar(ticketID).Code)

	ch := s.subscribe(s.lojaA)
	defer s.unsubscribe(s.lojaA, ch)

	w := s.operar(ticketID, s.pracaA1, "pronto")
	require.Equal(s.T(), http.StatusConflict, w.Code)
	require.Equal(s.T(), "PENDENTE", s.pracaStatus(ticketID, s.pracaA1))

	for _, ev := range drainEvents(ch) {
		require.NotEqual(s.T(), events.EventPracaChamada, ev.Evento, "não deve publicar PRACA_CHAMADA")
	}
}

// ---------------------------------------------------------------------------
// C-A: cancelar versus retirada final
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestCA_CancelVsFinalRetirada() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "CHAMADO"})

	start := make(chan struct{})
	var wg sync.WaitGroup
	var cancelCode, retirarCode int

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		cancelCode = s.cancelar(ticketID).Code
	}()
	go func() {
		defer wg.Done()
		<-start
		retirarCode = s.operar(ticketID, s.pracaA1, "retirar").Code
	}()

	close(start)

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		s.T().Fatal("timeout na concorrência cancelar x retirar")
	}

	status, finalizadoEm := s.ticketStatus(ticketID)

	// Exatamente uma transição terminal vence (XOR), nunca as duas.
	cancelWon := cancelCode == http.StatusOK
	retirarWon := retirarCode == http.StatusOK
	require.True(s.T(), cancelWon != retirarWon,
		"exatamente uma transição terminal deve vencer: cancelar=%d retirar=%d", cancelCode, retirarCode)

	switch status {
	case "CANCELADO":
		require.Equal(s.T(), http.StatusOK, cancelCode)
		require.Equal(s.T(), http.StatusConflict, retirarCode)
		require.Nil(s.T(), finalizadoEm)
	case "FINALIZADO":
		require.Equal(s.T(), http.StatusOK, retirarCode)
		require.Equal(s.T(), http.StatusConflict, cancelCode)
		require.NotNil(s.T(), finalizadoEm)
	default:
		s.T().Fatalf("estado terminal inesperado: %s", status)
	}
}

// ---------------------------------------------------------------------------
// C-B: cancelar versus retirada parcial
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestCB_CancelVsPartialRetirada() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{
		s.pracaA1: "CHAMADO",
		s.pracaA2: "CHAMADO",
	})

	start := make(chan struct{})
	var wg sync.WaitGroup
	var cancelCode, retirarCode int

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		cancelCode = s.cancelar(ticketID).Code
	}()
	go func() {
		defer wg.Done()
		<-start
		retirarCode = s.operar(ticketID, s.pracaA1, "retirar").Code
	}()

	close(start)

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		s.T().Fatal("timeout na concorrência cancelar x retirada parcial")
	}

	status, finalizadoEm := s.ticketStatus(ticketID)
	require.Equal(s.T(), "CANCELADO", status, "retirada parcial nunca finaliza o ticket")
	require.Nil(s.T(), finalizadoEm)
	require.Equal(s.T(), http.StatusOK, cancelCode)

	// Dois sucessos são válidos se a retirada commitou antes do cancelamento.
	if retirarCode == http.StatusOK {
		require.Equal(s.T(), "RETIRADO", s.pracaStatus(ticketID, s.pracaA1))
	} else {
		require.Equal(s.T(), http.StatusConflict, retirarCode)
		require.Equal(s.T(), "CHAMADO", s.pracaStatus(ticketID, s.pracaA1))
	}
}

// ---------------------------------------------------------------------------
// C-C: pronto versus cancelar
// ---------------------------------------------------------------------------

func (s *TicketCancelIntegrationSuite) TestCC_ProntoVsCancel() {
	ticketID := s.createTicket("ABERTO", map[uuid.UUID]string{s.pracaA1: "PENDENTE"})

	start := make(chan struct{})
	var wg sync.WaitGroup
	var cancelCode, prontoCode int

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		cancelCode = s.cancelar(ticketID).Code
	}()
	go func() {
		defer wg.Done()
		<-start
		prontoCode = s.operar(ticketID, s.pracaA1, "pronto").Code
	}()

	close(start)

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		s.T().Fatal("timeout na concorrência pronto x cancelar")
	}

	status, _ := s.ticketStatus(ticketID)
	require.Equal(s.T(), "CANCELADO", status)
	require.Equal(s.T(), http.StatusOK, cancelCode)

	// Pronto só pode ter efetivado se commitou antes do cancelamento.
	if prontoCode == http.StatusOK {
		require.Equal(s.T(), "CHAMADO", s.pracaStatus(ticketID, s.pracaA1))
	} else {
		require.Equal(s.T(), http.StatusConflict, prontoCode)
		require.Equal(s.T(), "PENDENTE", s.pracaStatus(ticketID, s.pracaA1))
	}
}

// TestTicketCancelIntegrationSuite executa a suíte de cancelamento.
func TestTicketCancelIntegrationSuite(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL não definido; execute via scripts/test-auth-integration.sh")
	}
	suite.Run(t, new(TicketCancelIntegrationSuite))
}
