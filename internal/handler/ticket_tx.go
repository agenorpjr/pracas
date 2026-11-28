package handler

import (
	"context"
	"errors"
	"net/http"

	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

// Erros sentinela do protocolo transacional de tickets.
//
// A leitura prévia fora da transação é apenas fast-fail de UX; a decisão de
// estado é sempre tomada sob o lock de GetTicketForUpdate.
var (
	errTicketNotFound = errors.New("ticket not found")
	errTicketScope    = errors.New("ticket not found")
	errPracaScope     = errors.New("praca not found in this ticket's loja")
	errTicketState    = errors.New("ticket state conflict")
	errTxUnavailable  = errors.New("transactional path unavailable")
)

// stateConflictError carrega a mensagem específica de um conflito de estado
// (HTTP 409) e casa com errTicketState via errors.Is.
type stateConflictError struct {
	msg string
}

func (e *stateConflictError) Error() string { return e.msg }

func (e *stateConflictError) Is(target error) bool { return target == errTicketState }

func newStateConflict(msg string) error { return &stateConflictError{msg: msg} }

// ticketTx é o subconjunto de pgx.Tx usado pelo protocolo. Permite injeção de
// uma transação falsa em testes unitários, sem banco.
type ticketTx interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// txBeginner abre transações. *pgxpool.Pool é adaptado por poolTxBeginner.
type txBeginner interface {
	Begin(ctx context.Context) (ticketTx, error)
}

// ticketTxQuerier é o subconjunto de queries usado dentro da transação.
// Todas as leituras e mutações da operação passam por aqui.
type ticketTxQuerier interface {
	GetTicketForUpdate(ctx context.Context, id uuid.UUID) (querier.GetTicketForUpdateRow, error)
	GetLoja(ctx context.Context, id uuid.UUID) (querier.Loja, error)
	GetPraca(ctx context.Context, id uuid.UUID) (querier.Praca, error)
	CancelTicket(ctx context.Context, id uuid.UUID) (querier.CancelTicketRow, error)
	FinalizeTicket(ctx context.Context, id uuid.UUID) (querier.FinalizeTicketRow, error)
	UpdateTicketPracaPronto(ctx context.Context, arg querier.UpdateTicketPracaProntoParams) (querier.TicketPraca, error)
	UpdateTicketPracaRechamar(ctx context.Context, arg querier.UpdateTicketPracaRechamarParams) (querier.TicketPraca, error)
	UpdateTicketPracaRetirar(ctx context.Context, arg querier.UpdateTicketPracaRetirarParams) (querier.TicketPraca, error)
	CheckAllPracasRetiradas(ctx context.Context, ticketID uuid.UUID) (bool, error)

	// Criação de ticket (5.27): a geração de senha e os vínculos de praça
	// acontecem na mesma transação, sem caminho alternativo.
	AcquireSenhaGenerationLock(ctx context.Context, hashtext string) error
	GetNextSenhaNumberTyped(ctx context.Context, arg querier.GetNextSenhaNumberTypedParams) (int32, error)
	CreateTicket(ctx context.Context, arg querier.CreateTicketParams) (querier.CreateTicketRow, error)
	CreateTicketPraca(ctx context.Context, arg querier.CreateTicketPracaParams) (querier.TicketPraca, error)
}

// txQuerierFactory vincula as queries a uma transação.
type txQuerierFactory interface {
	WithTx(tx ticketTx) ticketTxQuerier
}

// sqlcTxFactory adapta *querier.Queries ao protocolo.
type sqlcTxFactory struct {
	q *querier.Queries
}

func (f sqlcTxFactory) WithTx(tx ticketTx) ticketTxQuerier {
	pgxTx, ok := tx.(pgx.Tx)
	if !ok {
		return nil
	}
	return f.q.WithTx(pgxTx)
}

// poolTxBeginner adapta *pgxpool.Pool ao protocolo.
type poolTxBeginner struct {
	pool *pgxpool.Pool
}

func (b poolTxBeginner) Begin(ctx context.Context) (ticketTx, error) {
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return tx, nil
}

// withTicketTx executa fn dentro de uma transação, com a linha do ticket
// travada (FOR UPDATE) antes de qualquer outra operação.
//
// Ordem fixa de aquisição de locks:
//  1. tickets (FOR UPDATE)
//  2. ticket_pracas (locks implícitos dos UPDATE)
//
// A publicação de eventos deve ocorrer somente após o retorno bem-sucedido
// desta função, ou seja, após o commit.
func (h *Handler) withTicketTx(
	ctx context.Context,
	ticketID uuid.UUID,
	empresaID uuid.UUID,
	fn func(ctx context.Context, qtx ticketTxQuerier, ticket querier.GetTicketForUpdateRow) (querier.GetTicketForUpdateRow, error),
) (querier.GetTicketForUpdateRow, error) {
	if h.txBeginner == nil || h.txQueries == nil {
		return querier.GetTicketForUpdateRow{}, errTxUnavailable
	}

	tx, err := h.txBeginner.Begin(ctx)
	if err != nil {
		return querier.GetTicketForUpdateRow{}, err
	}
	// Rollback é no-op após commit bem-sucedido.
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := h.txQueries.WithTx(tx)
	if qtx == nil {
		return querier.GetTicketForUpdateRow{}, errTxUnavailable
	}

	ticket, err := qtx.GetTicketForUpdate(ctx, ticketID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return querier.GetTicketForUpdateRow{}, errTicketNotFound
		}
		return querier.GetTicketForUpdateRow{}, err
	}

	loja, err := qtx.GetLoja(ctx, ticket.LojaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return querier.GetTicketForUpdateRow{}, errTicketScope
		}
		return querier.GetTicketForUpdateRow{}, err
	}
	if loja.EmpresaID != empresaID {
		return querier.GetTicketForUpdateRow{}, errTicketScope
	}

	result, err := fn(ctx, qtx, ticket)
	if err != nil {
		return querier.GetTicketForUpdateRow{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return querier.GetTicketForUpdateRow{}, err
	}

	return result, nil
}

// validatePracaInTicketLoja garante que a praça existe e pertence à loja do
// ticket, dentro da transação.
func (h *Handler) validatePracaInTicketLoja(ctx context.Context, qtx ticketTxQuerier, ticket querier.GetTicketForUpdateRow, pracaID uuid.UUID) (querier.Praca, error) {
	praca, err := qtx.GetPraca(ctx, pracaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return querier.Praca{}, errPracaScope
		}
		return querier.Praca{}, err
	}
	if praca.LojaID != ticket.LojaID {
		return querier.Praca{}, errPracaScope
	}
	return praca, nil
}

// requireTicketAberto bloqueia qualquer operação de praça em ticket que não
// esteja ABERTO (CANCELADO ou FINALIZADO).
func requireTicketAberto(ticket querier.GetTicketForUpdateRow) error {
	if ticket.Status != "ABERTO" {
		return newStateConflict("Ticket is not open")
	}
	return nil
}

// writeTicketError traduz os erros do protocolo para respostas HTTP.
func (h *Handler) writeTicketError(w http.ResponseWriter, err error) {
	var sce *stateConflictError

	switch {
	case errors.Is(err, errPracaScope):
		http.Error(w, "Praca not found in this ticket's loja", http.StatusNotFound)
	case errors.Is(err, errTicketNotFound), errors.Is(err, errTicketScope):
		http.Error(w, "Ticket not found", http.StatusNotFound)
	case errors.As(err, &sce):
		http.Error(w, sce.Error(), http.StatusConflict)
	case errors.Is(err, errTxUnavailable):
		log.Error().Err(err).Msg("Transactional path unavailable")
		http.Error(w, "Failed to process ticket", http.StatusInternalServerError)
	default:
		log.Error().Err(err).Msg("Failed to process ticket")
		http.Error(w, "Failed to process ticket", http.StatusInternalServerError)
	}
}
