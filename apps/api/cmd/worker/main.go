// Processo worker: executa os jobs do River (fila padrão e periódicos). Não migra nada ao iniciar.
// Conecta como papel de execução (DATABASE_URL), igual à API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/modules/commercial"
	"integradoras/api/internal/platform/jobs"
	"integradoras/api/internal/platform/storage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func run() error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL não definida")
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	docs, err := storage.LoadRuntime(os.Getenv)
	if err != nil {
		return fmt.Errorf("configuração de documentos inválida:\n%w", err)
	}
	cctx, ccancel := context.WithTimeout(ctx, 10*time.Second)
	err = docs.Check(cctx)
	ccancel()
	if err != nil {
		return fmt.Errorf("armazenamento de documentos inacessível: %w", err)
	}
	client, err := jobs.NewWorkerClient(pool, jobs.WorkerOptions{Logger: log,
		Extra: []jobs.Extra{commercial.RegisterWorkers(pool, docs, log)}, ExtraPeriodic: commercial.PeriodicJobs()})
	if err != nil {
		return err
	}
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("iniciar River (rodou `go run ./cmd/migrate river-up`?): %w", err)
	}
	log.Info("worker iniciado")
	<-ctx.Done()
	sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Parada suave: termina os jobs em andamento; o que passar do prazo é cancelado e volta para a fila.
	if err := client.Stop(sctx); err != nil {
		return client.StopAndCancel(context.Background())
	}
	log.Info("worker encerrado")
	return nil
}
