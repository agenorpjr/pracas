import {
  expect,
  request as playwrightRequest,
  type APIRequestContext,
  type APIResponse,
} from "@playwright/test";

// O stack de dev expõe o app em https://localhost:8443 com certificado
// self-signed, por isso ignoreHTTPSErrors. A baseURL pode ser sobrescrita via
// E2E_BASE_URL (ex.: http://localhost:3000 para o Next direto).
export const BASE_URL = process.env.E2E_BASE_URL ?? "https://localhost:8443";

// Único pré-requisito da suíte: a conta de super-admin de plataforma. Todo o
// resto (empresa, admin, loja, praça) é provisionado via API por cada spec, de
// modo que a suíte não depende do seed de dev.
export const SUPER_ADMIN_EMAIL = process.env.E2E_ADMIN_EMAIL ?? "admin@demo.chamada-pracas.local";
export const SUPER_ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? "DevSenhaForte123";

// Senha dos usuários criados pela suíte (a API exige de 12 a 72 bytes).
export const TENANT_PASSWORD = "SenhaForte123";

export interface TenantLoja {
  id: string;
  nome: string;
  codigo: string;
}

export interface TenantPraca {
  id: string;
  nome: string;
}

export interface Tenant {
  empresaId: string;
  empresaNome: string;
  cnpj: string;
  adminEmail: string;
  adminSenha: string;
  adminToken: string;
  loja: TenantLoja;
  praca: TenantPraca;
  /** Comandas criadas pelo spec, canceladas na limpeza. */
  ticketIds: string[];
}

// Gera um CNPJ válido e único (base aleatória + dígitos verificadores).
export function generateCnpj(): string {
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

// Sufixo curto e único para nome/código/e-mail do tenant de teste.
function uniqueSuffix(): string {
  return `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
}

export async function newApiContext(): Promise<APIRequestContext> {
  return playwrightRequest.newContext({ baseURL: BASE_URL, ignoreHTTPSErrors: true });
}

export async function apiLogin(api: APIRequestContext, email: string, senha: string): Promise<string> {
  const res = await api.post("/api/v1/auth/login", { data: { email, senha } });
  const text = await res.text();
  expect(res.ok(), `login via API falhou para ${email} (${res.status()}): ${text}`).toBeTruthy();
  return (JSON.parse(text) as { access_token: string }).access_token;
}

/**
 * Provisiona um tenant isolado via API usando o super-admin:
 * empresa + admin (POST /empresas/com-admin) → loja → praça.
 *
 * Cada spec recebe um tenant próprio (CNPJ/e-mail/código únicos), então a
 * suíte roda com o banco sem dados de demo.
 */
export async function provisionTenant(): Promise<Tenant> {
  const api = await newApiContext();
  try {
    const superToken = await apiLogin(api, SUPER_ADMIN_EMAIL, SUPER_ADMIN_PASSWORD);
    const suffix = uniqueSuffix();
    const cnpj = generateCnpj();
    const empresaNome = `E2E ${suffix}`;
    const adminEmail = `admin.e2e.${suffix}@teste.local`;

    const empresaRes = await api.post("/api/v1/empresas/com-admin", {
      headers: { Authorization: `Bearer ${superToken}` },
      data: {
        nome: empresaNome,
        cnpj,
        admin_nome: "Admin E2E",
        admin_email: adminEmail,
        admin_senha: TENANT_PASSWORD,
      },
    });
    const empresaText = await empresaRes.text();
    expect(
      empresaRes.ok(),
      `criar empresa+admin falhou (${empresaRes.status()}): ${empresaText}`,
    ).toBeTruthy();
    const empresaId = (JSON.parse(empresaText) as { empresa: { id: string } }).empresa.id;

    // A partir daqui o token é do admin do tenant: lojas/praças são criadas na
    // empresa dele (o super-admin não cria lojas em outros tenants).
    const adminToken = await apiLogin(api, adminEmail, TENANT_PASSWORD);
    const auth = { Authorization: `Bearer ${adminToken}` };

    const lojaRes = await api.post("/api/v1/lojas", {
      headers: auth,
      data: { nome: `Loja E2E ${suffix}`, codigo: `E2E${suffix}` },
    });
    const lojaText = await lojaRes.text();
    expect(lojaRes.ok(), `criar loja falhou (${lojaRes.status()}): ${lojaText}`).toBeTruthy();
    const loja = JSON.parse(lojaText) as TenantLoja;

    const pracaRes = await api.post(`/api/v1/lojas/${loja.id}/pracas`, {
      headers: auth,
      data: { nome: `Praça E2E ${suffix}`, cor: "#2563EB", ordem_exibicao: 0 },
    });
    const pracaText = await pracaRes.text();
    expect(pracaRes.ok(), `criar praça falhou (${pracaRes.status()}): ${pracaText}`).toBeTruthy();
    const praca = JSON.parse(pracaText) as TenantPraca;

    return {
      empresaId,
      empresaNome,
      cnpj,
      adminEmail,
      adminSenha: TENANT_PASSWORD,
      adminToken,
      loja,
      praca,
      ticketIds: [],
    };
  } finally {
    await api.dispose();
  }
}

/** Cria uma comanda ABERTA na praça do tenant e registra para a limpeza. */
export async function createTicket(tenant: Tenant): Promise<{ id: string; numero_senha: string }> {
  const api = await newApiContext();
  try {
    const res = await api.post(`/api/v1/lojas/${tenant.loja.id}/tickets`, {
      headers: { Authorization: `Bearer ${tenant.adminToken}` },
      data: { praca_ids: [tenant.praca.id] },
    });
    const text = await res.text();
    expect(res.ok(), `criar comanda falhou (${res.status()}): ${text}`).toBeTruthy();
    const ticket = JSON.parse(text) as { id: string; numero_senha: string };
    tenant.ticketIds.push(ticket.id);
    return ticket;
  } finally {
    await api.dispose();
  }
}

/**
 * Limpa o tenant criado pelo spec: cancela as comandas, desativa praça e loja
 * e, por fim, desativa a empresa (não há hard delete de empresa na API — a
 * desativação é a semântica de remoção do produto).
 *
 * É best-effort: falhas são reportadas como warning e nunca mascaram o
 * resultado do teste.
 */
export async function cleanupTenant(tenant: Tenant): Promise<void> {
  const api = await newApiContext();
  const problems: string[] = [];

  const attempt = async (label: string, fn: () => Promise<APIResponse>): Promise<void> => {
    try {
      const res = await fn();
      if (!res.ok()) {
        problems.push(`${label}: HTTP ${res.status()}`);
      }
    } catch (err) {
      problems.push(`${label}: ${(err as Error).message}`);
    }
  };

  try {
    const adminToken = await apiLogin(api, tenant.adminEmail, tenant.adminSenha);
    const auth = { Authorization: `Bearer ${adminToken}` };
    for (const ticketId of tenant.ticketIds) {
      await attempt(`cancelar comanda ${ticketId}`, () =>
        api.post(`/api/v1/tickets/${ticketId}/cancelar`, { headers: auth }),
      );
    }
    // PATCH (e não DELETE) porque o DELETE de praça recusa quando há
    // ticket_pracas ativo — a comanda cancelada continua com status CHAMADO
    // em ticket_pracas. Desativar a praça libera a desativação da loja.
    await attempt("desativar praça", () =>
      api.patch(`/api/v1/pracas/${tenant.praca.id}`, { headers: auth, data: { ativa: false } }),
    );
    await attempt("desativar loja", () => api.delete(`/api/v1/lojas/${tenant.loja.id}`, { headers: auth }));
  } catch (err) {
    problems.push(`login do admin do tenant: ${(err as Error).message}`);
  }

  try {
    const superToken = await apiLogin(api, SUPER_ADMIN_EMAIL, SUPER_ADMIN_PASSWORD);
    await attempt("desativar empresa", () =>
      api.patch(`/api/v1/empresas/${tenant.empresaId}`, {
        headers: { Authorization: `Bearer ${superToken}` },
        data: { ativo: false },
      }),
    );
  } catch (err) {
    problems.push(`login do super-admin: ${(err as Error).message}`);
  } finally {
    await api.dispose();
  }

  if (problems.length > 0) {
    console.warn(`[e2e] limpeza parcial do tenant ${tenant.empresaNome}: ${problems.join("; ")}`);
  }
}

/** Desativa (soft delete) uma empresa criada pela UI, localizada pelo CNPJ. */
export async function deactivateEmpresaByCnpj(cnpj: string): Promise<void> {
  const api = await newApiContext();
  try {
    const superToken = await apiLogin(api, SUPER_ADMIN_EMAIL, SUPER_ADMIN_PASSWORD);
    const auth = { Authorization: `Bearer ${superToken}` };
    const listRes = await api.get("/api/v1/empresas?limit=100", { headers: auth });
    if (!listRes.ok()) {
      console.warn(`[e2e] listar empresas para limpeza falhou: HTTP ${listRes.status()}`);
      return;
    }
    const empresas = (await listRes.json()) as Array<{ id: string; cnpj: string }>;
    const empresa = empresas.find((e) => e.cnpj === cnpj);
    if (!empresa) {
      console.warn(`[e2e] empresa ${cnpj} não encontrada para limpeza`);
      return;
    }
    const res = await api.patch(`/api/v1/empresas/${empresa.id}`, { headers: auth, data: { ativo: false } });
    if (!res.ok()) {
      console.warn(`[e2e] desativar empresa ${cnpj} falhou: HTTP ${res.status()}`);
    }
  } finally {
    await api.dispose();
  }
}
