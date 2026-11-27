package database_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/platform/testdb"
)

// Testes de integração contra PostgreSQL real (docs/runbooks/testes-banco.md).
// TestMain recria o schema e prova up → down até 0 → up antes de qualquer teste.
var (
	env        *testdb.Env
	dbSetupErr error
	appPool    *pgxpool.Pool
	ownerURL   string
)

func TestMain(m *testing.M) {
	testdb.Main(&mainWrapper{m}, &env, &dbSetupErr)
}

// mainWrapper preenche os atalhos usados pelos testes depois do setup.
type mainWrapper struct{ m *testing.M }

func (w *mainWrapper) Run() int {
	if env != nil {
		appPool, ownerURL = env.AppPool, env.OwnerURL
	}
	return w.m.Run()
}

func requireDB(t *testing.T) {
	t.Helper()
	testdb.Require(t, dbSetupErr)
}
