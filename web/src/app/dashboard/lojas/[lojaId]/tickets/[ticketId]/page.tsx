import Link from "next/link";
import { redirect } from "next/navigation";
import { AlertCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Breadcrumbs } from "@/components/ui/breadcrumbs";
import { StatusBadge } from "@/components/ui/status-badge";
import { CancelTicketButton } from "@/components/dashboard/CancelTicketButton";
import { AppLayout } from "@/components/layouts/AppLayout";
import { getLojaAction } from "@/lib/api/lojas-actions";
import { getTicketAction } from "@/lib/api/tickets-actions";
import { isUuid, type ApiReadError } from "@/lib/api/types";

interface TicketDetailPageProps {
  params: Promise<{ lojaId: string; ticketId: string }>;
}

function message(error: ApiReadError): string {
  switch (error.error) {
    case "forbidden": return "Você não tem permissão para consultar este ticket.";
    case "not_found": return "Ticket não encontrado ou sem acesso.";
    case "bad_request": return "O identificador do ticket ou da loja é inválido.";
    case "invalid_response": return "O servidor retornou uma resposta inválida.";
    case "unauthorized": return "Sua sessão expirou. Faça login novamente.";
    default: return error.message;
  }
}

function canRetry(error: ApiReadError): boolean {
  return ["unavailable", "server_error", "timeout", "invalid_response"].includes(error.error);
}

function dateTime(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString("pt-BR");
}

export default async function TicketDetailPage({ params }: TicketDetailPageProps) {
  const { lojaId, ticketId } = await params;
  const retryHref = `/dashboard/lojas/${encodeURIComponent(lojaId)}/tickets/${encodeURIComponent(ticketId)}`;
  if (!isUuid(lojaId) || !isUuid(ticketId)) {
    return <AppLayout><ErrorView error={{ ok: false, error: "bad_request", message: "Identificador inválido", status: 400 }} retryHref={null} /></AppLayout>;
  }

  const [lojaResult, ticketResult] = await Promise.all([getLojaAction(lojaId), getTicketAction(ticketId)]);
  if ((!lojaResult.ok && lojaResult.error === "unauthorized") || (!ticketResult.ok && ticketResult.error === "unauthorized")) redirect("/");
  if (!lojaResult.ok) return <AppLayout><ErrorView error={lojaResult} retryHref={retryHref} /></AppLayout>;
  if (!ticketResult.ok) return <AppLayout><ErrorView error={ticketResult} retryHref={retryHref} /></AppLayout>;
  if (ticketResult.data.loja_id !== lojaId) {
    return <AppLayout><ErrorView error={{ ok: false, error: "not_found", message: "Ticket não encontrado ou sem acesso.", status: 404 }} retryHref={null} /></AppLayout>;
  }

  const ticket = ticketResult.data;
  return <AppLayout>
    <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
      <Breadcrumbs items={[
        { label: "Lojas", href: "/dashboard" },
        { label: lojaResult.data.nome, href: `/dashboard/lojas/${encodeURIComponent(lojaId)}/pracas` },
        { label: "Tickets", href: `/dashboard/lojas/${encodeURIComponent(lojaId)}/tickets` },
        { label: `Ticket ${ticket.numero_senha}` },
      ]} />

      <header className="mb-6">
        <h1 className="text-heading font-semibold text-2xl text-[var(--color-text-primary)] tracking-tight">
          Ticket {ticket.numero_senha}
        </h1>
        <p className="text-ui text-sm text-[var(--color-text-secondary)] mt-1">
          {lojaResult.data.nome} <span className="font-mono">({lojaResult.data.codigo})</span>
        </p>
        <div className="mt-2">
          <StatusBadge variant={lojaResult.data.ativo ? "success" : "error"} dot>
            {lojaResult.data.ativo ? "Loja ativa" : "Loja inativa"}
          </StatusBadge>
        </div>
      </header>

      <section className="mb-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Info label="Status" value={ticket.status} />
        <Info label="Data de referência" value={ticket.data_referencia} />
        <Info label="Criado em" value={dateTime(ticket.criado_em)} />
        <Info label="Atualizado em" value={dateTime(ticket.atualizado_em)} />
        {ticket.finalizado_em && <Info label="Finalizado em" value={dateTime(ticket.finalizado_em)} />}
      </section>

      {ticket.status === "ABERTO" && <div className="mb-6"><CancelTicketButton ticketId={ticket.id} /></div>}
      {!lojaResult.data.ativo && <p className="text-ui text-sm text-[var(--color-text-secondary)] mb-6">Esta loja está inativa. Esta tela exibe dados de consulta e não indica autorização para operações de escrita.</p>}

      <section>
        <h2 className="text-heading font-semibold text-xl text-[var(--color-text-primary)] mb-4">Praças do ticket</h2>
        {ticket.pracas.length === 0 ? (
          <p className="py-8 text-center text-ui text-sm text-[var(--color-text-secondary)]">Este ticket não possui praças.</p>
        ) : (
          <>
            {/* Desktop table */}
            <div className="hidden md:block overflow-x-auto">
              <table className="w-full text-ui text-sm">
                <thead>
                  <tr className="border-b border-[var(--color-border)]">
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Praça</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Status</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Pronto em</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Chamado em</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Rechamado em</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Retirado em</th>
                  </tr>
                </thead>
                <tbody>
                  {ticket.pracas.map((praca) => (
                    <tr key={praca.id} className="border-b border-[var(--color-border)]">
                      <td className="py-3 px-4 font-medium text-[var(--color-text-primary)]">{praca.praca_nome}</td>
                      <td className="py-3 px-4"><StatusBadge variant={praca.status === "CHAMADO" ? "info" : praca.status === "RETIRADO" ? "success" : "neutral"}>{praca.status}</StatusBadge></td>
                      <td className="py-3 px-4 text-[var(--color-text-secondary)]">{dateTime(praca.pronto_em)}</td>
                      <td className="py-3 px-4 text-[var(--color-text-secondary)]">{dateTime(praca.chamado_em)}</td>
                      <td className="py-3 px-4 text-[var(--color-text-secondary)]">{dateTime(praca.rechamado_em)}</td>
                      <td className="py-3 px-4 text-[var(--color-text-secondary)]">{dateTime(praca.retirado_em)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {/* Mobile cards */}
            <div className="md:hidden space-y-3">
              {ticket.pracas.map((praca) => (
                <div key={praca.id} className="border border-[var(--color-border)] rounded-[var(--radius)] p-4 space-y-2">
                  <div className="flex items-center justify-between">
                    <p className="font-medium text-[var(--color-text-primary)]">{praca.praca_nome}</p>
                    <StatusBadge variant={praca.status === "CHAMADO" ? "info" : praca.status === "RETIRADO" ? "success" : "neutral"}>{praca.status}</StatusBadge>
                  </div>
                  <div className="grid grid-cols-2 gap-2 text-xs text-[var(--color-text-secondary)]">
                    <div><span className="font-medium">Pronto:</span> {dateTime(praca.pronto_em)}</div>
                    <div><span className="font-medium">Chamado:</span> {dateTime(praca.chamado_em)}</div>
                    {praca.rechamado_em && <div><span className="font-medium">Rechamado:</span> {dateTime(praca.rechamado_em)}</div>}
                    {praca.retirado_em && <div><span className="font-medium">Retirado:</span> {dateTime(praca.retirado_em)}</div>}
                  </div>
                </div>
              ))}
            </div>
          </>
        )}
      </section>
    </div>
  </AppLayout>;
}

function Info({ label, value }: { label: string; value: string }) {
  return <div className="rounded-[var(--radius)] border border-[var(--color-border)] p-4">
    <p className="text-ui text-xs text-[var(--color-text-secondary)]">{label}</p>
    <p className="text-ui text-sm font-medium text-[var(--color-text-primary)] mt-1">{value}</p>
  </div>;
}

function ErrorView({ error, retryHref }: { error: ApiReadError; retryHref: string | null }) {
  return <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]" role="alert">
    <div className="flex items-center gap-3 text-[var(--color-error-text)]">
      <AlertCircle className="h-5 w-5" aria-hidden="true" />
      <h1 className="text-heading font-semibold text-xl">Não foi possível abrir o ticket</h1>
    </div>
    <p className="text-ui text-sm text-[var(--color-text-secondary)] mt-3">{message(error)}</p>
    {canRetry(error) && retryHref && <a href={retryHref} className="text-ui inline-block mt-4 font-medium underline underline-offset-4">Tentar novamente</a>}
  </div>;
}
