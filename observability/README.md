# Observabilidade (Prometheus + Grafana)

Evolução do item 5.17: dashboard e alertas sobre o endpoint `/metrics` da API.

## Conteúdo

- [`prometheus/prometheus.yml`](./prometheus/prometheus.yml) — scrape de `api:8080/metrics`.
- [`prometheus/alerts.yml`](./prometheus/alerts.yml) — alertas: API down, erro 5xx > 5%, p95 > 1s, queda abrupta de clientes SSE.
- [`grafana/dashboards/chamada-pracas.json`](./grafana/dashboards/chamada-pracas.json) — dashboard provisionado.
- [`grafana/provisioning/`](./grafana/provisioning) — datasource e provider do dashboard.
- [`docker-compose.observability.yml`](./docker-compose.observability.yml) — overlay com Prometheus + Grafana.

## Subir

```bash
docker compose -f docker-compose.dev.yml -f observability/docker-compose.observability.yml up -d
```

- Prometheus: http://localhost:9090 (aba *Alerts* mostra as regras)
- Grafana: http://localhost:3001 (admin/admin) → pasta **Chamada Praças**

## Métricas expostas

| Métrica | Tipo | Labels |
|---|---|---|
| `chamada_pracas_http_requests_total` | counter | `method`, `route`, `status` |
| `chamada_pracas_http_request_duration_seconds` | histogram | `method`, `route` |
| `chamada_pracas_sse_clients` | gauge | — |
| `chamada_pracas_sse_events_delivered_total` | counter | — |
| `chamada_pracas_tickets_created_total` | counter | — |

Além dos coletores padrão de Go/processo (`go_goroutines`, `process_resident_memory_bytes`, etc.).

## Produção

Com `METRICS_TOKEN` definido, habilite a autenticação no scrape
([`prometheus.yml`](./prometheus/prometheus.yml)):

```yaml
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/metrics_token
```

O arquivo `metrics_token` deve conter apenas o token (montado como segredo).
