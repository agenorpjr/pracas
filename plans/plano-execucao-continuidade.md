# Plano de Execução — Continuidade (Chamada Praças)

> Documento de handoff para uma nova sessão de execução.
> Leia inteiro antes de alterar código. O projeto **já está em produção**; todo trabalho deve ser feito e validado no **ambiente de desenvolvimento** (`docker-compose.dev.yml`).
>
> **Última atualização:** 2026-11-28 — Sprints A/B/C concluídos; Sprint D concluído (métricas, auditoria, OpenAPI, E2E, load test, observabilidade); 5.7 (SSE multi-instância) concluído. **Backlog fechado.** Em seguida, adicionada a área de **super-admin de plataforma** (seção 2.16), a padronização visual das telas internas + fluxo do usuário "somente painel" (seção 2.17) e o **painel público otimizado para TV** (seção 2.18). Status consolidado na seção 2.8.

---

## 1. Contexto e objetivo

- Produto: SaaS multi-tenant de chamada de senhas por praças de preparação em restaurantes.
- Stack: Go 1.26 + Chi + pgx/v5 + sqlc + zerolog; Next.js 16 + React 19 + Tailwind 4; PostgreSQL 16; nginx; Docker Compose.
- Estado: MVP funcional em produção. Sprint A (segurança) concluído; Sprints B/C parcialmente concluídos; Sprint D não iniciado. Ver seção 2.8.
- Objetivo desta continuidade: concluir as melhorias de segurança, consistência, observabilidade e dívida técnica listadas na seção 5, **sem quebrar o fluxo atual**.

---

## 2. O que já foi feito (não refazer)

### 2.1 Autenticação
- Login migrado para **Server Action** com `useActionState` e `<form action={formAction}>` (progressive enhancement).
  - [`web/src/lib/auth/actions.ts`](../web/src/lib/auth/actions.ts)
  - [`web/src/components/login/LoginForm.tsx`](../web/src/components/login/LoginForm.tsx)
- Cookie `auth_token` httpOnly/Secure/SameSite=None gravado no servidor por [`loginAction`](../web/src/lib/auth/server.ts).
- Removido token do `localStorage`.
- Guard de rotas em [`web/src/middleware.ts`](../web/src/middleware.ts) (redireciona para `/` sem cookie).

### 2.2 Autorização por escopo de loja
- `CancelTicket` usa `CheckTicketManagementPermission` + `AuthorizeLojaRead` ([`internal/handler/ticket.go`](../internal/handler/ticket.go)).
- CRUD de praça usa `AuthorizePracaManagementLoja` ([`internal/handler/praca.go`](../internal/handler/praca.go)).
- `CreateUsuario` valida entrada e escopo ([`internal/handler/usuario.go`](../internal/handler/usuario.go)).
- `ListUsuarios` e `ListLojas` filtram pelo escopo real.

### 2.3 Consistência de dados
- `APP_TIMEZONE` (default `America/Sao_Paulo`) + helper `today()` ([`internal/config/config.go`](../internal/config/config.go), [`internal/handler/handler.go`](../internal/handler/handler.go)).
- Geração de senha **dentro da transação** com `pg_advisory_xact_lock` ([`internal/handler/ticket.go`](../internal/handler/ticket.go)).
- `generateSenha` falha explicitamente ao exceder 25.974 senhas/dia.
- `normalizeTicketNumber` unifica lookup e chamada (aceita `A001` e numérico curto).
- Histórico valida `loja_id` do path contra a praça.
- Limite de 20 praças por ticket.
- `UpdateLoja` respeita `ativo`; `DeleteLoja` virou soft delete.
- `Health`/`Ready` com timeout; `SSEHub.Close()` no shutdown.

### 2.4 Frontend
- Histórico tipado (`TicketHistoryItem` + validador runtime).
- `PublicPanelClient` com `useRef` estável.
- `ProductionDesk` sem `any`, sem erro de lint `set-state-in-effect`, placeholder `A001`.

### 2.5 Infra de desenvolvimento
- `docker-compose.dev.yml` com `APP_TIMEZONE` e CORS incluindo `:8081`.
- `docker-compose.local.yml` com `NEXT_PUBLIC_HTTPS=true`.
- `docker-compose.prod.yml` com `CORS_ALLOWED_ORIGINS` e `APP_TIMEZONE`.
- `web/Dockerfile` e `web/Dockerfile.dev` em `node:22-alpine`.
- `Makefile` com `docker compose` v2.
- `.gitignore` criado.
- `README.md` documenta a stack de dev.

### 2.6 Testes
- Mocks atualizados com `GetTicketHistoryByPraca`.
- `TestGenerateSenha` cobre overflow.
- `TestCreateTicket_*` com `hasPermissao: true`.
- `go test -race ./...`, `tsc --noEmit` e `eslint` passando (0 erros).

### 2.7 Sprint A — Fechar segurança (CONCLUÍDO nesta sessão)

#### 5.1 Login multi-tenant ambíguo ✅
- **Implementado**: `empresa_codigo` opcional no login; se houver mais de um usuário com o email, exige o código. Mantém compatibilidade quando o email é único.
- **Arquivos alterados**:
  - `queries/usuario.sql` (já tinha `GetUsuariosByEmail`)
  - `internal/handler/auth.go` - Login com `empresa_codigo` opcional
  - `web/src/lib/auth/server.ts` - envia `empresa_codigo`
  - `web/src/lib/auth/actions.ts` - lida com novo campo
  - `web/src/components/login/LoginForm.tsx` - campo `empresa_codigo` condicional
  - `internal/querier/usuario.sql.go` (via `sqlc generate`)
- **Testes**: `TestLogin_ActiveUser_ReturnsTokenAndDates` atualizado para novo formato de resposta

#### 5.3 Rate limiting e lockout no login ✅
- **Implementado**: Rate limiter in-memory com TTL por IP (10 req/min) e email (5 req/15min), lockout progressivo (5 falhas = 5min, 10 = 15min, 15+ = 30min), resposta 429 com header `Retry-After`.
- **Arquivos criados/alterados**:
  - `internal/ratelimit/ratelimit.go` - Interface `RateLimiter`, `MemoryRateLimiter`, `LoginRateLimiter`, `LockoutStore`
  - `internal/ratelimit/ratelimit_test.go` - Testes unitários completos
  - `internal/handler/handler.go` - Inicialização dos rate limiters no `NewHandler`
  - `internal/handler/auth.go` - Integração no handler `Login`
- **Testes**: Todos os testes de rate limiting passando

#### 5.4 JWT: refresh/revogação ✅
- **Implementado**: Access token curto (15 min) + refresh token rotativo (7 dias) com JTI, tabela `sessoes` para revogação no servidor.
- **Arquivos criados/alterados**:
  - `migrations/000010_create_sessoes_table.sql` - Nova migration para tabela `sessoes`
  - `queries/sessao.sql` - Queries para gerenciar sessões
  - `internal/auth/jwt.go` - `GenerateAccessToken`, `GenerateRefreshToken`, `VerifyAccessToken`, `VerifyRefreshToken`, `HashRefreshToken` (SHA256), `CheckRefreshTokenHash`
  - `internal/auth/middleware.go` - Atualizado para usar `VerifyAccessToken`
  - `internal/handler/auth.go` - `Login` (cria sessão, seta 2 cookies), `Refresh` (rotação de refresh token), `Logout` (revoga sessão)
  - `cmd/api/main.go` - JWT manager com 2 durações, rotas `/auth/refresh` e `/auth/logout` públicas
  - `web/src/lib/auth/server.ts` - `loginAction`, `logoutAction`, `getMeAction`, `refreshTokenAction`, `getAccessToken`, `getRefreshToken`; cookies `access_token` (15min) e `refresh_token` (7 dias)
  - `web/src/lib/auth/types.ts` - `LoginResponse` com `access_token` e `refresh_token`, `RefreshResponse`
  - `web/src/app/api/public/painel/[lojaId]/route.ts` - Usa `getAccessToken`
  - `web/src/app/api/public/painel/[lojaId]/stream/route.ts` - Usa `getAccessToken`
  - `web/src/lib/api/public-panel.ts` - Usa `getAccessToken`
- **Testes**: Todos os testes de auth atualizados para nova API do JWT manager

#### 5.5 Limpeza de segredos no git ✅
- **Implementado**: `git ls-files` não lista mais `.env`, `cookies*.txt` nem `*.pem`; `.gitignore` cobre os padrões.
- **Ação operacional pendente** (fora do código): rotacionar `JWT_SECRET` e senhas já expostas e avaliar `git filter-repo` no histórico.

#### 5.2 deploy.sh --migrate quebrado ✅
- **Implementado**: [`Dockerfile.migrate`](../Dockerfile.migrate) (imagem com goose) + serviço `migrate` em [`docker-compose.prod.yml`](../docker-compose.prod.yml) com `depends_on: postgres healthy`.
- [`scripts/deploy.sh`](../scripts/deploy.sh) agora executa `docker compose run --rm migrate up`.

### 2.8 Status consolidado do backlog (atualizado em 2026-11-28)

Legenda: ✅ concluído · ⚠️ parcial ou decisão pendente · ❌ não iniciado

| Item | Status | Observação |
|---|---|---|
| 5.1 Login multi-tenant | ✅ | `empresa_codigo` opcional + campo condicional no login |
| 5.2 deploy migrations | ✅ | `Dockerfile.migrate` + serviço `migrate` |
| 5.3 Rate limit/lockout | ✅ | `internal/ratelimit` (IP + email, 429 + `Retry-After`) |
| 5.4 Refresh/revogação | ✅ | access 15 min + refresh 7 dias, tabela `sessoes`, `/auth/refresh`, `/auth/logout` |
| 5.5 Segredos no git | ✅ | nenhum segredo rastreado; rotação de chaves é ação operacional |
| 5.6 Redis | ✅ | removido dos composes (decisão: não usar) |
| 5.7 SSE multi-instância | ✅ | `Bus` in-memory/Redis; `REDIS_URL` habilita pub/sub + seq global (`INCR`); teste com 2 instâncias |
| 5.8 N+1 de autorização | ✅ | `PracaAccessBatch` avalia N praças com 1 carga de usuário/permissões + 1 por loja |
| 5.9 Papéis fixos | ✅ | migration `000011` (trigger + backfill) |
| 5.10 `CreateUsuario` sem papel | ✅ | papel validado, default `PAINEL` |
| 5.11 `UpdateUsuarioAdmin` sem `loja_id` | ✅ | aceita e valida `loja_id` |
| 5.12 `middleware.ts` → `proxy.ts` | ✅ | `web/src/proxy.ts` exporta `proxy`; guard segue redirecionando para `/` |
| 5.13 `CheckAllPracasRetiradas` | ✅ | `NOT EXISTS` |
| 5.14 `PayloadLimit` | ✅ | middleware global removido; `MaxBytesReader` por handler |
| 5.15 CORS credentials | ✅ | header também nas respostas reais |
| 5.16 `AuthorizeLojaRead` e loja inativa | ✅ | decisão: escopo puro; atividade validada em `AuthorizePainelRead`/`CanOperarPraca` (teste) |
| 5.17 Observabilidade | ✅ | `/metrics` (Prometheus) + dashboard Grafana e alertas em `observability/`; `METRICS_TOKEN` opcional |
| 5.18 Auditoria | ✅ | tabela `audit_logs` + `internal/audit` (login/logout, cancelamento, loja/praça/usuário) |
| 5.19 OpenAPI | ✅ | `api/openapi.yaml` embutido, servido em `/openapi.yaml` + `/docs` |
| 5.20 Testes E2E | ✅ | Playwright em `e2e/`; fluxo login→dashboard→operação→painel SSE→histórico |
| 5.21 Load testing | ✅ | k6 em `loadtest/`; 100 VUs/5min (API+SSE), p95 6,5ms / p99 10,5ms, 0% erro |
| 5.22 Coluna `sequencia` | ✅ | migration `000012` + `GetNextSenhaNumberTyped` |
| 5.23 `ListTickets` total | ✅ | migration `000013` (índice de paginação + parcial de ABERTO) |
| 5.24 SSE re-auth 15s | ✅ | heartbeat/re-auth de 60s |
| 5.25 Status `PRONTO` | ✅ | modelo documentado: `pronto` grava `CHAMADO`; `PRONTO` nunca é persistido (teste) |
| 5.26 Reabrir `FINALIZADO` | ✅ | regra de negócio documentada no código: rechamar no mesmo dia reabre |
| 5.27 Fallback não transacional | ✅ | `CreateTicket` usa `txBeginner`/`txQueries`; fallback removido |
| 5.28 Validações de entrada | ✅ | limites de `nome`/`codigo` de loja e `start_date <= end_date` (400 com mensagem) |
| 5.29 nginx | ✅ | `Origin` hardcoded removido; `X-Forwarded-Host` = `$host`; WebSocket preservado |
| 5.30 `compose.local` com `ENV=production` | ✅ | decisão: stack de validação de produção, documentado no README |
| 5.31 `bin/api` rastreado | ✅ | não está no `git ls-files` |
| 5.32 `admin.html`/`painel.html` | ✅ | rota `/admin` e HTML embutido removidos (UI Next cobre tudo) |
| 5.33 Watchtower | ✅ | restrito por label (api/web) + janela diária 03:00; sem `INCLUDE_STOPPED` |
| 5.34 `Makefile` migrate | ✅ | usa `DATABASE_URL` do ambiente com fallback para `.env` |
| 5.35 UI/UX padronizada | ✅ | `PageHeader`/`StatCard`/`Modal`/`Feedback` aplicados em dashboard, praças, usuários e operação |
| 5.36 Fluxo do usuário PAINEL | ✅ | login e `/dashboard` encaminham para `/painel` → painel público da loja vinculada |
| 5.37 Painel público para TV | ✅ | títulos brancos/uppercase com sombra, escala em `clamp()`, fontes via CSP e horários no fuso da operação |
| 5.38 Editar empresa | ✅ | `PATCH /api/v1/empresas/{id}` aceita nome/CNPJ/ativo; botão "Editar" na área `/plataforma` |
| 5.39 Perfil do super-admin | ✅ | card "Meu perfil" em `/plataforma` (nome, e-mail e senha) |
| 5.40 Empresa da plataforma oculta | ✅ | `GET /api/v1/empresas` exclui a empresa do próprio super-admin; lista fica só com os tenants gerenciados |
| 5.41 Editar admin da empresa | ✅ | modal de edição da empresa também edita nome/e-mail/senha do administrador (`GET/PATCH /api/v1/empresas/{id}/admin`) |
| 5.42 E2E independente do seed | ✅ | cada spec provisiona empresa+admin+loja+praça via API e desativa ao final; 4/4 verde com banco sem dados de demo |
| 5.43 Suítes de integração restauradas | ✅ | `auth`/`handler` voltaram a passar: papéis fixos vêm do trigger (000016) e `sequencia` é preenchida (000012) |
| 5.44 CI (GitHub Actions) | ✅ | `.github/workflows/ci.yml`: backend, integração (Postgres descartável), web e stack (E2E + k6 smoke) |
| 5.45 Alertmanager | ✅ | entrega dos alertas com agrupamento/deduplicação/inibição; webhook plugável + e-mail opt-in por env |
| 5.46 TTL do seq SSE no Redis | ✅ | `INCR` + `PEXPIRE` atômicos (`SSE_SEQ_TTL`, default 24h); painel ressincroniza se o seq reiniciar |
| 5.47 Filtro de empresas inativas | ✅ | `/plataforma` oculta inativas por padrão; toggle "Mostrar inativas (N)" revela |
| 5.48 Sidebar com "Sair" fixo | ✅ | sidebar em `h-screen` + `sticky`, nav com scroll próprio e rodapé sempre visível |
| 5.49 Criar usuário em modal | ✅ | um único "Novo usuário" com seletor de papel (Operador/Painel); formulários inline removidos |
| 5.50 Super-admin fora de `/dashboard` | ✅ | `is_platform_admin` é redirecionado para `/plataforma` (sem lojas no escopo, a tela de usuários não carregava praças) |
| 5.51 Painel sem badge "CP" | ✅ | cabeçalho do painel público mostra só o nome da loja |
| 5.52 Tela de operar praça | ✅ | praça em destaque, input sempre focado (Enter para chamar) e cards mais legíveis |
| 5.53 E2E de criação de usuário pela UI | ✅ | `usuario.spec.ts` cria operador pelo modal, valida a lista e o login em `/operacao`; 5/5 specs |
| 5.54 Export CSV do histórico | ✅ | botão "Exportar CSV" na operação; rota Next repassa o token e formata horários no fuso da operação |
| 5.55 Excluir empresa (hard delete) | ✅ | `DELETE /api/v1/empresas/{id}` (super-admin), bloqueia plataforma e lojas ativas, modal com confirmação por nome |
| 5.56 Métricas por loja | ✅ | `loja_id` em `tickets_created_total` e `sse_clients`; painéis "por loja" e "top 5 lojas" no Grafana |
| 5.57 Badge de CI no README | ✅ | badge do workflow `ci.yml` (branch `master`) no topo do README |
| 5.58 Política de senha curta | ✅ | usuários de tenant aceitam 6+ bytes (PIN de 6 dígitos); super-admin mantém 12+ |
| 5.59 Deploy de produção (Oracle/Ubuntu) | ✅ | `Dockerfile.migrate` com Go, `limit_conn_zone` no contexto http, entrypoint gera certificado self-signed e compose monta só `chamada-pracas.conf` |

#### Próximos passos sugeridos (menor risco / maior ganho)
Backlog concluído. Próximas frentes possíveis: rotação de segredos (ação operacional da 5.5), `git filter-repo` no histórico, renomear `master` → `main` e canal real do Alertmanager em produção.

### 2.9 Correção de hidratação via nginx (não regredir)

Sintoma: criar/editar/excluir lojas e praças "não fazia nada" quando o app era acessado por `https://localhost:8443`, embora funcionasse em `http://localhost:3000`.

Causa: o `location /` do nginx não encaminhava `Upgrade`/`Connection`, então o handshake do WebSocket do HMR do Next.js falhava (`/_next/hmr` → 404) e o bundle cliente **nunca hidratava** a página — nenhum `onClick`/`onSubmit` era anexado. Além disso, `proxy_set_header X-Nextjs-Data 1` era injetado em toda navegação de documento.

Correção aplicada:
- [`nginx/nginx.conf`](../nginx/nginx.conf): `map $http_upgrade $connection_upgrade`.
- [`nginx/conf.d/local.conf`](../nginx/conf.d/local.conf) e [`nginx/conf.d/chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf): `proxy_http_version 1.1` + `Upgrade`/`Connection` + timeouts longos; remoção do `X-Nextjs-Data`.
- [`nginx/conf.d/chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf): headers de segurança (CSP etc.) repostos no `location` de assets estáticos, pois `add_header` em location aninhada substitui os herdados.

Regra: qualquer alteração no proxy do Next.js deve preservar o upgrade de WebSocket e não injetar headers internos do Next em navegações de documento.

**Segunda armadilha (2026-11-28):** `X-Forwarded-Host` precisa incluir a porta (`$http_host`), não `$host`. O Next 16 compara `x-forwarded-host` com o `Origin` das Server Actions; com `$host` o valor vira `localhost` e o `Origin` é `localhost:8443`, então o login falha com `Invalid Server Actions request` (500). Sintoma: página de login renderiza, mas o POST do formulário retorna 500 e o log do `web` mostra `` `x-forwarded-host` header with value `localhost` does not match `origin` header with value `localhost:8443` ``.

### 2.10 Sessão 2026-11-28 — Sprints C/D

#### 5.12 `proxy.ts` ✅
- `web/src/middleware.ts` → [`web/src/proxy.ts`](../web/src/proxy.ts) exportando `proxy` (Next 16). Guard continua redirecionando `/dashboard` sem cookie para `/` (validado: 307 → `/`).

#### 5.28 Validações de entrada ✅
- [`internal/handler/loja.go`](../internal/handler/loja.go): `validateLojaInput` limita `nome` (255) e `codigo` (50), alinhado ao schema; 400 com mensagem clara em `CreateLoja`/`UpdateLoja`.
- [`internal/handler/ticket.go`](../internal/handler/ticket.go): `GetTicketHistoryByPraca` rejeita data malformada e `start_date > end_date` (400).
- Testes: [`internal/handler/input_validation_test.go`](../internal/handler/input_validation_test.go).

#### 5.29 nginx ✅
- [`nginx/conf.d/local.conf`](../nginx/conf.d/local.conf): removido `proxy_set_header Origin https://localhost:8443`; `X-Forwarded-Host` passa a usar `$http_host` (com porta, exigido pelas Server Actions) e `X-Forwarded-Port` usa `$server_port`.
- `proxy_http_version 1.1` + `Upgrade`/`Connection` preservados (seção 2.9); `X-Nextjs-Data` continua ausente.

#### 5.24 SSE re-auth ✅
- [`internal/handler/publico.go`](../internal/handler/publico.go): `heartbeatTicker` de 60s; sessão revogada encerra o stream em até 60s.

#### 5.23 Índices de tickets ✅
- [`migrations/000013_add_tickets_list_indexes.sql`](../migrations/000013_add_tickets_list_indexes.sql): `idx_tickets_loja_criado_em` (paginação sem sort) e `idx_tickets_loja_aberto` (parcial `status = 'ABERTO'`).

#### Correções encontradas na validação manual
- **`CallTicketForPraca` sem `sequencia`** ([`internal/handler/ticket.go`](../internal/handler/ticket.go)): o INSERT de ticket criado pelo fluxo "chamar" não preenchia `sequencia`, que é `NOT NULL` desde a migration `000012`. Resultado: `500` com `null value in column "sequencia"` no primeiro "chamar" de um número novo. Agora a sequência é calculada dentro da transação sob o mesmo `pg_advisory_xact_lock` por loja+dia usado em `CreateTicket`. Teste de integração de cancelamento também passou a preencher a coluna.
- **`X-Forwarded-Host` sem porta** (ver seção 2.9): quebrava o login via Server Actions.
- **Histórico de chamadas vazio à noite** ([`web/src/lib/date.ts`](../web/src/lib/date.ts)): o painel de operação inicializava `start_date`/`end_date` com `new Date().toISOString()`, que é UTC. Entre 21:00 e 00:00 em `America/Sao_Paulo` o navegador já aponta para o dia seguinte, enquanto `data_referencia` dos tickets é o dia local — a consulta voltava `[]`. Agora as datas usam `todayInOperationTimezone()` (mesmo fuso do `APP_TIMEZONE`) e `formatDateOnly()` evita o deslocamento de um dia ao exibir `YYYY-MM-DD`.

### 2.11 Sessão 2026-11-28 (continuação) — fechamento do Sprint C e OpenAPI

#### 5.8 N+1 de autorização ✅
- [`internal/auth/authorization.go`](../internal/auth/authorization.go): `PracaAccessBatch` + `LoadPracaAccessBatch` carregam usuário e permissões uma vez; `Evaluate` aplica a mesma política de `CanOperarPraca` (que agora delega para o batch) com lojas/empresas memorizadas por ID.
- [`internal/handler/praca.go`](../internal/handler/praca.go): `ListMinhasPracasOperacionais` passou de ~5 queries por praça para 1 (usuário) + 1 (permissões) + 1 por loja distinta.
- Teste: [`internal/handler/praca_operacional_batch_test.go`](../internal/handler/praca_operacional_batch_test.go) prova a contagem de queries.

#### 5.27 Fallback não transacional ✅
- `CreateTicket` usa `txBeginner`/`txQueries` (mesmo protocolo de `withTicketTx`); o caminho sem transação e `generateNextSenha` foram removidos.
- `ticketTxQuerier` ganhou `AcquireSenhaGenerationLock`, `GetNextSenhaNumberTyped`, `CreateTicket` e `CreateTicketPraca`; a query `AcquireSenhaGenerationLock` foi adicionada a [`queries/ticket.sql`](../queries/ticket.sql).

#### 5.16 / 5.25 / 5.26 / 5.30 Decisões ✅
- **5.16**: `AuthorizeLojaRead` valida apenas escopo/empresa; atividade é exigida em `AuthorizePainelRead`, `CanOperarPraca` e handlers de escrita. Teste em [`internal/auth/authorization_activity_test.go`](../internal/auth/authorization_activity_test.go).
- **5.25**: `pronto` grava `CHAMADO` (com `pronto_em`/`chamado_em`); `PRONTO` permanece no `CHECK` por compatibilidade e nunca é persistido. Teste em [`internal/handler/ticket_state_model_test.go`](../internal/handler/ticket_state_model_test.go).
- **5.26**: rechamar ticket `FINALIZADO` no mesmo dia reabre o ticket — regra documentada no código.
- **5.30**: `docker-compose.local.yml` é o stack de validação de produção (`ENV=production`, imagens finais); documentado no cabeçalho do compose e no README.

#### 5.19 OpenAPI ✅
- [`api/openapi.yaml`](../api/openapi.yaml) cobre auth, lojas, praças, tickets, operação, painel e ops; embutido via [`api/api.go`](../api/api.go) e servido em `GET /openapi.yaml`.
- `GET /docs` ([`internal/handler/docs.go`](../internal/handler/docs.go)) lista os endpoints sem CDN (compatível com a CSP). Ambos roteados no nginx.

#### 5.32/5.33/5.34 Limpeza ✅
- Removidos `internal/handler/admin_page.go`, `static/admin.html`, `static/painel.html` e a rota `/admin` (`/admin` → 404). Teste de regressão em [`internal/handler/legacy_routes_test.go`](../internal/handler/legacy_routes_test.go).
- [`docker-compose.prod.yml`](../docker-compose.prod.yml): Watchtower restrito por label (`api`/`web`), janela diária 03:00 (`America/Sao_Paulo`), sem `WATCHTOWER_INCLUDE_STOPPED`.
- [`Makefile`](../Makefile): `migrate-up`/`migrate-down` usam `DATABASE_URL` do ambiente com fallback para `.env`.

#### 5.17 Métricas Prometheus ✅
- [`internal/metrics/metrics.go`](../internal/metrics/metrics.go): registry próprio + coletores Go/processo; `chamada_pracas_http_requests_total`, `chamada_pracas_http_request_duration_seconds`, `chamada_pracas_sse_clients`, `chamada_pracas_sse_events_delivered_total`, `chamada_pracas_tickets_created_total`.
- `/metrics` exposto em [`cmd/api/main.go`](../cmd/api/main.go) e roteado no nginx; protegido por `METRICS_TOKEN` (Bearer) quando definido.

#### 5.18 Auditoria ✅
- [`migrations/000014_create_audit_logs.sql`](../migrations/000014_create_audit_logs.sql) + [`internal/audit/audit.go`](../internal/audit/audit.go) (gravação assíncrona best-effort).
- Eventos: `login`, `login_falha`, `logout`, `ticket.cancelar`, `loja.criar`, `loja.desativar`, `praca.criar`, `praca.desativar`, `usuario.criar`, `usuario.atualizar`.

### 2.12 Sessão 2026-11-28 (continuação) — 5.7 SSE multi-instância

#### 5.7 SSE multi-instância ✅
- **Decisão**: Redis pub/sub (não sticky sessions). Sticky sessions não garantem o aceite: o painel e o operador podem cair em réplicas diferentes, e o evento publicado na réplica do operador nunca chegaria ao painel.
- [`internal/events/bus.go`](../internal/events/bus.go): interface `Bus` com `MemoryBus` (instância única, default) e `RedisBus` (multi-instância). O `RedisBus` atribui o `seq` por `INCR chamada_pracas:sse:seq:<loja>` e difunde o evento em `chamada_pracas:sse:events`; cada instância faz fan-out apenas para os assinantes locais da loja. O envelope carrega `origin` para a instância publicadora não entregar o próprio evento duas vezes.
- [`internal/events/events.go`](../internal/events/events.go): `EventHub` delega seq/distribuição ao `Bus`; `NewEventHub()` mantém o comportamento in-memory e `NewRedisEventHub(ctx, url)` habilita o modo distribuído. `CurrentSeq` lê o contador global (GET) com cache local como fallback.
- [`internal/config/config.go`](../internal/config/config.go): `REDIS_URL` (vazio = in-memory).
- [`cmd/api/main.go`](../cmd/api/main.go): cria o hub Redis quando `REDIS_URL` está definido e fecha o bus no shutdown.
- [`internal/handler/health.go`](../internal/handler/health.go): `/ready` faz `Ping` no bus (Redis quando configurado).
- Compose: serviço `redis` em dev (efêmero) e prod (AOF + volume `redis_data`); `REDIS_URL` no `api`.
- **Testes**: [`internal/events/bus_test.go`](../internal/events/bus_test.go) — `TestRedisBusDeliversAcrossInstances` (duas instâncias recebem o mesmo evento), `TestRedisBusCurrentSeqIsGlobal`, `TestRedisBusDoesNotDoubleDeliverOwnEvent`, `TestRedisBusSeqIsMonotonicAcrossInstances` e `TestRedisBusRealRedis` (gated por `TEST_REDIS_URL`, validado contra o Redis do stack de dev).

### 2.13 Sessão 2026-11-28 (continuação) — 5.20 Testes E2E

#### 5.20 Testes E2E (Playwright) ✅
- Projeto isolado em [`e2e/`](../e2e) (não interfere no build do Next): [`playwright.config.ts`](../e2e/playwright.config.ts) com `baseURL` `https://localhost:8443` e `ignoreHTTPSErrors: true` (cert self-signed).
- [`e2e/tests/flow.spec.ts`](../e2e/tests/flow.spec.ts): setup via API (login + descoberta de loja/praça demo + criação de comanda ABERTA, já que o seed não cria tickets) e fluxo completo na UI — login (Server Action) → dashboard → operação da praça → chamar comanda → painel público recebendo o evento via SSE → histórico.
- Aguarda o badge "Conectado" antes de preencher o formulário controlado (evita reset de hidratação).
- Execução: `cd e2e && npm install && npx playwright install chromium && npx playwright test`. Documentado em [`e2e/README.md`](../e2e/README.md).

### 2.14 Sessão 2026-11-28 (continuação) — 5.21 Load test

#### 5.21 Load testing (k6) ✅
- [`loadtest/k6.js`](../loadtest/k6.js): 100 VUs por 5 min — 50 VUs em leitura de API (lojas, praças, tickets, histórico) + 50 VUs em SSE (conexões mantidas por 30 s, com reconexão). Thresholds de p95/p99 e taxa de erro.
- Resultado (stack de dev, 1 réplica): **API p95 6,51 ms / p99 10,46 ms**, 0% de erro; **500 conexões SSE** mantidas, 0% de falha; ~49,7 req/s.
- Relatório e limites identificados em [`loadtest/REPORT.md`](../loadtest/REPORT.md). O `http_req_failed` global (3,24%) é só o timeout esperado do SSE; o cenário de API tem 0%.
- Execução: `k6 run --summary-export=loadtest/summary.json loadtest/k6.js` (smoke: `API_VUS=2 SSE_VUS=2 DURATION=10s`).

### 2.15 Sessão 2026-11-28 (continuação) — 5.17 evolução (observabilidade)

#### 5.17 evolução — dashboard Grafana e alertas ✅
- [`observability/prometheus/prometheus.yml`](../observability/prometheus/prometheus.yml): scrape de `api:8080/metrics` (com exemplo de `authorization` Bearer para `METRICS_TOKEN` em produção).
- [`observability/prometheus/alerts.yml`](../observability/prometheus/alerts.yml): `ChamadaPracasAPIDown`, `ChamadaPracasHighErrorRate` (5xx > 5%), `ChamadaPracasHighLatency` (p95 > 1s) e `ChamadaPracasSSEClientsDrop`.
- [`observability/grafana/dashboards/chamada-pracas.json`](../observability/grafana/dashboards/chamada-pracas.json): dashboard provisionado (RPS por status, p50/p95/p99, taxa 5xx, clientes SSE, eventos SSE/s, tickets/s, goroutines, memória).
- [`observability/docker-compose.observability.yml`](../observability/docker-compose.observability.yml): overlay com Prometheus (`:9090`) e Grafana (`:3001`, admin/admin).
- Validado no stack de dev: target `chamada-pracas-api` **UP**, 4 regras carregadas, dashboard provisionado e métricas consultáveis. Documentado em [`observability/README.md`](../observability/README.md).

### 2.16 Sessão 2026-11-28 (continuação) — Super-admin de plataforma

#### Super-admin de plataforma (cross-tenant) ✅
- **Modelo**: flag `usuarios.is_platform_admin` (migration `000015`). O super-admin cria empresas e o admin de cada empresa; o admin da empresa gerencia lojas/praças/usuários no `/dashboard`.
- **Autorização**: `AuthorizePlatformAdmin` ([`internal/auth/authorization.go`](../internal/auth/authorization.go)) — único perfil autorizado a criar/listar/ativar empresas. `CreateEmpresa`/`ListEmpresas` deixaram de exigir `empresa.gerenciar` de tenant.
- **Endpoint atômico**: `POST /api/v1/empresas/com-admin` ([`internal/handler/empresa.go`](../internal/handler/empresa.go)) cria empresa + admin (papel ADMIN global) em uma transação. `PATCH /api/v1/empresas/{id}` ativa/desativa.
- **Me**: `is_platform_admin` exposto em `/api/v1/me` e no login.
- **Seed**: o admin demo é marcado como super-admin.
- **Frontend**: área [`/plataforma`](../web/src/app/plataforma/page.tsx) com lista de empresas, cards de resumo, criação (empresa + admin) e ativação/desativação; item "Plataforma" no [`SidebarNav`](../web/src/components/dashboard/SidebarNav.tsx) visível só para super-admin.
- **Menu do super-admin**: o login de um `is_platform_admin` cai em `/plataforma` e o `SidebarNav` mostra **apenas** "Plataforma" (sem Lojas/Usuários/Operação/Painel), pois esse perfil gerencia empresas, não lojas/praças. `is_platform_admin` passou a ser exposto também na resposta de login ([`internal/handler/auth.go`](../internal/handler/auth.go)).
- **Correções encontradas**:
  - `isValidCNPJ` usava backreference `\1` (não suportado pelo RE2) e estourava em runtime; trocado por comparação direta + teste [`empresa_cnpj_test.go`](../internal/handler/empresa_cnpj_test.go).
  - A função do trigger `create_empresa_fixed_roles` em alguns ambientes criava só OPERADOR/PAINEL; migration `000016` recria com ADMIN + backfill.
- **Testes**: `TestAuthorizePlatformAdmin` (auth) e E2E [`e2e/tests/plataforma.spec.ts`](../e2e/tests/plataforma.spec.ts) (super-admin cria empresa+admin pela UI).

### 2.17 Sessão 2026-11-28 (continuação) — UI/UX padronizada e fluxo do usuário PAINEL

#### 5.35 UI/UX padronizada ✅
- **Objetivo**: aplicar o padrão visual da área `/plataforma` (cards de resumo, estados vazios, feedback inline, tabelas responsivas) às telas internas.
- **Primitivas criadas** em [`web/src/components/ui/`](../web/src/components/ui):
  - [`page-header.tsx`](../web/src/components/ui/page-header.tsx) — sobrancelha, título, descrição, metadados e ações.
  - [`stat-card.tsx`](../web/src/components/ui/stat-card.tsx) — `StatCard` + `StatGrid` (ícone, número, rótulo, tom).
  - [`feedback.tsx`](../web/src/components/ui/feedback.tsx) — `SuccessAlert`/`ErrorAlert` com `role="status"`/`role="alert"`.
  - [`modal.tsx`](../web/src/components/ui/modal.tsx) — overlay + painel com fechamento por Esc/clique/botão.
- **Telas atualizadas**:
  - [`/dashboard`](../web/src/app/dashboard/page.tsx) + [`LojasList`](../web/src/components/dashboard/LojasList.tsx): header, cards (lojas/ativas/inativas), tabela responsiva e modal de edição.
  - [`/dashboard/lojas/[lojaId]/pracas`](../web/src/app/dashboard/lojas/[lojaId]/pracas/page.tsx) + [`PracasList`](../web/src/components/dashboard/PracasList.tsx): header com código/status, cards, cor da praça na tabela e modal de edição.
  - [`/dashboard/usuarios`](../web/src/app/dashboard/usuarios/page.tsx) + [`OperadoresAdmin`](../web/src/components/dashboard/OperadoresAdmin.tsx) + [`PainelViewerAdmin`](../web/src/components/dashboard/PainelViewerAdmin.tsx): header, cards (usuários/ativos/operadores/painéis) e seções em `Card`.
  - [`/operacao`](../web/src/app/operacao/page.tsx): header, cards (praças/lojas), grid de praças com cor e `EmptyState`.
  - [`EmpresasAdmin`](../web/src/components/plataforma/EmpresasAdmin.tsx) passou a usar as mesmas primitivas (referência única).
- **Token**: adicionado `--color-text-tertiary` em [`globals.css`](../web/src/app/globals.css) (usado por textos auxiliares).
- **Acessibilidade**: `aria-label` nos botões de ícone, `role` nos feedbacks, `aria-modal`/`aria-label` no modal e fechamento por Esc.
- **Estado vazio de lojas**: o botão "Criar primeira loja" agora abre o modal de cadastro (`/dashboard?nova=1` → `CreateLojaForm` com `initialOpen`), em vez de apenas recarregar a página.

#### 5.36 Fluxo do usuário "somente painel" ✅
- **Problema**: usuário com apenas `painel.visualizar` caía em `/dashboard` vazio.
- **Decisão**: encaminhar para o painel público da loja vinculada.
- **Implementado**:
  - [`web/src/lib/auth/actions.ts`](../web/src/lib/auth/actions.ts): login redireciona gestores → `/dashboard`, operadores (`ticket.operar`) → `/operacao` e somente painel → `/painel`.
  - [`web/src/app/dashboard/page.tsx`](../web/src/app/dashboard/page.tsx): quem não gerencia lojas/praças/usuários é encaminhado para `/operacao` ou `/painel`.
  - [`web/src/app/painel/page.tsx`](../web/src/app/painel/page.tsx): redireciona para `/publico/painel/{lojaId}`; sem loja vinculada mostra mensagem (evita loop com `/dashboard`).
  - [`SidebarNav`](../web/src/components/dashboard/SidebarNav.tsx): itens "Operação" (`ticket.operar`) e "Painel" (`painel.visualizar` + loja vinculada).
- **Teste**: [`e2e/tests/painel.spec.ts`](../e2e/tests/painel.spec.ts) — cria um usuário PAINEL via API, loga pela UI e valida o redirect para `/publico/painel/{lojaId}` (e que `/dashboard` devolve para o painel).

### 2.18 Sessão 2026-11-28 (continuação) — Painel público para TV

#### 5.37 Painel público otimizado para TV ✅
- **Problema**: os títulos dos cards saíam **pretos** (o seletor global `h1..h6`, sem layer, vencia `text-white`) e o painel era pequeno para exibição em TV.
- **Correção de CSS** ([`globals.css`](../web/src/app/globals.css)): estilos base movidos para `@layer base` e removido o `color` do seletor de headings (herda do `body`), permitindo que utilities como `text-white` vençam.
- **Títulos dos cards** ([`PublicPanelClient`](../web/src/components/public/PublicPanelClient.tsx)): brancos, `uppercase`, `font-extrabold` e `text-shadow` cinza (`rgba(71,85,105,0.75)`).
- **Escala para TV**: tamanhos com `clamp()` (título da loja, títulos das praças, números das senhas, badge CHAMADO, relógio e rodapé), grid `minmax(340px,1fr)` e mais espaçamento.
- **Cabeçalho compacto**: removida a sobrancelha "Chamada de Praças"; fica só o nome do restaurante (uppercase, com sombra cinza), menor, para não competir com os cards.
- **Duas colunas por praça**: os tickets preenchem a coluna esquerda de cima para baixo e só então a direita (`grid-auto-flow: column` com `gridTemplateRows` calculado), dobrando a capacidade sem aumentar a altura.
- **Ticket compacto**: número à esquerda e badge `CHAMADO` à direita na mesma linha, com o horário abaixo — card mais largo e mais baixo; tamanho do número adaptativo (até 4 grandes; 5–8 médios; 9+ menores).
- **Fuso/hidratação**: `formatTimeInOperationTimezone()` em [`web/src/lib/date.ts`](../web/src/lib/date.ts) formata horários no fuso da operação (evita divergência SSR/cliente e hydration mismatch); usado no painel e na operação.
- **Fontes**: CSP de `font-src` passou a permitir `https://fonts.gstatic.com` ([`local.conf`](../nginx/conf.d/local.conf), [`chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf)) e a URL do Open Sans foi atualizada (v44), corrigindo o 404 e aplicando Poppins/Open Sans.
- **Validação**: screenshot em 1920×1080 sem erros de console; E2E 4/4.

### 2.19 Sessão 2026-11-28 (continuação) — Edição de empresa e perfil do super-admin

#### 5.38 Editar empresa ✅
- **Backend**: `PATCH /api/v1/empresas/{id}` ([`internal/handler/empresa.go`](../internal/handler/empresa.go)) passou a aceitar `nome`, `cnpj` e `ativo` (todos opcionais, campos ausentes preservados), com validação de CNPJ, conflito 409 e auditoria `empresa.atualizar`.
- **Frontend**: botão "Editar" em cada linha da tabela de empresas ([`EmpresasAdmin`](../web/src/components/plataforma/EmpresasAdmin.tsx)) abre um modal com nome/CNPJ; atualização otimista do estado.
- **Administrador da empresa**: o mesmo modal carrega o admin (papel ADMIN global) via `GET /api/v1/empresas/{id}/admin` e permite editar nome/e-mail/senha via `PATCH /api/v1/empresas/{id}/admin` (ambos exigem `AuthorizePlatformAdmin`; a senha só muda quando informada).

#### 5.39 Perfil do super-admin ✅
- **Frontend**: card "Meu perfil (super-admin)" em [`/plataforma`](../web/src/app/plataforma/page.tsx) ([`PerfilSuperAdmin`](../web/src/components/plataforma/PerfilSuperAdmin.tsx)) para editar nome, e-mail e senha do próprio super-admin (reusa `PATCH /api/v1/usuarios/{id}`).

#### Super-admin `agenor@intelligate.com.br` ✅
- O seed ([`cmd/seed/main.go`](../cmd/seed/main.go)) garante dois super-admins de dev: `admin@demo.chamada-pracas.local` e `agenor@intelligate.com.br`. Contas já existentes em outra empresa recebem apenas `is_platform_admin = true` + papel ADMIN da própria empresa (senha preservada); a conta demo tem a senha redefinida por `DEV_SEED_ADMIN_PASSWORD`.
- **Teste**: E2E [`plataforma.spec.ts`](../e2e/tests/plataforma.spec.ts) cobre a edição da empresa e a presença do card de perfil.

#### 5.40 Empresa da plataforma oculta ✅
- `GET /api/v1/empresas` ([`internal/handler/empresa.go`](../internal/handler/empresa.go)) passou a **excluir a empresa do próprio super-admin** (o tenant da plataforma). O super-admin gerencia os outros tenants; a lista fica vazia quando não há empresas cadastradas.
- **Reset do ambiente de dev (2026-11-28)**: banco limpo para testes do zero — 0 lojas/praças/tickets e 0 empresas gerenciadas. A empresa dos super-admins foi renomeada para "Plataforma" e mantém apenas `admin@demo.chamada-pracas.local` e `agenor@intelligate.com.br` (ambos `is_platform_admin`).
- Para restaurar os dados de demo/E2E, rode o seed (recria `LOJA01`/`Bebidas`/`Cozinha` sob a empresa "Plataforma").

### 2.20 Sessão 2026-11-28 (continuação) — E2E independente do seed

#### 5.42 E2E independente do seed ✅
- **Problema**: `flow`/`operador`/`painel` dependiam da loja demo (`LOJA01`/`Bebidas`) criada pelo seed; sem re-seed a suíte falhava.
- **Solução**: [`e2e/tests/support/tenant.ts`](../e2e/tests/support/tenant.ts) provisiona um tenant isolado por spec via API — `POST /api/v1/empresas/com-admin` (empresa + admin) → login do admin do tenant → `POST /api/v1/lojas` → `POST /api/v1/lojas/{id}/pracas`. CNPJ, e-mail e código da loja são únicos por execução.
- **Limpeza**: `cleanupTenant` cancela as comandas, desativa a praça (`PATCH ativa=false`, porque o `DELETE` recusa com `ticket_pracas` ativo), desativa a loja (`DELETE` = soft delete) e desativa a empresa (`PATCH ativo=false`). É best-effort: falhas viram warning e não mascaram o resultado.
- **Plataforma**: [`plataforma.spec.ts`](../e2e/tests/plataforma.spec.ts) continua criando a empresa pela UI e passou a desativá-la no `afterEach` (`deactivateEmpresaByCnpj`).
- **Resíduo**: a API não expõe hard delete de empresa; para limpar o banco de dev, [`scripts/cleanup-e2e-tenants.sh`](../scripts/cleanup-e2e-tenants.sh) (`--yes`) apaga as empresas `E2E ...`/`Empresa E2E ...` respeitando as FKs `RESTRICT`.
- **Validação**: `cd e2e && npx playwright test` → **4/4 verde** com o banco sem dados de demo (só a empresa "Plataforma" e os super-admins); após a execução, todas as empresas/lojas/praças criadas ficam inativas.

### 2.21 Sessão 2026-11-28 (continuação) — CI e suítes de integração

#### 5.44 CI (GitHub Actions) ✅
- [`/.github/workflows/ci.yml`](../.github/workflows/ci.yml) com quatro jobs:
  - **backend**: `go build ./...`, `go vet ./...`, `go test -race ./...`.
  - **integration**: Postgres 16 como service container, migrations com goose (`v3.29.0`) e `go test -race -p 1 ./...` com `TEST_DATABASE_URL` (os pacotes de integração compartilham o banco, então rodam em série).
  - **web**: `npm ci`, `npx tsc --noEmit`, `npm run lint`.
  - **stack**: `docker compose -f docker-compose.dev.yml up -d --build`, espera `/health`, migrations + seed, Playwright (4 specs) e k6 smoke (`API_VUS=2 SSE_VUS=2 DURATION=10s`); publica o relatório do Playwright e derruba o stack no final.
- `concurrency` cancela execuções antigas do mesmo ref; o job `stack` só roda depois de backend/integration/web.

#### 5.43 Suítes de integração restauradas ✅
- **Problema**: as suítes de integração estavam quebradas desde as migrations `000012`/`000016` e não eram executadas em CI.
  - `TestIntegrationSuite` (auth), `TestHTTPIntegrationSuite` e `TestTicketListIntegrationSuite` criavam o papel `ADMIN` manualmente, mas o trigger `create_empresa_fixed_roles` já o cria → `duplicate key ... papeis_empresa_id_nome_key`.
  - `TestTicketListIntegrationSuite` inseria tickets sem `sequencia` (NOT NULL e única por loja+dia) → `duplicate key ... idx_tickets_loja_data_sequencia`.
  - `TestTicketCancelIntegrationSuite` e `TestTicketListIntegrationSuite` usavam `UsuarioID` fictício nos claims; a autorização é resolvida no banco, então tudo retornava 403.
- **Correção**: papéis fixos passam a ser lidos do banco (não criados), `sequencia` é preenchida nos fixtures e cada suíte cria um usuário real com o papel `ADMIN` global (removido na limpeza, pois `usuarios.empresa_id` é FK `RESTRICT`).
- **Validação**: `./scripts/test-auth-integration.sh` → as 4 suítes **PASS** (auth, HTTP, listagem e cancelamento).

### 2.22 Sessão 2026-11-30 — Alertmanager

#### 5.45 Alertmanager ✅
- **Problema**: o Prometheus avaliava as 4 regras de [`alerts.yml`](../observability/prometheus/alerts.yml), mas os alertas só apareciam na UI de `:9090` — ninguém era notificado.
- **Solução**: serviço `alertmanager` no overlay ([`docker-compose.observability.yml`](../observability/docker-compose.observability.yml)) + bloco `alerting` em [`prometheus.yml`](../observability/prometheus/prometheus.yml) apontando para `alertmanager:9093`.
- **Config** ([`alertmanager/alertmanager.yml.tmpl`](../observability/alertmanager/alertmanager.yml.tmpl)): rota default `webhook`, rota `severity="critical"` → `webhook-critical` (repeat 1h), rota `notify="email"` → `email` (opt-in por label), `group_wait 30s`/`group_interval 5m`/`repeat_interval 4h` e inibição de sintomas quando `ChamadaPracasAPIDown` está disparado.
- **Env**: o Alertmanager não expande ambiente nativamente; [`alertmanager/entrypoint.sh`](../observability/alertmanager/entrypoint.sh) renderiza `${VAR}` (lista explícita, com escape para `sed`) e inicia o binário. Defaults de dev no compose apontam para o `webhook-sink` (`mendhak/http-https-echo`, `:8082`), que registra o payload de cada notificação.
- **Validação no stack de dev**:
  - `amtool check-config` → rota, 1 regra de inibição e 3 receivers válidos.
  - `GET /api/v1/alertmanagers` do Prometheus → `alertmanager:9093` ativo.
  - `amtool alert add TesteAlerta severity=warning` → `POST /alerts` no sink após 30s (group_wait).
  - `amtool alert add ChamadaPracasAPIDown severity=critical` → `POST /alerts-critical`; o alerta `ChamadaPracasHighErrorRate` ficou `inhibitedBy` o APIDown.
- **Produção**: exportar `ALERTMANAGER_WEBHOOK_URL`/`_CRITICAL_URL` e as variáveis SMTP; remover o `webhook-sink`. Documentado em [`observability/README.md`](../observability/README.md).

### 2.23 Sessão 2026-11-30 — TTL do seq SSE no Redis

#### 5.46 TTL das chaves `chamada_pracas:sse:seq:*` ✅
- **Problema**: o contador de seq por loja era criado com `INCR` e nunca expirava — uma chave por loja ficava no Redis para sempre (vazamento lento, sem limite por tenant).
- **Solução** ([`internal/events/bus.go`](../internal/events/bus.go)): script Lua com `INCR` + `PEXPIRE` na mesma operação atômica, renovando o TTL a cada evento (sliding). TTL configurável por `SSE_SEQ_TTL` (default 24h) em [`internal/config/config.go`](../internal/config/config.go) e repassado por `NewRedisEventHubWithSeqTTL` ([`internal/events/events.go`](../internal/events/events.go), [`cmd/api/main.go`](../cmd/api/main.go)).
- **Reset do seq**: se a chave expirar (loja ociosa), o contador reinicia em 1. O painel passou a tratar `seq` **menor** que o último como reset e ressincroniza via snapshot ([`PublicPanelClient.tsx`](../web/src/components/public/PublicPanelClient.tsx)); `seq` igual continua sendo ignorado como duplicata.
- **Testes**: `TestRedisBusSeqKeyHasTTL` e `TestRedisBusSeqKeyUsesDefaultTTL` (miniredis) + `TestLoadReadsSSESeqTTL` (config). Validado também contra o Redis real do stack de dev (`TEST_REDIS_URL`): chave criada com TTL ~24h e API logando `seq_ttl=86400000`.
- **Config**: `SSE_SEQ_TTL` documentado em [`.env.example`](../.env.example), [`.env.production.example`](../.env.production.example) e nos composes de dev/prod.

### 2.24 Sessão 2026-11-30 — Filtro de empresas inativas

#### 5.47 Filtro de empresas inativas na plataforma ✅
- **Problema**: a lista de `/plataforma` mostrava todas as empresas, incluindo as desativadas (e o resíduo de tenants criados pelos testes E2E), poluindo a visão do super-admin.
- **Solução** ([`EmpresasAdmin.tsx`](../web/src/components/plataforma/EmpresasAdmin.tsx)): as inativas ficam **ocultas por padrão**; o botão "Mostrar inativas (N)" (com `aria-pressed`) alterna a exibição. Os cards de resumo continuam contando todas.
- **Estados vazios**: "Nenhuma empresa cadastrada ainda" (lista vazia) e "Nenhuma empresa ativa" (só inativas, com dica do toggle).
- **Feedback**: ao desativar, a mensagem de sucesso orienta a usar o toggle para ver a empresa.
- **Teste**: [`plataforma.spec.ts`](../e2e/tests/plataforma.spec.ts) desativa a empresa criada, confirma que ela sai da lista e que o toggle a revela de novo.

### 2.25 Sessão 2026-11-30 — Sidebar com "Sair" fixo

#### 5.48 Botão "Sair" fixo no rodapé do sidebar ✅
- **Problema**: o `aside` usava `min-h-screen` dentro de um flex row, então ele esticava até a altura do conteúdo; o rodapé com "Sair" só aparecia rolando a página até o fim. O botão também era um `outline` genérico.
- **Solução** ([`SidebarNav.tsx`](../web/src/components/dashboard/SidebarNav.tsx)): `h-screen` + `sticky top-0` (altura da viewport), `nav` com `overflow-y-auto` (menus longos rolam dentro do sidebar) e rodapé com `mt-auto` — o "Sair" fica sempre visível.
- **Design**: nova variante `dangerGhost` em [`button.tsx`](../web/src/components/ui/button.tsx) — contorno neutro em repouso, vermelho no hover; aplicada no desktop e no drawer mobile.
- **Dev**: `devIndicators.position = "bottom-right"` em [`next.config.ts`](../web/next.config.ts) — o badge do Next ficava sobre o rodapé do sidebar.
- **Validação**: teste temporário com `toBeInViewport()` antes e depois de rolar a página (removido depois) + screenshot em 1280×720; Playwright 4/4.

### 2.26 Sessão 2026-11-30 — Criação de usuário em modal

#### 5.49 Criar usuário em modal ✅
- **Problema**: a página `/dashboard/usuarios` tinha dois formulários fixos ("Cadastrar operador" e "Acesso somente para visualizar o painel"), ocupando a tela inteira antes da lista.
- **Solução**: [`NovoUsuarioModal.tsx`](../web/src/components/dashboard/NovoUsuarioModal.tsx) concentra a criação — seletor de papel (Operador/Painel, com `aria-pressed`), nome/e-mail/senha/loja e, só para operador, as praças autorizadas. O botão "Novo usuário" fica no cabeçalho do card da lista.
- **Detalhes**: o modal é montado apenas quando aberto (estado limpo a cada abertura); o loading das praças é derivado do resultado por loja (sem `setState` síncrono em effect, respeitando `react-hooks/set-state-in-effect`); o submit chama `createOperadorAction` ou `createPainelViewerAction` conforme o papel.
- **Limpeza**: `OperadoresAdmin.tsx` e `PainelViewerAdmin.tsx` foram substituídos por [`UsuariosAdmin.tsx`](../web/src/components/dashboard/UsuariosAdmin.tsx) (lista + edição + modal).
- **Teste**: [`operador.spec.ts`](../e2e/tests/operador.spec.ts) valida que não há mais formulário fixo, que o modal abre com "Operador" selecionado e que fecha pelo "Cancelar".

### 2.27 Sessão 2026-11-30 — Super-admin fora das telas de tenant

#### 5.50 Super-admin redirecionado para `/plataforma` ✅
- **Sintoma**: ao abrir "Novo usuário" logado como super-admin, o modal não listava praças — a empresa "Plataforma" não tem lojas, então o escopo de gestão de usuários vem vazio.
- **Causa**: o super-admin tem papel ADMIN na empresa da plataforma, então passava pela checagem de `usuario.gerenciar` e acessava `/dashboard` e `/dashboard/usuarios` por URL direta (o menu já escondia esses itens).
- **Correção**: [`/dashboard`](../web/src/app/dashboard/page.tsx) e [`/dashboard/usuarios`](../web/src/app/dashboard/usuarios/page.tsx) redirecionam `is_platform_admin` para `/plataforma` — o super-admin gerencia empresas, não lojas/usuários de um tenant.
- **UX do modal**: sem lojas, a mensagem agora orienta e oferece "Ir para Lojas"; sem praças na loja escolhida, sugere trocar de loja ou cadastrar uma praça.
- **Validação**: teste temporário confirmando o redirect de `/dashboard` e `/dashboard/usuarios` para `/plataforma`; modal com tenant admin continua carregando as praças; Playwright 4/4.

### 2.28 Sessão 2026-11-30 — Ajustes visuais do painel

#### 5.51 Remover badge "CP" do painel público ✅
- **Problema**: o cabeçalho do painel exibia um quadrado verde com "CP" (iniciais de Chamada Praças) antes do nome do estabelecimento — sem significado para quem está no salão.
- **Solução** ([`PublicPanelClient.tsx`](../web/src/components/public/PublicPanelClient.tsx)): o badge foi removido; o cabeçalho mostra apenas o nome da loja (uppercase, com sombra), mantendo status "Ao vivo", relógio, tela cheia e sair.
- **Validação**: teste temporário garantindo que o texto "CP" não existe mais no painel + screenshot em 1280×720; Playwright 4/4.

### 2.36 Sessão 2026-12-01 — Correções para deploy de produção (Oracle Ampere/Ubuntu)

- **`X-Forwarded-Host` (armadilha 2)**: o `location /` sobrescrevia os `proxy_set_header` herdados do `server`, fazendo o Next receber `web_backend` e abortar as Server Actions (`Invalid Server Actions request`, 500). Agora `location /` repete `Host`/`X-Forwarded-Host` com `$http_host` (com porta) e `X-Forwarded-Port`.

#### 5.59 Ajustes de empacotamento/desktop ✅
- **`Dockerfile.migrate`**: o `go install` do goose falhava em `alpine` (sem Go). Agora é multi-stage (`golang:1.26-alpine` → `alpine:3.21`), copiando o binário `goose`.
- **nginx**: `limit_conn_zone` estava dentro do `server` (emerg). Movido para o contexto `http` em [`nginx/nginx.conf`](../nginx/nginx.conf).
- **Certificado SSL**: o `nginx:alpine` não tem `openssl` e o bind mount não atualizava containers já criados. Criado [`nginx/entrypoint.sh`](../nginx/entrypoint.sh) que instala `openssl` e gera um self-signed automático quando não há certificado.
- **Config de produção**: o compose montava `./nginx/conf.d` inteiro, incluindo o `local.conf` (dev) que aponta para `localhost.crt`/`localhost.key`. Agora monta apenas [`chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf).
- **Validação**: stack no servidor Oracle (Ampere 2 vCPU/12 GB) com `curl -sk https://localhost/health` e `/ready` retornando 200.

### 2.35 Sessão 2026-12-01 — Política de senha curta para usuários de tenant

#### 5.58 Senha de 6 dígitos para usuários de tenant ✅
- **Decisão de produto**: usuários de tenant (ADMIN, OPERADOR e PAINEL) podem usar senha de 6 a 72 bytes — na prática um PIN de 6 dígitos para operar no salão. O super-admin de plataforma (cross-tenant) mantém o mínimo forte de 12 bytes.
- **Justificativa**: o operador não tem responsabilidade financeira e o espaço reduzido é compensado pelo lockout progressivo do login (5 falhas = 5 min, 10 = 15 min, 15+ = 30 min) e pelo rate limit por IP (10/min).
- **Backend**: [`password.go`](../internal/handler/password.go) centraliza `validateTenantPassword` (6–72), `validatePlatformPassword` (12–72) e `validatePasswordForUser` (escolhe pelo `IsPlatformAdmin` do alvo). Aplicado em `CreateOperador`, `CreatePainelViewer`, `CreateUsuario`, `UpdateUsuarioAdmin` (após carregar o alvo), `CreateEmpresaComAdmin` e `UpdateEmpresaAdmin`.
- **Frontend**: `minLength` 6 e dica "Mínimo de 6 caracteres (ex.: PIN de 6 dígitos)" em [`NovoUsuarioModal`](../web/src/components/dashboard/NovoUsuarioModal.tsx), [`UsuariosAdmin`](../web/src/components/dashboard/UsuariosAdmin.tsx) e [`EmpresasAdmin`](../web/src/components/plataforma/EmpresasAdmin.tsx); o perfil do super-admin ([`PerfilSuperAdmin`](../web/src/components/plataforma/PerfilSuperAdmin.tsx)) continua com 12.
- **Validação no servidor do Next** ([`usuarios.ts`](../web/src/lib/api/usuarios.ts)): a camada `server-only` também checava 12 bytes e bloqueava antes de chamar a API — passou a aceitar 6 (`createPainelViewer` e `updateUsuario`), com `senhaMinima` configurável para o perfil do super-admin (12). A mensagem genérica de 400 em [`lojas.ts`](../web/src/lib/api/lojas.ts) deixou de dizer "identificador inválido" e passou a "Dados inválidos para <recurso>. Confira os campos.".
- **Testes**: [`password_test.go`](../internal/handler/password_test.go) cobre 6/5/73 bytes e a distinção tenant × plataforma; [`usuario.spec.ts`](../e2e/tests/usuario.spec.ts) cria o operador pelo modal com PIN `123456`, loga com ele e valida que o formulário de edição tem `minlength=6` (regressão do bloqueio de 12). Validação manual: `com-admin` com `123456` → 201 e login → 200; com `12345` → 400.

### 2.34 Sessão 2026-11-30 — Badge de CI no README

#### 5.57 Badge de CI ✅
- **Solução**: badge do GitHub Actions ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml)) no topo do [`README.md`](../README.md), apontando para a branch `master`.
- **Pendências operacionais** (fora do código): renomear `master` → `main` (exige atualizar o badge e o remote) e configurar um canal real do Alertmanager em produção (remover o `webhook-sink`).

### 2.33 Sessão 2026-11-30 — Métricas por loja

#### 5.56 Métricas por loja ✅
- **Problema**: `chamada_pracas_tickets_created_total` e `chamada_pracas_sse_clients` eram globais; não dava para ver qual loja puxa o volume nem quais painéis estão conectados.
- **Solução** ([`internal/metrics/metrics.go`](../internal/metrics/metrics.go)): as duas métricas viraram `CounterVec`/`GaugeVec` com label `loja_id` (cardinalidade baixa, uma série por loja). `TicketCreated(lojaID)`, `SSEClientConnected(lojaID)` e `SSEClientDisconnected(lojaID)` recebem o ID; as rotas HTTP continuam agregadas por padrão de rota (sem `loja_id`).
- **Chamadas**: [`ticket.go`](../internal/handler/ticket.go) (após o commit do ticket) e [`publico.go`](../internal/handler/publico.go) (conexão/desconexão do SSE).
- **Alertas** ([`alerts.yml`](../observability/prometheus/alerts.yml)): `ChamadaPracasSSEClientsDrop` passou a usar `delta(sum(chamada_pracas_sse_clients)[5m:])` para manter o alerta global (sem uma série por loja).
- **Grafana** ([`chamada-pracas.json`](../observability/grafana/dashboards/chamada-pracas.json)): painéis de SSE e tickets agora quebram por loja (`sum by (loja_id)`) e foram adicionados "Top 5 lojas por tickets/min" e "Top 5 lojas por clientes SSE".
- **Testes**: [`metrics_test.go`](../internal/metrics/metrics_test.go) valida as séries por `loja_id`; `promtool check rules` → 4 regras válidas; validado no stack de dev (`/metrics` expõe `{loja_id="..."}` para as duas métricas).

### 2.32 Sessão 2026-11-30 — Excluir empresa (hard delete)

#### 5.55 Excluir empresa com confirmação ✅
- **Problema**: a plataforma só ativava/desativava empresas; limpar tenants de teste exigia SQL manual (`scripts/cleanup-e2e-tenants.sh`).
- **Backend**: `DELETE /api/v1/empresas/{empresa_id}` ([`internal/handler/empresa.go`](../internal/handler/empresa.go)) restrito a `AuthorizePlatformAdmin`. Recusa a própria empresa da plataforma (409) e empresas com lojas ativas (409, é preciso desativá-las antes). A cascata roda em uma transação na ordem das FKs RESTRICT (ticket_pracas → tickets → usuario_pracas → usuario_papeis → sessoes → usuarios → pracas → lojas → papel_permissoes → papeis → empresas), a mesma de [`scripts/cleanup-e2e-tenants.sh`](../scripts/cleanup-e2e-tenants.sh). Auditoria `empresa.excluir`; resposta `204`.
- **Frontend**: botão "Excluir" (variante `dangerGhost`) em cada linha de [`EmpresasAdmin`](../web/src/components/plataforma/EmpresasAdmin.tsx) abre um modal que exige digitar o nome exato da empresa; o botão de confirmação fica desabilitado até o nome bater. A empresa sai da lista e o feedback confirma a exclusão.
- **Testes**:
  - Unitários ([`empresa_delete_test.go`](../internal/handler/empresa_delete_test.go)): não-super-admin → 403; empresa da plataforma → 409.
  - Integração ([`empresa_delete_integration_test.go`](../internal/handler/empresa_delete_integration_test.go)): loja ativa → 409; cascata remove empresa/loja/praça/usuário/ticket/ticket_praca; empresa da plataforma → 409. Adicionada ao [`scripts/test-auth-integration.sh`](../scripts/test-auth-integration.sh) (5ª suíte).
  - E2E ([`plataforma.spec.ts`](../e2e/tests/plataforma.spec.ts)): cria a empresa pela UI, desativa, exclui com confirmação por nome e valida que ela sai da lista.
- **Validação manual**: `DELETE` de empresa sem lojas → 204; `GET .../admin` depois → 404; `DELETE` da empresa da plataforma → 409.

### 2.31 Sessão 2026-11-30 — Export CSV do histórico de chamados

#### 5.54 Export CSV do histórico ✅
- **Problema**: o histórico da praça só existia na tela; não havia como levar o período filtrado para uma planilha.
- **Solução**: botão "Exportar CSV" na barra de filtros do histórico ([`ProductionDesk.tsx`](../web/src/components/dashboard/ProductionDesk.tsx)) apontando para a rota [`/operacao/lojas/{lojaId}/pracas/{pracaId}/historico/export`](../web/src/app/operacao/lojas/[lojaId]/pracas/[pracaId]/historico/export/route.ts).
- **Rota** (route handler do Next): valida `lojaId`/`pracaId` e as datas (`YYYY-MM-DD`, `start_date <= end_date`), lê o `access_token` do cookie e chama o endpoint JSON de histórico do backend — a autorização (empresa/loja/praça) continua sendo aplicada pelo Go. Erros do backend são propagados (401/403/404/400) e respostas inesperadas viram 502.
- **CSV**: cabeçalho `Senha,Status,Data,Chamado,Rechamado,Retirado`, escape RFC 4180, `Content-Type: text/csv; charset=utf-8` e `Content-Disposition: attachment`. Datas em `DD/MM/AAAA` e horários em `HH:MM:SS` no fuso da operação (`formatDateOnly`/`formatTimeInOperationTimezone`).
- **Teste**: [`flow.spec.ts`](../e2e/tests/flow.spec.ts) valida o download autenticado (cabeçalho + linha da comanda chamada) e que a rota protegida não entrega CSV sem sessão. `npx playwright test` → **5/5 verde**.

### 2.30 Sessão 2026-11-30 — E2E do fluxo de criação de usuário pela UI

#### 5.53 E2E de criação de usuário pela UI ✅
- **Problema**: o spec de operador só abria e fechava o modal "Novo usuário"; a criação real (papel + praça) e o login do usuário criado não eram exercitados.
- **Solução**: novo [`e2e/tests/usuario.spec.ts`](../e2e/tests/usuario.spec.ts) — provisiona o tenant via API, loga como admin do tenant, abre o modal, preenche nome/e-mail/senha, seleciona a loja e a praça, cria o operador e valida:
  - o modal fecha com o feedback "Operador … criado com acesso às praças selecionadas";
  - o usuário aparece na lista com o resumo "Operador · <loja> · 1 praça(s)";
  - o operador criado loga e é encaminhado para `/operacao`, vendo a praça autorizada.
- **Validação**: `cd e2e && npx playwright test` → **5/5 verde** (flow, operador, painel, plataforma e usuário).
- **Documentação**: [`e2e/README.md`](../e2e/README.md) atualizado com o novo fluxo e o spec.

### 2.29 Sessão 2026-11-30 — Melhorias na tela de operar praça

#### 5.52 Operação: hierarquia, foco e legibilidade ✅
- **Praça em destaque** ([`page.tsx`](../web/src/app/operacao/lojas/[lojaId]/pracas/[pracaId]/page.tsx)): a praça virou o `h1` (`text-4xl`) com a sobrancelha "Produção"; a loja ficou como linha secundária.
- **Input sempre focado** ([`ProductionDesk.tsx`](../web/src/components/dashboard/ProductionDesk.tsx)): `autoFocus` + `focusInput()` no mount, no `window.focus`, após cada ação (rechamar/retirada) e quando a chamada termina (o input fica `disabled` durante a requisição, então o foco é devolvido no efeito de `isSearching`). O operador digita a senha e aperta Enter sem clicar. O helper não rouba o foco de outros campos (ex.: datas do histórico).
- **Cards mais legíveis**: input maior (`h-16 text-2xl`) com dica "Digite a senha e pressione Enter"; número da comanda em `text-3xl`; "Retirada" passou de vermelho (`destructive`) para a nova variante `success` (verde) — vermelho sugeria ação destrutiva; ícone próprio (`ListOrdered`) no card de chamados para não repetir o sino do card de chamada.
- **Bug de hidratação corrigido**: o `Badge` (que renderiza `<div>`) estava dentro de um `<p>` no painel de status, gerando erro de nesting do React e perda de foco; virou `<div>`.
- **Validação**: teste temporário digitando sem clicar (antes e depois da chamada) + screenshot em 1280×900; Playwright 4/4.

### 2.37 Sessão 2026-12-04 — Roadmap de ondas e Onda 1 (partes 1 e 2)

- **Documento novo**: [`plans/roadmap-ondas-producao.md`](roadmap-ondas-producao.md) organiza as três ondas (produção confiável, escala/operação e produto) com problema, ação, arquivos, aceite e risco.
- **Limpeza**: removidos `{cmd/` (artefato acidental), SVGs padrão do Next sem uso, `internal/middleware/payload.go` + teste (código morto do item 5.14), `plans/handoff-proxima-janela.md`, `plans/plano-continuidade.md` e `cookies*.txt`.
- **Onda 1 implementada (parte 1)**:
  - **1.3 Healthcheck real**: flag `-healthcheck` no binário ([`cmd/api/main.go`](../cmd/api/main.go)), `healthcheck` nos serviços `api`/`web` do [`docker-compose.prod.yml`](../docker-compose.prod.yml) e `deploy.sh` validando `https://localhost/ready`.
  - **1.4/1.5 Manutenção**: pacote [`internal/maintenance`](../internal/maintenance/maintenance.go) limpa sessões expiradas e aplica retenção de `audit_logs` (`MAINTENANCE_INTERVAL`, `AUDIT_RETENTION`).
  - **1.9 IP confiável**: `getClientIP` prioriza `X-Real-IP` e usa o **último** `X-Forwarded-For` (o anexado pelo nginx), evitando bypass de rate limit/lockout por header forjado ([`internal/handler/auth.go`](../internal/handler/auth.go), [`internal/handler/audit.go`](../internal/handler/audit.go)).
  - **1.11/1.12**: `.env.production.example` alinhado ao código e serviço `migrate` em `profiles: ["migrate"]`.
- **Onda 1 implementada (parte 2)**:
  - **1.1 TLS**: domínio `pracas.intelligate.com.br` no nginx e no entrypoint (`CERT_DOMAIN`); criados [`scripts/issue-cert.sh`](../scripts/issue-cert.sh) (emissão inicial) e [`scripts/renew-cert.sh`](../scripts/renew-cert.sh) (renovação + reload do nginx).
  - **1.8 Alertas por e-mail**: o Alertmanager passou a usar `email` como receiver padrão ([`observability/alertmanager/alertmanager.yml.tmpl`](../observability/alertmanager/alertmanager.yml.tmpl)); webhooks ficaram opt-in por label.
  - **1.6 Backup offsite**: [`scripts/backup.sh`](../scripts/backup.sh) copia o dump para `BACKUP_REMOTE` via rclone quando configurado.
  - **1.2/1.11**: `METRICS_TOKEN`, `CERT_DOMAIN`, `CERTBOT_EMAIL`, SMTP e backup documentados no [`.env.production.example`](../.env.production.example).
- **Pendente na Onda 1**: definir `METRICS_TOKEN` (1.2), escolher o storage offsite (1.6), rotacionar segredos (1.7), configurar SMTP real (1.8) e revisar os rate limits × NAT (1.10).

---

## 3. Ambiente de desenvolvimento

### 3.1 Subir
```bash
docker compose -f docker-compose.dev.yml up -d --build
```

### 3.2 Migrations + seed
```bash
goose -dir migrations postgres "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable" up
DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='DevSenhaForte123' ENV=development go run ./cmd/seed
```

### 3.3 Acesso
- URL: `https://localhost:8443` (certificado self-signed).
- Login: `admin@demo.chamada-pracas.local` / `DevSenhaForte123`.
- API direta: `http://localhost:8081`.
- Web direto: `http://localhost:3000`.

### 3.4 Logs
```bash
docker compose -f docker-compose.dev.yml logs -f api
docker compose -f docker-compose.dev.yml logs -f web
```

### 3.5 Reset do banco de dev
```bash
docker compose -f docker-compose.dev.yml exec -T postgres psql -U postgres -d postgres -c "DROP DATABASE chamada_pracas WITH (FORCE);"
docker compose -f docker-compose.dev.yml exec -T postgres psql -U postgres -d postgres -c "CREATE DATABASE chamada_pracas;"
goose -dir migrations postgres "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable" up
DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='DevSenhaForte123' ENV=development go run ./cmd/seed
```

---

## 4. Regras de trabalho

1. **Não alterar produção.** Toda validação é no stack de dev.
2. **Não commitar segredos.** `.env`, `cookies*.txt`, `*.pem` não devem entrar no git.
3. **Migrations são aditivas.** Nunca editar migration já aplicada; criar nova.
4. **Manter o protocolo transacional de tickets** (`withTicketTx`, `FOR UPDATE`, eventos pós-commit).
5. **Toda mudança de autorização precisa de teste** (unitário ou integração).
6. **Rodar antes de entregar**:
   ```bash
   go build ./... && go vet ./... && go test -race ./...
   cd web && npx tsc --noEmit && npm run lint
   ```
7. **Definition of Done**: código + teste + validação manual no dev + documentação atualizada.

---

## 5. Backlog priorizado

### P0 — Segurança e produção

#### 5.1 Login multi-tenant ambíguo
- **Problema**: [`GetUsuarioByEmailOnly`](../queries/usuario.sql) busca por email sem `empresa_id`; o schema permite o mesmo email em empresas diferentes (`UNIQUE(empresa_id, email)`).
- **Decisão necessária**: (a) exigir identificador de empresa no login (slug/código) ou (b) tornar email globalmente único.
- **Sugestão**: opção (a) — adicionar `empresa_codigo` opcional no login; se houver mais de um usuário com o email, exigir o código. Manter compatibilidade quando o email é único.
- **Arquivos**: `queries/usuario.sql`, `internal/querier/usuario.sql.go` (via `sqlc generate`), `internal/handler/auth.go`, `web/src/components/login/LoginForm.tsx`, `web/src/lib/auth/server.ts`.
- **Aceite**: dois tenants com o mesmo email conseguem logar no tenant correto; email único continua logando sem campo extra; teste cobrindo os dois casos.

#### 5.2 `deploy.sh --migrate` quebrado
- **Problema**: [`scripts/deploy.sh`](../scripts/deploy.sh) roda `goose` dentro do container `api` (distroless, sem shell/goose).
- **Sugestão**: adicionar serviço `migrate` no `docker-compose.prod.yml` usando imagem com goose (ex.: `ghcr.io/kukymbr/goose-docker` ou `golang:1.26-alpine` com `go install`), com `depends_on: postgres healthy`, e chamar `docker compose run --rm migrate`.
- **Aceite**: `./scripts/deploy.sh --migrate` aplica migrations e falha com código != 0 em erro.

#### 5.3 Rate limiting e lockout no login
- **Problema**: [`Login`](../internal/handler/auth.go) sem limite de tentativas.
- **Sugestão**: middleware de rate limit por IP + email (Redis ou in-memory com TTL), lockout progressivo, resposta 429.
- **Aceite**: N tentativas inválidas em janela curta retornam 429; login válido continua funcionando; teste de integração.

#### 5.4 JWT: refresh/revogação
- **Problema**: token de 24h sem revogação; logout só apaga cookie.
- **Sugestão**: access token curto (15 min) + refresh token rotativo em cookie httpOnly, ou tabela `sessoes` com `jti` revogável.
- **Aceite**: logout invalida a sessão no servidor; token expirado renova sem novo login; teste cobrindo revogação.

#### 5.5 Limpeza de segredos no git
- **Problema**: `.env`, `cookies*.txt`, `*.pem` já versionados; `.gitignore` criado, mas arquivos continuam rastreados.
- **Ações**: `git rm --cached` dos arquivos sensíveis, rotacionar `JWT_SECRET` e senhas, avaliar `git filter-repo` para o histórico.
- **Aceite**: `git ls-files` não lista segredos; `.env.example` permanece.

### P1 — Arquitetura e consistência

#### 5.6 Redis: usar ou remover
- **Problema**: `REDIS_URL` nos compose, mas sem cliente no código.
- **Decisão**: usar para (a) pub/sub do SSE multi-réplica e (b) rate limit, ou remover dos compose.
- **Aceite**: decisão documentada; se usar, `go.mod` com cliente e health check; se remover, compose limpo.

#### 5.7 SSE multi-instância
- **Problema**: [`EventHub`](../internal/events/events.go) é em memória.
- **Sugestão**: Redis pub/sub por loja, mantendo o `seq` monotônico (ex.: `INCR` por loja/dia) ou sticky sessions no nginx.
- **Aceite**: duas réplicas da API entregam o mesmo evento ao painel; teste com 2 instâncias.

#### 5.8 N+1 de autorização
- **Locais**: [`ListLojas`](../internal/handler/loja.go), [`ListUsuarios`](../internal/handler/usuario.go), [`CanListLojas`](../internal/auth/authorization.go), [`ListMinhasPracasOperacionais`](../internal/handler/praca.go).
- **Sugestão**: queries agregadas (`GetUsuarioPapeisWithPermissoes` já traz escopos) e filtro em memória; evitar `AuthorizeLojaRead` por item.
- **Aceite**: uma chamada por endpoint (ou O(1) queries); benchmark antes/depois.

#### 5.9 Papéis fixos por empresa
- **Problema**: [`CreateOperador`](../internal/handler/usuario.go) e [`CreatePainelViewer`](../internal/handler/usuario.go) criam `OPERADOR_<uuid>`/`PAINEL_<uuid>`.
- **Sugestão**: papéis `OPERADOR` e `PAINEL` por empresa, com escopo em `usuario_papeis`.
- **Aceite**: criação de operador não cria papel novo; autorização continua funcionando; migration de dados para papéis existentes.

#### 5.10 `CreateUsuario` sem papel
- **Problema**: usuário criado loga sem permissões.
- **Sugestão**: exigir `papel` no request ou atribuir papel padrão (`VISUALIZADOR`/`OPERADOR`) com escopo.
- **Aceite**: usuário criado consegue executar o fluxo esperado; teste.

#### 5.11 `UpdateUsuarioAdmin` sem `loja_id`
- **Problema**: não é possível reatribuir loja de um operador.
- **Sugestão**: aceitar `loja_id` opcional, validando escopo e vínculos `usuario_pracas`.
- **Aceite**: reatribuição funciona e invalida vínculos incompatíveis.

#### 5.12 Next 16: `middleware.ts` → `proxy.ts`
- **Problema**: warning de deprecação.
- **Sugestão**: renomear para `web/src/proxy.ts` e exportar `proxy`; remover `middleware.ts`.
- **Aceite**: sem warning; guard continua redirecionando.

#### 5.13 `CheckAllPracasRetiradas` com `EXISTS`
- **Problema**: `COUNT(*) = 0` finaliza ticket sem `ticket_pracas`.
- **Sugestão**: `SELECT NOT EXISTS (SELECT 1 FROM ticket_pracas WHERE ticket_id = $1 AND status != 'RETIRADO')`.
- **Aceite**: ticket sem praças não finaliza; teste.

#### 5.14 `PayloadLimit` sem buffer total
- **Problema**: lê o corpo inteiro em memória.
- **Sugestão**: usar `http.MaxBytesReader` direto no `json.Decoder` dos handlers; remover middleware global.
- **Aceite**: 413 em payload grande; memória estável sob carga.

#### 5.15 CORS credentials
- **Problema**: `Access-Control-Allow-Credentials` só no preflight.
- **Sugestão**: enviar também nas respostas reais quando a origem for permitida.
- **Aceite**: teste de CORS com credenciais.

#### 5.16 `AuthorizeLojaRead` e loja inativa
- **Decisão**: validar `loja.Ativo` dentro de `AuthorizeLojaRead` ou manter a validação nos fluxos que exigem loja ativa.
- **Aceite**: comportamento documentado e testado.

### P2 — Qualidade, observabilidade e operação

#### 5.17 Observabilidade
- Métricas Prometheus (latência, 5xx, SSE clients, tickets/min), request-id nos logs, alertas de erro e fila do SSE.
- **Aceite**: `/metrics` exposto; dashboard básico; logs correlacionáveis.

#### 5.18 Auditoria
- Tabela `audit_logs` para ações sensíveis (login, cancelamento, criação/desativação de usuário/loja/praça).
- **Aceite**: eventos gravados com ator, tenant, recurso e timestamp.

#### 5.19 OpenAPI/Swagger
- Documentar endpoints e schemas; gerar cliente tipado se possível.
- **Aceite**: `/docs` acessível em dev; contrato validado.

#### 5.20 Testes E2E
- Playwright: login → dashboard → operar praça → painel SSE → histórico.
- **Aceite**: suíte roda em CI contra o stack de dev.

#### 5.21 Load testing
- k6: 100 VUs, 5 min, API + SSE.
- **Aceite**: relatório com p95/p99 e limites identificados.

#### 5.22 `GetNextSenhaNumber` com coluna `sequencia`
- **Problema**: regex + MAX sobre todos os tickets do dia.
- **Sugestão**: coluna `sequencia INT` por loja/dia com índice único; migration aditiva.
- **Aceite**: geração O(1); migration de backfill.

#### 5.23 `ListTickets` total
- **Problema**: `COUNT(*)` full scan por loja.
- **Sugestão**: contagem aproximada ou índice parcial por status/data.
- **Aceite**: latência estável com volume.

#### 5.24 SSE re-auth a cada 15s
- **Problema**: 4 queries por cliente a cada heartbeat.
- **Sugestão**: revalidar a cada 60s ou em mudança de permissão via evento.
- **Aceite**: carga de DB reduzida; sessão revogada encerra stream em até 60s.

#### 5.25 `TicketPronto` e status `PRONTO`
- **Decisão**: `UpdateTicketPracaPronto` grava `CHAMADO`; o status `PRONTO` nunca é usado.
- **Sugestão**: remover `PRONTO` do CHECK ou implementar a transição `PENDENTE → PRONTO → CHAMADO`.
- **Aceite**: modelo de estados documentado e testado.

#### 5.26 `CallTicketForPraca` reabre `FINALIZADO`
- **Decisão de negócio**: permitir rechamar ticket finalizado no mesmo dia?
- **Aceite**: regra documentada; teste cobrindo.

#### 5.27 `CreateTicket` fallback morto
- **Problema**: caminho sem transação só existe para testes.
- **Sugestão**: extrair interface de teste ou remover o fallback.
- **Aceite**: código de produção sem caminho não transacional.

#### 5.28 Validações de entrada
- `CreateLoja`/`UpdateLoja`: limite de tamanho de `nome`/`codigo`.
- `CreateEmpresa`: validar CNPJ e limitar tamanho.
- `GetTicketHistoryByPraca`: validar `start_date <= end_date`.
- **Aceite**: 400 com mensagem clara; testes.

#### 5.29 nginx
- Remover `proxy_set_header Origin https://localhost:8443` global ([`nginx/conf.d/local.conf`](../nginx/conf.d/local.conf)).
- Trocar `X-Forwarded-Host` hardcoded por `$host`.
- **Aceite**: CORS/Server Actions continuam funcionando; sem header forjado.

#### 5.30 `docker-compose.local.yml` com `ENV=production`
- **Decisão**: manter como "validação de produção" ou alinhar com dev.
- **Aceite**: documentado no README.

#### 5.31 `bin/api` rastreado
- **Problema**: binário versionado.
- **Ação**: `git rm --cached bin/api`; `.gitignore` já cobre `bin/`.
- **Aceite**: `git ls-files` sem binário.

#### 5.32 `admin.html`/`painel.html` legados
- **Decisão**: remover rotas `/admin` e HTML embutido se a UI Next cobre tudo.
- **Aceite**: sem rotas órfãs; CSP pode remover `unsafe-inline`.

#### 5.33 Watchtower em produção
- **Problema**: auto-update com socket Docker e `WATCHTOWER_INCLUDE_STOPPED=true`.
- **Sugestão**: remover ou restringir a imagens específicas com janela de manutenção.
- **Aceite**: política de update documentada.

#### 5.34 `Makefile` migrate
- **Problema**: `grep DATABASE_URL .env` frágil.
- **Sugestão**: usar `DATABASE_URL` do ambiente ou `--env-file`.
- **Aceite**: `make migrate-up` funciona sem `.env` local.

---

## 6. Ordem de execução sugerida

> Status detalhado de cada item na seção 2.8. Itens riscados já foram concluídos.

### Sprint A — Fechar segurança (concluído)
1. ~~5.1 login multi-tenant~~ ✅
2. ~~5.3 rate limit/lockout~~ ✅
3. ~~5.4 refresh/revogação~~ ✅
4. ~~5.5 limpeza de segredos~~ ✅ (rotação de chaves é ação operacional)
5. ~~5.2 deploy migrations~~ ✅

### Sprint B — Arquitetura
6. ~~5.6 Redis (decisão)~~ ✅ (removido)
7. ~~5.7 SSE multi-instância~~ ✅ (Redis pub/sub opcional via `REDIS_URL`)
8. ~~5.8 N+1~~ ✅ (`PracaAccessBatch`)
9. ~~5.9 papéis fixos~~ ✅
10. ~~5.10/5.11 usuários~~ ✅

### Sprint C — Robustez (concluído)
11. ~~5.12 proxy.ts~~ ✅
12. ~~5.13 EXISTS~~ ✅
13. ~~5.14 payload~~ ✅
14. ~~5.15 CORS~~ ✅
15. ~~5.16 loja inativa~~ ✅ (decisão + teste)
16. ~~5.22 sequência~~ ✅
17. ~~5.23 total tickets~~ ✅
18. ~~5.24 SSE re-auth~~ ✅
19. ~~5.25/5.26 estados~~ ✅ (documentado + teste)
20. ~~5.27 fallback~~ ✅
21. ~~5.28 validações~~ ✅
22. ~~5.29 nginx~~ ✅
23. ~~5.30/5.31/5.32/5.33/5.34 limpeza~~ ✅

### Sprint D — Observabilidade e qualidade (parcial)
24. ~~5.17 métricas~~ ✅
25. ~~5.18 auditoria~~ ✅
26. ~~5.19 OpenAPI~~ ✅
27. ~~5.20 E2E~~ ✅ (Playwright em `e2e/`)
28. ~~5.21 load test~~ ✅ (k6 em `loadtest/`; 100 VUs/5min)
29. ~~5.17 evolução~~ ✅ (dashboard Grafana + alertas em `observability/`)

### Sprint E — Experiência de uso (concluído)
30. ~~5.35 UI/UX padronizada~~ ✅ (primitivas em `web/src/components/ui/`)
31. ~~5.36 fluxo do usuário PAINEL~~ ✅ (login/dashboard → `/painel` → painel público)
32. ~~README/RESUMO alinhados~~ ✅ (stack, cookies, migrations e validação atuais)
33. ~~5.37 painel público para TV~~ ✅ (títulos brancos/uppercase, escala em `clamp()`, fontes e fuso)
34. ~~5.38 editar empresa~~ ✅ (nome/CNPJ/ativo via PATCH + modal na plataforma)
35. ~~5.39 perfil do super-admin~~ ✅ (card "Meu perfil" em `/plataforma`)

### Sprint F — Qualidade contínua (em andamento)
36. ~~5.42 E2E independente do seed~~ ✅ (tenant provisionado via API por spec e desativado ao final)
37. ~~5.44 CI (GitHub Actions)~~ ✅ (backend, integração com Postgres, web e stack com E2E + k6 smoke)
38. ~~5.43 Suítes de integração restauradas~~ ✅ (papéis fixos do trigger, `sequencia` e usuário real nos claims)
39. ~~5.45 Alertmanager~~ ✅ (webhook plugável + e-mail opt-in por env, com inibição de sintomas)
40. ~~5.46 TTL das chaves `chamada_pracas:sse:seq:*` no Redis~~ ✅ (`INCR` + `PEXPIRE` atômicos, `SSE_SEQ_TTL` default 24h)
41. ~~5.47 Filtro de empresas inativas~~ ✅ (ocultas por padrão, toggle "Mostrar inativas")
42. ~~5.48 Sidebar com "Sair" fixo~~ ✅ (`h-screen` + `sticky`, nav com scroll e rodapé sempre visível)
43. ~~5.49 Criar usuário em modal~~ ✅ (seletor de papel, praças só para operador)
44. ~~5.50 Super-admin fora de `/dashboard`~~ ✅ (redirect para `/plataforma`)
45. ~~5.51 Painel sem badge "CP"~~ ✅ (cabeçalho só com o nome da loja)
46. ~~5.52 Tela de operar praça~~ ✅ (praça em destaque, input sempre focado, cards legíveis)
47. ~~5.53 E2E de criação de usuário pela UI~~ ✅ (operador criado pelo modal, listado e logando em `/operacao`; 5/5 specs)
48. ~~5.54 Export CSV do histórico~~ ✅ (botão na operação, rota autenticada e horários no fuso da operação)
49. ~~5.55 Excluir empresa (hard delete)~~ ✅ (super-admin, bloqueia plataforma/lojas ativas, confirmação por nome e cascata transacional)
50. ~~5.56 Métricas por loja~~ ✅ (`loja_id` em tickets/SSE, alerta agregado e painéis "top lojas" no Grafana)
51. ~~5.57 Badge de CI no README~~ ✅ (workflow `ci.yml`, branch `master`)
52. ~~5.58 Política de senha curta~~ ✅ (tenant 6+, super-admin 12+, lockout como compensação)

---

## 7. Comandos de verificação (obrigatórios antes de entregar)

```bash
# Backend
go build ./...
go vet ./...
go test -race ./...

# Integração (Postgres descartável: migrations + 4 suítes)
./scripts/test-auth-integration.sh

# Frontend
cd web
npx tsc --noEmit
npm run lint

# Stack
docker compose -f docker-compose.dev.yml config > /dev/null
curl -sk https://localhost:8443/health
curl -sk https://localhost:8443/ready
```

### Smoke test de login (Server Action)
```bash
curl -sk https://localhost:8443/ -o /tmp/login.html
A0=$(python3 -c "import re,html;h=open('/tmp/login.html').read();m=re.search(r'name=\"\\\$ACTION_1:0\" value=\"([^\"]*)\"',h);print(html.unescape(m.group(1)))")
A1=$(python3 -c "import re,html;h=open('/tmp/login.html').read();m=re.search(r'name=\"\\\$ACTION_1:1\" value=\"([^\"]*)\"',h);print(html.unescape(m.group(1)))")
KEY=$(python3 -c "import re,html;h=open('/tmp/login.html').read();m=re.search(r'name=\"\\\$ACTION_KEY\" value=\"([^\"]*)\"',h);print(html.unescape(m.group(1)))")
curl -sk -i -c /tmp/cj.txt -X POST https://localhost:8443/ \
  -F '$ACTION_REF_1=' -F "\$ACTION_1:0=$A0" -F "\$ACTION_1:1=$A1" -F "\$ACTION_KEY=$KEY" \
  -F 'email=admin@demo.chamada-pracas.local' -F 'senha=DevSenhaForte123' | head -20
curl -sk -b /tmp/cj.txt -o /dev/null -w "%{http_code}\n" https://localhost:8443/dashboard
```

---

## 8. Decisões de produto

### Resolvidas
1. ~~Login: exigir código da empresa ou email globalmente único?~~ → **código da empresa opcional**, exigido apenas quando o email existe em mais de um tenant.
2. ~~Redis: usar para SSE/rate limit ou remover?~~ → **removido**; rate limit é in-memory.
3. ~~`CreateUsuario`: qual papel padrão?~~ → **`PAINEL`** quando não informado.
4. ~~Watchtower: manter, restringir ou remover?~~ → **restringir**: apenas `api`/`web` (label), janela diária 03:00, sem containers parados.
5. ~~`admin.html`/`painel.html`: manter ou remover?~~ → **removidos**; a UI Next cobre login, dashboard, operação e painel.
6. ~~`PRONTO`: remover do modelo ou implementar a transição?~~ → **manter no `CHECK` por compatibilidade**; a ação "pronto" grava `CHAMADO` e `PRONTO` nunca é persistido.
7. ~~Rechamar ticket `FINALIZADO` no mesmo dia?~~ → **permitido**; o ticket é reaberto (regra documentada no código).
8. ~~`docker-compose.local.yml`: espelhar produção ou ser dev?~~ → **validação de produção** (`ENV=production`, imagens finais), documentado no README.
9. ~~`AuthorizeLojaRead`: validar `loja.Ativo` dentro do método?~~ → **não**; escopo puro, atividade exigida nos fluxos que precisam de loja ativa.
10. ~~SSE multi-instância (5.7): Redis pub/sub por loja ou sticky sessions no nginx?~~ → **Redis pub/sub** (opcional via `REDIS_URL`), seq global por `INCR` e fallback in-memory para instância única.
11. ~~Usuário com apenas `painel.visualizar`: qual destino após o login?~~ → **`/painel`**, que encaminha para o painel público da loja vinculada; sem loja, mostra mensagem orientando o admin.
12. ~~E2E: depender do seed de dev ou provisionar o próprio tenant?~~ → **provisionar via API** (empresa + admin + loja + praça por spec) e desativar ao final; hard delete de empresa continua fora da API (limpeza do banco de dev via `scripts/cleanup-e2e-tenants.sh`).
13. ~~Excluir empresa: hard delete ou manter só ativação/desativação?~~ → **hard delete** via `DELETE /api/v1/empresas/{id}` (super-admin), bloqueado para a empresa da plataforma e para empresas com lojas ativas; confirmação por nome na UI e cascata transacional.
14. ~~Política de senha: manter 12+ ou permitir PIN curto?~~ → **usuários de tenant com 6+ bytes** (PIN de 6 dígitos); **super-admin mantém 12+**. O lockout progressivo e o rate limit por IP compensam o espaço reduzido.

### Em aberto
(nenhuma decisão pendente)

---

## 9. Referências rápidas

- Protocolo transacional: [`internal/handler/ticket_tx.go`](../internal/handler/ticket_tx.go)
- Autorização: [`internal/auth/authorization.go`](../internal/auth/authorization.go)
- SSE: [`internal/events/events.go`](../internal/events/events.go), [`internal/handler/publico.go`](../internal/handler/publico.go)
- Queries: [`queries/`](../queries)
- Migrations: [`migrations/`](../migrations)
- Frontend API: [`web/src/lib/api/`](../web/src/lib/api)
- Auth frontend: [`web/src/lib/auth/`](../web/src/lib/auth)
