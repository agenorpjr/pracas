import "server-only";

import type { ApiReadError, ApiReadResult } from "./types";
import { isUuid } from "./types";
import { isPublicPanelSnapshot, type PublicPanelSnapshot } from "./public-panel-types";
import { getAccessToken } from "@/lib/auth/server";

export { isPublicPanelSnapshot } from "./public-panel-types";
export type { PublicPanelEvent, PublicPanelSnapshot, PublicPraca, PublicTicket } from "./public-panel-types";

const BACKEND_URL = process.env.BACKEND_URL || "http://localhost:8080";
const HTTP_TIMEOUT_MS = 10_000;

function panelError(status: number): ApiReadError {
  if (status === 401) return { ok: false, error: "unauthorized", message: "Sua sessão expirou. Entre novamente.", status };
  if (status === 403) return { ok: false, error: "forbidden", message: "Sua conta não tem acesso de visualização a esta loja.", status };
  if (status === 404) return { ok: false, error: "not_found", message: "Loja não encontrada", status };
  if (status >= 500) return { ok: false, error: "server_error", message: "Painel indisponível no momento", status };
  return { ok: false, error: "unavailable", message: "Não foi possível carregar o painel", status };
}

export async function getPublicPanel(lojaId: string): Promise<ApiReadResult<PublicPanelSnapshot>> {
  if (!isUuid(lojaId)) return { ok: false, error: "bad_request", message: "Identificador da loja inválido", status: 400 };
  const token = await getAccessToken();
  if (!token) return { ok: false, error: "unauthorized", message: "Sessão não encontrada", status: 401 };
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), HTTP_TIMEOUT_MS);
  try {
    const response = await fetch(`${BACKEND_URL}/api/v1/publico/painel/${encodeURIComponent(lojaId)}`, {
      method: "GET",
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
      signal: controller.signal,
    });
    if (!response.ok) return panelError(response.status);
    const value: unknown = await response.json();
    if (!isPublicPanelSnapshot(value) || value.loja.id !== lojaId) {
      return { ok: false, error: "invalid_response", message: "O servidor retornou um painel inválido" };
    }
    return { ok: true, data: value };
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      return { ok: false, error: "timeout", message: "Tempo de conexão esgotado ao carregar o painel" };
    }
    return { ok: false, error: "unavailable", message: "Painel indisponível no momento" };
  } finally {
    clearTimeout(timeout);
  }
}
