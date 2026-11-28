import { test, expect } from "@playwright/test";

const ADMIN_EMAIL = process.env.E2E_ADMIN_EMAIL ?? "admin@demo.chamada-pracas.local";
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? "DevSenhaForte123";

// Gera um CNPJ válido e único (base aleatória + dígitos verificadores).
function generateCnpj(): string {
  const base = Array.from({ length: 8 }, () => Math.floor(Math.random() * 10));
  const digits = [...base, 0, 0, 0, 1];
  const dv = (nums: number[]): number => {
    const weights = nums.length === 12
      ? [5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2]
      : [6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2];
    const sum = nums.reduce((acc, n, i) => acc + n * weights[i], 0);
    const value = 11 - (sum % 11);
    return value >= 10 ? 0 : value;
  };
  const dv1 = dv(digits);
  const dv2 = dv([...digits, dv1]);
  const all = [...digits, dv1, dv2].join("");
  return `${all.slice(0, 2)}.${all.slice(2, 5)}.${all.slice(5, 8)}/${all.slice(8, 12)}-${all.slice(12)}`;
}

test("plataforma: super-admin cria empresa + admin", async ({ page }) => {
  await page.goto("/");
  await page.fill("#login-email", ADMIN_EMAIL);
  await page.fill("#login-password", ADMIN_PASSWORD);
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
});
