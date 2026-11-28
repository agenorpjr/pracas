import { cookies } from "next/headers";
import { headers } from "next/headers";
import { LoginResponse, MeResponse } from "./types";

const BACKEND_URL = process.env.BACKEND_URL || "http://localhost:8080";
const ACCESS_TOKEN_COOKIE = "access_token";
const REFRESH_TOKEN_COOKIE = "refresh_token";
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

function setAuthCookies(cookieStore: Awaited<ReturnType<typeof cookies>>, accessToken: string, refreshToken: string, isHttps: boolean) {
  // In development with self-signed certs, browsers block Secure cookies.
  // Use SameSite=lax and Secure=false in development even with HTTPS.
  const isDev = process.env.NODE_ENV === "development";
  const sameSite = isDev ? "lax" : (isHttps ? "none" : "lax");
  const secure = isHttps && !isDev;

  // Access token cookie (15 min)
  cookieStore.set(ACCESS_TOKEN_COOKIE, accessToken, {
    httpOnly: true,
    secure,
    sameSite,
    maxAge: 15 * 60, // 15 minutes
    path: "/",
  });

  // Refresh token cookie (7 days)
  cookieStore.set(REFRESH_TOKEN_COOKIE, refreshToken, {
    httpOnly: true,
    secure,
    sameSite,
    maxAge: 60 * 60 * 24 * 7, // 7 days
    path: "/",
  });
}

function clearAuthCookies(cookieStore: Awaited<ReturnType<typeof cookies>>, isHttps: boolean) {
  const isDev = process.env.NODE_ENV === "development";
  const sameSite = isDev ? "lax" : (isHttps ? "none" : "lax");
  const secure = isHttps && !isDev;

  cookieStore.set(ACCESS_TOKEN_COOKIE, "", {
    httpOnly: true,
    secure,
    sameSite,
    maxAge: -1,
    path: "/",
  });
  cookieStore.set(REFRESH_TOKEN_COOKIE, "", {
    httpOnly: true,
    secure,
    sameSite,
    maxAge: -1,
    path: "/",
  });
}

export async function loginAction(email: string, senha: string, empresaCodigo?: string): Promise<{ success: boolean; error?: string; permissoes?: string[]; isPlatformAdmin?: boolean }> {
  try {
    const body: { email: string; senha: string; empresa_codigo?: string } = { email, senha };
    if (empresaCodigo) {
      body.empresa_codigo = empresaCodigo;
    }
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/auth/login`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }, HTTP_TIMEOUT_MS);

    if (!res.ok) {
      if (res.status === 401) {
        return { success: false, error: "Credenciais inválidas" };
      }
      if (res.status === 429) {
        return { success: false, error: "Muitas tentativas. Tente novamente mais tarde." };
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
    setAuthCookies(cookieStore, data.access_token, data.refresh_token, isHttps);

    return { success: true, permissoes: data.usuario.permissoes, isPlatformAdmin: data.usuario.is_platform_admin };
  } catch (e) {
    if (e instanceof DOMException && e.name === "AbortError") {
      return { success: false, error: "Tempo de conexão esgotado. Tente novamente." };
    }
    return { success: false, error: "Erro de conexão. Verifique se o backend está rodando." };
  }
}

export async function logoutAction(): Promise<void> {
  const cookieStore = await cookies();
  const isHttps = await isHttpsRequest();
  clearAuthCookies(cookieStore, isHttps);
  
  // Also call backend logout to revoke session
  try {
    const accessToken = cookieStore.get(ACCESS_TOKEN_COOKIE)?.value;
    await fetchWithTimeout(`${BACKEND_URL}/api/v1/auth/logout`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}),
      },
    }, HTTP_TIMEOUT_MS);
  } catch {
    // Ignore errors - cookies are already cleared
  }
}

export type GetMeResult =
  | { ok: true; data: MeResponse }
  | { ok: false; reason: "no_session" | "invalid_session" | "unavailable" | "server_error" | "timeout"; message: string };

export async function getMeAction(): Promise<GetMeResult> {
  const cookieStore = await cookies();
  const accessToken = cookieStore.get(ACCESS_TOKEN_COOKIE)?.value;

  if (!accessToken) {
    return { ok: false, reason: "no_session", message: "Sessão não encontrada" };
  }

  try {
    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/me`, {
      method: "GET",
      headers: {
        Authorization: `Bearer ${accessToken}`,
        "Content-Type": "application/json",
      },
      cache: "no-store",
    }, HTTP_TIMEOUT_MS);

    if (res.status === 401) {
      // Try to refresh token
      const refreshed = await refreshTokenAction();
      if (!refreshed) {
        return { ok: false, reason: "invalid_session", message: "Sessão expirada ou inválida" };
      }
      // Retry with new token
      return getMeAction();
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

export async function refreshTokenAction(): Promise<boolean> {
  try {
    const cookieStore = await cookies();
    const refreshToken = cookieStore.get(REFRESH_TOKEN_COOKIE)?.value;
    
    if (!refreshToken) {
      return false;
    }

    const res = await fetchWithTimeout(`${BACKEND_URL}/api/v1/auth/refresh`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ refresh_token: refreshToken }),
    }, HTTP_TIMEOUT_MS);

    if (!res.ok) {
      return false;
    }

    const data = await res.json();
    const isHttps = await isHttpsRequest();
    setAuthCookies(cookieStore, data.access_token, data.refresh_token, isHttps);
    return true;
  } catch {
    return false;
  }
}

export async function getAccessToken(): Promise<string | null> {
  const cookieStore = await cookies();
  return cookieStore.get(ACCESS_TOKEN_COOKIE)?.value ?? null;
}

export async function getRefreshToken(): Promise<string | null> {
  const cookieStore = await cookies();
  return cookieStore.get(REFRESH_TOKEN_COOKIE)?.value ?? null;
}
