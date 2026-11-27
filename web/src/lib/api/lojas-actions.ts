"use server";

import { createLoja, createPraca, deleteLoja, deletePraca, getLojaById, getTicketHistoryByPraca, listLojas, listPracas, updateLoja, updatePraca } from "./lojas";
import {
  ApiReadResult,
  ListLojasParams,
  ListLojasResult,
  ListLojasSuccess,
  ListPracasParams,
  LojaResponse,
  PracaResponse,
  TicketHistoryItem,
} from "./types";

const DEFAULT_LIMIT = 50;

export async function listLojasAction(params?: ListLojasParams): Promise<ListLojasResult> {
  return listLojas(params);
}

export async function getLojaAction(lojaId: string): Promise<ApiReadResult<LojaResponse>> {
  return getLojaById(lojaId);
}

export async function listPracasAction(
  lojaId: string,
  params?: ListPracasParams,
): Promise<ApiReadResult<PracaResponse[]>> {
  return listPracas(lojaId, params);
}

export async function createLojaAction(input: { nome: string; codigo: string }): Promise<ApiReadResult<LojaResponse>> {
  if (!input || typeof input.nome !== "string" || typeof input.codigo !== "string") {
    return { ok: false, error: "bad_request", message: "Informe nome e código da loja", status: 400 };
  }
  return createLoja(input);
}

export async function createPracaAction(
  lojaId: string,
  input: { nome: string; descricao: string; cor: string; ordem_exibicao: number },
): Promise<ApiReadResult<PracaResponse>> {
  if (!input || typeof lojaId !== "string" || typeof input.nome !== "string" ||
    typeof input.descricao !== "string" || typeof input.cor !== "string" ||
    typeof input.ordem_exibicao !== "number") {
    return { ok: false, error: "bad_request", message: "Confira os dados da praça", status: 400 };
  }
  return createPraca(lojaId, input);
}

export async function updateLojaAction(
	lojaId: string,
	input: { nome: string; codigo: string },
): Promise<ApiReadResult<LojaResponse>> {
	if (!input || typeof input.nome !== "string" || typeof input.codigo !== "string") {
		return { ok: false, error: "bad_request", message: "Informe nome e código da loja", status: 400 };
	}
	return updateLoja(lojaId, input);
}

export async function deleteLojaAction(lojaId: string): Promise<ApiReadResult<null>> {
	return deleteLoja(lojaId);
}

export async function updatePracaAction(
	pracaId: string,
	input: { nome: string; descricao: string; cor: string; ordem_exibicao: number },
): Promise<ApiReadResult<PracaResponse>> {
	if (!input || typeof input.nome !== "string" || typeof input.descricao !== "string" ||
		typeof input.cor !== "string" || typeof input.ordem_exibicao !== "number") {
		return { ok: false, error: "bad_request", message: "Confira os dados da praça", status: 400 };
	}
	return updatePraca(pracaId, input);
}

export async function deletePracaAction(pracaId: string): Promise<ApiReadResult<null>> {
  return deletePraca(pracaId);
}

export async function getTicketHistoryByPracaAction(
  lojaId: string,
  pracaId: string,
  startDate: string,
  endDate: string,
): Promise<ApiReadResult<TicketHistoryItem[]>> {
  return getTicketHistoryByPraca(lojaId, pracaId, startDate, endDate);
}

export async function listLojasForPagination(params: ListLojasParams): Promise<{
  data: ListLojasSuccess["data"];
  hasNextPage: boolean;
  error?: { error: string; message: string };
}> {
  const result = await listLojas(params);
  if (result.ok) {
    return { data: result.data, hasNextPage: result.data.length === (params.limit ?? DEFAULT_LIMIT) };
  }
  return { data: [], hasNextPage: false, error: { error: result.error, message: result.message } };
}
