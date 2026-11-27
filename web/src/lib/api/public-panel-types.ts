import { isUuid } from "./types";

export interface PublicTicket {
  ticket_id: string;
  ticket_praca_id: string;
  numero_senha: string;
  status: "CHAMADO";
  chamado_em?: string;
  rechamado_em?: string;
}

export interface PublicPraca {
  id: string;
  nome: string;
  cor: string;
  ordem_exibicao: number;
  tickets: PublicTicket[];
}

export interface PublicPanelSnapshot {
  seq: number;
  loja: { id: string; nome: string };
  pracas: PublicPraca[];
}

export interface PublicPanelEvent {
  seq: number;
  evento: "PRACA_CHAMADA" | "PRACA_RECHAMADA" | "PRACA_RETIRADA" | "TICKET_FINALIZADO" | "TICKET_CANCELADO";
  loja_id: string;
  ticket_id: string;
  ticket_praca_id: string;
  praca_id: string;
  praca_nome: string;
  numero_senha: string;
  status: string;
  timestamp: string;
  chamado_em?: string;
  rechamado_em?: string;
}

export function isPublicPanelEvent(value: unknown): value is PublicPanelEvent {
  if (typeof value !== "object" || value === null) return false;
  const event = value as Record<string, unknown>;
  return Number.isInteger(event.seq) &&
    ["PRACA_CHAMADA", "PRACA_RECHAMADA", "PRACA_RETIRADA", "TICKET_FINALIZADO", "TICKET_CANCELADO"].includes(String(event.evento)) &&
    isUuid(String(event.loja_id ?? "")) && isUuid(String(event.ticket_id ?? "")) &&
    isUuid(String(event.ticket_praca_id ?? "")) && isUuid(String(event.praca_id ?? "")) &&
    typeof event.numero_senha === "string" && typeof event.status === "string" &&
    typeof event.timestamp === "string";
}

export function isPublicPanelSnapshot(value: unknown): value is PublicPanelSnapshot {
  if (typeof value !== "object" || value === null) return false;
  const snapshot = value as Record<string, unknown>;
  if (!Number.isInteger(snapshot.seq) || typeof snapshot.loja !== "object" || snapshot.loja === null || !Array.isArray(snapshot.pracas)) return false;
  const loja = snapshot.loja as Record<string, unknown>;
  return isUuid(String(loja.id ?? "")) && typeof loja.nome === "string" &&
    snapshot.pracas.every((item) => {
      if (typeof item !== "object" || item === null) return false;
      const praca = item as Record<string, unknown>;
      return isUuid(String(praca.id ?? "")) && typeof praca.nome === "string" &&
        typeof praca.cor === "string" && Number.isInteger(praca.ordem_exibicao) &&
        Array.isArray(praca.tickets) && praca.tickets.every(isPublicTicket);
    });
}

function isPublicTicket(value: unknown): value is PublicTicket {
  if (typeof value !== "object" || value === null) return false;
  const ticket = value as Record<string, unknown>;
  return isUuid(String(ticket.ticket_id ?? "")) && isUuid(String(ticket.ticket_praca_id ?? "")) &&
    typeof ticket.numero_senha === "string" && ticket.status === "CHAMADO" &&
    (ticket.chamado_em === undefined || typeof ticket.chamado_em === "string") &&
    (ticket.rechamado_em === undefined || typeof ticket.rechamado_em === "string");
}
