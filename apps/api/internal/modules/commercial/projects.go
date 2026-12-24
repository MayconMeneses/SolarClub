package commercial

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Leitura de projetos e vínculos (docs/adr/0016). Acesso por projAccess: empresa, vendedor (pela venda) ou
// vínculo ao projeto; escopo de projeto vê sem valores (H25).

func (h *Handlers) listProjects(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	limit, after, ok := page(w, r)
	if !ok {
		return
	}
	search, ok := searchParam(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.record.list", ResourceType: "project"}
	out := apitypes.ProjectPage{Items: []apitypes.Project{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "project.record.read")
		if err != nil {
			return err
		}
		owner, member := a.filters()
		rows, err := q.PrjList(ctx, dbgen.PrjListParams{Owner: owner, Member: member, Search: search, AfterID: after, PageSize: int32(limit + 1)})
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			next := rows[limit-1].ID
			out.NextCursor = &next
		}
		for _, j := range rows {
			out.Items = append(out.Items, projectDTO(dbgen.PrjGetRow(j), nil, a.technical()))
		}
		return nil
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) getProject(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.record.read", ResourceType: "project", ResourceID: &id}
	var out apitypes.Project
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "project.record.read")
		if err != nil {
			return err
		}
		owner, member := a.filters()
		out, err = loadProject(ctx, q, owner, member, a.technical(), id)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) listProjectMembers(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.member.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.ProjectMemberList
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "project.record.read")
		if err != nil {
			return err
		}
		if err := reachProject(ctx, q, a, id); err != nil {
			return err
		}
		out, err = loadMembers(ctx, q, id)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) addProjectMember(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.ProjectMemberAdd
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	ev := audit.Event{Action: "project.member.add", ResourceType: "project", ResourceID: &id}
	var out apitypes.ProjectMemberList
	err := h.manageMembers(r, p, id, func(ctx context.Context, q *dbgen.Queries, a access) error {
		active, err := q.CrmIsActiveMember(ctx, req.MembershipId)
		if err != nil {
			return err
		}
		if !active {
			return invalidError{"membership_id", "not_active_member"}
		}
		if _, err := q.PrjAddMember(ctx, dbgen.PrjAddMemberParams{ID: mustV7(), ProjectID: id, MembershipID: req.MembershipId,
			AddedByMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = loadMembers(ctx, q, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) removeProjectMember(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	member, ok := pathUUID(w, r, "membershipId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.member.remove", ResourceType: "project", ResourceID: &id}
	err := h.manageMembers(r, p, id, func(ctx context.Context, q *dbgen.Queries, _ access) error {
		// Quem está na equipe de uma instalação em andamento sai da equipe antes (ADR 0023).
		assigned, err := q.InstMemberAssignedActive(ctx, dbgen.InstMemberAssignedActiveParams{ProjectID: id, MembershipID: member})
		if err != nil {
			return err
		}
		if assigned {
			return conflictError{"member_assigned", "Tire a pessoa da equipe da instalação antes de desvinculá-la do projeto."}
		}
		// Responsável por chamado ativo ou técnico de ordem de serviço aberta que perderia o acesso (ADR 0026/0027).
		ticket, err := q.TicketMemberAssignedActive(ctx, dbgen.TicketMemberAssignedActiveParams{ProjectID: id, MembershipID: &member})
		if err != nil {
			return err
		}
		if ticket {
			return conflictError{"member_assigned", "Passe os chamados ativos e as ordens de serviço abertas desta pessoa para outra antes de desvinculá-la do projeto."}
		}
		n, err := q.PrjRemoveMember(ctx, dbgen.PrjRemoveMemberParams{ProjectID: id, MembershipID: member})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { w.WriteHeader(http.StatusNoContent) })
}

// manageMembers: vincular e desvincular exigem project.member.manage com escopo de empresa (H24).
func (h *Handlers) manageMembers(r *http.Request, p *authn.Principal, id uuid.UUID, fn func(context.Context, *dbgen.Queries, access) error) error {
	return database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "project.member.manage")
		if err != nil {
			return err
		}
		if !a.tenantWide() {
			return errDenied
		}
		if _, err := q.PrjGet(ctx, dbgen.PrjGetParams{ID: id}); errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return err
		}
		return fn(ctx, q, a)
	})
}

func reachProject(ctx context.Context, q *dbgen.Queries, a projAccess, id uuid.UUID) error {
	owner, member := a.filters()
	_, err := q.PrjGet(ctx, dbgen.PrjGetParams{ID: id, Owner: owner, Member: member})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	return err
}

func loadMembers(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (apitypes.ProjectMemberList, error) {
	rows, err := q.PrjMembers(ctx, id)
	out := apitypes.ProjectMemberList{Items: make([]apitypes.ProjectMember, 0, len(rows))}
	for _, m := range rows {
		out.Items = append(out.Items, apitypes.ProjectMember{MembershipId: m.MembershipID, DisplayName: m.DisplayName, CreatedAt: m.CreatedAt})
	}
	return out, err
}

func loadProject(ctx context.Context, q *dbgen.Queries, owner, member *uuid.UUID, technical bool, id uuid.UUID) (apitypes.Project, error) {
	j, err := q.PrjGet(ctx, dbgen.PrjGetParams{ID: id, Owner: owner, Member: member})
	if errors.Is(err, pgx.ErrNoRows) {
		return apitypes.Project{}, errNotFound
	}
	if err != nil {
		return apitypes.Project{}, err
	}
	rows, err := q.PrjListItems(ctx, id)
	if err != nil {
		return apitypes.Project{}, err
	}
	items := make([]apitypes.ProjectItem, 0, len(rows))
	for _, it := range rows {
		item := apitypes.ProjectItem{Position: int(it.Position), Description: it.Description, Quantity: it.Quantity, Unit: it.Unit}
		if !technical {
			item.UnitPriceCents, item.TotalCents = ptr(it.UnitPriceCents), ptr(it.TotalCents)
		}
		items = append(items, item)
	}
	return projectDTO(j, items, technical), nil
}

func projectDTO(j dbgen.PrjGetRow, items []apitypes.ProjectItem, technical bool) apitypes.Project {
	if items == nil {
		items = []apitypes.ProjectItem{}
	}
	out := apitypes.Project{Id: j.ID, Code: j.Code, Name: j.Name, Status: apitypes.ProjectStatus(j.Status),
		CustomerId: j.CustomerID, CustomerName: j.CustomerName, OpportunityId: j.OpportunityID, ProposalId: j.ProposalID,
		ProposalCode: j.ProposalCode, ProposalVersionNumber: int(j.ProposalVersionNumber), Items: items, CreatedAt: j.CreatedAt}
	if !technical {
		out.TotalCents = ptr(j.TotalCents)
	}
	if j.InstallationStatus != "" {
		out.InstallationStatus = ptr(apitypes.InstallationStatus(j.InstallationStatus))
	}
	return out
}
