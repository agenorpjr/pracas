"use server";

import {
  createEmpresaComAdmin,
  listEmpresas,
  updateEmpresaAtivo,
  type CreateEmpresaComAdminInput,
  type EmpresaAdminSummary,
  type EmpresaResponse,
  type EmpresaResult,
} from "./empresas";

export async function listEmpresasAction(): Promise<EmpresaResult<EmpresaResponse[]>> {
  return listEmpresas();
}

export async function createEmpresaComAdminAction(
  input: CreateEmpresaComAdminInput,
): Promise<EmpresaResult<{ empresa: EmpresaResponse; admin: EmpresaAdminSummary }>> {
  return createEmpresaComAdmin(input);
}

export async function updateEmpresaAtivoAction(id: string, ativo: boolean): Promise<EmpresaResult<EmpresaResponse>> {
  return updateEmpresaAtivo(id, ativo);
}
