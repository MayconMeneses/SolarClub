package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/database"
)

// NewMember descreve um usuário a criar numa empresa com um papel de sistema.
type NewMember struct {
	Email       string
	DisplayName string
	Password    string
	RoleKey     string // chave de papel de sistema, ex.: owner, administrator, seller
}

// BootstrapResult devolve os IDs criados (sem segredos).
type BootstrapResult struct {
	TenantID      uuid.UUID
	UserIDs       []uuid.UUID
	MembershipIDs []uuid.UUID
}

// BootstrapTenant cria empresa e membros numa única transação, pelo papel de execução e com RLS ativa.
// Uso: cmd/bootstrap (ambientes de desenvolvimento/teste) e testes. Não existe rota HTTP para isto.
func BootstrapTenant(ctx context.Context, pool *pgxpool.Pool, hasher *authn.Hasher, tenantName string, members []NewMember) (BootstrapResult, error) {
	if len(members) == 0 || members[0].RoleKey != "owner" {
		return BootstrapResult{}, fmt.Errorf("bootstrap: o primeiro membro precisa ser owner")
	}
	hashes := make([]string, len(members))
	for i, m := range members {
		if err := authn.ValidatePolicy(m.Password); err != nil {
			return BootstrapResult{}, fmt.Errorf("bootstrap: membro %d: %w", i, err)
		}
		h, err := hasher.Hash(ctx, m.Password)
		if err != nil {
			return BootstrapResult{}, err
		}
		hashes[i] = h
	}
	res := BootstrapResult{TenantID: mustV7()}
	ownerID := mustV7()
	err := database.InTenantTx(ctx, pool, res.TenantID, ownerID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.CreateTenant(ctx, dbgen.CreateTenantParams{ID: res.TenantID, Name: tenantName, Timezone: "America/Sao_Paulo"}); err != nil {
			return err
		}
		for i, m := range members {
			userID := ownerID
			if i > 0 {
				userID = mustV7()
			}
			membershipID := mustV7()
			if err := q.CreateUser(ctx, dbgen.CreateUserParams{ID: userID, EmailNormalized: NormalizeEmail(m.Email),
				DisplayName: m.DisplayName, PasswordHash: &hashes[i], Status: "active"}); err != nil {
				return fmt.Errorf("criar usuário %d: %w", i, err)
			}
			if _, err := q.CreateMembership(ctx, dbgen.CreateMembershipParams{ID: membershipID, UserID: userID, Status: "active",
				InvitedByUserID: invitedBy(i, ownerID)}); err != nil {
				return err
			}
			role, err := q.GetSystemRoleByKey(ctx, m.RoleKey)
			if err != nil {
				return fmt.Errorf("papel %q: %w", m.RoleKey, err)
			}
			if _, err := q.AssignRole(ctx, dbgen.AssignRoleParams{ID: mustV7(), MembershipID: membershipID, RoleID: role.ID,
				ScopeType: "tenant", GrantedByUserID: &ownerID}); err != nil {
				return err
			}
			res.UserIDs = append(res.UserIDs, userID)
			res.MembershipIDs = append(res.MembershipIDs, membershipID)
		}
		return nil
	})
	return res, err
}

func invitedBy(i int, owner uuid.UUID) *uuid.UUID {
	if i == 0 {
		return nil
	}
	return &owner
}

func mustV7() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		panic(err) // só falha se o gerador do SO falhar
	}
	return id
}
