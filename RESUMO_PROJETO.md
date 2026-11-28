# Resumo do Projeto — Chamada Praças

## 📋 Visão geral

**Projeto:** Chamada Praças — SaaS multi-tenant para chamada de senhas por praças de
preparação em restaurantes.
**Status:** MVP em produção; backlog 5.x fechado; super-admin de plataforma e UI/UX
padronizada.
**Stack:** Go 1.26 (API) + Next.js 16 / React 19 / Tailwind 4 (Web) + PostgreSQL 16 +
Redis 7 (opcional, SSE multi-instância).
**Infra:** Docker Compose + nginx (TLS self-signed em dev).
**Deploy alvo:** Oracle Cloud Ampere (ARM64, 2 vCPU, 12 GB RAM).

> A fonte de verdade de status, decisões e histórico é
> [`plans/plano-execucao-continuidade.md`](plans/plano-execucao-continuidade.md).
> O guia canônico de arquitetura e convenções é [`AGENTS.md`](AGENTS.md).

---

## ✅ O que já foi feito

### Backend (Go)

- [x] **Autenticação JWT** com access token curto (15 min) + refresh rotativo (7 dias),
      tabela `sessoes` e revogação no logout.
- [x] **Rate limit e lockout de login** (IP + email, 429 com `Retry-After`), desativável
      em dev via `LOGIN_RATE_LIMIT_DISABLED`.
- [x] **RBAC multi-tenant** com papéis fixos por empresa (`ADMIN`, `OPERADOR`, `PAINEL`)
      e escopo opcional por loja/praça.
- [x] **Super-admin de plataforma** (`usuarios.is_platform_admin`): cria empresas e o
      admin de cada empresa em transação (`POST /api/v1/empresas/com-admin`).
- [x] **Tickets transacionais**: `sequencia` NOT NULL gerada sob `pg_advisory_xact_lock`
      por loja+dia; eventos SSE publicados após o commit.
- [x] **SSE multi-instância** com Redis pub/sub opcional (`REDIS_URL`), `seq` global por
      `INCR` e fallback in-memory para instância única.
- [x] **Observabilidade**: `/metrics` (Prometheus), dashboard Grafana e alertas.
- [x] **Auditoria**: tabela `audit_logs` para login/logout, cancelamento e CRUDs sensíveis.
- [x] **OpenAPI** embutido em `/openapi.yaml` e listagem em `/docs`.
- [x] **Testes**: unitários + integração + race detector.

### Frontend (Next.js 16 + React 19 + Tailwind 4)

- [x] **Login por Server Action** com `useActionState` e redirecionamento por permissão
      (gestor → `/dashboard`, operador → `/operacao`, somente painel → `/painel`).
- [x] **Dashboard** de lojas, praças, usuários e tickets.
- [x] **Área `/plataforma`** (super-admin): lista de empresas, cards de resumo, criação
      empresa+admin e ativação/desativação.
- [x] **Tela operacional** para chamar/rechamar/retirar comandas e consultar histórico.
- [x] **Painel público** em tempo real via SSE, tela cheia e relógio.
- [x] **UI padronizada**: `PageHeader`, `StatCard`, `Modal`, `EmptyState`, `StatusBadge`
      e feedback inline (`SuccessAlert`/`ErrorAlert`) em `web/src/components/ui/`.

### Infraestrutura

- [x] **nginx** (8080/8443) com SSL self-signed, proxy de SSE e WebSocket/HMR.
- [x] **api** (8081) em Go 1.26 (distroless ARM64/AMD64).
- [x] **web** (3000) em Next.js standalone com Server Actions.
- [x] **postgres** (5434) com migrations goose (até `000016`).
- [x] **redis** (6379) opcional para SSE multi-instância.
- [x] **Scripts**: `deploy.sh` (com `--pull --migrate`), `backup.sh`, `restore.sh`,
      `migrate.sh`.
- [x] **E2E Playwright** (`e2e/`), **load test k6** (`loadtest/`) e
      **observabilidade** (`observability/`).

---

## 🎯 Fluxo validado no browser

1. **Login** → `https://localhost:8443` (super-admin demo).
2. **Dashboard** → lista lojas, cria/edita/exclui e abre praças.
3. **Praças** → `/dashboard/lojas/{id}/pracas` → cadastro e operação.
4. **Operar praça** → `/operacao/lojas/{id}/pracas/{id}` → digita a senha e chama.
5. **SSE em tempo real** → ticket aparece no painel público.
6. **Painel público** → `/publico/painel/{lojaId}` → tela cheia, relógio, tickets ao vivo.
7. **Plataforma** → `/plataforma` → super-admin cria empresa + admin e ativa/desativa.

---

## 📁 Estrutura relevante

```
chamada-pracas/
├── cmd/
│   ├── api/main.go          # Entry point da API
│   └── seed/main.go         # Seed de dados demo
├── internal/
│   ├── auth/                # JWT, middleware, autorização (inclui platform admin)
│   ├── handler/             # HTTP handlers
│   ├── events/              # SSE EventHub + Bus (memory/Redis)
│   ├── metrics/             # Métricas Prometheus
│   ├── audit/               # Auditoria assíncrona
│   ├── ratelimit/           # Rate limit/lockout de login
│   ├── middleware/          # CORS, logging, recovery, security headers
│   └── querier/             # Código gerado pelo sqlc
├── migrations/              # 16 migrations goose (aditivas)
├── queries/                 # Fonte do sqlc
├── api/openapi.yaml         # Contrato da API
├── nginx/                   # nginx.conf + conf.d + certs
├── web/src/
│   ├── app/                 # App Router (dashboard, operacao, publico, plataforma, painel)
│   ├── components/          # ui/, dashboard/, plataforma/, public/, layouts/
│   └── lib/                 # api/ (server-only), auth/, date.ts
├── e2e/                     # Playwright
├── loadtest/                # k6
├── observability/           # Prometheus + Grafana + alertas
└── plans/                   # Plano de execução/continuidade
```

---

## 🚀 Próximos passos sugeridos

- **Alertmanager** para as regras de `observability/prometheus/alerts.yml`.
- **CI** rodando `go test -race`, `tsc`, `lint`, E2E e k6.
- **TTL** das chaves `chamada_pracas:sse:seq:*` no Redis.
- **Rotação de segredos** (`JWT_SECRET`, senhas) e avaliação de `git filter-repo`.
- **Features de valor**: export CSV do histórico, webhooks (WhatsApp/email), PWA mobile,
  i18n.

---

## ⚠️ Pontos de atenção

1. **nginx + Next 16**: `location /` precisa de `proxy_http_version 1.1` + `Upgrade`/
   `Connection`; `X-Forwarded-Host` deve usar `$http_host` (com porta) para as Server
   Actions.
2. **Cookies**: `access_token` (15 min) e `refresh_token` (7 dias), httpOnly. Em dev com
   cert self-signed, `Secure=false` e `SameSite=lax`.
3. **Fuso**: o "dia" dos tickets é `APP_TIMEZONE`; no frontend use
   `todayInOperationTimezone()`.
4. **Migrations aditivas**: nunca editar uma migration já aplicada.
5. **Rate limit de login**: desativado em dev; em produção 5/15min por email e 10/min por IP.
6. **Mocks do `querier.Querier`**: ao adicionar query e rodar `sqlc generate`, atualize
   todos os mocks de teste.

---

**Última validação:** 2026-11-28 — fluxos de login, dashboard, praças, operação, painel
público (SSE), plataforma e usuários validados no stack de dev; `go test -race`,
`tsc --noEmit`, `eslint`, E2E e load test passando.
