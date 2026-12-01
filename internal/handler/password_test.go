package handler

import (
	"strings"
	"testing"

	"chamada-pracas/internal/querier"

	"github.com/stretchr/testify/require"
)

// TestValidateTenantPassword cobre a política curta dos usuários de tenant
// (decisão de produto 2026-12-01): PIN de 6 dígitos é aceito.
func TestValidateTenantPassword(t *testing.T) {
	require.NoError(t, validateTenantPassword("123456"))
	require.NoError(t, validateTenantPassword("SenhaForte123"))
	require.Error(t, validateTenantPassword("12345"))
	require.Error(t, validateTenantPassword(""))
	require.Error(t, validateTenantPassword(strings.Repeat("a", maxPasswordLen+1)))
}

// TestValidatePlatformPassword garante que o super-admin mantém o mínimo forte.
func TestValidatePlatformPassword(t *testing.T) {
	require.NoError(t, validatePlatformPassword("SenhaForte123"))
	require.Error(t, validatePlatformPassword("123456"))
	require.Error(t, validatePlatformPassword(strings.Repeat("a", maxPasswordLen+1)))
}

// TestValidatePasswordForUser aplica a política conforme o alvo da alteração.
func TestValidatePasswordForUser(t *testing.T) {
	tenant := querier.Usuario{IsPlatformAdmin: false}
	platform := querier.Usuario{IsPlatformAdmin: true}

	require.NoError(t, validatePasswordForUser(tenant, "123456"))
	require.Error(t, validatePasswordForUser(platform, "123456"))
	require.NoError(t, validatePasswordForUser(platform, "SenhaForte123"))
}
