import { test, expect, request as playwrightRequest } from "@playwright/test";
import { BASE_URL, cleanupTenant, createTicket, provisionTenant } from "./support/tenant";

test("fluxo completo: login → dashboard → operação → painel SSE → histórico", async ({ page, context }) => {
  // Provisiona empresa + admin + loja + praça via API: a suíte não depende do
  // seed de dev (o banco pode estar sem nenhum dado de demo).
  const tenant = await provisionTenant();
  try {
    // O seed não cria comandas: a comanda ABERTA é criada via API para ser
    // chamada no fluxo da UI.
    const ticket = await createTicket(tenant);

    // 1. Login pela UI (Server Action via nginx) com o admin do tenant.
    await page.goto("/");
    await page.fill("#login-email", tenant.adminEmail);
    await page.fill("#login-password", tenant.adminSenha);
    await page.getByRole("button", { name: "Entrar" }).click();
    // Admin de tenant (não super-admin de plataforma) cai no dashboard.
    await page.waitForURL("**/dashboard");

    // 2. Dashboard lista a loja do tenant.
    await expect(page.getByRole("heading", { name: "Lojas", level: 1 })).toBeVisible();
    await expect(page.getByText(tenant.loja.nome).first()).toBeVisible();

    // 3. Abre o painel público ANTES de chamar, para validar a entrega via SSE.
    const panel = await context.newPage();
    await panel.goto(`/publico/painel/${tenant.loja.id}`);
    await expect(panel.getByText("Ao vivo")).toBeVisible();
    await expect(panel.getByRole("heading", { name: tenant.praca.nome })).toBeVisible();

    // 4. Abre a operação da praça e chama a comanda.
    await page.goto(`/operacao/lojas/${tenant.loja.id}/pracas/${tenant.praca.id}`);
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

    // 7. Export CSV do período filtrado: cabeçalho, fuso da operação e escopo.
    const today = new Intl.DateTimeFormat("en-CA", {
      timeZone: "America/Sao_Paulo",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(new Date());
    const exportPath = `/operacao/lojas/${tenant.loja.id}/pracas/${tenant.praca.id}/historico/export?start_date=${today}&end_date=${today}`;
    const exportRes = await page.request.get(exportPath);
    expect(exportRes.ok()).toBeTruthy();
    expect(exportRes.headers()["content-type"]).toContain("text/csv");
    const csv = await exportRes.text();
    const [header, ...rows] = csv.trim().split(/\r?\n/);
    expect(header).toBe("Senha,Status,Data,Chamado,Rechamado,Retirado");
    expect(rows.some((row) => row.startsWith(`${ticket.numero_senha},`))).toBeTruthy();

    // Sem sessão, a rota protegida não entrega o CSV.
    const anon = await playwrightRequest.newContext({ baseURL: BASE_URL, ignoreHTTPSErrors: true });
    try {
      const anonRes = await anon.get(exportPath, { maxRedirects: 0 });
      expect(anonRes.status()).toBeGreaterThanOrEqual(300);
      expect(anonRes.headers()["content-type"] ?? "").not.toContain("text/csv");
    } finally {
      await anon.dispose();
    }

    await panel.close();
  } finally {
    // Cancela a comanda, desativa praça/loja e desativa a empresa do tenant.
    await cleanupTenant(tenant);
  }
});
