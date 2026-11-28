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

	// nextSequencia é o MAX(sequencia) atual da loja+dia no fake.
	nextSequencia int32

	err error

	cancelCalls       int
	finalizeCalls     int
	prontoCalls       int
	rechamarCalls     int
	retirarCalls      int
	lockCalls         int
	createTicketCalls int
}

func (f *fakeTxQuerier) GetTicketForUpdate(ctx context.Context, id uuid.UUID) (querier.GetTicketForUpdateRow, error) {
	if f.err != nil {
		return querier.GetTicketForUpdateRow{}, f.err
	}
	if f.ticket == nil || f.ticket.ID != id {
		return querier.GetTicketForUpdateRow{}, pgx.ErrNoRows
	}
	return querier.GetTicketForUpdateRow{
		ID:             f.ticket.ID,
		LojaID:         f.ticket.LojaID,
		NumeroSenha:    f.ticket.NumeroSenha,
		DataReferencia: f.ticket.DataReferencia,
		Status:         f.ticket.Status,
		Sequencia:      f.ticket.Sequencia,
		CriadoEm:       f.ticket.CriadoEm,
		AtualizadoEm:   f.ticket.AtualizadoEm,
		FinalizadoEm:   f.ticket.FinalizadoEm,
	}, nil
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

func (f *fakeTxQuerier) CancelTicket(ctx context.Context, id uuid.UUID) (querier.CancelTicketRow, error) {
	f.cancelCalls++
	if f.ticket == nil || f.ticket.Status != "ABERTO" {
		return querier.CancelTicketRow{}, pgx.ErrNoRows
	}
	f.ticket.Status = "CANCELADO"
	return querier.CancelTicketRow{
		ID:             f.ticket.ID,
		LojaID:         f.ticket.LojaID,
		NumeroSenha:    f.ticket.NumeroSenha,
		DataReferencia: f.ticket.DataReferencia,
		Status:         f.ticket.Status,
		CriadoEm:       f.ticket.CriadoEm,
		AtualizadoEm:   f.ticket.AtualizadoEm,
		FinalizadoEm:   f.ticket.FinalizadoEm,
	}, nil
}

func (f *fakeTxQuerier) FinalizeTicket(ctx context.Context, id uuid.UUID) (querier.FinalizeTicketRow, error) {
	f.finalizeCalls++
	if f.ticket == nil || f.ticket.Status != "ABERTO" {
		return querier.FinalizeTicketRow{}, pgx.ErrNoRows
	}
	f.ticket.Status = "FINALIZADO"
	f.ticket.FinalizadoEm = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	return querier.FinalizeTicketRow{
		ID:             f.ticket.ID,
		LojaID:         f.ticket.LojaID,
		NumeroSenha:    f.ticket.NumeroSenha,
		DataReferencia: f.ticket.DataReferencia,
		Status:         f.ticket.Status,
		CriadoEm:       f.ticket.CriadoEm,
		AtualizadoEm:   f.ticket.AtualizadoEm,
		FinalizadoEm:   f.ticket.FinalizadoEm,
	}, nil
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

func (f *fakeTxQuerier) AcquireSenhaGenerationLock(ctx context.Context, hashtext string) error {
	f.lockCalls++
	return f.err
}

func (f *fakeTxQuerier) GetNextSenhaNumberTyped(ctx context.Context, arg querier.GetNextSenhaNumberTypedParams) (int32, error) {
	if f.err != nil {
		return 0, f.err
	}
	return f.nextSequencia, nil
}

func (f *fakeTxQuerier) CreateTicket(ctx context.Context, arg querier.CreateTicketParams) (querier.CreateTicketRow, error) {
	f.createTicketCalls++
	if f.err != nil {
		return querier.CreateTicketRow{}, f.err
	}
	now := time.Now()
	if f.ticket == nil {
		f.ticket = &querier.Ticket{ID: uuid.New()}
	}
	f.ticket.LojaID = arg.LojaID
	f.ticket.NumeroSenha = arg.NumeroSenha
	f.ticket.DataReferencia = arg.DataReferencia
	f.ticket.Status = "ABERTO"
	f.ticket.Sequencia = arg.Sequencia
	f.ticket.CriadoEm = now
	f.ticket.AtualizadoEm = now
	return querier.CreateTicketRow{
		ID:             f.ticket.ID,
		LojaID:         f.ticket.LojaID,
		NumeroSenha:    f.ticket.NumeroSenha,
		DataReferencia: f.ticket.DataReferencia,
		Status:         f.ticket.Status,
		Sequencia:      f.ticket.Sequencia,
		CriadoEm:       f.ticket.CriadoEm,
		AtualizadoEm:   f.ticket.AtualizadoEm,
	}, nil
}

func (f *fakeTxQuerier) CreateTicketPraca(ctx context.Context, arg querier.CreateTicketPracaParams) (querier.TicketPraca, error) {
	if f.err != nil {
		return querier.TicketPraca{}, f.err
	}
	now := time.Now()
	tp := querier.TicketPraca{
		ID:           uuid.New(),
		TicketID:     arg.TicketID,
		PracaID:      arg.PracaID,
		Status:       "PENDENTE",
		CriadoEm:     now,
		AtualizadoEm: now,
	}
	f.ticketPracas = append(f.ticketPracas, tp)
	return tp, nil
}

// attachFakeTx liga o protocolo transacional a um querier em memória.
func attachFakeTx(h *Handler, fq *fakeTxQuerier, ftx *fakeTicketTx) {
	if ftx == nil {
		ftx = &fakeTicketTx{}
	}
	h.txBeginner = &fakeTxBeginner{tx: ftx}
	h.txQueries = fakeTxFactory{q: fq}
}
