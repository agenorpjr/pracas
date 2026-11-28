export interface LoginRequest {
  email: string
  senha: string
  empresa_codigo?: string
}

export interface UsuarioResponse {
  id: string
  empresa_id: string
  loja_id: string | null
  nome: string
  email: string
  ativo: boolean
  is_platform_admin: boolean
  criado_em: string
  atualizado_em: string
  papeis: string[]
  permissoes: string[]
}

export interface LoginResponse {
  access_token: string
  refresh_token: string
  usuario: UsuarioResponse
}

export interface RefreshResponse {
  access_token: string
  refresh_token: string
}

export interface MeResponse {
  id: string
  empresa_id: string
  loja_id: string | null
  papeis: string[]
  permissoes: string[]
  nome?: string
  email?: string
  is_platform_admin: boolean
}

export interface AuthError {
  message: string
  code?: string
}