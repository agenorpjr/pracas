import { test, expect, request as playwrightRequest } from "@playwright/test";

const BASE_URL = process.env.E2E_BASE_URL ?? "https://localhost:8443";
const ADMIN_EMAIL = process.env.E2E_ADMIN_EMAIL ?? "admin@demo.chamada-pracas.local";
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? "DevSenhaForte123";

interface OperadorSetup {
  email: string;
  senha: string;
  pracaNome: string;
}

// Cria um operador escopado a uma loja + praça via API (o seed não cria).
async function setupOperador(): Promise<OperadorSetup> {
  const api = await playwrightRequest.newContext({ baseURL: BASE_URL, ignoreHTTPSErrors: true });
  try {
    const login = await api.post("/api/v1/auth/login", { data: { email: ADMIN_EMAIL, senha: ADMIN_PASSWORD } });
    expect(login.ok(), `login admin falhou (${login.status()})`).toBeTruthy();
    const token = (await login.json()).access_token as string;
    const auth = { Authorization: `Bearer ${token}` };

    const lojas = (await (await api.get("/api/v1/lojas", { headers: auth })).json()) as Array<{ id: string; codigo: string }>;
    const loja = lojas.find((l) => l.codigo === "LOJA01") ?? lojas[0];
    const pracas = (await (await api.get(`/api/v1/lojas/${loja.id}/pracas`, { headers: auth })).json()) as Array<{ id: string; nome: string }>;
    const praca = pracas.find((p) => p.nome === "Bebidas") ?? pracas[0];

    const suffix = Date.now().toString().slice(-6);
    const email = `operador.e2e.${suffix}@demo.local`;
    const res = await api.post("/api/v1/usuarios/operadores", {
      headers: auth,
      data: { loja_id: loja.id, praca_ids: [praca.id], nome: "Operador E2E", email, senha: "SenhaForte123" },
    });
    expect(res.ok(), `criar operador falhou (${res.status()})`).toBeTruthy();
    return { email, senha: "SenhaForte123", pracaNome: praca.nome };
  } finally {
    await api.dispose();
  }
}

// Um único teste para respeitar o rate limit de login (5/15min por email):
// 1 login no setup + 1 login do operador + 1 login do admin.
test("operador: redirect para /operacao e edição completa pelo admin", async ({ page }) => {
  const { email, senha, pracaNome } = await setupOperador();

  // 1. Operador loga e é redirecionado para /operacao (não para /dashboard).
  await page.goto("/");
  await page.fill("#login-email", email);
  await page.fill("#login-password", senha);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.waitForURL("**/operacao");
  await expect(page.getByRole("heading", { name: "Minhas praças de operação" })).toBeVisible();
  await expect(page.getByRole("heading", { name: pracaNome })).toBeVisible();

  // 2. Encerra a sessão do operador e entra como admin.
  await page.context().clearCookies();
  await page.goto("/");
  await page.fill("#login-email", ADMIN_EMAIL);
  await page.fill("#login-password", ADMIN_PASSWORD);
  await page.getByRole("button", { name: "Entrar" }).click();
  // O admin demo é super-admin de plataforma: o login cai em /plataforma.
  await page.waitForURL("**/plataforma");

  // 3. Edita o operador: papel, loja e praças aparecem e podem ser alterados.
  await page.goto("/dashboard/usuarios");
  const row = page.locator("li", { hasText: email });
  await row.getByRole("button", { name: "Editar" }).click();

  const form = page.locator("form").filter({ has: page.getByRole("button", { name: "Salvar" }) });
  await expect(form.locator("select").first()).toBeVisible();
  await expect(form.getByText("Praças autorizadas")).toBeVisible();

  await form.locator("select").first().selectOption("PAINEL");
  await form.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByText(/atualizado/)).toBeVisible();
});
