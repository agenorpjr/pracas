package handler

import "testing"

// TestIsValidCNPJ cobre o validador de CNPJ usado na criação de empresas.
// Regressão: a checagem de "todos os dígitos iguais" usava backreference
// (\1), não suportado pelo RE2, e estourava em runtime.
func TestIsValidCNPJ(t *testing.T) {
	cases := []struct {
		name string
		cnpj string
		want bool
	}{
		{"cnpj valido formatado", "11.222.333/0001-81", true},
		{"cnpj valido sem formatacao", "11222333000181", true},
		{"todos os digitos iguais", "11.111.111/1111-11", false},
		{"digito verificador errado", "11.222.333/0001-80", false},
		{"curto demais", "123", false},
		{"vazio", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isValidCNPJ(tc.cnpj); got != tc.want {
				t.Fatalf("isValidCNPJ(%q) = %v, want %v", tc.cnpj, got, tc.want)
			}
		})
	}
}
