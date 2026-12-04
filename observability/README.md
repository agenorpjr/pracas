# Observabilidade (Prometheus + Alertmanager + Grafana)

Evolução do item 5.17: dashboard e alertas sobre o endpoint `/metrics` da API,
com entrega das notificações pelo Alertmanager (5.45).

## Conteúdo

- [`prometheus/prometheus.yml`](./prometheus/prometheus.yml) — scrape de `api:8080/metrics` e envio dos alertas ao Alertmanager.
- [`prometheus/alerts.yml`](./prometheus/alerts.yml) — alertas: API down, erro 5xx > 5%, p95 > 1s, queda abrupta de clientes SSE.
- [`alertmanager/alertmanager.yml.tmpl`](./alertmanager/alertmanager.yml.tmpl) — rotas, receivers (webhook/e-mail) e regras de inibição.
- [`alertmanager/entrypoint.sh`](./alertmanager/entrypoint.sh) — renderiza o template (`${VAR}`) e inicia o Alertmanager.
- [`grafana/dashboards/chamada-pracas.json`](./grafana/dashboards/chamada-pracas.json) — dashboard provisionado.
- [`grafana/provisioning/`](./grafana/provisioning) — datasource e provider do dashboard.
- [`docker-compose.observability.yml`](./docker-compose.observability.yml) — overlay com Prometheus + Alertmanager + Grafana (+ sink de dev).

## Subir

```bash
docker compose -f docker-compose.dev.yml -f observability/docker-compose.observability.yml up -d
```

| Serviço | URL | Observação |
|---|---|---|
| Prometheus | http://localhost:9090 | aba *Alerts* mostra as regras |
| Alertmanager | http://localhost:9093 | aba *Alerts* mostra o que foi notificado |
| Grafana | http://localhost:3001 | admin/admin → pasta **Chamada Praças** |
| Webhook sink | http://localhost:8082 | só dev: registra o POST de cada notificação |

## Métricas expostas

| Métrica | Tipo | Labels |
|---|---|---|
| `chamada_pracas_http_requests_total` | counter | `method`, `route`, `status` |
| `chamada_pracas_http_request_duration_seconds` | histogram | `method`, `route` |
| `chamada_pracas_sse_clients` | gauge | `loja_id` |
| `chamada_pracas_sse_events_delivered_total` | counter | — |
| `chamada_pracas_tickets_created_total` | counter | `loja_id` |

Além dos coletores padrão de Go/processo (`go_goroutines`, `process_resident_memory_bytes`, etc.).

`loja_id` é cardinalidade baixa (uma série por loja) e só existe nas métricas de
negócio — as rotas HTTP continuam agregadas por padrão de rota. O dashboard tem
os painéis "Clientes SSE conectados (por loja)", "Tickets criados/s (por loja)"
e "Top 5 lojas por tickets/min" / "Top 5 lojas por clientes SSE".

## Alertmanager

O Prometheus **detecta** o problema (avalia `alerts.yml` a cada 15s), mas não
avisa ninguém. O Alertmanager é quem **entrega**: agrupa por `alertname`/`severity`,
deduplica (uma notificação por incidente, não a cada avaliação), inibe sintomas
e renotifica enquanto o incidente estiver aberto.

### Rotas

| Rota | Receiver | Quando |
|---|---|---|
| default | `email` | todos os alertas (canal padrão de produção) |
| `severity="critical"` | `email` | críticos (repete a cada 1h) |
| `notify="webhook"` | `webhook` | opt-in: adicione a label na regra do alerta |
| `notify="webhook-critical"` | `webhook-critical` | opt-in para canal dedicado |

- `group_wait: 30s`, `group_interval: 5m`, `repeat_interval: 4h`.
- **Inibição**: com `ChamadaPracasAPIDown` disparado, os alertas de 5xx/latência/SSE
  são inibidos (são sintomas do mesmo incidente).

### Variáveis de ambiente

O Alertmanager não expande ambiente nativamente; o
[`entrypoint.sh`](./alertmanager/entrypoint.sh) substitui `${VAR}` no template.
Os defaults do overlay apontam para o sink de dev.

| Variável | Default (dev) | Uso |
|---|---|---|
| `ALERTMANAGER_EMAIL_TO` | `ops@example.com` | destinatário do e-mail (canal padrão) |
| `ALERTMANAGER_SMTP_SMARTHOST` | `localhost:25` | servidor SMTP (ex.: `smtp.gmail.com:587`) |
| `ALERTMANAGER_SMTP_FROM` | `alertmanager@example.com` | remetente |
| `ALERTMANAGER_SMTP_USERNAME` / `_PASSWORD` | vazio | autenticação SMTP |
| `ALERTMANAGER_WEBHOOK_URL` | `http://webhook-sink:8080/alerts` | canal opt-in de warnings |
| `ALERTMANAGER_WEBHOOK_CRITICAL_URL` | `http://webhook-sink:8080/alerts-critical` | canal opt-in de críticos |

Em produção, o e-mail é o canal padrão: basta preencher `ALERTMANAGER_EMAIL_TO`
e as variáveis `ALERTMANAGER_SMTP_*` no `.env.production`. Para usar um webhook
em um alerta específico, adicione a label na regra:

```yaml
      - alert: ChamadaPracasHighErrorRate
        labels:
          severity: warning
          notify: webhook
```

### Validar

```bash
# Config válida (rota, receivers e regras de inibição)
docker compose -f docker-compose.dev.yml -f observability/docker-compose.observability.yml \
  exec -T alertmanager amtool check-config /tmp/alertmanager.yml

# Dispara um alerta de teste (aparece em :9093 e chega no sink após ~30s)
docker compose -f docker-compose.dev.yml -f observability/docker-compose.observability.yml \
  exec -T alertmanager amtool alert add TesteAlerta severity=warning \
  --alertmanager.url=http://localhost:9093

# Confere a entrega no sink de dev
docker compose -f docker-compose.dev.yml -f observability/docker-compose.observability.yml \
  logs --tail=20 webhook-sink
```

## Produção

- **Métricas**: com `METRICS_TOKEN` definido, habilite a autenticação no scrape
  ([`prometheus.yml`](./prometheus/prometheus.yml)):

  ```yaml
      authorization:
        type: Bearer
        credentials_file: /etc/prometheus/metrics_token
  ```

  O arquivo `metrics_token` deve conter apenas o token (montado como segredo).

- **Notificações por e-mail (canal padrão)**: preencha `ALERTMANAGER_EMAIL_TO`
  e `ALERTMANAGER_SMTP_*` no `.env.production`. Exemplo com Gmail:
  `ALERTMANAGER_SMTP_SMARTHOST=smtp.gmail.com:587` e uma senha de app em
  `ALERTMANAGER_SMTP_PASSWORD`. O Alertmanager usa STARTTLS (`smtp_require_tls`).
- **Webhooks (opcional)**: se quiser Slack/Teams/PagerDuty, exporte
  `ALERTMANAGER_WEBHOOK_URL` / `ALERTMANAGER_WEBHOOK_CRITICAL_URL` e adicione a
  label `notify="webhook"` (ou `notify="webhook-critical"`) na regra.
- **Remova o serviço `webhook-sink`** do overlay em produção — ele existe só
  para inspecionar o payload em dev.
