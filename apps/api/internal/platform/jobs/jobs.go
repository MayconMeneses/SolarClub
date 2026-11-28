// Package jobs configura o River (fila de jobs no PostgreSQL) e define os jobs da plataforma.
//
// Regras (Especificação Técnica §9.1 e ADR 0009):
//   - tabelas do River no schema "river", migradas pelo migrator do próprio River, nunca no start do worker;
//   - argumentos com IDs apenas, sem credencial ou PII;
//   - job de empresa refaz o contexto de tenant na própria transação (database.InTenantTx) e revalida o recurso;
//   - job criado junto com uma mudança de negócio vai na MESMA transação (InsertTx), para confirmar ou desfazer junto.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// Schema onde ficam as tabelas do River (criado pela migration 00009).
const Schema = "river"

// Client é o cliente River sobre transações pgx.
type Client = river.Client[pgx.Tx]

// Migrate aplica as migrations internas do River com o papel dono do schema.
func Migrate(ctx context.Context, ownerPool *pgxpool.Pool, direction rivermigrate.Direction, opts *rivermigrate.MigrateOpts) (*rivermigrate.MigrateResult, error) {
	m, err := rivermigrate.New(riverpgxv5.New(ownerPool), &rivermigrate.Config{Schema: Schema})
	if err != nil {
		return nil, fmt.Errorf("jobs: migrator do River: %w", err)
	}
	return m.Migrate(ctx, direction, opts)
}

// Extra registra workers definidos nos módulos (ex.: verificação de documentos), sem o pacote de plataforma
// depender deles.
type Extra func(*river.Workers)

// NewInsertOnlyClient serve para a API: só insere jobs (sem filas, sem processar). Os módulos registram os mesmos
// workers que o processo worker, para o River reconhecer os tipos de job ao inserir.
func NewInsertOnlyClient(pool *pgxpool.Pool, extra ...Extra) (*Client, error) {
	return river.NewClient(riverpgxv5.New(pool), &river.Config{Schema: Schema, Workers: registry(pool, nil, extra)})
}

// WorkerOptions ajusta o processo worker.
type WorkerOptions struct {
	MaxWorkers        int
	SessionPurgeEvery time.Duration
	SessionRetention  time.Duration
	Logger            *slog.Logger
	Extra             []Extra
	// ExtraPeriodic: jobs periódicos definidos nos módulos (ex.: limpeza de documentos abandonados).
	ExtraPeriodic []*river.PeriodicJob
}

// NewWorkerClient cria o cliente que processa a fila padrão e agenda os jobs periódicos.
func NewWorkerClient(pool *pgxpool.Pool, opt WorkerOptions) (*Client, error) {
	if opt.MaxWorkers == 0 {
		opt.MaxWorkers = 10
	}
	if opt.SessionPurgeEvery == 0 {
		opt.SessionPurgeEvery = time.Hour
	}
	if opt.SessionRetention == 0 {
		opt.SessionRetention = 30 * 24 * time.Hour
	}
	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema:  Schema,
		Logger:  opt.Logger,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: opt.MaxWorkers}},
		Workers: registry(pool, &opt, opt.Extra),
		PeriodicJobs: append([]*river.PeriodicJob{
			river.NewPeriodicJob(river.PeriodicInterval(opt.SessionPurgeEvery),
				func() (river.JobArgs, *river.InsertOpts) { return SessionPurgeArgs{}, nil },
				&river.PeriodicJobOpts{RunOnStart: true}),
		}, opt.ExtraPeriodic...),
	})
}

func registry(pool *pgxpool.Pool, opt *WorkerOptions, extra []Extra) *river.Workers {
	w := river.NewWorkers()
	retention := 30 * 24 * time.Hour
	var log *slog.Logger
	if opt != nil {
		retention, log = opt.SessionRetention, opt.Logger
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	river.AddWorker(w, &SessionPurgeWorker{Pool: pool, Retention: retention, Log: log})
	for _, add := range extra {
		add(w)
	}
	return w
}
