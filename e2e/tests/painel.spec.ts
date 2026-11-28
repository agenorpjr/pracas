import { test, expect } from "@playwright/test";
import { cleanupTenant, newApiContext, provisionTenant, TENANT_PASSWORD, type Tenant } from "./support/tenant";

interface PainelSetup {
  email: string;
  senha: string;
}

// Cria um usuário "somente painel" (papel PAINEL) vinculado à loja do tenant.
async function createPainelViewer(tenant: Tenant): Promise<PainelSetup> {
  const api = await newApiContext();
  try {
    const email = `painel.e2e.${Date.now().toString(36)}@teste.local`;
    const res = await api.post("/api/v1/usuarios/visualizadores", {
      headers: { Authorization: `Bearer ${tenant.adminToken}` },
      data: { loja_id: tenant.loja.id, nome: "Painel E2E", email, senha: TENANT_PASSWORD },
    });
    const text = await res.text();
    expect(res.ok(), `criar visualizador falhou (${res.status()}): ${text}`).toBeTruthy();
    return { email, senha: TENANT_PASSWORD };
  } finally {
    await api.dispose();
  }
}

test("painel: usuário somente visualização cai no painel público da loja", async ({ page }) => {
  const tenant = await provisionTenant();
  try {
    const { email, senha } = await createPainelViewer(tenant);

    // 1. Login pela UI: o usuário só tem painel.visualizar, então o redirect
    //    passa por /painel e termina no painel público da loja vinculada.
    await page.goto("/");
    await page.fill("#login-email", email);
    await page.fill("#login-password", senha);
    await page.getByRole("button", { name: "Entrar" }).click();

    await page.waitForURL(`**/publico/painel/${tenant.loja.id}`);
    await expect(page.getByRole("heading", { name: tenant.loja.nome })).toBeVisible();
    await expect(page.getByText("Ao vivo")).toBeVisible();

    // 2. /dashboard não é a área dele: deve devolver para o painel da loja.
    await page.goto("/dashboard");
    await page.waitForURL(`**/publico/painel/${tenant.loja.id}`);
  } finally {
    await cleanupTenant(tenant);
  }
});
