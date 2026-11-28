import { test, expect, request as playwrightRequest } from "@playwright/test";

const BASE_URL = process.env.E2E_BASE_URL ?? "https://localhost:8443";
const ADMIN_EMAIL = process.env.E2E_ADMIN_EMAIL ?? "admin@demo.chamada-pracas.local";
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? "DevSenhaForte123";

interface PainelSetup {
  email: string;
  senha: string;
  lojaId: string;
  lojaNome: string;
}

// Cria um usuário "somente painel" (papel PAINEL) vinculado à loja demo via API.
async function setupPainelViewer(): Promise<PainelSetup> {
  const api = await playwrightRequest.newContext({ baseURL: BASE_URL, ignoreHTTPSErrors: true });
  try {
    const login = await api.post("/api/v1/auth/login", { data: { email: ADMIN_EMAIL, senha: ADMIN_PASSWORD } });
    expect(login.ok(), `login admin falhou (${login.status()})`).toBeTruthy();
    const token = (await login.json()).access_token as string;
    const auth = { Authorization: `Bearer ${token}` };

    const lojas = (await (await api.get("/api/v1/lojas", { headers: auth })).json()) as Array<{
      id: string;
      nome: string;
      codigo: string;
    }>;
    const loja = lojas.find((l) => l.codigo === "LOJA01") ?? lojas[0];
    expect(loja, "loja demo (LOJA01) não encontrada; rode o seed de dev").toBeTruthy();

    const suffix = Date.now().toString().slice(-6);
    const email = `painel.e2e.${suffix}@demo.local`;
    const res = await api.post("/api/v1/usuarios/visualizadores", {
      headers: auth,
      data: { loja_id: loja.id, nome: "Painel E2E", email, senha: "SenhaForte123" },
    });
    expect(res.ok(), `criar visualizador falhou (${res.status()})`).toBeTruthy();

    return { email, senha: "SenhaForte123", lojaId: loja.id, lojaNome: loja.nome };
  } finally {
    await api.dispose();
  }
}

test("painel: usuário somente visualização cai no painel público da loja", async ({ page }) => {
  const { email, senha, lojaId, lojaNome } = await setupPainelViewer();

  // 1. Login pela UI: o usuário só tem painel.visualizar, então o redirect
  //    passa por /painel e termina no painel público da loja vinculada.
  await page.goto("/");
  await page.fill("#login-email", email);
  await page.fill("#login-password", senha);
  await page.getByRole("button", { name: "Entrar" }).click();

  await page.waitForURL(`**/publico/painel/${lojaId}`);
  await expect(page.getByRole("heading", { name: lojaNome })).toBeVisible();
  await expect(page.getByText("Ao vivo")).toBeVisible();

  // 2. /dashboard não é a área dele: deve devolver para o painel da loja.
  await page.goto("/dashboard");
  await page.waitForURL(`**/publico/painel/${lojaId}`);
});
