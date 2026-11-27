import { redirect } from "next/navigation";
import { AlertCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Breadcrumbs } from "@/components/ui/breadcrumbs";
import { TicketsList } from "@/components/dashboard/TicketsList";
import { AppLayout } from "@/components/layouts/AppLayout";
import { getLojaAction } from "@/lib/api/lojas-actions";
import { listTicketsAction } from "@/lib/api/tickets-actions";
import { isUuid, type ApiReadError, type ListTicketsParams } from "@/lib/api/types";

const INITIAL_PARAMS: ListTicketsParams = { limit: 50, offset: 0 };

interface TicketsPageProps {
  params: Promise<{ lojaId: string }>;
}

function errorMessage(error: ApiReadError): string {
  switch (error.error) {
    case "forbidden": return "Você não tem permissão para consultar esta loja ou seus tickets.";
    case "not_found": return "Loja não encontrada ou sem acesso.";
    case "bad_request": return "O identificador da loja é inválido.";
    case "invalid_response": return "O servidor retornou uma resposta inválida.";
    case "unauthorized": return "Sua sessão expirou. Faça login novamente.";
    default: return error.message;
  }
}

function canRetry(error: ApiReadError): boolean {
  return ["unavailable", "server_error", "timeout", "invalid_response"].includes(error.error);
}

export default async function TicketsPage({ params }: TicketsPageProps) {
  const { lojaId } = await params;
  if (!isUuid(lojaId)) {
    return <AppLayout><ErrorPanel error={{ ok: false, error: "bad_request", message: "Identificador da loja inválido", status: 400 }} retryHref={null} /></AppLayout>;
  }

  const lojaResult = await getLojaAction(lojaId);
  if (!lojaResult.ok && lojaResult.error === "unauthorized") redirect("/");
  const ticketsResult = lojaResult.ok ? await listTicketsAction(lojaId, INITIAL_PARAMS) : undefined;
  if (ticketsResult && !ticketsResult.ok && ticketsResult.error === "unauthorized") redirect("/");

  if (!lojaResult.ok) {
    return <AppLayout><ErrorPanel error={lojaResult} retryHref={`/dashboard/lojas/${encodeURIComponent(lojaId)}/tickets`} /></AppLayout>;
  }

  const ticketError = ticketsResult && !ticketsResult.ok ? ticketsResult : undefined;
  return <AppLayout>
    <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
      <Breadcrumbs items={[
        { label: "Lojas", href: "/dashboard" },
        { label: lojaResult.data.nome, href: `/dashboard/lojas/${encodeURIComponent(lojaId)}/pracas` },
        { label: "Tickets" },
      ]} />
      <header className="mb-6">
        <h1 className="text-heading font-semibold text-2xl text-[var(--color-text-primary)] tracking-tight leading-snug">
          Tickets — {lojaResult.data.nome}
        </h1>
        <div className="mt-2 flex flex-wrap items-center gap-3">
          <p className="text-ui text-sm text-[var(--color-text-secondary)]">Código: <span className="font-mono">{lojaResult.data.codigo}</span></p>
          <span className={`inline-flex items-center px-2 py-1 rounded-full text-xs font-medium ${lojaResult.data.ativo ? "bg-[var(--color-success-bg)] text-[var(--color-success-text)]" : "bg-[var(--color-error-bg)] text-[var(--color-error-text)]"}`}>
            {lojaResult.data.ativo ? "Ativa" : "Inativa"}
          </span>
        </div>
        {!lojaResult.data.ativo && <p className="text-ui text-sm text-[var(--color-text-secondary)] mt-2">Esta loja está inativa.</p>}
      </header>
      <TicketsList
        key={`${lojaId}-${ticketsResult?.ok ? ticketsResult.data.total : "error"}-${ticketsResult?.ok ? ticketsResult.data.tickets[0]?.id ?? "empty" : ""}`}
        lojaId={lojaId}
        initialData={ticketsResult?.ok ? ticketsResult.data.tickets : []}
        initialTotal={ticketsResult?.ok ? ticketsResult.data.total : 0}
        initialParams={ticketsResult?.ok ? { limit: ticketsResult.data.limit, offset: ticketsResult.data.offset } : INITIAL_PARAMS}
        initialError={ticketError}
      />
    </div>
  </AppLayout>;
}

function ErrorPanel({ error, retryHref }: { error: ApiReadError; retryHref: string | null }) {
  return <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]" role="alert">
    <div className="flex items-center gap-3 text-[var(--color-error-text)]">
      <AlertCircle className="h-5 w-5" aria-hidden="true" />
      <h1 className="text-heading font-semibold text-xl">Não foi possível abrir os tickets</h1>
    </div>
    <p className="text-ui text-sm text-[var(--color-text-secondary)] mt-3">{errorMessage(error)}</p>
    {canRetry(error) && retryHref && <a href={retryHref} className="text-ui inline-block mt-4 font-medium underline underline-offset-4">Tentar novamente</a>}
  </div>;
}
