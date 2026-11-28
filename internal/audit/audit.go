// Package audit grava eventos de auditoria de ações sensíveis (5.18).
//
// A gravação é assíncrona e best-effort: uma falha de auditoria nunca deve
// derrubar a operação de negócio que a originou. O contexto da requisição não
// é reaproveitado (ele é cancelado quando a resposta termina), por isso a
// escrita usa um contexto próprio com timeout.
package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

// Entry descreve um evento de auditoria.
type Entry struct {
	EmpresaID uuid.UUID
	UsuarioID *uuid.UUID
	Acao      string
	Recurso   string
	RecursoID *uuid.UUID
	Detalhes  map[string]any
	IP        string
}

// Recorder é a interface mínima usada pelos handlers.
type Recorder interface {
	Record(ctx context.Context, e Entry)
}

// PostgresRecorder grava os eventos na tabela audit_logs.
type PostgresRecorder struct {
	pool *pgxpool.Pool
}

// NewPostgresRecorder cria um recorder ligado ao pool informado.
func NewPostgresRecorder(pool *pgxpool.Pool) *PostgresRecorder {
	return &PostgresRecorder{pool: pool}
}

const insertAuditLog = `
INSERT INTO audit_logs (empresa_id, usuario_id, acao, recurso, recurso_id, detalhes, ip)
VALUES ($1, $2, $3, $4, $5, $6, $7)`

// Record agenda a gravação do evento. Nunca bloqueia o chamador.
func (r *PostgresRecorder) Record(_ context.Context, e Entry) {
	if r == nil || r.pool == nil {
		return
	}

	detalhes := []byte("{}")
	if len(e.Detalhes) > 0 {
		if encoded, err := json.Marshal(e.Detalhes); err == nil {
			detalhes = encoded
		}
	}

	var empresaID any
	if e.EmpresaID != uuid.Nil {
		empresaID = e.EmpresaID
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, err := r.pool.Exec(ctx, insertAuditLog,
			empresaID, e.UsuarioID, e.Acao, e.Recurso, e.RecursoID, detalhes, e.IP,
		); err != nil {
			log.Error().Err(err).
				Str("acao", e.Acao).
				Str("recurso", e.Recurso).
				Msg("Failed to write audit log")
		}
	}()
}
