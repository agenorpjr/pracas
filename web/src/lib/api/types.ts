export interface LojaResponse {
  id: string;
  empresa_id: string;
  nome: string;
  codigo: string;
  ativo: boolean;
  criado_em: string;
  atualizado_em: string;
}

export interface PaginationParams {
  limit?: number;
  offset?: number;
}

export type ListLojasParams = PaginationParams;
export type ListPracasParams = PaginationParams;

export interface PracaResponse {
  id: string;
  loja_id: string;
  nome: string;
  descricao?: string;
  cor?: string;
  ordem_exibicao: number;
  ativa: boolean;
  criado_em: string;
  atualizado_em: string;
}

export interface TicketPracaResponse {
  id: string;
  praca_id: string;
  praca_nome: string;
  status: "PENDENTE" | "PRONTO" | "CHAMADO" | "RETIRADO";
  pronto_em?: string;
  chamado_em?: string;
  rechamado_em?: string;
  retirado_em?: string;
  criado_em: string;
  atualizado_em: string;
}

export interface TicketResponse {
  id: string;
  loja_id: string;
  numero_senha: string;
  data_referencia: string;
  status: "ABERTO" | "FINALIZADO" | "CANCELADO";
  pracas: TicketPracaResponse[];
  criado_em: string;
  atualizado_em: string;
  finalizado_em?: string;
}

export interface ListTicketsResponse {
  tickets: TicketResponse[];
  total: number;
  limit: number;
  offset: number;
}

export interface TicketPracaLookupResponse {
  ticket_id: string;
  loja_id: string;
  ticket_praca_id: string;
  praca_id: string;
  praca_nome: string;
  numero_senha: string;
  ticket_status: "ABERTO";
  status: "PENDENTE" | "PRONTO" | "CHAMADO" | "RETIRADO";
  pronto_em?: string;
  chamado_em?: string;
  rechamado_em?: string;
  retirado_em?: string;
}

export interface PracaOperacaoContext {
  loja: { id: string; nome: string; codigo: string };
  praca: { id: string; nome: string; cor: string; ordem_exibicao: number };
}

export interface PracaOperacionalDisponivel {
  loja: { id: string; nome: string; codigo: string };
  praca: { id: string; nome: string; cor: string; ordem_exibicao: number };
}

export interface TicketHistoryItem {
  ticket_id: string;
  ticket_praca_id: string;
  praca_id: string;
  status: "CHAMADO" | "RETIRADO";
  numero_senha: string;
  data_referencia: string;
  ticket_status: "ABERTO" | "FINALIZADO" | "CANCELADO";
  pronto_em?: string;
  chamado_em?: string;
  rechamado_em?: string;
  retirado_em?: string;
}

export interface UsuarioResponse {
  id: string;
  empresa_id: string;
  loja_id?: string;
  nome: string;
  email: string;
  ativo: boolean;
  criado_em: string;
  atualizado_em: string;
  papeis?: string[];
  permissoes?: string[];
  praca_ids?: string[];
}

export interface CreateOperadorResponse {
  usuario: UsuarioResponse;
  loja_id: string;
  praca_ids: string[];
}

export function isPracaOperacionalDisponivelArray(value: unknown): value is PracaOperacionalDisponivel[] {
  if (!Array.isArray(value)) return false;
  return value.every((item) => {
    if (typeof item !== "object" || item === null) return false;
    const entry = item as Record<string, unknown>;
    if (typeof entry.loja !== "object" || entry.loja === null || typeof entry.praca !== "object" || entry.praca === null) return false;
    const loja = entry.loja as Record<string, unknown>;
    const praca = entry.praca as Record<string, unknown>;
    return isUuid(String(loja.id ?? "")) && typeof loja.nome === "string" && typeof loja.codigo === "string" &&
      isUuid(String(praca.id ?? "")) && typeof praca.nome === "string" && typeof praca.cor === "string" &&
      Number.isInteger(praca.ordem_exibicao);
  });
}

export function isUsuarioResponse(value: unknown): value is UsuarioResponse {
  if (typeof value !== "object" || value === null) return false;
  const usuario = value as Record<string, unknown>;
  return isUuid(String(usuario.id ?? "")) && isUuid(String(usuario.empresa_id ?? "")) &&
    (usuario.loja_id === undefined || isUuid(String(usuario.loja_id))) && typeof usuario.nome === "string" &&
    typeof usuario.email === "string" && typeof usuario.ativo === "boolean" &&
    typeof usuario.criado_em === "string" && typeof usuario.atualizado_em === "string" &&
    (usuario.papeis === undefined || (Array.isArray(usuario.papeis) && usuario.papeis.every((role) => typeof role === "string"))) &&
    (usuario.permissoes === undefined || (Array.isArray(usuario.permissoes) && usuario.permissoes.every((permission) => typeof permission === "string"))) &&
    (usuario.praca_ids === undefined || (Array.isArray(usuario.praca_ids) && usuario.praca_ids.every((id) => typeof id === "string" && isUuid(id))));
}

export function isUsuarioResponseArray(value: unknown): value is UsuarioResponse[] {
  return Array.isArray(value) && value.every(isUsuarioResponse);
}

export function isCreateOperadorResponse(value: unknown): value is CreateOperadorResponse {
  if (typeof value !== "object" || value === null) return false;
  const response = value as Record<string, unknown>;
  return isUsuarioResponse(response.usuario) && isUuid(String(response.loja_id ?? "")) &&
    Array.isArray(response.praca_ids) && response.praca_ids.every((id) => typeof id === "string" && isUuid(id));
}

export function isPracaOperacaoContext(value: unknown): value is PracaOperacaoContext {
  if (typeof value !== "object" || value === null) return false;
  const context = value as Record<string, unknown>;
  if (typeof context.loja !== "object" || context.loja === null || typeof context.praca !== "object" || context.praca === null) return false;
  const loja = context.loja as Record<string, unknown>;
  const praca = context.praca as Record<string, unknown>;
  return isUuid(String(loja.id ?? "")) && typeof loja.nome === "string" && typeof loja.codigo === "string" &&
    isUuid(String(praca.id ?? "")) && typeof praca.nome === "string" && typeof praca.cor === "string" &&
    Number.isInteger(praca.ordem_exibicao);
}

export function isTicketHistoryItemArray(value: unknown): value is TicketHistoryItem[] {
  if (!Array.isArray(value)) return false;
  return value.every((item) => {
    if (typeof item !== "object" || item === null) return false;
    const entry = item as Record<string, unknown>;
    return isUuid(String(entry.ticket_id ?? "")) &&
      isUuid(String(entry.ticket_praca_id ?? "")) &&
      isUuid(String(entry.praca_id ?? "")) &&
      typeof entry.status === "string" &&
      typeof entry.numero_senha === "string" &&
      typeof entry.data_referencia === "string" &&
      typeof entry.ticket_status === "string" &&
      (entry.pronto_em === undefined || typeof entry.pronto_em === "string") &&
      (entry.chamado_em === undefined || typeof entry.chamado_em === "string") &&
      (entry.rechamado_em === undefined || typeof entry.rechamado_em === "string") &&
      (entry.retirado_em === undefined || typeof entry.retirado_em === "string");
  });
}

export type TicketPracaAction = "pronto" | "rechamar" | "retirar";

export type ApiReadErrorCode =
  | "unauthorized"
  | "forbidden"
  | "not_found"
  | "bad_request"
  | "unavailable"
  | "invalid_response"
  | "server_error"
  | "timeout"
  | "conflict";

export interface ApiReadError {
  ok: false;
  error: ApiReadErrorCode;
  message: string;
  status?: number;
}

export type ApiReadResult<T> = { ok: true; data: T } | ApiReadError;

export interface ListLojasSuccess {
  ok: true;
  data: LojaResponse[];
}

export interface ListLojasError {
  ok: false;
  error: "unauthorized" | "forbidden" | "unavailable" | "invalid_response" | "server_error" | "timeout";
  message: string;
  status?: number;
}

export type ListLojasResult = ListLojasSuccess | ListLojasError;

export function isLojaResponseArray(value: unknown): value is LojaResponse[] {
  if (!Array.isArray(value)) return false;
  return value.every(isLojaResponse);
}

export function isLojaResponse(value: unknown): value is LojaResponse {
  return (
    typeof value === "object" &&
    value !== null &&
    typeof (value as Record<string, unknown>).id === "string" &&
    typeof (value as Record<string, unknown>).empresa_id === "string" &&
    typeof (value as Record<string, unknown>).nome === "string" &&
    typeof (value as Record<string, unknown>).codigo === "string" &&
    typeof (value as Record<string, unknown>).ativo === "boolean" &&
    typeof (value as Record<string, unknown>).criado_em === "string" &&
    typeof (value as Record<string, unknown>).atualizado_em === "string"
  );
}

export function isPracaResponseArray(value: unknown): value is PracaResponse[] {
  if (!Array.isArray(value)) return false;
  return value.every((item) => {
    if (typeof item !== "object" || item === null) return false;
    const praca = item as Record<string, unknown>;
    return (
      typeof praca.id === "string" &&
      typeof praca.loja_id === "string" &&
      typeof praca.nome === "string" &&
      (praca.descricao === undefined || typeof praca.descricao === "string") &&
      (praca.cor === undefined || typeof praca.cor === "string") &&
      typeof praca.ordem_exibicao === "number" &&
      Number.isInteger(praca.ordem_exibicao) &&
      typeof praca.ativa === "boolean" &&
      typeof praca.criado_em === "string" &&
      typeof praca.atualizado_em === "string"
    );
  });
}

export function isUuid(value: string): boolean {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value);
}

const ticketStatuses = new Set(["ABERTO", "FINALIZADO", "CANCELADO"]);
const ticketPracaStatuses = new Set(["PENDENTE", "PRONTO", "CHAMADO", "RETIRADO"]);

export function isTicketResponse(value: unknown): value is TicketResponse {
  if (typeof value !== "object" || value === null) return false;
  const ticket = value as Record<string, unknown>;
  return isUuid(String(ticket.id ?? "")) && isUuid(String(ticket.loja_id ?? "")) &&
    typeof ticket.numero_senha === "string" && typeof ticket.data_referencia === "string" &&
    typeof ticket.status === "string" && ticketStatuses.has(ticket.status) &&
    Array.isArray(ticket.pracas) && ticket.pracas.every(isTicketPracaResponse) &&
    typeof ticket.criado_em === "string" && typeof ticket.atualizado_em === "string" &&
    (ticket.finalizado_em === undefined || typeof ticket.finalizado_em === "string");
}

function isTicketPracaResponse(value: unknown): value is TicketPracaResponse {
  if (typeof value !== "object" || value === null) return false;
  const praca = value as Record<string, unknown>;
  return isUuid(String(praca.id ?? "")) && isUuid(String(praca.praca_id ?? "")) &&
    typeof praca.praca_nome === "string" && typeof praca.status === "string" &&
    ticketPracaStatuses.has(praca.status) && typeof praca.criado_em === "string" &&
    typeof praca.atualizado_em === "string" &&
    ["pronto_em", "chamado_em", "rechamado_em", "retirado_em"].every(
      (field) => praca[field] === undefined || typeof praca[field] === "string",
    );
}

export function isTicketPracaLookupResponse(value: unknown): value is TicketPracaLookupResponse {
  if (typeof value !== "object" || value === null) return false;
  const lookup = value as Record<string, unknown>;
  return isUuid(String(lookup.ticket_id ?? "")) && isUuid(String(lookup.loja_id ?? "")) &&
    isUuid(String(lookup.ticket_praca_id ?? "")) && isUuid(String(lookup.praca_id ?? "")) &&
    typeof lookup.praca_nome === "string" && typeof lookup.numero_senha === "string" &&
    lookup.ticket_status === "ABERTO" && typeof lookup.status === "string" &&
    ticketPracaStatuses.has(lookup.status) &&
    ["pronto_em", "chamado_em", "rechamado_em", "retirado_em"].every(
      (field) => lookup[field] === undefined || typeof lookup[field] === "string",
    );
}

export function isListTicketsResponse(value: unknown): value is ListTicketsResponse {
  if (typeof value !== "object" || value === null) return false;
  const list = value as Record<string, unknown>;
  return Array.isArray(list.tickets) && list.tickets.every(isTicketResponse) &&
    Number.isInteger(list.total) && Number(list.total) >= 0 &&
    Number.isInteger(list.limit) && Number(list.limit) > 0 &&
    Number.isInteger(list.offset) && Number(list.offset) >= 0;
}

export function validatePaginationParams(params?: PaginationParams): { limit: number; offset: number } {
  const DEFAULT_LIMIT = 50;
  const MAX_LIMIT = 100;

  let limit = DEFAULT_LIMIT;
  if (params?.limit !== undefined) {
    const parsed = Number.parseInt(String(params.limit), 10);
    if (Number.isInteger(parsed) && parsed > 0 && parsed <= MAX_LIMIT) {
      limit = parsed;
    }
  }

  let offset = 0;
  if (params?.offset !== undefined) {
    const parsed = Number.parseInt(String(params.offset), 10);
    if (Number.isInteger(parsed) && parsed >= 0) {
      offset = parsed;
    }
  }

  return { limit, offset };
}

export type ListTicketsParams = PaginationParams;
