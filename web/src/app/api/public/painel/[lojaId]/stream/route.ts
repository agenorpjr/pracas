import { isUuid } from "@/lib/api/types";
import { getAccessToken } from "@/lib/auth/server";

const BACKEND_URL = (process.env.BACKEND_URL || "http://localhost:8080").replace(/\/$/, "");

export async function GET(request: Request, { params }: { params: Promise<{ lojaId: string }> }) {
  const { lojaId } = await params;
  if (!isUuid(lojaId)) return new Response("Invalid loja_id", { status: 400 });
  const token = await getAccessToken();
  if (!token) return new Response("Session required", { status: 401 });
  try {
    const upstream = await fetch(`${BACKEND_URL}/api/v1/publico/painel/${encodeURIComponent(lojaId)}/stream`, {
      headers: { Accept: "text/event-stream", Authorization: `Bearer ${token}` },
      cache: "no-store",
      signal: request.signal,
    });
    if (!upstream.ok || !upstream.body) {
      return new Response(upstream.body, { status: upstream.status || 502, headers: { "Cache-Control": "no-store" } });
    }
    return new Response(upstream.body, {
      headers: {
        "Content-Type": "text/event-stream; charset=utf-8",
        "Cache-Control": "no-cache, no-transform",
        Connection: "keep-alive",
        "X-Accel-Buffering": "no",
      },
    });
  } catch {
    return new Response("Panel stream unavailable", { status: 503 });
  }
}
