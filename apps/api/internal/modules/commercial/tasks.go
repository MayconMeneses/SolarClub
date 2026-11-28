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
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Tarefas da oportunidade (docs/adr/0012 H15–H17): quem vê e altera a oportunidade vê e altera as tarefas.

func (h *Handlers) listTasks(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	oppID, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "opportunity.task.list", ResourceType: "opportunity", ResourceID: &oppID}
	out := apitypes.TaskList{Items: []apitypes.Task{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.read")
		if err != nil {
			return err
		}
		if _, err := reachOpportunity(ctx, q, a, oppID); err != nil {
			return err
		}
		out.Items, err = loadTasks(ctx, q, oppID, nil)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createTask(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	oppID, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	var req apitypes.TaskCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "opportunity.task.create", ResourceType: "opportunity_task", ResourceID: &id}
	var out apitypes.Task
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.write")
		if err != nil {
			return err
		}
		opp, err := reachOpportunity(ctx, q, a, oppID)
		if err != nil {
			return err
		}
		if closedStage(opp.Stage) {
			return conflictError{"opportunity_closed", "Oportunidade fechada não recebe tarefa nova"}
		}
		title, err := requiredText("title", req.Title, 200)
		if err != nil {
			return err
		}
		assignee := opp.OwnerMembershipID
		if req.AssigneeMembershipId != nil && *req.AssigneeMembershipId != assignee {
			if assignee, err = chooseOwner(ctx, q, a, *req.AssigneeMembershipId); err != nil {
				return invalidError{"assignee_membership_id", invalidCode(err)}
			}
		}
		if err := q.TaskCreate(ctx, dbgen.TaskCreateParams{ID: id, OpportunityID: oppID, Title: title, DueDate: pgDate(req.DueDate),
			AssigneeMembershipID: assignee, CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = oneTask(ctx, q, oppID, id); err != nil {
			return err
		}
		if err := logEvent(ctx, q, oppID, &a.membership, timelineEvent{kind: "task_created", refID: &id, label: &out.Title}); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) completeTask(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	oppID, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	taskID, ok := pathUUID(w, r, "taskId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "opportunity.task.complete", ResourceType: "opportunity_task", ResourceID: &taskID}
	var out apitypes.Task
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.write")
		if err != nil {
			return err
		}
		if _, err := reachOpportunity(ctx, q, a, oppID); err != nil {
			return err
		}
		t, err := q.TaskLock(ctx, dbgen.TaskLockParams{OpportunityID: oppID, ID: taskID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if t.Status == "done" {
			return conflictError{"task_done", "Esta tarefa já foi concluída"}
		}
		if err := q.TaskComplete(ctx, dbgen.TaskCompleteParams{CompletedBy: &a.membership, ID: taskID}); err != nil {
			return err
		}
		if out, err = oneTask(ctx, q, oppID, taskID); err != nil {
			return err
		}
		if err := logEvent(ctx, q, oppID, &a.membership, timelineEvent{kind: "task_completed", refID: &taskID, label: &out.Title}); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) listCommercialExceptions(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "commercial.exception.list", ResourceType: "opportunity"}
	out := apitypes.CommercialExceptionList{Items: []apitypes.CommercialException{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.read")
		if err != nil {
			return err
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return err
		}
		rows, err := q.CommercialExceptions(ctx, dbgen.CommercialExceptionsParams{Owner: a.owner(), Today: today})
		for _, x := range rows {
			out.Items = append(out.Items, apitypes.CommercialException{Kind: apitypes.CommercialExceptionKind(x.Kind),
				OpportunityId: x.OpportunityID, OpportunityTitle: x.OpportunityTitle, CustomerName: x.CustomerName,
				OwnerName: x.OwnerName, Due: apiDate(x.Due), RefId: x.RefID, RefLabel: x.RefLabel})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func loadTasks(ctx context.Context, q *dbgen.Queries, oppID uuid.UUID, only *uuid.UUID) ([]apitypes.Task, error) {
	rows, err := q.TaskList(ctx, oppID)
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.Task, 0, len(rows))
	for _, t := range rows {
		if only != nil && t.ID != *only {
			continue
		}
		out = append(out, apitypes.Task{Id: t.ID, Title: t.Title, DueDate: apiDate(t.DueDate), Status: apitypes.TaskStatus(t.Status),
			AssigneeMembershipId: t.AssigneeMembershipID, AssigneeName: t.AssigneeName, CompletedAt: t.CompletedAt, CreatedAt: t.CreatedAt})
	}
	return out, nil
}

func oneTask(ctx context.Context, q *dbgen.Queries, oppID, id uuid.UUID) (apitypes.Task, error) {
	list, err := loadTasks(ctx, q, oppID, &id)
	if err != nil {
		return apitypes.Task{}, err
	}
	if len(list) != 1 {
		return apitypes.Task{}, errNotFound
	}
	return list[0], nil
}

func invalidCode(err error) string {
	var inv invalidError
	if errors.As(err, &inv) {
		return inv.code
	}
	return "invalid"
}
