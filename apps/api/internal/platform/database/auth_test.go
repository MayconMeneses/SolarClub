package database_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
)

// Identidade antes do tenant (ADR 0004): login, sessão e "minhas empresas".

func TestPasswordHashOnlyThroughLoginFunction(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Login")
	hash := "$argon2id$v=19$m=19456,t=2,p=1$c2ludGV0aWNv$aGFzaHNpbnRldGljbw"
	err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE users SET password_hash = $1 WHERE id = $2", hash, a.UserID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	err = inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		var h string
		return tx.QueryRow(ctx, "SELECT password_hash FROM users WHERE id = $1", a.UserID).Scan(&h)
	})
	requireSQLState(t, err, "42501")

	email := "owner+" + a.UserID.String() + "@exemplo.test"
	err = database.InAnonymousTx(t.Context(), appPool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		row, err := database.FindLogin(ctx, tx, email)
		if err != nil {
			return err
		}
		if row.UserID != a.UserID || row.PasswordHash == nil || *row.PasswordHash != hash || row.Status != "active" {
			t.Errorf("FindLogin devolveu dados errados")
		}
		if _, err := database.FindLogin(ctx, tx, "ninguem@exemplo.test"); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("email inexistente deveria dar ErrNoRows, deu %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionsAreScopedAndExpire(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Sessão A")
	b := newTenant(t, "Solar Sessão B")
	valid := newSession(t, a.UserID, nil, time.Hour, 8*time.Hour)
	expired := newSession(t, a.UserID, nil, time.Millisecond, 8*time.Hour)
	time.Sleep(20 * time.Millisecond)

	err := database.InUserTx(t.Context(), appPool, b.UserID, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM auth_sessions WHERE user_id = $1", a.UserID).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("usuário B vê %d sessão(ões) de A", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var sessionID uuid.UUID
	err = database.InAnonymousTx(t.Context(), appPool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		s, err := database.ResolveSession(ctx, tx, valid)
		if err != nil {
			return err
		}
		if s.UserID != a.UserID {
			t.Errorf("sessão válida resolvida para usuário errado")
		}
		sessionID = s.SessionID
		if _, err := database.ResolveSession(ctx, tx, expired); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("sessão expirada por inatividade foi aceita: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Logout: revogação no servidor; o mesmo token deixa de valer.
	err = database.InUserTx(t.Context(), appPool, a.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		n, err := q.RevokeSession(ctx, dbgen.RevokeSessionParams{ID: sessionID, Reason: ptr("logout")})
		if err == nil && n != 1 {
			t.Errorf("RevokeSession afetou %d linhas", n)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	err = database.InAnonymousTx(t.Context(), appPool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		if _, err := database.ResolveSession(ctx, tx, valid); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("sessão revogada ainda resolve: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// B não revoga sessão de A.
	err = database.InUserTx(t.Context(), appPool, b.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		n, err := q.RevokeSession(ctx, dbgen.RevokeSessionParams{ID: sessionID, Reason: ptr("ataque")})
		if err == nil && n != 0 {
			t.Errorf("B revogou sessão de A")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMyMembershipsListOnlyContextUser(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Lista A")
	newTenant(t, "Solar Lista B")
	err := database.InUserTx(t.Context(), appPool, a.UserID, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		ms, err := database.ListMyMemberships(ctx, tx)
		if err != nil {
			return err
		}
		if len(ms) != 1 || ms[0].TenantID != a.TenantID {
			t.Errorf("esperava 1 membership do tenant A, veio %d", len(ms))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

// Membro suspenso/revogado ou sessão apontada para empresa sem membership não recebe tenant (migration 00006).
func TestSessionDropsTenantWhenMembershipNotActive(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Membership A")
	b := newTenant(t, "Solar Membership B")
	own := newSession(t, a.UserID, &a.TenantID, time.Hour, 8*time.Hour)
	foreign := newSession(t, a.UserID, &b.TenantID, time.Hour, 8*time.Hour)

	resolveTenant := func(hash []byte) *uuid.UUID {
		var got *uuid.UUID
		err := database.InAnonymousTx(t.Context(), appPool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			s, err := database.ResolveSession(ctx, tx, hash)
			got = s.ActiveTenantID
			return err
		})
		if err != nil {
			t.Fatalf("sessão deveria continuar válida para o usuário: %v", err)
		}
		return got
	}
	if got := resolveTenant(own); got == nil || *got != a.TenantID {
		t.Fatalf("membership ativo deveria entregar o tenant A, veio %v", got)
	}
	if got := resolveTenant(foreign); got != nil {
		t.Fatalf("sessão apontada para tenant sem membership entregou %v", *got)
	}
	err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE tenant_memberships SET status = 'suspended' WHERE id = $1", a.MembershipID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := resolveTenant(own); got != nil {
		t.Fatalf("membro suspenso continuou recebendo o tenant %v", *got)
	}
}

// Renovar por inatividade não pode passar do prazo absoluto: o CHECK recusa.
func TestSessionIdleRenewalCannotExceedAbsoluteDeadline(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Prazo")
	newSession(t, a.UserID, nil, time.Hour, 2*time.Hour)
	err := database.InUserTx(t.Context(), appPool, a.UserID, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE auth_sessions SET idle_expires_at = absolute_expires_at + interval '1 minute' WHERE user_id = $1", a.UserID)
		return err
	})
	requireSQLState(t, err, "23514")
}
