// Comando controlado de migrations. Roda uma vez por release, com o papel dono do schema (DATABASE_OWNER_URL);
// API e worker não migram ao iniciar.
//
//	go run ./cmd/migrate up|down|status   schema de negócio (Goose)
//	go run ./cmd/migrate river-up         tabelas internas do River, no schema "river" (depois do up)
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/rivermigrate"

	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/jobs"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("uso: migrate up|down|status|river-up")
	}
	url := os.Getenv("DATABASE_OWNER_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_OWNER_URL não definida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if os.Args[1] == "river-up" {
		pool, err := pgxpool.New(ctx, url)
		if err != nil {
			return err
		}
		defer pool.Close()
		res, err := jobs.Migrate(ctx, pool, rivermigrate.DirectionUp, nil)
		if err != nil {
			return err
		}
		for _, v := range res.Versions {
			fmt.Printf("river: versão %d aplicada\n", v.Version)
		}
		return nil
	}

	p, db, err := database.NewMigrator(url)
	if err != nil {
		return err
	}
	defer db.Close()

	switch os.Args[1] {
	case "up":
		res, err := p.Up(ctx)
		for _, r := range res {
			fmt.Println(r)
		}
		return err
	case "down":
		r, err := p.Down(ctx)
		if r != nil {
			fmt.Println(r)
		}
		return err
	case "status":
		st, err := p.Status(ctx)
		for _, s := range st {
			fmt.Printf("%-8s %s\n", s.State, s.Source.Path)
		}
		return err
	default:
		return fmt.Errorf("comando desconhecido %q", os.Args[1])
	}
}
