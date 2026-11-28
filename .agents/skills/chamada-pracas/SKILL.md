---
name: chamada-pracas
description: Trabalhar no projeto Chamada Praças (SaaS multi-tenant Go + Next.js de chamada de senhas). Use ao implementar features, corrigir bugs, rodar validação ou revisar o código deste repositório, para respeitar a arquitetura, as convenções e as armadilhas conhecidas.
---

# Chamada Praças

Skill de projeto para o repositório `/home/agenor/chamada-pracas`.

## Antes de começar

1. Leia [`AGENTS.md`](../../../AGENTS.md) na raiz — guia canônico (stack, estrutura,
   convenções, validação, armadilhas).
2. Leia [`plans/plano-execucao-continuidade.md`](../../../plans/plano-execucao-continuidade.md)
   — status do backlog, decisões e histórico de sessões (fonte de verdade).

## Fluxo de trabalho

- Valide sempre no **stack de dev** (`docker-compose.dev.yml`), nunca em produção.
- Migrations são **aditivas**; nunca edite uma já aplicada.
- Após editar `queries/*.sql`, rode `sqlc generate` e atualize os mocks de teste.
- Toda mudança de autorização precisa de teste.
- Commits em português: `tipo(escopo): descricao`.
- Ao concluir um item, atualize o plano (seções 2.8, 6 e 8).

## Validação antes de entregar

```bash
go build ./... && go vet ./... && go test -race ./...
cd web && npx tsc --noEmit && npm run lint
docker compose -f docker-compose.dev.yml config > /dev/null
curl -sk https://localhost:8443/health && curl -sk https://localhost:8443/ready
cd e2e && npx playwright test
```

## Não regredir

- nginx: `proxy_http_version 1.1` + `Upgrade`/`Connection` no `location /`; e
  `X-Forwarded-Host $http_host` (com porta) para as Server Actions do Next 16.
- `tickets.sequencia` é NOT NULL; senha gerada sob `pg_advisory_xact_lock`.
- Fuso dos tickets é `APP_TIMEZONE`; no frontend use `todayInOperationTimezone()`.
- Rate limit de login desativado em dev (`LOGIN_RATE_LIMIT_DISABLED=true`).
- `isValidCNPJ` sem backreference (RE2).

Detalhes completos em [`AGENTS.md`](../../../AGENTS.md).
