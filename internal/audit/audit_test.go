package audit

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestPostgresRecorderNilPoolIsNoop(t *testing.T) {
	rec := NewPostgresRecorder(nil)
	// Não deve entrar em panic nem disparar goroutine de escrita.
	rec.Record(context.Background(), Entry{
		EmpresaID: uuid.New(),
		Acao:      "login",
		Recurso:   "usuario",
	})
}

func TestNilRecorderIsNoop(t *testing.T) {
	var rec *PostgresRecorder
	rec.Record(context.Background(), Entry{Acao: "login", Recurso: "usuario"})
}
