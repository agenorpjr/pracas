package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Fake querier do painel público (sem banco)
// ---------------------------------------------------------------------------

type fakePublicoQuerier struct {
	*mockTicketQuerier

	mu        sync.Mutex
	lojas     map[uuid.UUID]querier.Loja
	pracas    map[uuid.UUID][]querier.Praca                 // lojaID -> pracas
	chamados  map[uuid.UUID][]querier.GetChamadosByPracaRow // pracaID -> rows
	failPraca uuid.UUID

	// entered/release permitem bloquear a construção do snapshot de forma
	// determinística, sem sleeps.
	entered   chan struct{}
	release   chan struct{}
	enterOnce sync.Once
}

func newFakePublicoQuerier() *fakePublicoQuerier {
	return &fakePublicoQuerier{
		mockTicketQuerier: &mockTicketQuerier{},
		lojas:             make(map[uuid.UUID]querier.Loja),
		pracas:            make(map[uuid.UUID][]querier.Praca),
		chamados:          make(map[uuid.UUID][]querier.GetChamadosByPracaRow),
	}
}

func (f *fakePublicoQuerier) addLoja(loja querier.Loja, pracas ...querier.Praca) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lojas[loja.ID] = loja
	f.pracas[loja.ID] = pracas
}

func (f *fakePublicoQuerier) setChamados(pracaID uuid.UUID, rows ...querier.GetChamadosByPracaRow) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chamados[pracaID] = rows
}

func (f *fakePublicoQuerier) GetLoja(ctx context.Context, id uuid.UUID) (querier.Loja, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	loja, ok := f.lojas[id]
	if !ok {
		return querier.Loja{}, pgx.ErrNoRows
	}
	return loja, nil
}

func (f *fakePublicoQuerier) ListPracasByLoja(ctx context.Context, arg querier.ListPracasByLojaParams) ([]querier.Praca, error) {
	if f.entered != nil {
		f.enterOnce.Do(func() { close(f.entered) })
	}
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	src := f.pracas[arg.LojaID]
	out := make([]querier.Praca, len(src))
	copy(out, src)
	return out, nil
}

func (f *fakePublicoQuerier) GetChamadosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.GetChamadosByPracaRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failPraca != uuid.Nil && pracaID == f.failPraca {
		return nil, errors.New("falha forçada ao carregar praça")
	}
	src := f.chamados[pracaID]
	out := make([]querier.GetChamadosByPracaRow, len(src))
	copy(out, src)
	return out, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func newPublicoHandler(t *testing.T, fq *fakePublicoQuerier) *Handler {
	t.Helper()
	h := NewHandler(fq, auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour), nil)
	t.Cleanup(h.GetSSEHub().Close)
	return h
}

func newPublicoServer(t *testing.T, h *Handler) *httptest.Server {
	t.Helper()
	r := chi.NewRouter()
	// Estes testes isolam o snapshot/SSE; a autorização da rota real é coberta
	// pelo middleware registrado na API em main.go.
	r.Get("/api/v1/publico/painel/{loja_id}", h.GetPublicoPainel)
	r.Get("/api/v1/publico/painel/{loja_id}/stream", h.StreamPublicoPainel)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

type sseFrame struct {
	ID    string
	Event string
	Data  string
}

// readSSEFrames abre o stream em background e devolve os frames parseados.
// O Do() fica na goroutine para não bloquear o teste enquanto o handler
// constrói o snapshot.
func readSSEFrames(ctx context.Context, url string) <-chan sseFrame {
	out := make(chan sseFrame, 16)
	go func() {
		defer close(out)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		var frame sseFrame
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case line == "":
				if frame.Data != "" || frame.Event != "" {
					select {
					case out <- frame:
					case <-ctx.Done():
						return
					}
				}
				frame = sseFrame{}
			case strings.HasPrefix(line, "id: "):
				frame.ID = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "event: "):
				frame.Event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				frame.Data = strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	return out
}

func streamURL(srv *httptest.Server, lojaID uuid.UUID) string {
	return srv.URL + "/api/v1/publico/painel/" + lojaID.String() + "/stream"
}

func snapshotURL(srv *httptest.Server, lojaID uuid.UUID) string {
	return srv.URL + "/api/v1/publico/painel/" + lojaID.String()
}

func newStreamRequest(t *testing.T, lojaID uuid.UUID) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/publico/painel/"+lojaID.String()+"/stream", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("loja_id", lojaID.String())
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func waitForClient(t *testing.T, h *Handler, lojaID uuid.UUID) {
	t.Helper()
	require.Eventually(t, func() bool {
		return h.GetSSEHub().GetClientCount(lojaID) > 0
	}, 3*time.Second, 5*time.Millisecond, "stream não assinou a loja")
}

// ---------------------------------------------------------------------------
// T1: snapshot REST
// ---------------------------------------------------------------------------

func TestPublicoSnapshotIncludesSeqAndTickets(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	praca := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça 1", Ativa: true, OrdemExibicao: 1}
	ticketID, ticketPracaID := uuid.New(), uuid.New()

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, praca)
	fq.setChamados(praca.ID, querier.GetChamadosByPracaRow{
		ID:          ticketPracaID,
		TicketID:    ticketID,
		PracaID:     praca.ID,
		Status:      "CHAMADO",
		NumeroSenha: "A001",
	})

	h := newPublicoHandler(t, fq)
	srv := newPublicoServer(t, h)

	resp, err := http.Get(snapshotURL(srv, loja.ID))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var body PublicoPainelResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	require.Equal(t, loja.ID, body.Loja.ID)
	require.Equal(t, uint64(0), body.Seq)
	require.Len(t, body.Pracas, 1)
	require.Len(t, body.Pracas[0].Tickets, 1)
	require.Equal(t, ticketPracaID, body.Pracas[0].Tickets[0].TicketPracaID)
	require.Equal(t, "A001", body.Pracas[0].Tickets[0].NumeroSenha)
}

// ---------------------------------------------------------------------------
// T2: assinatura antes do snapshot — initial primeiro, evento bufferizado depois
// ---------------------------------------------------------------------------

func TestStreamSendsInitialBeforeBufferedEvents(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	praca := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça 1", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, praca)
	fq.entered = make(chan struct{})
	fq.release = make(chan struct{})

	h := newPublicoHandler(t, fq)
	srv := newPublicoServer(t, h)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	frames := readSSEFrames(ctx, streamURL(srv, loja.ID))

	waitForClient(t, h, loja.ID)

	// O snapshot começou: CurrentSeq já foi capturado (snapshotSeq = 0).
	select {
	case <-fq.entered:
	case <-ctx.Done():
		t.Fatal("snapshot não iniciou")
	}

	// Publica enquanto o snapshot está bloqueado: seq 1 > snapshotSeq 0.
	h.GetEventHub().PublishEvent(loja.ID, uuid.New(), uuid.New(), praca.ID, praca.Nome, "A001", "CHAMADO", events.EventPracaChamada, nil, nil)
	close(fq.release)

	first := <-frames
	require.Equal(t, "initial", first.Event)
	require.Equal(t, "0", first.ID, "id do initial deve ser o snapshotSeq")

	second := <-frames
	require.Equal(t, "1", second.ID, "evento bufferizado deve ter seq > snapshotSeq")
	require.Contains(t, second.Data, "PRACA_CHAMADA")
}

// ---------------------------------------------------------------------------
// T3/T4: evento recebido após o snapshot
// ---------------------------------------------------------------------------

func TestStreamDeliversEventAfterInitial(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	praca := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça 1", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, praca)

	h := newPublicoHandler(t, fq)
	srv := newPublicoServer(t, h)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	frames := readSSEFrames(ctx, streamURL(srv, loja.ID))
	waitForClient(t, h, loja.ID)

	initial := <-frames
	require.Equal(t, "initial", initial.Event)

	ticketID, ticketPracaID := uuid.New(), uuid.New()
	h.GetEventHub().PublishEvent(loja.ID, ticketID, ticketPracaID, praca.ID, praca.Nome, "A002", "CHAMADO", events.EventPracaChamada, nil, nil)

	ev := <-frames
	require.Equal(t, "1", ev.ID)
	require.Contains(t, ev.Data, "PRACA_CHAMADA")
	require.Contains(t, ev.Data, ticketID.String())
	require.Contains(t, ev.Data, ticketPracaID.String())
}

// ---------------------------------------------------------------------------
// T5/T6/T12: seq monotônico e terminalidade no contrato do servidor
// ---------------------------------------------------------------------------

func TestStreamSeqIsMonotonicAcrossTerminalEvents(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	praca := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça 1", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, praca)

	h := newPublicoHandler(t, fq)
	srv := newPublicoServer(t, h)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	frames := readSSEFrames(ctx, streamURL(srv, loja.ID))
	waitForClient(t, h, loja.ID)
	<-frames // initial

	ticketID, ticketPracaID := uuid.New(), uuid.New()

	h.GetEventHub().PublishEvent(loja.ID, ticketID, uuid.Nil, uuid.Nil, "", "A003", "CANCELADO", events.EventTicketCancelado, nil, nil)
	h.GetEventHub().PublishEvent(loja.ID, ticketID, ticketPracaID, praca.ID, praca.Nome, "A003", "CHAMADO", events.EventPracaChamada, nil, nil)

	cancelled := <-frames
	require.Equal(t, "1", cancelled.ID)
	require.Contains(t, cancelled.Data, "TICKET_CANCELADO")

	late := <-frames
	require.Equal(t, "2", late.ID, "seq continua crescente; o descarte do atrasado é do cliente")
	require.Contains(t, late.Data, "PRACA_CHAMADA")
}

// ---------------------------------------------------------------------------
// T8: reconexão entrega um novo initial
// ---------------------------------------------------------------------------

func TestStreamReconnectReceivesFreshInitial(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	praca := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça 1", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, praca)

	h := newPublicoHandler(t, fq)
	srv := newPublicoServer(t, h)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	firstCtx, firstCancel := context.WithCancel(ctx)
	firstFrames := readSSEFrames(firstCtx, streamURL(srv, loja.ID))
	waitForClient(t, h, loja.ID)
	<-firstFrames

	h.GetEventHub().PublishEvent(loja.ID, uuid.New(), uuid.New(), praca.ID, praca.Nome, "A004", "CHAMADO", events.EventPracaChamada, nil, nil)

	firstCancel()
	require.Eventually(t, func() bool {
		return h.GetSSEHub().GetClientCount(loja.ID) == 0
	}, 3*time.Second, 5*time.Millisecond, "cliente deveria ser removido ao desconectar")

	secondFrames := readSSEFrames(ctx, streamURL(srv, loja.ID))
	waitForClient(t, h, loja.ID)

	initial := <-secondFrames
	require.Equal(t, "initial", initial.Event)
	require.Equal(t, "1", initial.ID, "novo initial carrega o seq corrente")
}

// ---------------------------------------------------------------------------
// T9: falha de escrita encerra o stream e remove o cliente
// ---------------------------------------------------------------------------

type failingResponseWriter struct {
	header http.Header
}

func (w *failingResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *failingResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("falha de escrita forçada")
}

func (w *failingResponseWriter) WriteHeader(int) {}

func (w *failingResponseWriter) Flush() {}

func TestStreamWriteFailureEndsStream(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	praca := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça 1", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, praca)

	h := newPublicoHandler(t, fq)

	req := newStreamRequest(t, loja.ID)
	w := &failingResponseWriter{}

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.StreamPublicoPainel(w, req)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stream não encerrou após falha de escrita")
	}

	require.Equal(t, 0, h.GetSSEHub().GetClientCount(loja.ID), "cliente deve ser removido")
}

// ---------------------------------------------------------------------------
// T10: reinício do servidor — novo handler entrega initial
// ---------------------------------------------------------------------------

func TestServerRestartDeliversInitial(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	praca := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça 1", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, praca)

	// Contexto do primeiro stream com timeout curto
	ctx1, cancel1 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel1()

	h1 := newPublicoHandler(t, fq)
	srv1 := newPublicoServer(t, h1)
	frames1 := readSSEFrames(ctx1, streamURL(srv1, loja.ID))
	waitForClient(t, h1, loja.ID)
	<-frames1

	// Cancela o primeiro stream explicitamente
	cancel1()

	// Aguarda o cliente ser removido do hub antigo
	require.Eventually(t, func() bool {
		return h1.GetSSEHub().GetClientCount(loja.ID) == 0
	}, 3*time.Second, 5*time.Millisecond, "hub antigo deveria ficar sem clientes")

	// Fecha o primeiro servidor
	srv1.Close()

	// Novo contexto para o segundo stream (independente do primeiro)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()

	h2 := newPublicoHandler(t, fq)
	srv2 := newPublicoServer(t, h2)
	frames2 := readSSEFrames(ctx2, streamURL(srv2, loja.ID))
	waitForClient(t, h2, loja.ID)

	initial := <-frames2
	require.Equal(t, "initial", initial.Event)
	require.Equal(t, "0", initial.ID, "novo processo reinicia o seq")
}

// ---------------------------------------------------------------------------
// T11: isolamento entre lojas
// ---------------------------------------------------------------------------

func TestStreamIsolationBetweenLojas(t *testing.T) {
	lojaA := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	lojaB := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja B", Ativo: true}
	pracaA := querier.Praca{ID: uuid.New(), LojaID: lojaA.ID, Nome: "Praça A", Ativa: true, OrdemExibicao: 1}
	pracaB := querier.Praca{ID: uuid.New(), LojaID: lojaB.ID, Nome: "Praça B", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(lojaA, pracaA)
	fq.addLoja(lojaB, pracaB)

	h := newPublicoHandler(t, fq)
	srv := newPublicoServer(t, h)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	framesA := readSSEFrames(ctx, streamURL(srv, lojaA.ID))
	framesB := readSSEFrames(ctx, streamURL(srv, lojaB.ID))

	waitForClient(t, h, lojaA.ID)
	waitForClient(t, h, lojaB.ID)

	<-framesA // initial A
	<-framesB // initial B

	h.GetEventHub().PublishEvent(lojaA.ID, uuid.New(), uuid.New(), pracaA.ID, pracaA.Nome, "A005", "CHAMADO", events.EventPracaChamada, nil, nil)

	evA := <-framesA
	require.Contains(t, evA.Data, "PRACA_CHAMADA")

	select {
	case evB := <-framesB:
		t.Fatalf("evento vazou para outra loja: %+v", evB)
	case <-time.After(300 * time.Millisecond):
		// Esperado: nenhum evento para a loja B.
	}
}

// ---------------------------------------------------------------------------
// T13: painel ocioso é removido pelo cleanup
// ---------------------------------------------------------------------------

func TestIdlePanelIsCleanedUp(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	praca := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça 1", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, praca)

	h := newPublicoHandler(t, fq)

	// Substitui o hub por um com intervalos curtos (o heartbeat do handler é
	// de 15s, então o cliente fica ocioso dentro da janela do teste).
	h.GetSSEHub().Close()
	h.sseHub = events.NewSSEHubWithOptions(h.GetEventHub(), events.SSEHubOptions{
		CleanupInterval: 5 * time.Millisecond,
		IdleTimeout:     20 * time.Millisecond,
	})
	t.Cleanup(h.GetSSEHub().Close)

	srv := newPublicoServer(t, h)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	frames := readSSEFrames(ctx, streamURL(srv, loja.ID))
	waitForClient(t, h, loja.ID)
	<-frames // initial

	require.Eventually(t, func() bool {
		return h.GetSSEHub().GetClientCount(loja.ID) == 0
	}, 3*time.Second, 5*time.Millisecond, "cliente ocioso deveria ser removido")

	// O stream deve encerrar (canal de frames fecha) sem panic.
	select {
	case _, ok := <-frames:
		require.False(t, ok, "stream deveria ter encerrado")
	case <-time.After(3 * time.Second):
		t.Fatal("stream não encerrou após cleanup")
	}
}

// ---------------------------------------------------------------------------
// Snapshot parcial: falha em uma praça aborta o snapshot (REST 500)
// ---------------------------------------------------------------------------

func TestSnapshotFailureIsNotSilentlyPartial(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	pracaOK := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça OK", Ativa: true, OrdemExibicao: 1}
	pracaFail := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça Falha", Ativa: true, OrdemExibicao: 2}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, pracaOK, pracaFail)
	fq.failPraca = pracaFail.ID

	h := newPublicoHandler(t, fq)
	srv := newPublicoServer(t, h)

	resp, err := http.Get(snapshotURL(srv, loja.ID))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}

func TestStreamEndsWhenSnapshotFails(t *testing.T) {
	loja := querier.Loja{ID: uuid.New(), EmpresaID: uuid.New(), Nome: "Loja A", Ativo: true}
	pracaFail := querier.Praca{ID: uuid.New(), LojaID: loja.ID, Nome: "Praça Falha", Ativa: true, OrdemExibicao: 1}

	fq := newFakePublicoQuerier()
	fq.addLoja(loja, pracaFail)
	fq.failPraca = pracaFail.ID

	h := newPublicoHandler(t, fq)
	srv := newPublicoServer(t, h)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	frames := readSSEFrames(ctx, streamURL(srv, loja.ID))

	select {
	case _, ok := <-frames:
		require.False(t, ok, "stream deveria encerrar sem enviar initial")
	case <-ctx.Done():
		t.Fatal("stream não encerrou após falha do snapshot")
	}

	require.Eventually(t, func() bool {
		return h.GetSSEHub().GetClientCount(loja.ID) == 0
	}, 3*time.Second, 5*time.Millisecond, "cliente deve ser removido")
}
