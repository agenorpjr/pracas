"use client";

import Link from "next/link";
import { useCallback, useRef, useState } from "react";
import { AlertCircle, ChevronLeft, ChevronRight, Loader2, RefreshCw, Ticket } from "lucide-react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { SkeletonTable, SkeletonCards } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { StatusBadge } from "@/components/ui/status-badge";
import { listTicketsAction } from "@/lib/api/tickets-actions";
import type { ApiReadError, ListTicketsParams, TicketResponse } from "@/lib/api/types";

interface TicketsListProps {
  lojaId: string;
  initialData: TicketResponse[];
  initialTotal: number;
  initialParams: ListTicketsParams;
  initialError?: ApiReadError;
}

function canRetry(error?: ApiReadError): boolean {
  return Boolean(error && ["unavailable", "server_error", "timeout", "invalid_response"].includes(error.error));
}

function errorMessage(error: ApiReadError): string {
  switch (error.error) {
    case "unauthorized": return "Sua sessão expirou. Faça login novamente.";
    case "forbidden": return "Você não tem permissão para consultar os tickets desta loja.";
    case "not_found": return "Loja não encontrada ou sem acesso.";
    case "bad_request": return "O identificador da loja é inválido.";
    case "invalid_response": return "O servidor retornou uma resposta inválida.";
    default: return error.message;
  }
}

function dateTime(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString("pt-BR");
}

function statusVariant(status: string): "success" | "error" | "info" | "neutral" {
  switch (status) {
    case "ABERTO": return "info";
    case "FINALIZADO": return "success";
    case "CANCELADO": return "error";
    default: return "neutral";
  }
}

export function TicketsList({ lojaId, initialData, initialTotal, initialParams, initialError }: TicketsListProps) {
  const router = useRouter();
  const [tickets, setTickets] = useState(initialData);
  const [total, setTotal] = useState(initialTotal);
  const [params, setParams] = useState(initialParams);
  const [currentError, setCurrentError] = useState<ApiReadError | undefined>(initialError);
  const [isLoading, setIsLoading] = useState(false);
  const loadingRef = useRef(false);
  const failedParamsRef = useRef<ListTicketsParams | null>(canRetry(initialError) ? initialParams : null);
  const limit = params.limit ?? 50;
  const offset = params.offset ?? 0;
  const hasPrevious = offset > 0;
  const hasNext = offset + tickets.length < total;

  const executePage = useCallback(async (attempted: ListTicketsParams, retry = false) => {
    if (loadingRef.current) return;
    loadingRef.current = true;
    setIsLoading(true);
    if (!retry) {
      setCurrentError(undefined);
      failedParamsRef.current = null;
    }
    try {
      const result = await listTicketsAction(lojaId, attempted);
      if (!result.ok) {
        setCurrentError(result);
        if (result.error === "unauthorized") {
          setTickets([]);
          setTotal(0);
          router.replace("/");
          return;
        }
        if (["forbidden", "not_found", "bad_request"].includes(result.error)) {
          setTickets([]);
          setTotal(0);
          return;
        }
        failedParamsRef.current = attempted;
        return;
      }
      setTickets(result.data.tickets);
      setTotal(result.data.total);
      setParams({ limit: result.data.limit, offset: result.data.offset });
      setCurrentError(undefined);
      failedParamsRef.current = null;
    } catch {
      setCurrentError({ ok: false, error: "unavailable", message: "Erro inesperado. Tente novamente." });
      failedParamsRef.current = attempted;
    } finally {
      setIsLoading(false);
      loadingRef.current = false;
    }
  }, [lojaId, router]);

  const retry = useCallback(() => executePage(failedParamsRef.current ?? params, true), [executePage, params]);
  const goPrevious = useCallback(() => {
    if (hasPrevious) executePage({ limit, offset: Math.max(0, offset - limit) });
  }, [executePage, hasPrevious, limit, offset]);
  const goNext = useCallback(() => {
    if (hasNext) executePage({ limit, offset: offset + limit });
  }, [executePage, hasNext, limit, offset]);

  return (
    <Card className="w-full bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft">
      <CardHeader className="p-6 pb-4">
        <CardTitle className="text-heading font-semibold text-xl text-[var(--color-text-primary)]">Tickets</CardTitle>
      </CardHeader>
      <CardContent className="p-6 pt-0">
        {currentError && <div className="mb-4 p-4 rounded-[var(--radius)] bg-[var(--color-error-bg)] border border-[var(--color-error)] text-[var(--color-error-text)] text-ui text-sm flex gap-3" role="alert">
          <AlertCircle className="h-5 w-5 flex-shrink-0" aria-hidden="true" />
          <div className="flex-1"><p className="font-medium">{errorMessage(currentError)}</p>
            {canRetry(currentError) && <Button variant="outline" size="sm" className="mt-2 h-8 text-ui" onClick={retry} disabled={isLoading}>
              {isLoading ? <><Loader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />Carregando...</> : <><RefreshCw className="mr-2 h-4 w-4" aria-hidden="true" />Tentar novamente</>}
            </Button>}
          </div>
        </div>}

        {isLoading && tickets.length === 0 && (
          <div className="hidden md:block"><SkeletonTable rows={5} cols={6} /></div>
        )}
        {isLoading && tickets.length === 0 && (
          <div className="md:hidden"><SkeletonCards count={3} /></div>
        )}

        {tickets.length === 0 && !currentError && !isLoading && (
          <EmptyState
            icon={Ticket}
            title="Nenhum ticket encontrado"
            description={offset > 0 ? "Nenhum ticket nesta página." : "Nenhum ticket disponível para esta loja."}
          />
        )}

        {tickets.length > 0 && (
          <>
            {/* Desktop table */}
            <div className="hidden md:block overflow-x-auto">
              <table className="w-full text-ui text-sm">
                <thead>
                  <tr className="border-b border-[var(--color-border)]">
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Senha</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Status</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Data</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Praças</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Criado em</th>
                    <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Ação</th>
                  </tr>
                </thead>
                <tbody>
                  {tickets.map((ticket) => (
                    <tr key={ticket.id} className="border-b border-[var(--color-border)] hover:bg-[var(--color-bg)]">
                      <td className="py-3 px-4 font-mono font-medium text-[var(--color-text-primary)]">{ticket.numero_senha}</td>
                      <td className="py-3 px-4"><StatusBadge variant={statusVariant(ticket.status)}>{ticket.status}</StatusBadge></td>
                      <td className="py-3 px-4 text-[var(--color-text-secondary)]">{ticket.data_referencia}</td>
                      <td className="py-3 px-4 text-[var(--color-text-secondary)]">{ticket.pracas.length}</td>
                      <td className="py-3 px-4 text-[var(--color-text-secondary)]">{dateTime(ticket.criado_em)}</td>
                      <td className="py-3 px-4"><Button asChild variant="outline" size="sm" className="h-8 text-ui">
                        <Link href={`/dashboard/lojas/${encodeURIComponent(lojaId)}/tickets/${encodeURIComponent(ticket.id)}`}>Ver ticket</Link>
                      </Button></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {/* Mobile cards */}
            <div className="md:hidden space-y-3">
              {tickets.map((ticket) => (
                <div key={ticket.id} className="border border-[var(--color-border)] rounded-[var(--radius)] p-4 space-y-3">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="font-mono text-lg font-bold text-[var(--color-text-primary)]">{ticket.numero_senha}</p>
                      <p className="text-xs text-[var(--color-text-secondary)] mt-0.5">{ticket.data_referencia} · {ticket.pracas.length} praça{ticket.pracas.length !== 1 ? "s" : ""}</p>
                    </div>
                    <StatusBadge variant={statusVariant(ticket.status)}>{ticket.status}</StatusBadge>
                  </div>
                  <p className="text-xs text-[var(--color-text-secondary)]">Criado: {dateTime(ticket.criado_em)}</p>
                  <Button asChild variant="outline" size="sm" className="h-9 w-full text-ui">
                    <Link href={`/dashboard/lojas/${encodeURIComponent(lojaId)}/tickets/${encodeURIComponent(ticket.id)}`}>Ver ticket</Link>
                  </Button>
                </div>
              ))}
            </div>
          </>
        )}

        <div className="mt-6 flex items-center justify-between">
          <p className="text-ui text-sm text-[var(--color-text-secondary)]">{total > 0 ? `Exibindo ${offset + 1}–${offset + tickets.length} de ${total}` : `Total: ${total}`}</p>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" onClick={goPrevious} disabled={!hasPrevious || isLoading}><ChevronLeft className="h-4 w-4" aria-hidden="true" />Anterior</Button>
            <Button variant="outline" size="sm" onClick={goNext} disabled={!hasNext || isLoading}>Próxima<ChevronRight className="h-4 w-4" aria-hidden="true" /></Button>
          </div>
        </div>
      </CardContent>
    </Card>
  );
}
