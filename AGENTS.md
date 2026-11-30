# AGENTS.md — Chamada Praças

Guia inicial para agentes de IA e pessoas que forem trabalhar neste repositório.
Leia este arquivo antes de mexer no código. Para o **status detalhado do backlog,
decisões e histórico de sessões**, a fonte de verdade é
[`plans/plano-execucao-continuidade.md`](plans/plano-execucao-continuidade.md).

## O que é

SaaS **multi-tenant** de chamada de senhas por praças de preparação em
restaurantes. Cada empresa (tenant) tem lojas; cada loja tem praças; o operador
chama comandas e o painel público exibe em tempo real (SSE).

## Stack

- **API**: Go 1.26 + Chi + pgx/v5 + sqlc + zerolog + Prometheus client.
- **Web**: Next.js 16 (App Router, Server Actions) + React 19 + Tailwind 4.
- **Dados**: PostgreSQL 16 (migrations com goose) + Redis 7 (SSE multi-instância).
- **Infra**: nginx (TLS self-signed em dev) + Docker Compose.

## Estrutura

```
cmd/api, cmd/seed        # binários (API e seed de dev)
internal/                # auth, handler, events (SSE), metrics, audit, ratelimit, querier (sqlc)
queries/*.sql            # fonte do sqlc (rode `sqlc generate` após editar)
migrations/              # goose (aditivas; nunca editar uma já aplicada)
api/openapi.yaml         # contrato servido em /openapi.yaml e /docs
web/src/app              # rotas Next (dashboard, operacao, publico, plataforma)
web/src/components       # UI (ui/, dashboard/, plataforma/, public/)
web/src/lib              # api/ (server-only), auth/, date.ts
e2e/                     # Playwright (fluxo completo, plataforma, operador)
loadtest/                # k6 (API + SSE)
observability/           # Prometheus + Grafana + alertas
plans/                   # plano de execução/continuidade (fonte de verdade)
```

## Ambiente de dev

```bash
docker compose -f docker-compose.dev.yml up -d --build
goose -dir migrations postgres "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable" up
DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='DevSenhaForte123' ENV=development go run ./cmd/seed
```

- App: https://localhost:8443 (cert self-signed) · API direta: http://localhost:8081 · Web: http://localhost:3000
- Login super-admin: `admin@demo.chamada-pracas.local` / `DevSenhaForte123`
- Logs: `docker compose -f docker-compose.dev.yml logs -f api|web`
- `sqlc`/`goose` em `/home/agenor/go/bin`.

## Modelo de domínio e autorização

- `empresas` → `lojas` → `pracas`; `usuarios.empresa_id` é **NOT NULL**.
- Papéis fixos por empresa (`ADMIN`, `OPERADOR`, `PAINEL`) criados por trigger ao
  inserir empresa. `usuario_papeis` tem escopo opcional por loja.
- Permissões: `empresa.gerenciar`, `loja.gerenciar`, `usuario.gerenciar`,
  `praca.gerenciar`, `ticket.gerenciar`, `ticket.operar`, `painel.visualizar`.
- **Super-admin de plataforma**: flag `usuarios.is_platform_admin` (cross-tenant).
  Só ele cria/listar/ativa empresas (`AuthorizePlatformAdmin`). O admin da empresa
  gerencia lojas/praças/usuários no `/dashboard`.
- Login redireciona por permissão: gestor → `/dashboard`; operador (`ticket.operar`)
  → `/operacao`.

## Tickets (protocolo transacional — não quebrar)

- `tickets.sequencia` é **NOT NULL**; a senha é gerada dentro da transação sob
  `pg_advisory_xact_lock` por loja+dia.
- Use `withTicketTx` / `txBeginner` / `txQueries`; eventos SSE são publicados
  **após o commit**.
- O "dia" é `APP_TIMEZONE` (America/Sao_Paulo). No frontend use
  `todayInOperationTimezone()` de `web/src/lib/date.ts`.

## SSE

- `internal/events`: `EventHub` + `Bus` (in-memory por padrão; Redis pub/sub quando
  `REDIS_URL` está definido). `seq` monotônico por loja; o cliente detecta gaps e
  ressincroniza via snapshot.
- As chaves `chamada_pracas:sse:seq:*` têm TTL (`SSE_SEQ_TTL`, default 24h)
  renovado a cada evento (INCR + PEXPIRE atômicos). Se a chave expirar, o seq
  reinicia e o painel ressincroniza (o cliente trata `seq` menor como reset).

## Convenções

- Commits em português: `tipo(escopo): descricao` (ex.: `fix(web)`, `feat(auth)`).
- Migrations **aditivas**; nunca editar uma já aplicada.
- Toda mudança de autorização precisa de teste (unitário ou integração).
- Não commitar segredos (`.env`, `cookies*.txt`, `*.pem`).
- Ao concluir um item, atualize `plans/plano-execucao-continuidade.md` (2.8, 6, 8).

## Validação obrigatória antes de entregar

```bash
go build ./... && go vet ./... && go test -race ./...
./scripts/test-auth-integration.sh   # Postgres descartável: 4 suítes de integração
cd web && npx tsc --noEmit && npm run lint
docker compose -f docker-compose.dev.yml config > /dev/null
curl -sk https://localhost:8443/health
curl -sk https://localhost:8443/ready
curl -sk -o /dev/null -w "%{http_code}\n" https://localhost:8443/docs
curl -sk -o /dev/null -w "%{http_code}\n" https://localhost:8443/metrics
cd e2e && npx playwright test
```

## CI

[`.github/workflows/ci.yml`](.github/workflows/ci.yml) roda em push/PR:

- **backend**: `go build`, `go vet`, `go test -race`.
- **integration**: Postgres 16 como service, migrations com goose e
  `go test -race -p 1 ./...` com `TEST_DATABASE_URL` (os pacotes de integração
  compartilham o banco, por isso `-p 1`).
- **web**: `npm ci`, `tsc --noEmit`, `lint`.
- **stack**: sobe o `docker-compose.dev.yml`, aplica migrations + seed, roda o
  Playwright e um smoke do k6.

O E2E provisiona o próprio tenant via API ([`e2e/tests/support/tenant.ts`](e2e/tests/support/tenant.ts)),
então não depende de dados de demo — só da conta de super-admin criada pelo seed.

## Armadilhas conhecidas (não regredir)

1. **Hidratação via nginx**: `location /` precisa de `proxy_http_version 1.1` +
   `Upgrade`/`Connection` (`$connection_upgrade`). Sem isso o HMR falha e nenhum
   botão/formulário responde em :8443.
2. **`X-Forwarded-Host` com porta** (`$http_host`, não `$host`): o Next 16 compara
   com o `Origin` das Server Actions; com `$host` o login dá 500.
3. **`sequencia` NOT NULL** em qualquer INSERT de `tickets`.
4. **Fuso**: não use `new Date().toISOString()` para o "dia" dos tickets.
5. **Rate limit de login**: em dev está desativado (`LOGIN_RATE_LIMIT_DISABLED=true`);
   em produção é 5/15min por email e 10/min por IP. Se reativar em dev e der 429,
   reinicie a API (limiter é in-memory).
6. **`npm run lint`**: ~7 warnings pré-existentes de imports não usados; alvo é 0 erros.
7. **Mocks de `querier.Querier`**: ao adicionar query e rodar `sqlc generate`, todos
   os mocks de teste precisam do novo método.
8. **sqlc e ordem de colunas**: ao adicionar coluna em `usuarios`, mantenha a ordem
   do SELECT igual à da tabela (coluna nova no fim) para não gerar row types.
9. **Trigger de papéis fixos**: `create_empresa_fixed_roles` precisa criar
   ADMIN/OPERADOR/PAINEL (migration 000016).
10. **CNPJ**: `isValidCNPJ` não pode usar backreference (`\1`) — RE2 não suporta.
11. **Alertmanager não expande env**: o `alertmanager.yml.tmpl` é renderizado por
    [`observability/alertmanager/entrypoint.sh`](observability/alertmanager/entrypoint.sh)
    (não existe `--config.expand-env` no Alertmanager). Ao adicionar uma variável
    nova, inclua-a na lista `VARS` do script e no `environment` do overlay.

## Onde ler mais

- Status/decisões/histórico: [`plans/plano-execucao-continuidade.md`](plans/plano-execucao-continuidade.md)
- Setup e comandos: [`README.md`](README.md)
- E2E: [`e2e/README.md`](e2e/README.md) · Load test: [`loadtest/REPORT.md`](loadtest/REPORT.md)
- Observabilidade: [`observability/README.md`](observability/README.md) (Prometheus + Alertmanager + Grafana)
- Contrato da API: [`api/openapi.yaml`](api/openapi.yaml) (ou `/docs` em dev)
