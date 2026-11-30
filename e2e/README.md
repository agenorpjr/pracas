# Testes E2E (Playwright)

Suíte de ponta a ponta do Chamada Praças, executada contra o **stack de dev**
(`docker-compose.dev.yml`). Cobre os fluxos:

- `login → dashboard → operar praça → painel SSE → histórico`
- `super-admin → /plataforma → cria empresa + admin`
- `operador → /operacao` e edição completa pelo admin
- `somente painel → /painel → painel público da loja`
- `admin cria operador pelo modal → operador aparece na lista → loga em /operacao`

## Pré-requisitos

- Stack de dev no ar: `docker compose -f docker-compose.dev.yml up -d --build`
- **Nenhum dado de demo é necessário.** Cada spec provisiona o próprio tenant
  (empresa + admin + loja + praça) via API usando o super-admin de plataforma e
  desativa tudo ao final. O único pré-requisito de dados é a conta de
  super-admin (`admin@demo.chamada-pracas.local`), criada pelo seed.

## Instalação

```bash
cd e2e
npm install
npx playwright install chromium
```

## Execução

```bash
cd e2e
npx playwright test            # headless
npx playwright test --headed   # com navegador visível
npx playwright show-report     # relatório HTML
```

## Configuração

| Variável | Default | Descrição |
|---|---|---|
| `E2E_BASE_URL` | `https://localhost:8443` | URL do app (nginx). Use `http://localhost:3000` para o Next direto. |
| `E2E_ADMIN_EMAIL` | `admin@demo.chamada-pracas.local` | Login do super-admin de plataforma. |
| `E2E_ADMIN_PASSWORD` | `DevSenhaForte123` | Senha do super-admin de plataforma. |

O certificado self-signed é aceito via `ignoreHTTPSErrors: true`.

## Isolamento e limpeza

- [`tests/support/tenant.ts`](./tests/support/tenant.ts) concentra o
  provisionamento: `POST /api/v1/empresas/com-admin` (empresa + admin) →
  login do admin do tenant → `POST /api/v1/lojas` → `POST /api/v1/lojas/{id}/pracas`.
  CNPJ, e-mail e código da loja são únicos por execução.
- Ao final de cada spec, `cleanupTenant` cancela as comandas, desativa praça e
  loja e desativa a empresa (a API não expõe hard delete de empresa — a
  desativação é a semântica de remoção do produto). A limpeza é best-effort:
  falhas viram warning e não mascaram o resultado do teste.
- O spec de plataforma cria a empresa pela UI e a desativa via API no
  `afterEach`.
- Para remover o resíduo acumulado no banco de **dev** (empresas inativas
  `E2E ...`), rode `./scripts/cleanup-e2e-tenants.sh --yes`. O script faz hard
  delete e **não deve ser usado em produção**.

## Estrutura

- [`playwright.config.ts`](./playwright.config.ts) — baseURL, HTTPS, reporter.
- [`tests/support/tenant.ts`](./tests/support/tenant.ts) — provisionamento e
  limpeza do tenant de teste via API.
- [`tests/flow.spec.ts`](./tests/flow.spec.ts) — cria uma comanda ABERTA via API
  e valida o fluxo completo na UI, incluindo a entrega do evento no painel via
  SSE, a presença no histórico e o export CSV do período (autenticado e
  bloqueado sem sessão).
- [`tests/plataforma.spec.ts`](./tests/plataforma.spec.ts) — super-admin cria
  uma empresa + o administrador dela pela área `/plataforma`, edita, desativa e
  exclui definitivamente (confirmação por nome).
- [`tests/operador.spec.ts`](./tests/operador.spec.ts) — operador é redirecionado
  para `/operacao` e o admin edita papel, loja e praças do usuário.
- [`tests/painel.spec.ts`](./tests/painel.spec.ts) — usuário com apenas
  `painel.visualizar` cai no painel público da loja vinculada (e `/dashboard`
  devolve para ele).
- [`tests/usuario.spec.ts`](./tests/usuario.spec.ts) — o admin cria um operador
  de verdade pelo modal "Novo usuário" (papel Operador + praça), confirma que
  ele aparece na lista e que consegue logar em `/operacao`.

## Observações

- A suíte faz vários logins; em dev o rate limit de login está desativado
  (`LOGIN_RATE_LIMIT_DISABLED=true`). Com o limite ativo pode haver 429.
- Os specs rodam em série (`workers: 1`) para não disputar o rate limit nem o
  estado do banco.
