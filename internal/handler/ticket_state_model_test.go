package handler

import (
	"net/http"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
)

// TestTicketPronto_TransitionsPendenteToChamado documenta o modelo de estados
// (5.25): a ação "pronto" grava CHAMADO e preenche pronto_em/chamado_em. O
// status PRONTO existe no CHECK por compatibilidade, mas nunca é persistido.
func TestTicketPronto_TransitionsPendenteToChamado(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	ticketID := uuid.New()
	pracaID := uuid.New()

	ticket := &querier.Ticket{ID: ticketID, LojaID: lojaID, NumeroSenha: "A001", Status: "ABERTO"}
	praca := &querier.Praca{ID: pracaID, LojaID: lojaID, Nome: "Praça Central", Ativa: true}
	ticketPracas := []querier.TicketPraca{{
		ID:           uuid.New(),
		TicketID:     ticketID,
		PracaID:      pracaID,
		Status:       "PENDENTE",
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}}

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
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.operar"},
	}

	fakeTx := &fakeTxQuerier{
		ticket:       ticket,
		loja:         mockQ.loja,
		praca:        praca,
		ticketPracas: ticketPracas,
	}
	h := NewHandler(mockQ, jwtManager, nil)
	attachFakeTx(h, fakeTx, nil)

	w, req := makeTicketRequest(t, http.MethodPost,
		"/api/v1/tickets/"+ticketID.String()+"/pracas/"+pracaID.String()+"/pronto", nil, token, claims)
	req = setTicketURLParam(req, "ticket_id", ticketID.String())
	req = setTicketURLParam(req, "praca_id", pracaID.String())
	h.TicketPronto(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
	if fakeTx.prontoCalls != 1 {
		t.Fatalf("Expected 1 pronto transition, got %d", fakeTx.prontoCalls)
	}

	updated := fakeTx.ticketPracas[0]
	if updated.Status != "CHAMADO" {
		t.Errorf("Expected status CHAMADO after pronto, got %q", updated.Status)
	}
	if updated.Status == "PRONTO" {
		t.Error("PRONTO nunca deve ser persistido (5.25)")
	}
	if !updated.ProntoEm.Valid || !updated.ChamadoEm.Valid {
		t.Error("Expected pronto_em and chamado_em to be set")
	}
}
