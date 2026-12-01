package handler

import (
	"fmt"

	"chamada-pracas/internal/querier"
)

// Política de senha (decisão de produto 2026-12-01):
//
//   - Usuários de tenant (ADMIN, OPERADOR e PAINEL) podem usar uma senha curta
//     de 6 a 72 bytes — na prática um PIN de 6 dígitos para operar no salão.
//     O espaço reduzido é compensado pelo lockout progressivo do login
//     (5 falhas = 5 min, 10 = 15 min, 15+ = 30 min) e pelo rate limit por IP.
//   - O super-admin de plataforma (cross-tenant) mantém o mínimo forte de 12
//     bytes, pois gerencia empresas e administradores de todos os tenants.
const (
	minTenantPasswordLen   = 6
	minPlatformPasswordLen = 12
	maxPasswordLen         = 72
)

// validateTenantPassword valida a senha de um usuário de tenant.
func validateTenantPassword(senha string) error {
	if len(senha) < minTenantPasswordLen || len(senha) > maxPasswordLen {
		return fmt.Errorf("senha deve ter de %d a %d bytes", minTenantPasswordLen, maxPasswordLen)
	}
	return nil
}

// validatePlatformPassword valida a senha do super-admin de plataforma.
func validatePlatformPassword(senha string) error {
	if len(senha) < minPlatformPasswordLen || len(senha) > maxPasswordLen {
		return fmt.Errorf("senha deve ter de %d a %d bytes", minPlatformPasswordLen, maxPasswordLen)
	}
	return nil
}

// validatePasswordForUser aplica a política conforme o alvo da alteração.
func validatePasswordForUser(usuario querier.Usuario, senha string) error {
	if usuario.IsPlatformAdmin {
		return validatePlatformPassword(senha)
	}
	return validateTenantPassword(senha)
}
