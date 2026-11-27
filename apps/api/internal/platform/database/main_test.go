package database_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/platform/database"
)

// Testes de integração contra PostgreSQL real (docs/runbooks/testes-banco.md).
//
//	TEST_DATABASE_OWNER_URL  papel dono do schema: recria o schema e aplica as migrations.
//	TEST_DATABASE_APP_URL    papel de execução (sem superuser, sem BYPASSRLS): usado por todos os testes.
//	REQUIRE_DB=1             transforma "banco ausente" em falha. Use sempre em CI: skip não é aprovação.
var (
	appPool    *pgxpool.Pool
	ownerURL   string
	dbSetupErr error
)

func TestMain(m *testing.M) {
	ownerURL = os.Getenv("TEST_DATABASE_OWNER_URL")
	appURL := os.Getenv("TEST_DATABASE_APP_URL")
	if ownerURL == "" || appURL == "" {
		dbSetupErr = fmt.Errorf("TEST_DATABASE_OWNER_URL/TEST_DATABASE_APP_URL não definidas")
		os.Exit(m.Run())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if err := resetAndMigrate(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "setup do banco de teste falhou:", err)
		os.Exit(1)
	}
	pool, err := pgxpool.New(ctx, appURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pool do papel de execução:", err)
		os.Exit(1)
	}
	appPool = pool
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

// resetAndMigrate recria o schema vazio e prova que as migrations sobem, descem até zero e sobem de novo.
func resetAndMigrate(ctx context.Context) error {
	db, err := sql.Open("pgx", ownerURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;"); err != nil {
		return fmt.Errorf("recriar schema: %w", err)
	}
	p, mdb, err := database.NewMigrator(ownerURL)
	if err != nil {
		return err
	}
	defer mdb.Close()
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("up em banco limpo: %w", err)
	}
	if _, err := p.DownTo(ctx, 0); err != nil {
		return fmt.Errorf("down até 0: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("up após down: %w", err)
	}
	return nil
}

func requireDB(t *testing.T) {
	t.Helper()
	if dbSetupErr == nil {
		return
	}
	if os.Getenv("REQUIRE_DB") == "1" {
		t.Fatalf("REQUIRE_DB=1 e banco indisponível: %v", dbSetupErr)
	}
	t.Skipf("banco de teste indisponível (%v); resultado NOT_RUN, não é aprovação", dbSetupErr)
}
