import { test, expect } from "@playwright/test";
import { cleanupTenant, provisionTenant, TENANT_PASSWORD } from "./support/tenant";

// Usuários de tenant aceitam PIN curto (decisão de produto 2026-12-01).
const OPERADOR_PIN = "123456";
const OPERADOR_PIN_EDITADO = "654321";

// Cobre o fluxo real de criação de usuário pela UI: o admin do tenant abre o
// modal "Novo usuário", cria um operador com praça autorizada, confirma que ele
// aparece na lista e que consegue logar caindo em /operacao.
//
// O tenant é provisionado via API (empresa + admin + loja + praça) e desativado
// no final, como nos demais specs.
test("usuário: admin cria operador pelo modal e o operador loga em /operacao", async ({ page }) => {
  const tenant = await provisionTenant();
  const operadorEmail = `operador.ui.${Date.now().toString(36)}@teste.local`;
  const operadorNome = "Operador criado pela UI";

  try {
    // 1. Admin do tenant loga pela UI e cai no dashboard.
    await page.goto("/");
    await page.fill("#login-email", tenant.adminEmail);
    await page.fill("#login-password", tenant.adminSenha);
    await page.getByRole("button", { name: "Entrar" }).click();
    await page.waitForURL("**/dashboard");

    // 2. Abre o modal de criação na tela de usuários.
    await page.goto("/dashboard/usuarios");
    await page.getByRole("button", { name: "Novo usuário" }).click();
    const dialog = page.getByRole("dialog", { name: "Novo usuário" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("button", { name: /Operador/ })).toHaveAttribute("aria-pressed", "true");

    // 3. Preenche os dados do operador e seleciona a praça do tenant.
    await dialog.getByLabel("Nome").fill(operadorNome);
    await dialog.getByLabel("E-mail").fill(operadorEmail);
    await dialog.getByLabel("Senha inicial").fill(OPERADOR_PIN);
    await dialog.getByLabel("Loja").selectOption(tenant.loja.id);

    const pracaCheckbox = dialog.getByRole("checkbox", { name: tenant.praca.nome });
    await expect(pracaCheckbox).toBeVisible();
    await pracaCheckbox.check();

    await dialog.getByRole("button", { name: "Criar usuário" }).click();

    // 4. O modal fecha com feedback de sucesso e o operador aparece na lista.
    await expect(dialog).toHaveCount(0);
    await expect(page.getByText(/Operador .* criado com acesso às praças selecionadas/)).toBeVisible();

    const row = page.locator("li", { hasText: operadorEmail });
    await expect(row).toBeVisible();
    await expect(row).toContainText("Operador");
    // A lista resume o escopo como "Operador · <loja> · 1 praça(s)".
    await expect(row).toContainText("1 praça(s)");

    // A edição do operador também aceita PIN curto: troca a senha para outro
    // PIN de 6 dígitos e confirma que o backend aceita (regressão do 12).
    await row.getByRole("button", { name: "Editar" }).click();
    const editForm = page.locator("form").filter({ has: page.getByRole("button", { name: "Salvar" }) });
    const novaSenha = editForm.getByLabel(/Nova senha/);
    await expect(novaSenha).toHaveAttribute("minlength", "6");
    await novaSenha.fill(OPERADOR_PIN_EDITADO);
    await editForm.getByRole("button", { name: "Salvar" }).click();
    await expect(page.getByText(/atualizado/)).toBeVisible();

    // 5. O operador criado consegue logar e é encaminhado para /operacao.
    await page.context().clearCookies();
    await page.goto("/");
    await page.fill("#login-email", operadorEmail);
    await page.fill("#login-password", OPERADOR_PIN_EDITADO);
    await page.getByRole("button", { name: "Entrar" }).click();
    await page.waitForURL("**/operacao");
    await expect(page.getByRole("heading", { name: "Minhas praças de operação" })).toBeVisible();
    await expect(page.getByRole("heading", { name: tenant.praca.nome })).toBeVisible();
  } finally {
    await cleanupTenant(tenant);
  }
});
