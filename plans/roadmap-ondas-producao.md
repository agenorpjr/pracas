# Roadmap de Ondas — Produção Confiável, Escala e Produto

> Documento de execução das três ondas de evolução do Chamada Praças.
> A fonte de verdade do backlog histórico continua sendo
> [`plans/plano-execucao-continuidade.md`](plano-execucao-continuidade.md).
> Este arquivo organiza **o que falta** para sair de "produção de teste" para
> "produção confiável" e, depois, para produto comercial.
>
> **Criado em:** 2026-12-04
> **Status:** Onda 1 em execução (6/12 itens concluídos) · Ondas 2 e 3 planejadas

---

## 0. Como usar este documento

- Cada tarefa tem **ID**, **problema**, **ação**, **arquivos**, **critério de aceite** e **risco**.
- A ordem dentro de cada onda é a ordem de execução sugerida.
- Nada aqui deve ser validado em produção: todo trabalho é feito e primeiro no
  stack de dev (`docker-compose.dev.yml`) e, quando aplicável, no stack de
  validação de produção (`docker-compose.local.yml`).
- Ao concluir uma tarefa: rodar a validação da onda, update
  `plans/roadmap-ondas-producao.md` e `plans/plano-execucao-continuidade.md`
  (seções 2.8, 6 e 8) e commitar em português (`tipo(escopo): descricao`).

Legenda: `[ ]` pendente · `[-]` em andamento · `[x]` concluído

---

## 1. Estado atual (resumo)

O produto está **funcionalmente maduro**: backlog 5.1–5.59 fechado, autenticação
completa, autorização multi-tenant, tickets transacionais, SSE em tempo real,
super-admin de plataforma, auditoria, métricas, OpenAPI, E2E, k6, CI e
observabilidade. O que falta é **confiabilidade operacional** (TLS real, backup
offsite, alertas reais, retenção de dados) e **escala** (N+1 do painel, limites
silenciosos, observabilidade de host).

O que **não** deve ser mexido sem necessidade:

- Protocolo transacional de tickets (`pg_advisory_xact_lock`, `sequencia` NOT NULL,
  eventos pós-commit) — [`internal/handler/ticket_tx.go`](../internal/handler/ticket_tx.go).
- Auth com access 15 min + refresh 7 dias rotativo e sessões revogáveis —
  [`internal/handler/auth.go`](../internal/handler/auth.go).
- SSE com Redis pub/sub opcional, seq global, TTL e re-auth de 60s —
  [`internal/handler/publico.go`](../internal/handler/publico.go).
- Autorização por escopo + super-admin cross-tenant —
  [`internal/auth/authorization.go`](../internal/auth/authorization.go).
- Armadilhas de nginx/Next 16 documentadas em [`AGENTS.md`](../AGENTS.md).

---

## 2. Onda 1 — Produção confiável (P0)

**Objetivo:** o sistema pode receber clientes reais com TLS válido, backup
recuperável, alertas que chegam em alguém e dados que não crescem para sempre.

**Duração estimada:** 1–2 dias de trabalho focado.

### Status da Onda 1 (2026-12-04)

| Item | Status |
|---|---|
| 1.1 TLS real | 🟡 config pronto (`pracas.intelligate.com.br`); falta DNS + `scripts/issue-cert.sh` |
| 1.2 `/metrics` protegido | 🟡 `METRICS_TOKEN` no example; falta definir o valor |
| 1.3 Healthcheck real | ✅ implementado |
| 1.4 Limpeza de sessões | ✅ implementado |
| 1.5 Retenção de `audit_logs` | ✅ implementado |
| 1.6 Backup offsite | 🟡 script com rclone; falta escolher o storage |
| 1.7 Rotação de segredos | ⏳ ação operacional |
| 1.8 Observabilidade em produção | 🟡 e-mail como canal padrão; falta SMTP |
| 1.9 Spoof de `X-Forwarded-For` | ✅ implementado |
| 1.10 Rate limits × NAT | ⏳ decisão |
| 1.11 Deriva do `.env.production.example` | ✅ implementado |
| 1.12 Serviço `migrate` | ✅ implementado |

### 1.1 TLS real e renovação de certificado

- **Problema:** o nginx aponta para `/etc/letsencrypt/live/seu-dominio.com/`
  ([`nginx/conf.d/chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf:26))
  e o entrypoint gera **self-signed** quando não existe certificado
  ([`nginx/entrypoint.sh`](../nginx/entrypoint.sh:13)). O serviço `certbot` só
  roda `renew` ([`docker-compose.prod.yml`](../docker-compose.prod.yml:150)) —
  não emite o primeiro certificado e não recarrega o nginx após renovar.
- **Ação:**
  1. Emitir o certificado Let's Encrypt via webroot (`certbot certonly --webroot`).
  2. Trocar `server_name _` pelo domínio real
     ([`nginx/conf.d/chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf:5)).
  3. Adicionar `--deploy-hook` no `certbot` para `nginx -s reload`.
  4. Em produção, remover o fallback self-signed (ou deixá-lo apenas para
     homologação, controlado por variável).
- **Aceite:** `curl -v https://<dominio>/health` sem aviso de certificado;
  renovação simulada (`certbot renew --dry-run`) recarrega o nginx.
- **Risco:** alto se ficar como está (HSTS com cert inválido quebra o navegador).

### 1.2 Proteger `/metrics`

- **Problema:** `METRICS_TOKEN=${METRICS_TOKEN:-}` fica vazio por padrão
  ([`docker-compose.prod.yml`](../docker-compose.prod.yml:57)) e o nginx publica
  `/metrics` ([`nginx/conf.d/chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf:147)).
- **Ação:** definir token forte no `.env.production` e/ou restringir por IP no
  nginx (`allow/deny`). Documentar no `.env.production.example`.
- **Aceite:** `curl https://<dominio>/metrics` sem Bearer retorna 401; com Bearer
  retorna as métricas.
- **Risco:** médio (exposição de cardinalidade e nomes de lojas).

### 1.3 Healthcheck real no deploy e nos containers

- **Problema:** [`scripts/deploy.sh`](../scripts/deploy.sh:125) testa
  `curl -sf http://localhost/health` e `http://localhost/`
  ([`scripts/deploy.sh`](../scripts/deploy.sh:141)). O nginx responde **301**
  para HTTPS, então o `curl` "passa" sem validar API nem web. Além disso, os
  serviços `api` e `web` não têm `healthcheck` no
  [`docker-compose.prod.yml`](../docker-compose.prod.yml:42).
- **Ação:**
  1. Trocar para `curl -fsk https://localhost/health` e `https://localhost/ready`.
  2. Adicionar `healthcheck` nos serviços `api` e `web`. O distroless não tem
     `curl`/`wget`; o caminho mais limpo é adicionar uma flag `-healthcheck` no
     binário Go que faz GET local e retorna 0/1.
  3. Usar `depends_on: condition: service_healthy` onde fizer sentido.
- **Aceite:** deploy falha quando a API está fora; `docker compose ps` mostra
  `healthy` para api/web.
- **Risco:** alto (deploy silenciosamente quebrado).

### 1.4 Limpeza de sessões expiradas

- **Problema:** `DeleteSessoesExpiradas` existe
  ([`queries/sessao.sql`](../queries/sessao.sql:28)) mas **não é chamada em
  lugar nenhum**. A tabela `sessoes` cresce indefinidamente.
- **Ação:** job periódico (goroutine com ticker no
  [`cmd/api/main.go`](../cmd/api/main.go:1) ou cron/pg_cron) chamando a query.
  Frequência sugerida: 1x/dia.
- **Aceite:** após o job, `SELECT count(*) FROM sessoes WHERE expira_em < NOW()`
  retorna 0; teste unitário/integração do job.
- **Risco:** baixo (crescimento lento, mas inevitável).

### 1.5 Retenção de `audit_logs`

- **Problema:** a tabela é criada sem TTL/particionamento
  ([`migrations/000014_create_audit_logs.sql`](../migrations/000014_create_audit_logs.sql:4)).
- **Ação:** definir retenção (ex.: 180 dias) e job de expurgo; se compliance
  exigir, particionar por mês. Documentar a decisão.
- **Aceite:** job remove registros antigos; retenção documentada.
- **Risco:** baixo.

### 1.6 Backup offsite + teste de restore + alerta

> **Sugestão de storage (Oracle Cloud):** use o **OCI Object Storage** — está na
> mesma nuvem do servidor, tem camada Always Free (20 GB) e não cobra egress.
> Alternativas simples com rclone: **Backblaze B2** (10 GB grátis) e
> **Cloudflare R2** (10 GB grátis, sem egress). O script já suporta qualquer
> destino rclone via `BACKUP_REMOTE`.
>
> Setup resumido (OCI):
> 1. Crie um bucket (ex.: `chamada-pracas-backups`) e um *Customer Secret Key*
>    (S3 compatibility) ou API key.
> 2. `rclone config` → novo remote `oci` (provider `Oracle Cloud Storage` ou
>    `S3` com endpoint `https://<namespace>.compat.objectstorage.<region>.oraclecloud.com`).
> 3. No `.env.production`: `BACKUP_REMOTE=oci:chamada-pracas-backups`.
> 4. Teste: `rclone lsd oci:` e `./scripts/backup.sh`.

- **Problema:** o backup vai para `/mnt/block-volume/backups`
  ([`scripts/backup.sh`](../scripts/backup.sh:8)) — o mesmo volume do Postgres
  ([`docker-compose.prod.yml`](../docker-compose.prod.yml:174)). Se o volume
  morrer, perde banco **e** backup. Não há teste de restore nem alerta de falha.
- **Ação:**
  1. Copiar o dump para storage externo (S3/OCI Object Storage).
  2. Agendar teste de restore periódico (ex.: semanal) em banco descartável.
  3. Alertar quando o backup falhar (webhook/e-mail).
  4. Para RPO menor que 24h, avaliar WAL archiving/pgBackRest.
- **Aceite:** restore de um dump em banco limpo funciona; alerta dispara em falha
  simulada.
- **Risco:** alto (perda de dados).

### 1.7 Rotação de segredos e histórico do git

- **Problema:** `.env`, `cookies*.txt` e `*.pem` existem no workspace mas **não
  estão rastreados** (confirmado com `git ls-files`). Ainda falta a ação
  operacional do item 5.5: rotacionar `JWT_SECRET`/senhas e avaliar
  `git filter-repo` no histórico.
- **Ação:** rotacionar as chaves já expostas; se o repositório já foi
  compartilhado, limpar o histórico com `git filter-repo`.
- **Aceite:** `git log -p` não contém segredos; chaves antigas invalidadas.
- **Risco:** alto se o histórico vazou.

### 1.8 Observabilidade em produção com canal real

- **Problema:** o overlay é separado
  ([`observability/docker-compose.observability.yml`](../observability/docker-compose.observability.yml:1))
  e o Alertmanager aponta por padrão para o `webhook-sink` de dev
  ([`observability/docker-compose.observability.yml`](../observability/docker-compose.observability.yml:39)).
  O Grafana sobe com `admin/admin`
  ([`observability/docker-compose.observability.yml`](../observability/docker-compose.observability.yml:69)).
- **Ação:** subir o overlay em produção, configurar canal real
  (Slack/Teams/e-mail/PagerDuty), remover o `webhook-sink` e trocar a senha do
  Grafana.
- **Aceite:** alerta de teste chega no canal real; Grafana sem credencial padrão.
- **Risco:** alto (alertas que ninguém vê).

### 1.9 Corrigir spoof de `X-Forwarded-For` no rate limit

- **Problema:** `getClientIP` pega o **primeiro** IP do `X-Forwarded-For`
  ([`internal/handler/auth.go`](../internal/handler/auth.go:49)). O nginx usa
  `$proxy_add_x_forwarded_for`, que **anexa** o IP real ao header enviado pelo
  cliente — o primeiro valor é controlado pelo atacante.
- **Ação:** priorizar `X-Real-IP` (o nginx define como `$remote_addr`) ou pegar o
  último IP confiável da cadeia. Vale também para o IP da auditoria
  ([`internal/handler/audit.go`](../internal/handler/audit.go:55)).
- **Aceite:** teste com `X-Forwarded-For` forjado não burla o lockout; IP
  registrado na auditoria é o real.
- **Risco:** médio (bypass de rate limit/lockout).

### 1.10 Revisar rate limits do nginx para NAT de restaurante

- **Problema:** `limit_conn sse_conn 10` e `limit_req zone=api rate=100r/m` são
  **por IP** ([`nginx/nginx.conf`](../nginx/nginx.conf:52)). Restaurantes costumam
  sair por um único IP público; vários painéis/operadores atrás do mesmo NAT
  podem estourar o limite.
- **Ação:** revisar os limites (subir SSE por IP, separar operação de painel) e
  documentar. O rate limit da aplicação é in-memory por instância — com 1 réplica
  está ok, mas documente que não é distribuído.
- **Aceite:** cenário com vários painéis atrás do mesmo IP não recebe 429
  indevidamente; abuso continua bloqueado.
- **Risco:** médio (falso positivo em produção).

### 1.11 Limpar deriva do `.env.production.example`

- **Problema:** o arquivo lista `RATE_LIMIT_LOGIN`, `RATE_LIMIT_API`,
  `RATE_LIMIT_SSE`, `METRICS_ENABLED`, `METRICS_PORT`, `LOG_LEVEL` e
  `LOG_FORMAT` ([`.env.production.example`](../.env.production.example:45)), mas
  o [`internal/config/config.go`](../internal/config/config.go:36) **não lê
  nenhuma delas**.
- **Ação:** remover do example ou implementar de fato (o `LOG_LEVEL` é o mais
  útil).
- **Aceite:** toda variável do example é lida pelo código ou removida.
- **Risco:** baixo (confusão operacional).

### 1.12 Verificar o serviço `migrate` no `up -d`

- **Problema:** o serviço `migrate` tem entrypoint `goose` sem comando default
  ([`Dockerfile.migrate`](../Dockerfile.migrate:19)) e o `deploy.sh` só aplica
  migrations com `--migrate` ([`scripts/deploy.sh`](../scripts/deploy.sh:100)).
  Confirme se o `docker compose up -d` não tenta rodar o `migrate` sem argumentos
  e falha silenciosamente.
- **Ação:** dar comando default `up` no compose ou colocar o serviço em
  `profiles: ["migrate"]`.
- **Aceite:** `docker compose up -d` não executa migrations por acidente;
  `./scripts/deploy.sh --migrate` aplica corretamente.
- **Risco:** médio (migration não aplicada ou aplicada sem intenção).

---

## 3. Onda 2 — Escala e operação (P1)

**Objetivo:** o sistema aguenta crescimento de tenants, praças e painéis sem
degradar, e a operação consegue diagnosticar problemas rapidamente.

**Duração estimada:** 3–5 dias.

### 2.1 Eliminar N+1 no snapshot do painel

- **Problema:** [`buildPainelSnapshot()`](../internal/handler/publico.go:65) faz
  1 query por praça ([`internal/handler/publico.go`](../internal/handler/publico.go:96)).
  Com muitas praças e muitos painéis reconectando, isso pesa.
- **Ação:** query agregada (tickets de todas as praças da loja em uma consulta) e
  agrupamento em memória.
- **Aceite:** 1–2 queries por snapshot independente do número de praças; teste de
  contagem de queries.
- **Risco:** médio (performance em pico).

### 2.2 Remover limite silencioso de 100 praças

- **Problema:** [`ListPracasByLoja`](../internal/handler/publico.go:74) usa
  `Limit: 100`; acima disso o painel trunca sem avisar.
- **Ação:** paginar ou validar o limite com erro explícito; documentar o máximo.
- **Aceite:** loja com >100 praças não perde praças silenciosamente.
- **Risco:** baixo.

### 2.3 Robustez do Redis (reconexão e readiness)

- **Problema:** se o Redis estiver fora no boot, a API não sobe
  ([`cmd/api/main.go`](../cmd/api/main.go:70)). Verificar se o `RedisBus`
  reconecta sozinho após queda e se o `/ready` reflete isso
  ([`internal/handler/health.go`](../internal/handler/health.go:34)).
- **Ação:** testar queda/retorno do Redis; se necessário, adicionar retry/backoff
  e um estado degradado explícito.
- **Aceite:** Redis reiniciado não derruba a API; `/ready` fica 503 enquanto o
  bus estiver indisponível e volta a 200 sozinho.
- **Risco:** médio (indisponibilidade do painel).

### 2.4 Correlação de logs com request-id

- **Problema:** o [`Logging`](../internal/middleware/logging.go:11) não lê/propaga
  `X-Request-ID`; o nginx já registra `$request_id`.
- **Ação:** gerar/propagar request-id no middleware e incluí-lo no zerolog.
- **Aceite:** log da API e log do nginx do mesmo request têm o mesmo ID.
- **Risco:** baixo (diagnóstico).

### 2.5 Métricas de host e alertas de disco/memória

- **Problema:** não há `node_exporter`/cAdvisor no overlay — sem alerta de disco
  cheio, memória ou CPU.
- **Ação:** adicionar `node_exporter` (e cAdvisor se útil) ao overlay, criar
  alertas de disco >80%, memória >90% e CPU sustentada.
- **Aceite:** alerta de disco dispara em teste; dashboard mostra host.
- **Risco:** alto (disco cheio derruba Postgres).

### 2.6 Logs centralizados

- **Problema:** hoje só `docker logs`.
- **Ação:** avaliar Loki (ou similar) no overlay; reter 7–30 dias.
- **Aceite:** busca por request-id/tenant nos logs de API e web.
- **Risco:** baixo.

### 2.7 Supply chain: Dependabot/Renovate + scan de imagem

- **Proção:** não há atualização automatizada de dependências nem scan de imagem.
- **Ação:** habilitar Dependabot/Renovate e Trivy no CI; gerar SBOM.
- **Aceite:** PRs automáticos de dependências; CI falha em CVE crítica.
- **Risco:** médio (segurança).

### 2.8 Coverage gate no CI

- **Problema:** o CI roda testes mas não exige cobertura mínima.
- **Ação:** medir cobertura e definir gate gradual (ex.: 60% agora, subir depois).
- **Aceite:** CI falha abaixo do limite.
- **Risco:** baixo.

### 2.9 Worker de auditoria

- **Problema:** [`PostgresRecorder.Record()`](../internal/audit/audit.go:52)
  dispara uma goroutine por evento; em pico pode gerar muitas goroutines e perder
  eventos no shutdown.
- **Ação:** canal bufferizado + worker(s) com flush no shutdown.
- **Aceite:** auditoria não perde eventos no shutdown gracioso; goroutines
  limitadas.
- **Risco:** baixo.

### 2.10 PITR (WAL archiving)

- **Problema:** Postgres sem `archive_mode`/WAL archiving — RPO de 24h (dump
  diário).
- **Ação:** avaliar pgBackRest/WAL-G se o negócio exigir RPO menor.
- **Aceite:** restore point-in-time testado.
- **Risco:** médio (perda de até 24h de dados).

### 2.11 Retenção/arquivamento de tickets

- **Problema:** o histórico cresce para sempre.
- **Ação:** definir arquivamento anual (tabela de histórico ou export para
  storage frio).
- **Aceite:** tabela `tickets` com tamanho controlado; consultas históricas
  continuam funcionando.
- **Risco:** baixo.

### 2.12 2FA para super-admin

- **Problema:** o perfil cross-tenant é o de maior risco e hoje só tem senha.
- **Ação:** TOTP (ex.: `pquerna/otp`) com recovery codes.
- **Aceite:** login do super-admin exige TOTP; teste de recovery.
- **Risco:** alto (comprometimento cross-tenant).

### 2.13 Gestão de sessões ativas

- **Problema:** `GetSessoesByUsuario` existe mas não há tela para listar/revogar
  sessões.
- **Ação:** endpoint + tela em `/plataforma` (super-admin) e/ou `/dashboard`
  (admin do tenant).
- **Aceite:** revogar sessão derruba o refresh correspondente.
- **Risco:** baixo.

### 2.14 Endurecer CSP

- **Problema:** `script-src` com `unsafe-inline`/`unsafe-eval`
  ([`nginx/conf.d/chamada-pracas.conf`](../nginx/conf.d/chamada-pracas.conf:45)).
- **Ação:** usar nonce do Next quando possível; remover `unsafe-eval` em produção.
- **Aceite:** app funciona sem `unsafe-eval`; CSP report-only antes de enforce.
- **Risco:** médio (quebra de scripts se feito sem cuidado).

### 2.15 Reavaliar `ip_hash` no upstream

- **Problema:** com Redis pub/sub não é necessário; com múltiplas réplicas pode
  desbalancear ([`nginx/nginx.conf`](../nginx/nginx.conf:71)).
- **Ação:** remover `ip_hash` quando houver mais de uma réplica e Redis ativo.
- **Aceite:** balanceamento estável com 2 réplicas.
- **Risco:** baixo.

---

## 4. Onda 3 — Produto (P2)

**Objetivo:** transformar o MVP operacional em produto com valor percebido e
capacidade de cobrança.

**Duração estimada:** contínuo.

### 3.1 Relatórios/analytics

- Tempo médio de atendimento, volume por praça, pico por hora, taxa de retirada,
  tempo entre chamada e retirada.
- **Aceite:** tela de relatórios com filtro por período/loja/praça e export CSV.

### 3.2 Reset de senha self-service

- Hoje é operação manual do admin.
- **Aceite:** fluxo por e-mail com token de uso único e expiração curta.

### 3.3 Notificações operacionais

- Alertar quando um ticket chamado não é retirado em X minutos.
- **Aceite:** notificação no painel/operador e/ou e-mail/webhook.

### 3.4 Onboarding self-service de tenant

- Hoje só o super-admin cria empresa/admin.
- **Aceite:** cadastro guiado com verificação de e-mail e criação do primeiro
  admin.

### 3.5 Acessibilidade automatizada

- Adicionar `axe` no Playwright e corrigir violações críticas.
- **Aceite:** suíte E2E falha em violação crítica.

### 3.6 PWA/offline para o painel

- Reconexão SSE já existe; um service worker ajudaria em rede instável.
- **Aceite:** painel abre offline com último snapshot e reconecta sozinho.

### 3.7 Billing/planos

- Se o produto for comercializado como SaaS, ainda não há controle de
  assinatura/limites por tenant.
- **Aceite:** plano por tenant, limites e cobrança (gateway a definir).

---

## 5. Limpeza técnica

### 5.1 Apagado nesta sessão (2026-12-04)

| Item | Motivo |
|---|---|
| `{cmd/` | Diretório acidental criado por expansão de shell; não faz parte do projeto. |
| `web/public/file.svg`, `globe.svg`, `next.svg`, `vercel.svg`, `window.svg` | Assets padrão do Next.js sem nenhuma referência no código. |
| `internal/middleware/payload.go` + `payload_test.go` | Código morto: o middleware global foi removido no item 5.14; só os próprios testes o referenciavam. |
| `plans/handoff-proxima-janela.md` | Handoff de janela já executado; tarefas concluídas. |
| `plans/plano-continuidade.md` | Plano antigo (pós-MVP) superseded por `plano-execucao-continuidade.md`. |
| `cookies*.txt` | Artefatos locais de teste de login (não rastreados). |

### 5.2 Candidatos a remoção manual (exigem confirmação)

| Item | Observação |
|---|---|
| `.env` | Config local de dev; **não apagar** sem substituir. |
| `localhost+*.pem` / `*-key.pem` | Certificados mkcert locais; não são usados pelo stack Docker. |
| `docker-compose.yml` (raiz) | Legado (só Postgres) usado por `make up`/`make down`; remover exige atualizar o Makefile. |
| `scripts/migrate.sh` | Conveniência; o Makefile já cobre `migrate-up`/`migrate-down`. |
| `scripts/validate-local.sh` | Validação manual do stack local; útil, mas não referenciado no README/CI. |
| `RESUMO_PROJETO.md` | Resumo executivo; manter enquanto estiver atualizado. |

### 5.3 Não apagar

- `nginx/certs/localhost.crt` e `localhost.key` — montados pelo
  [`docker-compose.dev.yml`](../docker-compose.dev.yml:15).
- `internal/handler/publico_page.go` — define `RegisterPublicoRoutes`, usado em
  [`cmd/api/main.go`](../cmd/api/main.go:211).
- `migrations/` — histórico imutável.
- `plans/plano-execucao-continuidade.md` — fonte de verdade do backlog.

---

## 6. Ordem de execução e dependências

```
Onda 1
  1.1 TLS ──► 1.8 Observabilidade (depende de domínio)
  1.2 /metrics
  1.3 Healthcheck
  1.4 Sessões ──► 1.5 Audit
  1.6 Backup
  1.7 Segredos
  1.9 XFF ──► 1.10 Rate limits
  1.11 .env
  1.12 migrate

Onda 2
  2.1 N+1 ──► 2.2 Limite de praças
  2.3 Redis
  2.4 Request-id ──► 2.6 Logs centralizados
  2.5 Host metrics
  2.7 Supply chain
  2.8 Coverage
  2.9 Audit worker
  2.10 PITR
  2.11 Retenção de tickets
  2.12 2FA
  2.13 Sessões ativas
  2.14 CSP
  2.15 ip_hash

Onda 3
  3.1 Relatórios ──► 3.7 Billing
  3.2 Reset de senha
  3.3 Notificações
  3.4 Onboarding
  3.5 Acessibilidade
  3.6 PWA
```

---

## 7. Validação por onda

### Onda 1

```bash
go build ./... && go vet ./... && go test -race ./...
cd web && npx tsc --noEmit && npm run lint
docker compose -f docker-compose.dev.yml config > /dev/null
curl -fsk https://localhost:8443/health
curl -fsk https://localhost:8443/ready
curl -fsk -o /dev/null -w "%{http_code}\n" https://localhost:8443/docs
curl -fsk -o /dev/null -w "%{http_code}\n" https://localhost:8443/metrics
cd e2e && npx playwright test
```

### Onda 2

- Teste de carga k6 com 2 réplicas da API + Redis.
- Teste de queda/retorno do Redis.
- Teste de restore PITR (se implementado).
- `promtool check rules` e `amtool check-config`.

### Onda 3

- E2E dos novos fluxos (relatórios, reset de senha, notificações).
- `axe` sem violações críticas.

---

## 8. Decisões pendentes

1. **Domínio real** de produção (para TLS e `server_name`).
2. **Canal de alerta** preferido (Slack, Teams, e-mail, PagerDuty).
3. **Storage externo** para backup (S3, OCI Object Storage, outro servidor).
4. Se o sistema vai **abrir para clientes pagantes** agora (define urgência de
   2FA, billing e PITR).
5. Se o **histórico do git** já foi compartilhado (define `git filter-repo`).
6. **RPO/RTO** aceitáveis (define PITR e frequência de backup).

---

## 9. Changelog

- **2026-12-04:** documento criado; Onda 1 iniciada; limpeza técnica da seção 5.1
  aplicada.
- **2026-12-04 (Onda 1, parte 1):** implementados 1.3 (healthcheck real no
  binário + compose + deploy), 1.4/1.5 (`internal/maintenance` com limpeza de
  sessões e retenção de auditoria), 1.9 (IP confiável via `X-Real-IP`/último
  `X-Forwarded-For`), 1.11 (`.env.production.example` alinhado ao código) e 1.12
  (`migrate` em profile explícito). Itens 1.1, 1.2, 1.6, 1.7, 1.8 e 1.10
  dependem de domínio, storage, canal de alerta ou decisão de produto.
- **2026-12-04 (Onda 1, parte 2):** domínio `pracas.intelligate.com.br`
  configurado no nginx/entrypoint; criados `scripts/issue-cert.sh` (emissão
  inicial) e `scripts/renew-cert.sh` (renovação + reload); Alertmanager com
  e-mail como canal padrão; `scripts/backup.sh` com cópia offsite opcional via
  rclone (`BACKUP_REMOTE`); `.env.production.example` com `CERT_DOMAIN`,
  `CERTBOT_EMAIL`, SMTP e backup.
