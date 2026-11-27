package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
)

// Catálogo RBAC, permissões efetivas, auditoria append-only e concorrência otimista.

func TestAuditEventsAreAppendOnly(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Audit")
	for _, stmt := range []string{"UPDATE audit_events SET reason = 'x' WHERE id = $1", "DELETE FROM audit_events WHERE id = $1"} {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt, a.AuditID)
			return err
		})
		requireSQLState(t, err, "42501")
	}
	// Dono da tabela, barreira 1: sem política de UPDATE/DELETE e com FORCE, a RLS não casa nenhuma linha.
	owner, err := pgx.Connect(t.Context(), ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(context.Background())
	setTenant := "SELECT set_config('app.tenant_id', '" + a.TenantID.String() + "', true)"
	for _, stmt := range []string{"UPDATE audit_events SET reason = 'x'", "DELETE FROM audit_events"} {
		tx, err := owner.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(t.Context(), setTenant); err != nil {
			t.Fatal(err)
		}
		tag, err := tx.Exec(t.Context(), stmt)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("%q pelo dono: esperava 0 linhas sem erro, veio %d / %v", stmt, tag.RowsAffected(), err)
		}
		_ = tx.Rollback(t.Context())
	}
	// Barreira 2: mesmo com RLS suspensa (FORCE desligado na transação), o trigger recusa.
	for _, stmt := range []string{"UPDATE audit_events SET reason = 'x'", "DELETE FROM audit_events", "TRUNCATE audit_events"} {
		tx, err := owner.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(t.Context(), "ALTER TABLE audit_events NO FORCE ROW LEVEL SECURITY"); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(t.Context(), stmt)
		requireSQLState(t, err, "42501")
		_ = tx.Rollback(t.Context())
	}
	var stillForced bool
	if err := owner.QueryRow(t.Context(), "SELECT relforcerowsecurity FROM pg_class WHERE relname = 'audit_events'").Scan(&stillForced); err != nil || !stillForced {
		t.Fatalf("FORCE RLS de audit_events deveria continuar ativo após rollback (%v, %v)", stillForced, err)
	}
}

func TestSystemCatalogIsReadOnlyForRuntime(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Catálogo")
	cases := map[string]string{
		"criar papel de sistema":       "INSERT INTO roles (tenant_id, key, name) VALUES (NULL, 'hacker', 'x')",
		"criar permissão":              "INSERT INTO permissions (code, description) VALUES ('evil.thing.do', 'x')",
		"conceder em papel de sistema": "INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope) SELECT id, NULL, 'project.cost.read', 'tenant' FROM roles WHERE key = 'seller' AND tenant_id IS NULL",
	}
	for name, stmt := range cases {
		t.Run(name, func(t *testing.T) {
			err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, stmt)
				return err
			})
			requireSQLState(t, err, "42501")
		})
	}
	t.Run("alterar ou apagar papel de sistema não afeta linhas", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			for _, stmt := range []string{"UPDATE roles SET name = 'x' WHERE tenant_id IS NULL",
				"DELETE FROM permission_grants WHERE tenant_id IS NULL", "DELETE FROM roles WHERE tenant_id IS NULL"} {
				tag, err := tx.Exec(ctx, stmt)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 0 {
					t.Errorf("%q afetou %d linhas", stmt, tag.RowsAffected())
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestEffectivePermissionsFollowSeedMatrix(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Permissões")
	sellerUser, sellerMembership := newID(t), newID(t)
	err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if err := q.CreateUser(ctx, dbgen.CreateUserParams{ID: sellerUser, EmailNormalized: "vendedor+" + sellerUser.String() + "@exemplo.test",
			DisplayName: "Vendedor", Status: "active"}); err != nil {
			return err
		}
		if _, err := q.CreateMembership(ctx, dbgen.CreateMembershipParams{ID: sellerMembership, UserID: sellerUser, Status: "active", InvitedByUserID: &a.UserID}); err != nil {
			return err
		}
		seller, err := q.GetSystemRoleByKey(ctx, "seller")
		if err != nil {
			return err
		}
		_, err = q.AssignRole(ctx, dbgen.AssignRoleParams{ID: newID(t), MembershipID: sellerMembership, RoleID: seller.ID, ScopeType: "tenant", GrantedByUserID: &a.UserID})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	perms := func(membership uuid.UUID) map[string]string {
		out := map[string]string{}
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			rows, err := q.ListEffectivePermissions(ctx, membership)
			for _, r := range rows {
				out[r.PermissionCode] = r.Scope
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	owner, seller := perms(a.MembershipID), perms(sellerMembership)
	if owner["tenant.member.manage"] != "tenant" || owner["tenant.ownership.transfer"] != "tenant" {
		t.Errorf("owner sem permissões administrativas: %v", owner)
	}
	if seller["customer.record.read"] != "self" || seller["customer.record.write"] != "self" {
		t.Errorf("vendedor deveria ler/escrever clientes em escopo self: %v", seller)
	}
	for _, forbidden := range []string{"project.cost.read", "tenant.member.manage", "tenant.audit.read"} {
		if _, ok := seller[forbidden]; ok {
			t.Errorf("vendedor não pode ter %s", forbidden)
		}
	}
}

func TestOptimisticVersionRejectsStaleUpdate(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Versão")
	err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		row, err := q.RenameCustomer(ctx, dbgen.RenameCustomerParams{ID: a.CustomerID, DisplayName: "Novo nome", ExpectedVersion: 1})
		if err != nil {
			return err
		}
		if row.Version != 2 {
			t.Errorf("versão esperada 2, veio %d", row.Version)
		}
		if _, err := q.RenameCustomer(ctx, dbgen.RenameCustomerParams{ID: a.CustomerID, DisplayName: "Concorrente", ExpectedVersion: 1}); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("atualização com versão antiga deveria ser recusada, deu %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
