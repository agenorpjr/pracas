export interface LoginRequest {
  email: string
  senha: string
}

export interface UsuarioResponse {
  id: string
  empresa_id: string
  loja_id: string | null
  nome: string
  email: string
  ativo: boolean
  criado_em: string
  atualizado_em: string
  papeis: string[]
  permissoes: string[]
}

export interface LoginResponse {
  token: string
  usuario: UsuarioResponse
}

export interface MeResponse {
  id: string
  empresa_id: string
  loja_id: string | null
  papeis: string[]
  permissoes: string[]
  nome?: string
  email?: string
}

export interface AuthError {
  message: string
  code?: string
}