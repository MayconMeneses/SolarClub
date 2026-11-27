package database_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
)

// Oportunidades e atividades (ADR 0011): RLS, FKs compostas e atividade só de inclusão, testados como app_runtime.
func TestCommercialOpportunityIsolation(t *testing.T) {
	a := newTenant(t, "Comercial A")
	b := newTenant(t, "Comercial B")
	oppA, actA := newID(t), newID(t)
	if err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.CrmCreateOpportunity(ctx, dbgen.CrmCreateOpportunityParams{ID: oppA, CustomerID: a.CustomerID,
			OwnerMembershipID: a.MembershipID, Title: "Oportunidade A"}); err != nil {
			return err
		}
		_, err := q.CrmInsertActivity(ctx, dbgen.CrmInsertActivityParams{ID: actA, OpportunityID: oppA,
			AuthorMembershipID: a.MembershipID, Kind: "note", Body: "nota", OccurredAt: time.Now()})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	t.Run("B não lê oportunidade nem atividades de A", func(t *testing.T) {
		err := inTenant(t, b, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			if _, err := q.CrmGetOpportunity(ctx, dbgen.CrmGetOpportunityParams{ID: oppA}); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("B leu oportunidade de A: %v", err)
			}
			rows, err := q.CrmListActivities(ctx, oppA)
			if err != nil || len(rows) != 0 {
				t.Errorf("B listou atividades de A: %d %v", len(rows), err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("B não altera oportunidade de A", func(t *testing.T) {
		err := inTenant(t, b, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, "UPDATE opportunities SET title = 'invadida' WHERE id = $1", oppA)
			if err == nil && tag.RowsAffected() != 0 {
				t.Errorf("B alterou %d linhas de A", tag.RowsAffected())
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("FK composta impede oportunidade de B com cliente de A", func(t *testing.T) {
		err := inTenant(t, b, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			_, err := q.CrmCreateOpportunity(ctx, dbgen.CrmCreateOpportunityParams{ID: newID(t), CustomerID: a.CustomerID,
				OwnerMembershipID: b.MembershipID, Title: "ponte"})
			return err
		})
		requireSQLState(t, err, "23503")
	})

	t.Run("FK composta impede atividade de B em oportunidade de A", func(t *testing.T) {
		err := inTenant(t, b, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			_, err := q.CrmInsertActivity(ctx, dbgen.CrmInsertActivityParams{ID: newID(t), OpportunityID: oppA,
				AuthorMembershipID: b.MembershipID, Kind: "note", Body: "ponte", OccurredAt: time.Now()})
			return err
		})
		requireSQLState(t, err, "23503")
	})

	t.Run("atividade não é alterada nem apagada pela aplicação", func(t *testing.T) {
		for _, sql := range []string{"UPDATE opportunity_activities SET body = 'x' WHERE id = $1",
			"DELETE FROM opportunity_activities WHERE id = $1", "DELETE FROM opportunities WHERE id = $1"} {
			err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
				id := actA
				if sql == "DELETE FROM opportunities WHERE id = $1" {
					id = oppA
				}
				_, err := tx.Exec(ctx, sql, id)
				return err
			})
			requireSQLState(t, err, "42501")
		}
	})

	t.Run("perdida sem motivo é recusada pelo banco", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE opportunities SET stage = 'lost', closed_at = now() WHERE id = $1", oppA)
			return err
		})
		requireSQLState(t, err, "23514")
	})
}
