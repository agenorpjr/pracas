// Load test (k6) do Chamada Praças — API + SSE.
//
// Cenário padrão: 100 VUs por 5 min (50 em leitura de API + 50 em SSE).
// Ajustável por env: API_VUS, SSE_VUS, DURATION, BASE_URL.
//
// Execução:
//   k6 run loadtest/k6.js
//   k6 run --summary-export=loadtest/summary.json loadtest/k6.js
//   API_VUS=2 SSE_VUS=2 DURATION=10s k6 run loadtest/k6.js   # smoke
//
// O certificado self-signed do stack de dev é aceito via insecureSkipTLSVerify.

import http from "k6/http";
import { check, sleep } from "k6";
import { Trend, Rate, Counter } from "k6/metrics";

const BASE = __ENV.BASE_URL || "https://localhost:8443";
const EMAIL = __ENV.ADMIN_EMAIL || "admin@demo.chamada-pracas.local";
const PASSWORD = __ENV.ADMIN_PASSWORD || "DevSenhaForte123";

const API_VUS = Number(__ENV.API_VUS || 50);
const SSE_VUS = Number(__ENV.SSE_VUS || 50);
const DURATION = __ENV.DURATION || "5m";

const apiLatency = new Trend("api_latency_ms", true);
const sseHeld = new Counter("sse_connections_held");
const sseFailures = new Rate("sse_failures");

export const options = {
  scenarios: {
    api_read: {
      executor: "constant-vus",
      vus: API_VUS,
      duration: DURATION,
      exec: "apiRead",
      tags: { scenario: "api_read" },
    },
    sse_stream: {
      executor: "constant-vus",
      vus: SSE_VUS,
      duration: DURATION,
      exec: "sseStream",
      tags: { scenario: "sse_stream" },
    },
  },
  thresholds: {
    // Somente a leitura de API entra no threshold de erro: timeouts de SSE são
    // esperados (a conexão permanece aberta) e são medidos por sse_failures.
    "http_req_failed{scenario:api_read}": ["rate<0.01"],
    "http_req_duration{scenario:api_read}": ["p(95)<500", "p(99)<1000"],
    api_latency_ms: ["p(95)<500", "p(99)<1000"],
    sse_failures: ["rate<0.05"],
  },
  insecureSkipTLSVerify: true,
  summaryTrendStats: ["avg", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

// todaySaoPaulo devolve a data de referência no fuso da operação (UTC-3).
function todaySaoPaulo() {
  const sp = new Date(Date.now() - 3 * 60 * 60 * 1000);
  return sp.toISOString().slice(0, 10);
}

export function setup() {
  const loginRes = http.post(
    `${BASE}/api/v1/auth/login`,
    JSON.stringify({ email: EMAIL, senha: PASSWORD }),
    { headers: { "Content-Type": "application/json" } },
  );
  check(loginRes, { "login 200": (r) => r.status === 200 });
  const token = loginRes.json("access_token");

  const auth = { headers: { Authorization: `Bearer ${token}` } };
  const lojas = http.get(`${BASE}/api/v1/lojas`, auth).json();
  const loja = lojas.find((l) => l.codigo === "LOJA01") || lojas[0];
  const pracas = http.get(`${BASE}/api/v1/lojas/${loja.id}/pracas`, auth).json();
  const praca = pracas.find((p) => p.nome === "Bebidas") || pracas[0];

  return { token, lojaId: loja.id, pracaId: praca.id, today: todaySaoPaulo() };
}

export function apiRead(data) {
  const auth = { headers: { Authorization: `Bearer ${data.token}` } };
  const endpoints = [
    `${BASE}/api/v1/lojas`,
    `${BASE}/api/v1/lojas/${data.lojaId}/pracas`,
    `${BASE}/api/v1/lojas/${data.lojaId}/tickets?limit=50&offset=0`,
    `${BASE}/api/v1/lojas/${data.lojaId}/pracas/${data.pracaId}/historico?start_date=${data.today}&end_date=${data.today}`,
  ];
  const url = endpoints[Math.floor(Math.random() * endpoints.length)];
  const res = http.get(url, auth);
  apiLatency.add(res.timings.duration);
  check(res, { "api 2xx": (r) => r.status >= 200 && r.status < 300 });
  sleep(0.5 + Math.random());
}

export function sseStream(data) {
  const url = `${BASE}/api/v1/publico/painel/${data.lojaId}/stream`;
  try {
    const res = http.get(url, {
      headers: { Authorization: `Bearer ${data.token}`, Accept: "text/event-stream" },
      timeout: "30s",
    });
    // Resposta completa (não esperada em SSE). Status 0 = interrompida no fim
    // do teste; só 4xx/5xx contam como falha real de conexão.
    sseHeld.add(1);
    sseFailures.add(res.status >= 400);
  } catch (e) {
    // Timeout esperado: a conexão SSE permaneceu aberta durante os 30s.
    sseHeld.add(1);
    sseFailures.add(false);
  }
  sleep(1);
}
