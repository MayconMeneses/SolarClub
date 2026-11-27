// Comando controlado de migrations do schema de negócio (Goose).
// Roda uma vez por release, com o papel dono do schema (DATABASE_OWNER_URL); a API não migra ao iniciar.
//
//	go run ./cmd/migrate up|down|status
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"integradoras/api/internal/platform/database"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("uso: migrate up|down|status")
	}
	url := os.Getenv("DATABASE_OWNER_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_OWNER_URL não definida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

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
