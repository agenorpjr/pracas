package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestMiddlewareRecordsRequestByRoutePattern(t *testing.T) {
	m := New()

	r := chi.NewRouter()
	r.Use(m.Middleware)
	r.Get("/ping/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ping/42", nil))

	body := scrape(t, m)
	want := `chamada_pracas_http_requests_total{method="GET",route="/ping/{id}",status="201"} 1`
	if !strings.Contains(body, want) {
		t.Fatalf("expected metric %q in exposition, got:\n%s", want, body)
	}
	if !strings.Contains(body, `chamada_pracas_http_request_duration_seconds_count{method="GET",route="/ping/{id}"} 1`) {
		t.Fatalf("expected duration histogram count in exposition, got:\n%s", body)
	}
}

func TestSSEAndTicketGauges(t *testing.T) {
	m := New()
	lojaA := "11111111-1111-1111-1111-111111111111"
	lojaB := "22222222-2222-2222-2222-222222222222"
	m.SSEClientConnected(lojaA)
	m.SSEClientConnected(lojaA)
	m.SSEClientDisconnected(lojaA)
	m.SSEEventDelivered()
	m.TicketCreated(lojaA)
	m.TicketCreated(lojaB)

	body := scrape(t, m)
	for _, want := range []string{
		`chamada_pracas_sse_clients{loja_id="` + lojaA + `"} 1`,
		"chamada_pracas_sse_events_delivered_total 1",
		`chamada_pracas_tickets_created_total{loja_id="` + lojaA + `"} 1`,
		`chamada_pracas_tickets_created_total{loja_id="` + lojaB + `"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in exposition, got:\n%s", want, body)
		}
	}
}

func TestNilMetricsIsSafe(t *testing.T) {
	var m *Metrics
	m.SSEClientConnected("loja")
	m.SSEClientDisconnected("loja")
	m.SSEEventDelivered()
	m.TicketCreated("loja")
}

func scrape(t *testing.T, m *Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /metrics, got %d", rec.Code)
	}
	return rec.Body.String()
}
