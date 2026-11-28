package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"
)

type mockTicketQuerier struct {
	empresaID               uuid.UUID
	lojaID                  uuid.UUID
	usuarioID               uuid.UUID
	ticket                  *querier.Ticket
	tickets                 []querier.Ticket
	ticketsTotal            int64
	ticketPracas            []querier.TicketPraca
	ticketPracasByTicketIDs []querier.ListTicketPracasByTicketIDsRow
	loja                    *querier.Loja
	praca                   *querier.Praca
	err                     error
	hasPermissao            bool
	permissionRows          []querier.GetUsuarioPapeisWithPermissoesRow
	permissionErr           error
	usuarioOverride         *querier.Usuario
	lojaErr                 error
	ticketReadErr           error
	ticketPracasReadErr     error
	ticketPracaReadErr      error
	lookupResult            *querier.GetOpenTicketForPracaByNumeroRow
	lookupErr               error
	lookupParams            querier.GetOpenTicketForPracaByNumeroParams
	lookupCalls             int
	allRetiradas            bool
}

func (m *mockTicketQuerier) GetUsuarioByEmailOnly(ctx context.Context, email string) (querier.Usuario, error) {
	if m.err != nil {
		return querier.Usuario{}, m.err
	}
	return querier.Usuario{
		ID:           m.usuarioID,
		EmpresaID:    m.empresaID,
		LojaID:       pgtype.UUID{Valid: false},
		Nome:         "Test User",
		Email:        email,
		SenhaHash:    "hash",
		Ativo:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}, nil
}

func (m *mockTicketQuerier) GetUsuarioPapeisWithPermissoes(ctx context.Context, usuarioID uuid.UUID) ([]querier.GetUsuarioPapeisWithPermissoesRow, error) {
	if m.permissionErr != nil {
		return nil, m.permissionErr
	}
	if m.permissionRows != nil {
		return m.permissionRows, nil
	}
	if m.hasPermissao {
		return []querier.GetUsuarioPapeisWithPermissoesRow{
			{PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "ticket.gerenciar"},
			{PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "ticket.operar"},
			{PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "loja.gerenciar"},
		}, nil
	}
	return []querier.GetUsuarioPapeisWithPermissoesRow{}, nil
}

func (m *mockTicketQuerier) GetUsuario(ctx context.Context, id uuid.UUID) (querier.Usuario, error) {
	if m.err != nil {
		return querier.Usuario{}, m.err
	}
	if m.usuarioOverride != nil {
		return *m.usuarioOverride, nil
	}
	return querier.Usuario{
		ID:           m.usuarioID,
		EmpresaID:    m.empresaID,
		LojaID:       pgtype.UUID{Valid: false},
		Nome:         "Test User",
		Email:        "test@example.com",
		SenhaHash:    "hash",
		Ativo:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}, nil
}

func (m *mockTicketQuerier) GetLoja(ctx context.Context, id uuid.UUID) (querier.Loja, error) {
	if m.lojaErr != nil {
		return querier.Loja{}, m.lojaErr
	}
	if m.loja != nil && m.loja.ID == id {
		return *m.loja, nil
	}
	if m.lojaID != uuid.Nil && id == m.lojaID {
		return querier.Loja{
			ID:           m.lojaID,
			EmpresaID:    m.empresaID,
			Nome:         "Test Loja",
			Codigo:       "TEST001",
			Ativo:        true,
			CriadoEm:     time.Now(),
			AtualizadoEm: time.Now(),
		}, nil
	}
	return querier.Loja{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) GetPraca(ctx context.Context, id uuid.UUID) (querier.Praca, error) {
	if m.ticketPracaReadErr != nil {
		return querier.Praca{}, m.ticketPracaReadErr
	}
	if m.praca != nil && m.praca.ID == id {
		return *m.praca, nil
	}
	return querier.Praca{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) GetPracasByIds(ctx context.Context, arg querier.GetPracasByIdsParams) ([]querier.Praca, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.praca != nil {
		return []querier.Praca{*m.praca}, nil
	}
	return []querier.Praca{}, nil
}
func (m *mockTicketQuerier) GetChamadosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.GetChamadosByPracaRow, error) {
	return nil, nil
}

func (m *mockTicketQuerier) CreateTicket(ctx context.Context, arg querier.CreateTicketParams) (querier.CreateTicketRow, error) {
	if m.err != nil {
		return querier.CreateTicketRow{}, m.err
	}
	now := time.Now()
	ticket := querier.CreateTicketRow{
		ID:             uuid.New(),
		LojaID:         arg.LojaID,
		NumeroSenha:    arg.NumeroSenha,
		DataReferencia: arg.DataReferencia,
		Status:         "ABERTO",
		Sequencia:      arg.Sequencia,
		CriadoEm:       now,
		AtualizadoEm:   now,
	}
	m.ticket = &querier.Ticket{
		ID:             ticket.ID,
		LojaID:         ticket.LojaID,
		NumeroSenha:    ticket.NumeroSenha,
		DataReferencia: ticket.DataReferencia,
		Status:         ticket.Status,
		Sequencia:      ticket.Sequencia,
		CriadoEm:       ticket.CriadoEm,
		AtualizadoEm:   ticket.AtualizadoEm,
	}
	return ticket, nil
}

func (m *mockTicketQuerier) GetTicket(ctx context.Context, id uuid.UUID) (querier.GetTicketRow, error) {
	if m.ticketReadErr != nil {
		return querier.GetTicketRow{}, m.ticketReadErr
	}
	if m.ticket != nil && m.ticket.ID == id {
		return querier.GetTicketRow{
			ID:             m.ticket.ID,
			LojaID:         m.ticket.LojaID,
			NumeroSenha:    m.ticket.NumeroSenha,
			DataReferencia: m.ticket.DataReferencia,
			Status:         m.ticket.Status,
			Sequencia:      m.ticket.Sequencia,
			CriadoEm:       m.ticket.CriadoEm,
			AtualizadoEm:   m.ticket.AtualizadoEm,
			FinalizadoEm:   m.ticket.FinalizadoEm,
		}, nil
	}
	return querier.GetTicketRow{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) GetTicketWithPracas(ctx context.Context, id uuid.UUID) (querier.GetTicketWithPracasRow, error) {
	if m.ticket != nil && m.ticket.ID == id {
		return querier.GetTicketWithPracasRow{
			ID:             m.ticket.ID,
			LojaID:         m.ticket.LojaID,
			NumeroSenha:    m.ticket.NumeroSenha,
			DataReferencia: m.ticket.DataReferencia,
			Status:         m.ticket.Status,
			CriadoEm:       m.ticket.CriadoEm,
			AtualizadoEm:   m.ticket.AtualizadoEm,
			FinalizadoEm:   m.ticket.FinalizadoEm,
		}, nil
	}
	return querier.GetTicketWithPracasRow{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) ListTicketsByLoja(ctx context.Context, arg querier.ListTicketsByLojaParams) ([]querier.ListTicketsByLojaRow, error) {
	if m.ticketReadErr != nil {
		return nil, m.ticketReadErr
	}
	if m.err != nil {
		return nil, m.err
	}

	var source []querier.Ticket
	if m.tickets != nil {
		source = m.tickets
	} else if m.ticket != nil {
		source = []querier.Ticket{*m.ticket}
	} else {
		return []querier.ListTicketsByLojaRow{}, nil
	}

	all := make([]querier.ListTicketsByLojaRow, len(source))
	for i, t := range source {
		all[i] = querier.ListTicketsByLojaRow{
			ID:             t.ID,
			LojaID:         t.LojaID,
			NumeroSenha:    t.NumeroSenha,
			DataReferencia: t.DataReferencia,
			Status:         t.Status,
			Sequencia:      t.Sequencia,
			CriadoEm:       t.CriadoEm,
			AtualizadoEm:   t.AtualizadoEm,
			FinalizadoEm:   t.FinalizadoEm,
		}
	}

	start := int(arg.Offset)
	if start > len(all) {
		start = len(all)
	}
	end := start + int(arg.Limit)
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], nil
}

func (m *mockTicketQuerier) GetOpenTicketForPracaByNumero(ctx context.Context, arg querier.GetOpenTicketForPracaByNumeroParams) (querier.GetOpenTicketForPracaByNumeroRow, error) {
	m.lookupCalls++
	m.lookupParams = arg
	if m.lookupErr != nil {
		return querier.GetOpenTicketForPracaByNumeroRow{}, m.lookupErr
	}
	if m.lookupResult != nil {
		return *m.lookupResult, nil
	}
	return querier.GetOpenTicketForPracaByNumeroRow{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) CountTicketsByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	if m.ticketsTotal > 0 {
		return m.ticketsTotal, nil
	}
	return int64(len(m.tickets)), nil
}

func (m *mockTicketQuerier) ListTicketPracasByTicketIDs(ctx context.Context, ticketIDs []uuid.UUID) ([]querier.ListTicketPracasByTicketIDsRow, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.ticketPracasByTicketIDs != nil {
		return m.ticketPracasByTicketIDs, nil
	}
	return []querier.ListTicketPracasByTicketIDsRow{}, nil
}

func (m *mockTicketQuerier) GetTicketHistoryByPraca(ctx context.Context, arg querier.GetTicketHistoryByPracaParams) ([]querier.GetTicketHistoryByPracaRow, error) {
	if m.err != nil {
		return nil, m.err
	}
	return nil, nil
}

func (m *mockTicketQuerier) GetTicketForUpdate(ctx context.Context, id uuid.UUID) (querier.GetTicketForUpdateRow, error) {
	if m.err != nil {
		return querier.GetTicketForUpdateRow{}, m.err
	}
	if m.ticket != nil && m.ticket.ID == id {
		return querier.GetTicketForUpdateRow{
			ID:             m.ticket.ID,
			LojaID:         m.ticket.LojaID,
			NumeroSenha:    m.ticket.NumeroSenha,
			DataReferencia: m.ticket.DataReferencia,
			Status:         m.ticket.Status,
			Sequencia:      m.ticket.Sequencia,
			CriadoEm:       m.ticket.CriadoEm,
			AtualizadoEm:   m.ticket.AtualizadoEm,
			FinalizadoEm:   m.ticket.FinalizadoEm,
		}, nil
	}
	return querier.GetTicketForUpdateRow{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) CancelTicket(ctx context.Context, id uuid.UUID) (querier.CancelTicketRow, error) {
	if m.err != nil {
		return querier.CancelTicketRow{}, m.err
	}
	if m.ticket != nil && m.ticket.ID == id && m.ticket.Status == "ABERTO" {
		m.ticket.Status = "CANCELADO"
		m.ticket.AtualizadoEm = time.Now()
		return querier.CancelTicketRow{
			ID:             m.ticket.ID,
			LojaID:         m.ticket.LojaID,
			NumeroSenha:    m.ticket.NumeroSenha,
			DataReferencia: m.ticket.DataReferencia,
			Status:         m.ticket.Status,
			CriadoEm:       m.ticket.CriadoEm,
			AtualizadoEm:   m.ticket.AtualizadoEm,
			FinalizadoEm:   m.ticket.FinalizadoEm,
		}, nil
	}
	return querier.CancelTicketRow{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) FinalizeTicket(ctx context.Context, id uuid.UUID) (querier.FinalizeTicketRow, error) {
	if m.err != nil {
		return querier.FinalizeTicketRow{}, m.err
	}
	if m.ticket != nil && m.ticket.ID == id && m.ticket.Status == "ABERTO" {
		m.ticket.Status = "FINALIZADO"
		m.ticket.FinalizadoEm = pgtype.Timestamptz{Time: time.Now(), Valid: true}
		m.ticket.AtualizadoEm = time.Now()
		return querier.FinalizeTicketRow{
			ID:             m.ticket.ID,
			LojaID:         m.ticket.LojaID,
			NumeroSenha:    m.ticket.NumeroSenha,
			DataReferencia: m.ticket.DataReferencia,
			Status:         m.ticket.Status,
			CriadoEm:       m.ticket.CriadoEm,
			AtualizadoEm:   m.ticket.AtualizadoEm,
			FinalizadoEm:   m.ticket.FinalizadoEm,
		}, nil
	}
	return querier.FinalizeTicketRow{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) CreateTicketPraca(ctx context.Context, arg querier.CreateTicketPracaParams) (querier.TicketPraca, error) {
	if m.err != nil {
		return querier.TicketPraca{}, m.err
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
	m.ticketPracas = append(m.ticketPracas, tp)
	return tp, nil
}

func (m *mockTicketQuerier) GetTicketPraca(ctx context.Context, arg querier.GetTicketPracaParams) (querier.TicketPraca, error) {
	for _, tp := range m.ticketPracas {
		if tp.TicketID == arg.TicketID && tp.PracaID == arg.PracaID {
			return tp, nil
		}
	}
	return querier.TicketPraca{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) ListTicketPracasByTicket(ctx context.Context, ticketID uuid.UUID) ([]querier.TicketPraca, error) {
	if m.ticketPracasReadErr != nil {
		return nil, m.ticketPracasReadErr
	}
	if m.err != nil {
		return nil, m.err
	}
	if m.ticketPracas != nil {
		var result []querier.TicketPraca
		for _, tp := range m.ticketPracas {
			if tp.TicketID == ticketID {
				result = append(result, tp)
			}
		}
		return result, nil
	}
	return []querier.TicketPraca{}, nil
}

func (m *mockTicketQuerier) UpdateTicketPracaPronto(ctx context.Context, arg querier.UpdateTicketPracaProntoParams) (querier.TicketPraca, error) {
	if m.err != nil {
		return querier.TicketPraca{}, m.err
	}
	for i, tp := range m.ticketPracas {
		if tp.TicketID == arg.TicketID && tp.PracaID == arg.PracaID {
			if tp.Status != "PENDENTE" {
				return querier.TicketPraca{}, pgx.ErrNoRows
			}
			now := time.Now()
			m.ticketPracas[i].Status = "CHAMADO"
			m.ticketPracas[i].ProntoEm = pgtype.Timestamptz{Time: now, Valid: true}
			m.ticketPracas[i].ChamadoEm = pgtype.Timestamptz{Time: now, Valid: true}
			m.ticketPracas[i].AtualizadoEm = now
			return m.ticketPracas[i], nil
		}
	}
	return querier.TicketPraca{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) UpdateTicketPracaRechamar(ctx context.Context, arg querier.UpdateTicketPracaRechamarParams) (querier.TicketPraca, error) {
	if m.err != nil {
		return querier.TicketPraca{}, m.err
	}
	for i, tp := range m.ticketPracas {
		if tp.TicketID == arg.TicketID && tp.PracaID == arg.PracaID {
			if tp.Status != "CHAMADO" {
				return querier.TicketPraca{}, pgx.ErrNoRows
			}
			now := time.Now()
			m.ticketPracas[i].Status = "CHAMADO"
			m.ticketPracas[i].RechamadoEm = pgtype.Timestamptz{Time: now, Valid: true}
			m.ticketPracas[i].AtualizadoEm = now
			return m.ticketPracas[i], nil
		}
	}
	return querier.TicketPraca{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) UpdateTicketPracaRetirar(ctx context.Context, arg querier.UpdateTicketPracaRetirarParams) (querier.TicketPraca, error) {
	if m.err != nil {
		return querier.TicketPraca{}, m.err
	}
	for i, tp := range m.ticketPracas {
		if tp.TicketID == arg.TicketID && tp.PracaID == arg.PracaID {
			if tp.Status != "CHAMADO" {
				return querier.TicketPraca{}, pgx.ErrNoRows
			}
			now := time.Now()
			m.ticketPracas[i].Status = "RETIRADO"
			m.ticketPracas[i].RetiradoEm = pgtype.Timestamptz{Time: now, Valid: true}
			m.ticketPracas[i].AtualizadoEm = now
			return m.ticketPracas[i], nil
		}
	}
	return querier.TicketPraca{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) CheckAllPracasRetiradas(ctx context.Context, ticketID uuid.UUID) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	return m.allRetiradas, nil
}

func (m *mockTicketQuerier) GetNextSenhaNumber(ctx context.Context, arg querier.GetNextSenhaNumberParams) (interface{}, error) {
	if m.err != nil {
		return nil, m.err
	}
	return int64(0), nil
}

func (m *mockTicketQuerier) CreatePraca(ctx context.Context, arg querier.CreatePracaParams) (querier.Praca, error) {
	if m.err != nil {
		return querier.Praca{}, m.err
	}
	now := time.Now()
	praca := querier.Praca{
		ID:            uuid.New(),
		LojaID:        arg.LojaID,
		Nome:          arg.Nome,
		Descricao:     arg.Descricao,
		Cor:           arg.Cor,
		OrdemExibicao: arg.OrdemExibicao,
		Ativa:         arg.Ativa,
		CriadoEm:      now,
		AtualizadoEm:  now,
	}
	m.praca = &praca
	return praca, nil
}

func (m *mockTicketQuerier) GetPracaByLojaAndNome(ctx context.Context, arg querier.GetPracaByLojaAndNomeParams) (querier.Praca, error) {
	if m.praca != nil && m.praca.LojaID == arg.LojaID && m.praca.Nome == arg.Nome {
		return *m.praca, nil
	}
	return querier.Praca{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) ListPracasByLoja(ctx context.Context, arg querier.ListPracasByLojaParams) ([]querier.Praca, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.praca != nil && m.praca.LojaID == arg.LojaID {
		return []querier.Praca{*m.praca}, nil
	}
	return []querier.Praca{}, nil
}

func (m *mockTicketQuerier) ListPracasAtivasByLoja(ctx context.Context, lojaID uuid.UUID) ([]querier.Praca, error) {
	if m.praca != nil && m.praca.LojaID == lojaID && m.praca.Ativa {
		return []querier.Praca{*m.praca}, nil
	}
	return nil, nil
}

func (m *mockTicketQuerier) UpdatePraca(ctx context.Context, arg querier.UpdatePracaParams) (querier.Praca, error) {
	if m.err != nil {
		return querier.Praca{}, m.err
	}
	if m.praca != nil && m.praca.ID == arg.ID {
		m.praca.Nome = arg.Nome
		m.praca.Descricao = arg.Descricao
		m.praca.Cor = arg.Cor
		m.praca.OrdemExibicao = arg.OrdemExibicao
		m.praca.Ativa = arg.Ativa
		m.praca.AtualizadoEm = time.Now()
		return *m.praca, nil
	}
	return querier.Praca{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) DeletePraca(ctx context.Context, arg querier.DeletePracaParams) error {
	if m.praca != nil && m.praca.ID == arg.ID {
		m.praca = nil
		return nil
	}
	return pgx.ErrNoRows
}

// Implement all remaining required methods from Querier interface
func (m *mockTicketQuerier) CreateEmpresa(ctx context.Context, arg querier.CreateEmpresaParams) (querier.CreateEmpresaRow, error) {
	return querier.CreateEmpresaRow{}, nil
}
func (m *mockTicketQuerier) GetEmpresa(ctx context.Context, id uuid.UUID) (querier.GetEmpresaRow, error) {
	return querier.GetEmpresaRow{ID: id, Ativo: true}, nil
}
func (m *mockTicketQuerier) GetEmpresaByCNPJ(ctx context.Context, cnpj string) (querier.GetEmpresaByCNPJRow, error) {
	return querier.GetEmpresaByCNPJRow{}, nil
}
func (m *mockTicketQuerier) GetEmpresaByCodigo(ctx context.Context, lower string) (querier.GetEmpresaByCodigoRow, error) {
	return querier.GetEmpresaByCodigoRow{}, nil
}
func (m *mockTicketQuerier) ListEmpresas(ctx context.Context, arg querier.ListEmpresasParams) ([]querier.ListEmpresasRow, error) {
	return nil, nil
}
func (m *mockTicketQuerier) UpdateEmpresa(ctx context.Context, arg querier.UpdateEmpresaParams) (querier.UpdateEmpresaRow, error) {
	return querier.UpdateEmpresaRow{}, nil
}
func (m *mockTicketQuerier) UpdateEmpresaAtivo(ctx context.Context, arg querier.UpdateEmpresaAtivoParams) (querier.UpdateEmpresaAtivoRow, error) {
	return querier.UpdateEmpresaAtivoRow{}, nil
}
func (m *mockTicketQuerier) SetPlatformAdmin(ctx context.Context, arg querier.SetPlatformAdminParams) error {
	return nil
}
func (m *mockTicketQuerier) DeleteEmpresa(ctx context.Context, id uuid.UUID) error { return nil }
func (m *mockTicketQuerier) GetUsuariosByEmail(ctx context.Context, lower string) ([]querier.GetUsuariosByEmailRow, error) {
	return nil, nil
}
func (m *mockTicketQuerier) CreateSessao(ctx context.Context, arg querier.CreateSessaoParams) (querier.Sesso, error) {
	return querier.Sesso{}, nil
}
func (m *mockTicketQuerier) GetSessaoByJTI(ctx context.Context, jti string) (querier.Sesso, error) {
	return querier.Sesso{}, nil
}
func (m *mockTicketQuerier) GetSessoesByUsuario(ctx context.Context, arg querier.GetSessoesByUsuarioParams) ([]querier.Sesso, error) {
	return nil, nil
}
func (m *mockTicketQuerier) RevogarSessao(ctx context.Context, arg querier.RevogarSessaoParams) error {
	return nil
}
func (m *mockTicketQuerier) RevogarTodasSessoesUsuario(ctx context.Context, usuarioID uuid.UUID) error {
	return nil
}
func (m *mockTicketQuerier) DeleteSessoesExpiradas(ctx context.Context) error {
	return nil
}
func (m *mockTicketQuerier) CreateLoja(ctx context.Context, arg querier.CreateLojaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockTicketQuerier) GetLojaByCodigoAndEmpresa(ctx context.Context, arg querier.GetLojaByCodigoAndEmpresaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockTicketQuerier) ListLojas(ctx context.Context, arg querier.ListLojasParams) ([]querier.Loja, error) {
	return nil, nil
}
func (m *mockTicketQuerier) UpdateLoja(ctx context.Context, arg querier.UpdateLojaParams) (querier.Loja, error) {
	return querier.Loja{}, nil
}
func (m *mockTicketQuerier) DeleteLoja(ctx context.Context, arg querier.DeleteLojaParams) error {
	return nil
}
func (m *mockTicketQuerier) CreateUsuario(ctx context.Context, arg querier.CreateUsuarioParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockTicketQuerier) GetUsuarioByEmail(ctx context.Context, arg querier.GetUsuarioByEmailParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockTicketQuerier) ListUsuarios(ctx context.Context, arg querier.ListUsuariosParams) ([]querier.Usuario, error) {
	return nil, nil
}
func (m *mockTicketQuerier) UpdateUsuario(ctx context.Context, arg querier.UpdateUsuarioParams) (querier.Usuario, error) {
	return querier.Usuario{}, nil
}
func (m *mockTicketQuerier) UpdateUsuarioSenha(ctx context.Context, arg querier.UpdateUsuarioSenhaParams) error {
	return nil
}
func (m *mockTicketQuerier) RemovePapelByNomeFromUsuario(ctx context.Context, arg querier.RemovePapelByNomeFromUsuarioParams) error {
	return nil
}
func (m *mockTicketQuerier) DeleteUsuario(ctx context.Context, arg querier.DeleteUsuarioParams) error {
	return nil
}
func (m *mockTicketQuerier) CreatePapel(ctx context.Context, arg querier.CreatePapelParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockTicketQuerier) GetPapel(ctx context.Context, id uuid.UUID) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockTicketQuerier) GetPapelByNome(ctx context.Context, arg querier.GetPapelByNomeParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockTicketQuerier) ListPapeis(ctx context.Context, arg querier.ListPapeisParams) ([]querier.Papei, error) {
	return nil, nil
}
func (m *mockTicketQuerier) UpdatePapel(ctx context.Context, arg querier.UpdatePapelParams) (querier.Papei, error) {
	return querier.Papei{}, nil
}
func (m *mockTicketQuerier) DeletePapel(ctx context.Context, arg querier.DeletePapelParams) error {
	return nil
}
func (m *mockTicketQuerier) CreatePermissao(ctx context.Context, arg querier.CreatePermissaoParams) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockTicketQuerier) GetPermissao(ctx context.Context, id uuid.UUID) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockTicketQuerier) GetPermissaoByChave(ctx context.Context, chave string) (querier.Permisso, error) {
	return querier.Permisso{}, nil
}
func (m *mockTicketQuerier) ListPermissoes(ctx context.Context, arg querier.ListPermissoesParams) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockTicketQuerier) GetPermissoesByPapel(ctx context.Context, papelID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockTicketQuerier) GetPermissoesByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockTicketQuerier) AddPermissaoToPapel(ctx context.Context, arg querier.AddPermissaoToPapelParams) error {
	return nil
}
func (m *mockTicketQuerier) RemovePermissaoFromPapel(ctx context.Context, arg querier.RemovePermissaoFromPapelParams) error {
	return nil
}
func (m *mockTicketQuerier) ListPermissoesByPapel(ctx context.Context, papelID uuid.UUID) ([]querier.Permisso, error) {
	return nil, nil
}
func (m *mockTicketQuerier) AddPapelGlobalToUsuario(ctx context.Context, arg querier.AddPapelGlobalToUsuarioParams) error {
	return nil
}
func (m *mockTicketQuerier) AddPapelScopedToUsuario(ctx context.Context, arg querier.AddPapelScopedToUsuarioParams) error {
	return nil
}
func (m *mockTicketQuerier) RemovePapelFromUsuario(ctx context.Context, arg querier.RemovePapelFromUsuarioParams) error {
	return nil
}
func (m *mockTicketQuerier) ListPapeisByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.ListPapeisByUsuarioRow, error) {
	return nil, nil
}

func (m *mockTicketQuerier) CheckUsuarioPraca(ctx context.Context, arg querier.CheckUsuarioPracaParams) (bool, error) {
	return false, nil
}

func (m *mockTicketQuerier) CreateUsuarioPraca(ctx context.Context, arg querier.CreateUsuarioPracaParams) error {
	return nil
}
func (m *mockTicketQuerier) DeleteUsuarioPracasByUsuario(ctx context.Context, usuarioID uuid.UUID) error {
	return nil
}

func (m *mockTicketQuerier) DeleteUsuarioPraca(ctx context.Context, arg querier.DeleteUsuarioPracaParams) error {
	return nil
}

func (m *mockTicketQuerier) GetUsuarioPraca(ctx context.Context, arg querier.GetUsuarioPracaParams) (querier.UsuarioPraca, error) {
	return querier.UsuarioPraca{}, nil
}

func (m *mockTicketQuerier) CountUsuarioPracas(ctx context.Context, usuarioID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockTicketQuerier) ListUsuarioPracasWithDetails(ctx context.Context, usuarioID uuid.UUID) ([]querier.ListUsuarioPracasWithDetailsRow, error) {
	return nil, nil
}

func (m *mockTicketQuerier) ListUsuariosByPraca(ctx context.Context, pracaID uuid.UUID) ([]querier.ListUsuariosByPracaRow, error) {
	return nil, nil
}

func (m *mockTicketQuerier) ListPracasByUsuario(ctx context.Context, usuarioID uuid.UUID) ([]querier.Praca, error) {
	return nil, nil
}

func (m *mockTicketQuerier) CountActivePracasByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockTicketQuerier) CountActiveTicketsByLoja(ctx context.Context, lojaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockTicketQuerier) CountActiveTicketPracasByPraca(ctx context.Context, pracaID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockTicketQuerier) GetLojaByCodigoAndEmpresaExclude(ctx context.Context, arg querier.GetLojaByCodigoAndEmpresaExcludeParams) (querier.Loja, error) {
	return querier.Loja{}, pgx.ErrNoRows
}

func (m *mockTicketQuerier) GetNextSenhaNumberTyped(ctx context.Context, arg querier.GetNextSenhaNumberTypedParams) (int32, error) {
	return 1, nil
}

func (m *mockTicketQuerier) AcquireSenhaGenerationLock(ctx context.Context, hashtext string) error {
	return nil
}

var _ querier.Querier = (*mockTicketQuerier)(nil)

func makeTicketRequest(t *testing.T, method, path string, body interface{}, token string, claims ...*auth.Claims) (*httptest.ResponseRecorder, *http.Request) {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if len(claims) > 0 && claims[0] != nil {
		ctx := context.WithValue(req.Context(), auth.ContextKeyClaims, claims[0])
		req = req.WithContext(ctx)
	}
	rctx := chi.NewRouteContext()
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	w := httptest.NewRecorder()
	return w, req
}

func setTicketURLParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		rctx = chi.NewRouteContext()
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	}
	rctx.URLParams.Add(key, value)
	return r
}

func TestCreateTicket_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()

	praca := &querier.Praca{
		ID:           pracaID,
		LojaID:       lojaID,
		Nome:         "Praça Central",
		Ativa:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}

	ticketID := uuid.New()
	ticket := &querier.Ticket{
		ID:             ticketID,
		LojaID:         lojaID,
		NumeroSenha:    "A001",
		DataReferencia: pgtype.Date{Time: time.Now(), Valid: true},
		Status:         "ABERTO",
		CriadoEm:       time.Now(),
		AtualizadoEm:   time.Now(),
	}

	mockQ := &mockTicketQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		praca:        praca,
		ticket:       ticket,
		hasPermissao: true,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		ticketPracas: []querier.TicketPraca{{
			ID:           uuid.New(),
			TicketID:     ticketID,
			PracaID:      pracaID,
			Status:       "PENDENTE",
			CriadoEm:     time.Now(),
			AtualizadoEm: time.Now(),
		}},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"ticket.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)
	// Criação é sempre transacional (5.27): injeta a transação em memória.
	attachFakeTx(h, &fakeTxQuerier{ticket: ticket}, nil)

	body := CreateTicketRequest{PracaIDs: []uuid.UUID{pracaID}}
	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/lojas/"+lojaID.String()+"/tickets", body, token, claims)
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.CreateTicket(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp TicketResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.NumeroSenha == "" {
		t.Error("Expected numero_senha to be set")
	}
	if resp.Status != "ABERTO" {
		t.Errorf("Expected status ABERTO, got %s", resp.Status)
	}
	if len(resp.Pracas) == 0 {
		t.Error("Expected at least one praca in response")
	}
}

// TestCreateTicket_WithoutPermission_Returns403 - Note: Permission check is done by middleware, not handler.
// This test verifies handler behavior when called directly (middleware not invoked).
// Integration tests would test the full middleware chain.
func TestCreateTicket_WithoutPermission_Returns403(t *testing.T) {
	t.Skip("Permission check is done by middleware, not handler. Test via integration tests.")
}

func TestCreateTicket_LojaFromOtherEmpresa_Returns404(t *testing.T) {
	empresaID := uuid.New()
	otherEmpresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()

	praca := &querier.Praca{
		ID:     pracaID,
		LojaID: lojaID,
		Nome:   "Praça Central",
		Ativa:  true,
	}

	mockQ := &mockTicketQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		praca:        praca,
		hasPermissao: true,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: otherEmpresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"ticket.gerenciar", "loja.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar", "loja.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	body := CreateTicketRequest{PracaIDs: []uuid.UUID{pracaID}}
	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/lojas/"+lojaID.String()+"/tickets", body, token, claims)
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.CreateTicket(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestGetTicket_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()

	ticket := &querier.Ticket{
		ID:             ticketID,
		LojaID:         lojaID,
		NumeroSenha:    "A001",
		DataReferencia: pgtype.Date{Time: time.Now(), Valid: true},
		Status:         "ABERTO",
		CriadoEm:       time.Now(),
		AtualizadoEm:   time.Now(),
	}

	mockQ := &mockTicketQuerier{
		empresaID: empresaID,
		lojaID:    lojaID,
		usuarioID: usuarioID,
		ticket:    ticket,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/tickets/"+ticketID.String(), nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	h.GetTicket(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp TicketResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.ID != ticketID {
		t.Errorf("Expected ID %s, got %s", ticketID, resp.ID)
	}
	if resp.NumeroSenha != "A001" {
		t.Errorf("Expected numero_senha A001, got %s", resp.NumeroSenha)
	}
}

func TestGetTicket_FromOtherEmpresa_Returns404(t *testing.T) {
	empresaID := uuid.New()
	otherEmpresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()

	ticket := &querier.Ticket{
		ID:          ticketID,
		LojaID:      lojaID,
		NumeroSenha: "A001",
		Status:      "ABERTO",
	}

	mockQ := &mockTicketQuerier{
		empresaID: empresaID,
		lojaID:    lojaID,
		usuarioID: usuarioID,
		ticket:    ticket,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: otherEmpresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/tickets/"+ticketID.String(), nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	h.GetTicket(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestTicketPronto_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()
	pracaID := uuid.New()

	ticket := &querier.Ticket{
		ID:          ticketID,
		LojaID:      lojaID,
		NumeroSenha: "A001",
		Status:      "ABERTO",
	}

	praca := &querier.Praca{
		ID:     pracaID,
		LojaID: lojaID,
		Nome:   "Praça Central",
		Ativa:  true,
	}

	ticketPracas := []querier.TicketPraca{
		{
			ID:           uuid.New(),
			TicketID:     ticketID,
			PracaID:      pracaID,
			Status:       "PENDENTE",
			CriadoEm:     time.Now(),
			AtualizadoEm: time.Now(),
		},
	}

	mockQ := &mockTicketQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		ticket:       ticket,
		praca:        praca,
		ticketPracas: ticketPracas,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"ticket.operar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.operar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)
	attachFakeTx(h, &fakeTxQuerier{
		ticket:       ticket,
		loja:         mockQ.loja,
		praca:        praca,
		ticketPracas: ticketPracas,
	}, nil)

	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/tickets/"+ticketID.String()+"/pracas/"+pracaID.String()+"/pronto", nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	req = setTicketURLParam(req, "praca_id", pracaID.String())
	h.TicketPronto(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestTicketPronto_NotPending_Returns409(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()
	pracaID := uuid.New()

	ticket := &querier.Ticket{
		ID:          ticketID,
		LojaID:      lojaID,
		NumeroSenha: "A001",
		Status:      "ABERTO",
	}

	praca := &querier.Praca{
		ID:     pracaID,
		LojaID: lojaID,
		Nome:   "Praça Central",
		Ativa:  true,
	}

	ticketPracas := []querier.TicketPraca{
		{
			ID:           uuid.New(),
			TicketID:     ticketID,
			PracaID:      pracaID,
			Status:       "CHAMADO",
			CriadoEm:     time.Now(),
			AtualizadoEm: time.Now(),
		},
	}

	mockQ := &mockTicketQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		ticket:       ticket,
		praca:        praca,
		ticketPracas: ticketPracas,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"ticket.operar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.operar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)
	attachFakeTx(h, &fakeTxQuerier{
		ticket:       ticket,
		loja:         mockQ.loja,
		praca:        praca,
		ticketPracas: ticketPracas,
	}, nil)

	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/tickets/"+ticketID.String()+"/pracas/"+pracaID.String()+"/pronto", nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	req = setTicketURLParam(req, "praca_id", pracaID.String())
	h.TicketPronto(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("Expected status 409, got %d", w.Code)
	}
}

func TestTicketRetirar_FinalizesTicket_WhenAllRetiradas(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()
	pracaID := uuid.New()

	ticket := &querier.Ticket{
		ID:          ticketID,
		LojaID:      lojaID,
		NumeroSenha: "A001",
		Status:      "ABERTO",
	}

	praca := &querier.Praca{
		ID:     pracaID,
		LojaID: lojaID,
		Nome:   "Praça Central",
		Ativa:  true,
	}

	ticketPracas := []querier.TicketPraca{
		{
			ID:           uuid.New(),
			TicketID:     ticketID,
			PracaID:      pracaID,
			Status:       "CHAMADO",
			CriadoEm:     time.Now(),
			AtualizadoEm: time.Now(),
		},
	}

	mockQ := &mockTicketQuerier{
		empresaID:    empresaID,
		lojaID:       lojaID,
		usuarioID:    usuarioID,
		ticket:       ticket,
		praca:        praca,
		ticketPracas: ticketPracas,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
		allRetiradas: true,
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"ticket.operar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.operar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)
	attachFakeTx(h, &fakeTxQuerier{
		ticket:       ticket,
		loja:         mockQ.loja,
		praca:        praca,
		ticketPracas: ticketPracas,
		allRetiradas: true,
	}, nil)

	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/tickets/"+ticketID.String()+"/pracas/"+pracaID.String()+"/retirar", nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	req = setTicketURLParam(req, "praca_id", pracaID.String())
	h.TicketRetirar(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCancelTicket_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()

	ticket := &querier.Ticket{
		ID:          ticketID,
		LojaID:      lojaID,
		NumeroSenha: "A001",
		Status:      "ABERTO",
	}

	mockQ := &mockTicketQuerier{
		empresaID: empresaID,
		lojaID:    lojaID,
		usuarioID: usuarioID,
		ticket:    ticket,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"ticket.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)
	attachFakeTx(h, &fakeTxQuerier{
		ticket: ticket,
		loja:   mockQ.loja,
	}, nil)

	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/tickets/"+ticketID.String()+"/cancelar", nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	h.CancelTicket(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCancelTicket_WithoutPermission_Returns403(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()

	ticket := &querier.Ticket{
		ID:          ticketID,
		LojaID:      lojaID,
		NumeroSenha: "A001",
		Status:      "ABERTO",
	}

	mockQ := &mockTicketQuerier{
		empresaID: empresaID,
		lojaID:    lojaID,
		usuarioID: usuarioID,
		ticket:    ticket,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: false,
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/tickets/"+ticketID.String()+"/cancelar", nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	h.CancelTicket(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected status 403, got %d", w.Code)
	}
}

func TestCancelTicket_Finalized_Returns409(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()

	ticket := &querier.Ticket{
		ID:          ticketID,
		LojaID:      lojaID,
		NumeroSenha: "A001",
		Status:      "FINALIZADO",
	}

	mockQ := &mockTicketQuerier{
		empresaID: empresaID,
		lojaID:    lojaID,
		usuarioID: usuarioID,
		ticket:    ticket,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
	}
	jwtManager := auth.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	token, _ := jwtManager.Generate(usuarioID, empresaID, nil, []string{"ADMIN"}, []string{"ticket.gerenciar"})
	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     nil,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar"},
	}
	h := NewHandler(mockQ, jwtManager, nil)

	w, req := makeTicketRequest(t, http.MethodPost, "/api/v1/tickets/"+ticketID.String()+"/cancelar", nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	h.CancelTicket(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("Expected status 409, got %d", w.Code)
	}
}

// TestGetPublicoPainel verifica que o estado inicial possui numero_senha e timestamps válidos
func TestGetPublicoPainel_Success(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	pracaID := uuid.New()

	mockQ := &mockTicketQuerier{
		empresaID: empresaID,
		lojaID:    lojaID,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		praca: &querier.Praca{
			ID:            pracaID,
			LojaID:        lojaID,
			Nome:          "Bebidas",
			Cor:           pgtype.Text{String: "#4a90d9", Valid: true},
			OrdemExibicao: 1,
			Ativa:         true,
		},
	}

	h := NewHandler(mockQ, nil, nil)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/publico/painel/"+lojaID.String(), nil, "")
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.GetPublicoPainel(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", w.Code)
	}

	var response PublicoPainelResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if response.Loja.ID != lojaID {
		t.Errorf("Expected loja_id %s, got %s", lojaID, response.Loja.ID)
	}

	if len(response.Pracas) == 0 {
		t.Error("Expected at least one praca in response")
	}

	// Verificar que cada praca tem os campos necessários
	for _, praca := range response.Pracas {
		if praca.ID == uuid.Nil {
			t.Error("Praca ID should not be nil")
		}
		if praca.Nome == "" {
			t.Error("Praca nome should not be empty")
		}
		for _, ticket := range praca.Tickets {
			if ticket.NumeroSenha == "" {
				t.Errorf("Ticket %s should have numero_senha", ticket.TicketID)
			}
			if ticket.TicketPracaID == uuid.Nil {
				t.Errorf("Ticket %s should have ticket_praca_id", ticket.TicketID)
			}
			if ticket.Status == "" {
				t.Errorf("Ticket %s should have status", ticket.TicketID)
			}
		}
	}
}

// TestGetPublicoPainel_LojaNotFound verifica 404 para loja inexistente
func TestGetPublicoPainel_LojaNotFound(t *testing.T) {
	lojaID := uuid.New()

	mockQ := &mockTicketQuerier{
		err: pgx.ErrNoRows,
	}

	h := NewHandler(mockQ, nil, nil)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/publico/painel/"+lojaID.String(), nil, "")
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.GetPublicoPainel(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

// TestGetPublicoPainel_InvalidLojaID verifica 400 para UUID inválido
func TestGetPublicoPainel_InvalidLojaID(t *testing.T) {
	mockQ := &mockTicketQuerier{}
	h := NewHandler(mockQ, nil, nil)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/publico/painel/invalid-uuid", nil, "")
	req = setTicketURLParam(req, "loja_id", "invalid-uuid")
	h.GetPublicoPainel(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

func TestGenerateSenha(t *testing.T) {
	tests := []struct {
		input    int
		expected string
	}{
		{0, "A001"},
		{1, "A002"},
		{998, "A999"},
		{999, "B001"},
		{1000, "B002"},
		{1997, "B999"},
		{1998, "C001"},
		{25973, "Z999"},
	}

	for _, tt := range tests {
		result, err := generateSenha(tt.input)
		if err != nil {
			t.Fatalf("generateSenha(%d) returned unexpected error: %v", tt.input, err)
		}
		if result != tt.expected {
			t.Errorf("generateSenha(%d) = %s, want %s", tt.input, result, tt.expected)
		}
	}

	if _, err := generateSenha(26 * 999); err == nil {
		t.Error("generateSenha should fail when the daily limit is exceeded")
	}
}

// buildListTicketsMock cria um mock com loja válida para a empresa informada.
func buildListTicketsMock(empresaID, lojaID, usuarioID uuid.UUID) *mockTicketQuerier {
	return &mockTicketQuerier{
		empresaID: empresaID,
		lojaID:    lojaID,
		usuarioID: usuarioID,
		loja: &querier.Loja{
			ID:        lojaID,
			EmpresaID: empresaID,
			Nome:      "Test Loja",
			Codigo:    "TEST001",
			Ativo:     true,
		},
		hasPermissao: true,
	}
}

func makeListTicketsClaims(empresaID, usuarioID uuid.UUID) *auth.Claims {
	return &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar", "loja.gerenciar"},
	}
}

func makeTicketsPage(lojaID uuid.UUID, count int) []querier.Ticket {
	tickets := make([]querier.Ticket, count)
	for i := range tickets {
		tickets[i] = querier.Ticket{
			ID:             uuid.New(),
			LojaID:         lojaID,
			NumeroSenha:    fmt.Sprintf("A%03d", i+1),
			DataReferencia: pgtype.Date{Time: time.Now(), Valid: true},
			Status:         "ABERTO",
			CriadoEm:       time.Now(),
			AtualizadoEm:   time.Now(),
		}
	}
	return tickets
}

func TestListTickets_FirstPage_TotalReflectsAllTickets(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := buildListTicketsMock(empresaID, lojaID, usuarioID)
	mockQ.tickets = makeTicketsPage(lojaID, 120)
	mockQ.ticketsTotal = 120

	h := NewHandler(mockQ, nil, nil)
	claims := makeListTicketsClaims(empresaID, usuarioID)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/tickets?limit=50&offset=0", nil, "", claims)
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.ListTickets(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp ListTicketsResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if len(resp.Tickets) != 50 {
		t.Errorf("Expected 50 tickets on first page, got %d", len(resp.Tickets))
	}
	if resp.Total != 120 {
		t.Errorf("Expected total 120 (all tickets, not page size), got %d", resp.Total)
	}
	if resp.Limit != 50 {
		t.Errorf("Expected limit 50, got %d", resp.Limit)
	}
	if resp.Offset != 0 {
		t.Errorf("Expected offset 0, got %d", resp.Offset)
	}
}

func TestListTickets_SecondPage_KeepsTotal(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := buildListTicketsMock(empresaID, lojaID, usuarioID)
	mockQ.tickets = makeTicketsPage(lojaID, 120)
	mockQ.ticketsTotal = 120

	h := NewHandler(mockQ, nil, nil)
	claims := makeListTicketsClaims(empresaID, usuarioID)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/tickets?limit=50&offset=50", nil, "", claims)
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.ListTickets(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp ListTicketsResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if len(resp.Tickets) != 50 {
		t.Errorf("Expected 50 tickets on second page, got %d", len(resp.Tickets))
	}
	if resp.Total != 120 {
		t.Errorf("Expected total 120 on second page, got %d", resp.Total)
	}
	if resp.Offset != 50 {
		t.Errorf("Expected offset 50, got %d", resp.Offset)
	}
}

func TestListTickets_EmptyListing(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := buildListTicketsMock(empresaID, lojaID, usuarioID)

	h := NewHandler(mockQ, nil, nil)
	claims := makeListTicketsClaims(empresaID, usuarioID)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/tickets", nil, "", claims)
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.ListTickets(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp ListTicketsResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.Tickets == nil {
		t.Error("Expected tickets to be an empty array, got null")
	}
	if len(resp.Tickets) != 0 {
		t.Errorf("Expected 0 tickets, got %d", len(resp.Tickets))
	}
	if resp.Total != 0 {
		t.Errorf("Expected total 0, got %d", resp.Total)
	}
}

func TestListTickets_PracasCountPerTicket(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	tickets := makeTicketsPage(lojaID, 2)
	now := time.Now()

	mockQ := buildListTicketsMock(empresaID, lojaID, usuarioID)
	mockQ.tickets = tickets
	mockQ.ticketsTotal = 2
	mockQ.ticketPracasByTicketIDs = []querier.ListTicketPracasByTicketIDsRow{
		{
			ID:           uuid.New(),
			TicketID:     tickets[0].ID,
			PracaID:      uuid.New(),
			Status:       "PENDENTE",
			CriadoEm:     now,
			AtualizadoEm: now,
			PracaNome:    "Bebidas",
		},
		{
			ID:           uuid.New(),
			TicketID:     tickets[0].ID,
			PracaID:      uuid.New(),
			Status:       "PENDENTE",
			CriadoEm:     now,
			AtualizadoEm: now,
			PracaNome:    "Padaria",
		},
		{
			ID:           uuid.New(),
			TicketID:     tickets[1].ID,
			PracaID:      uuid.New(),
			Status:       "PENDENTE",
			CriadoEm:     now,
			AtualizadoEm: now,
			PracaNome:    "Açougue",
		},
	}

	h := NewHandler(mockQ, nil, nil)
	claims := makeListTicketsClaims(empresaID, usuarioID)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/tickets", nil, "", claims)
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.ListTickets(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp ListTicketsResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if len(resp.Tickets) != 2 {
		t.Fatalf("Expected 2 tickets, got %d", len(resp.Tickets))
	}
	if len(resp.Tickets[0].Pracas) != 2 {
		t.Errorf("Expected 2 pracas for first ticket, got %d", len(resp.Tickets[0].Pracas))
	}
	if len(resp.Tickets[1].Pracas) != 1 {
		t.Errorf("Expected 1 praca for second ticket, got %d", len(resp.Tickets[1].Pracas))
	}
	if resp.Tickets[0].Pracas[0].PracaNome != "Bebidas" {
		t.Errorf("Expected first praca name Bebidas, got %q", resp.Tickets[0].Pracas[0].PracaNome)
	}
	if resp.Tickets[1].Pracas[0].PracaNome != "Açougue" {
		t.Errorf("Expected second ticket praca name Açougue, got %q", resp.Tickets[1].Pracas[0].PracaNome)
	}
}

func TestListTickets_FromOtherEmpresa_Returns404(t *testing.T) {
	empresaID := uuid.New()
	otherEmpresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()

	mockQ := buildListTicketsMock(empresaID, lojaID, usuarioID)
	mockQ.loja.EmpresaID = otherEmpresaID
	mockQ.tickets = makeTicketsPage(lojaID, 1)
	mockQ.ticketsTotal = 1

	h := NewHandler(mockQ, nil, nil)
	claims := makeListTicketsClaims(empresaID, usuarioID)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/tickets", nil, "", claims)
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.ListTickets(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404 for loja from another empresa, got %d", w.Code)
	}
}

func TestListTickets_WithoutClaims_Returns401(t *testing.T) {
	lojaID := uuid.New()

	mockQ := &mockTicketQuerier{}
	h := NewHandler(mockQ, nil, nil)

	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/tickets", nil, "")
	req = setTicketURLParam(req, "loja_id", lojaID.String())
	h.ListTickets(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 without claims, got %d", w.Code)
	}
}
