import "server-only";

import { readAuthenticatedJson, writeAuthenticatedJson } from "./lojas";
import {
  ApiReadResult,
  isListTicketsResponse,
  isTicketResponse,
  isUuid,
  ListTicketsParams,
  ListTicketsResponse,
  TicketResponse,
  validatePaginationParams,
} from "./types";

export async function listTickets(
  lojaId: string,
  params?: ListTicketsParams,
): Promise<ApiReadResult<ListTicketsResponse>> {
  if (!isUuid(lojaId)) {
    return { ok: false, error: "bad_request", message: "Identificador da loja inválido", status: 400 };
  }
  const { limit, offset } = validatePaginationParams(params);
  const query = new URLSearchParams({ limit: String(limit), offset: String(offset) });
  return readAuthenticatedJson(
    `/api/v1/lojas/${encodeURIComponent(lojaId)}/tickets?${query.toString()}`,
    "tickets da loja",
    (value): value is ListTicketsResponse =>
      isListTicketsResponse(value) && value.tickets.every((ticket) => ticket.loja_id === lojaId),
  );
}

export async function cancelTicket(ticketId: string): Promise<ApiReadResult<TicketResponse>> {
  if (typeof ticketId !== "string" || !isUuid(ticketId)) {
    return { ok: false, error: "bad_request", message: "Identificador do ticket inválido", status: 400 };
  }
  return writeAuthenticatedJson(
    `/api/v1/tickets/${encodeURIComponent(ticketId)}/cancelar`,
    "ticket",
    (value): value is TicketResponse => isTicketResponse(value) && value.id === ticketId,
  );
}

export async function getTicket(ticketId: string): Promise<ApiReadResult<TicketResponse>> {
  if (!isUuid(ticketId)) {
    return { ok: false, error: "bad_request", message: "Identificador do ticket inválido", status: 400 };
  }
  return readAuthenticatedJson(
    `/api/v1/tickets/${encodeURIComponent(ticketId)}`,
    "ticket",
    (value): value is TicketResponse => isTicketResponse(value) && value.id === ticketId,
  );
}
