package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/events"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
)

// cancelFixture monta um handler com mock de leitura e protocolo transacional
// em memória, sem banco.
type cancelFixture struct {
	empresaID uuid.UUID
	lojaID    uuid.UUID
	usuarioID uuid.UUID
	ticketID  uuid.UUID
	pracaID   uuid.UUID
	ticket    *querier.Ticket
	praca     *querier.Praca
	mockQ     *mockTicketQuerier
	h         *Handler
	claims    *auth.Claims
	token     string
}

func newCancelFixture(t *testing.T, status string) *cancelFixture {
	t.Helper()

	f := &cancelFixture{
		empresaID: uuid.New(),
		lojaID:    uuid.New(),
		usuarioID: uuid.New(),
		ticketID:  uuid.New(),
		pracaID:   uuid.New(),
	}

	f.ticket = &querier.Ticket{
		ID:          f.ticketID,
		LojaID:      f.lojaID,
		NumeroSenha: "A001",
		Status:      status,
	}
	f.praca = &querier.Praca{
		ID:     f.pracaID,
		LojaID: f.lojaID,
		Nome:   "Praça Central",
		Ativa:  true,
	}

	f.mockQ = &mockTicketQuerier{
		empresaID: f.empresaID,
		lojaID:    f.lojaID,
		usuarioID: f.usuarioID,
		ticket:    f.ticket,
		praca:     f.praca,
		loja: &querier.Loja{
			ID:        f.lojaID,
			EmpresaID: f.empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
	}

	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	f.token, _ = jwtManager.Generate(f.usuarioID, f.empresaID, nil, []string{"ADMIN"}, []string{"ticket.gerenciar", "ticket.operar"})
	f.claims = &auth.Claims{
		UsuarioID:  f.usuarioID,
		EmpresaID:  f.empresaID,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar", "ticket.operar"},
	}
	f.h = NewHandler(f.mockQ, jwtManager, nil)

	return f
}

func (f *cancelFixture) attachTx(fq *fakeTxQuerier, ftx *fakeTicketTx) {
	if fq.ticket == nil {
		fq.ticket = f.ticket
	}
	if fq.loja == nil {
		fq.loja = f.mockQ.loja
	}
	if fq.praca == nil {
		fq.praca = f.praca
	}
	attachFakeTx(f.h, fq, ftx)
}

func (f *cancelFixture) cancelar(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/tickets/"+f.ticketID.String()+"/cancelar", nil, f.token, f.claims)
	req = setTicketURLParam(req, "ticket_id", f.ticketID.String())
	f.h.CancelTicket(w, req)
	return w
}

func (f *cancelFixture) operarPraca(t *testing.T, acao string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/v1/tickets/" + f.ticketID.String() + "/pracas/" + f.pracaID.String() + "/" + acao
	w, req := makeTicketRequest(t, http.MethodPost, path, nil, f.token, f.claims)
	req = setTicketURLParam(req, "ticket_id", f.ticketID.String())
	req = setTicketURLParam(req, "praca_id", f.pracaID.String())

	switch acao {
	case "pronto":
		f.h.TicketPronto(w, req)
	case "rechamar":
		f.h.TicketRechamar(w, req)
	case "retirar":
		f.h.TicketRetirar(w, req)
	default:
		t.Fatalf("ação desconhecida: %s", acao)
	}

	return w
}

func drainEvents(ch chan *events.Event) []*events.Event {
	var out []*events.Event
	for {
		select {
		case ev := <-ch:
			if ev == nil {
				return out
			}
			out = append(out, ev)
		default:
			return out
		}
	}
}

func TestCancelTicket_AlreadyCancelled_Returns200WithoutWriteOrEvent(t *testing.T) {
	f := newCancelFixture(t, "CANCELADO")
	fq := &fakeTxQuerier{}
	f.attachTx(fq, nil)

	ch := f.h.GetEventHub().Subscribe(f.lojaID)
	defer f.h.GetEventHub().Unsubscribe(f.lojaID, ch)

	w := f.cancelar(t)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if fq.cancelCalls != 0 {
		t.Errorf("expected no CancelTicket call, got %d", fq.cancelCalls)
	}
	if evs := drainEvents(ch); len(evs) != 0 {
		t.Errorf("expected no events, got %d", len(evs))
	}
}

func TestCancelTicket_EmitsSingleEvent(t *testing.T) {
	f := newCancelFixture(t, "ABERTO")
	fq := &fakeTxQuerier{}
	f.attachTx(fq, nil)

	ch := f.h.GetEventHub().Subscribe(f.lojaID)
	defer f.h.GetEventHub().Unsubscribe(f.lojaID, ch)

	w := f.cancelar(t)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if fq.cancelCalls != 1 {
		t.Errorf("expected 1 CancelTicket call, got %d", fq.cancelCalls)
	}

	evs := drainEvents(ch)
	if len(evs) != 1 {
		t.Fatalf("expected exactly 1 event, got %d", len(evs))
	}

	ev := evs[0]
	if ev.Evento != events.EventTicketCancelado {
		t.Errorf("expected %s, got %s", events.EventTicketCancelado, ev.Evento)
	}
	if ev.TicketID != f.ticketID {
		t.Errorf("expected ticket_id %s, got %s", f.ticketID, ev.TicketID)
	}
	if ev.LojaID != f.lojaID {
		t.Errorf("expected loja_id %s, got %s", f.lojaID, ev.LojaID)
	}
	if ev.PracaID != uuid.Nil {
		t.Errorf("expected zero praca_id, got %s", ev.PracaID)
	}
	if ev.Status != "CANCELADO" {
		t.Errorf("expected status CANCELADO, got %s", ev.Status)
	}
}

func TestCancelTicket_RollbackOnCommitFailure_NoEvent(t *testing.T) {
	f := newCancelFixture(t, "ABERTO")
	fq := &fakeTxQuerier{}
	ftx := &fakeTicketTx{commitErr: errors.New("commit failed")}
	f.attachTx(fq, ftx)

	ch := f.h.GetEventHub().Subscribe(f.lojaID)
	defer f.h.GetEventHub().Unsubscribe(f.lojaID, ch)

	w := f.cancelar(t)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", w.Code, w.Body.String())
	}
	if !ftx.rolledBack {
		t.Error("expected rollback to be called")
	}
	if evs := drainEvents(ch); len(evs) != 0 {
		t.Errorf("expected no events after rollback, got %d", len(evs))
	}
}

func TestCancelTicket_NotFound_Returns404(t *testing.T) {
	f := newCancelFixture(t, "ABERTO")
	f.mockQ.ticket = nil

	w := f.cancelar(t)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestTicketPronto_CancelledTicket_Returns409(t *testing.T) {
	f := newCancelFixture(t, "CANCELADO")
	fq := &fakeTxQuerier{
		ticketPracas: []querier.TicketPraca{{
			ID:       uuid.New(),
			TicketID: f.ticketID,
			PracaID:  f.pracaID,
			Status:   "PENDENTE",
		}},
	}
	f.attachTx(fq, nil)

	w := f.operarPraca(t, "pronto")

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	if fq.prontoCalls != 0 {
		t.Errorf("expected no mutation, got %d calls", fq.prontoCalls)
	}
}

func TestTicketRechamar_CancelledTicket_Returns409(t *testing.T) {
	f := newCancelFixture(t, "CANCELADO")
	fq := &fakeTxQuerier{
		ticketPracas: []querier.TicketPraca{{
			ID:       uuid.New(),
			TicketID: f.ticketID,
			PracaID:  f.pracaID,
			Status:   "CHAMADO",
		}},
	}
	f.attachTx(fq, nil)

	w := f.operarPraca(t, "rechamar")

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	if fq.rechamarCalls != 0 {
		t.Errorf("expected no mutation, got %d calls", fq.rechamarCalls)
	}
}

func TestTicketRetirar_CancelledTicket_DoesNotFinalize(t *testing.T) {
	f := newCancelFixture(t, "CANCELADO")
	fq := &fakeTxQuerier{
		allRetiradas: true,
		ticketPracas: []querier.TicketPraca{{
			ID:       uuid.New(),
			TicketID: f.ticketID,
			PracaID:  f.pracaID,
			Status:   "CHAMADO",
		}},
	}
	f.attachTx(fq, nil)

	w := f.operarPraca(t, "retirar")

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	if fq.retirarCalls != 0 {
		t.Errorf("expected no mutation, got %d calls", fq.retirarCalls)
	}
	if fq.finalizeCalls != 0 {
		t.Errorf("expected no finalization, got %d calls", fq.finalizeCalls)
	}
	if f.ticket.Status != "CANCELADO" {
		t.Errorf("expected status CANCELADO, got %s", f.ticket.Status)
	}
}

func TestTicketRetirar_FinalizedTicket_Returns409(t *testing.T) {
	f := newCancelFixture(t, "FINALIZADO")
	fq := &fakeTxQuerier{
		allRetiradas: true,
		ticketPracas: []querier.TicketPraca{{
			ID:       uuid.New(),
			TicketID: f.ticketID,
			PracaID:  f.pracaID,
			Status:   "CHAMADO",
		}},
	}
	f.attachTx(fq, nil)

	w := f.operarPraca(t, "retirar")

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	if fq.retirarCalls != 0 {
		t.Errorf("expected no mutation, got %d calls", fq.retirarCalls)
	}
}
