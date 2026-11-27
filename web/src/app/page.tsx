import type { Metadata } from "next"
import { redirect } from "next/navigation"
import { LoginForm } from "@/components/login/LoginForm"
import { getMeAction } from "@/lib/auth/server"

export const metadata: Metadata = {
  title: "Entrar | Chamada de Praças",
  description: "Acesse sua operação de chamada de praças",
}

export const dynamic = "force-dynamic"

export default async function LoginPage() {
  const meResult = await getMeAction()

  if (meResult.ok) {
    redirect("/dashboard")
  }

  // no_session ou invalid_session: renderiza login normalmente
  // unavailable, server_error, timeout: mostra indisponibilidade com opção de recarregar
  const showUnavailable =
    !meResult.ok &&
    (meResult.reason === "unavailable" ||
      meResult.reason === "server_error" ||
      meResult.reason === "timeout")

  return (
    <main
      style={{
        minHeight: "100svh",
        width: "100%",
        boxSizing: "border-box",
        display: "grid",
        placeItems: "center",
        padding: "clamp(16px, 4vw, 40px)",
        background: "#F7FAFC",
        fontFamily: '"Open Sans", system-ui, sans-serif',
      }}
    >
      <section
        aria-label="Acesso ao Chamada de Praças"
        style={{
          position: "relative",
          isolation: "isolate",
          overflow: "hidden",
          boxSizing: "border-box",
          width: "100%",
          maxWidth: 1080,
          minHeight: 560,
          display: "grid",
          gridTemplateColumns:
            "repeat(auto-fit, minmax(min(100%, 340px), 1fr))",
          alignItems: "center",
          gap: "clamp(32px, 5vw, 64px)",
          padding: "clamp(24px, 4vw, 48px)",
          borderRadius: 28,
          background: "#07121F",
          boxShadow: "0 24px 64px rgba(7, 18, 31, 0.14)",
        }}
      >
        <div
          aria-hidden="true"
          style={{
            position: "absolute",
            inset: 0,
            zIndex: 0,
            pointerEvents: "none",
            overflow: "hidden",
          }}
        >
          <div
            style={{
              position: "absolute",
              width: 680,
              height: 680,
              top: -530,
              left: -130,
              border: "90px solid rgba(255,255,255,0.035)",
              borderRadius: "50%",
              boxSizing: "border-box",
            }}
          />

          <div
            style={{
              position: "absolute",
              width: 580,
              height: 580,
              bottom: -460,
              left: -160,
              borderRadius: "50%",
              background: "rgba(255,255,255,0.035)",
            }}
          />
        </div>

        <header
          style={{
            position: "relative",
            zIndex: 1,
            minWidth: 0,
          }}
        >
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 12,
            }}
          >
            <span
              aria-hidden="true"
              style={{
                display: "grid",
                placeItems: "center",
                width: 46,
                height: 46,
                flexShrink: 0,
                border: "1px solid rgba(255,198,26,0.35)",
                borderRadius: 13,
                color: "#FFC61A",
              }}
            >
              <svg
                width="27"
                height="27"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.6"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="M4 5h16v5a2 2 0 0 0 0 4v5H4v-5a2 2 0 0 0 0-4V5Z" />
                <path d="M9 8v8M14 9h3M14 13h3" />
              </svg>
            </span>

            <div>
              <p
                style={{
                  margin: 0,
                  color: "#FFFFFF",
                  fontFamily: '"Poppins", system-ui, sans-serif',
                  fontSize: "clamp(17px, 2vw, 21px)",
                  fontWeight: 600,
                  lineHeight: 1.35,
                }}
              >
                Chamada de Praças
              </p>

              <p
                style={{
                  margin: "5px 0 0",
                  color: "#AAB4C0",
                  fontSize: 13,
                  lineHeight: 1.5,
                }}
              >
                por IntelliGate
              </p>
            </div>
          </div>

          <div style={{ marginTop: "clamp(36px, 6vw, 72px)" }}>
            <span
              aria-hidden="true"
              style={{
                display: "block",
                width: 36,
                height: 4,
                marginBottom: 22,
                borderRadius: 4,
                background: "#FFC61A",
              }}
            />

            <h1
              style={{
                margin: 0,
                color: "#FFFFFF",
                fontFamily: '"Poppins", system-ui, sans-serif',
                fontSize: "clamp(34px, 4vw, 48px)",
                fontWeight: 600,
                lineHeight: 1.18,
                letterSpacing: "-0.035em",
              }}
            >
              Bem-vindo
              <br />
              de volta.
            </h1>
          </div>
        </header>

        <div
          style={{
            position: "relative",
            zIndex: 1,
            width: "100%",
            maxWidth: 400,
            minWidth: 0,
            justifySelf: "center",
          }}
        >
          {showUnavailable ? (
            <div
              style={{
                marginBottom: 24,
                padding: 16,
                borderRadius: 12,
                background: "#FEF2F2",
                border: "1px solid #FECACA",
                color: "#991B1B",
                fontSize: 14,
                lineHeight: 1.5,
                textAlign: "center",
              }}
              role="alert"
            >
              <p style={{ margin: 0, fontWeight: 600 }}>Serviço indisponível no momento</p>
              <p style={{ margin: "8px 0 0" }}>{meResult.message}</p>
              {/* eslint-disable-next-line @next/next/no-html-link-for-pages -- HTML link reloads the Server Component for retry. */}
              <a
                href="/"
                style={{
                  display: "inline-block",
                  marginTop: 12,
                  padding: "8px 16px",
                  border: "none",
                  borderRadius: 8,
                  background: "#FFC61A",
                  color: "#07121F",
                  fontWeight: 700,
                  cursor: "pointer",
                }}
              >
                Tentar novamente
              </a>
            </div>
          ) : (
            <LoginForm />
          )}
        </div>
      </section>
    </main>
  )
}
