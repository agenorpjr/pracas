import { test, expect, request as playwrightRequest, type APIRequestContext } from "@playwright/test";

const BASE_URL = process.env.E2E_BASE_URL ?? "https://localhost:8443";
const ADMIN_EMAIL = process.env.E2E_ADMIN_EMAIL ?? "admin@demo.chamada-pracas.local";
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? "DevSenhaForte123";

interface Loja {
  id: string;
  nome: string;
  codigo: string;
  ativo: boolean;
}

interface Praca {
  id: string;
  nome: string;
}

interface Ticket {
  id: string;
  numero_senha: string;
}

interface Setup {
  loja: Loja;
  praca: Praca;
  ticket: Ticket;
}

async function apiLogin(api: APIRequestContext): Promise<string> {
  const res = await api.post("/api/v1/auth/login", {
    data: { email: ADMIN_EMAIL, senha: ADMIN_PASSWORD },
  });
  expect(res.ok(), `login via API falhou (${res.status()})`).toBeTruthy();
  const body = (await res.json()) as { access_token: string };
  return body.access_token;
}

// setupTicket prepara o cenário via API (o seed não cria tickets): descobre a
// loja/praça demo e cria uma comanda ABERTA para ser chamada no fluxo da UI.
async function setupTicket(): Promise<Setup> {
  const api = await playwrightRequest.newContext({ baseURL: BASE_URL, ignoreHTTPSErrors: true });
  try {
    const token = await apiLogin(api);
    const auth = { Authorization: `Bearer ${token}` };

    const lojasRes = await api.get("/api/v1/lojas", { headers: auth });
    expect(lojasRes.ok(), `listar lojas falhou (${lojasRes.status()})`).toBeTruthy();
    const lojas = (await lojasRes.json()) as Loja[];
    const loja = lojas.find((l) => l.codigo === "LOJA01") ?? lojas[0];
    expect(loja, "loja demo (LOJA01) não encontrada; rode o seed de dev").toBeTruthy();

    const pracasRes = await api.get(`/api/v1/lojas/${loja.id}/pracas`, { headers: auth });
    expect(pracasRes.ok(), `listar praças falhou (${pracasRes.status()})`).toBeTruthy();
    const pracas = (await pracasRes.json()) as Praca[];
    const praca = pracas.find((p) => p.nome === "Bebidas") ?? pracas[0];
    expect(praca, "praça demo (Bebidas) não encontrada; rode o seed de dev").toBeTruthy();

    const ticketRes = await api.post(`/api/v1/lojas/${loja.id}/tickets`, {
      headers: auth,
      data: { praca_ids: [praca.id] },
    });
    expect(ticketRes.ok(), `criar ticket falhou (${ticketRes.status()})`).toBeTruthy();
    const ticket = (await ticketRes.json()) as Ticket;

    return { loja, praca, ticket };
  } finally {
    await api.dispose();
  }
}

test("fluxo completo: login → dashboard → operação → painel SSE → histórico", async ({ page, context }) => {
  const { loja, praca, ticket } = await setupTicket();

  // 1. Login pela UI (Server Action via nginx).
  await page.goto("/");
  await page.fill("#login-email", ADMIN_EMAIL);
  await page.fill("#login-password", ADMIN_PASSWORD);
  await page.getByRole("button", { name: "Entrar" }).click();
  // O admin demo é super-admin de plataforma: o login cai em /plataforma.
  await page.waitForURL("**/plataforma");
  await page.goto("/dashboard");

  // 2. Dashboard lista a loja demo.
  await expect(page.getByRole("heading", { name: "Lojas", level: 1 })).toBeVisible();
  await expect(page.getByText(loja.nome).first()).toBeVisible();

  // 3. Abre o painel público ANTES de chamar, para validar a entrega via SSE.
  const panel = await context.newPage();
  await panel.goto(`/publico/painel/${loja.id}`);
  await expect(panel.getByText("Ao vivo")).toBeVisible();
  await expect(panel.getByRole("heading", { name: praca.nome })).toBeVisible();

  // 4. Abre a operação da praça e chama a comanda.
  await page.goto(`/operacao/lojas/${loja.id}/pracas/${praca.id}`);
  await expect(page.getByText("Chamar comanda")).toBeVisible();
  // "Conectado" só aparece após a hidratação do componente cliente (SSE
  // montado). Preencher antes disso faz o React controlado resetar o valor.
  await expect(page.getByText("Conectado")).toBeVisible();
  const callButton = page.getByRole("button", { name: /Pronto — chamar cliente/ });
  await page.fill("#numero-senha", ticket.numero_senha);
  await expect(callButton).toBeEnabled();
  await callButton.click();
  await expect(page.getByText("Chamado no painel")).toBeVisible();

  // 5. O painel recebe o evento em tempo real (SSE).
  await expect(panel.getByText(ticket.numero_senha).first()).toBeVisible({ timeout: 20_000 });

  // 6. O histórico da praça inclui o chamado.
  await page.getByRole("button", { name: /Ver histórico/ }).click();
  await expect(page.locator(".max-h-96").getByText(ticket.numero_senha).first()).toBeVisible({ timeout: 20_000 });

  await panel.close();
});
