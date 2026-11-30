// Package metrics expõe métricas Prometheus da API (5.17).
//
// O registry é próprio (não o default) para que os testes possam criar
// instâncias isoladas sem colisão de nomes. Além das métricas de negócio,
// registra os coletores padrão de processo/Go.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics agrupa o registry e as métricas expostas em /metrics.
type Metrics struct {
	registry *prometheus.Registry

	httpRequests   *prometheus.CounterVec
	httpDuration   *prometheus.HistogramVec
	sseClients     *prometheus.GaugeVec
	sseEvents      prometheus.Counter
	ticketsCreated *prometheus.CounterVec
}

// New cria um registry isolado com as métricas da aplicação.
func New() *Metrics {
	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	m := &Metrics{
		registry: registry,
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "chamada_pracas_http_requests_total",
			Help: "Total de requisições HTTP por método, rota e status.",
		}, []string{"method", "route", "status"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "chamada_pracas_http_request_duration_seconds",
			Help:    "Latência das requisições HTTP por método e rota.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route"}),
		// loja_id é cardinalidade baixa (uma série por loja) e permite o painel
		// "top lojas" sem rotular todas as rotas HTTP.
		sseClients: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "chamada_pracas_sse_clients",
			Help: "Clientes SSE conectados ao painel público por loja.",
		}, []string{"loja_id"}),
		sseEvents: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "chamada_pracas_sse_events_delivered_total",
			Help: "Total de eventos SSE entregues a clientes conectados.",
		}),
		ticketsCreated: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "chamada_pracas_tickets_created_total",
			Help: "Total de tickets criados por loja.",
		}, []string{"loja_id"}),
	}

	registry.MustRegister(m.httpRequests, m.httpDuration, m.sseClients, m.sseEvents, m.ticketsCreated)
	return m
}

// Handler devolve o handler HTTP de exposição das métricas.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Middleware registra contagem e latência por rota. Usa o padrão de rota do
// chi (ex.: /api/v1/lojas/{loja_id}) para evitar explosão de cardinalidade.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		route := "unmatched"
		if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePattern() != "" {
			route = rctx.RoutePattern()
		}

		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}

		m.httpRequests.WithLabelValues(r.Method, route, strconv.Itoa(status)).Inc()
		m.httpDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	})
}

// SSEClientConnected incrementa o gauge de clientes SSE da loja.
func (m *Metrics) SSEClientConnected(lojaID string) {
	if m == nil {
		return
	}
	m.sseClients.WithLabelValues(lojaID).Inc()
}

// SSEClientDisconnected decrementa o gauge de clientes SSE da loja.
func (m *Metrics) SSEClientDisconnected(lojaID string) {
	if m == nil {
		return
	}
	m.sseClients.WithLabelValues(lojaID).Dec()
}

// SSEEventDelivered incrementa o contador de eventos entregues via SSE.
func (m *Metrics) SSEEventDelivered() {
	if m == nil {
		return
	}
	m.sseEvents.Inc()
}

// TicketCreated incrementa o contador de tickets criados da loja.
func (m *Metrics) TicketCreated(lojaID string) {
	if m == nil {
		return
	}
	m.ticketsCreated.WithLabelValues(lojaID).Inc()
}
