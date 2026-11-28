package commercial

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/storage"
)

// Limpeza de documentos abandonados (docs/adr/0013): intenção de envio vencida há mais de 1 hora vira "expired";
// arquivo enviado e não concluído há mais de 1 dia vira "rejected" (not_completed), com o arquivo apagado e o
// registro no histórico da oportunidade. A seleção é feita pela função documents_expire_stale (migration 00017).

// CleanupDocumentsArgs não leva nada: é periódico e vale para todas as empresas.
type CleanupDocumentsArgs struct{}

func (CleanupDocumentsArgs) Kind() string { return "document.cleanup" }

type CleanupDocumentsWorker struct {
	river.WorkerDefaults[CleanupDocumentsArgs]
	Pool    *pgxpool.Pool
	Storage storage.Runtime
	Log     *slog.Logger
}

func (w *CleanupDocumentsWorker) Work(ctx context.Context, job *river.Job[CleanupDocumentsArgs]) error {
	n, err := CleanupDocuments(ctx, w.Pool, w.Storage, time.Now())
	if err != nil {
		return err
	}
	w.Log.InfoContext(ctx, "documentos abandonados limpos", "job_id", job.ID, "objetos_apagados", n)
	return nil
}

// CleanupDocuments marca os abandonados e apaga os arquivos. Se apagar um arquivo falhar, o erro volta e o River
// repete o job; apagar arquivo que já não existe não é erro, então repetir é seguro. (Um arquivo cujo documento
// já virou "rejected" numa execução que falhou no meio não é devolvido de novo: fica registrado como pendência.)
func CleanupDocuments(ctx context.Context, pool *pgxpool.Pool, rt storage.Runtime, now time.Time) (int, error) {
	if !rt.Enabled {
		return 0, nil
	}
	var keys []string
	err := database.InAnonymousTx(ctx, pool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT storage_key FROM documents_expire_stale($1, $2)", now.Add(-time.Hour), now.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		return 0, err
	}
	for _, k := range keys {
		if err := rt.Store.Delete(ctx, k); err != nil {
			return 0, err
		}
	}
	return len(keys), nil
}

// PeriodicJobs: limpeza a cada hora (e ao iniciar o worker).
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupDocumentsArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})}
}
