package commercial

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Timeline da oportunidade (docs/adr/0014): eventos automáticos gravados na mesma transação da ação, mais as
// atividades registradas à mão. Só inclusão.

type timelineEvent struct {
	kind     string
	from, to *string
	refID    *uuid.UUID
	label    *string
}

func logEvent(ctx context.Context, q *dbgen.Queries, oppID uuid.UUID, actor *uuid.UUID, e timelineEvent) error {
	if err := q.EventInsert(ctx, dbgen.EventInsertParams{ID: mustV7(), OpportunityID: oppID, Kind: e.kind, ActorMembershipID: actor,
		FromValue: e.from, ToValue: e.to, RefID: e.refID, RefLabel: e.label}); err != nil {
		return err
	}
	return notifyOpportunity(ctx, q, oppID)
}

// notifyOpportunity grava o aviso de tempo real na mesma transação (ADR 0015). O payload interno leva o
// responsável atual, para o SSE entregar ao vendedor só o que é dele; o navegador recebe apenas tipo e ID.
func notifyOpportunity(ctx context.Context, q *dbgen.Queries, oppID uuid.UUID) error {
	owner, err := q.CrmOpportunityOwner(ctx, oppID)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]uuid.UUID{"owner_membership_id": owner})
	if err != nil {
		return err
	}
	_, err = q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: mustV7(), EventType: "opportunity.changed",
		AggregateType: "opportunity", AggregateID: oppID, Payload: payload})
	return err
}

func (h *Handlers) getTimeline(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	oppID, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "opportunity.timeline.read", ResourceType: "opportunity", ResourceID: &oppID}
	out := apitypes.TimelineList{Items: []apitypes.TimelineItem{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.read")
		if err != nil {
			return err
		}
		if _, err := reachOpportunity(ctx, q, a, oppID); err != nil {
			return err
		}
		rows, err := q.Timeline(ctx, oppID)
		for _, t := range rows {
			out.Items = append(out.Items, apitypes.TimelineItem{Id: t.ID, Source: apitypes.TimelineItemSource(t.Source), Kind: t.Kind,
				OccurredAt: t.OccurredAt, ActorName: t.ActorName, Body: t.Body, FromValue: t.FromValue, ToValue: t.ToValue,
				RefId: t.RefID, RefLabel: t.RefLabel})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}
