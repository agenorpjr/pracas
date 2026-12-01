"use server";

import { createOperador, createPainelViewer, listLojasGerenciaveis, listPracasGerenciaveis, listUsuarios, setUsuarioAtivo, updateUsuario } from "./usuarios";
import type { ApiReadResult, CreateOperadorResponse, LojaResponse, PracaResponse, UsuarioResponse } from "./types";

export async function listLojasGerenciaveisAction(): Promise<ApiReadResult<LojaResponse[]>> {
  return listLojasGerenciaveis();
}

export async function listPracasGerenciaveisAction(lojaId: string): Promise<ApiReadResult<PracaResponse[]>> {
  return listPracasGerenciaveis(lojaId);
}

export async function listUsuariosAction(): Promise<ApiReadResult<UsuarioResponse[]>> {
  return listUsuarios();
}

export async function createOperadorAction(input: {
  lojaId: string;
  pracaIds: string[];
  nome: string;
  email: string;
  senha: string;
}): Promise<ApiReadResult<CreateOperadorResponse>> {
  return createOperador(input);
}

export async function createPainelViewerAction(input: {
  lojaId: string;
  nome: string;
  email: string;
  senha: string;
}): Promise<ApiReadResult<UsuarioResponse>> {
  return createPainelViewer(input);
}

export async function updateUsuarioAction(
	usuarioId: string,
	input: { nome: string; email: string; senha?: string; papel?: string; lojaId?: string; pracaIds?: string[] },
	senhaMinima = 6,
): Promise<ApiReadResult<UsuarioResponse>> {
	return updateUsuario(usuarioId, input, senhaMinima);
}

export async function setUsuarioAtivoAction(usuarioId: string, ativo: boolean): Promise<ApiReadResult<UsuarioResponse>> {
	return setUsuarioAtivo(usuarioId, ativo);
}
