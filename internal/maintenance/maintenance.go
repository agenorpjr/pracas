// Package maintenance executa tarefas periódicas de limpeza de dados.
//
// Hoje cobre duas necessidades de produção:
//   - remover sessões expiradas/revogadas (a tabela sessoes crescia para sempre);
//   - aplicar retenção em audit_logs (a tabela crescia sem limite).
//
// A rotina é best-effort: falhas são logadas e não derrubam a API.
package maintenance

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

const (
	deleteExpiredSessions = `DELETE FROM sessoes WHERE expira_em < NOW() OR revogada_em IS NOT NULL`
	deleteOldAuditLogs    = `DELETE FROM audit_logs WHERE criado_em < NOW() - make_interval(days => $1)`
)

// Runner agenda e executa as tarefas de manutenção.
type Runner struct {
	pool           *pgxpool.Pool
	interval       time.Duration
	auditRetention time.Duration
}

// New cria um Runner. interval <= 0 desabilita a rotina; auditRetention <= 0
// desabilita apenas a retenção de auditoria.
func New(pool *pgxpool.Pool, interval, auditRetention time.Duration) *Runner {
	return &Runner{
		pool:           pool,
		interval:       interval,
		auditRetention: auditRetention,
	}
}

// Start dispara a rotina em background. O contexto deve ser cancelado no
// shutdown para encerrar o loop.
func (r *Runner) Start(ctx context.Context) {
	if r == nil || r.pool == nil || r.interval <= 0 {
		return
	}
	go r.loop(ctx)
}

func (r *Runner) loop(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	// Executa uma vez no boot para não esperar o primeiro tick.
	r.runOnce(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.runOnce(ctx)
		}
	}
}

func (r *Runner) runOnce(ctx context.Context) {
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if tag, err := r.pool.Exec(runCtx, deleteExpiredSessions); err != nil {
		log.Error().Err(err).Msg("Failed to delete expired sessions")
	} else if tag.RowsAffected() > 0 {
		log.Info().Int64("rows", tag.RowsAffected()).Msg("Expired sessions deleted")
	}

	if r.auditRetention > 0 {
		days := int(r.auditRetention.Hours() / 24)
		if days <= 0 {
			days = 1
		}
		if tag, err := r.pool.Exec(runCtx, deleteOldAuditLogs, days); err != nil {
			log.Error().Err(err).Msg("Failed to delete old audit logs")
		} else if tag.RowsAffected() > 0 {
			log.Info().
				Int64("rows", tag.RowsAffected()).
				Int("retention_days", days).
				Msg("Old audit logs deleted")
		}
	}
}
