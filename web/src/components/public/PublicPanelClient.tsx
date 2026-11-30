"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { isPublicPanelEvent, isPublicPanelSnapshot, type PublicPanelEvent, type PublicPanelSnapshot, type PublicTicket } from "@/lib/api/public-panel-types";
import { formatTimeInOperationTimezone } from "@/lib/date";
import { logout } from "@/lib/auth/actions";
import { Maximize, Minimize, LogOut, Wifi, WifiOff, Clock } from "lucide-react";

interface PublicPanelClientProps {
  lojaId: string;
  initialSnapshot: PublicPanelSnapshot;
}

function applyPublicEvent(snapshot: PublicPanelSnapshot, event: PublicPanelEvent): PublicPanelSnapshot | null {
  if (event.evento === "TICKET_CANCELADO" || event.evento === "TICKET_FINALIZADO") {
    return {
      ...snapshot,
      seq: event.seq,
      pracas: snapshot.pracas.map((praca) => ({
        ...praca,
        tickets: praca.tickets.filter((ticket) => ticket.ticket_id !== event.ticket_id),
      })),
    };
  }

  const plazaExists = snapshot.pracas.some((praca) => praca.id === event.praca_id);
  if (!plazaExists) return null;
  const eventTicket: PublicTicket = {
    ticket_id: event.ticket_id,
    ticket_praca_id: event.ticket_praca_id,
    numero_senha: event.numero_senha,
    status: "CHAMADO",
    chamado_em: event.chamado_em,
    rechamado_em: event.rechamado_em,
  };

  return {
    ...snapshot,
    seq: event.seq,
    pracas: snapshot.pracas.map((praca) => {
      if (praca.id !== event.praca_id) return praca;
      if (event.evento === "PRACA_RETIRADA") {
        return { ...praca, tickets: praca.tickets.filter((ticket) => ticket.ticket_praca_id !== event.ticket_praca_id) };
      }
      const exists = praca.tickets.some((ticket) => ticket.ticket_praca_id === event.ticket_praca_id);
      if (exists) {
        return { ...praca, tickets: praca.tickets.map((ticket) => ticket.ticket_praca_id === event.ticket_praca_id ? eventTicket : ticket) };
      }
      return { ...praca, tickets: [eventTicket, ...praca.tickets] };
    }),
  };
}

export function usePublicPanelSnapshot(lojaId: string, initialSnapshot: PublicPanelSnapshot) {
  const [snapshot, setSnapshot] = useState(initialSnapshot);
  const [connected, setConnected] = useState(false);
  const [connectionError, setConnectionError] = useState(false);
  // Ref estável: evita reconectar o EventSource quando o objeto de snapshot
  // muda de identidade entre renders.
  const snapshotRef = useRef(initialSnapshot);

  useEffect(() => {
    let active = true;
    let lastSeq = initialSnapshot.seq;
    let source: EventSource | undefined;
    let resyncing = false;
    let checkingSession = false;

    const connect = () => {
      if (!active) return;
      source = new EventSource(`/api/public/painel/${encodeURIComponent(lojaId)}/stream`);
      source.onopen = () => {
        if (active) {
          setConnected(true);
          setConnectionError(false);
        }
      };
      source.onerror = () => {
        if (active) setConnected(false);
        if (checkingSession) return;
        checkingSession = true;
        void fetch(`/api/public/painel/${encodeURIComponent(lojaId)}`, { cache: "no-store" })
          .then((response) => {
            if (response.status === 401) window.location.replace("/");
            else if (response.status === 403 || response.status === 404) window.location.replace("/dashboard");
          })
          .catch(() => undefined)
          .finally(() => { checkingSession = false; });
      };
      source.addEventListener("initial", (message) => {
        try {
          const value: unknown = JSON.parse((message as MessageEvent<string>).data);
          if (!isPublicPanelSnapshot(value) || value.loja.id !== lojaId) throw new Error("Invalid snapshot");
          lastSeq = value.seq;
          snapshotRef.current = value;
          setSnapshot(value);
          setConnectionError(false);
        } catch {
          setConnectionError(true);
        }
      });
      source.onmessage = (message) => {
        try {
          const value: unknown = JSON.parse(message.data);
          if (!isPublicPanelEvent(value)) return;
          // seq igual = entrega duplicada (ignora). seq menor = o contador do
          // servidor foi reiniciado (ex.: TTL da chave no Redis expirou), então
          // o painel precisa ressincronizar em vez de descartar o evento.
          if (value.seq === lastSeq) return;
          if (value.seq < lastSeq || value.seq !== lastSeq + 1) {
            void resync();
            return;
          }
          const next = applyPublicEvent(snapshotRef.current, value);
          if (!next) {
            void resync();
            return;
          }
          lastSeq = value.seq;
          snapshotRef.current = next;
          setSnapshot(next);
        } catch {
          setConnectionError(true);
        }
      };
    };

    const resync = async () => {
      if (!active || resyncing) return;
      resyncing = true;
      source?.close();
      setConnected(false);
      try {
        const response = await fetch(`/api/public/painel/${encodeURIComponent(lojaId)}`, { cache: "no-store" });
        const value: unknown = await response.json();
        if (!response.ok || !isPublicPanelSnapshot(value) || value.loja.id !== lojaId) throw new Error("Snapshot unavailable");
        lastSeq = value.seq;
        snapshotRef.current = value;
        setSnapshot(value);
        setConnectionError(false);
      } catch {
        setConnectionError(true);
      } finally {
        resyncing = false;
        if (active) connect();
      }
    };

    snapshotRef.current = initialSnapshot;
    connect();
    return () => {
      active = false;
      source?.close();
    };
    // initialSnapshot é apenas o ponto de partida; o evento "initial" do SSE
    // substitui o estado logo em seguida, então não deve reconectar o stream.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lojaId]);

  return { snapshot, connected, connectionError };
}

export function PublicPanelClient({ lojaId, initialSnapshot }: PublicPanelClientProps) {
  const { snapshot, connected, connectionError } = usePublicPanelSnapshot(lojaId, initialSnapshot);
  const [clock, setClock] = useState("");
  const [fullscreen, setFullscreen] = useState(false);
  const containerRef = useRef<HTMLElement>(null);

  useEffect(() => {
    const updateClock = () => setClock(new Date().toLocaleTimeString("pt-BR", { hour12: false }));
    updateClock();
    const timer = window.setInterval(updateClock, 1000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    const change = () => setFullscreen(Boolean(document.fullscreenElement));
    document.addEventListener("fullscreenchange", change);
    return () => document.removeEventListener("fullscreenchange", change);
  }, []);

  const toggleFullscreen = useCallback(async () => {
    if (!document.fullscreenElement) await containerRef.current?.requestFullscreen().catch(() => undefined);
    else await document.exitFullscreen().catch(() => undefined);
  }, []);

  const sortedPracas = [...snapshot.pracas].sort(
    (a, b) => a.ordem_exibicao - b.ordem_exibicao || a.nome.localeCompare(b.nome)
  );

  return (
    <main
      ref={containerRef}
      className="min-h-screen overflow-x-auto bg-gradient-to-br from-slate-50 via-white to-slate-100 p-4 sm:p-6 lg:p-8"
    >
      {/* Header */}
      <header className="mb-6 flex flex-wrap items-center justify-between gap-4 border-b border-slate-200 pb-5">
        <div className="flex items-center gap-3">
          <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400 to-emerald-600 shadow-lg shadow-emerald-500/20">
            <span className="text-xl font-bold text-white">CP</span>
          </div>
          <h1 className="text-[clamp(1.5rem,2.4vw,2.5rem)] font-bold uppercase leading-none tracking-wide text-slate-900 [text-shadow:0_2px_8px_rgba(71,85,105,0.35)]">{snapshot.loja.nome}</h1>
        </div>

        <div className="flex items-center gap-3">
          <div
            className={`flex items-center gap-2 rounded-full px-5 py-2.5 text-[clamp(0.9rem,1.1vw,1.3rem)] font-medium ${
              connected
                ? "bg-emerald-100 text-emerald-700"
                : connectionError
                  ? "bg-amber-100 text-amber-700"
                  : "bg-blue-100 text-blue-700"
            }`}
            aria-live="polite"
          >
            {connected ? <Wifi className="h-5 w-5" /> : <WifiOff className="h-5 w-5" />}
            <span className="hidden sm:inline">
              {connected ? "Ao vivo" : connectionError ? "Reconectando…" : "Conectando…"}
            </span>
          </div>

          <div className="flex items-center gap-2 rounded-lg bg-slate-100 px-4 py-2">
            <Clock className="h-6 w-6 text-slate-400" />
            <time className="font-mono text-[clamp(1.25rem,1.8vw,2.25rem)] tabular-nums text-slate-700">{clock}</time>
          </div>

          <button
            type="button"
            onClick={toggleFullscreen}
            className="flex h-11 w-11 items-center justify-center rounded-lg bg-slate-100 text-slate-500 transition-colors hover:bg-slate-200 hover:text-slate-700"
            aria-label={fullscreen ? "Sair da tela cheia" : "Tela cheia"}
          >
            {fullscreen ? <Minimize className="h-5 w-5" /> : <Maximize className="h-5 w-5" />}
          </button>

          <form action={logout}>
            <button
              type="submit"
              className="flex h-11 w-11 items-center justify-center rounded-lg bg-slate-100 text-slate-500 transition-colors hover:bg-red-50 hover:text-red-500"
              aria-label="Sair"
            >
              <LogOut className="h-5 w-5" />
            </button>
          </form>
        </div>
      </header>

      {/* Content */}
      {snapshot.pracas.length === 0 ? (
        <div className="flex min-h-[60vh] flex-col items-center justify-center text-center">
          <div className="mb-4 flex h-20 w-20 items-center justify-center rounded-full bg-slate-100">
            <span className="text-3xl">📋</span>
          </div>
          <p className="text-[clamp(1.5rem,2.5vw,2.5rem)] text-slate-400">Nenhuma praça ativa nesta loja.</p>
        </div>
      ) : (
        <section className="grid grid-cols-[repeat(auto-fit,minmax(340px,1fr))] gap-5 lg:gap-6" aria-label="Praças">
          {sortedPracas.map((praca) => (
            <article
              key={praca.id}
              className="group relative overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-lg transition-all hover:shadow-xl"
            >
              {/* Praça header - colored bar, white text, NO buttons */}
              <div
                className="px-5 py-3.5"
                style={{ backgroundColor: praca.cor || "#4a90d9" }}
              >
                <div className="flex items-center gap-3">
                  <div className="h-3 w-3 rounded-full bg-white/80" />
                  <h2 className="text-[clamp(1.25rem,2vw,2.25rem)] font-extrabold uppercase leading-none tracking-wide text-white [text-shadow:0_2px_10px_rgba(71,85,105,0.75)]">
                    {praca.nome}
                  </h2>
                  <span className="ml-auto rounded-full bg-white/20 px-3 py-0.5 text-[clamp(1rem,1.3vw,1.5rem)] font-semibold text-white">
                    {praca.tickets.length}
                  </span>
                </div>
              </div>

              {/* Tickets - white body */}
              {praca.tickets.length === 0 ? (
                <div className="flex min-h-[180px] items-center justify-center p-6">
                  <p className="text-[clamp(1rem,1.3vw,1.5rem)] text-slate-400">Nenhum ticket chamado</p>
                </div>
              ) : (
                // Duas colunas por praça: preenche a esquerda de cima para
                // baixo e só então começa a direita (grid-auto-flow: column).
                <ol
                  className="grid gap-3 p-4"
                  aria-live="polite"
                  style={{
                    gridTemplateColumns: "repeat(2, minmax(0, 1fr))",
                    gridTemplateRows: `repeat(${Math.ceil(praca.tickets.length / 2)}, minmax(0, auto))`,
                    gridAutoFlow: "column",
                  }}
                >
                  {praca.tickets.map((ticket, idx) => (
                    <li
                      key={ticket.ticket_praca_id}
                      className="group/ticket relative overflow-hidden rounded-xl border border-slate-100 bg-slate-50/50 p-3 transition-all hover:bg-slate-50"
                      style={{
                        borderLeftColor: praca.cor || "#4a90d9",
                        borderLeftWidth: "5px",
                        animationDelay: `${idx * 50}ms`,
                      }}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span
                          className={`font-mono font-bold leading-none tracking-wider text-slate-900 ${
                            praca.tickets.length > 8
                              ? "text-[clamp(1.25rem,2vw,2rem)]"
                              : praca.tickets.length > 4
                                ? "text-[clamp(1.5rem,2.4vw,2.5rem)]"
                                : "text-[clamp(1.75rem,3vw,3.25rem)]"
                          }`}
                        >
                          {ticket.numero_senha}
                        </span>
                        <span className="flex shrink-0 items-center gap-1.5 rounded-full bg-emerald-100 px-3 py-1 text-[clamp(0.7rem,0.9vw,1rem)] font-bold text-emerald-700">
                          <span className="h-2 w-2 animate-pulse rounded-full bg-emerald-500" />
                          CHAMADO
                        </span>
                      </div>
                      <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[clamp(0.7rem,0.85vw,0.95rem)] text-slate-500">
                        <span className="flex items-center gap-1.5">
                          <Clock className="h-4 w-4" />
                          {formatTimeInOperationTimezone(ticket.chamado_em)}
                        </span>
                        {ticket.rechamado_em && (
                          <span className="flex items-center gap-1.5 font-medium text-amber-600">
                            <span className="h-2 w-2 rounded-full bg-amber-500" />
                            Rechamado {formatTimeInOperationTimezone(ticket.rechamado_em)}
                          </span>
                        )}
                      </div>
                    </li>
                  ))}
                </ol>
              )}
            </article>
          ))}
        </section>
      )}

      {/* Footer */}
      <footer className="mt-8 flex items-center justify-center gap-2 text-[clamp(0.9rem,1.1vw,1.25rem)] text-slate-400">
        <span className="h-1.5 w-1.5 rounded-full bg-slate-300" />
        Chamada de Praças · Atualização em tempo real
        <span className="h-1.5 w-1.5 rounded-full bg-slate-300" />
      </footer>
    </main>
  );
}
