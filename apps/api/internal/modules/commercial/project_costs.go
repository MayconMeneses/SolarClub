package commercial

import (
	"context"
	"net/http"

	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Custos do projeto (docs/adr/0018). Custo é valor: só escopo de empresa (proprietário, administrador, financeiro).
// A origem fica gravada e não muda; o estado só avança. As mesmas regras estão no gatilho project_costs_guard
// (migration 00020); aqui elas viram 409/422 com código.

const maxCostCents = 100_000_000_000

func (h *Handlers) listProjectCosts(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.cost.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.ProjectCostList
	err := h.inCosts(r, p, "project.cost.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		var err error
		out, err = loadCosts(ctx, q, id)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createProjectCost(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.ProjectCostCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.cost.create", ResourceType: "project_cost", ResourceID: &id}
	var out apitypes.ProjectCost
	err := h.inCosts(r, p, "project.cost.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		desc, err := costBasics(req.Description, string(req.Category), req.AmountCents)
		if err != nil {
			return err
		}
		if !req.Origin.Valid() {
			return invalidError{"origin", "invalid"}
		}
		ref, err := optionalText("origin_ref", req.OriginRef, 100)
		if err != nil {
			return err
		}
		if req.Origin != "manual" && ref == nil {
			return invalidError{"origin_ref", "required"}
		}
		if err := q.CostCreate(ctx, dbgen.CostCreateParams{ID: id, ProjectID: projectID, Description: desc,
			Category: string(req.Category), Origin: string(req.Origin), OriginRef: ref, AmountCents: req.AmountCents,
			CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = oneCost(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) updateProjectCost(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "costId")
	if !ok {
		return
	}
	var req apitypes.ProjectCostUpdate
	if !decodeFull(w, r, &req, "version", "description", "category", "amount_cents", "status", "paid_on") {
		return
	}
	ev := audit.Event{Action: "project.cost.update", ResourceType: "project_cost", ResourceID: &id}
	var out apitypes.ProjectCost
	err := h.inCosts(r, p, "project.cost.write", projectID, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		cur, err := q.CostLock(ctx, dbgen.CostLockParams{ProjectID: projectID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if int(cur.Version) != req.Version {
			return conflictError{"version_conflict", "O custo foi alterado por outra pessoa. Recarregue e tente de novo."}
		}
		if cur.Status == "paid" || cur.Status == "cancelled" {
			return conflictError{"cost_closed", "Custo pago ou cancelado não pode ser alterado"}
		}
		desc, err := costBasics(req.Description, string(req.Category), req.AmountCents)
		if err != nil {
			return err
		}
		next := string(req.Status)
		if !req.Status.Valid() {
			return invalidError{"status", "invalid"}
		}
		if !costTransition(cur.Status, next) {
			return conflictError{"invalid_transition", "O custo só avança: estimado, comprometido, pago (ou cancelado)"}
		}
		if cur.Status != "estimated" {
			old, err := oneCost(ctx, q, projectID, id)
			if err != nil {
				return err
			}
			if old.AmountCents != req.AmountCents || old.Description != desc || string(old.Category) != string(req.Category) {
				return conflictError{"invalid_transition", "Custo comprometido não muda de valor, descrição ou categoria"}
			}
		}
		paid := pgDate(req.PaidOn)
		if next == "paid" {
			if !paid.Valid {
				return invalidError{"paid_on", "required"}
			}
			today, err := q.TenantToday(ctx)
			if err != nil {
				return err
			}
			if paid.Time.After(today.Time) {
				return invalidError{"paid_on", "future"}
			}
		} else {
			paid = pgDate(nil) // data de pagamento só existe no estado pago
		}
		n, err := q.CostUpdate(ctx, dbgen.CostUpdateParams{Description: desc, Category: string(req.Category),
			AmountCents: req.AmountCents, Status: next, PaidOn: paid, ID: id, ExpectedVersion: cur.Version})
		if err != nil {
			return err
		}
		if n != 1 {
			return conflictError{"version_conflict", "O custo foi alterado por outra pessoa. Recarregue e tente de novo."}
		}
		if out, err = oneCost(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// inCosts exige o código com escopo de empresa (H30): vendedor e escopo de projeto recebem 403, mesmo vendo o projeto.
func (h *Handlers) inCosts(r *http.Request, p *authn.Principal, code string, id uuid.UUID,
	fn func(context.Context, *dbgen.Queries, projAccess) error) error {
	return database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, code)
		if err != nil {
			return err
		}
		if a.scope != authorization.ScopeTenant {
			return errDenied
		}
		if err := reachProject(ctx, q, a, id); err != nil {
			return err
		}
		return fn(ctx, q, a)
	})
}

func costBasics(description, category string, amount int64) (string, error) {
	desc, err := requiredText("description", description, 200)
	if err != nil {
		return "", err
	}
	if !apitypes.CostCategory(category).Valid() {
		return "", invalidError{"category", "invalid"}
	}
	if amount < 1 || amount > maxCostCents {
		return "", invalidError{"amount_cents", "out_of_range"}
	}
	return desc, nil
}

// costTransition: estimated → committed | cancelled; committed → paid | cancelled; o mesmo estado sempre vale.
func costTransition(from, to string) bool {
	switch {
	case from == to:
		return true
	case from == "estimated":
		return to == "committed" || to == "cancelled"
	case from == "committed":
		return to == "paid" || to == "cancelled"
	}
	return false
}

func loadCosts(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID) (apitypes.ProjectCostList, error) {
	out := apitypes.ProjectCostList{Items: []apitypes.ProjectCost{}}
	items, err := costItems(ctx, q, projectID, nil)
	if err != nil {
		return out, err
	}
	t, err := q.CostTotals(ctx, projectID)
	if err != nil {
		return out, err
	}
	j, err := q.PrjGet(ctx, dbgen.PrjGetParams{ID: projectID})
	if err != nil {
		return out, err
	}
	out.Items = items
	out.Totals = apitypes.ProjectCostTotals{EstimatedCents: t.EstimatedCents, CommittedCents: t.CommittedCents,
		PaidCents: t.PaidCents, SoldCents: j.TotalCents}
	return out, nil
}

func costItems(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID, only *uuid.UUID) ([]apitypes.ProjectCost, error) {
	rows, err := q.CostList(ctx, dbgen.CostListParams{ProjectID: projectID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.ProjectCost, 0, len(rows))
	for _, c := range rows {
		out = append(out, apitypes.ProjectCost{Id: c.ID, Description: c.Description, Category: apitypes.CostCategory(c.Category),
			Origin: apitypes.CostOrigin(c.Origin), OriginRef: c.OriginRef, AmountCents: c.AmountCents,
			Status: apitypes.CostStatus(c.Status), PaidOn: apiDate(c.PaidOn), CommittedAt: c.CommittedAt, ClosedAt: c.ClosedAt,
			Version: int(c.Version), CreatedByName: c.CreatedByName, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt})
	}
	return out, nil
}

func oneCost(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID) (apitypes.ProjectCost, error) {
	list, err := costItems(ctx, q, projectID, &id)
	if err != nil {
		return apitypes.ProjectCost{}, err
	}
	if len(list) != 1 {
		return apitypes.ProjectCost{}, errNotFound
	}
	return list[0], nil
}
