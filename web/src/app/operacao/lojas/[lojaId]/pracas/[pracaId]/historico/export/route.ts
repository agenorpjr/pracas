import { isTicketHistoryItemArray, isUuid } from "@/lib/api/types";
import { getAccessToken } from "@/lib/auth/server";
import { formatDateOnly, formatTimeInOperationTimezone } from "@/lib/date";

const BACKEND_URL = (process.env.BACKEND_URL || "http://localhost:8080").replace(/\/$/, "");
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

// Escapa um campo CSV (RFC 4180): aspas duplicadas e campos com vírgula,
// aspas ou quebra de linha entre aspas.
function csvField(value: string): string {
  if (/[",\r\n]/.test(value)) return `"${value.replace(/"/g, '""')}"`;
  return value;
}

// Exporta o histórico de chamados da praça no período filtrado.
//
// A autorização é a mesma do endpoint JSON: o token do cookie é repassado ao
// backend, que valida empresa/loja/praça. O CSV usa o fuso da operação
// (America/Sao_Paulo) para os horários, igual à tela de operação.
export async function GET(
  request: Request,
  { params }: { params: Promise<{ lojaId: string; pracaId: string }> },
) {
  const { lojaId, pracaId } = await params;
  if (!isUuid(lojaId) || !isUuid(pracaId)) {
    return Response.json({ message: "Identificador da loja ou praça inválido" }, { status: 400 });
  }

  const url = new URL(request.url);
  const startDate = url.searchParams.get("start_date") ?? "";
  const endDate = url.searchParams.get("end_date") ?? "";
  if (!DATE_RE.test(startDate) || !DATE_RE.test(endDate)) {
    return Response.json(
      { message: "start_date e end_date devem estar no formato YYYY-MM-DD" },
      { status: 400 },
    );
  }
  if (startDate > endDate) {
    return Response.json({ message: "start_date deve ser anterior ou igual a end_date" }, { status: 400 });
  }

  const token = await getAccessToken();
  if (!token) return Response.json({ message: "Sessão não encontrada" }, { status: 401 });

  let upstream: Response;
  try {
    upstream = await fetch(
      `${BACKEND_URL}/api/v1/lojas/${encodeURIComponent(lojaId)}/pracas/${encodeURIComponent(pracaId)}/historico?start_date=${encodeURIComponent(startDate)}&end_date=${encodeURIComponent(endDate)}`,
      { headers: { Authorization: `Bearer ${token}` }, cache: "no-store" },
    );
  } catch {
    return Response.json({ message: "Histórico indisponível no momento" }, { status: 503 });
  }

  if (!upstream.ok) {
    const message =
      upstream.status === 401
        ? "Sessão expirada"
        : upstream.status === 403
          ? "Sem permissão para exportar este histórico"
          : upstream.status === 404
            ? "Praça não encontrada"
            : "Falha ao carregar o histórico";
    return Response.json({ message }, { status: upstream.status });
  }

  const payload: unknown = await upstream.json().catch(() => null);
  if (!isTicketHistoryItemArray(payload)) {
    return Response.json({ message: "Resposta inválida do servidor" }, { status: 502 });
  }

  const lines = ["Senha,Status,Data,Chamado,Rechamado,Retirado"];
  for (const item of payload) {
    lines.push(
      [
        csvField(item.numero_senha),
        csvField(item.status),
        csvField(formatDateOnly(item.data_referencia)),
        csvField(formatTimeInOperationTimezone(item.chamado_em)),
        csvField(formatTimeInOperationTimezone(item.rechamado_em)),
        csvField(formatTimeInOperationTimezone(item.retirado_em)),
      ].join(","),
    );
  }

  return new Response(`${lines.join("\r\n")}\r\n`, {
    status: 200,
    headers: {
      "Content-Type": "text/csv; charset=utf-8",
      "Content-Disposition": `attachment; filename="historico-${pracaId}-${startDate}_${endDate}.csv"`,
      "Cache-Control": "no-store",
    },
  });
}
