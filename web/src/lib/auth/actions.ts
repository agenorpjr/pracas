"use server"

import { loginAction, logoutAction, getMeAction } from "./server"
import { redirect } from "next/navigation"

export type LoginActionResult = { success: boolean; error?: string; needsEmpresaCodigo?: boolean }

// Assinatura compatível com useActionState: (prevState, formData) => state.
// Em caso de sucesso, o redirect() do Next encerra a action e navega.
export async function login(
  _prevState: LoginActionResult,
  formData: FormData,
): Promise<LoginActionResult> {
  const email = formData.get("email")
  const senha = formData.get("senha")
  const empresaCodigo = formData.get("empresa_codigo")

  if (typeof email !== "string" || typeof senha !== "string" || !email.trim() || !senha) {
    return { success: false, error: "E-mail e senha são obrigatórios" }
  }

  const empresaCodigoStr = typeof empresaCodigo === "string" && empresaCodigo.trim() ? empresaCodigo.trim() : undefined
  const result = await loginAction(email.trim(), senha, empresaCodigoStr)
  if (!result.success) {
    // Se o backend pedir empresa_codigo, retornamos flag especial
    if (result.error?.includes("empresa_codigo") || result.error?.includes("Multiple accounts")) {
      return { success: false, error: result.error, needsEmpresaCodigo: true }
    }
    return { success: false, error: result.error ?? "Erro ao fazer login" }
  }

  // Super-admin de plataforma gerencia empresas (cross-tenant), não lojas/
  // praças: cai direto na área /plataforma.
  if (result.isPlatformAdmin) {
    redirect("/plataforma")
  }

  // Redireciona conforme o perfil: gestores vão ao dashboard; operadores vão
  // direto à operação das suas praças (o dashboard não lista lojas para eles);
  // quem só visualiza o painel cai no painel público da própria loja.
  const permissoes = result.permissoes ?? []
  if (
    permissoes.includes("loja.gerenciar") ||
    permissoes.includes("usuario.gerenciar") ||
    permissoes.includes("praca.gerenciar")
  ) {
    redirect("/dashboard")
  }
  if (permissoes.includes("ticket.operar")) {
    redirect("/operacao")
  }
  if (permissoes.includes("painel.visualizar")) {
    redirect("/painel")
  }
  redirect("/dashboard")
}

export async function logout() {
  await logoutAction()
  redirect("/")
}

export async function getMe() {
  return await getMeAction()
}
