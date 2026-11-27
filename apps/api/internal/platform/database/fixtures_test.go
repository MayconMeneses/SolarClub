package database_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
)

// tenantFixture é uma empresa sintética com um usuário Owner e um cliente.
type tenantFixture struct {
	TenantID     uuid.UUID
	UserID       uuid.UUID
	MembershipID uuid.UUID
	CustomerID   uuid.UUID
	ContactID    uuid.UUID
	CustomRoleID uuid.UUID
	AuditID      uuid.UUID
}

func newID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// newTenant cria tudo pelo papel de execução, pelo mesmo caminho que a aplicação usará.
func newTenant(t *testing.T, name string) tenantFixture {
	t.Helper()
	ctx := t.Context()
	f := tenantFixture{TenantID: newID(t), UserID: newID(t), MembershipID: newID(t),
		CustomerID: newID(t), ContactID: newID(t), CustomRoleID: newID(t), AuditID: newID(t)}
	email := "owner+" + f.UserID.String() + "@exemplo.test"

	err := database.InTenantTx(ctx, appPool, f.TenantID, f.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.CreateTenant(ctx, dbgen.CreateTenantParams{ID: f.TenantID, Name: name, Timezone: "America/Sao_Paulo"}); err != nil {
			return err
		}
		if err := q.CreateUser(ctx, dbgen.CreateUserParams{ID: f.UserID, EmailNormalized: email, DisplayName: "Owner " + name, Status: "active"}); err != nil {
			return err
		}
		if _, err := q.CreateMembership(ctx, dbgen.CreateMembershipParams{ID: f.MembershipID, UserID: f.UserID, Status: "active"}); err != nil {
			return err
		}
		owner, err := q.GetSystemRoleByKey(ctx, "owner")
		if err != nil {
			return err
		}
		if _, err := q.AssignRole(ctx, dbgen.AssignRoleParams{ID: newID(t), MembershipID: f.MembershipID, RoleID: owner.ID, ScopeType: "tenant"}); err != nil {
			return err
		}
		if _, err := q.CreateTenantRole(ctx, dbgen.CreateTenantRoleParams{ID: f.CustomRoleID, Key: "custom_viewer", Name: "Visualizador " + name}); err != nil {
			return err
		}
		if _, err := q.CreateCustomer(ctx, dbgen.CreateCustomerParams{ID: f.CustomerID, Kind: "company", DisplayName: "Cliente de " + name, OwnerMembershipID: &f.MembershipID}); err != nil {
			return err
		}
		if _, err := q.CreateContact(ctx, dbgen.CreateContactParams{ID: f.ContactID, CustomerID: f.CustomerID, Name: "Contato " + name}); err != nil {
			return err
		}
		if _, err := q.InsertAuditEvent(ctx, dbgen.InsertAuditEventParams{ID: f.AuditID, ActorType: "user", ActorUserID: &f.UserID,
			Action: "customer.record.create", ResourceType: "customer", ResourceID: &f.CustomerID, Outcome: "success", Metadata: []byte(`{}`)}); err != nil {
			return err
		}
		_, err = q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: newID(t), EventType: "customer.record.created",
			AggregateType: "customer", AggregateID: f.CustomerID, Payload: []byte(`{}`)})
		return err
	})
	if err != nil {
		t.Fatalf("criar tenant sintético %q: %v", name, err)
	}
	return f
}

// newSession cria uma sessão para o usuário e devolve o hash do token (o token real nunca vai ao banco).
func newSession(t *testing.T, userID uuid.UUID, activeTenant *uuid.UUID, idle, absolute time.Duration) []byte {
	t.Helper()
	token := newID(t).String() + newID(t).String()
	sum := sha256.Sum256([]byte(token))
	now := time.Now()
	err := database.InUserTx(t.Context(), appPool, userID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		_, err := q.CreateSession(ctx, dbgen.CreateSessionParams{ID: newID(t), TokenHash: sum[:], ActiveTenantID: activeTenant,
			IdleExpiresAt: now.Add(idle), AbsoluteExpiresAt: now.Add(absolute)})
		return err
	})
	if err != nil {
		t.Fatalf("criar sessão: %v", err)
	}
	return sum[:]
}

func requireSQLState(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("esperava erro PostgreSQL %s, veio: %v", code, err)
	}
	if pgErr.Code != code {
		t.Fatalf("esperava SQLSTATE %s, veio %s: %s", code, pgErr.Code, pgErr.Message)
	}
}

// inTenant é um atalho para testes: executa fn no contexto do tenant/usuário do fixture.
func inTenant(t *testing.T, f tenantFixture, fn database.TxFunc) error {
	t.Helper()
	return database.InTenantTx(t.Context(), appPool, f.TenantID, f.UserID, fn)
}
