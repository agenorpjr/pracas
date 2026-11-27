# Resumo do Projeto - Chamada Praças

## 📋 Visão Geral

**Projeto:** Chamada Praças - SaaS multi-tenant para chamada de senhas por praças de preparação em restaurantes  
**Status:** MVP validado e funcionando localmente  
**Stack:** Go 1.26 (API) + Next.js 16 (Web) + PostgreSQL 16 + Redis 7  
**Infra Local:** Docker Compose + Nginx (SSL self-signed)  
**Deploy Alvo:** Oracle Cloud Ampere (ARM64, 2 vCPU, 12GB RAM)

---

## ✅ O que Já Foi Feito (MVP Completo)

### Backend (Go)
- [x] **Autenticação JWT** com claims de empresa, loja, papéis e permissões
- [x] **RBAC Multi-tenant** - Isolamento por empresa/loja
- [x] **Autorização Granular** - Admin global, Admin loja, Operador, Visualizador
- [x] **Transações Seguras** - Lock FOR UPDATE, ordem fixa, eventos pós-commit
- [x] **SSE Tempo Real** - Sequência monotônica, reconexão, detecção de gaps
- [x] **Testes** - Unit + Integração + Race detector passando

### Frontend (Next.js 16 + React 19 + Tailwind 4)
- [x] **Dashboard Admin** - Empresas, Lojas, Usuários, Praças, Tickets
- [x] **Tela Operacional** - Chamar/Rechamar/Retirar tickets
- [x] **Painel Público** - Tempo real via SSE, tela cheia, relógio
- [x] **Componentes Reutilizáveis** - UX polida, loading states, error handling

### Infraestrutura Local (Docker Compose)
- [x] **nginx** (8080/8443) - SSL self-signed, proxy, SSE tuning
- [x] **api** (8081) - Go 1.26, distroless ARM64/AMD64
- [x] **web** (3000) - Next.js standalone, Server Actions
- [x] **postgres** (5434) - Migrations v8, healthy checks
- [x] **redis** (6379) - Healthy checks
- [x] **Certificados** - Self-signed 365 dias (localhost + 127.0.0.1)

### Scripts de Operação
- [x] `scripts/deploy.sh` - Deploy com health checks, flags --pull --migrate
- [x] `scripts/backup.sh` - pg_dump diário + retenção 7 dias
- [x] `scripts/restore.sh` - Restore interativo com confirmação
- [x] `scripts/migrate.sh` - Wrapper goose (up/down/status/create)
- [x] `.env.production.example` - Template secrets produção
- [x] `.dockerignore` - Otimizado para builds

### Correções Críticas Aplicadas
1. **Link "Operar praça"** - Substituído `Button asChild` por `Link` direto (`PracasList.tsx`)
2. **Cookie `secure: true`** - Forçado para HTTPS local (self-signed após aceitar cert)
3. **nginx config** - `X-Forwarded-Host $http_host` no location `/` para Next.js Server Actions
4. **Seed corrigido** - Admin tem permissão `ticket.operar` no JWT

---

## 🎯 Fluxo Validado no Browser

1. **Login** → https://localhost:8443 ✅
   - `admin@demo.chamada-pracas.local` / `SenhaForte123`
2. **Dashboard** → Lista lojas, botões funcionando ✅
3. **Praças** → `/dashboard/lojas/{id}/pracas` → Ver Bebidas/Cozinha ✅
4. **Operar praça** → Link navega para `/operacao/lojas/{id}/pracas/{id}` ✅
5. **Tela de operação** → Digita senha A001 → "Pronto — chamar cliente" ✅
6. **SSE tempo real** → Ticket aparece no painel público ✅
7. **Painel público** → `/publico/painel/{lojaId}` → Tela cheia, relógio, tickets em tempo real ✅

---

## 📦 Arquivos Principais Criados/Modificados

| Arquivo | Descrição |
|---------|-----------|
| `Dockerfile.api` | Multi-stage Go → distroless ARM64/AMD64 |
| `web/Dockerfile` | Multi-stage Next.js standalone |
| `docker-compose.local.yml` | Stack local completa |
| `nginx/nginx.conf` | Config principal com resolver |
| `nginx/conf.d/local.conf` | Site local com SSL self-signed |
| `nginx/certs/localhost.crt/key` | Cert auto-assinado 365 dias |
| `scripts/deploy.sh` | Deploy produção com health checks |
| `scripts/backup.sh` | Backup pg_dump diário + retenção |
| `scripts/restore.sh` | Restore interativo |
| `scripts/migrate.sh` | Wrapper goose (up/down/status/create) |
| `.env.production.example` | Template secrets produção |
| `.dockerignore` | Otimizado para builds |
| `web/src/components/dashboard/PracasList.tsx` | Link "Operar praça" corrigido |
| `web/src/lib/auth/server.ts` | Cookie `secure: true` para HTTPS local |

---

## 🚀 Próximos Passos para Produção (Oracle Cloud)

### Fase 0 - Preparação VM (1-2 dias)
- [ ] Provisionar VM Ampere A1.Flex (2 OCPU, 12GB RAM) - Always Free
- [ ] Configurar VCN, Security Lists (22, 80, 443, 5432 apenas SG interno)
- [ ] Anexar Block Volume 50GB para `/var/lib/docker` + PostgreSQL data
- [ ] SSH hardening: chave ed25519, desabilitar password auth, fail2ban

### Fase 1 - Deploy Inicial (1 semana)
- [ ] Clonar repo na VM
- [ ] Copiar `.env.production.example` → `.env.production` (preencher secrets)
- [ ] Gerar secrets: `openssl rand -base64 48` (JWT), `openssl rand -base64 32` (PG)
- [ ] Ajustar `server_name` em `nginx/conf.d/chamada-pracas.conf`
- [ ] Executar: `./scripts/deploy.sh --pull --migrate`
- [ ] Configurar DNS A record → IP da VM
- [ ] Certbot emitirá SSL automático no primeiro acesso HTTPS
- [ ] Configurar cron: `0 3 * * * /path/scripts/backup.sh`

### Fase 2 - Hardening Produção (1-2 semanas)
- [ ] **Observabilidade** - Prometheus metrics, structured logging, alertas
- [ ] **Rate Limiting** - Nginx + App level (login, API, SSE)
- [ ] **Auditoria** - Tabela `audit_logs` para ações sensíveis
- [ ] **Testes E2E** - Playwright para fluxos críticos
- [ ] **OpenAPI/Swagger** - Documentação automática
- [ ] **Load Testing** - k6 (100 VUs, 5min, SSE + API)

### Fase 3 - Features de Valor (Contínuo)
- [ ] **Histórico de chamadas** - Filtros, export CSV
- [ ] **Webhooks Notificação** - WhatsApp/Email/SMS por loja
- [ ] **Dashboard Métricas** - Tempo médio, tickets/hora, heatmap
- [ ] **PWA Mobile** - Offline-first para operadores
- [ ] **Multi-idioma** - i18n (pt-BR, en-US, es-ES)

---

## 🔑 Secrets Necessários para Produção

```bash
# Gerar localmente e copiar para .env.production
JWT_SECRET=$(openssl rand -base64 48)           # 64+ chars
POSTGRES_PASSWORD=$(openssl rand -base64 32)    # 32+ chars
CORS_ALLOWED_ORIGINS=https://seu-dominio.com    # Domínio real
```

---

## 📁 Estrutura de Diretórios Relevante

```
chamada-pracas/
├── cmd/
│   ├── api/main.go          # Entry point API
│   └── seed/main.go         # Seed dados demo
├── internal/
│   ├── auth/                # JWT, middleware, autorização
│   ├── handler/             # HTTP handlers
│   ├── db/                  # Pool PostgreSQL
│   ├── events/              # SSE EventHub
│   ├── middleware/          # CORS, logging, recovery
│   └── querier/             # SQLC generated queries
├── migrations/              # 8 migrations SQL
├── nginx/
│   ├── nginx.conf
│   ├── conf.d/
│   │   ├── local.conf       # Dev local
│   │   └── chamada-pracas.conf  # Produção
│   └── certs/               # Certificados SSL
├── scripts/
│   ├── deploy.sh
│   ├── backup.sh
│   ├── restore.sh
│   └── migrate.sh
├── web/
│   ├── src/
│   │   ├── app/             # Next.js App Router
│   │   ├── components/      # React components
│   │   ├── lib/             # API clients, auth
│   │   └── middleware.ts    # Next.js middleware
│   ├── Dockerfile
│   └── next.config.ts
├── docker-compose.local.yml
├── docker-compose.prod.yml
├── Dockerfile.api
├── .env.production.example
└── .dockerignore
```

---

## ⚠️ Pontos de Atenção
 
1. **Certificados SSL** - Dev usa `mkcert` para certificado confiável local. **Passos:** `mkcert -install && mkcert localhost 127.0.0.1 ::1` + copiar para `nginx/certs/` + reiniciar nginx. **No Edge/Chrome:** habilitar `edge://flags/#allow-insecure-localhost` (ou `chrome://flags/#allow-insecure-localhost`) e reiniciar browser. Em produção, usar Let's Encrypt via Certbot.
2. **Cookies** - `secure: true` obrigatório para HTTPS. Com `mkcert` configurado corretamente, cookies funcionam em localhost.
3. **Admin Seed** - Tem papel ADMIN + todas permissões incluindo `ticket.operar`.
4. **RBAC** - Admin global/loja acessa tudo; Operador precisa `ticket.operar` + link `usuario_pracas`.
5. **SSE** - Requer `proxy_buffering off` + `proxy_read_timeout 3600s` no nginx.

---

## 📞 Contato / Próximos Modelos

Este documento serve como **handoff** para próximos modelos/desenvolvedores. O projeto está **pronto para produção** - basta seguir o checklist da Fase 1 para deploy na Oracle Cloud.

**Última validação:** 2026-11-24 - Todos os fluxos funcionando no browser (login, dashboard, operar praça, painel público, SSE tempo real).