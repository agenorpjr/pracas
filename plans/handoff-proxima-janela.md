# Handoff — próxima janela (Chamada Praças)

> Copie este arquivo inteiro como prompt da próxima sessão.

## Contexto

Projeto: `/home/agenor/chamada-pracas` — SaaS multi-tenant de chamada de senhas por praças de preparação em restaurantes.

Stack: Go 1.26 + Chi + pgx/v5 + sqlc + zerolog + Prometheus client | Next.js 16 + React 19 + Tailwind 4 | PostgreSQL 16 | Redis 7 (opcional) | nginx | Docker Compose.

## Primeiro passo obrigatório

1. Leia INTEIRO `AGENTS.md` na raiz — guia canônico (stack, estrutura, domínio, convenções, validação e armadilhas).
2. Leia INTEIRO `plans/plano-execucao-continuidade.md`. Foque nas seções 2.8 (status), 2.9 (hidratação/Server Actions via nginx — NÃO regredir), 2.12–2.19 (SSE, E2E, load test, observabilidade, super-admin, UI/UX, painel TV, edição de empresa/admin), 5, 6 e 8.

## Instrução de execução

- Execute as tarefas da seção "Tarefas sugeridas" **na ordem**, começando pela 1, salvo se o usuário indicar outra prioridade.
- Ao concluir cada item: rode a validação obrigatória, atualize `plans/plano-execucao-continuidade.md` (2.8/6/8) e faça commit em português (`tipo(escopo): descricao`).
- Não refaça o que já está pronto (seção "O que já está pronto").
- Antes de qualquer operação destrutiva no banco (apagar empresas/lojas/usuários), **confirme com o usuário**.
- Se uma tarefa for ambígua ou envolver decisão de produto, pergunte antes de implementar.

## Estado atual (working tree limpo, remote configurado)

- Remote: `git@github.com:agenorpjr/pracas.git` (SSH). Branch `master` rastreando `origin/master`. Push via SSH funciona; HTTPS não tem credenciais.
- Últimos commits (mais recente primeiro):
  - `7ca671a` docs: atualizar README, resumo e plano de continuidade
  - `f77fc29` test(e2e): cobrir painel, edicao de empresa/admin e perfil do super-admin
  - `196d1f8` feat(plataforma): editar empresa e admin, perfil do super-admin e menu de plataforma
  - `d750361` feat(web): padronizar UI das telas internas e painel da TV
- Migrations aplicadas até **000016**.
- Banco de dev **limpo para testes do zero**: 1 empresa `Plataforma` (CNPJ `00.000.000/0001-00`, **oculta** da lista), 2 super-admins (`admin@demo.chamada-pracas.local` / `DevSenhaForte123` e `agenor@intelligate.com.br` com senha preservada), **0 lojas/praças/tickets**.
- Os specs E2E de fluxo/operador/painel ainda dependem da loja demo (`LOJA01`/`Bebidas`); a **tarefa 1** da próxima janela remove essa dependência (setup via API).

## O que já está pronto (não refazer)

- **UI/UX padronizada**: primitivas em `web/src/components/ui/` (`PageHeader`, `StatCard`/`StatGrid`, `Modal`, `SuccessAlert`/`ErrorAlert`), aplicadas em dashboard, praças, usuários, operação e plataforma.
- **Painel público para TV**: títulos brancos/uppercase com sombra, escala em `clamp()`, 2 colunas por praça (preenche esquerda → direita), número à esquerda + `CHAMADO` à direita + horário abaixo, fontes via CSP (`fonts.gstatic.com`) e horários no fuso da operação (`formatTimeInOperationTimezone`).
- **Fluxo do usuário PAINEL**: login → `/painel` → `/publico/painel/{lojaId}`; item "Painel" no sidebar.
- **Super-admin de plataforma**: login cai em `/plataforma`; menu só com "Plataforma"; `is_platform_admin` exposto no login; `GET /api/v1/empresas` exclui a empresa do próprio super-admin (usa a empresa atual do banco, não o claim).
- **Editar empresa + administrador**: `PATCH /api/v1/empresas/{id}` (nome/CNPJ/ativo) e `GET/PATCH /api/v1/empresas/{id}/admin` (nome/e-mail/senha); modal único na área `/plataforma`.
- **Meu perfil (super-admin)**: card em `/plataforma` para nome/e-mail/senha.
- **Seed**: garante `admin@demo...` e `agenor@intelligate.com.br` como super-admins (contas existentes em outra empresa recebem só o flag + papel ADMIN da própria empresa).
- **"Criar primeira loja"**: abre o modal de cadastro via `/dashboard?nova=1`.
- **E2E**: 4 specs (fluxo, operador, painel, plataforma) — os de fluxo/operador/painel precisam de re-seed.

## Tarefas sugeridas para a próxima janela

1. **Tornar o E2E independente do seed** (prioridade): hoje os specs de fluxo/operador/painel dependem da loja demo (`LOJA01`/`Bebidas`). No setup de cada spec, criar **empresa + admin + loja + praça via API** (usando o super-admin) e limpar ao final, em vez de depender do seed. Critério de aceite: `cd e2e && npx playwright test` **4/4 verde** com o banco sem dados de demo (só a empresa "Plataforma" e os super-admins).
2. **CI (GitHub Actions)**: `go build/vet/test -race`, `tsc --noEmit`, `lint`, E2E (com stack de dev) e k6 smoke.
3. **Alertmanager** para as regras de `observability/prometheus/alerts.yml`.
4. **TTL** das chaves `chamada_pracas:sse:seq:*` no Redis.
5. **Rotação de segredos** (`JWT_SECRET`, senhas) e avaliação de `git filter-repo` no histórico.
6. **Opcional**: renomear `master` → `main`; botão de excluir empresa (hoje só ativar/desativar); export CSV do histórico.

## Regras de trabalho

- NÃO alterar produção. Validar sempre no stack de dev.
- Migrations são aditivas: nunca editar migration já aplicada; criar nova.
- Manter o protocolo transacional de tickets (`withTicketTx`, `txBeginner`/`txQueries`, `FOR UPDATE`, eventos pós-commit).
- Toda mudança de autorização precisa de teste (unitário ou integração).
- Não commitar segredos (`.env`, `cookies*.txt`, `*.pem`).
- Commits em português, padrão `tipo(escopo): descricao` (ex.: `fix(web)`, `feat(auth)`, `refactor(api)`).
- Ao concluir um item, atualize `plans/plano-execucao-continuidade.md` (seções 2.8, 6 e, se for o caso, 8).

## Validação obrigatória antes de entregar

```bash
go build ./...
go vet ./...
go test -race ./...

cd web
npx tsc --noEmit
npm run lint
cd ..

docker compose -f docker-compose.dev.yml config > /dev/null

curl -sk https://localhost:8443/health
curl -sk https://localhost:8443/ready
curl -sk -o /dev/null -w "%{http_code}\n" https://localhost:8443/docs
curl -sk -o /dev/null -w "%{http_code}\n" https://localhost:8443/metrics

cd e2e
npx playwright test
```

## Ambiente de dev (já no ar)

- Subir: `docker compose -f docker-compose.dev.yml up -d --build`
- App: https://localhost:8443 (cert self-signed)
- Login super-admin: `admin@demo.chamada-pracas.local` / `DevSenhaForte123`
- Super-admin adicional: `agenor@intelligate.com.br` (senha preservada)
- API direta: http://localhost:8081 | Web direto: http://localhost:3000
- Logs: `docker compose -f docker-compose.dev.yml logs -f api|web`
- Migrations: `goose -dir migrations postgres "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable" up`
- Seed: `DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='DevSenhaForte123' ENV=development go run ./cmd/seed`
- sqlc/goose em `/home/agenor/go/bin` (após mudar `queries/*.sql`, rodar `sqlc generate`)
- Observabilidade (opcional): `docker compose -f docker-compose.dev.yml -f observability/docker-compose.observability.yml up -d` (Prometheus :9090, Grafana :3001 admin/admin)

## Armadilhas conhecidas (não regredir)

1. **Hidratação via nginx**: `location /` precisa de `proxy_http_version 1.1` + `Upgrade`/`Connection` (`$connection_upgrade`). Sem isso o HMR falha e nenhum botão/formulário responde em :8443.
2. **`X-Forwarded-Host` com porta** (`$http_host`, não `$host`): o Next 16 compara com o `Origin` das Server Actions; com `$host` o login dá 500.
3. **`sequencia` é NOT NULL**: qualquer INSERT em `tickets` precisa preenchê-la; o fluxo "chamar" gera a sequência sob `pg_advisory_xact_lock` por loja+dia.
4. **Fuso**: o "dia" dos tickets é `APP_TIMEZONE`; no frontend use `todayInOperationTimezone()` e `formatTimeInOperationTimezone()` de `web/src/lib/date.ts`.
5. **Rate limit de login**: em dev está desativado (`LOGIN_RATE_LIMIT_DISABLED=true`). Em produção é 5/15min por email e 10/min por IP.
6. **`npm run lint`**: ~4 warnings pré-existentes de imports não usados; o alvo é 0 erros.
7. **Mocks de `querier.Querier`**: ao adicionar query em `queries/*.sql` e rodar `sqlc generate`, todos os mocks de teste precisam do novo método.
8. **sqlc e ordem de colunas**: ao adicionar coluna em `usuarios`, mantenha a ordem do SELECT igual à da tabela (coluna nova no fim).
9. **Trigger de papéis fixos**: `create_empresa_fixed_roles` precisa criar ADMIN/OPERADOR/PAINEL (migration 000016).
10. **CNPJ**: `isValidCNPJ` não pode usar backreference (`\1`) — RE2 não suporta.
11. **E2E e rate limit**: a suíte faz vários logins; com o limite ativo pode dar 429. Em dev está desativado.
12. **Cache do Turbopack em dev**: após editar `globals.css`, o dev server pode servir CSS antigo. Recrie o web: `docker compose -f docker-compose.dev.yml rm -sfv web && docker compose -f docker-compose.dev.yml up -d web`.
13. **Token do super-admin**: o JWT carrega `empresa_id`; se a conta for movida de empresa, o token fica defasado. `ListEmpresas` já usa a empresa atual do banco, mas outras telas podem precisar de novo login.
14. **Empresa "Plataforma"**: `usuarios.empresa_id` é NOT NULL; os super-admins pertencem a essa empresa, que é oculta da lista. Não apague essa empresa.
15. **Seed e praças inativas**: o seed falha se `Cozinha` estiver inativa; reative temporariamente (`UPDATE pracas SET ativa = true WHERE nome = 'Cozinha';`), rode o seed e desative de novo.
16. **E2E depende da loja demo**: fluxo/operador/painel precisam de `LOJA01`/`Bebidas`; sem re-seed eles falham (o de plataforma roda sozinho).

---

Fim do prompt.
