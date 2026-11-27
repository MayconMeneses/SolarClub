package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/jobs"
	"integradoras/api/internal/platform/testdb"
)

var (
	env      *testdb.Env
	setupErr error
)

func TestMain(m *testing.M) { testdb.Main(m, &env, &setupErr) }

func ownerInt(t *testing.T, sql string, args ...any) int {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), env.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	var n int
	if err := conn.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRiverTablesLiveOutsidePublic(t *testing.T) {
	testdb.Require(t, setupErr)
	if n := ownerInt(t, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename LIKE 'river%'"); n != 0 {
		t.Fatalf("%d tabela(s) do River no schema public", n)
	}
	if n := ownerInt(t, "SELECT count(*) FROM pg_tables WHERE schemaname = 'river' AND tablename = 'river_job'"); n != 1 {
		t.Fatal("river.river_job não existe: o migrator do River não rodou no schema river")
	}
}

// Job inserido na transação de negócio some se a transação for desfeita, e existe se ela confirmar.
func TestInsertTxFollowsBusinessTransaction(t *testing.T) {
	testdb.Require(t, setupErr)
	client, err := jobs.NewInsertOnlyClient(env.AppPool)
	if err != nil {
		t.Fatal(err)
	}
	before := ownerInt(t, "SELECT count(*) FROM river.river_job WHERE kind = 'sessions.purge_expired' AND state = 'available'")
	tx, err := env.AppPool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.InsertTx(t.Context(), tx, jobs.SessionPurgeArgs{}, nil); err != nil {
		t.Fatalf("inserir job como solar_app: %v", err)
	}
	_ = tx.Rollback(t.Context())
	if n := ownerInt(t, "SELECT count(*) FROM river.river_job WHERE kind = 'sessions.purge_expired' AND state = 'available'"); n != before {
		t.Fatalf("rollback deixou job na fila (%d → %d)", before, n)
	}
	tx, _ = env.AppPool.Begin(t.Context())
	if _, err := client.InsertTx(t.Context(), tx, jobs.SessionPurgeArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := ownerInt(t, "SELECT count(*) FROM river.river_job WHERE kind = 'sessions.purge_expired'"); n < 1 {
		t.Fatal("job confirmado não está na fila")
	}
}

// O worker roda como papel de execução e a limpeza remove só sessões além da retenção.
func TestWorkerPurgesOldSessionsAsRuntimeRole(t *testing.T) {
	testdb.Require(t, setupErr)
	tenantID, userID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	oldSession, freshSession := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	err := database.InTenantTx(t.Context(), env.AppPool, tenantID, userID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.CreateTenant(ctx, dbgen.CreateTenantParams{ID: tenantID, Name: "Solar Jobs", Timezone: "America/Sao_Paulo"}); err != nil {
			return err
		}
		if err := q.CreateUser(ctx, dbgen.CreateUserParams{ID: userID, EmailNormalized: "jobs+" + userID.String() + "@exemplo.test", DisplayName: "Jobs", Status: "active"}); err != nil {
			return err
		}
		now := time.Now()
		for i, id := range []uuid.UUID{oldSession, freshSession} {
			hash := make([]byte, 32)
			hash[0] = byte(i + 1)
			copy(hash[1:], id[:])
			if _, err := q.CreateSession(ctx, dbgen.CreateSessionParams{ID: id, TokenHash: hash, IdleExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(2 * time.Hour)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Envelhece uma das sessões (o dono ignora a RLS de auth_sessions, que não usa FORCE).
	conn, _ := pgx.Connect(t.Context(), env.OwnerURL)
	defer conn.Close(context.Background())
	if _, err := conn.Exec(t.Context(), `UPDATE auth_sessions SET created_at = now() - interval '60 days',
		idle_expires_at = now() - interval '40 days', absolute_expires_at = now() - interval '40 days' WHERE id = $1`, oldSession); err != nil {
		t.Fatal(err)
	}

	client, err := jobs.NewWorkerClient(env.AppPool, jobs.WorkerOptions{SessionPurgeEvery: time.Hour, SessionRetention: 30 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(t.Context()); err != nil {
		t.Fatalf("worker não iniciou como solar_app: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.Stop(ctx)
	}()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if ownerInt(t, "SELECT count(*) FROM auth_sessions WHERE id = $1", oldSession) == 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if n := ownerInt(t, "SELECT count(*) FROM auth_sessions WHERE id = $1", oldSession); n != 0 {
		t.Fatal("sessão vencida há 40 dias não foi removida pelo job periódico")
	}
	if n := ownerInt(t, "SELECT count(*) FROM auth_sessions WHERE id = $1", freshSession); n != 1 {
		t.Fatal("job removeu sessão dentro da retenção")
	}
}
