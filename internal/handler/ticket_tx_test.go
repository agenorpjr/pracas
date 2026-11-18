package handler

import (
	"context"
	"time"

	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// fakeTicketTx implementa ticketTx para testes unitários, sem banco.
type fakeTicketTx struct {
	commitErr   error
	rollbackErr error
	committed   bool
	rolledBack  bool
}

func (t *fakeTicketTx) Commit(ctx context.Context) error {
	t.committed = true
	return t.commitErr
}

func (t *fakeTicketTx) Rollback(ctx context.Context) error {
	t.rolledBack = true
	return t.rollbackErr
}

type fakeTxBeginner struct {
	tx  *fakeTicketTx
	err error
}

func (b *fakeTxBeginner) Begin(ctx context.Context) (ticketTx, error) {
	if b.err != nil {
		return nil, b.err
	}
	return b.tx, nil
}

type fakeTxFactory struct {
	q ticketTxQuerier
}

func (f fakeTxFactory) WithTx(tx ticketTx) ticketTxQuerier { return f.q }

// fakeTxQuerier implementa ticketTxQuerier em memória, com contadores de
// chamadas para provar que nenhuma mutação ocorreu em caminhos idempotentes.
type fakeTxQuerier struct {
	ticket       *querier.Ticket
	loja         *querier.Loja
	praca        *querier.Praca
	ticketPracas []querier.TicketPraca
	allRetiradas bool

	err error

	cancelCalls   int
	finalizeCalls int
	prontoCalls   int
	rechamarCalls int
	retirarCalls  int
}

func (f *fakeTxQuerier) GetTicketForUpdate(ctx context.Context, id uuid.UUID) (querier.Ticket, error) {
	if f.err != nil {
		return querier.Ticket{}, f.err
	}
	if f.ticket == nil || f.ticket.ID != id {
		return querier.Ticket{}, pgx.ErrNoRows
	}
	return *f.ticket, nil
}

func (f *fakeTxQuerier) GetLoja(ctx context.Context, id uuid.UUID) (querier.Loja, error) {
	if f.loja == nil {
		return querier.Loja{}, pgx.ErrNoRows
	}
	return *f.loja, nil
}

func (f *fakeTxQuerier) GetPraca(ctx context.Context, id uuid.UUID) (querier.Praca, error) {
	if f.praca == nil || f.praca.ID != id {
		return querier.Praca{}, pgx.ErrNoRows
	}
	return *f.praca, nil
}

func (f *fakeTxQuerier) CancelTicket(ctx context.Context, id uuid.UUID) (querier.Ticket, error) {
	f.cancelCalls++
	if f.ticket == nil || f.ticket.Status != "ABERTO" {
		return querier.Ticket{}, pgx.ErrNoRows
	}
	f.ticket.Status = "CANCELADO"
	return *f.ticket, nil
}

func (f *fakeTxQuerier) FinalizeTicket(ctx context.Context, id uuid.UUID) (querier.Ticket, error) {
	f.finalizeCalls++
	if f.ticket == nil || f.ticket.Status != "ABERTO" {
		return querier.Ticket{}, pgx.ErrNoRows
	}
	f.ticket.Status = "FINALIZADO"
	f.ticket.FinalizadoEm = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	return *f.ticket, nil
}

func (f *fakeTxQuerier) UpdateTicketPracaPronto(ctx context.Context, arg querier.UpdateTicketPracaProntoParams) (querier.TicketPraca, error) {
	f.prontoCalls++
	for i := range f.ticketPracas {
		tp := &f.ticketPracas[i]
		if tp.TicketID == arg.TicketID && tp.PracaID == arg.PracaID {
			if tp.Status != "PENDENTE" {
				return querier.TicketPraca{}, pgx.ErrNoRows
			}
			now := time.Now()
			tp.Status = "CHAMADO"
			tp.ProntoEm = pgtype.Timestamptz{Time: now, Valid: true}
			tp.ChamadoEm = pgtype.Timestamptz{Time: now, Valid: true}
			return *tp, nil
		}
	}
	return querier.TicketPraca{}, pgx.ErrNoRows
}

func (f *fakeTxQuerier) UpdateTicketPracaRechamar(ctx context.Context, arg querier.UpdateTicketPracaRechamarParams) (querier.TicketPraca, error) {
	f.rechamarCalls++
	for i := range f.ticketPracas {
		tp := &f.ticketPracas[i]
		if tp.TicketID == arg.TicketID && tp.PracaID == arg.PracaID {
			if tp.Status != "CHAMADO" {
				return querier.TicketPraca{}, pgx.ErrNoRows
			}
			tp.RechamadoEm = pgtype.Timestamptz{Time: time.Now(), Valid: true}
			return *tp, nil
		}
	}
	return querier.TicketPraca{}, pgx.ErrNoRows
}

func (f *fakeTxQuerier) UpdateTicketPracaRetirar(ctx context.Context, arg querier.UpdateTicketPracaRetirarParams) (querier.TicketPraca, error) {
	f.retirarCalls++
	for i := range f.ticketPracas {
		tp := &f.ticketPracas[i]
		if tp.TicketID == arg.TicketID && tp.PracaID == arg.PracaID {
			if tp.Status != "CHAMADO" {
				return querier.TicketPraca{}, pgx.ErrNoRows
			}
			tp.Status = "RETIRADO"
			tp.RetiradoEm = pgtype.Timestamptz{Time: time.Now(), Valid: true}
			return *tp, nil
		}
	}
	return querier.TicketPraca{}, pgx.ErrNoRows
}

func (f *fakeTxQuerier) CheckAllPracasRetiradas(ctx context.Context, ticketID uuid.UUID) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.allRetiradas, nil
}

// attachFakeTx liga o protocolo transacional a um querier em memória.
func attachFakeTx(h *Handler, fq *fakeTxQuerier, ftx *fakeTicketTx) {
	if ftx == nil {
		ftx = &fakeTicketTx{}
	}
	h.txBeginner = &fakeTxBeginner{tx: ftx}
	h.txQueries = fakeTxFactory{q: fq}
}
