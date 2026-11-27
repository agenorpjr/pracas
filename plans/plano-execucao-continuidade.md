# Plano de Execução — Continuidade (Chamada Praças)

> Documento de handoff para uma nova sessão de execução.
> Leia inteiro antes de alterar código. O projeto **já está em produção**; todo trabalho deve ser feito e validado no **ambiente de desenvolvimento** (`docker-compose.dev.yml`).
>
> **Última atualização:** 2026-11-27 — Sprint A concluído; status consolidado na seção 2.8.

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

### 2.8 Status consolidado do backlog (atualizado em 2026-11-27)

Legenda: ✅ concluído · ⚠️ parcial ou decisão pendente · ❌ não iniciado

| Item | Status | Observação |
|---|---|---|
| 5.1 Login multi-tenant | ✅ | `empresa_codigo` opcional + campo condicional no login |
| 5.2 deploy migrations | ✅ | `Dockerfile.migrate` + serviço `migrate` |
| 5.3 Rate limit/lockout | ✅ | `internal/ratelimit` (IP + email, 429 + `Retry-After`) |
| 5.4 Refresh/revogação | ✅ | access 15 min + refresh 7 dias, tabela `sessoes`, `/auth/refresh`, `/auth/logout` |
| 5.5 Segredos no git | ✅ | nenhum segredo rastreado; rotação de chaves é ação operacional |
| 5.6 Redis | ✅ | removido dos composes (decisão: não usar) |
| 5.7 SSE multi-instância | ❌ | `EventHub` em memória |
| 5.8 N+1 de autorização | ⚠️ | `ListLojas`/`ListUsuarios` ok; `ListMinhasPracasOperacionais` ainda é N+1 |
| 5.9 Papéis fixos | ✅ | migration `000011` (trigger + backfill) |
| 5.10 `CreateUsuario` sem papel | ✅ | papel validado, default `PAINEL` |
| 5.11 `UpdateUsuarioAdmin` sem `loja_id` | ✅ | aceita e valida `loja_id` |
| 5.12 `middleware.ts` → `proxy.ts` | ❌ | warning de deprecação ainda aparece |
| 5.13 `CheckAllPracasRetiradas` | ✅ | `NOT EXISTS` |
| 5.14 `PayloadLimit` | ✅ | middleware global removido; `MaxBytesReader` por handler |
| 5.15 CORS credentials | ✅ | header também nas respostas reais |
| 5.16 `AuthorizeLojaRead` e loja inativa | ⚠️ | decisão pendente; validação só em `AuthorizePainelRead`/`CanOperarPraca` |
| 5.17 Observabilidade | ❌ | sem `/metrics` |
| 5.18 Auditoria | ❌ | sem `audit_logs` |
| 5.19 OpenAPI | ❌ | sem contrato publicado |
| 5.20 Testes E2E | ❌ | sem Playwright |
| 5.21 Load testing | ❌ | sem k6 |
| 5.22 Coluna `sequencia` | ✅ | migration `000012` + `GetNextSenhaNumberTyped` |
| 5.23 `ListTickets` total | ❌ | `COUNT(*)` sem índice parcial |
| 5.24 SSE re-auth 15s | ❌ | heartbeat de 15s |
| 5.25 Status `PRONTO` | ⚠️ | `CHECK` permite, transição não usada |
| 5.26 Reabrir `FINALIZADO` | ⚠️ | implementado, regra não documentada |
| 5.27 Fallback não transacional | ⚠️ | `errTxUnavailable` ainda existe |
| 5.28 Validações de entrada | ⚠️ | CNPJ ok; faltam limites de loja e `start_date <= end_date` |
| 5.29 nginx | ⚠️ | WebSocket/`X-Nextjs-Data` corrigidos; `Origin`/`X-Forwarded-Host` hardcoded |
| 5.30 `compose.local` com `ENV=production` | ⚠️ | decisão pendente |
| 5.31 `bin/api` rastreado | ✅ | não está no `git ls-files` |
| 5.32 `admin.html`/`painel.html` | ❌ | rotas `/admin` e HTML embutido ativos |
| 5.33 Watchtower | ❌ | ainda habilitado em produção |
| 5.34 `Makefile` migrate | ⚠️ | targets usam `grep DATABASE_URL .env` |

#### Próximos passos sugeridos (menor risco / maior ganho)
1. **5.12** renomear `middleware.ts` → `proxy.ts` (remove o warning e alinha com Next 16).
2. **5.28** completar validações de entrada (loja e intervalo do histórico).
3. **5.29** remover `Origin`/`X-Forwarded-Host` hardcoded do nginx.
4. **5.24** elevar o intervalo de re-auth do SSE para 60s.
5. **5.23** índice parcial para a contagem de tickets.
6. **5.32/5.33/5.34** limpeza de legado e operação.
7. **5.17/5.18** métricas e auditoria (maior valor operacional no Sprint D).

### 2.9 Correção de hidratação via nginx (não regredir)

Sintoma: criar/editar/excluir lojas e praças "não fazia nada" quando o app era acessado por `https://localhost:8443`, embora funcionasse em `http://localhost:3000`.

Causa: o `location /` do nginx não encaminhava `Upgrade`/`Connection`, então o handshake do WebSocket do HMR do Next.js falhava (`/_next/hmr` → 404) e o bundle cliente **nunca hidratava** a página — nenhum `onClick`/`onSubmit` era anexado. Além disso, `proxy_set_header X-Nextjs-Data 1` era injetado em toda navegação de documento.

Correção aplicada:
- [`nginx/nginx.conf`](../nginx/nginx.conf): `map $http_upgrade $connection_upgrade`.
- [`nginx/conf.d/local.conf`](../nginx/conf.d/local.conf) e [`nginx/conf.d/chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf): `proxy_http_version 1.1` + `Upgrade`/`Connection` + timeouts longos; remoção do `X-Nextjs-Data`.
- [`nginx/conf.d/chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf): headers de segurança (CSP etc.) repostos no `location` de assets estáticos, pois `add_header` em location aninhada substitui os herdados.

Regra: qualquer alteração no proxy do Next.js deve preservar o upgrade de WebSocket e não injetar headers internos do Next em navegações de documento.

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
7. 5.7 SSE multi-instância ❌
8. 5.8 N+1 ⚠️ (falta `ListMinhasPracasOperacionais`)
9. ~~5.9 papéis fixos~~ ✅
10. ~~5.10/5.11 usuários~~ ✅

### Sprint C — Robustez
11. 5.12 proxy.ts ❌
12. ~~5.13 EXISTS~~ ✅
13. ~~5.14 payload~~ ✅
14. ~~5.15 CORS~~ ✅
15. 5.16 loja inativa ⚠️ (decisão)
16. ~~5.22 sequência~~ ✅
17. 5.23 total tickets ❌
18. 5.24 SSE re-auth ❌
19. 5.25/5.26 estados ⚠️ (decisão)
20. 5.27 fallback ⚠️
21. 5.28 validações ⚠️ (CNPJ ok; faltam loja e histórico)
22. 5.29 nginx ⚠️ (WebSocket ok; `Origin`/`X-Forwarded-Host` pendentes)
23. 5.30/5.31/5.32/5.33/5.34 limpeza ⚠️ (5.31 ok; demais pendentes)

### Sprint D — Observabilidade e qualidade (não iniciado)
24. 5.17 métricas ❌
25. 5.18 auditoria ❌
26. 5.19 OpenAPI ❌
27. 5.20 E2E ❌
28. 5.21 load test ❌

---

## 7. Comandos de verificação (obrigatórios antes de entregar)

```bash
# Backend
go build ./...
go vet ./...
go test -race ./...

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

### Em aberto
4. `PRONTO`: remover do modelo ou implementar a transição `PENDENTE → PRONTO → CHAMADO`?
5. Rechamar ticket `FINALIZADO` no mesmo dia: permitido? (hoje o código reabre o ticket)
6. `docker-compose.local.yml`: espelhar produção (`ENV=production`) ou ser dev?
7. Watchtower: manter auto-update, restringir a imagens específicas ou remover?
8. `AuthorizeLojaRead`: validar `loja.Ativo` dentro do método ou manter a validação nos fluxos que exigem loja ativa?

---

## 9. Referências rápidas

- Protocolo transacional: [`internal/handler/ticket_tx.go`](../internal/handler/ticket_tx.go)
- Autorização: [`internal/auth/authorization.go`](../internal/auth/authorization.go)
- SSE: [`internal/events/events.go`](../internal/events/events.go), [`internal/handler/publico.go`](../internal/handler/publico.go)
- Queries: [`queries/`](../queries)
- Migrations: [`migrations/`](../migrations)
- Frontend API: [`web/src/lib/api/`](../web/src/lib/api)
- Auth frontend: [`web/src/lib/auth/`](../web/src/lib/auth)
