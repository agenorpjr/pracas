import { cookies } from "next/headers";
import { headers } from "next/headers";
import { LoginResponse, MeResponse } from "./types";

const BACKEND_URL = process.env.BACKEND_URL || "http://localhost:8080";
const COOKIE_NAME = "auth_token";
const COOKIE_MAX_AGE = 60 * 60 * 24 * 7; // 7 days
const HTTP_TIMEOUT_MS = 10_000;

// Detecta HTTPS via header X-Forwarded-Proto (nginx proxy) ou variável de ambiente
// Em desenvolvimento com nginx + cert auto-assinado, o proxy envia X-Forwarded-Proto: https
async function isHttpsRequest(): Promise<boolean> {
  try {
    const headersList = await headers();
    const forwardedProto = headersList.get("x-forwarded-proto");
    if (forwardedProto) {
      return forwardedProto === "https";
    }
  } catch {
    // headers() não disponível em todos os contextos (ex: build time)
  }
  // Fallback: variável de ambiente ou false
  return process.env.NEXT_PUBLIC_HTTPS === "true";
}

async function fetchWithTimeout(url: string, options: RequestInit, timeoutMs: number): Promise<Response> {
  const controller = new AbortController();
  const id = setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetch(url, { ...options, signal: controller.signal });
  } finally {
    clearTimeout(id);
  }
}

export async function loginAction(email: string, senha: string): Promise<{ success: boolean; error?: string }> {
  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/auth/login`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, senha }),
    }, HTTP_TIMEOUT_MS);

    if (!res.ok) {
      if (res.status === 401) {
        return { success: false, error: "Credenciais inválidas" };
      }
      if (res.status >= 500) {
        return { success: false, error: "Serviço indisponível. Tente novamente mais tarde." };
      }
      const data = await res.json().catch(() => ({}));
      return { success: false, error: data.message || "Erro ao fazer login" };
    }

    const data: LoginResponse = await res.json();

    const cookieStore = await cookies();
    const isHttps = await isHttpsRequest();
    cookieStore.set(COOKIE_NAME, data.token, {
      httpOnly: true,
      secure: isHttps,
      sameSite: isHttps ? "none" : "lax",
      maxAge: COOKIE_MAX_AGE,
      path: "/",
    });

    return { success: true };
  } catch (e) {
    if (e instanceof DOMException && e.name === "AbortError") {
      return { success: false, error: "Tempo de conexão esgotado. Tente novamente." };
    }
    return { success: false, error: "Erro de conexão. Verifique se o backend está rodando." };
  }
}

export async function logoutAction(): Promise<void> {
  const cookieStore = await cookies();
  cookieStore.delete(COOKIE_NAME);
}

export type GetMeResult =
  | { ok: true; data: MeResponse }
  | { ok: false; reason: "no_session" | "invalid_session" | "unavailable" | "server_error" | "timeout"; message: string };

export async function getMeAction(): Promise<GetMeResult> {
  const cookieStore = await cookies();
  const token = cookieStore.get(COOKIE_NAME)?.value;

  if (!token) {
    return { ok: false, reason: "no_session", message: "Sessão não encontrada" };
  }

  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/me`, {
      method: "GET",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      cache: "no-store",
    }, HTTP_TIMEOUT_MS);

    if (res.status === 401) {
      return { ok: false, reason: "invalid_session", message: "Sessão expirada ou inválida" };
    }

    if (res.status >= 500) {
      return { ok: false, reason: "server_error", message: "Erro no servidor. Tente novamente mais tarde." };
    }

    if (!res.ok) {
      return { ok: false, reason: "unavailable", message: "Serviço indisponível no momento" };
    }

    const data: MeResponse = await res.json();
    return { ok: true, data };
  } catch (e) {
    if (e instanceof DOMException && e.name === "AbortError") {
      return { ok: false, reason: "timeout", message: "Tempo de conexão esgotado. Tente novamente." };
    }
    return { ok: false, reason: "unavailable", message: "Erro de conexão. Verifique se o backend está rodando." };
  }
}

export async function getToken(): Promise<string | null> {
  const cookieStore = await cookies();
  return cookieStore.get(COOKIE_NAME)?.value ?? null;
}
