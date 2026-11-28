package commercial

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// acceptProposalVersion registra o aceite e cria o projeto na mesma transação (ADR 0011 H12): versão aceita,
// oportunidade ganha, projeto com cópia dos itens e do total, auditoria e outbox. Idempotente por versão.
func (h *Handlers) acceptProposalVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, number, ok := versionPath(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "proposal.acceptance.record", ResourceType: "proposal", ResourceID: &id}
	var out apitypes.Project
	status := http.StatusCreated
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "proposal.acceptance.record")
		if err != nil {
			return err
		}
		prop, err := reachProposal(ctx, q, a, id)
		if err != nil {
			return err
		}
		// Bloqueios na mesma ordem das versões novas (proposta → versão → oportunidade): aceites simultâneos
		// esperam um pelo outro e o segundo encontra a versão já aceita.
		if _, err := q.PropLock(ctx, id); err != nil {
			return err
		}
		v, err := q.PropLockVersion(ctx, dbgen.PropLockVersionParams{ProposalID: id, Number: number})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if v.Status == "accepted" {
			projectID, err := q.PrjIDByVersion(ctx, v.ID)
			if err != nil {
				return err
			}
			status = http.StatusOK
			out, err = loadProject(ctx, q, a, projectID)
			return err
		}
		if v.Status != "sent" {
			return conflictError{"version_not_sent", "Só versão enviada pode ser aceita"}
		}
		opp, err := q.CrmLockOpportunity(ctx, dbgen.CrmLockOpportunityParams{ID: prop.OpportunityID})
		if err != nil {
			return err
		}
		if closedStage(opp.Stage) {
			return conflictError{"opportunity_closed", "A oportunidade já está fechada"}
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return err
		}
		if v.ValidUntil.Time.Before(today.Time) {
			return conflictError{"proposal_expired", "A validade desta versão já venceu. Envie uma versão nova."}
		}
		projectID, err := createProject(ctx, q, a, prop, v)
		if err != nil {
			return err
		}
		if out, err = loadProject(ctx, q, a, projectID); err != nil {
			return err
		}
		label := fmt.Sprintf("%s v%d", prop.Code, v.Number)
		if err := logEvent(ctx, q, prop.OpportunityID, &a.membership, timelineEvent{kind: "proposal_accepted", refID: &prop.ID, label: &label}); err != nil {
			return err
		}
		if err := logEvent(ctx, q, prop.OpportunityID, &a.membership, timelineEvent{kind: "project_created", refID: &projectID, label: &out.Code}); err != nil {
			return err
		}
		if err := success(ctx, q, p, ev); err != nil {
			return err
		}
		return success(ctx, q, p, audit.Event{Action: "project.record.create", ResourceType: "project", ResourceID: &projectID})
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, status, out) })
}

func createProject(ctx context.Context, q *dbgen.Queries, a access, prop dbgen.PropGetRow, v dbgen.PropLockVersionRow) (uuid.UUID, error) {
	if err := q.PropAccept(ctx, v.ID); err != nil {
		return uuid.Nil, err
	}
	if err := q.CrmMarkWon(ctx, prop.OpportunityID); err != nil {
		return uuid.Nil, err
	}
	won := "won"
	if err := logEvent(ctx, q, prop.OpportunityID, &a.membership, timelineEvent{kind: "stage_changed", from: &prop.OpportunityStage, to: &won}); err != nil {
		return uuid.Nil, err
	}
	n, err := q.NextCounter(ctx, "project")
	if err != nil {
		return uuid.Nil, err
	}
	projectID := mustV7()
	if err := q.PrjCreate(ctx, dbgen.PrjCreateParams{ID: projectID, Code: fmt.Sprintf("PRJ-%06d", n), Name: prop.OpportunityTitle,
		CustomerID: prop.CustomerID, OpportunityID: prop.OpportunityID, ProposalID: prop.ID, ProposalVersionID: v.ID,
		TotalCents: v.TotalCents, CreatedByMembershipID: a.membership}); err != nil {
		return uuid.Nil, err
	}
	if err := q.PrjCopyItems(ctx, dbgen.PrjCopyItemsParams{ProjectID: projectID, VersionID: v.ID}); err != nil {
		return uuid.Nil, err
	}
	// Aviso para integrações futuras; não vai para o SSE nesta fase (ADR 0011: filtro só por permissão).
	_, err = q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: mustV7(), EventType: "project.created",
		AggregateType: "project", AggregateID: projectID, Payload: []byte(`{}`)})
	return projectID, err
}

func (h *Handlers) listProjects(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	limit, after, ok := page(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.record.list", ResourceType: "project"}
	out := apitypes.ProjectPage{Items: []apitypes.Project{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "project.record.read")
		if err != nil {
			return err
		}
		rows, err := q.PrjList(ctx, dbgen.PrjListParams{Owner: a.owner(), AfterID: after, PageSize: int32(limit + 1)})
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			next := rows[limit-1].ID
			out.NextCursor = &next
		}
		for _, j := range rows {
			out.Items = append(out.Items, projectDTO(dbgen.PrjGetRow(j), nil))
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
		a, err := authorize(ctx, q, "project.record.read")
		if err != nil {
			return err
		}
		out, err = loadProject(ctx, q, a, id)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func loadProject(ctx context.Context, q *dbgen.Queries, a access, id uuid.UUID) (apitypes.Project, error) {
	j, err := q.PrjGet(ctx, dbgen.PrjGetParams{ID: id, Owner: a.owner()})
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
		items = append(items, apitypes.ProjectItem{Position: int(it.Position), Description: it.Description, Quantity: it.Quantity,
			Unit: it.Unit, UnitPriceCents: it.UnitPriceCents, TotalCents: it.TotalCents})
	}
	return projectDTO(j, items), nil
}

func projectDTO(j dbgen.PrjGetRow, items []apitypes.ProjectItem) apitypes.Project {
	if items == nil {
		items = []apitypes.ProjectItem{}
	}
	return apitypes.Project{Id: j.ID, Code: j.Code, Name: j.Name, Status: apitypes.ProjectStatus(j.Status),
		CustomerId: j.CustomerID, CustomerName: j.CustomerName, OpportunityId: j.OpportunityID, ProposalId: j.ProposalID,
		ProposalCode: j.ProposalCode, ProposalVersionNumber: int(j.ProposalVersionNumber), TotalCents: j.TotalCents,
		Items: items, CreatedAt: j.CreatedAt}
}
