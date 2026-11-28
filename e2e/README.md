# Testes E2E (Playwright)

Suíte de ponta a ponta do Chamada Praças, executada contra o **stack de dev**
(`docker-compose.dev.yml`). Cobre os fluxos:

- `login → dashboard → operar praça → painel SSE → histórico`
- `super-admin → /plataforma → cria empresa + admin`
- `operador → /operacao` e edição completa pelo admin
- `somente painel → /painel → painel público da loja`

## Pré-requisitos

- Stack de dev no ar: `docker compose -f docker-compose.dev.yml up -d --build`
- Seed aplicado (loja `LOJA01` e praças `Bebidas`/`Cozinha`):
  ```bash
  DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='DevSenhaForte123' ENV=development go run ./cmd/seed
  ```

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
| `E2E_ADMIN_EMAIL` | `admin@demo.chamada-pracas.local` | Login do admin demo. |
| `E2E_ADMIN_PASSWORD` | `DevSenhaForte123` | Senha do admin demo. |

O certificado self-signed é aceito via `ignoreHTTPSErrors: true`.

## Estrutura

- [`playwright.config.ts`](./playwright.config.ts) — baseURL, HTTPS, reporter.
- [`tests/flow.spec.ts`](./tests/flow.spec.ts) — setup via API (cria uma comanda
  ABERTA, pois o seed não cria tickets) e o fluxo completo na UI, validando a
  entrega do evento no painel via SSE e a presença no histórico.
- [`tests/plataforma.spec.ts`](./tests/plataforma.spec.ts) — super-admin cria
  uma empresa + o administrador dela pela área `/plataforma`.
- [`tests/operador.spec.ts`](./tests/operador.spec.ts) — operador é redirecionado
  para `/operacao` e o admin edita papel, loja e praças do usuário.
- [`tests/painel.spec.ts`](./tests/painel.spec.ts) — usuário com apenas
  `painel.visualizar` cai no painel público da loja vinculada (e `/dashboard`
  devolve para ele).
