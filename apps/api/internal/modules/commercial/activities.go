package commercial

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

func (h *Handlers) listActivities(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "opportunity.activity.list", ResourceType: "opportunity", ResourceID: &id}
	out := apitypes.ActivityList{Items: []apitypes.Activity{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.read")
		if err != nil {
			return err
		}
		if _, err := reachOpportunity(ctx, q, a, id); err != nil {
			return err
		}
		rows, err := q.CrmListActivities(ctx, id)
		for _, x := range rows {
			out.Items = append(out.Items, apitypes.Activity{Id: x.ID, Kind: apitypes.ActivityKind(x.Kind), Body: x.Body,
				OccurredAt: x.OccurredAt, CreatedAt: x.CreatedAt, AuthorMembershipId: x.AuthorMembershipID, AuthorName: x.AuthorName})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createActivity(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	oppID, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	var req apitypes.ActivityCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "opportunity.activity.create", ResourceType: "opportunity_activity", ResourceID: &id}
	var out apitypes.Activity
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.write")
		if err != nil {
			return err
		}
		if _, err := reachOpportunity(ctx, q, a, oppID); err != nil {
			return err
		}
		if !req.Kind.Valid() {
			return invalidError{"kind", "invalid"}
		}
		body, err := requiredText("body", req.Body, 4000)
		if err != nil {
			return err
		}
		occurred := time.Now().UTC()
		if req.OccurredAt != nil {
			// Registro do que aconteceu: não aceita data no futuro (margem de relógio de 5 min).
			if req.OccurredAt.After(occurred.Add(5 * time.Minute)) {
				return invalidError{"occurred_at", "in_future"}
			}
			occurred = *req.OccurredAt
		}
		row, err := q.CrmInsertActivity(ctx, dbgen.CrmInsertActivityParams{ID: id, OpportunityID: oppID,
			AuthorMembershipID: a.membership, Kind: string(req.Kind), Body: body, OccurredAt: occurred})
		if err != nil {
			return err
		}
		out = apitypes.Activity{Id: row.ID, Kind: req.Kind, Body: body, OccurredAt: occurred, CreatedAt: row.CreatedAt,
			AuthorMembershipId: a.membership}
		if out.AuthorName, err = q.CrmMemberName(ctx, a.membership); err != nil {
			return err
		}
		if err := notifyOpportunity(ctx, q, oppID); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}
