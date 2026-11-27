import "server-only";

import { readAuthenticatedJson, writeAuthenticatedJson } from "./lojas";
import {
  ApiReadResult,
  isPracaOperacaoContext,
  isPracaOperacionalDisponivelArray,
  isTicketPracaLookupResponse,
  isTicketResponse,
  isUuid,
  TicketPracaLookupResponse,
  TicketPracaAction,
  PracaOperacaoContext,
  PracaOperacionalDisponivel,
  TicketResponse,
} from "./types";

export async function listMinhasPracasOperacionais(): Promise<ApiReadResult<PracaOperacionalDisponivel[]>> {
  return readAuthenticatedJson(
    "/api/v1/me/pracas-operacionais",
    "praças operacionais",
    isPracaOperacionalDisponivelArray,
  );
}

export async function getPracaOperacaoContext(
  lojaId: string,
  pracaId: string,
): Promise<ApiReadResult<PracaOperacaoContext>> {
  if (!isUuid(lojaId) || !isUuid(pracaId)) {
    return { ok: false, error: "bad_request", message: "Identificador da loja ou praça inválido", status: 400 };
  }
  return readAuthenticatedJson(
    `/api/v1/lojas/${encodeURIComponent(lojaId)}/pracas/${encodeURIComponent(pracaId)}/operacao`,
    "contexto operacional da praça",
    (value): value is PracaOperacaoContext =>
      isPracaOperacaoContext(value) && value.loja.id === lojaId && value.praca.id === pracaId,
  );
}

export async function callTicketForPraca(
  lojaId: string,
  pracaId: string,
  numeroSenha: string,
): Promise<ApiReadResult<TicketPracaLookupResponse>> {
  if (!isUuid(lojaId) || !isUuid(pracaId)) {
    return { ok: false, error: "bad_request", message: "Identificador da loja ou praça inválido", status: 400 };
  }
  const numero = numeroSenha.trim();
  if (!numero || numero.length > 64) {
    return { ok: false, error: "bad_request", message: "Informe um número de comanda válido", status: 400 };
  }
  return writeAuthenticatedJson(
    `/api/v1/lojas/${encodeURIComponent(lojaId)}/pracas/${encodeURIComponent(pracaId)}/tickets/${encodeURIComponent(numero)}/chamar`,
    "comanda desta praça",
    (value): value is TicketPracaLookupResponse =>
      isTicketPracaLookupResponse(value) && value.loja_id === lojaId && value.praca_id === pracaId && value.numero_senha === numero,
  );
}

export async function operateTicketPraca(
  ticketId: string,
  pracaId: string,
  action: TicketPracaAction,
): Promise<ApiReadResult<TicketResponse>> {
  if (!isUuid(ticketId) || !isUuid(pracaId)) {
    return { ok: false, error: "bad_request", message: "Identificador do ticket ou praça inválido", status: 400 };
  }
  return writeAuthenticatedJson(
    `/api/v1/tickets/${encodeURIComponent(ticketId)}/pracas/${encodeURIComponent(pracaId)}/${action}`,
    "ticket",
    (value): value is TicketResponse =>
      isTicketResponse(value) && value.id === ticketId && value.pracas.some((praca) => praca.praca_id === pracaId),
  );
}
