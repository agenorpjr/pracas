// Fuso da operação — precisa espelhar APP_TIMEZONE do backend.
// O "dia" dos tickets vira às 00:00 em America/Sao_Paulo, não em UTC; usar
// `new Date().toISOString()` no cliente entre 21:00 e 00:00 devolvia o dia
// seguinte e o histórico aparecia vazio.
export const OPERATION_TIMEZONE = "America/Sao_Paulo"

// Retorna a data de hoje (YYYY-MM-DD) no fuso da operação.
export function todayInOperationTimezone(now: Date = new Date()): string {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: OPERATION_TIMEZONE,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).formatToParts(now)

  const get = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((part) => part.type === type)?.value ?? ""

  return `${get("year")}-${get("month")}-${get("day")}`
}

// Formata uma data YYYY-MM-DD como DD/MM/AAAA sem passar por `new Date()`,
// que interpretaria a string como UTC e poderia exibir o dia anterior.
export function formatDateOnly(value: string): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value)
  if (!match) return value
  return `${match[3]}/${match[2]}/${match[1]}`
}

// Formata um timestamp ISO como HH:MM:SS no fuso da operação. O fuso explícito
// evita divergência entre SSR (container em UTC) e cliente (America/Sao_Paulo),
// que causava hydration mismatch no painel.
export function formatTimeInOperationTimezone(value?: string | null): string {
  if (!value) return ""
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat("pt-BR", {
    timeZone: OPERATION_TIMEZONE,
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  }).format(date)
}
