# Chamada Praças

[![CI](https://github.com/agenorpjr/pracas/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/agenorpjr/pracas/actions/workflows/ci.yml)

SaaS **multi-tenant** para chamada de senhas por praças de preparação em restaurantes.
Cada empresa (tenant) tem lojas; cada loja tem praças; o operador chama comandas e o
painel público exibe em tempo real via SSE.

## Stack

- **API**: Go 1.26 + Chi + pgx/v5 + sqlc + zerolog + Prometheus client.
- **Web**: Next.js 16 (App Router, Server Actions) + React 19 + Tailwind 4.
- **Dados**: PostgreSQL 16 (migrations com goose) + Redis 7 (opcional, SSE multi-instância).
- **Infra**: nginx (TLS self-signed em dev) + Docker Compose.

## Requisitos

- Go 1.26+
- Node.js 22+ (para rodar o web fora do Docker)
- Docker e Docker Compose v2
- `goose` e `sqlc` (instale com `make install-tools`)

## Configuração

Copie o arquivo de exemplo e ajuste se necessário:

```bash
cp .env.example .env
```

Variáveis principais (`.env.example`):

```env
# Banco
DATABASE_URL=postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable

# API
API_PORT=8080
API_HOST=0.0.0.0
ENV=development

# Fuso da data de referência dos tickets (numeração diária)
APP_TIMEZONE=America/Sao_Paulo

# Segurança
JWT_SECRET=change-me-in-production
CORS_ALLOWED_ORIGINS=
METRICS_TOKEN=
LOGIN_RATE_LIMIT_DISABLED=false

# SSE multi-instância (vazio = hub in-memory de instância única)
REDIS_URL=
```

> O PostgreSQL do stack de dev expõe a porta **5434** no host (dentro do container usa 5432).

## Ambiente de desenvolvimento (Docker, hot reload)

```bash
docker compose -f docker-compose.dev.yml up -d --build
```

Aplique as migrations e o seed de demonstração:

```bash
goose -dir migrations postgres "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable" up
DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='DevSenhaForte123' ENV=development go run ./cmd/seed
```

Acessos:

- App: `https://localhost:8443` (certificado self-signed)
- API direta: `http://localhost:8081`
- Web direto: `http://localhost:3000`
- Login super-admin: `admin@demo.chamada-pracas.local` / `DevSenhaForte123`
- Super-admin adicional (seed): `agenor@intelligate.com.br` (conta existente; a senha é preservada)

Logs:

```bash
docker compose -f docker-compose.dev.yml logs -f api
docker compose -f docker-compose.dev.yml logs -f web
```

O seed exige `ENV=development`, opt-in explícito (`DEV_SEED_ENABLED=true`) e um host de
banco local. Ele cria as praças **Bebidas** e **Cozinha**, redefine a senha do admin demo
e marca essa conta como **super-admin de plataforma**. Ele não cria chamadas: na tela
operacional da praça, digite a senha da comanda pronta para chamá-la no painel.

### Reset do banco de dev

```bash
docker compose -f docker-compose.dev.yml exec -T postgres psql -U postgres -d postgres -c "DROP DATABASE chamada_pracas WITH (FORCE);"
docker compose -f docker-compose.dev.yml exec -T postgres psql -U postgres -d postgres -c "CREATE DATABASE chamada_pracas;"
goose -dir migrations postgres "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable" up
DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='DevSenhaForte123' ENV=development go run ./cmd/seed
```

## Rodando sem Docker

```bash
make up            # sobe apenas o PostgreSQL (porta 5434)
make migrate-up    # aplica as migrations
make run           # API em http://localhost:8080

cd web
npm ci
npm run dev        # web em http://localhost:3000
```

O web usa `BACKEND_URL` (default `http://localhost:8080`) para falar com a API.

## Stack local de validação de produção

`docker-compose.local.yml` sobe as **imagens de produção** com `ENV=production`
(portas 8080/8443/3000/5434). Ele existe para validar o build final, a validação
estrita de configuração e os security headers antes do deploy — não é o ambiente
de desenvolvimento:

```bash
docker compose -f docker-compose.local.yml up -d --build
```

## Deploy de produção (Oracle/Ubuntu)

1. Copie `.env.production.example` para `.env.production` e preencha
   `POSTGRES_PASSWORD`, `JWT_SECRET`, `METRICS_TOKEN`, `CERT_DOMAIN`,
   `CERTBOT_EMAIL`, `CORS_ALLOWED_ORIGINS` e as variáveis SMTP de alerta.
2. Suba o stack e aplique as migrations:

   ```bash
   ./scripts/deploy.sh --migrate
   ```

3. Emita o certificado Let's Encrypt (DNS de `CERT_DOMAIN` já apontando para o
   servidor e portas 80/443 liberadas):

   ```bash
   ./scripts/issue-cert.sh
   ```

4. Agende a renovação no cron do host (o container `certbot` renova, mas não
   recarrega o nginx):

   ```cron
   30 3 * * * cd /caminho/do/projeto && ./scripts/renew-cert.sh >> /var/log/chamada-pracas-cert.log 2>&1
   ```

5. Agende o backup diário e, se tiver storage offsite, configure
   `BACKUP_REMOTE` (rclone) no `.env.production`:

   ```cron
   0 3 * * * cd /caminho/do/projeto && ./scripts/backup.sh >> /var/log/chamada-pracas-backup.log 2>&1
   ```

6. Suba a observabilidade com o canal de e-mail:

   ```bash
   docker compose -f docker-compose.prod.yml -f observability/docker-compose.observability.yml \
     --env-file .env.production up -d
   ```

> O Alertmanager usa **e-mail como canal padrão**. Preencha
> `ALERTMANAGER_EMAIL_TO` e `ALERTMANAGER_SMTP_*`; webhooks são opt-in por label.
> Em produção, não suba o `webhook-sink` (ele é só de dev).

## Endpoints principais

| Método | Rota | Descrição |
|---|---|---|
| GET | `/health` | Liveness (`{ "status": "ok" }`) |
| GET | `/ready` | Readiness (checa banco e bus SSE) |
| GET | `/metrics` | Métricas Prometheus (Bearer `METRICS_TOKEN` quando definido) |
| GET | `/openapi.yaml` | Contrato OpenAPI embutido |
| GET | `/docs` | Lista de endpoints (sem CDN) |
| POST | `/api/v1/auth/login` | Login (access 15 min + refresh 7 dias) |
| POST | `/api/v1/auth/refresh` | Rotação do refresh token |
| POST | `/api/v1/auth/logout` | Revoga a sessão |
| GET | `/api/v1/me` | Usuário, papéis e permissões |
| GET/POST | `/api/v1/lojas` | Lista/cria lojas |
| GET/POST | `/api/v1/lojas/{lojaId}/pracas` | Lista/cria praças |
| GET/POST | `/api/v1/empresas` | Lista/cria empresas (super-admin) |
| POST | `/api/v1/empresas/com-admin` | Cria empresa + admin em transação |
| PATCH | `/api/v1/empresas/{id}` | Ativa/desativa empresa |
| GET | `/api/v1/publico/painel/{lojaId}` | Snapshot do painel público |
| GET | `/api/v1/publico/painel/{lojaId}/stream` | Stream SSE do painel |

O contrato completo está em [`api/openapi.yaml`](api/openapi.yaml).

## Estrutura do projeto

```
cmd/api, cmd/seed        # binários (API e seed de dev)
internal/                # auth, handler, events (SSE), metrics, audit, ratelimit, querier (sqlc)
queries/*.sql            # fonte do sqlc (rode `sqlc generate` após editar)
migrations/              # goose (aditivas; nunca editar uma já aplicada)
api/openapi.yaml         # contrato servido em /openapi.yaml e /docs
web/src/app              # rotas Next (dashboard, operacao, publico, plataforma, painel)
web/src/components       # UI (ui/, dashboard/, plataforma/, public/)
web/src/lib              # api/ (server-only), auth/, date.ts
e2e/                     # Playwright (fluxo completo, plataforma, operador)
loadtest/                # k6 (API + SSE)
observability/           # Prometheus + Grafana + alertas
plans/                   # plano de execução/continuidade (fonte de verdade)
```

## Comandos Makefile

| Comando | Descrição |
|---------|-----------|
| `make up` | Sobe o container PostgreSQL |
| `make down` | Para o container PostgreSQL |
| `make run` | Roda a API localmente |
| `make migrate-up` | Executa migrations (up) |
| `make migrate-down` | Reverte a última migration |
| `make test` | Roda testes com race detector |
| `make build` | Compila o binário em `bin/api` |
| `make vet` | Executa `go vet` |
| `make fmt` | Executa `gofmt` |
| `make install-tools` | Instala goose e sqlc |
| `make sqlc-generate` | Gera código sqlc |

## Validação antes de entregar

```bash
go build ./... && go vet ./... && go test -race ./...

cd web && npx tsc --noEmit && npm run lint

docker compose -f docker-compose.dev.yml config > /dev/null
curl -sk https://localhost:8443/health
curl -sk https://localhost:8443/ready
curl -sk -o /dev/null -w "%{http_code}\n" https://localhost:8443/docs
curl -sk -o /dev/null -w "%{http_code}\n" https://localhost:8443/metrics

cd e2e && npx playwright test
```

### Testes E2E (Playwright)

```bash
cd e2e
npm install
npx playwright install chromium
npx playwright test
```

Detalhes em [`e2e/README.md`](e2e/README.md).

### Load test (k6)

```bash
k6 run --summary-export=loadtest/summary.json loadtest/k6.js
# smoke: API_VUS=2 SSE_VUS=2 DURATION=10s k6 run loadtest/k6.js
```

Relatório em [`loadtest/REPORT.md`](loadtest/REPORT.md).

## Observabilidade

```bash
docker compose -f docker-compose.dev.yml -f observability/docker-compose.observability.yml up -d
```

- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3001` (admin/admin)

Métricas expostas: requisições por status, latência, clientes SSE, eventos SSE
entregues e tickets criados. Alertas e dashboard em [`observability/`](observability/README.md).

## Segurança e armadilhas conhecidas

1. **nginx + Next 16**: `location /` precisa de `proxy_http_version 1.1` + `Upgrade`/`Connection`
   (`$connection_upgrade`); sem isso o HMR falha e nenhum botão/formulário responde em `:8443`.
2. **`X-Forwarded-Host` com porta** (`$http_host`, não `$host`): o Next 16 compara com o
   `Origin` das Server Actions; com `$host` o login retorna 500.
3. **Cookies de sessão**: `access_token` (15 min) e `refresh_token` (7 dias), ambos httpOnly.
   Em dev com cert self-signed, `Secure=false` e `SameSite=lax`.
4. **Rate limit de login**: em dev está desativado (`LOGIN_RATE_LIMIT_DISABLED=true` no
   `docker-compose.dev.yml`). Em produção é 5/15min por email e 10/min por IP.
5. **Fuso dos tickets**: o "dia" é `APP_TIMEZONE`; no frontend use
   `todayInOperationTimezone()` de `web/src/lib/date.ts`.
6. **Migrations aditivas**: nunca edite uma migration já aplicada; crie uma nova.

## Documentação relacionada

- Guia canônico para agentes/pessoas: [`AGENTS.md`](AGENTS.md)
- Status do backlog, decisões e histórico: [`plans/plano-execucao-continuidade.md`](plans/plano-execucao-continuidade.md)
- E2E: [`e2e/README.md`](e2e/README.md) · Load test: [`loadtest/REPORT.md`](loadtest/REPORT.md)
- Observabilidade: [`observability/README.md`](observability/README.md)
