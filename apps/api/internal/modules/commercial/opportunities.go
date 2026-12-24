package commercial

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

func (h *Handlers) listOpportunities(w http.ResponseWriter, r *http.Request) {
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
	customer, ok := queryUUID(w, r, "customer_id")
	if !ok {
		return
	}
	var stage *string
	if v := r.URL.Query().Get("stage"); v != "" {
		if !validStage(v) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
				httpserver.FieldError{Field: "stage", Code: "invalid"})
			return
		}
		stage = &v
	}
	ev := audit.Event{Action: "opportunity.record.list", ResourceType: "opportunity"}
	out := apitypes.OpportunityPage{Items: []apitypes.Opportunity{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.read")
		if err != nil {
			return err
		}
		rows, err := q.CrmListOpportunities(ctx, dbgen.CrmListOpportunitiesParams{Owner: a.owner(), Stage: stage,
			CustomerID: customer, Search: search, AfterID: after, PageSize: int32(limit + 1)})
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			next := rows[limit-1].ID
			out.NextCursor = &next
		}
		for _, o := range rows {
			out.Items = append(out.Items, opportunityDTO(dbgen.CrmGetOpportunityRow(o)))
		}
		return nil
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createOpportunity(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	var req apitypes.OpportunityCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "opportunity.record.create", ResourceType: "opportunity", ResourceID: &id}
	var out apitypes.Opportunity
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.write")
		if err != nil {
			return err
		}
		// O cliente precisa estar no alcance de quem cadastra (vendedor: cliente dele).
		ca, err := authorize(ctx, q, "customer.record.read")
		if err != nil {
			return err
		}
		if _, err := reachCustomer(ctx, q, ca, req.CustomerId); err != nil {
			return invalidError{"customer_id", "not_found"}
		}
		title, err := requiredText("title", req.Title, 200)
		if err != nil {
			return err
		}
		next, err := optionalText("next_action", req.NextAction, 300)
		if err != nil {
			return err
		}
		owner := a.membership
		if req.OwnerMembershipId != nil {
			if owner, err = chooseOwner(ctx, q, a, *req.OwnerMembershipId); err != nil {
				return err
			}
		}
		if _, err := q.CrmCreateOpportunity(ctx, dbgen.CrmCreateOpportunityParams{ID: id, CustomerID: req.CustomerId,
			OwnerMembershipID: owner, Title: title, EstimatedValueCents: req.EstimatedValueCents, NextAction: next,
			NextActionDue: pgDate(req.NextActionDue)}); err != nil {
			return err
		}
		o, err := q.CrmGetOpportunity(ctx, dbgen.CrmGetOpportunityParams{ID: id})
		out = opportunityDTO(o)
		if err != nil {
			return err
		}
		if err := logEvent(ctx, q, id, &a.membership, timelineEvent{kind: "created"}); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) getOpportunity(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "opportunity.record.read", ResourceType: "opportunity", ResourceID: &id}
	var out apitypes.Opportunity
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.read")
		if err != nil {
			return err
		}
		o, err := reachOpportunity(ctx, q, a, id)
		out = opportunityDTO(o)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) updateOpportunity(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	var req apitypes.OpportunityUpdate
	if !decodeFull(w, r, &req, "version", "title", "stage", "owner_membership_id", "estimated_value_cents",
		"next_action", "next_action_due", "lost_reason") {
		return
	}
	ev := audit.Event{Action: "opportunity.record.update", ResourceType: "opportunity", ResourceID: &id}
	var out apitypes.Opportunity
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.write")
		if err != nil {
			return err
		}
		cur, err := q.CrmLockOpportunity(ctx, dbgen.CrmLockOpportunityParams{ID: id, Owner: a.owner()})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if int(cur.Version) != req.Version {
			return conflictError{"version_conflict", "A oportunidade foi alterada por outra pessoa. Recarregue e tente de novo."}
		}
		if closedStage(cur.Stage) {
			return conflictError{"opportunity_closed", "Oportunidade fechada não pode ser alterada"}
		}
		params, err := opportunityChanges(ctx, q, a, cur, req)
		if err != nil {
			return err
		}
		n, err := q.CrmUpdateOpportunity(ctx, params)
		if err != nil {
			return err
		}
		if n != 1 {
			return conflictError{"version_conflict", "A oportunidade foi alterada por outra pessoa. Recarregue e tente de novo."}
		}
		if params.Stage != cur.Stage {
			if err := logEvent(ctx, q, id, &a.membership, timelineEvent{kind: "stage_changed", from: &cur.Stage, to: &params.Stage}); err != nil {
				return err
			}
		}
		if params.OwnerMembershipID != cur.OwnerMembershipID {
			name, err := q.CrmMemberName(ctx, params.OwnerMembershipID)
			if err != nil {
				return err
			}
			if err := logEvent(ctx, q, id, &a.membership, timelineEvent{kind: "owner_changed", to: &name}); err != nil {
				return err
			}
		}
		o, err := q.CrmGetOpportunity(ctx, dbgen.CrmGetOpportunityParams{ID: id})
		out = opportunityDTO(o)
		if err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// opportunityChanges valida o novo estado (H4): "won" só pelo aceite; "lost" exige motivo.
func opportunityChanges(ctx context.Context, q *dbgen.Queries, a access, cur dbgen.CrmLockOpportunityRow,
	req apitypes.OpportunityUpdate) (dbgen.CrmUpdateOpportunityParams, error) {
	var none dbgen.CrmUpdateOpportunityParams
	stage := string(req.Stage)
	switch {
	case !validStage(stage):
		return none, invalidError{"stage", "invalid"}
	case stage == "won":
		return none, invalidError{"stage", "won_requires_acceptance"}
	}
	title, err := requiredText("title", req.Title, 200)
	if err != nil {
		return none, err
	}
	next, err := optionalText("next_action", req.NextAction, 300)
	if err != nil {
		return none, err
	}
	var reason *string
	if stage == "lost" {
		if reason, err = optionalText("lost_reason", req.LostReason, 500); err != nil {
			return none, err
		}
		if reason == nil {
			return none, invalidError{"lost_reason", "required"}
		}
	}
	if req.EstimatedValueCents != nil && *req.EstimatedValueCents < 0 {
		return none, invalidError{"estimated_value_cents", "negative"}
	}
	owner := cur.OwnerMembershipID
	if req.OwnerMembershipId != owner {
		if owner, err = chooseOwner(ctx, q, a, req.OwnerMembershipId); err != nil {
			return none, err
		}
	}
	return dbgen.CrmUpdateOpportunityParams{Title: title, Stage: stage, OwnerMembershipID: owner,
		EstimatedValueCents: req.EstimatedValueCents, NextAction: next, NextActionDue: pgDate(req.NextActionDue),
		LostReason: reason, ID: cur.ID, ExpectedVersion: cur.Version}, nil
}

// reachOpportunity devolve a oportunidade no alcance de quem pede; fora dele → errNotFound.
func reachOpportunity(ctx context.Context, q *dbgen.Queries, a access, id uuid.UUID) (dbgen.CrmGetOpportunityRow, error) {
	o, err := q.CrmGetOpportunity(ctx, dbgen.CrmGetOpportunityParams{ID: id, Owner: a.owner()})
	if errors.Is(err, pgx.ErrNoRows) {
		return o, errNotFound
	}
	return o, err
}

func validStage(s string) bool { return apitypes.OpportunityStage(s).Valid() }

func closedStage(s string) bool { return s == "won" || s == "lost" }

func pgDate(d *openapi_types.Date) pgtype.Date {
	if d == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: d.Time, Valid: true}
}

func apiDate(d pgtype.Date) *openapi_types.Date {
	if !d.Valid {
		return nil
	}
	return &openapi_types.Date{Time: d.Time}
}

func opportunityDTO(o dbgen.CrmGetOpportunityRow) apitypes.Opportunity {
	return apitypes.Opportunity{Id: o.ID, CustomerId: o.CustomerID, CustomerName: o.CustomerName,
		OwnerMembershipId: o.OwnerMembershipID, OwnerName: o.OwnerName, Title: o.Title,
		Stage: apitypes.OpportunityStage(o.Stage), EstimatedValueCents: o.EstimatedValueCents, NextAction: o.NextAction,
		NextActionDue: apiDate(o.NextActionDue), NextActionOverdue: o.NextActionOverdue, LostReason: o.LostReason, ClosedAt: o.ClosedAt,
		Version: int(o.Version), CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt}
}
