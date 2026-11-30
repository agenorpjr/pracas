"use client";

import { FormEvent, useCallback, useEffect, useState, useRef } from "react";
import { useRouter } from "next/navigation";
import { AlertCircle, Loader2, RefreshCw, Calendar, Filter, X, CheckCircle, Bell, ListOrdered, Download } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { usePublicPanelSnapshot } from "@/components/public/PublicPanelClient";
import { callTicketForPracaAction, operateTicketPracaAction } from "@/lib/api/operacao-actions";
import { getTicketHistoryByPracaAction } from "@/lib/api/lojas-actions";
import { formatDateOnly, formatTimeInOperationTimezone, todayInOperationTimezone } from "@/lib/date";
import type { ApiReadError, TicketHistoryItem, TicketPracaAction, TicketPracaLookupResponse } from "@/lib/api/types";
import type { PublicPanelSnapshot } from "@/lib/api/public-panel-types";

interface ProductionDeskProps {
  lojaId: string;
  pracaId: string;
  pracaNome: string;
  initialSnapshot: PublicPanelSnapshot;
}

function errorMessage(error: ApiReadError): string {
  switch (error.error) {
    case "unauthorized": return "Sua sessão expirou. Faça login novamente.";
    case "forbidden": return "Sua conta não está autorizada a operar esta praça.";
    case "not_found": return "Praça ou comanda não encontrada.";
    case "bad_request": return "Confira o número informado.";
    case "conflict": return "O estado do ticket mudou. Atualize a busca e tente novamente.";
    case "invalid_response": return "O servidor retornou uma resposta inválida.";
    default: return error.message;
  }
}

function time(value?: string): string {
  return formatTimeInOperationTimezone(value);
}

function formatDate(dateStr: string): string {
  return formatDateOnly(dateStr);
}

function getStatusBadge(status: string) {
  switch (status) {
    case "CHAMADO":
      return <Badge variant="success" className="gap-1"><Bell className="h-3 w-3" /> {status}</Badge>;
    case "RETIRADO":
      return <Badge variant="secondary" className="gap-1"><CheckCircle className="h-3 w-3" /> {status}</Badge>;
    case "PRONTO":
      return <Badge variant="default" className="gap-1"><CheckCircle className="h-3 w-3" /> {status}</Badge>;
    default:
      return <Badge variant="outline">{status}</Badge>;
  }
}

export function ProductionDesk({ lojaId, pracaId, pracaNome, initialSnapshot }: ProductionDeskProps) {
  const router = useRouter();
  const { snapshot, connected, connectionError } = usePublicPanelSnapshot(lojaId, initialSnapshot);
  const [numero, setNumero] = useState("");
  const [lookup, setLookup] = useState<TicketPracaLookupResponse | null>(null);
  const [lookupError, setLookupError] = useState<ApiReadError | undefined>();
  const [operationError, setOperationError] = useState<ApiReadError | undefined>();
  const [isSearching, setIsSearching] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const calledTickets = snapshot.pracas.find((praca) => praca.id === pracaId)?.tickets ?? [];

  // Mantém o cursor no campo de chamada: o operador digita a senha e aperta
  // Enter sem precisar clicar no input a cada comanda.
  const focusInput = useCallback(() => {
    const active = document.activeElement as HTMLElement | null;
    // Não rouba o foco de outro campo (ex.: datas do histórico).
    if (active && active !== document.body && active.tagName === "INPUT" && active !== inputRef.current) return;
    inputRef.current?.focus();
  }, []);

  useEffect(() => {
    focusInput();
    window.addEventListener("focus", focusInput);
    return () => window.removeEventListener("focus", focusInput);
  }, [focusInput]);

  // O input fica desabilitado durante a chamada; ao reabilitar, devolve o foco
  // (focar enquanto disabled não tem efeito).
  useEffect(() => {
    if (!isSearching) focusInput();
  }, [focusInput, isSearching]);

  // History state
  const [showHistory, setShowHistory] = useState(false);
  const [history, setHistory] = useState<TicketHistoryItem[]>([]);
  const [historyLoading, setHistoryLoading] = useState(false);
  const [historyError, setHistoryError] = useState<ApiReadError | undefined>();
  // O "hoje" do histórico é o dia da operação (America/Sao_Paulo), não o dia
  // UTC: entre 21:00 e 00:00 local o ISO do navegador já aponta para amanhã.
  const [startDate, setStartDate] = useState(() => todayInOperationTimezone());
  const [endDate, setEndDate] = useState(() => todayInOperationTimezone());
  // Exporta o período filtrado; a rota do Next repassa o token ao backend, que
  // aplica o mesmo escopo de autorização do histórico.
  const exportUrl = `/operacao/lojas/${lojaId}/pracas/${pracaId}/historico/export?start_date=${encodeURIComponent(startDate)}&end_date=${encodeURIComponent(endDate)}`;

  const callTicket = useCallback(async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (isSearching) return;
    setIsSearching(true);
    setLookupError(undefined);
    setOperationError(undefined);
    try {
      const result = await callTicketForPracaAction(lojaId, pracaId, numero);
      if (!result.ok) {
        setLookup(null);
        setLookupError(result);
        if (result.error === "unauthorized") router.replace("/");
        return;
      }
      setLookup(result.data);
      // Clear input after successful call
      setNumero("");
    } catch {
      setLookup(null);
      setLookupError({ ok: false, error: "unavailable", message: "Falha ao chamar a comanda" });
    } finally {
      setIsSearching(false);
    }
  }, [isSearching, lojaId, numero, pracaId, router]);

  const operate = useCallback(async (ticketId: string, action: TicketPracaAction) => {
    if (busyId) return;
    setBusyId(ticketId);
    setOperationError(undefined);
    try {
      const result = await operateTicketPracaAction(ticketId, pracaId, action);
      if (!result.ok) {
        setOperationError(result);
        if (result.error === "unauthorized") router.replace("/");
        return;
      }
      const plazaTicket = result.data.pracas.find((item) => item.praca_id === pracaId);
      if (!plazaTicket) {
        setOperationError({ ok: false, error: "invalid_response", message: "Resposta sem estado da praça consultada" });
        return;
      }
      setLookup((current) => current?.ticket_id === ticketId ? {
        ...current,
        status: plazaTicket.status,
        pronto_em: plazaTicket.pronto_em,
        chamado_em: plazaTicket.chamado_em,
        rechamado_em: plazaTicket.rechamado_em,
        retirado_em: plazaTicket.retirado_em,
      } : current);
    } catch {
      setOperationError({ ok: false, error: "unavailable", message: "Falha ao atualizar o ticket" });
    } finally {
      setBusyId(null);
      focusInput();
    }
  }, [busyId, focusInput, pracaId, router]);

  const loadHistory = useCallback(async () => {
    setHistoryLoading(true);
    setHistoryError(undefined);
    try {
      const result = await getTicketHistoryByPracaAction(lojaId, pracaId, startDate, endDate);
      if (!result.ok) {
        setHistoryError(result);
        return;
      }
      setHistory(result.data);
    } catch {
      setHistoryError({ ok: false, error: "unavailable", message: "Falha ao carregar histórico" });
    } finally {
      setHistoryLoading(false);
    }
  }, [lojaId, pracaId, startDate, endDate]);

  const toggleHistory = useCallback(() => {
    const next = !showHistory;
    setShowHistory(next);
    if (next) void loadHistory();
    focusInput();
  }, [focusInput, showHistory, loadHistory]);

  const activeLookup = lookup && lookup.status !== "RETIRADO";
  return (
    <div className="space-y-6">
      {/* Call Ticket Section */}
      <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
        <CardHeader className="pb-4">
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="text-heading text-lg font-semibold text-[var(--color-text-primary)] flex items-center gap-2">
                <Bell className="h-5 w-5 text-[var(--color-primary)]" />
                Chamar comanda
              </CardTitle>
              <CardDescription className="text-ui text-sm text-[var(--color-text-secondary)]">
                Quando o pedido estiver pronto em <strong>{pracaNome}</strong>, digite a senha da comanda para chamar o cliente no painel.
              </CardDescription>
            </div>
            <div className="flex items-center gap-2">
              <span className={`text-xs px-2 py-1 rounded-full ${connected ? "bg-emerald-100 text-emerald-700" : "bg-amber-100 text-amber-700"}`}>
                {connected ? "Conectado" : connectionError ? "Reconectando…" : "Conectando…"}
              </span>
            </div>
          </div>
        </CardHeader>
        <CardContent className="pt-0">
          <form onSubmit={callTicket} className="flex flex-col gap-4 sm:flex-row sm:items-end">
            <div className="flex-1">
              <Label htmlFor="numero-senha" className="text-sm font-medium text-[var(--color-text-primary)] mb-1 block">
                Número da comanda
              </Label>
              <Input
                ref={inputRef}
                id="numero-senha"
                value={numero}
                onChange={(event) => setNumero(event.target.value)}
                maxLength={64}
                autoComplete="off"
                autoFocus
                placeholder="Ex: A001"
                className="h-16 text-2xl font-mono text-center sm:text-left"
                disabled={isSearching}
              />
              <p className="mt-1 text-xs text-[var(--color-text-tertiary)]">
                Digite a senha e pressione Enter — o cursor permanece neste campo.
              </p>
            </div>
            <Button
              type="submit"
              variant="brand"
              disabled={isSearching || !numero.trim()}
              className="h-14 min-w-[180px] text-lg font-medium gap-2"
              size="default"
            >
              {isSearching ? (
                <>
                  <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />
                  Chamando...
                </>
              ) : (
                <>
                  <Bell className="h-5 w-5" aria-hidden="true" />
                  Pronto — chamar cliente
                </>
              )}
            </Button>
          </form>

          {lookupError && (
            <div className="mt-4 p-4 rounded-lg bg-[var(--color-error-bg)] border border-[var(--color-error)] flex items-center gap-3" role="alert">
              <AlertCircle className="h-5 w-5 text-[var(--color-error)] flex-shrink-0" />
              <p className="text-sm text-[var(--color-error-text)]">{errorMessage(lookupError)}</p>
            </div>
          )}

          {lookup && (
            <div className="mt-5 p-5 rounded-xl border border-[var(--color-border)] bg-[var(--color-bg)] animate-fade-in" aria-live="polite">
              <div className="flex flex-wrap items-center justify-between gap-4">
                <div className="flex items-center gap-4">
                  <div className="p-3 rounded-lg bg-[var(--color-primary)]/10">
                    <span className="font-mono text-3xl font-bold text-[var(--color-primary)]">{lookup.numero_senha}</span>
                  </div>
                  <div>
                    <p className="text-sm text-[var(--color-text-secondary)]">Status nesta praça:</p>
                    {/* Badge renderiza <div>: não pode ficar dentro de <p>. */}
                    <div className="font-semibold text-lg">{getStatusBadge(lookup.status)}</div>
                  </div>
                </div>
                <div className="flex items-center gap-3">
                  {lookup.status === "CHAMADO" && (
                    <Badge variant="success" className="gap-1 text-sm">
                      <Bell className="h-3 w-3" />
                      Chamado no painel
                    </Badge>
                  )}
                  {lookup.status === "RETIRADO" && (
                    <Badge variant="secondary" className="gap-1 text-sm">
                      <CheckCircle className="h-3 w-3" />
                      Retirada registrada
                    </Badge>
                  )}
                </div>
              </div>
              {lookup.status === "CHAMADO" && (
                <p className="mt-3 text-sm text-[var(--color-text-secondary)] flex items-center gap-2">
                  <span className="flex items-center gap-1 text-emerald-600">
                    <span className="h-2 w-2 rounded-full bg-emerald-500" />
                    Chamado {time(lookup.chamado_em)}
                  </span>
                  {lookup.rechamado_em && (
                    <span className="flex items-center gap-1 text-amber-600">
                      <span className="h-2 w-2 rounded-full bg-amber-500" />
                      Rechamado {time(lookup.rechamado_em)}
                    </span>
                  )}
                </p>
              )}
            </div>
          )}

          {operationError && (
            <div className="mt-4 p-4 rounded-lg bg-[var(--color-error-bg)] border border-[var(--color-error)] flex items-center gap-3" role="alert">
              <AlertCircle className="h-5 w-5 text-[var(--color-error)] flex-shrink-0" />
              <p className="text-sm text-[var(--color-error-text)]">{errorMessage(operationError)}</p>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Current Tickets Section */}
      <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
        <CardHeader className="pb-4">
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="text-heading text-lg font-semibold text-[var(--color-text-primary)] flex items-center gap-2">
                <ListOrdered className="h-5 w-5 text-[var(--color-primary)]" />
                Chamados nesta praça
              </CardTitle>
              <CardDescription className="text-ui text-sm text-[var(--color-text-secondary)]">
                A lista acompanha o painel público em tempo real.
              </CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent className="pt-0">
          {calledTickets.length === 0 ? (
            <div className="py-12 text-center">
              <Bell className="h-12 w-12 text-[var(--color-text-tertiary)] mx-auto mb-3" />
              <p className="text-[var(--color-text-secondary)]">Nenhum ticket chamado agora.</p>
              <p className="text-xs text-[var(--color-text-tertiary)] mt-1">Chame uma comanda acima para aparecer aqui.</p>
            </div>
          ) : (
            <ul className="space-y-2">
              {calledTickets.map((ticket) => (
                <li key={ticket.ticket_praca_id} className="flex flex-wrap items-center justify-between gap-4 p-4 rounded-xl border border-[var(--color-border)] bg-[var(--color-bg)] transition-all hover:border-[var(--color-primary)]/50">
                  <div className="flex items-center gap-4">
                    <div className="rounded-lg bg-[var(--color-primary)]/10 px-4 py-2">
                      <span className="font-mono text-3xl font-bold text-[var(--color-primary)]">{ticket.numero_senha}</span>
                    </div>
                    <div>
                      <p className="text-xs text-[var(--color-text-secondary)] flex items-center gap-1">
                        <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                        Chamado {time(ticket.chamado_em)}
                        {ticket.rechamado_em && ` · Rechamado ${time(ticket.rechamado_em)}`}
                      </p>
                    </div>
                  </div>
                  <div className="flex gap-2">
                    <Button
                      variant="outline"
                      onClick={() => operate(ticket.ticket_id, "rechamar")}
                      disabled={busyId !== null}
                      className="gap-2 h-10"
                      size="sm"
                    >
                      {busyId === ticket.ticket_id ? (
                        <Loader2 className="h-4 w-4 animate-spin" aria-label="Atualizando" />
                      ) : (
                        <>
                          <RefreshCw className="h-4 w-4" aria-hidden="true" />
                          Rechamar
                        </>
                      )}
                    </Button>
                    <Button
                      variant="success"
                      onClick={() => operate(ticket.ticket_id, "retirar")}
                      disabled={busyId !== null}
                      className="gap-2 h-10"
                      size="sm"
                    >
                      <CheckCircle className="h-4 w-4" aria-hidden="true" />
                      Retirada
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      {/* Historical Section */}
      <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
        <CardHeader className="pb-4">
          <div className="flex items-center justify-between flex-wrap gap-4">
            <div>
              <CardTitle className="text-heading text-lg font-semibold text-[var(--color-text-primary)] flex items-center gap-2">
                <Calendar className="h-5 w-5 text-[var(--color-primary)]" />
                Histórico de chamados
              </CardTitle>
              <CardDescription className="text-ui text-sm text-[var(--color-text-secondary)]">
                Histórico permanente de números chamados nesta praça.
              </CardDescription>
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={toggleHistory}
              className="h-9 gap-2"
            >
              {showHistory ? (
                <>
                  <X className="h-4 w-4" />
                  Fechar histórico
                </>
              ) : (
                <>
                  <Filter className="h-4 w-4" />
                  Ver histórico
                </>
              )}
            </Button>
          </div>
        </CardHeader>
        <CardContent className="pt-0">
          {showHistory && (
            <div className="space-y-4 animate-slide-down">
              {/* Date filters */}
              <div className="flex flex-wrap items-center gap-3 p-4 rounded-xl bg-[var(--color-bg)] border border-[var(--color-border)]">
                <div className="flex items-center gap-2">
                  <Calendar className="h-4 w-4 text-[var(--color-text-secondary)]" />
                  <Label className="text-sm text-[var(--color-text-secondary)]">De:</Label>
                  <Input
                    type="date"
                    value={startDate}
                    onChange={(e) => setStartDate(e.target.value)}
                    className="h-10 w-auto min-w-[160px]"
                  />
                </div>
                <div className="flex items-center gap-2">
                  <Label className="text-sm text-[var(--color-text-secondary)]">Até:</Label>
                  <Input
                    type="date"
                    value={endDate}
                    onChange={(e) => setEndDate(e.target.value)}
                    className="h-10 w-auto min-w-[160px]"
                  />
                </div>
                <Button
                  variant="default"
                  onClick={loadHistory}
                  disabled={historyLoading}
                  className="h-10 gap-2"
                >
                  <Filter className="h-4 w-4" />
                  {historyLoading ? "Carregando..." : "Filtrar"}
                </Button>
                <Button asChild variant="outline" className="h-10 gap-2">
                  <a href={exportUrl} download>
                    <Download className="h-4 w-4" aria-hidden="true" />
                    Exportar CSV
                  </a>
                </Button>
              </div>

              {historyError && (
                <div className="p-4 rounded-xl bg-[var(--color-error-bg)] border border-[var(--color-error)] flex items-center gap-3" role="alert">
                  <AlertCircle className="h-5 w-5 text-[var(--color-error)] flex-shrink-0" />
                  <div className="flex-1">
                    <p className="font-medium text-sm text-[var(--color-error-text)]">{historyError.message}</p>
                  </div>
                </div>
              )}

              {history.length === 0 && !historyLoading && (
                <div className="py-8 text-center">
                  <Calendar className="h-12 w-12 text-[var(--color-text-tertiary)] mx-auto mb-3" />
                  <p className="text-[var(--color-text-secondary)]">Nenhum chamado encontrado no período selecionado.</p>
                </div>
              )}

              {history.length > 0 && (
                <div className="space-y-2 max-h-96 overflow-y-auto pr-2">
                  {history.map((item, idx) => (
                    <div key={item.ticket_praca_id || idx} className="flex flex-wrap items-center justify-between gap-3 p-4 rounded-xl border border-[var(--color-border)] bg-[var(--color-bg)] hover:border-[var(--color-primary)]/50 transition-colors">
                      <div className="flex items-center gap-3">
                        <div className="p-2 rounded-lg bg-[var(--color-primary)]/10">
                          <span className="font-mono text-lg font-bold text-[var(--color-primary)]">{item.numero_senha}</span>
                        </div>
                        {getStatusBadge(item.status)}
                      </div>
                      <div className="flex flex-wrap items-center gap-3 text-sm text-[var(--color-text-secondary)]">
                        <span className="flex items-center gap-1">
                          <Calendar className="h-3.5 w-3.5" />
                          {formatDate(item.data_referencia)}
                        </span>
                        {item.chamado_em && (
                          <span className="flex items-center gap-1 text-emerald-600">
                            <span className="h-2 w-2 rounded-full bg-emerald-500" />
                            Chamado {time(item.chamado_em)}
                          </span>
                        )}
                        {item.rechamado_em && (
                          <span className="flex items-center gap-1 text-amber-600">
                            <span className="h-2 w-2 rounded-full bg-amber-500" />
                            Rechamado {time(item.rechamado_em)}
                          </span>
                        )}
                        {item.retirado_em && (
                          <span className="flex items-center gap-1 text-slate-600">
                            <span className="h-2 w-2 rounded-full bg-slate-500" />
                            Retirado {time(item.retirado_em)}
                          </span>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </CardContent>
      </Card>

      {activeLookup && (
        <p className="text-xs text-[var(--color-text-tertiary)] text-center py-2">
          As ações ficam limitadas à praça <strong>{pracaNome}</strong> e são autorizadas pelo servidor.
        </p>
      )}
    </div>
  );
}
