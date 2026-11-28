package handler

import (
	"github.com/google/uuid"
)

type UsuarioResponse struct {
	ID              uuid.UUID   `json:"id"`
	EmpresaID       uuid.UUID   `json:"empresa_id"`
	LojaID          *uuid.UUID  `json:"loja_id,omitempty"`
	Nome            string      `json:"nome"`
	Email           string      `json:"email"`
	Ativo           bool        `json:"ativo"`
	IsPlatformAdmin bool        `json:"is_platform_admin"`
	CriadoEm        string      `json:"criado_em"`
	AtualizadoEm    string      `json:"atualizado_em"`
	Papeis          []string    `json:"papeis,omitempty"`
	Permissoes      []string    `json:"permissoes,omitempty"`
	PracaIDs        []uuid.UUID `json:"praca_ids,omitempty"`
}

type MeResponse struct {
	ID              uuid.UUID  `json:"id"`
	EmpresaID       uuid.UUID  `json:"empresa_id"`
	LojaID          *uuid.UUID `json:"loja_id,omitempty"`
	Nome            string     `json:"nome"`
	Email           string     `json:"email"`
	Papeis          []string   `json:"papeis"`
	Permissoes      []string   `json:"permissoes"`
	IsPlatformAdmin bool       `json:"is_platform_admin"`
}

type EmpresaResponse struct {
	ID           uuid.UUID `json:"id"`
	Nome         string    `json:"nome"`
	Cnpj         string    `json:"cnpj"`
	Ativo        bool      `json:"ativo"`
	CriadoEm     string    `json:"criado_em"`
	AtualizadoEm string    `json:"atualizado_em"`
}

// EmpresaComAdminResponse é retornado ao criar uma empresa junto do seu
// primeiro administrador (fluxo do super-admin de plataforma).
type EmpresaComAdminResponse struct {
	Empresa EmpresaResponse `json:"empresa"`
	Admin   UsuarioResponse `json:"admin"`
}

type LojaResponse struct {
	ID           uuid.UUID `json:"id"`
	EmpresaID    uuid.UUID `json:"empresa_id"`
	Nome         string    `json:"nome"`
	Codigo       string    `json:"codigo"`
	Ativo        bool      `json:"ativo"`
	CriadoEm     string    `json:"criado_em"`
	AtualizadoEm string    `json:"atualizado_em"`
}
