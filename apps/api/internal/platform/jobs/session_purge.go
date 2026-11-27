package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
)

// SessionPurgeArgs: limpeza de sessões vencidas ou revogadas há mais que a retenção. Sem argumentos de usuário.
type SessionPurgeArgs struct{}

func (SessionPurgeArgs) Kind() string { return "sessions.purge_expired" }

// InsertOpts: um único job pendente por vez (periódico não empilha se o worker ficou parado).
func (SessionPurgeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByPeriod: time.Hour}}
}

type SessionPurgeWorker struct {
	river.WorkerDefaults[SessionPurgeArgs]
	Pool      *pgxpool.Pool
	Retention time.Duration
	Log       *slog.Logger
}

func (w *SessionPurgeWorker) Timeout(*river.Job[SessionPurgeArgs]) time.Duration { return time.Minute }

func (w *SessionPurgeWorker) Work(ctx context.Context, job *river.Job[SessionPurgeArgs]) error {
	var n int64
	// Sem tenant nem usuário: só a função SECURITY DEFINER enxerga as sessões, e ela devolve apenas a contagem.
	err := database.InAnonymousTx(ctx, w.Pool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT auth_purge_sessions($1)", time.Now().Add(-w.Retention)).Scan(&n)
	})
	if err != nil {
		return err
	}
	w.Log.InfoContext(ctx, "sessões removidas", "job_id", job.ID, "count", n)
	return nil
}
