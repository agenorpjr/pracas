import { test, expect } from "@playwright/test";
import { cleanupTenant, newApiContext, provisionTenant, TENANT_PASSWORD, type Tenant } from "./support/tenant";

interface OperadorSetup {
  email: string;
  senha: string;
}

// Cria um operador escopado à loja + praça do tenant via API (o seed não cria).
async function createOperador(tenant: Tenant): Promise<OperadorSetup> {
  const api = await newApiContext();
  try {
    const email = `operador.e2e.${Date.now().toString(36)}@teste.local`;
    const res = await api.post("/api/v1/usuarios/operadores", {
      headers: { Authorization: `Bearer ${tenant.adminToken}` },
      data: {
        loja_id: tenant.loja.id,
        praca_ids: [tenant.praca.id],
        nome: "Operador E2E",
        email,
        senha: TENANT_PASSWORD,
      },
    });
    const text = await res.text();
    expect(res.ok(), `criar operador falhou (${res.status()}): ${text}`).toBeTruthy();
    return { email, senha: TENANT_PASSWORD };
  } finally {
    await api.dispose();
  }
}

// Um único teste para respeitar o rate limit de login (5/15min por email):
// 1 login no setup + 1 login do operador + 1 login do admin.
test("operador: redirect para /operacao e edição completa pelo admin", async ({ page }) => {
  const tenant = await provisionTenant();
  try {
    const { email, senha } = await createOperador(tenant);

    // 1. Operador loga e é redirecionado para /operacao (não para /dashboard).
    await page.goto("/");
    await page.fill("#login-email", email);
    await page.fill("#login-password", senha);
    await page.getByRole("button", { name: "Entrar" }).click();
    await page.waitForURL("**/operacao");
    await expect(page.getByRole("heading", { name: "Minhas praças de operação" })).toBeVisible();
    await expect(page.getByRole("heading", { name: tenant.praca.nome })).toBeVisible();

    // 2. Encerra a sessão do operador e entra como admin do tenant.
    await page.context().clearCookies();
    await page.goto("/");
    await page.fill("#login-email", tenant.adminEmail);
    await page.fill("#login-password", tenant.adminSenha);
    await page.getByRole("button", { name: "Entrar" }).click();
    // Admin de tenant (não super-admin de plataforma) cai no dashboard.
    await page.waitForURL("**/dashboard");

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

    // 4. A criação de usuário é em modal (não há mais formulário fixo na página).
    await expect(page.getByRole("heading", { name: "Cadastrar operador" })).toHaveCount(0);
    await page.getByRole("button", { name: "Novo usuário" }).click();
    const novoDialog = page.getByRole("dialog", { name: "Novo usuário" });
    await expect(novoDialog).toBeVisible();
    await expect(novoDialog.getByRole("button", { name: /Operador/ })).toHaveAttribute("aria-pressed", "true");
    await novoDialog.getByRole("button", { name: "Cancelar" }).click();
    await expect(novoDialog).toHaveCount(0);
  } finally {
    await cleanupTenant(tenant);
  }
});
