package database_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
)

// Gate crítico do Release 0 (Especificação Técnica §13.4): tenant A não lê, altera, exclui,
// exporta nem referencia dados do tenant B. Todos os acessos usam o papel de execução real.

func TestRuntimeRoleIsNotPrivileged(t *testing.T) {
	requireDB(t)
	ctx := t.Context()
	var name string
	var super, bypass, createRole, createDB bool
	err := appPool.QueryRow(ctx, `SELECT rolname, rolsuper, rolbypassrls, rolcreaterole, rolcreatedb
		FROM pg_roles WHERE rolname = current_user`).Scan(&name, &super, &bypass, &createRole, &createDB)
	if err != nil {
		t.Fatal(err)
	}
	if super || bypass || createRole || createDB {
		t.Fatalf("papel %s privilegiado demais: super=%v bypassrls=%v createrole=%v createdb=%v", name, super, bypass, createRole, createDB)
	}
	var owned int
	if err := appPool.QueryRow(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relowner = (SELECT oid FROM pg_roles WHERE rolname = current_user)`).Scan(&owned); err != nil {
		t.Fatal(err)
	}
	if owned != 0 {
		t.Fatalf("papel de execução é dono de %d objetos; não pode ser owner", owned)
	}
	var memberOfOwner bool
	if err := appPool.QueryRow(ctx, `SELECT pg_has_role(current_user, (SELECT tableowner FROM pg_tables
		WHERE schemaname = 'public' AND tablename = 'tenants'), 'MEMBER')`).Scan(&memberOfOwner); err != nil {
		t.Fatal(err)
	}
	if memberOfOwner {
		t.Fatal("papel de execução herda o papel dono do schema")
	}
}

// Toda tabela do schema tem RLS; as com tenant_id também têm FORCE, salvo as exceções documentadas no ADR 0004.
func TestEveryTableHasRowLevelSecurity(t *testing.T) {
	requireDB(t)
	noRLS := map[string]bool{"permissions": true, "goose_db_version": true}
	noForce := map[string]bool{"tenants": true, "users": true, "auth_sessions": true, "tenant_memberships": true}
	rows, err := appPool.Query(t.Context(), `
		SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity,
		       (SELECT count(*) FROM pg_policies p WHERE p.schemaname = 'public' AND p.tablename = c.relname),
		       EXISTS (SELECT 1 FROM information_schema.columns col
		               WHERE col.table_schema = 'public' AND col.table_name = c.relname AND col.column_name = 'tenant_id')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r' ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var name string
		var rls, force, hasTenant bool
		var policies int
		if err := rows.Scan(&name, &rls, &force, &policies, &hasTenant); err != nil {
			t.Fatal(err)
		}
		seen++
		if noRLS[name] {
			continue
		}
		if !rls || policies == 0 {
			t.Errorf("%s: RLS habilitada=%v políticas=%d", name, rls, policies)
		}
		if hasTenant && !force && !noForce[name] {
			t.Errorf("%s: tem tenant_id mas não usa FORCE ROW LEVEL SECURITY", name)
		}
	}
	if seen < 12 {
		t.Fatalf("esperava ao menos 12 tabelas, vi %d", seen)
	}
}

func TestCrossTenantIsolation(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar A")
	b := newTenant(t, "Solar B")

	t.Run("A lista e exporta só os próprios clientes", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			list, err := q.ListCustomers(ctx, 1000)
			if err != nil {
				return err
			}
			for _, c := range list {
				if c.TenantID != a.TenantID {
					t.Errorf("cliente de outro tenant na listagem: %v", c.ID)
				}
			}
			if !containsID(list, a.CustomerID) || containsID(list, b.CustomerID) {
				t.Errorf("listagem errada: tem A=%v tem B=%v", containsID(list, a.CustomerID), containsID(list, b.CustomerID))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("A não lê cliente de B por ID nem por SQL sem filtro", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
			if _, err := q.GetCustomer(ctx, b.CustomerID); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("GetCustomer(B) deveria dar ErrNoRows, deu %v", err)
			}
			// Consulta "esquecida" sem WHERE tenant_id: a RLS ainda filtra.
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM customers WHERE id = $1", b.CustomerID).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("RLS deixou ver %d cliente(s) de B", n)
			}
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM contacts WHERE id = $1", b.ContactID).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("RLS deixou ver contato de B")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("A não altera nem exclui cliente de B", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, "UPDATE customers SET display_name = 'invadido' WHERE id = $1", b.CustomerID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("UPDATE alterou %d linha(s) de B", tag.RowsAffected())
			}
			tag, err = tx.Exec(ctx, "DELETE FROM customers WHERE id = $1", b.CustomerID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("DELETE apagou %d linha(s) de B", tag.RowsAffected())
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		assertCustomerIntact(t, b)
	})

	t.Run("A não grava linha com tenant_id de B", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO customers (tenant_id, kind, display_name) VALUES ($1, 'person', 'forjado')", b.TenantID)
			return err
		})
		requireSQLState(t, err, "42501")
	})

	t.Run("A não move o próprio cliente para B", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE customers SET tenant_id = $1 WHERE id = $2", b.TenantID, a.CustomerID)
			return err
		})
		requireSQLState(t, err, "42501")
	})

	t.Run("FK composta impede contato de A apontar para cliente de B", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			_, err := q.CreateContact(ctx, dbgen.CreateContactParams{ID: newID(t), CustomerID: b.CustomerID, Name: "ponte"})
			return err
		})
		requireSQLState(t, err, "23503")
	})

	t.Run("FK composta impede cliente de A apontar para membership de B", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			_, err := q.CreateCustomer(ctx, dbgen.CreateCustomerParams{ID: newID(t), Kind: "person", DisplayName: "x", OwnerMembershipID: &b.MembershipID})
			return err
		})
		requireSQLState(t, err, "23503")
	})

	t.Run("A não atribui papel customizado de B", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			_, err := q.AssignRole(ctx, dbgen.AssignRoleParams{ID: newID(t), MembershipID: a.MembershipID, RoleID: b.CustomRoleID, ScopeType: "tenant"})
			return err
		})
		requireSQLState(t, err, "23503")
	})

	t.Run("A não atribui papel a membership de B", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			_, err := q.AssignRole(ctx, dbgen.AssignRoleParams{ID: newID(t), MembershipID: b.MembershipID, RoleID: a.CustomRoleID, ScopeType: "tenant"})
			return err
		})
		requireSQLState(t, err, "23503")
	})

	t.Run("A vê papéis de sistema e os próprios, nunca os de B", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			roles, err := q.ListVisibleRoles(ctx)
			if err != nil {
				return err
			}
			var system, own int
			for _, r := range roles {
				switch {
				case r.ID == b.CustomRoleID:
					t.Errorf("papel customizado de B visível para A")
				case r.ID == a.CustomRoleID:
					own++
				case r.IsSystem:
					system++
				}
			}
			if system != 11 || own != 1 {
				t.Errorf("esperava 11 papéis de sistema e 1 próprio, vi %d e %d", system, own)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("membros, usuários, auditoria e outbox de B invisíveis para A", func(t *testing.T) {
		err := inTenant(t, a, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
			members, err := q.ListMembers(ctx)
			if err != nil {
				return err
			}
			if len(members) != 1 || members[0].UserID != a.UserID {
				t.Errorf("ListMembers de A deveria ter só o owner de A, veio %d", len(members))
			}
			for table, id := range map[string]uuid.UUID{"users": b.UserID, "tenant_memberships": b.MembershipID,
				"audit_events": b.AuditID, "tenants": b.TenantID} {
				var n int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE id = $1", id).Scan(&n); err != nil {
					return err
				}
				if n != 0 {
					t.Errorf("%s: linha de B visível para A", table)
				}
			}
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM outbox_events WHERE tenant_id = $1", b.TenantID).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("outbox de B visível para A")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// Job ou rotina que esquece de definir o tenant não enxerga nem grava nada.
func TestNoTenantContextSeesNothing(t *testing.T) {
	requireDB(t)
	newTenant(t, "Solar C")
	if err := database.InTenantTx(t.Context(), appPool, uuid.Nil, uuid.Nil, nil); !errors.Is(err, database.ErrMissingContext) {
		t.Fatalf("InTenantTx sem tenant deveria falhar antes de abrir transação, deu %v", err)
	}
	err := database.InAnonymousTx(t.Context(), appPool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		for _, table := range []string{"tenants", "users", "auth_sessions", "tenant_memberships", "role_assignments",
			"audit_events", "outbox_events", "customers", "contacts"} {
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("%s: %d linha(s) visíveis sem contexto", table, n)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = database.InAnonymousTx(t.Context(), appPool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO customers (tenant_id, kind, display_name) VALUES (gen_random_uuid(), 'person', 'x')")
		return err
	})
	requireSQLState(t, err, "42501")
}

// Conexão reciclada do pool não carrega o tenant da transação anterior.
func TestPooledConnectionDoesNotLeakTenant(t *testing.T) {
	requireDB(t)
	a := newTenant(t, "Solar Pool A")
	b := newTenant(t, "Solar Pool B")
	cfg := appPool.Config().Copy()
	cfg.MaxConns, cfg.MinConns = 1, 0
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var pidA, pidB int
	countVisible := func(f tenantFixture, pid *int) (own, foreign int) {
		err := database.InTenantTx(t.Context(), pool, f.TenantID, f.UserID, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(pid); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE tenant_id = $1), count(*) FILTER (WHERE tenant_id <> $1) FROM customers`,
				f.TenantID).Scan(&own, &foreign)
		})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	ownA, foreignA := countVisible(a, &pidA)

	var leftover *string
	if err := pool.QueryRow(t.Context(), "SELECT NULLIF(current_setting('app.tenant_id', true), '')").Scan(&leftover); err != nil {
		t.Fatal(err)
	}
	if leftover != nil {
		t.Fatalf("conexão voltou ao pool com app.tenant_id=%s", *leftover)
	}
	var anon int
	if err := database.InAnonymousTx(t.Context(), pool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM customers").Scan(&anon)
	}); err != nil {
		t.Fatal(err)
	}
	ownB, foreignB := countVisible(b, &pidB)

	if pidA != pidB {
		t.Fatalf("o teste precisa reutilizar a mesma conexão (pid %d vs %d)", pidA, pidB)
	}
	if ownA != 1 || foreignA != 0 || anon != 0 || ownB != 1 || foreignB != 0 {
		t.Fatalf("vazamento: A(próprios=%d alheios=%d) sem-contexto=%d B(próprios=%d alheios=%d)", ownA, foreignA, anon, ownB, foreignB)
	}
}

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
	valid := newSession(t, a.UserID, time.Hour, 8*time.Hour)
	expired := newSession(t, a.UserID, time.Millisecond, 8*time.Hour)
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

func assertCustomerIntact(t *testing.T, f tenantFixture) {
	t.Helper()
	err := inTenant(t, f, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		c, err := q.GetCustomer(ctx, f.CustomerID)
		if err != nil {
			return err
		}
		if strings.Contains(c.DisplayName, "invadido") {
			t.Errorf("cliente de %s foi alterado por outro tenant", f.TenantID)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("cliente de %s sumiu: %v", f.TenantID, err)
	}
}

func containsID(list []dbgen.Customer, id uuid.UUID) bool {
	for _, c := range list {
		if c.ID == id {
			return true
		}
	}
	return false
}

func ptr[T any](v T) *T { return &v }
