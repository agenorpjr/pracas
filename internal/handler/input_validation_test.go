package handler

import (
	"net/http"
	"strings"
	"testing"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestValidateLojaInput(t *testing.T) {
	tests := []struct {
		name    string
		nome    string
		codigo  string
		wantMsg string
	}{
		{name: "valido", nome: "Loja Centro", codigo: "CENTRO", wantMsg: ""},
		{name: "nome vazio", nome: "", codigo: "CENTRO", wantMsg: "Nome and codigo are required"},
		{name: "codigo vazio", nome: "Loja", codigo: "", wantMsg: "Nome and codigo are required"},
		{
			name:    "nome no limite",
			nome:    strings.Repeat("a", maxLojaNomeLen),
			codigo:  "CENTRO",
			wantMsg: "",
		},
		{
			name:    "nome acima do limite",
			nome:    strings.Repeat("a", maxLojaNomeLen+1),
			codigo:  "CENTRO",
			wantMsg: "Nome must be at most 255 characters",
		},
		{
			name:    "codigo no limite",
			nome:    "Loja",
			codigo:  strings.Repeat("c", maxLojaCodigoLen),
			wantMsg: "",
		},
		{
			name:    "codigo acima do limite",
			nome:    "Loja",
			codigo:  strings.Repeat("c", maxLojaCodigoLen+1),
			wantMsg: "Codigo must be at most 50 characters",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validateLojaInput(tt.nome, tt.codigo); got != tt.wantMsg {
				t.Errorf("validateLojaInput() = %q, want %q", got, tt.wantMsg)
			}
		})
	}
}

func TestGetTicketHistoryByPraca_DateRangeValidation(t *testing.T) {
	empresaID := uuid.New()
	lojaID := uuid.New()
	usuarioID := uuid.New()
	pracaID := uuid.New()

	newMock := func() *mockTicketQuerier {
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
			praca: &querier.Praca{
				ID:     pracaID,
				LojaID: lojaID,
				Nome:   "Bebidas",
				Cor:    pgtype.Text{String: "#4a90d9", Valid: true},
				Ativa:  true,
			},
		}
	}

	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.gerenciar"},
	}

	tests := []struct {
		name       string
		query      string
		wantStatus int
	}{
		{
			name:       "intervalo valido",
			query:      "?start_date=2026-01-01&end_date=2026-01-31",
			wantStatus: http.StatusOK,
		},
		{
			name:       "mesmo dia",
			query:      "?start_date=2026-01-15&end_date=2026-01-15",
			wantStatus: http.StatusOK,
		},
		{
			name:       "start depois de end",
			query:      "?start_date=2026-02-01&end_date=2026-01-01",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "start malformado",
			query:      "?start_date=01-02-2026&end_date=2026-01-31",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "end malformado",
			query:      "?start_date=2026-01-01&end_date=31/01/2026",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(newMock(), nil, nil)
			w, req := makeTicketRequest(t, http.MethodGet,
				"/api/v1/lojas/"+lojaID.String()+"/pracas/"+pracaID.String()+"/historico"+tt.query,
				nil, "", claims)
			req = setTicketURLParam(req, "loja_id", lojaID.String())
			req = setTicketURLParam(req, "praca_id", pracaID.String())

			h.GetTicketHistoryByPraca(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("Expected status %d, got %d: %s", tt.wantStatus, w.Code, w.Body.String())
			}
		})
	}
}
