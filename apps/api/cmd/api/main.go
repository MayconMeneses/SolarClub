// Processo HTTP da API. Configuração por ambiente (internal/platform/config); conecta como papel de execução.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/app"
	"integradoras/api/internal/modules/commercial"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/config"
	"integradoras/api/internal/platform/events"
	"integradoras/api/internal/platform/httpserver"
	"integradoras/api/internal/platform/jobs"
	"integradoras/api/internal/platform/storage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(nil)
	if err != nil {
		return fmt.Errorf("configuração inválida:\n%w", err)
	}
	docs, err := storage.LoadRuntime(os.Getenv)
	if err != nil {
		return fmt.Errorf("configuração de documentos inválida:\n%w", err)
	}
	var level slog.Level
	_ = level.UnmarshalText([]byte(cfg.LogLevel))
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cctx, ccancel := context.WithTimeout(ctx, 10*time.Second)
	err = docs.Check(cctx)
	ccancel()
	if err != nil {
		return fmt.Errorf("armazenamento de documentos inacessível: %w", err)
	}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	pool, err := pgxpool.New(pctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return fmt.Errorf("pool do banco: %w", err)
	}
	defer pool.Close()

	hasher, err := authn.NewHasher(cfg.HashConcurrency)
	if err != nil {
		return err
	}
	limits := app.DefaultLimits()
	limits.LoginPerIP, limits.LoginPerEmail = cfg.LoginPerIP, cfg.LoginPerEmail
	hub := events.NewHub(log)
	go hub.Run(ctx, cfg.DatabaseURL)
	stopping := make(chan struct{})
	jobsClient, err := jobs.NewInsertOnlyClient(pool, commercial.RegisterWorkers(pool, docs, log))
	if err != nil {
		return err
	}
	handler := app.NewRouter(app.Deps{Config: cfg, Pool: pool, Hasher: hasher, Log: log, Limits: limits, Hub: hub, Stopping: stopping,
		Storage: docs, Jobs: jobsClient})
	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	log.Info("api iniciada", "config", cfg.String())
	srv := httpserver.NewServer(cfg.HTTPAddr, handler, log)
	// Streams SSE nunca ficam ociosos: sem isto o Shutdown esperaria até o prazo.
	srv.RegisterOnShutdown(func() { close(stopping) })
	err = httpserver.Run(ctx, srv, ln, cfg.TLSCertFile, cfg.TLSKeyFile, cfg.ShutdownTimeout)
	log.Info("api encerrada")
	return err
}
