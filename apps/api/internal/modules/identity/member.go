package identity

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
)

// AddExistingUser dá a um usuário já cadastrado um membership ativo com papel de sistema.
// Uso: seeds de desenvolvimento/teste. O fluxo real (convite por e-mail) depende do provedor adiado.
func AddExistingUser(ctx context.Context, pool *pgxpool.Pool, tenantID, actorID, userID uuid.UUID, roleKey string) (uuid.UUID, error) {
	membershipID := mustV7()
	err := database.InTenantTx(ctx, pool, tenantID, actorID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.CreateMembership(ctx, dbgen.CreateMembershipParams{ID: membershipID, UserID: userID, Status: "active", InvitedByUserID: &actorID}); err != nil {
			return err
		}
		role, err := q.GetSystemRoleByKey(ctx, roleKey)
		if err != nil {
			return err
		}
		_, err = q.AssignRole(ctx, dbgen.AssignRoleParams{ID: mustV7(), MembershipID: membershipID, RoleID: role.ID, ScopeType: "tenant", GrantedByUserID: &actorID})
		return err
	})
	return membershipID, err
}
