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

// Versão enviada e seus itens são imutáveis no banco (H11), e o total da linha é conferido (H9).
func TestProposalVersionImmutableInDatabase(t *testing.T) {
	a := newTenant(t, "Proposta Imutável")
	b := newTenant(t, "Proposta Alheia")
	opp, prop, ver := newID(t), newID(t), newID(t)
	if err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
		if _, err := q.CrmCreateOpportunity(ctx, dbgen.CrmCreateOpportunityParams{ID: opp, CustomerID: a.CustomerID,
			OwnerMembershipID: a.MembershipID, Title: "Opp"}); err != nil {
			return err
		}
		if err := q.PropCreate(ctx, dbgen.PropCreateParams{ID: prop, OpportunityID: opp, Code: "P-000001", Title: "P",
			CreatedByMembershipID: a.MembershipID}); err != nil {
			return err
		}
		if err := q.PropCreateVersion(ctx, dbgen.PropCreateVersionParams{ID: ver, ProposalID: prop, Number: 1,
			CreatedByMembershipID: a.MembershipID}); err != nil {
			return err
		}
		if err := q.PropInsertLine(ctx, dbgen.PropInsertLineParams{ID: newID(t), VersionID: ver, Position: 1,
			Description: "Item", Quantity: "2.5", Unit: "un", UnitPriceCents: 199, TotalCents: 498}); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE proposal_versions SET subtotal_cents = 498, total_cents = 498,
			valid_until = current_date + 10, status = 'sent', sent_at = now() WHERE id = $1`, ver)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	for name, sql := range map[string]string{
		"alterar observação": "UPDATE proposal_versions SET notes = 'x' WHERE id = $1",
		"voltar a rascunho":  "UPDATE proposal_versions SET status = 'draft', sent_at = NULL WHERE id = $1",
		"apagar versão":      "DELETE FROM proposal_versions WHERE id = $1",
		"alterar item":       "UPDATE proposal_lines SET unit_price_cents = 1, total_cents = 3 WHERE version_id = $1",
		"apagar item":        "DELETE FROM proposal_lines WHERE version_id = $1",
		"incluir item":       "INSERT INTO proposal_lines (id, tenant_id, version_id, position, description, quantity, unit, unit_price_cents, total_cents) VALUES (gen_random_uuid(), app_current_tenant(), $1, 2, 'x', 1, 'un', 1, 1)",
	} {
		t.Run(name, func(t *testing.T) {
			err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, sql, ver)
				return err
			})
			if name == "apagar versão" {
				requireSQLState(t, err, "42501") // a aplicação nem tem DELETE em versões
				return
			}
			requireSQLState(t, err, "23514")
		})
	}

	t.Run("total da linha errado é recusado", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			v2 := newID(t)
			if err := q.PropCreateVersion(ctx, dbgen.PropCreateVersionParams{ID: v2, ProposalID: prop, Number: 2,
				CreatedByMembershipID: a.MembershipID}); err != nil {
				return err
			}
			return q.PropInsertLine(ctx, dbgen.PropInsertLineParams{ID: newID(t), VersionID: v2, Position: 1,
				Description: "x", Quantity: "2.5", Unit: "un", UnitPriceCents: 199, TotalCents: 497})
		})
		requireSQLState(t, err, "23514")
	})

	t.Run("B não vê proposta de A", func(t *testing.T) {
		err := inTenant(t, b, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			if _, err := q.PropGet(ctx, dbgen.PropGetParams{ID: prop}); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("B leu proposta de A: %v", err)
			}
			rows, err := q.PropListLines(ctx, ver)
			if len(rows) != 0 {
				t.Errorf("B leu itens de A: %d", len(rows))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// Tarefa concluída não reabre nem muda (ADR 0012 H17); B não vê tarefa de A.
func TestOpportunityTaskImmutableWhenDone(t *testing.T) {
	a := newTenant(t, "Tarefa A")
	b := newTenant(t, "Tarefa B")
	opp, task := newID(t), newID(t)
	if err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.CrmCreateOpportunity(ctx, dbgen.CrmCreateOpportunityParams{ID: opp, CustomerID: a.CustomerID,
			OwnerMembershipID: a.MembershipID, Title: "Opp"}); err != nil {
			return err
		}
		if err := q.TaskCreate(ctx, dbgen.TaskCreateParams{ID: task, OpportunityID: opp, Title: "T",
			AssigneeMembershipID: a.MembershipID, CreatedByMembershipID: a.MembershipID}); err != nil {
			return err
		}
		return q.TaskComplete(ctx, dbgen.TaskCompleteParams{CompletedBy: &a.MembershipID, ID: task})
	}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"UPDATE opportunity_tasks SET status = 'open', completed_at = NULL, completed_by_membership_id = NULL WHERE id = $1",
		"UPDATE opportunity_tasks SET title = 'x' WHERE id = $1"} {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql, task)
			return err
		})
		requireSQLState(t, err, "23514")
	}
	err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "DELETE FROM opportunity_tasks WHERE id = $1", task)
		return err
	})
	requireSQLState(t, err, "42501")
	if err := inTenant(t, b, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		rows, err := q.TaskList(ctx, opp)
		if len(rows) != 0 {
			t.Errorf("B viu tarefa de A")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// Documentos (ADR 0013): RLS entre empresas, chave presa à empresa e estados que só avançam, como app_runtime.
func TestDocumentsIsolationAndStateGuard(t *testing.T) {
	a := newTenant(t, "Documento A")
	b := newTenant(t, "Documento B")
	opp, doc := newID(t), newID(t)
	if err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.CrmCreateOpportunity(ctx, dbgen.CrmCreateOpportunityParams{ID: opp, CustomerID: a.CustomerID,
			OwnerMembershipID: a.MembershipID, Title: "Opp"}); err != nil {
			return err
		}
		return q.DocCreate(ctx, dbgen.DocCreateParams{ID: doc, OpportunityID: opp, Kind: "other", OriginalName: "x.pdf",
			ContentType: "application/pdf", DeclaredSize: 10, StorageKey: a.TenantID.String() + "/" + doc.String(),
			UploadedByMembershipID: a.MembershipID, UploadExpiresAt: time.Now().Add(time.Minute)})
	}); err != nil {
		t.Fatal(err)
	}
	t.Run("chave fora do padrão empresa/documento é recusada", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			id := newID(t)
			return q.DocCreate(ctx, dbgen.DocCreateParams{ID: id, OpportunityID: opp, Kind: "other", OriginalName: "x.pdf",
				ContentType: "application/pdf", DeclaredSize: 10, StorageKey: b.TenantID.String() + "/" + id.String(),
				UploadedByMembershipID: a.MembershipID, UploadExpiresAt: time.Now()})
		})
		requireSQLState(t, err, "23514")
	})
	t.Run("pular a verificação é recusado", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE documents SET status = 'verified', verified_at = now(), size = 10, sha256 = decode(repeat('00', 32), 'hex'), uploaded_at = now() WHERE id = $1", doc)
			return err
		})
		requireSQLState(t, err, "23514")
	})
	t.Run("B não vê documento de A", func(t *testing.T) {
		if err := inTenant(t, b, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			if _, err := q.DocGet(ctx, dbgen.DocGetParams{ID: doc}); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("B leu documento de A: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("aplicação não apaga documento", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "DELETE FROM documents WHERE id = $1", doc)
			return err
		})
		requireSQLState(t, err, "42501")
	})
}

// Eventos da timeline (ADR 0014): só inclusão pela aplicação e invisíveis para outra empresa.
func TestOpportunityEventsAppendOnly(t *testing.T) {
	a := newTenant(t, "Evento A")
	b := newTenant(t, "Evento B")
	opp, evID := newID(t), newID(t)
	if err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.CrmCreateOpportunity(ctx, dbgen.CrmCreateOpportunityParams{ID: opp, CustomerID: a.CustomerID,
			OwnerMembershipID: a.MembershipID, Title: "Opp"}); err != nil {
			return err
		}
		return q.EventInsert(ctx, dbgen.EventInsertParams{ID: evID, OpportunityID: opp, Kind: "created", ActorMembershipID: &a.MembershipID})
	}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"UPDATE opportunity_events SET kind = 'stage_changed' WHERE id = $1", "DELETE FROM opportunity_events WHERE id = $1"} {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql, evID)
			return err
		})
		requireSQLState(t, err, "42501")
	}
	err := inTenant(t, b, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		rows, err := q.Timeline(ctx, opp)
		if len(rows) != 0 {
			t.Errorf("B viu a timeline de A")
		}
		if err != nil {
			return err
		}
		return q.EventInsert(ctx, dbgen.EventInsertParams{ID: newID(t), OpportunityID: opp, Kind: "created"})
	})
	requireSQLState(t, err, "23503")
}
