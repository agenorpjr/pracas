package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func ticketReadFixture() (*mockTicketQuerier, *auth.JWTManager, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) {
	companyID, lojaID, userID, ticketID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	q := &mockTicketQuerier{
		empresaID:    companyID,
		lojaID:       lojaID,
		usuarioID:    userID,
		hasPermissao: true,
		loja:         &querier.Loja{ID: lojaID, EmpresaID: companyID, Nome: "Loja", Codigo: "L1", Ativo: true},
		ticket:       &querier.Ticket{ID: ticketID, LojaID: lojaID, NumeroSenha: "A001", Status: "ABERTO", DataReferencia: pgtype.Date{Time: time.Now(), Valid: true}},
		ticketsTotal: 1,
	}
	q.tickets = []querier.Ticket{*q.ticket}
	return q, auth.NewJWTManager("ticket-read-test-secret", 15*time.Minute, 7*24*time.Hour), companyID, lojaID, userID, ticketID
}

func ticketReadRouter(q *mockTicketQuerier, jwt *auth.JWTManager) chi.Router {
	h := NewHandler(q, jwt, nil)
	r := chi.NewRouter()
	r.Use(auth.AuthMiddleware(jwt))
	r.Get("/api/v1/lojas/{loja_id}/tickets", h.ListTickets)
	r.Get("/api/v1/tickets/{ticket_id}", h.GetTicket)
	return r
}

func ticketReadRequest(t *testing.T, router http.Handler, jwt *auth.JWTManager, userID, companyID uuid.UUID, permissions []string, path string) *httptest.ResponseRecorder {
	t.Helper()
	token, err := jwt.Generate(userID, companyID, nil, []string{"ADMIN"}, permissions)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestTicketListHTTPUsesCurrentScopedGrant(t *testing.T) {
	q, jwt, companyID, lojaID, userID, _ := ticketReadFixture()
	q.hasPermissao = false
	q.permissionRows = []querier.GetUsuarioPapeisWithPermissoesRow{{PapelID: uuid.New(), PapelNome: "LOJA_GESTOR", PermissaoChave: "ticket.gerenciar", LojaID: pgtype.UUID{Bytes: lojaID, Valid: true}}}
	w := ticketReadRequest(t, ticketReadRouter(q, jwt), jwt, userID, companyID, nil, "/api/v1/lojas/"+lojaID.String()+"/tickets")
	if w.Code != http.StatusOK {
		t.Fatalf("grant present in DB but absent from JWT should pass scoped check: got %d: %s", w.Code, w.Body.String())
	}
}

func TestTicketDetailHTTPUsesCurrentScopedGrant(t *testing.T) {
	q, jwt, companyID, lojaID, userID, ticketID := ticketReadFixture()
	q.hasPermissao = false
	q.permissionRows = []querier.GetUsuarioPapeisWithPermissoesRow{{PapelID: uuid.New(), PapelNome: "LOJA_GESTOR", PermissaoChave: "ticket.gerenciar", LojaID: pgtype.UUID{Bytes: lojaID, Valid: true}}}
	w := ticketReadRequest(t, ticketReadRouter(q, jwt), jwt, userID, companyID, nil, "/api/v1/tickets/"+ticketID.String())
	if w.Code != http.StatusOK {
		t.Fatalf("current scoped grant should allow detail even when JWT is stale: got %d: %s", w.Code, w.Body.String())
	}
}

func TestTicketDetailWithoutGrantDoesNotRevealTicketExistence(t *testing.T) {
	q, jwt, companyID, _, userID, _ := ticketReadFixture()
	q.hasPermissao = false
	w := ticketReadRequest(t, ticketReadRouter(q, jwt), jwt, userID, companyID, nil, "/api/v1/tickets/"+uuid.NewString())
	if w.Code != http.StatusForbidden {
		t.Fatalf("without a DB grant, expected 403 before resolving ID; got %d", w.Code)
	}
}

func TestTicketReadHTTPAuthorizationAndIntegrity(t *testing.T) {
	tests := []struct {
		name           string
		path           func(uuid.UUID, uuid.UUID) string
		configure      func(*mockTicketQuerier, uuid.UUID)
		jwtPermissions []string
		want           int
	}{
		{name: "revoked grant overrides stale JWT", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, jwtPermissions: []string{"ticket.gerenciar"}, want: http.StatusForbidden},
		{name: "ticket.operar alone is not administrative read", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			q.permissionRows = []querier.GetUsuarioPapeisWithPermissoesRow{{PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "ticket.operar"}}
		}, want: http.StatusForbidden},
		{name: "ADMIN name without ticket management grant is denied", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			q.permissionRows = []querier.GetUsuarioPapeisWithPermissoesRow{{PapelID: uuid.New(), PapelNome: "ADMIN"}}
		}, want: http.StatusForbidden},
		{name: "inactive user is denied", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			user := querier.Usuario{ID: q.usuarioID, EmpresaID: q.empresaID, Ativo: false}
			q.usuarioOverride = &user
		}, want: http.StatusForbidden},
		{name: "grant only for another store is hidden", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			q.permissionRows = []querier.GetUsuarioPapeisWithPermissoesRow{{PapelID: uuid.New(), PermissaoChave: "ticket.gerenciar", LojaID: pgtype.UUID{Bytes: uuid.New(), Valid: true}}}
		}, want: http.StatusNotFound},
		{name: "usuario loja restriction is enforced", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			user := querier.Usuario{ID: q.usuarioID, EmpresaID: q.empresaID, Ativo: true, LojaID: pgtype.UUID{Bytes: uuid.New(), Valid: true}}
			q.usuarioOverride = &user
		}, want: http.StatusNotFound},
		{name: "cross company is hidden", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			store := *q.loja
			store.EmpresaID = uuid.New()
			q.loja = &store
		}, want: http.StatusNotFound},
		{name: "detail from another company is hidden", path: func(loja, ticket uuid.UUID) string { return "/api/v1/tickets/" + ticket.String() }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			store := *q.loja
			store.EmpresaID = uuid.New()
			q.loja = &store
		}, want: http.StatusNotFound},
		{name: "authorization query failure is server error", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, configure: func(q *mockTicketQuerier, _ uuid.UUID) { q.permissionErr = pgx.ErrTxClosed }, want: http.StatusInternalServerError},
		{name: "store query failure is server error", path: func(loja, ticket uuid.UUID) string { return "/api/v1/lojas/" + loja.String() + "/tickets" }, configure: func(q *mockTicketQuerier, _ uuid.UUID) { q.lojaErr = pgx.ErrTxClosed }, want: http.StatusInternalServerError},
		{name: "detail plaza assembly failure is server error", path: func(loja, ticket uuid.UUID) string { return "/api/v1/tickets/" + ticket.String() }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			pracaID := uuid.New()
			q.ticketPracas = []querier.TicketPraca{{ID: uuid.New(), TicketID: q.ticket.ID, PracaID: pracaID, Status: "PENDENTE"}}
			q.ticketPracasReadErr = pgx.ErrTxClosed
		}, want: http.StatusInternalServerError},
		{name: "detail plaza hydration failure is server error", path: func(loja, ticket uuid.UUID) string { return "/api/v1/tickets/" + ticket.String() }, configure: func(q *mockTicketQuerier, _ uuid.UUID) {
			q.ticketPracas = []querier.TicketPraca{{ID: uuid.New(), TicketID: q.ticket.ID, PracaID: uuid.New(), Status: "PENDENTE"}}
			q.ticketPracaReadErr = pgx.ErrTxClosed
		}, want: http.StatusInternalServerError},
		{name: "detail query failure is server error", path: func(loja, ticket uuid.UUID) string { return "/api/v1/tickets/" + ticket.String() }, configure: func(q *mockTicketQuerier, _ uuid.UUID) { q.ticketReadErr = pgx.ErrTxClosed }, want: http.StatusInternalServerError},
		{name: "missing detail is not found", path: func(loja, ticket uuid.UUID) string { return "/api/v1/tickets/" + ticket.String() }, configure: func(q *mockTicketQuerier, _ uuid.UUID) { q.ticketReadErr = pgx.ErrNoRows }, want: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, jwt, companyID, lojaID, userID, ticketID := ticketReadFixture()
			q.hasPermissao = tt.name != "revoked grant overrides stale JWT" && tt.name != "ticket.operar alone is not administrative read"
			if tt.configure != nil {
				tt.configure(q, lojaID)
			}
			w := ticketReadRequest(t, ticketReadRouter(q, jwt), jwt, userID, companyID, tt.jwtPermissions, tt.path(lojaID, ticketID))
			if w.Code != tt.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tt.want, w.Body.String())
			}
		})
	}
}

func TestTicketReadHTTPAuthenticationAndUUIDValidation(t *testing.T) {
	q, jwt, companyID, lojaID, userID, _ := ticketReadFixture()
	router := ticketReadRouter(q, jwt)
	unauthenticated := httptest.NewRecorder()
	router.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/v1/lojas/"+lojaID.String()+"/tickets", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("without session: got %d", unauthenticated.Code)
	}
	badUUID := ticketReadRequest(t, router, jwt, userID, companyID, nil, "/api/v1/lojas/not-a-uuid/tickets")
	if badUUID.Code != http.StatusBadRequest {
		t.Fatalf("invalid UUID: got %d", badUUID.Code)
	}
	invalidToken := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+uuid.NewString(), nil)
	req.Header.Set("Authorization", "Bearer invalid")
	router.ServeHTTP(invalidToken, req)
	if invalidToken.Code != http.StatusUnauthorized || !strings.Contains(invalidToken.Body.String(), "Invalid token") {
		t.Fatalf("invalid session: got %d", invalidToken.Code)
	}
}
