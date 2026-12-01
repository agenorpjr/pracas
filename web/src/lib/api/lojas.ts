import "server-only";

import { cookies } from "next/headers";
import {
  ApiReadError,
  ApiReadResult,
  ListLojasParams,
  ListLojasResult,
  ListPracasParams,
  LojaResponse,
  PracaResponse,
  TicketHistoryItem,
  isLojaResponse,
  isLojaResponseArray,
  isPracaResponseArray,
  isTicketHistoryItemArray,
  isUuid,
  validatePaginationParams,
} from "./types";

const BACKEND_URL = process.env.BACKEND_URL || "http://localhost:8080";
const COOKIE_NAME = "access_token";
const HTTP_TIMEOUT_MS = 10_000;

async function fetchWithTimeout(url: string, options: RequestInit, timeoutMs: number): Promise<Response> {
  const controller = new AbortController();
  const id = setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetch(url, { ...options, signal: controller.signal });
  } finally {
    clearTimeout(id);
  }
}

async function getTokenFromCookie(): Promise<string | null> {
  const cookieStore = await cookies();
  return cookieStore.get(COOKIE_NAME)?.value ?? null;
}

function buildUrl(params?: ListLojasParams): string {
  const { limit, offset } = validatePaginationParams(params);
  const searchParams = new URLSearchParams();
  searchParams.set("limit", String(limit));
  searchParams.set("offset", String(offset));
  return `${BACKEND_URL}/api/v1/lojas?${searchParams.toString()}`;
}

type AuthenticatedFetchResult =
  | { ok: true; response: Response }
  | { ok: false; error: "unauthorized" | "unavailable" | "timeout"; message: string };

async function fetchAuthenticated(url: string): Promise<AuthenticatedFetchResult> {
  const token = await getTokenFromCookie();
  if (!token) {
    return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  }
  return fetchWithToken(url, token);
}

function apiErrorForResponse(response: Response, resource: string): ApiReadError | null {
  if (response.status === 401) {
    return { ok: false, error: "unauthorized", message: "Sessão expirada ou inválida", status: 401 };
  }
  if (response.status === 403) {
    const message = resource === "usuário" ? "Sem permissão para gerenciar usuários" : `Sem permissão para consultar ${resource}`;
    return { ok: false, error: "forbidden", message, status: 403 };
  }
  if (response.status === 404) {
    return { ok: false, error: "not_found", message: `${resource} não encontrado ou sem acesso`, status: 404 };
  }
  if (response.status === 400) {
    return { ok: false, error: "bad_request", message: `Dados inválidos para ${resource}. Confira os campos.`, status: 400 };
  }
  if (response.status === 409) {
    const message = resource === "operador"
      ? "Já existe um usuário com esse email nesta empresa."
      : resource === "loja"
        ? "Esse código de loja já está cadastrado nesta empresa."
        : resource === "praça"
          ? "Já existe uma praça com esse nome nesta loja."
          : resource === "visualizador"
            ? "Já existe um usuário com esse email nesta empresa."
            : resource === "usuário"
              ? "Já existe um usuário com esse email nesta empresa."
              : "O estado mudou. Atualize os dados antes de tentar novamente.";
    return { ok: false, error: "conflict", message, status: 409 };
  }
  if (response.status >= 500) {
    return { ok: false, error: "server_error", message: "Erro no servidor. Tente novamente mais tarde.", status: response.status };
  }
  if (!response.ok) {
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento", status: response.status };
  }
  return null;
}

async function parseResponseJson(response: Response): Promise<{ ok: true; value: unknown } | { ok: false }> {
  try {
    return { ok: true, value: await response.json() };
  } catch {
    return { ok: false };
  }
}

export async function readAuthenticatedJson<T>(
  path: string,
  resource: string,
  validator: (value: unknown) => value is T,
): Promise<ApiReadResult<T>> {
  const request = await fetchAuthenticated(`${BACKEND_URL}${path}`);
  if (!request.ok) return request;
  const responseError = apiErrorForResponse(request.response, resource);
  if (responseError) return responseError;
  const parsed = await parseResponseJson(request.response);
  if (!parsed.ok) return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
  if (!validator(parsed.value)) return { ok: false, error: "invalid_response", message: "Formato de resposta inesperado" };
  return { ok: true, data: parsed.value };
}

async function doFetchLojas(params?: ListLojasParams): Promise<ListLojasResult> {
  const url = buildUrl(params);
  const request = await fetchAuthenticated(url);
  if (!request.ok) return request;
  const res = request.response;

  if (res.status === 401) {
    return { ok: false, error: "unauthorized", message: "Sessão expirada ou inválida", status: 401 };
  }

  if (res.status === 403) {
    return { ok: false, error: "forbidden", message: "Sem permissão para listar lojas", status: 403 };
  }

  if (res.status >= 500) {
    return { ok: false, error: "server_error", message: "Erro no servidor. Tente novamente mais tarde.", status: res.status };
  }

  if (!res.ok) {
    return { ok: false, error: "unavailable", message: "Serviço indisponível no momento", status: res.status };
  }

  const parsed = await parseResponseJson(res);
  if (!parsed.ok) {
    return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
  }

  if (!isLojaResponseArray(parsed.value)) {
    return { ok: false, error: "invalid_response", message: "Formato de resposta inesperado" };
  }

  return { ok: true, data: parsed.value };
}

async function fetchWithToken(url: string, token: string, method: "GET" | "POST" | "PATCH" | "DELETE" = "GET", body?: unknown): Promise<
  | { ok: true; response: Response }
  | { ok: false; error: "unavailable" | "timeout"; message: string }
> {
  try {
    const response = await fetchWithTimeout(url, {
      method,
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
      cache: "no-store",
    }, HTTP_TIMEOUT_MS);
    return { ok: true, response };
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      return { ok: false, error: "timeout", message: "Tempo de conexão esgotado. Tente novamente." };
    }
    return { ok: false, error: "unavailable", message: "Erro de conexão. Verifique se o backend está rodando." };
  }
}

export async function writeAuthenticatedJson<T>(
  path: string,
  resource: string,
  validator: (value: unknown) => value is T,
  body?: unknown,
  method: "POST" | "PATCH" = "POST",
): Promise<ApiReadResult<T>> {
  const token = await getTokenFromCookie();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  const request = await fetchWithToken(`${BACKEND_URL}${path}`, token, method, body);
  if (!request.ok) return request;
  const responseError = apiErrorForResponse(request.response, resource);
  if (responseError) return responseError;
  const parsed = await parseResponseJson(request.response);
  if (!parsed.ok) return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
  if (!validator(parsed.value)) return { ok: false, error: "invalid_response", message: "Formato de resposta inesperado" };
  return { ok: true, data: parsed.value };
}

export async function listLojas(params?: ListLojasParams): Promise<ListLojasResult> {
  return doFetchLojas(params);
}

export async function getLojaById(lojaId: string): Promise<ApiReadResult<LojaResponse>> {
  if (!isUuid(lojaId)) {
    return { ok: false, error: "bad_request", message: "Identificador da loja inválido", status: 400 };
  }

  return readAuthenticatedJson(`/api/v1/lojas/${encodeURIComponent(lojaId)}`, "loja", isLojaResponse);
}

export async function createLoja(input: { nome: string; codigo: string }): Promise<ApiReadResult<LojaResponse>> {
  const nome = input.nome.trim();
  const codigo = input.codigo.trim();
  if (!nome || !codigo) return { ok: false, error: "bad_request", message: "Informe nome e código da loja", status: 400 };
  return writeAuthenticatedJson("/api/v1/lojas", "loja", isLojaResponse, { nome, codigo });
}

export async function createPraca(
  lojaId: string,
  input: { nome: string; descricao: string; cor: string; ordem_exibicao: number },
): Promise<ApiReadResult<PracaResponse>> {
  if (!isUuid(lojaId) || !input.nome.trim() || !Number.isInteger(input.ordem_exibicao) || input.ordem_exibicao < 0) {
    return { ok: false, error: "bad_request", message: "Confira os dados da praça", status: 400 };
  }
  return writeAuthenticatedJson(
    `/api/v1/lojas/${encodeURIComponent(lojaId)}/pracas`,
    "praça",
    (value): value is PracaResponse =>
      typeof value === "object" && value !== null && isPracaResponseArray([value]) &&
      isUuid((value as PracaResponse).id) && (value as PracaResponse).loja_id === lojaId,
    {
      nome: input.nome.trim(),
      ...(input.descricao.trim() ? { descricao: input.descricao.trim() } : {}),
      ...(input.cor ? { cor: input.cor } : {}),
      ordem_exibicao: input.ordem_exibicao,
      ativa: true,
    },
  );
}

export async function listPracas(
  lojaId: string,
  params?: ListPracasParams,
): Promise<ApiReadResult<PracaResponse[]>> {
  if (!isUuid(lojaId)) {
    return { ok: false, error: "bad_request", message: "Identificador da loja inválido", status: 400 };
  }

  const { limit, offset } = validatePaginationParams(params);
  const query = new URLSearchParams({ limit: String(limit), offset: String(offset) });
  return readAuthenticatedJson(
    `/api/v1/lojas/${encodeURIComponent(lojaId)}/pracas?${query.toString()}`,
    "loja ou listagem de praças",
    isPracaResponseArray,
  );
}

export async function updateLoja(
  lojaId: string,
  input: { nome: string; codigo: string },
): Promise<ApiReadResult<LojaResponse>> {
  if (!isUuid(lojaId) || !input.nome.trim() || !input.codigo.trim()) {
    return { ok: false, error: "bad_request", message: "Confira os dados da loja", status: 400 };
  }
  return writeAuthenticatedJson(
    `/api/v1/lojas/${encodeURIComponent(lojaId)}`,
    "loja",
    isLojaResponse,
    { nome: input.nome.trim(), codigo: input.codigo.trim() },
    "PATCH",
  );
}

export async function deleteLoja(lojaId: string): Promise<ApiReadResult<null>> {
  if (!isUuid(lojaId)) {
    return { ok: false, error: "bad_request", message: "Identificador da loja inválido", status: 400 };
  }
  const token = await getTokenFromCookie();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
  const request = await fetchWithToken(`${BACKEND_URL}/api/v1/lojas/${encodeURIComponent(lojaId)}`, token, "DELETE");
  if (!request.ok) return request;
  // 409 na exclusão de loja significa que ainda há praças ativas ou tickets
  // abertos vinculados — não é conflito de código duplicado.
  if (request.response.status === 409) {
    return {
      ok: false,
      error: "conflict",
      message: "Não é possível excluir a loja: existem praças ativas ou tickets abertos vinculados a ela.",
      status: 409,
    };
  }
  const responseError = apiErrorForResponse(request.response, "loja");
  if (responseError) return responseError;
  return { ok: true, data: null };
}

export async function updatePraca(
  pracaId: string,
  input: { nome: string; descricao: string; cor: string; ordem_exibicao: number },
): Promise<ApiReadResult<PracaResponse>> {
  if (!isUuid(pracaId) || !input.nome.trim() || !Number.isInteger(input.ordem_exibicao) || input.ordem_exibicao < 0) {
    return { ok: false, error: "bad_request", message: "Confira os dados da praça", status: 400 };
  }
  return writeAuthenticatedJson(
    `/api/v1/pracas/${encodeURIComponent(pracaId)}`,
    "praça",
    (value): value is PracaResponse =>
      typeof value === "object" && value !== null && isPracaResponseArray([value]) &&
      isUuid((value as PracaResponse).id),
    {
      nome: input.nome.trim(),
      ...(input.descricao.trim() ? { descricao: input.descricao.trim() } : {}),
      ...(input.cor ? { cor: input.cor } : {}),
      ordem_exibicao: input.ordem_exibicao,
    },
    "PATCH",
  );
}

export async function getTicketHistoryByPraca(
	lojaId: string,
	pracaId: string,
	startDate: string,
	endDate: string,
): Promise<ApiReadResult<TicketHistoryItem[]>> {
	if (!isUuid(lojaId) || !isUuid(pracaId)) {
		return { ok: false, error: "bad_request", message: "Identificador da loja ou praça inválido", status: 400 };
	}
	const token = await getTokenFromCookie();
	if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
	const request = await fetchWithToken(`${BACKEND_URL}/api/v1/lojas/${encodeURIComponent(lojaId)}/pracas/${encodeURIComponent(pracaId)}/historico?start_date=${encodeURIComponent(startDate)}&end_date=${encodeURIComponent(endDate)}`, token, "GET");
	if (!request.ok) return request;
	const responseError = apiErrorForResponse(request.response, "histórico");
	if (responseError) return responseError;
	const parsed = await parseResponseJson(request.response);
	if (!parsed.ok) return { ok: false, error: "invalid_response", message: "Resposta inválida do servidor" };
	if (!isTicketHistoryItemArray(parsed.value)) {
		return { ok: false, error: "invalid_response", message: "Formato de resposta inesperado" };
	}
	return { ok: true, data: parsed.value };
}

export async function deletePraca(pracaId: string): Promise<ApiReadResult<null>> {
	if (!isUuid(pracaId)) {
		return { ok: false, error: "bad_request", message: "Identificador da praça inválido", status: 400 };
	}
	const token = await getTokenFromCookie();
	if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada" };
	const request = await fetchWithToken(`${BACKEND_URL}/api/v1/pracas/${encodeURIComponent(pracaId)}`, token, "DELETE");
	if (!request.ok) return request;
	// 409 na exclusão de praça significa que há tickets ativos vinculados.
	if (request.response.status === 409) {
		return {
			ok: false,
			error: "conflict",
			message: "Não é possível excluir a praça: existem tickets ativos vinculados a ela.",
			status: 409,
		};
	}
	const responseError = apiErrorForResponse(request.response, "praça");
	if (responseError) return responseError;
	return { ok: true, data: null };
}
