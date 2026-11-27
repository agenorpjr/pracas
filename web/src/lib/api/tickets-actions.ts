"use server";

import { cancelTicket, getTicket, listTickets } from "./tickets";
import type { ApiReadResult, ListTicketsParams, ListTicketsResponse, TicketResponse } from "./types";

export async function listTicketsAction(
  lojaId: string,
  params?: ListTicketsParams,
): Promise<ApiReadResult<ListTicketsResponse>> {
  return listTickets(lojaId, params);
}

export async function getTicketAction(ticketId: string): Promise<ApiReadResult<TicketResponse>> {
  return getTicket(ticketId);
}

export async function cancelTicketAction(ticketId: string): Promise<ApiReadResult<TicketResponse>> {
  return cancelTicket(ticketId);
}
