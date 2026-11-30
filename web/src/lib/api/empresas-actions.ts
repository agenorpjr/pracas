"use server";

import {
  createEmpresaComAdmin,
  deleteEmpresa,
  getEmpresaAdmin,
  listEmpresas,
  updateEmpresa,
  updateEmpresaAdmin,
  updateEmpresaAtivo,
  type CreateEmpresaComAdminInput,
  type EmpresaAdminDetail,
  type EmpresaAdminSummary,
  type EmpresaResponse,
  type EmpresaResult,
  type UpdateEmpresaAdminInput,
  type UpdateEmpresaInput,
} from "./empresas";

export async function listEmpresasAction(): Promise<EmpresaResult<EmpresaResponse[]>> {
  return listEmpresas();
}

export async function createEmpresaComAdminAction(
  input: CreateEmpresaComAdminInput,
): Promise<EmpresaResult<{ empresa: EmpresaResponse; admin: EmpresaAdminSummary }>> {
  return createEmpresaComAdmin(input);
}

export async function updateEmpresaAction(id: string, input: UpdateEmpresaInput): Promise<EmpresaResult<EmpresaResponse>> {
  return updateEmpresa(id, input);
}

export async function getEmpresaAdminAction(id: string): Promise<EmpresaResult<EmpresaAdminDetail>> {
  return getEmpresaAdmin(id);
}

export async function updateEmpresaAdminAction(
  id: string,
  input: UpdateEmpresaAdminInput,
): Promise<EmpresaResult<EmpresaAdminDetail>> {
  return updateEmpresaAdmin(id, input);
}

export async function updateEmpresaAtivoAction(id: string, ativo: boolean): Promise<EmpresaResult<EmpresaResponse>> {
  return updateEmpresaAtivo(id, ativo);
}

export async function deleteEmpresaAction(id: string): Promise<EmpresaResult<{ id: string }>> {
  return deleteEmpresa(id);
}
