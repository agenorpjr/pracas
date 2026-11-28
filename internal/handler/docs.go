package handler

import (
	"net/http"

	"chamada-pracas/api"
)

// OpenAPISpec serve o contrato OpenAPI embutido (5.19).
func (h *Handler) OpenAPISpec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(api.Spec); err != nil {
		return
	}
}

// DocsPage serve uma página mínima de documentação. Não usa CDN para
// permanecer compatível com a CSP (`script-src 'self'`).
func (h *Handler) DocsPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write([]byte(docsHTML)); err != nil {
		return
	}
}

const docsHTML = `<!DOCTYPE html>
<html lang="pt-BR">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Chamada Praças — API</title>
<style>
  :root { color-scheme: light dark; }
  body { font-family: system-ui, -apple-system, "Segoe UI", sans-serif; margin: 0; padding: 2rem; line-height: 1.5; }
  h1 { font-size: 1.5rem; margin: 0 0 .25rem; }
  p.lead { margin: 0 0 1.5rem; opacity: .75; }
  table { border-collapse: collapse; width: 100%; max-width: 60rem; }
  th, td { text-align: left; padding: .5rem .75rem; border-bottom: 1px solid rgba(128,128,128,.35); vertical-align: top; }
  th { font-size: .8rem; text-transform: uppercase; letter-spacing: .04em; opacity: .7; }
  code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: .9em; }
  .m { font-weight: 600; font-family: ui-monospace, monospace; }
  .get { color: #0b7a3b; } .post { color: #1d4ed8; } .patch { color: #a16207; } .delete { color: #b91c1c; }
  a { color: inherit; }
</style>
</head>
<body>
<h1>Chamada Praças — API</h1>
<p class="lead">Contrato OpenAPI 3.0: <a href="/openapi.yaml"><code>/openapi.yaml</code></a>. Autentique com <code>Authorization: Bearer <access_token></code>.</p>
<table>
<thead><tr><th>Método</th><th>Rota</th><th>Descrição</th></tr></thead>
<tbody>
<tr><td class="m get">GET</td><td><code>/health</code></td><td>Health check</td></tr>
<tr><td class="m get">GET</td><td><code>/ready</code></td><td>Readiness (ping no banco)</td></tr>
<tr><td class="m get">GET</td><td><code>/metrics</code></td><td>Métricas Prometheus (Bearer opcional via METRICS_TOKEN)</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/auth/login</code></td><td>Login (access 15 min + refresh 7 dias)</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/auth/refresh</code></td><td>Renova e rotaciona o refresh token</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/auth/logout</code></td><td>Revoga a sessão</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/me</code></td><td>Usuário, papéis e permissões</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/lojas</code></td><td>Lista lojas no escopo</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/lojas</code></td><td>Cria loja</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/lojas/{loja_id}</code></td><td>Detalhe da loja</td></tr>
<tr><td class="m patch">PATCH</td><td><code>/api/v1/lojas/{loja_id}</code></td><td>Atualiza loja</td></tr>
<tr><td class="m delete">DELETE</td><td><code>/api/v1/lojas/{loja_id}</code></td><td>Desativa loja (soft delete)</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/lojas/{loja_id}/pracas</code></td><td>Lista praças</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/lojas/{loja_id}/pracas</code></td><td>Cria praça</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/pracas/{praca_id}</code></td><td>Detalhe da praça</td></tr>
<tr><td class="m patch">PATCH</td><td><code>/api/v1/pracas/{praca_id}</code></td><td>Atualiza praça</td></tr>
<tr><td class="m delete">DELETE</td><td><code>/api/v1/pracas/{praca_id}</code></td><td>Desativa praça</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/lojas/{loja_id}/tickets</code></td><td>Lista tickets (paginado)</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/lojas/{loja_id}/tickets</code></td><td>Cria ticket</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/tickets/{ticket_id}</code></td><td>Detalhe do ticket</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/tickets/{ticket_id}/cancelar</code></td><td>Cancela ticket ABERTO</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/lojas/{loja_id}/pracas/{praca_id}/operacao</code></td><td>Contexto de operação</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/lojas/{loja_id}/pracas/{praca_id}/tickets/{numero_senha}/chamar</code></td><td>Chama a senha</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/tickets/{ticket_id}/pracas/{praca_id}/pronto</code></td><td>Pronto (PENDENTE → CHAMADO)</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/tickets/{ticket_id}/pracas/{praca_id}/rechamar</code></td><td>Rechama</td></tr>
<tr><td class="m post">POST</td><td><code>/api/v1/tickets/{ticket_id}/pracas/{praca_id}/retirar</code></td><td>Retira</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/lojas/{loja_id}/pracas/{praca_id}/historico</code></td><td>Histórico de chamadas</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/publico/painel/{loja_id}</code></td><td>Snapshot do painel</td></tr>
<tr><td class="m get">GET</td><td><code>/api/v1/publico/painel/{loja_id}/stream</code></td><td>Stream SSE do painel</td></tr>
</tbody>
</table>
</body>
</html>
`
