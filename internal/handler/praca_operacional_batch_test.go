package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// countingPracaQuerier conta as chamadas usadas na avaliação de acesso para
// provar que ListMinhasPracasOperacionais não faz N+1 (5.8).
type countingPracaQuerier struct {
	*mockPracaQuerier

	empresaID uuid.UUID
	lojas     map[uuid.UUID]querier.Loja
	pracas    []querier.Praca

	getUsuarioCalls   int
	getPapeisCalls    int
	getLojaCalls      int
	getEmpresaCalls   int
	checkVinculoCalls int
}

func (m *countingPracaQuerier) GetUsuario(_ context.Context, id uuid.UUID) (querier.Usuario, error) {
	m.getUsuarioCalls++
	return querier.Usuario{
		ID:        id,
		EmpresaID: m.empresaID,
		LojaID:    pgtype.UUID{Valid: false},
		Nome:      "Admin",
		Email:     "admin@example.com",
		Ativo:     true,
	}, nil
}

func (m *countingPracaQuerier) GetUsuarioPapeisWithPermissoes(_ context.Context, _ uuid.UUID) ([]querier.GetUsuarioPapeisWithPermissoesRow, error) {
	m.getPapeisCalls++
	return []querier.GetUsuarioPapeisWithPermissoesRow{
		{PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "ticket.operar"},
	}, nil
}

func (m *countingPracaQuerier) GetLoja(_ context.Context, id uuid.UUID) (querier.Loja, error) {
	m.getLojaCalls++
	return m.lojas[id], nil
}

func (m *countingPracaQuerier) GetEmpresa(_ context.Context, id uuid.UUID) (querier.GetEmpresaRow, error) {
	m.getEmpresaCalls++
	return querier.GetEmpresaRow{
		ID:           id,
		Nome:         "Empresa",
		Cnpj:         "11222333000181",
		Ativo:        true,
		CriadoEm:     time.Now(),
		AtualizadoEm: time.Now(),
	}, nil
}

func (m *countingPracaQuerier) CheckUsuarioPraca(_ context.Context, _ querier.CheckUsuarioPracaParams) (bool, error) {
	m.checkVinculoCalls++
	return true, nil
}

func (m *countingPracaQuerier) ListPracasByUsuario(_ context.Context, _ uuid.UUID) ([]querier.Praca, error) {
	return m.pracas, nil
}

func TestListMinhasPracasOperacionais_NoNPlusOne(t *testing.T) {
	empresaID := uuid.New()
	lojaA := uuid.New()
	lojaB := uuid.New()
	usuarioID := uuid.New()

	lojas := map[uuid.UUID]querier.Loja{
		lojaA: {ID: lojaA, EmpresaID: empresaID, Nome: "Loja A", Codigo: "A", Ativo: true},
		lojaB: {ID: lojaB, EmpresaID: empresaID, Nome: "Loja B", Codigo: "B", Ativo: true},
	}

	pracas := make([]querier.Praca, 0, 5)
	for i := 0; i < 5; i++ {
		lojaID := lojaA
		if i >= 3 {
			lojaID = lojaB
		}
		pracas = append(pracas, querier.Praca{
			ID:            uuid.New(),
			LojaID:        lojaID,
			Nome:          "Praça",
			Cor:           pgtype.Text{String: "#4a90d9", Valid: true},
			OrdemExibicao: int32(i),
			Ativa:         true,
		})
	}

	q := &countingPracaQuerier{
		mockPracaQuerier: &mockPracaQuerier{},
		empresaID:        empresaID,
		lojas:            lojas,
		pracas:           pracas,
	}
	h := NewHandler(q, nil, nil)

	claims := &auth.Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		Papeis:     []string{"ADMIN"},
		Permissoes: []string{"ticket.operar"},
	}
	w, req := makeTicketRequest(t, http.MethodGet, "/api/v1/me/pracas-operacionais", nil, "", claims)
	h.ListMinhasPracasOperacionais(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response []PracaOperacionalDisponivelResponse
	if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	if len(response) != len(pracas) {
		t.Fatalf("Expected %d plazas, got %d", len(pracas), len(response))
	}

	// Uma carga de usuário/permissões e uma por loja distinta — independente do
	// número de praças.
	if q.getUsuarioCalls != 1 {
		t.Errorf("Expected 1 GetUsuario call, got %d", q.getUsuarioCalls)
	}
	if q.getPapeisCalls != 1 {
		t.Errorf("Expected 1 GetUsuarioPapeisWithPermissoes call, got %d", q.getPapeisCalls)
	}
	if q.getLojaCalls != 2 {
		t.Errorf("Expected 2 GetLoja calls (one per distinct store), got %d", q.getLojaCalls)
	}
	if q.getEmpresaCalls != 1 {
		t.Errorf("Expected 1 GetEmpresa call (cached by empresa), got %d", q.getEmpresaCalls)
	}
	if q.checkVinculoCalls != 0 {
		t.Errorf("Expected no per-plaza vinculo query, got %d", q.checkVinculoCalls)
	}
}
