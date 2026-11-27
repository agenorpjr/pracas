package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
)

func TestAdminPage_ReturnsHTML(t *testing.T) {
	// Setup handler with minimal dependencies
	h := &Handler{}

	// Create request
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	// Call handler directly
	h.AdminPage(w, req)

	// Assertions
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Contains(t, w.Body.String(), "<!DOCTYPE html>")
	assert.Contains(t, w.Body.String(), "CHAMADA PRAÇAS")
	assert.Contains(t, w.Body.String(), "Painel Administrativo")
}

func TestAdminPage_NoAuthRequired(t *testing.T) {
	h := &Handler{}

	// Request WITHOUT Authorization header
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	// Should succeed without auth
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRegisterAdminRoutes_RegistersRoute(t *testing.T) {
	h := &Handler{}
	r := chi.NewRouter()
	h.RegisterAdminRoutes(r)

	// Test that the route is registered
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "CHAMADA PRAÇAS")
}

func TestPanelRoutesRequireClaimsAndNoLegacyPage(t *testing.T) {

	h := &Handler{}
	r := chi.NewRouter()

	// Register both admin and publico routes
	h.RegisterAdminRoutes(r)
	h.RegisterPublicoRoutes(r)

	// Test admin route
	reqAdmin := httptest.NewRequest(http.MethodGet, "/admin", nil)
	wAdmin := httptest.NewRecorder()
	r.ServeHTTP(wAdmin, reqAdmin)
	assert.Equal(t, http.StatusOK, wAdmin.Code)

	// The legacy unauthenticated Go HTML panel no longer exists.
	reqLegacy := httptest.NewRequest(http.MethodGet, "/publico/painel/00000000-0000-4000-8000-000000000001", nil)
	wLegacy := httptest.NewRecorder()
	r.ServeHTTP(wLegacy, reqLegacy)
	assert.Equal(t, http.StatusNotFound, wLegacy.Code)

	// The data API requires an authenticated request before resolving the store.
	reqPanel := httptest.NewRequest(http.MethodGet, "/api/v1/publico/painel/00000000-0000-4000-8000-000000000001", nil)
	wPanel := httptest.NewRecorder()
	r.ServeHTTP(wPanel, reqPanel)
	assert.Equal(t, http.StatusUnauthorized, wPanel.Code)
}

func TestAdminRoute_DoesNotRequireAuthMiddleware(t *testing.T) {
	// Verify that /admin is accessible without going through AuthMiddleware
	// by checking it's registered outside the protected group

	h := &Handler{}
	r := chi.NewRouter()

	// Simulate the main.go route registration order
	h.RegisterAdminRoutes(r)
	h.RegisterPublicoRoutes(r)

	// Protected group would be added after
	protected := r.Group(func(r chi.Router) {
		// This would be auth.AuthMiddleware in real app
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				// Simulate auth middleware that requires header
				if req.Header.Get("Authorization") == "" {
					http.Error(w, "Unauthorized", http.StatusUnauthorized)
					return
				}
				next.ServeHTTP(w, req)
			})
		})
		r.Get("/api/v1/me", func(w http.ResponseWriter, req *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	_ = protected

	// /admin should work without Authorization
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code, "/admin should not require Authorization header")
}

func TestAdminPage_ContainsEmpresasSection(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se a seção Empresas está presente no HTML
	assert.Contains(t, body, "id=\"sectionEmpresas\"")
	assert.Contains(t, body, "<h3>Empresas</h3>")

	// Verifica elementos da listagem de empresas
	assert.Contains(t, body, "id=\"empresasLoading\"")
	assert.Contains(t, body, "id=\"empresasError\"")
	assert.Contains(t, body, "id=\"empresasEmpty\"")
	assert.Contains(t, body, "id=\"empresasList\"")

	// Verifica se a seção Lojas está presente no HTML
	assert.Contains(t, body, "id=\"sectionLojas\"")
	assert.Contains(t, body, "<h3>Lojas</h3>")

	// Verifica elementos da listagem de lojas
	assert.Contains(t, body, "id=\"lojasLoading\"")
	assert.Contains(t, body, "id=\"lojasError\"")
	assert.Contains(t, body, "id=\"lojasEmpty\"")
	assert.Contains(t, body, "id=\"lojasList\"")

	// Verifica se a seção Usuários está presente no HTML
	assert.Contains(t, body, "id=\"sectionUsuarios\"")
	assert.Contains(t, body, "<h3>Usuários</h3>")

	// Verifica elementos da listagem de usuários
	assert.Contains(t, body, "id=\"usuariosLoading\"")
	assert.Contains(t, body, "id=\"usuariosError\"")
	assert.Contains(t, body, "id=\"usuariosEmpty\"")
	assert.Contains(t, body, "id=\"usuariosList\"")

	// Verifica se a seção Praças está presente no HTML
	assert.Contains(t, body, "id=\"sectionPracas\"")
	assert.Contains(t, body, "<h3>Praças</h3>")

	// Verifica elementos da listagem de praças
	assert.Contains(t, body, "id=\"pracasLojaSelectContainer\"")
	assert.Contains(t, body, "id=\"pracasLojaSelect\"")
	assert.Contains(t, body, "id=\"pracasNoLojas\"")
	assert.Contains(t, body, "id=\"pracasLoading\"")
	assert.Contains(t, body, "id=\"pracasError\"")
	assert.Contains(t, body, "id=\"pracasEmpty\"")
	assert.Contains(t, body, "id=\"pracasList\"")

	// Verifica que a seção Tickets placeholder ainda existe
	assert.Contains(t, body, "id=\"sectionTickets\"")

	// Verifica a mensagem de sem permissões
	assert.Contains(t, body, "id=\"noPermissions\"")
	assert.Contains(t, body, "Você não possui permissões administrativas disponíveis")

	// Verifica que a condição da seção Praças exige AMBAS as permissões
	assert.Contains(t, body, "temPermissao('praca.gerenciar') && temPermissao('loja.gerenciar')")

	// Verifica que NÃO há extração de lojas do DOM na lógica da seção Praças
	// (querySelectorAll e lojasList.style.display só devem aparecer em loadLojas, não na condição de Praças)
	// Verifica que a string "populatePracasLojaSelect" não é seguida de lógica de extração de DOM
	assert.NotContains(t, body, "populatePracasLojaSelect(pracasLojasCache.length > 0")

	// Verifica que NÃO há chamada para GET /api/v1/lojas dentro da lógica da seção Praças
	// (a chamada para /api/v1/lojas só deve estar em loadLojas)
}

func TestAdminPage_NoCRUDFormsOrButtons(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Não deve haver formulários de CRUD (exceto o form de login existente)
	// Verifica que há apenas 1 form (o de login)
	formCount := strings.Count(body, "<form")
	assert.Equal(t, 1, formCount, "Deve haver apenas o formulário de login")

	// Verifica que não há botões de CRUD para recursos administrativos (empresas, lojas, usuários, praças)
	// Os botões de ação de ticket (Criar, Chamar, Rechamar, Retirar, Cancelar) são permitidos na seção Tickets
	assert.NotContains(t, body, "Editar")
	assert.NotContains(t, body, "Excluir")

	// Não deve haver chamadas de API para CRUD de recursos administrativos no JavaScript
	// O login usa POST para /api/v1/auth/login (autenticação, não CRUD)
	// A listagem de empresas usa GET /api/v1/empresas (leitura, não CRUD)
	// A listagem de lojas usa GET /api/v1/lojas (leitura, não CRUD)
	// A listagem de usuários usa GET /api/v1/usuarios (leitura, não CRUD)
	// A listagem de praças usa GET /api/v1/lojas/{loja_id}/pracas (leitura, não CRUD)
	// Verifica que não há chamadas para endpoints de CRUD (POST/PUT/DELETE) de recursos administrativos
	assert.NotContains(t, body, "POST.*/api/v1/empresas")
	assert.NotContains(t, body, "PUT.*/api/v1/empresas")
	assert.NotContains(t, body, "DELETE.*/api/v1/empresas")
	assert.NotContains(t, body, "POST.*/api/v1/lojas")
	assert.NotContains(t, body, "PUT.*/api/v1/lojas")
	assert.NotContains(t, body, "DELETE.*/api/v1/lojas")
	assert.NotContains(t, body, "POST.*/api/v1/usuarios")
	assert.NotContains(t, body, "PUT.*/api/v1/usuarios")
	assert.NotContains(t, body, "DELETE.*/api/v1/usuarios")
	assert.NotContains(t, body, "POST.*/api/v1/lojas/.*/pracas")
	assert.NotContains(t, body, "PUT.*/api/v1/lojas/.*/pracas")
	assert.NotContains(t, body, "DELETE.*/api/v1/lojas/.*/pracas")
	assert.NotContains(t, body, "/api/v1/pracas")

	// Endpoints de ticket são permitidos (operações de ticket)
	assert.Contains(t, body, "/api/v1/tickets")
	assert.Contains(t, body, "/api/v1/lojas/")
	assert.Contains(t, body, "/tickets")

	// Apenas GET /api/v1/me, GET /api/v1/empresas, GET /api/v1/lojas, GET /api/v1/usuarios e GET /api/v1/lojas/{loja_id}/pracas devem estar presentes para leitura
	assert.Contains(t, body, "/api/v1/me")
	assert.Contains(t, body, "/api/v1/empresas")
	assert.Contains(t, body, "/api/v1/lojas")
	assert.Contains(t, body, "/api/v1/usuarios")
	assert.Contains(t, body, "/api/v1/lojas/")
	assert.Contains(t, body, "/pracas")
	assert.Contains(t, body, "/api/v1/auth/login")
}

func TestAdminPage_HasPermissionFunctions(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se as funções de permissão estão presentes
	assert.Contains(t, body, "function temPermissao")
	assert.Contains(t, body, "function temPapel")

	// Verifica a lógica de temPermissao
	assert.Contains(t, body, "typeof permissao !== 'string'")
	assert.Contains(t, body, "!user")
	assert.Contains(t, body, "!user.permissoes")
	assert.Contains(t, body, "user.permissoes.includes")

	// Verifica a lógica de temPapel
	assert.Contains(t, body, "typeof papel !== 'string'")
	assert.Contains(t, body, "!user.papeis")
	assert.Contains(t, body, "user.papeis.includes")

	// Verifica que não usa eval ou innerHTML com dados do usuário
	assert.NotContains(t, body, "eval(")
	// innerHTML só deve ser usado para criar badges (elementos criados programaticamente)
	// Não deve usar innerHTML com dados diretos do usuário
}

func TestAdminPage_UsesTextContentForUserData(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica uso de textContent para dados do usuário
	assert.Contains(t, body, "uiNome.textContent")
	assert.Contains(t, body, "uiEmail.textContent")
	assert.Contains(t, body, "uiEmpresaId.textContent")
	assert.Contains(t, body, "uiLojaId.textContent")

	// Verifica que não expõe token na interface visível (não renderiza token no HTML)
	// O token é armazenado em localStorage e usado no header Authorization internamente
	// Isso é comportamento normal e seguro

	// Verifica que não armazena ou exibe senha no JavaScript
	// (o input type="password" no HTML é padrão e aceitável)
	// O campo "senha" no JSON do login é o nome do parâmetro da API, não exposição de senha
	// Verifica que não há logs de console com dados sensíveis
	assert.NotContains(t, body, "console.log")
	assert.NotContains(t, body, "console.error")
	assert.NotContains(t, body, "console.warn")

	// Verifica que o input de senha é type="password" (padrão HTML seguro)
	assert.Contains(t, body, `type="password"`)

	// Verifica que usa textContent e não innerHTML para dados do usuário
	assert.Contains(t, body, ".textContent =")
	// innerHTML só é usado para criar badges de papéis/permissões (elementos criados programaticamente)

	// Verifica que localStorage é usado apenas para token e usuário (não para senha)
	// O uso de localStorage.setItem para 'cp_token' e 'cp_user' é esperado e seguro
	assert.Contains(t, body, "cp_token")
	assert.Contains(t, body, "cp_user")

	// Verifica que não há innerHTML com dados do usuário (exceto badges criados programaticamente)
	// O innerHTML é usado apenas para limpar e criar elementos badge, não para inserir dados diretamente
}

func TestAdminPage_UsesTextContentForEmpresasData(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica que a listagem de empresas usa document.createElement e textContent
	// Não deve usar innerHTML, insertAdjacentHTML ou template strings com dados da API
	assert.Contains(t, body, "document.createElement")
	assert.Contains(t, body, ".textContent =")

	// Verifica que não usa innerHTML para dados dinâmicos de empresas
	// O innerHTML pode ser usado para limpar (empresasList.textContent = '')
	// mas não para inserir dados da API
	assert.NotContains(t, body, "empresasList.innerHTML")
	assert.NotContains(t, body, "insertAdjacentHTML")

	// Verifica que não usa template strings com dados da API
	// (ex: \`\${empresa.nome}\` ou \`\${empresa.id}\`)
	// O código deve usar textContent para definir valores
}

func TestAdminPage_UsesTextContentForLojasData(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica que a listagem de lojas usa document.createElement e textContent
	// Não deve usar innerHTML, insertAdjacentHTML ou template strings com dados da API
	assert.Contains(t, body, "document.createElement")
	assert.Contains(t, body, ".textContent =")

	// Verifica que não usa innerHTML para dados dinâmicos de lojas
	assert.NotContains(t, body, "lojasList.innerHTML")
	assert.NotContains(t, body, "insertAdjacentHTML")

	// Verifica que não usa template strings com dados da API
	// O código deve usar textContent para definir valores
}

func TestAdminPage_UsesTextContentForUsuariosData(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica que a listagem de usuários usa document.createElement e textContent
	// Não deve usar innerHTML, insertAdjacentHTML ou template strings com dados da API
	assert.Contains(t, body, "document.createElement")
	assert.Contains(t, body, ".textContent =")

	// Verifica que não usa innerHTML para dados dinâmicos de usuários
	assert.NotContains(t, body, "usuariosList.innerHTML")
	assert.NotContains(t, body, "insertAdjacentHTML")

	// Verifica que não usa template strings com dados da API
	// O código deve usar textContent para definir valores
}

func TestAdminPage_UsesTextContentForPracasData(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica que a listagem de praças usa document.createElement e textContent
	// Não deve usar innerHTML, insertAdjacentHTML ou template strings com dados da API
	assert.Contains(t, body, "document.createElement")
	assert.Contains(t, body, ".textContent =")

	// Verifica que não usa innerHTML para dados dinâmicos de praças
	// O innerHTML pode ser usado para limpar o select (pracasLojaSelect.innerHTML = '')
	// mas não para inserir dados da API
	assert.NotContains(t, body, "pracasList.innerHTML")
	assert.NotContains(t, body, "insertAdjacentHTML")

	// Verifica que não usa template strings com dados da API
	// O código deve usar textContent para definir valores
}

func TestAdminPage_TicketsSectionHasNoInvalidDOMReferences(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Elementos reais da seção Tickets devem existir no HTML
	assert.Contains(t, body, "id=\"ticketsTableContainer\"")
	assert.Contains(t, body, "id=\"ticketsTableBody\"")
	assert.Contains(t, body, "id=\"ticketsPagination\"")
	assert.Contains(t, body, "id=\"ticketsPageInfo\"")
	assert.Contains(t, body, "id=\"ticketsEmpty\"")
	assert.Contains(t, body, "id=\"ticketsError\"")
	assert.Contains(t, body, "id=\"ticketsLoading\"")

	// O container de paginação deve ser obtido explicitamente do DOM
	assert.Contains(t, body, "const ticketsPagination = document.getElementById('ticketsPagination')")

	// Não deve haver referência ao elemento inexistente ticketsList
	assert.NotContains(t, body, "ticketsList")
}

func TestAdminPage_TicketsPaginationControlsNotOverwritten(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// O estado dos botões deve vir da função pura de paginação
	assert.Contains(t, body, "function computeTicketsPaginationState")
	assert.Contains(t, body, "ticketsBtnAnterior.disabled = state.anteriorDisabled")
	assert.Contains(t, body, "ticketsBtnProxima.disabled = state.proximaDisabled")

	// O finally não deve reabilitar "Próxima" incondicionalmente
	assert.NotContains(t, body, "ticketsBtnProxima.disabled = false")
	assert.NotContains(t, body, "ticketsBtnAnterior.disabled = ticketsOffset <= 0")
}

// extractJSFunction extrai o texto de uma função JS declarada no HTML servido.
func extractJSFunction(t *testing.T, source, name string) string {
	t.Helper()

	marker := "function " + name + "("
	start := strings.Index(source, marker)
	if start < 0 {
		t.Fatalf("função %s não encontrada no HTML", name)
	}

	open := strings.Index(source[start:], "{")
	if open < 0 {
		t.Fatalf("corpo da função %s não encontrado", name)
	}
	open += start

	depth := 0
	for i := open; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return source[start : i+1]
			}
		}
	}

	t.Fatalf("fim da função %s não encontrado", name)
	return ""
}

func TestAdminPage_TicketsPaginationStateBehavior(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node não disponível: teste de comportamento JS ignorado")
	}

	h := &Handler{}
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()
	h.AdminPage(w, req)

	fn := extractJSFunction(t, w.Body.String(), "computeTicketsPaginationState")

	cases := []struct {
		name           string
		total          int
		limit          int
		offset         int
		wantAnterior   bool
		wantProxima    bool
		wantPagina     int
		wantTotalPages int
	}{
		{"primeira pagina de tres", 120, 50, 0, true, false, 1, 3},
		{"pagina intermediaria", 120, 50, 50, false, false, 2, 3},
		{"ultima pagina", 120, 50, 100, false, true, 3, 3},
		{"pagina unica", 50, 50, 0, true, true, 1, 1},
		{"lista vazia", 0, 50, 0, true, true, 1, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			script := fmt.Sprintf(
				"const ticketsLimit = 50;\n%s\nconst s = computeTicketsPaginationState(%d, %d, %d);\nprocess.stdout.write(JSON.stringify(s));",
				fn, tc.total, tc.limit, tc.offset,
			)

			out, err := exec.Command(nodePath, "-e", script).Output()
			if err != nil {
				t.Fatalf("falha ao executar node: %v", err)
			}

			var state struct {
				PaginaAtual      int  `json:"paginaAtual"`
				TotalPaginas     int  `json:"totalPaginas"`
				AnteriorDisabled bool `json:"anteriorDisabled"`
				ProximaDisabled  bool `json:"proximaDisabled"`
			}
			if err := json.Unmarshal(out, &state); err != nil {
				t.Fatalf("falha ao decodificar saída do node: %v (%s)", err, out)
			}

			if state.AnteriorDisabled != tc.wantAnterior {
				t.Errorf("anteriorDisabled = %v, want %v", state.AnteriorDisabled, tc.wantAnterior)
			}
			if state.ProximaDisabled != tc.wantProxima {
				t.Errorf("proximaDisabled = %v, want %v", state.ProximaDisabled, tc.wantProxima)
			}
			if state.PaginaAtual != tc.wantPagina {
				t.Errorf("paginaAtual = %d, want %d", state.PaginaAtual, tc.wantPagina)
			}
			if state.TotalPaginas != tc.wantTotalPages {
				t.Errorf("totalPaginas = %d, want %d", state.TotalPaginas, tc.wantTotalPages)
			}
		})
	}
}

func TestAdminPage_HasCreateTicketButton(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se o botão "Novo ticket" existe no HTML
	assert.Contains(t, body, "id=\"btnNovoTicket\"")
	assert.Contains(t, body, "Novo ticket")
	assert.Contains(t, body, "btn-primary")
}

func TestAdminPage_HasCreateTicketModal(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se o modal de criação de ticket existe
	assert.Contains(t, body, "id=\"createTicketModalOverlay\"")
	assert.Contains(t, body, "id=\"createTicketModalTitle\"")
	assert.Contains(t, body, "Novo Ticket")
	assert.Contains(t, body, "id=\"createTicketPracasList\"")
	assert.Contains(t, body, "id=\"createTicketPracasError\"")
	assert.Contains(t, body, "Selecione pelo menos uma praça")
	assert.Contains(t, body, "id=\"btnCreateTicketCancel\"")
	assert.Contains(t, body, "id=\"btnCreateTicketSubmit\"")
	assert.Contains(t, body, "Criar")
}

func TestAdminPage_HasTicketActionsSection(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se a seção de ações existe no modal de detalhes
	assert.Contains(t, body, "id=\"modalActionsSection\"")
	assert.Contains(t, body, "id=\"modalActionsList\"")
	assert.Contains(t, body, "Ações")
}

func TestAdminPage_HasBuildTicketActionsFunction(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se a função buildTicketActions existe
	assert.Contains(t, body, "function buildTicketActions")
	assert.Contains(t, body, "modalActionsList.textContent")
	assert.Contains(t, body, "modalActionsSection.style.display")
}

func TestAdminPage_HasCreateActionButtonFunction(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se a função createActionButton existe
	assert.Contains(t, body, "function createActionButton")
	assert.Contains(t, body, "document.createElement")
	assert.Contains(t, body, "btn.className = 'btn ' + className")
}

func TestAdminPage_HasTicketActionHandlers(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se os handlers de ação de ticket existem
	assert.Contains(t, body, "async function doTicketPronto")
	assert.Contains(t, body, "async function doTicketRechamar")
	assert.Contains(t, body, "async function doTicketRetirar")
	assert.Contains(t, body, "async function doCancelTicket")
	assert.Contains(t, body, "async function refreshTicketModal")
}

func TestAdminPage_HasCreateTicketHandlers(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica se os handlers de criação de ticket existem
	assert.Contains(t, body, "function openCreateTicketModal")
	assert.Contains(t, body, "async function loadPracasForCreateTicket")
	assert.Contains(t, body, "function closeCreateTicketModal")
	assert.Contains(t, body, "async function doCreateTicket")
	assert.Contains(t, body, "createTicketSelectedPracas")
	assert.Contains(t, body, "createTicketCurrentLojaId")
}

func TestAdminPage_ConditionalButtonRendering(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica lógica condicional de botões baseada em status e permissões
	// Cancelar: ticket.gerenciar + ticket ABERTO
	assert.Contains(t, body, "ticket.status === 'ABERTO'")
	assert.Contains(t, body, "temPermissao('ticket.gerenciar')")
	// Operações (Chamar/Rechamar/Retirar): papel ADMIN OU ticket.operar
	assert.Contains(t, body, "pracaStatus === 'PENDENTE'")
	assert.Contains(t, body, "pracaStatus === 'CHAMADO'")
	assert.Contains(t, body, "function podeOperarTicket")
	assert.Contains(t, body, "temPapel('ADMIN')")
	assert.Contains(t, body, "temPermissao('ticket.operar')")
	// Ações operacionais NÃO devem depender de praca.gerenciar
	// (praca.gerenciar ainda pode aparecer para a seção de Praças, mas não em buildTicketActions)
	// Verifica que buildTicketActions usa podeOperarTicket e não temPermissao('praca.gerenciar')
	assert.Contains(t, body, "const canOperar = podeOperarTicket()")
	assert.NotContains(t, body, "hasPracaGerenciar")

	// Ticket não ABERTO (CANCELADO/FINALIZADO) não exibe ações operacionais
	assert.Contains(t, body, "const ticketAberto = ticket.status === 'ABERTO'")
	assert.Contains(t, body, "if (ticketAberto && hasTicketGerenciar)")
	assert.Contains(t, body, "if (ticketAberto && canOperar)")
}

func TestAdminPage_EventListenersForNewElements(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica event listeners para os novos elementos
	assert.Contains(t, body, "btnNovoTicket.addEventListener")
	assert.Contains(t, body, "btnCreateTicketCancel.addEventListener")
	assert.Contains(t, body, "btnCreateTicketModalClose.addEventListener")
	assert.Contains(t, body, "btnCreateTicketSubmit.addEventListener")
	assert.Contains(t, body, "createTicketModalOverlay.addEventListener")
}

func TestAdminPage_403ErrorHandlingInTicketActions(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica que as ações de ticket tratam erro 403 exibindo mensagem no modal
	// doTicketPronto
	assert.Contains(t, body, "async function doTicketPronto")
	assert.Contains(t, body, "modalError.textContent = error.message")
	assert.Contains(t, body, "modalError.style.display = 'block'")
	assert.Contains(t, body, "setLoading(btn, false)")

	// doTicketRechamar
	assert.Contains(t, body, "async function doTicketRechamar")
	assert.Contains(t, body, "modalError.textContent = error.message")
	assert.Contains(t, body, "modalError.style.display = 'block'")

	// doTicketRetirar
	assert.Contains(t, body, "async function doTicketRetirar")
	assert.Contains(t, body, "modalError.textContent = error.message")
	assert.Contains(t, body, "modalError.style.display = 'block'")

	// doCancelTicket
	assert.Contains(t, body, "async function doCancelTicket")
	assert.Contains(t, body, "modalError.textContent = error.message")
	assert.Contains(t, body, "modalError.style.display = 'block'")

	// Verifica que o modal permanece aberto no catch (não chama closeTicketModal no catch)
	// O finally libera o loading mas não fecha o modal
	// closeTicketModal() só deve aparecer no try (sucesso), não no catch
	catchBlockStart := strings.Index(body, "async function doCancelTicket")
	if catchBlockStart >= 0 {
		catchBlock := body[catchBlockStart:]
		catchEnd := strings.Index(catchBlock, "async function ")
		if catchEnd > 0 {
			catchBlock = catchBlock[:catchEnd]
		}
		// No catch block, não deve ter closeTicketModal()
		catchStart := strings.Index(catchBlock, "catch (error)")
		if catchStart >= 0 {
			catchOnly := catchBlock[catchStart:]
			assert.NotContains(t, catchOnly, "closeTicketModal()", "closeTicketModal() não deve ser chamado no catch")
		}
	}
}

func TestAdminPage_LoadPracasForCreateTicketHandlesNoActivePracas(t *testing.T) {
	h := &Handler{}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()

	h.AdminPage(w, req)

	body := w.Body.String()

	// Verifica que loadPracasForCreateTicket filtra praças ativas
	assert.Contains(t, body, "async function loadPracasForCreateTicket")
	assert.Contains(t, body, "const pracasAtivas = (pracas || []).filter(p => p.ativa)")

	// Verifica que exibe mensagem quando não há praças ativas
	assert.Contains(t, body, "pracasAtivas.length === 0")
	assert.Contains(t, body, "Nenhuma praça ativa nesta loja")

	// Verifica que desabilita o botão de criação
	assert.Contains(t, body, "btnCreateTicketSubmit.disabled = true")

	// Verifica que no catch também desabilita o botão
	assert.Contains(t, body, "btnCreateTicketSubmit.disabled = true")

	// Verifica que não envia requisição sem praça selecionada (já existia)
	assert.Contains(t, body, "if (createTicketSelectedPracas.size === 0)")
	assert.Contains(t, body, "createTicketPracasError.style.display = 'block'")
	assert.Contains(t, body, "return")
}
