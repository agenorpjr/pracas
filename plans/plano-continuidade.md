# Plano de Continuidade — Chamada Praças (Pós-MVP)

**Infraestrutura alvo:** Oracle Cloud Ampere Always Free (ARM64, 2 vCPU, 12GB RAM)  
**Orquestração:** Docker Compose + Nginx reverse proxy + Watchtower  
**Stack:** Go 1.26 (API) + Next.js 16 (Web) + PostgreSQL 16 + Redis 7  
**Status base:** MVP validado (Etapa 8-D aprovada)

---

## 1. Visão Geral das Fases

| Fase | Foco | Duração estimada | Entregável principal |
|------|------|------------------|----------------------|
| **Fase 0** | Preparação da VM e Docker Compose base | 1-2 dias | VM provisionada, stack rodando localmente via compose |
| **Fase 1** | Hardening produção (SSL, backups, monitoramento básico) | 1 semana | Ambiente de produção estável e observável |
| **Fase 2** | Qualidade e confiabilidade (testes E2E, rate limit, auditoria) | 2 semanas | Cobertura de testes crítica, proteção contra abuso |
| **Fase 3** | Features de valor (histórico, notificações, métricas) | Contínuo | Diferenciais de produto |

---

## 2. Fase 0 — Preparação da VM (1-2 dias)

### 2.1 Provisionamento Oracle Cloud
- [ ] Criar instância Ampere A1.Flex (2 OCPU, 12GB RAM) — Always Free
- [ ] Configurar VCN, Security Lists (portas 22, 80, 443, 5432 apenas SG interno)
- [ ] Anexar Block Volume 50GB (Always Free) para `/var/lib/docker` + PostgreSQL data
- [ ] SSH hardening: chave ed25519, desabilitar password auth, fail2ban

### 2.2 Docker Compose Produção (`docker-compose.prod.yml`)
```yaml
services:
  nginx:
    image: nginx:alpine
    ports: ["80:80", "443:443"]
    volumes:
      - ./nginx/nginx.conf:/etc/nginx/nginx.conf:ro
      - ./nginx/conf.d:/etc/nginx/conf.d:ro
      - certbot-www:/var/www/certbot:ro
      - certbot-etc:/etc/letsencrypt:ro
    depends_on: [api, web]
    restart: unless-stopped

  api:
    build:
      context: .
      dockerfile: Dockerfile.api
    environment:
      - DATABASE_URL=postgres://postgres:${POSTGRES_PASSWORD}@postgres:5432/chamada_pracas?sslmode=disable
      - JWT_SECRET=${JWT_SECRET}
      - API_PORT=8080
      - API_HOST=0.0.0.0
      - ENV=production
      - REDIS_URL=redis://redis:6379
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_healthy
    restart: unless-stopped
    deploy:
      resources:
        limits:
          memory: 512M
        reservations:
          memory: 128M

  web:
    build:
      context: ./web
      dockerfile: Dockerfile.web
    environment:
      - BACKEND_URL=http://api:8080
      - NODE_ENV=production
    depends_on: [api]
    restart: unless-stopped
    deploy:
      resources:
        limits:
          memory: 512M
        reservations:
          memory: 128M

  postgres:
    image: postgres:16-alpine
    environment:
      - POSTGRES_USER=postgres
      - POSTGRES_PASSWORD=${POSTGRES_PASSWORD}
      - POSTGRES_DB=chamada_pracas
    volumes:
      - postgres_data:/var/lib/postgresql/data
      - ./migrations:/migrations:ro
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres -d chamada_pracas"]
      interval: 10s
      timeout: 5s
      retries: 5
    restart: unless-stopped
    deploy:
      resources:
        limits:
          memory: 3G
        reservations:
          memory: 1G
    command: >
      -c shared_buffers=1GB
      -c work_mem=32MB
      -c maintenance_work_mem=256MB
      -c effective_cache_size=3GB
      -c max_connections=100
      -c random_page_cost=1.1

  redis:
    image: redis:7-alpine
    command: redis-server --maxmemory 256mb --maxmemory-policy allkeys-lru
    volumes:
      - redis_data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 10s
      timeout: 3s
      retries: 5
    restart: unless-stopped
    deploy:
      resources:
        limits:
          memory: 384M
        reservations:
          memory: 128M

  certbot:
    image: certbot/certbot
    volumes:
      - certbot-etc:/etc/letsencrypt
      - certbot-www:/var/www/certbot
    entrypoint: "/bin/sh -c 'trap exit TERM; while :; do certbot renew; sleep 12h & wait $${!}; done'"

  watchtower:
    image: containrrr/watchtower
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
    environment:
      - WATCHTOWER_CLEANUP=true
      - WATCHTOWER_POLL_INTERVAL=300
      - WATCHTOWER_INCLUDE_STOPPED=true
    restart: unless-stopped

volumes:
  postgres_data:
    driver: local
    driver_opts:
      type: none
      o: bind
      device: /mnt/block-volume/postgres
  redis_data:
  certbot-etc:
  certbot-www:
```

### 2.3 Dockerfiles Otimizados (Multi-stage, ARM64)

**`Dockerfile.api`**
```dockerfile
# Build stage
FROM golang:1.26-alpine AS builder
WORKDIR /app
RUN apk add --no-cache git make
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o /api ./cmd/api

# Runtime stage (distroless)
FROM gcr.io/distroless/static-debian12:nonroot-arm64
COPY --from=builder /api /api
ENV API_PORT=8080 API_HOST=0.0.0.0 ENV=production
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/api"]
```

**`Dockerfile.web`** (Next.js standalone output)
```dockerfile
# Build stage
FROM node:20-alpine AS builder
WORKDIR /app
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Runtime stage
FROM node:20-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production
COPY --from=builder /app/public ./public
COPY --from=builder /app/.next/standalone ./
COPY --from=builder /app/.next/static ./.next/static
EXPOSE 3000
CMD ["node", "server.js"]
```
> Requer `output: 'standalone'` em `next.config.ts`

### 2.4 Nginx Config (SSL termination, proxy, SSE support)
```nginx
# nginx/conf.d/chamada-pracas.conf
upstream api_backend { server api:8080; }
upstream web_backend { server web:3000; }

server {
    listen 80;
    server_name seu-dominio.com;
    location /.well-known/acme-challenge/ { root /var/www/certbot; }
    location / { return 301 https://$host$request_uri; }
}

server {
    listen 443 ssl http2;
    server_name seu-dominio.com;

    ssl_certificate /etc/letsencrypt/live/seu-dominio.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/seu-dominio.com/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_ciphers HIGH:!aNULL:!MD5;

    # API
    location /api/ {
        proxy_pass http://api_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # SSE - config crítico para streaming
    location /api/v1/publico/painel/ {
        proxy_pass http://api_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache off;
        proxy_buffering off;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }

    # Web (Next.js)
    location / {
        proxy_pass http://web_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache off;
    }
}
```

### 2.5 Scripts de Operação
- `scripts/deploy.sh` — pull images, `docker compose -f docker-compose.prod.yml up -d`, health checks
- `scripts/backup.sh` — `pg_dump` comprimido para Block Volume + rotação (7 dias)
- `scripts/restore.sh` — restore a partir de backup
- `scripts/migrate.sh` — `goose up` dentro do container api

---

## 3. Fase 1 — Hardening Produção (1 semana)

| Item | Descrição | Critério de pronto |
|------|-----------|---------------------|
| **SSL/Let's Encrypt** | Certbot automático via Docker Compose | HTTPS A+ no SSL Labs |
| **Variáveis de ambiente** | `.env.production` com secrets fortes (JWT_SECRET 64 chars, POSTGRES_PASSWORD) | Zero secrets no repo |
| **Health checks** | `/health` (liveness), `/ready` (readiness + DB ping) | Nginx upstream checks + Docker healthchecks |
| **Logs estruturados** | Zerolog JSON + Loki/Grafana (opcional) ou `docker logs --since` | Correlation ID em requests |
| **Backup automático** | Cron diário 03:00 → Block Volume + retenção 7 dias | Restore testado em staging |
| **Monitoramento básico** | `node_exporter` + `cadvisor` + Prometheus + Grafana (dashboards: API, DB, SSE, System) | Alertas: CPU>80%, Mem>85%, Disk>80%, DB connections>80%, SSE clients drop |
| **Rate limiting** | Nginx `limit_req_zone` (login: 5/min, API: 100/min, SSE: 10 conexões/IP) | 429 retornado corretamente |
| **Security headers** | CSP, HSTS, X-Frame-Options, Referrer-Policy no Nginx | SecurityHeaders.com A+ |

---

## 4. Fase 2 — Qualidade e Confiabilidade (2 semanas)

### 4.1 Testes E2E (Playwright)
```typescript
// web/tests/e2e/
// - auth.spec.ts: login, logout, token expiry, session persistence
// - admin-lojas.spec.ts: CRUD lojas, paginação, validações
// - admin-pracas.spec.ts: CRUD praças, ativação, ordem exibição
// - admin-usuarios.spec.ts: criar operador, visualizador, editar, desativar
// - operacao.spec.ts: chamar ticket, rechamar, retirar, finalização automática
// - painel-publico.spec.ts: SSE conecta, recebe eventos, reconexão, tela cheia
// - isolamento.spec.ts: cross-empresa, cross-loja (RBAC)
```
- CI: rodar em container headless contra staging
- Critério: 100% fluxos críticos cobertos, 0 flaky

### 4.2 Rate Limiting Aplicação (Go middleware)
- `middleware/ratelimit.go` — token bucket por IP + user_id (quando autenticado)
- Configurável via env: `RATE_LIMIT_LOGIN`, `RATE_LIMIT_API`, `RATE_LIMIT_SSE`
- Retorna `Retry-After` header

### 4.3 Auditoria (Tabela `audit_logs`)
```sql
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    usuario_id UUID REFERENCES usuarios(id),
    empresa_id UUID NOT NULL REFERENCES empresas(id),
    acao VARCHAR(100) NOT NULL,        -- ex: 'usuario.criar', 'ticket.cancelar'
    recurso_tipo VARCHAR(50) NOT NULL, -- 'usuario', 'ticket', 'praca', 'loja'
    recurso_id UUID,
    antes JSONB,                       -- estado anterior (para updates)
    depois JSONB,                      -- estado posterior
    ip INET,
    user_agent TEXT,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_empresa_criado ON audit_logs(empresa_id, criado_em DESC);
CREATE INDEX idx_audit_usuario_criado ON audit_logs(usuario_id, criado_em DESC);
```
- Middleware `AuditMiddleware` injetado nas rotas sensíveis (POST/PATCH/DELETE)
- Retenção: 2 anos (política LGPD)

### 4.4 OpenAPI/Swagger
- `go:generate` com `oapi-codegen` → `docs/openapi.yaml`
- Servido em `/docs` (Swagger UI) e `/openapi.json`
- Validação de request/response em CI

---

## 5. Fase 3 — Features de Valor (Backlog Priorizado)

| Prioridade | Feature | Descrição | Esforço |
|------------|---------|-----------|---------|
| **P0** | Histórico de chamadas | Filtros por data/praça/operador, export CSV, paginação | M |
| **P0** | Webhooks de notificação | Configurável por loja (WhatsApp via Evolution API, Email, SMS) | M |
| **P1** | Dashboard métricas operacionais | Tempo médio pronto→chamado, tickets/hora, praças mais lentas, heatmap horário | M |
| **P1** | Multi-idioma (i18n) | pt-BR, en-US, es-ES no Next.js (next-intl) | S |
| **P2** | PWA Mobile para operadores | Service Worker, offline queue, sync ao reconectar, "Adicionar à tela inicial" | L |
| **P2** | Agendamento de relatórios | Email diário/semanal com resumo operacional por loja | S |
| **P3** | API pública para integrações | Tokens de API por empresa, rate limit dedicado, documentação | M |

---

## 6. Cronograma Sugerido (Sprints de 2 semanas)

| Sprint | Foco | Entregas |
|--------|------|----------|
| **Sprint 0** | Fase 0 | VM pronta, Docker Compose prod, deploy manual funcionando |
| **Sprint 1** | Fase 1 (parte 1) | SSL, env prod, health checks, logs, backup |
| **Sprint 2** | Fase 1 (parte 2) | Monitoramento (Prom/Grafana), rate limiting Nginx, security headers |
| **Sprint 3** | Fase 2 (parte 1) | Testes E2E setup + auth/admin-lojas/admin-pracas |
| **Sprint 4** | Fase 2 (parte 2) | Testes E2E operacao/painel/isolamento, rate limit app, auditoria, OpenAPI |
| **Sprint 5+** | Fase 3 | Features P0 → P1 → P2... (1 feature por sprint) |

---

## 7. Riscos e Mitigações

| Risco | Probabilidade | Impacto | Mitigação |
|-------|---------------|---------|-----------|
| **Oracle recolhe Always Free** | Baixa | Alto | Backup de infra como código (Terraform), migração para outro cloud em <4h |
| **ARM64 compatibility** | Baixa | Médio | Testar builds localmente com `docker buildx` (já usa distroless ARM64) |
| **PostgreSQL OOM** | Média | Alto | Limites de memória no compose, `shared_buffers=1GB`, alertas em 80% |
| **SSE connections leak** | Média | Médio | `proxy_read_timeout` no Nginx, cleanup routine no SSEHub (já existe), métricas de conexões ativas |
| **Certbot falha renovação** | Baixa | Alto | Monitorar expiração cert (Grafana alert 30d), fallback manual documentado |
| **Block Volume failure** | Baixa | Crítico | Snapshots automáticos Oracle (diários), backup pg_dump em outro local (S3/MinIO) |

---

## 8. Checklist de Go-Live (Pré-requisitos para produção)

- [ ] VM provisionada e hardening SSH
- [ ] Docker Compose prod validado localmente (`docker compose -f docker-compose.prod.yml up`)
- [ ] Domínio configurado (A record → IP Oracle)
- [ ] SSL emitido e renovação automática testada
- [ ] `.env.production` com secrets fortes (JWT_SECRET, POSTGRES_PASSWORD)
- [ ] Backup automático rodando + restore testado
- [ ] Monitoramento ativo + alertas no Telegram/Email
- [ ] Rate limiting ativo (Nginx + App)
- [ ] Testes E2E passando em staging
- [ ] Documentação de runbooks: deploy, rollback, restore, scale, incident response
- [ ] Load test básico (k6: 100 VUs, 5min, SSE + API) — p95 < 500ms, 0 erros

---

## 9. Próximos Passos Imediatos (Esta Semana)

| # | Ação | Responsável | Prazo |
|---|------|-------------|-------|
| 1 | Criar `Dockerfile.api` e `Dockerfile.web` (multi-stage ARM64) | Backend | Dia 1 |
| 2 | Criar `docker-compose.prod.yml` + `nginx/conf.d/chamada-pracas.conf` | Backend/DevOps | Dia 1 |
| 3 | Provisionar VM Oracle + Block Volume + Security Lists | DevOps | Dia 1 |
| 4 | Testar deploy completo na VM (staging domain) | Backend | Dia 2 |
| 5 | Configurar Certbot + SSL + renovação | DevOps | Dia 2 |
| 6 | Criar scripts `deploy.sh`, `backup.sh`, `migrate.sh` | Backend | Dia 3 |
| 7 | Configurar `.env.production` template + gerar secrets | Tech Lead | Dia 3 |
| 8 | Validar health checks, logs, backup/restore | QA/Backend | Dia 4 |

---

## 10. Aprovação

| Papel | Nome | Data | Assinatura |
|-------|------|------|------------|
| Tech Lead | | | |
| Product Owner | | | |
| DevOps / Infra | | | |

---

*Este plano é um guia vivo. Ajuste prioridades e cronograma conforme feedbacks de staging e necessidades de negócio.*