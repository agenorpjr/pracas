import "server-only";

import { readAuthenticatedJson, writeAuthenticatedJson } from "./lojas";
import {
  ApiReadResult,
  CreateOperadorResponse,
  isCreateOperadorResponse,
  isUsuarioResponseArray,
  isLojaResponseArray,
  isPracaResponseArray,
  isUuid,
  UsuarioResponse,
  isUsuarioResponse,
  LojaResponse,
  PracaResponse,
} from "./types";

export async function listLojasGerenciaveis(): Promise<ApiReadResult<LojaResponse[]>> {
  return readAuthenticatedJson("/api/v1/me/lojas-gerenciaveis", "lojas", isLojaResponseArray);
}

export async function listPracasGerenciaveis(lojaId: string): Promise<ApiReadResult<PracaResponse[]>> {
  if (!isUuid(lojaId)) return { ok: false, error: "bad_request", message: "Identificador da loja inválido", status: 400 };
  return readAuthenticatedJson(
    `/api/v1/lojas/${encodeURIComponent(lojaId)}/pracas-para-operador`,
    "praças",
    (value): value is PracaResponse[] =>
      isPracaResponseArray(value) && value.every((praca) => praca.loja_id === lojaId && praca.ativa),
  );
}

export async function listUsuarios(): Promise<ApiReadResult<UsuarioResponse[]>> {
  return readAuthenticatedJson(
    "/api/v1/usuarios?limit=100&offset=0",
    "usuários",
    isUsuarioResponseArray,
  );
}

export async function createOperador(input: {
  lojaId: string;
  pracaIds: string[];
  nome: string;
  email: string;
  senha: string;
}): Promise<ApiReadResult<CreateOperadorResponse>> {
  if (!input || typeof input.lojaId !== "string" || !isUuid(input.lojaId) || !Array.isArray(input.pracaIds) ||
    input.pracaIds.length === 0 || input.pracaIds.some((id) => typeof id !== "string" || !isUuid(id)) ||
    typeof input.nome !== "string" || typeof input.email !== "string" || typeof input.senha !== "string") {
    return { ok: false, error: "bad_request", message: "Selecione uma loja e pelo menos uma praça", status: 400 };
  }
  if (!input.nome.trim() || !input.email.trim() || !input.senha || new TextEncoder().encode(input.senha).length > 72) {
    return { ok: false, error: "bad_request", message: "Confira nome, email e senha (máximo de 72 bytes)", status: 400 };
  }
  return writeAuthenticatedJson(
    "/api/v1/usuarios/operadores",
    "operador",
    isCreateOperadorResponse,
    {
      loja_id: input.lojaId,
      praca_ids: input.pracaIds,
      nome: input.nome.trim(),
      email: input.email.trim(),
      senha: input.senha,
    },
  );
}

export async function createPainelViewer(input: {
	lojaId: string;
	nome: string;
	email: string;
	senha: string;
}): Promise<ApiReadResult<UsuarioResponse>> {
	if (!input || !isUuid(input.lojaId) || typeof input.nome !== "string" || typeof input.email !== "string" || typeof input.senha !== "string") {
		return { ok: false, error: "bad_request", message: "Informe loja, nome, email e senha", status: 400 };
	}
	if (!input.nome.trim() || !input.email.trim() || new TextEncoder().encode(input.senha).length < 6 || new TextEncoder().encode(input.senha).length > 72) {
		return { ok: false, error: "bad_request", message: "Confira os dados e use senha de 6 a 72 bytes", status: 400 };
	}
	return writeAuthenticatedJson(
		"/api/v1/usuarios/visualizadores",
		"visualizador",
		isUsuarioResponse,
		{ loja_id: input.lojaId, nome: input.nome.trim(), email: input.email.trim(), senha: input.senha },
	);
}

export async function updateUsuario(
	usuarioId: string,
	input: { nome: string; email: string; senha?: string; papel?: string; lojaId?: string; pracaIds?: string[] },
	// Usuários de tenant aceitam PIN de 6; o perfil do super-admin exige 12.
	senhaMinima = 6,
): Promise<ApiReadResult<UsuarioResponse>> {
	if (!isUuid(usuarioId) || typeof input?.nome !== "string" || typeof input?.email !== "string" ||
		(input.senha !== undefined && typeof input.senha !== "string")) {
		return { ok: false, error: "bad_request", message: "Identificador do usuário inválido", status: 400 };
	}
	const nome = input.nome.trim();
	const email = input.email.trim();
	const senha = input.senha ?? "";
	if (!nome || !email || nome.length > 255 || email.length > 255 ||
		(senha !== "" && (new TextEncoder().encode(senha).length < senhaMinima || new TextEncoder().encode(senha).length > 72))) {
		return { ok: false, error: "bad_request", message: `Confira nome, email e senha (${senhaMinima} a 72 bytes se preenchida)`, status: 400 };
	}
	if (input.papel !== undefined && input.papel !== "OPERADOR" && input.papel !== "PAINEL") {
		return { ok: false, error: "bad_request", message: "Papel inválido", status: 400 };
	}
	if (input.lojaId !== undefined && !isUuid(input.lojaId)) {
		return { ok: false, error: "bad_request", message: "Loja inválida", status: 400 };
	}
	if (input.pracaIds !== undefined && (!Array.isArray(input.pracaIds) || input.pracaIds.some((id) => !isUuid(id)))) {
		return { ok: false, error: "bad_request", message: "Praças inválidas", status: 400 };
	}
	const body: Record<string, unknown> = { nome, email };
	if (senha) body.senha = senha;
	if (input.papel) body.papel = input.papel;
	if (input.lojaId) body.loja_id = input.lojaId;
	if (input.pracaIds) body.praca_ids = input.pracaIds;
	return writeAuthenticatedJson(
		`/api/v1/usuarios/${encodeURIComponent(usuarioId)}`,
		"usuário",
		(value): value is UsuarioResponse => isUsuarioResponse(value) && value.id === usuarioId,
		body,
		"PATCH",
	);
}

export async function setUsuarioAtivo(usuarioId: string, ativo: boolean): Promise<ApiReadResult<UsuarioResponse>> {
	if (!isUuid(usuarioId) || typeof ativo !== "boolean") {
		return { ok: false, error: "bad_request", message: "Identificador ou status do usuário inválido", status: 400 };
	}
	return writeAuthenticatedJson(
		`/api/v1/usuarios/${encodeURIComponent(usuarioId)}`,
		"usuário",
		(value): value is UsuarioResponse => isUsuarioResponse(value) && value.id === usuarioId && value.ativo === ativo,
		{ ativo },
		"PATCH",
	);
}
