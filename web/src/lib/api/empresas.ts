import "server-only";

import { cookies } from "next/headers";

const BACKEND_URL = process.env.BACKEND_URL || "http://localhost:8080";
const COOKIE_NAME = "access_token";
const HTTP_TIMEOUT_MS = 10_000;

export interface EmpresaResponse {
  id: string;
  nome: string;
  cnpj: string;
  ativo: boolean;
  criado_em: string;
  atualizado_em: string;
}

export interface EmpresaAdminSummary {
  id: string;
  email: string;
  nome: string;
}

export interface EmpresaAdminDetail {
  id: string;
  nome: string;
  email: string;
  ativo: boolean;
}

export interface UpdateEmpresaAdminInput {
  nome?: string;
  email?: string;
  senha?: string;
}

export interface CreateEmpresaComAdminInput {
  nome: string;
  cnpj: string;
  admin_nome: string;
  admin_email: string;
  admin_senha: string;
}

export interface UpdateEmpresaInput {
  nome?: string;
  cnpj?: string;
  ativo?: boolean;
}

export type EmpresaErrorCode =
  | "unauthorized"
  | "forbidden"
  | "not_found"
  | "conflict"
  | "bad_request"
  | "unavailable"
  | "server_error"
  | "invalid_response";

export type EmpresaResult<T> =
  | { ok: true; data: T }
  | { ok: false; error: EmpresaErrorCode; message: string };

async function getToken(): Promise<string | null> {
  const store = await cookies();
  return store.get(COOKIE_NAME)?.value ?? null;
}

async function fetchWithTimeout(url: string, options: RequestInit): Promise<Response> {
  const controller = new AbortController();
  const id = setTimeout(() => controller.abort(), HTTP_TIMEOUT_MS);
  try {
    return await fetch(url, { ...options, signal: controller.signal });
  } finally {
    clearTimeout(id);
  }
}

function mapStatus(status: number, action: string): EmpresaResult<never> | null {
  if (status === 401) return { ok: false, error: "unauthorized", message: "Sessão expirada ou inválida" };
  if (status === 403) return { ok: false, error: "forbidden", message: "Apenas o super-admin de plataforma pode " + action };
  if (status === 409) return { ok: false, error: "conflict", message: "CNPJ já cadastrado ou e-mail já usado nesta empresa" };
  if (status === 400) return { ok: false, error: "bad_request", message: "Dados inválidos. Confira os campos." };
  if (status >= 500) return { ok: false, error: "server_error", message: "Erro no servidor. Tente novamente mais tarde." };
  return null;
}

export async function listEmpresas(): Promise<EmpresaResult<EmpresaResponse[]>> {
  const token = await getToken();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/empresas?limit=100&offset=0`, {
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
    });
    const mapped = mapStatus(res.status, "listar empresas");
    if (mapped) return mapped;
    if (!res.ok) return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
    const data: unknown = await res.json();
    if (!Array.isArray(data)) return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
    return { ok: true, data: data as EmpresaResponse[] };
  } catch {
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
  }
}

export async function createEmpresaComAdmin(
  input: CreateEmpresaComAdminInput,
): Promise<EmpresaResult<{ empresa: EmpresaResponse; admin: EmpresaAdminSummary }>> {
  const token = await getToken();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/empresas/com-admin`, {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify(input),
      cache: "no-store",
    });
    const mapped = mapStatus(res.status, "criar empresas");
    if (mapped) return mapped;
    if (!res.ok) return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
    const data = (await res.json()) as { empresa: EmpresaResponse; admin: EmpresaAdminSummary };
    if (!data?.empresa?.id) return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
    return { ok: true, data };
  } catch {
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
  }
}

export async function updateEmpresa(id: string, input: UpdateEmpresaInput): Promise<EmpresaResult<EmpresaResponse>> {
  const token = await getToken();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/empresas/${encodeURIComponent(id)}`, {
      method: "PATCH",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify(input),
      cache: "no-store",
    });
    const mapped = mapStatus(res.status, "atualizar empresas");
    if (mapped) return mapped;
    if (!res.ok) return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
    const data = (await res.json()) as EmpresaResponse;
    if (!data?.id) return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
    return { ok: true, data };
  } catch {
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
  }
}

export async function updateEmpresaAtivo(id: string, ativo: boolean): Promise<EmpresaResult<EmpresaResponse>> {
  return updateEmpresa(id, { ativo });
}

// Hard delete do tenant (super-admin). O backend recusa a empresa da plataforma
// e empresas com lojas ativas; a mensagem do 409 é repassada ao usuário.
export async function deleteEmpresa(id: string): Promise<EmpresaResult<{ id: string }>> {
  const token = await getToken();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/empresas/${encodeURIComponent(id)}`, {
      method: "DELETE",
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
    });
    if (res.status === 204) return { ok: true, data: { id } };
    if (res.status === 409) {
      const text = (await res.text()).trim();
      return { ok: false, error: "conflict", message: text || "Não foi possível excluir a empresa." };
    }
    const mapped = mapStatus(res.status, "excluir empresas");
    if (mapped) return mapped;
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
  } catch {
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
  }
}

export async function getEmpresaAdmin(id: string): Promise<EmpresaResult<EmpresaAdminDetail>> {
  const token = await getToken();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/empresas/${encodeURIComponent(id)}/admin`, {
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
    });
    if (res.status === 404) {
      return { ok: false, error: "not_found", message: "Nenhum administrador encontrado para esta empresa" };
    }
    const mapped = mapStatus(res.status, "consultar o administrador da empresa");
    if (mapped) return mapped;
    if (!res.ok) return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
    const data = (await res.json()) as EmpresaAdminDetail;
    if (!data?.id) return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
    return { ok: true, data };
  } catch {
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
  }
}

export async function updateEmpresaAdmin(
  id: string,
  input: UpdateEmpresaAdminInput,
): Promise<EmpresaResult<EmpresaAdminDetail>> {
  const token = await getToken();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/empresas/${encodeURIComponent(id)}/admin`, {
      method: "PATCH",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify(input),
      cache: "no-store",
    });
    const mapped = mapStatus(res.status, "atualizar o administrador da empresa");
    if (mapped) return mapped;
    if (!res.ok) return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
    const data = (await res.json()) as EmpresaAdminDetail;
    if (!data?.id) return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
    return { ok: true, data };
  } catch {
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento" };
  }
}
