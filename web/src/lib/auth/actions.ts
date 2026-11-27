"use server"

import { loginAction, logoutAction, getMeAction } from "./server"
import { redirect } from "next/navigation"

export type LoginActionResult = { success: boolean; error?: string }

// Assinatura compatível com useActionState: (prevState, formData) => state.
// Em caso de sucesso, o redirect() do Next encerra a action e navega.
export async function login(
  _prevState: LoginActionResult,
  formData: FormData,
): Promise<LoginActionResult> {
  const email = formData.get("email")
  const senha = formData.get("senha")

  if (typeof email !== "string" || typeof senha !== "string" || !email.trim() || !senha) {
    return { success: false, error: "E-mail e senha são obrigatórios" }
  }

  const result = await loginAction(email.trim(), senha)
  if (!result.success) {
    return { success: false, error: result.error ?? "Erro ao fazer login" }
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
