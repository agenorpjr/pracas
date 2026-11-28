# Relatório de Load Test (k6) — 2026-11-28

## Cenário

- **100 VUs por 5 min**: 50 VUs em leitura de API + 50 VUs em SSE.
- Alvo: stack de dev (`https://localhost:8443`, nginx → `api:8080`, 1 réplica).
- Script: [`k6.js`](./k6.js). Resumo bruto: `summary.json` (gerado, não versionado).

## Resultados

| Métrica | Valor |
|---|---|
| Iterações | 15.418 |
| Requisições | 15.421 (~49,7 req/s) |
| Checks | 14.919 (100% ok) |
| API p95 | **6,51 ms** |
| API p99 | **10,46 ms** |
| API máx | 484,68 ms (outlier isolado) |
| Erros de API | **0,00%** |
| Conexões SSE mantidas | 500 (50 VUs × ~10 reconexões) |
| Falhas de SSE | **0,00%** |

## Thresholds

- `http_req_duration{scenario:api_read}` p95<500ms, p99<1000ms — ✅
- `http_req_failed{scenario:api_read}` <1% — ✅ (0%)
- `sse_failures` <5% — ✅ (0%)

## Limites identificados

- **Nenhum gargalo** no volume testado (100 VUs). A API respondeu com p99 ~10 ms.
- O `http_req_failed` global (3,24%) é composto **apenas** pelos timeouts de SSE
  (a conexão é mantida por 30 s e o k6 conta o timeout como requisição "falha");
  o cenário de API tem 0% de erro.
- **Postgres**: `max_connections=50` no dev. Sob carga de escrita concorrente o
  pool pode saturar; monitorar `pg_stat_activity` e o pool do pgx.
- **SSE re-auth**: cada cliente revalida a sessão a cada 60 s (4 queries). Com
  muitas conexões isso vira carga de leitura periódica; o Redis pub/sub (5.7)
  não adiciona carga ao Postgres.
- **Rate limit de login**: 5/15 min por email e 10/min por IP. Não afeta o
  regime estacionário (API/SSE), mas limita testes que relogam com frequência —
  reiniciar a API reseta o limiter in-memory.
- **Escala horizontal**: com múltiplas réplicas, o SSE passa a depender do Redis
  pub/sub (5.7); o seq global por `INCR` mantém a monotonicidade.

## Reprodução

```bash
# execução completa (100 VUs / 5 min)
k6 run --summary-export=loadtest/summary.json loadtest/k6.js

# smoke rápido
API_VUS=2 SSE_VUS=2 DURATION=10s k6 run loadtest/k6.js
```
