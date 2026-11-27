"use client"

import { useActionState, type CSSProperties } from "react"
import { AlertCircle, Loader2, Lock, Mail, Building2 } from "lucide-react"
import { login, type LoginActionResult } from "@/lib/auth/actions"

const inputStyle: CSSProperties = {
  display: "block",
  boxSizing: "border-box",
  width: "100%",
  height: 48,
  padding: "0 14px 0 44px",
  border: "1px solid var(--color-border)",
  borderRadius: 12,
  background: "var(--color-surface)",
  color: "var(--color-text-primary)",
  font: "inherit",
  fontSize: 15,
  lineHeight: 1.5,
  transition: "border-color 150ms ease, box-shadow 150ms ease",
}

const labelStyle: CSSProperties = {
  display: "block",
  marginBottom: 8,
  color: "var(--color-text-primary)",
  fontSize: 14,
  fontWeight: 600,
  lineHeight: 1.5,
}

const iconStyle: CSSProperties = {
  position: "absolute",
  left: 14,
  top: "50%",
  transform: "translateY(-50%)",
  color: "var(--color-text-secondary)",
  pointerEvents: "none",
}

const initialState: LoginActionResult = { success: false }

export function LoginForm() {
  const [state, formAction, pending] = useActionState(login, initialState)

  return (
    <div
      style={{
        boxSizing: "border-box",
        width: "100%",
        padding: "clamp(24px, 3vw, 36px)",
        borderRadius: 20,
        background: "var(--color-surface)",
        boxShadow: "var(--shadow-md)",
        color: "var(--color-text-primary)",
        fontFamily: "var(--font-ui)",
      }}
    >
      <div style={{ marginBottom: 28 }}>
        <h2
          style={{
            margin: 0,
            color: "var(--color-text-primary)",
            fontFamily: "var(--font-heading)",
            fontSize: 28,
            fontWeight: 600,
            lineHeight: 1.25,
            letterSpacing: "-0.025em",
          }}
        >
          Entrar
        </h2>
        <p
          style={{
            margin: "10px 0 0",
            color: "var(--color-text-secondary)",
            fontSize: 14,
            lineHeight: 1.6,
          }}
        >
          Acesse sua conta para continuar.
        </p>
      </div>

      <form action={formAction} aria-busy={pending} style={{ display: "grid", gap: 22 }}>
        <div>
          <label htmlFor="login-email" style={labelStyle}>E-mail</label>
          <div style={{ position: "relative" }}>
            <Mail size={19} aria-hidden="true" style={iconStyle} />
            <input
              id="login-email"
              name="email"
              type="email"
              autoComplete="email"
              autoCapitalize="none"
              spellCheck={false}
              required
              disabled={pending}
              style={inputStyle}
            />
          </div>
        </div>

        <div>
          <label htmlFor="login-password" style={labelStyle}>Senha</label>
          <div style={{ position: "relative" }}>
            <Lock size={19} aria-hidden="true" style={iconStyle} />
            <input
              id="login-password"
              name="senha"
              type="password"
              autoComplete="current-password"
              required
              disabled={pending}
              style={inputStyle}
            />
          </div>
        </div>

        {state.needsEmpresaCodigo && (
          <div>
            <label htmlFor="login-empresa-codigo" style={labelStyle}>Código da Empresa</label>
            <div style={{ position: "relative" }}>
              <Building2 size={19} aria-hidden="true" style={iconStyle} />
              <input
                id="login-empresa-codigo"
                name="empresa_codigo"
                type="text"
                autoComplete="off"
                autoCapitalize="none"
                spellCheck={false}
                required
                disabled={pending}
                style={inputStyle}
                placeholder="Ex: minha-empresa"
              />
            </div>
            <p style={{ marginTop: 6, fontSize: 12, color: "var(--color-text-secondary)" }}>
              Este e-mail está cadastrado em múltiplas empresas. Informe o código da sua empresa.
            </p>
          </div>
        )}

        {state.error && (
          <div
            role="alert"
            style={{
              display: "flex",
              alignItems: "center",
              gap: 8,
              padding: "10px 14px",
              borderRadius: 10,
              background: "var(--color-error-bg)",
              color: "var(--color-error-text)",
              fontSize: 14,
            }}
          >
            <AlertCircle size={16} aria-hidden="true" />
            {state.error}
          </div>
        )}

        <button
          type="submit"
          disabled={pending}
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            gap: 8,
            width: "100%",
            height: 48,
            border: "none",
            borderRadius: 12,
            background: "var(--color-btn-primary)",
            color: "var(--color-btn-primary-text)",
            fontFamily: "var(--font-heading)",
            fontSize: 15,
            fontWeight: 600,
            cursor: pending ? "not-allowed" : "pointer",
            opacity: pending ? 0.7 : 1,
            transition: "background-color 150ms ease, transform 150ms ease",
          }}
        >
          {pending && <Loader2 size={18} className="animate-spin" aria-hidden="true" />}
          {pending ? "Entrando…" : "Entrar"}
        </button>

        <p style={{ textAlign: "center", fontSize: 13, color: "var(--color-text-secondary)" }}>
          <a href="#" style={{ color: "var(--color-text-primary)", textDecoration: "underline", textUnderlineOffset: 4 }}>
            Esqueceu sua senha?
          </a>
        </p>
      </form>
    </div>
  )
}
