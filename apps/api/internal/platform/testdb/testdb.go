// Package testdb prepara o banco de teste para testes de integração (só usado por arquivos _test).
//
// O go test roda pacotes em paralelo; todos usam o mesmo banco solar_test. Para um pacote não recriar o
// schema enquanto outro testa, cada pacote segura um advisory lock do PostgreSQL do início ao fim.
package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/riverqueue/river/rivermigrate"

	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/jobs"
)

const lockKey = 7_316_001 // arbitrário, fixo

// Env é o banco pronto: schema recriado, migrations aplicadas (up → down até 0 → up).
type Env struct {
	AppPool  *pgxpool.Pool // papel de execução (solar_app)
	OwnerURL string
	AppURL   string
	lock     *pgx.Conn
}

// Setup devolve erro "não configurado" quando faltam as variáveis; o chamador decide skip ou falha via Require.
func Setup() (*Env, error) {
	ownerURL, appURL := os.Getenv("TEST_DATABASE_OWNER_URL"), os.Getenv("TEST_DATABASE_APP_URL")
	if ownerURL == "" || appURL == "" {
		return nil, fmt.Errorf("TEST_DATABASE_OWNER_URL/TEST_DATABASE_APP_URL não definidas")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	lock, err := pgx.Connect(ctx, ownerURL)
	if err != nil {
		return nil, err
	}
	if _, err := lock.Exec(ctx, "SELECT pg_advisory_lock($1)", lockKey); err != nil {
		lock.Close(ctx)
		return nil, err
	}
	env := &Env{OwnerURL: ownerURL, AppURL: appURL, lock: lock}
	if err := resetAndMigrate(ctx, ownerURL); err != nil {
		env.Close()
		return nil, err
	}
	env.AppPool, err = pgxpool.New(ctx, appURL)
	if err != nil {
		env.Close()
		return nil, err
	}
	return env, nil
}

func (e *Env) Close() {
	if e.AppPool != nil {
		e.AppPool.Close()
	}
	ctx := context.Background()
	_, _ = e.lock.Exec(ctx, "SELECT pg_advisory_unlock($1)", lockKey)
	_ = e.lock.Close(ctx)
}

func resetAndMigrate(ctx context.Context, ownerURL string) error {
	db, err := sql.Open("pgx", ownerURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "DROP SCHEMA IF EXISTS river CASCADE; DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;"); err != nil {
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
	// River por último, com o migrator dele, no schema criado pela 00009.
	pool, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := jobs.Migrate(ctx, pool, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("migrations do River: %w", err)
	}
	return nil
}

// Require: com REQUIRE_DB=1, banco indisponível é falha; sem ela, SKIP (NOT_RUN, não é aprovação).
func Require(t testing.TB, setupErr error) {
	t.Helper()
	if setupErr == nil {
		return
	}
	if os.Getenv("REQUIRE_DB") == "1" {
		t.Fatalf("REQUIRE_DB=1 e banco indisponível: %v", setupErr)
	}
	t.Skipf("banco de teste indisponível (%v); resultado NOT_RUN, não é aprovação", setupErr)
}

// Main é o TestMain padrão dos pacotes de integração. m é *testing.M ou um invólucro com Run().
func Main(m interface{ Run() int }, env **Env, setupErr *error) {
	e, err := Setup()
	if err != nil && os.Getenv("TEST_DATABASE_OWNER_URL") != "" {
		fmt.Fprintln(os.Stderr, "setup do banco de teste falhou:", err)
		os.Exit(1)
	}
	*env, *setupErr = e, err
	code := m.Run()
	if e != nil {
		e.Close()
	}
	os.Exit(code)
}
