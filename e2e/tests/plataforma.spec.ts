import { test, expect } from "@playwright/test";
import { deactivateEmpresaByCnpj, generateCnpj, SUPER_ADMIN_EMAIL, SUPER_ADMIN_PASSWORD } from "./support/tenant";

// CNPJ da empresa criada pela UI, usado para desativá-la ao final do teste.
let createdCnpj: string | undefined;

test.beforeEach(() => {
  createdCnpj = undefined;
});

test.afterEach(async () => {
  if (createdCnpj) {
    await deactivateEmpresaByCnpj(createdCnpj);
  }
});

test("plataforma: super-admin cria empresa + admin", async ({ page }) => {
  await page.goto("/");
  await page.fill("#login-email", SUPER_ADMIN_EMAIL);
  await page.fill("#login-password", SUPER_ADMIN_PASSWORD);
  await page.getByRole("button", { name: "Entrar" }).click();
  // Super-admin cai direto na área de plataforma.
  await page.waitForURL("**/plataforma");

  // O super-admin gerencia empresas, não lojas/praças: o menu não expõe
  // "Lojas" (nem "Operação"/"Painel") para essa conta.
  await expect(page.getByRole("link", { name: "Lojas" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Operação" })).toHaveCount(0);

  // O item "Plataforma" só aparece para o super-admin.
  await page.getByRole("link", { name: "Plataforma" }).click();
  await page.waitForURL("**/plataforma");
  await expect(page.getByRole("heading", { name: "Empresas", level: 1 })).toBeVisible();

  const suffix = Date.now().toString().slice(-6);
  const nomeEmpresa = `Empresa E2E ${suffix}`;
  const cnpj = generateCnpj();
  createdCnpj = cnpj;

  await page.getByRole("button", { name: /Nova empresa/ }).click();
  await page.locator('input[placeholder="Ex: Restaurante Sabor"]').fill(nomeEmpresa);
  await page.locator('input[placeholder="00.000.000/0000-00"]').fill(cnpj);
  await page.locator('input[placeholder="Nome do administrador"]').fill("Admin E2E");
  await page.locator('input[placeholder="admin@empresa.com"]').fill(`admin.e2e.${suffix}@teste.local`);
  await page.locator('input[placeholder="••••••••••••"]').fill("SenhaForte123");
  await page.getByRole("button", { name: /Criar empresa e admin/ }).click();

  await expect(page.getByRole("status")).toContainText(nomeEmpresa);
  await expect(page.getByRole("cell", { name: nomeEmpresa })).toBeVisible();

  // Edita a empresa criada pelo botão "Editar".
  const row = page.getByRole("row", { name: new RegExp(nomeEmpresa) });
  await row.getByRole("button", { name: "Editar" }).click();
  const dialog = page.getByRole("dialog", { name: "Editar empresa" });
  await dialog.locator("input").first().fill(`${nomeEmpresa} Editada`);

  // O mesmo modal edita o administrador da empresa.
  await expect(dialog.getByLabel("Nome", { exact: true })).toHaveValue("Admin E2E");
  await dialog.getByLabel("Nome", { exact: true }).fill("Admin E2E Editado");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("cell", { name: `${nomeEmpresa} Editada` })).toBeVisible();

  // Reabre para conferir o nome do admin persistido.
  await page
    .getByRole("row", { name: new RegExp(`${nomeEmpresa} Editada`) })
    .getByRole("button", { name: "Editar" })
    .click();
  const dialog2 = page.getByRole("dialog", { name: "Editar empresa" });
  await expect(dialog2.getByLabel("Nome", { exact: true })).toHaveValue("Admin E2E Editado");
  await dialog2.getByRole("button", { name: "Cancelar" }).click();

  // O super-admin também edita o próprio perfil.
  await expect(page.getByText("Meu perfil (super-admin)")).toBeVisible();

  // Filtro de inativas: desativar tira a empresa da lista; o toggle revela.
  const nomeEditado = `${nomeEmpresa} Editada`;
  await page
    .getByRole("row", { name: new RegExp(nomeEditado) })
    .getByRole("button", { name: "Desativar" })
    .click();
  await expect(page.getByRole("cell", { name: nomeEditado })).toHaveCount(0);

  await page.getByRole("button", { name: /Mostrar inativas/ }).click();
  await expect(page.getByRole("cell", { name: nomeEditado })).toBeVisible();

  // Hard delete: exige digitar o nome exato e remove a empresa da lista.
  await page
    .getByRole("row", { name: new RegExp(nomeEditado) })
    .getByRole("button", { name: "Excluir" })
    .click();
  const deleteDialog = page.getByRole("dialog", { name: "Excluir empresa" });
  await expect(deleteDialog).toBeVisible();
  const confirmDelete = deleteDialog.getByRole("button", { name: "Excluir definitivamente" });
  await expect(confirmDelete).toBeDisabled();
  await deleteDialog.getByLabel("Nome da empresa").fill(nomeEditado);
  await expect(confirmDelete).toBeEnabled();
  await confirmDelete.click();
  await expect(page.getByRole("status")).toContainText("excluída definitivamente");
  await expect(page.getByRole("cell", { name: nomeEditado })).toHaveCount(0);
  // Já excluída: o afterEach não precisa desativá-la.
  createdCnpj = undefined;
});
