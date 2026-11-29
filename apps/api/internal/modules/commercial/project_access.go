package commercial

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/authorization"
)

// Acesso a projetos (docs/adr/0016). Separado do acesso comercial (authorize), que continua só com "tenant" e
// "self": quem tem escopo de projeto (engenharia, campo) segue negado no comercial e aqui enxerga só os projetos
// em que está vinculado (project_members).
type projAccess struct {
	membership uuid.UUID
	scope      authorization.Scope
}

func authorizeProject(ctx context.Context, q *dbgen.Queries, code string) (projAccess, error) {
	g, err := authorization.Load(ctx, q)
	if errors.Is(err, authorization.ErrNoActiveMembership) {
		return projAccess{}, errDenied
	}
	if err != nil {
		return projAccess{}, err
	}
	switch s := g.ScopeOf(code); s {
	case authorization.ScopeTenant, authorization.ScopeSelf, authorization.ScopeProject:
		return projAccess{membership: g.MembershipID, scope: s}, nil
	}
	return projAccess{}, errDenied
}

// filters devolve os filtros das consultas: empresa → nenhum; "self" (vendedor) → responsável pela oportunidade
// de origem; "project" → vínculo em project_members.
func (a projAccess) filters() (owner, member *uuid.UUID) {
	m := a.membership
	switch a.scope {
	case authorization.ScopeTenant:
		return nil, nil
	case authorization.ScopeSelf:
		return &m, nil
	}
	return nil, &m
}

// technical: escopo de projeto vê o projeto sem valores (H25, "R técnico" da matriz §5.4).
func (a projAccess) technical() bool { return a.scope == authorization.ScopeProject }
