package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func ticketLookupRouter(q *mockTicketQuerier, jwt *auth.JWTManager) chi.Router {
	h := NewHandler(q, jwt, nil)
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(auth.AuthMiddleware(jwt))
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePracaAccess(h.AuthSvc()))
			r.Get("/api/v1/lojas/{loja_id}/pracas/{praca_id}/operacao", h.GetPracaOperacaoContext)
			r.Get("/api/v1/lojas/{loja_id}/pracas/{praca_id}/tickets/{numero_senha}", h.LookupOpenTicketForPraca)
		})
	})
	return r
}

func TestGetPracaOperacaoContextUsesAuthorizedStoreAndPlaza(t *testing.T) {
	companyID, lojaID, pracaID, usuarioID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	q := &mockTicketQuerier{
		empresaID: companyID, lojaID: lojaID, usuarioID: usuarioID, hasPermissao: true,
		loja:  &querier.Loja{ID: lojaID, EmpresaID: companyID, Nome: "Centro", Codigo: "CTR", Ativo: true},
		praca: &querier.Praca{ID: pracaID, LojaID: lojaID, Nome: "Bebidas", Ativa: true},
	}
	jwt := auth.NewJWTManager("ticket-lookup-test-secret", 15*time.Minute, 7*24*time.Hour)
	token, err := jwt.GenerateAccessToken(usuarioID, companyID, nil, []string{"ADMIN"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		ticketLookupRouter(q, jwt).ServeHTTP(response, req)
		return response
	}
	response := request("/api/v1/lojas/" + lojaID.String() + "/pracas/" + pracaID.String() + "/operacao")
	if response.Code != http.StatusOK {
		t.Fatalf("got %d: %s", response.Code, response.Body.String())
	}
	var context PracaOperacaoContextResponse
	if err := json.NewDecoder(response.Body).Decode(&context); err != nil {
		t.Fatal(err)
	}
	if context.Loja.ID != lojaID || context.Loja.Codigo != "CTR" || context.Praca.ID != pracaID || context.Praca.Nome != "Bebidas" {
		t.Fatalf("unexpected authorized context: %+v", context)
	}
	response = request("/api/v1/lojas/" + uuid.NewString() + "/pracas/" + pracaID.String() + "/operacao")
	if response.Code != http.StatusNotFound {
		t.Fatalf("mismatched store should be hidden; got %d: %s", response.Code, response.Body.String())
	}
}

func TestLookupOpenTicketForPracaUsesAuthorizedScopeAndToday(t *testing.T) {
	companyID, lojaID, pracaID, usuarioID, ticketID, ticketPracaID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	q := &mockTicketQuerier{
		empresaID: companyID, lojaID: lojaID, usuarioID: usuarioID, hasPermissao: true,
		loja:  &querier.Loja{ID: lojaID, EmpresaID: companyID, Ativo: true},
		praca: &querier.Praca{ID: pracaID, LojaID: lojaID, Nome: "Bebidas", Ativa: true},
		lookupResult: &querier.GetOpenTicketForPracaByNumeroRow{
			ID: ticketID, LojaID: lojaID, NumeroSenha: "A001", TicketStatus: "ABERTO",
			TicketPracaID: ticketPracaID, PracaID: pracaID, PracaStatus: "PENDENTE", PracaNome: "Bebidas",
		},
	}
	jwt := auth.NewJWTManager("ticket-lookup-test-secret", 15*time.Minute, 7*24*time.Hour)
	token, err := jwt.GenerateAccessToken(usuarioID, companyID, nil, []string{"ADMIN"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	router := ticketLookupRouter(q, jwt)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/pracas/"+pracaID.String()+"/tickets/a001", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)

	if response.Code != http.StatusOK {
		t.Fatalf("got %d: %s", response.Code, response.Body.String())
	}
	if q.lookupParams.NumeroSenha != "A001" || q.lookupParams.LojaID != lojaID || q.lookupParams.PracaID != pracaID {
		t.Fatalf("lookup used wrong scope or normalized number: %+v", q.lookupParams)
	}
	wantDate := time.Now().UTC().Truncate(24 * time.Hour)
	if !q.lookupParams.DataReferencia.Time.Equal(wantDate) || !q.lookupParams.DataReferencia.Valid {
		t.Fatalf("lookup did not use today's UTC reference date: %+v", q.lookupParams.DataReferencia)
	}
}

func TestLookupOpenTicketForPracaErrors(t *testing.T) {
	companyID, lojaID, pracaID, usuarioID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name      string
		path      string
		lookupErr error
		result    *querier.GetOpenTicketForPracaByNumeroRow
		want      int
	}{
		{name: "invalid number", path: "not-a-ticket", want: http.StatusBadRequest},
		{name: "ticket not assigned to plaza", path: "A001", want: http.StatusNotFound},
		{name: "database error", path: "A001", lookupErr: pgx.ErrTxClosed, want: http.StatusInternalServerError},
		{name: "wrong store result hidden", path: "A001", result: &querier.GetOpenTicketForPracaByNumeroRow{LojaID: uuid.New(), PracaID: pracaID}, want: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := &mockTicketQuerier{
				empresaID: companyID, lojaID: lojaID, usuarioID: usuarioID, hasPermissao: true,
				loja:      &querier.Loja{ID: lojaID, EmpresaID: companyID, Ativo: true},
				praca:     &querier.Praca{ID: pracaID, LojaID: lojaID, Nome: "Bebidas", Ativa: true},
				lookupErr: tt.lookupErr, lookupResult: tt.result,
			}
			jwt := auth.NewJWTManager("ticket-lookup-test-secret", 15*time.Minute, 7*24*time.Hour)
			token, err := jwt.GenerateAccessToken(usuarioID, companyID, nil, []string{"ADMIN"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			router := ticketLookupRouter(q, jwt)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/pracas/"+pracaID.String()+"/tickets/"+tt.path, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != tt.want {
				t.Fatalf("got %d, want %d: %s", response.Code, tt.want, response.Body.String())
			}
		})
	}
}

func TestLookupOpenTicketForPracaRequiresSession(t *testing.T) {
	q := &mockTicketQuerier{
		empresaID: uuid.New(), lojaID: uuid.New(), usuarioID: uuid.New(),
		loja:  &querier.Loja{Ativo: true},
		praca: &querier.Praca{Ativa: true},
	}
	jwt := auth.NewJWTManager("ticket-lookup-test-secret", 15*time.Minute, 7*24*time.Hour)
	router := ticketLookupRouter(q, jwt)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/lojas/"+uuid.NewString()+"/pracas/"+uuid.NewString()+"/tickets/A001", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", response.Code)
	}
}
