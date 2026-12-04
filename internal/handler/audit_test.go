package handler

import (
	"context"
	"net/http"
	"testing"

	"chamada-pracas/internal/audit"
	"chamada-pracas/internal/auth"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeAuditRecorder struct {
	entries []audit.Entry
}

func (f *fakeAuditRecorder) Record(_ context.Context, e audit.Entry) {
	f.entries = append(f.entries, e)
}

func TestRecordAuditFromRequestUsesClaimsAndForwardedIP(t *testing.T) {
	h := NewHandler(&mockTicketQuerier{}, nil, nil)
	rec := &fakeAuditRecorder{}
	h.SetAuditRecorder(rec)

	usuarioID := uuid.New()
	empresaID := uuid.New()
	claims := &auth.Claims{UsuarioID: usuarioID, EmpresaID: empresaID}

	_, req := makeTicketRequest(t, http.MethodPost, "/api/v1/lojas", nil, "", claims)
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")

	recursoID := uuid.New()
	h.recordAuditFromRequest(req, "loja.criar", "loja", &recursoID, map[string]any{"nome": "Centro"})

	require.Len(t, rec.entries, 1)
	entry := rec.entries[0]
	require.Equal(t, "loja.criar", entry.Acao)
	require.Equal(t, "loja", entry.Recurso)
	require.Equal(t, empresaID, entry.EmpresaID)
	require.NotNil(t, entry.UsuarioID)
	require.Equal(t, usuarioID, *entry.UsuarioID)
	require.NotNil(t, entry.RecursoID)
	require.Equal(t, recursoID, *entry.RecursoID)
	// O último IP do X-Forwarded-For é o anexado pelo nginx confiável; o
	// primeiro pode ser forjado pelo cliente.
	require.Equal(t, "10.0.0.1", entry.IP)
	require.Equal(t, "Centro", entry.Detalhes["nome"])
}

func TestClientIPPrefersXRealIPOverForwardedFor(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set("X-Real-IP", "198.51.100.9")
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")

	require.Equal(t, "198.51.100.9", getClientIP(req))
}

func TestClientIPIgnoresSpoofedFirstForwardedFor(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.9")

	require.Equal(t, "198.51.100.9", getClientIP(req))
}

func TestRecordAuditWithoutRecorderIsNoop(t *testing.T) {
	h := NewHandler(&mockTicketQuerier{}, nil, nil)
	claims := &auth.Claims{UsuarioID: uuid.New(), EmpresaID: uuid.New()}
	_, req := makeTicketRequest(t, http.MethodPost, "/api/v1/lojas", nil, "", claims)

	// Não deve entrar em panic nem gravar nada.
	h.recordAuditFromRequest(req, "loja.criar", "loja", nil, nil)
}

func TestRecordAuditWithoutClaimsIsNoop(t *testing.T) {
	h := NewHandler(&mockTicketQuerier{}, nil, nil)
	rec := &fakeAuditRecorder{}
	h.SetAuditRecorder(rec)

	_, req := makeTicketRequest(t, http.MethodPost, "/api/v1/lojas", nil, "")
	h.recordAuditFromRequest(req, "loja.criar", "loja", nil, nil)

	require.Empty(t, rec.entries)
}
