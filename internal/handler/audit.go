package handler

import (
	"context"
	"net"
	"net/http"
	"strings"

	"chamada-pracas/internal/audit"
	"chamada-pracas/internal/auth"

	"github.com/google/uuid"
)

// recordAudit grava um evento de auditoria best-effort (5.18). É no-op quando
// o handler foi construído sem pool (testes unitários).
func (h *Handler) recordAudit(
	ctx context.Context,
	empresaID uuid.UUID,
	usuarioID *uuid.UUID,
	ip, acao, recurso string,
	recursoID *uuid.UUID,
	detalhes map[string]any,
) {
	if h.auditRecorder == nil {
		return
	}
	h.auditRecorder.Record(ctx, audit.Entry{
		EmpresaID: empresaID,
		UsuarioID: usuarioID,
		Acao:      acao,
		Recurso:   recurso,
		RecursoID: recursoID,
		Detalhes:  detalhes,
		IP:        ip,
	})
}

// recordAuditFromRequest extrai ator (claims) e IP da requisição autenticada.
func (h *Handler) recordAuditFromRequest(
	r *http.Request,
	acao, recurso string,
	recursoID *uuid.UUID,
	detalhes map[string]any,
) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		return
	}
	usuarioID := claims.UsuarioID
	h.recordAudit(r.Context(), claims.EmpresaID, &usuarioID, clientIP(r), acao, recurso, recursoID, detalhes)
}

// clientIP resolve o IP do cliente respeitando o proxy reverso.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
			return first
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
