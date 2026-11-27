import { isUuid } from "@/lib/api/types";
import { getAccessToken } from "@/lib/auth/server";

const BACKEND_URL = (process.env.BACKEND_URL || "http://localhost:8080").replace(/\/$/, "");

export async function GET(_request: Request, { params }: { params: Promise<{ lojaId: string }> }) {
  const { lojaId } = await params;
  if (!isUuid(lojaId)) return Response.json({ message: "Identificador da loja inválido" }, { status: 400 });
  const token = await getAccessToken();
  if (!token) return Response.json({ message: "Sessão não encontrada" }, { status: 401 });
  try {
    const upstream = await fetch(`${BACKEND_URL}/api/v1/publico/painel/${encodeURIComponent(lojaId)}`, {
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
    });
    return new Response(upstream.body, {
      status: upstream.status,
      headers: {
        "Content-Type": upstream.headers.get("content-type") || "application/json",
        "Cache-Control": "no-store",
      },
    });
  } catch {
    return Response.json({ message: "Painel indisponível no momento" }, { status: 503 });
  }
}
