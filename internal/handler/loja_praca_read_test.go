package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

func TestLojaAndPracaListReadAuthorization(t *testing.T) {
	type scenario struct {
		name           string
		pathID         string
		claimsPerms    []string
		rows           []querier.GetUsuarioPapeisWithPermissoesRow
		rowsSet        bool
		userLojaID     uuid.UUID
		storeEmpresaID uuid.UUID
		storeFound     bool
		storeActive    bool
		permissionErr  error
		wantStatus     int
	}

	empresaID := uuid.New()
	lojaID := uuid.New()
	outraLojaID := uuid.New()
	usuarioID := uuid.New()
	pracaGrant := func(scope pgtype.UUID) querier.GetUsuarioPapeisWithPermissoesRow {
		return querier.GetUsuarioPapeisWithPermissoesRow{
			PapelID:        uuid.New(),
			PapelNome:      "OPERADOR",
			LojaID:         scope,
			PermissaoChave: "praca.gerenciar",
		}
	}
	globalGrant := pracaGrant(pgtype.UUID{})
	targetGrant := pracaGrant(pgtype.UUID{Bytes: lojaID, Valid: true})
	otherGrant := pracaGrant(pgtype.UUID{Bytes: outraLojaID, Valid: true})
	ticketManagerGrant := querier.GetUsuarioPapeisWithPermissoesRow{
		PapelID: uuid.New(), PapelNome: "GESTOR", LojaID: pgtype.UUID{Bytes: lojaID, Valid: true},
		PermissaoChave: "ticket.gerenciar",
	}

	scenarios := []scenario{
		{
			name:   "concessao global",
			pathID: lojaID.String(), claimsPerms: []string{"praca.gerenciar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{globalGrant}, rowsSet: true,
			storeFound: true, storeEmpresaID: empresaID, storeActive: true, wantStatus: http.StatusOK,
		},
		{
			name:   "concessao para a loja",
			pathID: lojaID.String(), claimsPerms: []string{"praca.gerenciar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{targetGrant}, rowsSet: true,
			storeFound: true, storeEmpresaID: empresaID, storeActive: true, wantStatus: http.StatusOK,
		},
		{
			name:   "concessao apenas para outra loja",
			pathID: lojaID.String(), claimsPerms: []string{"praca.gerenciar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{otherGrant}, rowsSet: true,
			storeFound: true, storeEmpresaID: empresaID, storeActive: true, wantStatus: http.StatusNotFound,
		},
		{
			name:   "restricao usuarios loja_id para outra loja",
			pathID: lojaID.String(), claimsPerms: []string{"praca.gerenciar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{globalGrant}, rowsSet: true,
			userLojaID: outraLojaID, storeFound: true, storeEmpresaID: empresaID, storeActive: true,
			wantStatus: http.StatusNotFound,
		},
		{
			name:   "loja de outra empresa",
			pathID: lojaID.String(), claimsPerms: []string{"praca.gerenciar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{globalGrant}, rowsSet: true,
			storeFound: true, storeEmpresaID: uuid.New(), storeActive: true, wantStatus: http.StatusNotFound,
		},
		{
			name:   "sem praca gerenciar apesar de ticket operar",
			pathID: lojaID.String(), claimsPerms: []string{"ticket.operar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{{
				PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "ticket.operar",
			}}, rowsSet: true,
			storeFound: true, storeEmpresaID: empresaID, storeActive: true, wantStatus: http.StatusForbidden,
		},
		{
			name:   "JWT com praca gerenciar mas concessao removida do banco",
			pathID: lojaID.String(), claimsPerms: []string{"praca.gerenciar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{{
				PapelID: uuid.New(), PapelNome: "ADMIN", PermissaoChave: "ticket.operar",
			}}, rowsSet: true,
			storeFound: true, storeEmpresaID: empresaID, storeActive: true, wantStatus: http.StatusForbidden,
		},
		{
			name:   "JWT sem praca gerenciar apesar da concessao no banco",
			pathID: lojaID.String(), claimsPerms: []string{"ticket.operar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{globalGrant}, rowsSet: true,
			storeFound: true, storeEmpresaID: empresaID, storeActive: true, wantStatus: http.StatusForbidden,
		},
		{
			name:   "contexto autorizado por ticket gerenciar scoped",
			pathID: lojaID.String(), claimsPerms: []string{"ticket.gerenciar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{ticketManagerGrant}, rowsSet: true,
			storeFound: true, storeEmpresaID: empresaID, storeActive: true, wantStatus: http.StatusForbidden,
		},
		{
			name:   "loja inexistente",
			pathID: lojaID.String(), claimsPerms: []string{"praca.gerenciar"},
			rows: []querier.GetUsuarioPapeisWithPermissoesRow{globalGrant}, rowsSet: true,
			wantStatus: http.StatusNotFound,
		},
		{
			name:   "uuid invalido",
			pathID: "invalido", claimsPerms: []string{"praca.gerenciar"}, wantStatus: http.StatusBadRequest,
		},
		{
			name:   "falha consultando concessoes",
			pathID: lojaID.String(), claimsPerms: []string{"praca.gerenciar"},
			permissionErr: errors.New("permission query failed"), wantStatus: http.StatusInternalServerError,
		},
	}

	for _, endpoint := range []struct {
		name string
		path string
	}{
		{name: "detalhe", path: "/api/v1/lojas/"},
		{name: "listagem de pracas", path: "/api/v1/lojas/"},
	} {
		for _, tc := range scenarios {
			t.Run(endpoint.name+"/"+tc.name, func(t *testing.T) {
				mock := &mockPracaQuerier{
					empresaID:         empresaID,
					usuarioID:         usuarioID,
					permissionRows:    tc.rows,
					permissionRowsSet: tc.rowsSet,
					permissionErr:     tc.permissionErr,
				}
				if tc.storeFound {
					mock.lojaID = lojaID
					mock.loja = &querier.Loja{
						ID: lojaID, EmpresaID: tc.storeEmpresaID, Nome: "Loja real", Codigo: "L-01",
						Ativo: tc.storeActive, CriadoEm: time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC),
						AtualizadoEm: time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC),
					}
				}
				if tc.userLojaID != uuid.Nil {
					mock.usuario = &querier.Usuario{
						ID: usuarioID, EmpresaID: empresaID,
						LojaID: pgtype.UUID{Bytes: tc.userLojaID, Valid: true}, Ativo: true,
					}
				}

				manager := auth.NewJWTManager("read-route-test-secret", 15*time.Minute, 7*24*time.Hour)
				token, err := manager.GenerateAccessToken(usuarioID, empresaID, nil, nil, tc.claimsPerms)
				require.NoError(t, err)
				h := NewHandler(mock, manager, nil)
				router := chi.NewRouter()
				router.Group(func(r chi.Router) {
					r.Use(auth.AuthMiddleware(manager))
					if endpoint.name == "detalhe" {
						r.Get("/api/v1/lojas/{loja_id}", h.GetLoja)
					} else {
						r.Group(func(r chi.Router) {
							r.Use(auth.RequirePermissao("praca.gerenciar"))
							r.Get("/api/v1/lojas/{loja_id}/pracas", h.ListPracas)
						})
					}
				})

				path := endpoint.path + tc.pathID
				if endpoint.name == "listagem de pracas" {
					path += "/pracas"
				}
				req := httptest.NewRequest(http.MethodGet, path, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				wantStatus := tc.wantStatus
				if endpoint.name == "detalhe" && (tc.name == "JWT sem praca gerenciar apesar da concessao no banco" || tc.name == "contexto autorizado por ticket gerenciar scoped") {
					wantStatus = http.StatusOK
				}
				require.Equal(t, wantStatus, response.Code, response.Body.String())
				if tc.name == "JWT com praca gerenciar mas concessao removida do banco" {
					require.Equal(t, 1, mock.permissionCalls, "request deve chegar ao serviço de autorização")
				}
				if tc.name == "JWT sem praca gerenciar apesar da concessao no banco" {
					if endpoint.name == "detalhe" {
						require.Equal(t, 1, mock.permissionCalls, "detalhe avalia a concessao atual no banco")
					} else {
						require.Zero(t, mock.permissionCalls, "middleware de praças mantém seu gate atual")
					}
				}
				if tc.name == "contexto autorizado por ticket gerenciar scoped" {
					if endpoint.name == "detalhe" {
						require.Equal(t, 1, mock.permissionCalls)
					} else {
						require.Zero(t, mock.permissionCalls)
					}
				}
				if endpoint.name == "detalhe" && tc.wantStatus == http.StatusOK {
					var body LojaResponse
					require.NoError(t, json.NewDecoder(response.Body).Decode(&body))
					require.Equal(t, lojaID, body.ID)
					require.Equal(t, "Loja real", body.Nome)
					require.Equal(t, tc.storeActive, body.Ativo)
				}

				if endpoint.name == "detalhe" && tc.name == "loja inexistente" {
					// Both a missing loja and a loja hidden by company/scope return the same body.
					require.Equal(t, "Loja not found\n", response.Body.String())
				}
			})
		}
	}
}

func TestLojaAndPracaListReadAuthorizationSessionAndInactive(t *testing.T) {
	for _, endpoint := range []struct {
		name string
		path string
	}{
		{name: "detalhe", path: "/api/v1/lojas/"},
		{name: "listagem de pracas", path: "/api/v1/lojas/"},
	} {
		t.Run(endpoint.name, func(t *testing.T) {
			empresaID, lojaID, usuarioID := uuid.New(), uuid.New(), uuid.New()
			mock := &mockPracaQuerier{
				empresaID: empresaID, lojaID: lojaID, usuarioID: usuarioID,
				loja:              &querier.Loja{ID: lojaID, EmpresaID: empresaID, Nome: "Inativa", Codigo: "I-1", Ativo: false},
				permissionRowsSet: true,
				permissionRows: []querier.GetUsuarioPapeisWithPermissoesRow{{
					PapelID: uuid.New(), PermissaoChave: "praca.gerenciar",
				}},
			}
			manager := auth.NewJWTManager("read-route-session-test-secret", 15*time.Minute, 7*24*time.Hour)
			h := NewHandler(mock, manager, nil)
			router := chi.NewRouter()
			router.Group(func(r chi.Router) {
				r.Use(auth.AuthMiddleware(manager))
				if endpoint.name == "detalhe" {
					r.Get("/api/v1/lojas/{loja_id}", h.GetLoja)
				} else {
					r.Group(func(r chi.Router) {
						r.Use(auth.RequirePermissao("praca.gerenciar"))
						r.Get("/api/v1/lojas/{loja_id}/pracas", h.ListPracas)
					})
				}
			})

			path := endpoint.path + lojaID.String()
			if endpoint.name == "listagem de pracas" {
				path += "/pracas"
			}
			request := func(token string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				return response
			}

			require.Equal(t, http.StatusUnauthorized, request("").Code)
			require.Equal(t, http.StatusUnauthorized, request("not-a-jwt").Code)

			token, err := manager.GenerateAccessToken(usuarioID, empresaID, nil, nil, []string{"praca.gerenciar"})
			require.NoError(t, err)
			response := request(token)
			require.Equal(t, http.StatusOK, response.Code)
			if endpoint.name == "detalhe" {
				require.Contains(t, response.Body.String(), `"ativo":false`)
			}
		})
	}
}
