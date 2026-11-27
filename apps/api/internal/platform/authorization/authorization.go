// Package authorization decide permissões no backend, negando por padrão (Especificação Técnica §5.2).
// A interface pode esconder botões; quem decide é este pacote, em cada operação.
package authorization

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
)

// Scope em ordem crescente de abrangência.
type Scope int

const (
	ScopeNone Scope = iota
	ScopeSelf
	ScopeShared  // shared_resource
	ScopeProject // project e team ficam no mesmo nível até existirem equipes/projetos
	ScopeTenant
)

func parseScope(s string) Scope {
	switch s {
	case "self":
		return ScopeSelf
	case "shared_resource":
		return ScopeShared
	case "project", "team":
		return ScopeProject
	case "tenant":
		return ScopeTenant
	}
	return ScopeNone
}

// assignmentScope converte o scope_type da atribuição (tenant, team, project, shared_resource).
func assignmentScope(t string) Scope {
	switch t {
	case "tenant":
		return ScopeTenant
	case "team", "project":
		return ScopeProject
	case "shared_resource":
		return ScopeShared
	}
	return ScopeNone
}

// ErrNoActiveMembership: o usuário não é (mais) membro ativo da empresa do contexto.
var ErrNoActiveMembership = errors.New("authorization: sem membership ativo na empresa")

// Grant é uma permissão efetiva com o escopo de origem.
type Grant struct {
	Code  string
	Scope string
}

// Grants guarda o escopo mais amplo concedido para cada código.
type Grants struct {
	MembershipID uuid.UUID
	byCode       map[string]Scope
	list         []Grant
}

// Load lê membership e permissões efetivas dentro da transação de tenant (RLS ativa).
func Load(ctx context.Context, q *dbgen.Queries) (Grants, error) {
	m, err := q.GetMyActiveMembership(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grants{}, ErrNoActiveMembership
	}
	if err != nil {
		return Grants{}, err
	}
	rows, err := q.ListEffectivePermissions(ctx, m.ID)
	if err != nil {
		return Grants{}, err
	}
	g := Grants{MembershipID: m.ID, byCode: map[string]Scope{}}
	for _, r := range rows {
		// Escopo efetivo = o mais restrito entre o da concessão e o da atribuição: um administrador
		// atribuído a um só projeto não ganha alcance de empresa inteira.
		s := min(parseScope(r.Scope), assignmentScope(r.ScopeType))
		if s > g.byCode[r.PermissionCode] {
			if _, seen := g.byCode[r.PermissionCode]; !seen {
				g.list = append(g.list, Grant{Code: r.PermissionCode})
			}
			g.byCode[r.PermissionCode] = s
		}
	}
	for i := range g.list {
		g.list[i].Scope = scopeName(g.byCode[g.list[i].Code])
	}
	return g, nil
}

// Allows: concedido com escopo pelo menos tão amplo quanto min. Código desconhecido → false.
func (g Grants) Allows(code string, min Scope) bool {
	return min > ScopeNone && g.byCode[code] >= min
}

// ScopeOf devolve o escopo efetivo concedido para o código (ScopeNone se não houver).
func (g Grants) ScopeOf(code string) Scope { return g.byCode[code] }

// List devolve as permissões efetivas (para SessionInfo).
func (g Grants) List() []Grant { return g.list }

func scopeName(s Scope) string {
	switch s {
	case ScopeSelf:
		return "self"
	case ScopeShared:
		return "shared_resource"
	case ScopeProject:
		return "project"
	case ScopeTenant:
		return "tenant"
	}
	return ""
}
