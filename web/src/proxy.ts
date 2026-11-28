import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

const PUBLIC_PATHS = ["/"]
const PROTECTED_PREFIXES = ["/dashboard", "/operacao", "/painel", "/publico", "/plataforma"]
const ACCESS_TOKEN_COOKIE = "access_token"

// Next.js 16 renomeou `middleware` para `proxy`. O arquivo precisa se chamar
// `proxy.ts` e exportar uma função `proxy`; manter `middleware.ts` gera warning
// de deprecação.
export async function proxy(request: NextRequest) {
  const { pathname } = request.nextUrl

  // Allow public paths
  const isPublic = PUBLIC_PATHS.some((path) => pathname === path)
  if (isPublic) {
    return NextResponse.next()
  }

  const isProtected = PROTECTED_PREFIXES.some(
    (prefix) => pathname === prefix || pathname.startsWith(prefix + "/"),
  )
  if (!isProtected) {
    return NextResponse.next()
  }

  // Checagem rápida de presença do cookie. A validade do JWT continua sendo
  // verificada no backend e nas páginas via getMeAction; aqui evitamos apenas
  // renderizar uma página protegida sem sessão nenhuma.
  if (!request.cookies.get(ACCESS_TOKEN_COOKIE)?.value) {
    const loginUrl = request.nextUrl.clone()
    loginUrl.pathname = "/"
    loginUrl.search = ""
    return NextResponse.redirect(loginUrl)
  }

  return NextResponse.next()
}

export const config = {
  matcher: [
    /*
     * Match all request paths except for the ones starting with:
     * - api (API routes)
     * - _next/static (static files)
     * - _next/image (image optimization files)
     * - favicon.ico (favicon file)
     * - public folder
     */
    "/((?!api|_next/static|_next/image|favicon.ico|public/).*)",
  ],
}
