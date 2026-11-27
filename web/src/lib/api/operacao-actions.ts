"use server";

import { callTicketForPraca, operateTicketPraca } from "./operacao";
import type { ApiReadResult, TicketPracaAction, TicketPracaLookupResponse, TicketResponse } from "./types";

export async function callTicketForPracaAction(
  lojaId: string,
  pracaId: string,
  numeroSenha: string,
): Promise<ApiReadResult<TicketPracaLookupResponse>> {
  return callTicketForPraca(lojaId, pracaId, numeroSenha);
}

export async function operateTicketPracaAction(
  ticketId: string,
  pracaId: string,
  action: TicketPracaAction,
): Promise<ApiReadResult<TicketResponse>> {
  return operateTicketPraca(ticketId, pracaId, action);
}
