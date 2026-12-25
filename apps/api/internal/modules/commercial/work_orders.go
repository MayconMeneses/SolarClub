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
	"integradoras/api/internal/platform/httpserver"
)

// Ordens de serviço do chamado (docs/adr/0027). Agendar e trocar o técnico exigem ticket.record.assign (escolher
// pessoa, como o responsável do chamado); mover o estado e registrar o resultado exigem ticket.record.write.
// Toda escrita trava o chamado antes (FOR UPDATE), na mesma ordem do PATCH do chamado: chamado → ordem. Assim, agendar
// e resolver o chamado ao mesmo tempo não passam juntos. As mesmas regras estão no banco (migration 00029).

func (h *Handlers) createTicketWorkOrder(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ticketID, ok := ticketPath(w, r)
	if !ok {
		return
	}
	var req apitypes.WorkOrderCreate
	if !decodeFull(w, r, &req, "technician_membership_id", "scheduled_date", "period", "description") {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.ticket.work_order.create", ResourceType: "work_order", ResourceID: &id}
	var out apitypes.Ticket
	err := h.inProject(r, p, "ticket.record.assign", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if err := lockActiveTicket(ctx, q, projectID, ticketID); err != nil {
			return err
		}
		desc, err := workOrderFields(ctx, q, projectID, req.TechnicianMembershipId, req.ScheduledDate.IsZero(), req.Period, req.Description)
		if err != nil {
			return err
		}
		tech := req.TechnicianMembershipId
		if err := q.WorkOrderCreate(ctx, dbgen.WorkOrderCreateParams{ID: id, TicketID: ticketID, TechnicianMembershipID: tech,
			ScheduledDate: pgDate(&req.ScheduledDate), Period: string(req.Period), Description: desc,
			CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if err := logTicketEvent(ctx, q, dbgen.TicketEventParams{ID: mustV7(), TicketID: ticketID, Kind: "work_order_created",
			AssigneeMembershipID: &tech, WorkOrderID: &id, ActorMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = oneTicket(ctx, q, projectID, ticketID); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) updateTicketWorkOrder(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ticketID, ok := ticketPath(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "workOrderId")
	if !ok {
		return
	}
	var req apitypes.WorkOrderUpdate
	if !decodeFull(w, r, &req, "version", "technician_membership_id", "scheduled_date", "period", "description", "status", "outcome") {
		return
	}
	ev := audit.Event{Action: "project.ticket.work_order.update", ResourceType: "work_order", ResourceID: &id}
	var out apitypes.Ticket
	err := h.inProject(r, p, "ticket.record.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if err := lockActiveTicket(ctx, q, projectID, ticketID); err != nil {
			return err
		}
		cur, err := q.WorkOrderLock(ctx, dbgen.WorkOrderLockParams{TicketID: ticketID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if int(cur.Version) != req.Version {
			return workOrderVersionConflict
		}
		if finalWorkOrder(cur.Status) {
			return conflictError{"work_order_final", "Ordem de serviço concluída ou cancelada não muda"}
		}
		tech := req.TechnicianMembershipId
		if tech != cur.TechnicianMembershipID {
			// Trocar o técnico é escolher pessoa: exige ticket.record.assign, como o responsável do chamado.
			if _, err := authorizeProject(ctx, q, "ticket.record.assign"); err != nil {
				return err
			}
		}
		desc, err := workOrderFields(ctx, q, projectID, tech, req.ScheduledDate.IsZero(), req.Period, req.Description)
		if err != nil {
			return err
		}
		to := string(req.Status)
		if !req.Status.Valid() {
			return invalidError{"status", "invalid"}
		}
		if to != cur.Status && !canMoveWorkOrder(cur.Status, to) {
			return invalidError{"status", "invalid_transition"}
		}
		outcome, err := optionalText("outcome", req.Outcome, 1000)
		if err != nil {
			return err
		}
		if finalWorkOrder(to) && outcome == nil {
			return invalidError{"outcome", "required"}
		}
		if !finalWorkOrder(to) {
			outcome = nil
		}
		n, err := q.WorkOrderUpdate(ctx, dbgen.WorkOrderUpdateParams{TechnicianMembershipID: tech,
			ScheduledDate: pgDate(&req.ScheduledDate), Period: string(req.Period), Description: desc, Status: to,
			Outcome: outcome, ID: id, ExpectedVersion: cur.Version})
		if err != nil {
			return err
		}
		if n != 1 {
			return workOrderVersionConflict
		}
		e := dbgen.TicketEventParams{ID: mustV7(), TicketID: ticketID, Kind: "work_order_updated", AssigneeMembershipID: &tech,
			WorkOrderID: &id, ActorMembershipID: a.membership,
			// Só data e período interessam ao cliente (ADR 0044); trocar técnico ou serviço não avisa.
			VisitMoved: !cur.ScheduledDate.Time.Equal(req.ScheduledDate.Time) || cur.Period != string(req.Period)}
		if to != cur.Status {
			e.Kind, e.AssigneeMembershipID, e.FromStatus, e.ToStatus, e.Note = "work_order_status_changed", nil, &cur.Status, &to, outcome
		}
		if err := logTicketEvent(ctx, q, e); err != nil {
			return err
		}
		if out, err = oneTicket(ctx, q, projectID, ticketID); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

var workOrderVersionConflict = conflictError{"version_conflict", "A ordem de serviço foi alterada por outra pessoa. Recarregue e tente de novo."}

// lockActiveTicket trava o chamado (sem conferir a versão dele) e recusa chamado resolvido ou fechado.
func lockActiveTicket(ctx context.Context, q *dbgen.Queries, projectID, ticketID uuid.UUID) error {
	t, err := q.TicketLock(ctx, dbgen.TicketLockParams{ProjectID: projectID, ID: ticketID})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if closedTicket(t.Status) {
		return conflictError{"ticket_not_active", "Chamado resolvido ou fechado não aceita ordem de serviço"}
	}
	return nil
}

// workOrderFields valida técnico (mesma regra do responsável do chamado), data, período e descrição.
func workOrderFields(ctx context.Context, q *dbgen.Queries, projectID, tech uuid.UUID, noDate bool, period apitypes.VisitPeriod,
	description string) (string, error) {
	eligible, err := q.TicketAssigneeEligible(ctx, dbgen.TicketAssigneeEligibleParams{MembershipID: tech, ProjectID: projectID})
	if err != nil {
		return "", err
	}
	if !eligible {
		return "", invalidError{"technician_membership_id", "not_eligible"}
	}
	if noDate {
		return "", invalidError{"scheduled_date", "required"}
	}
	if !period.Valid() {
		return "", invalidError{"period", "invalid"}
	}
	return requiredText("description", description, 1000)
}

var workOrderNext = map[string][]string{
	"scheduled":   {"in_progress", "cancelled"},
	"in_progress": {"completed", "cancelled"},
}

func canMoveWorkOrder(from, to string) bool {
	for _, s := range workOrderNext[from] {
		if s == to {
			return true
		}
	}
	return false
}

func finalWorkOrder(s string) bool { return s == "completed" || s == "cancelled" }

func loadWorkOrders(ctx context.Context, q *dbgen.Queries, ticketID uuid.UUID) ([]apitypes.WorkOrder, error) {
	rows, err := q.WorkOrderList(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	parts := map[uuid.UUID][]apitypes.WorkOrderPart{}
	if len(rows) > 0 {
		if parts, err = loadWorkOrderParts(ctx, q, ticketID); err != nil {
			return nil, err
		}
	}
	out := make([]apitypes.WorkOrder, 0, len(rows))
	for _, o := range rows {
		used := parts[o.ID]
		if used == nil {
			used = []apitypes.WorkOrderPart{}
		}
		out = append(out, apitypes.WorkOrder{Id: o.ID, TechnicianMembershipId: o.TechnicianMembershipID,
			TechnicianName: o.TechnicianName, ScheduledDate: *apiDate(o.ScheduledDate), Period: apitypes.VisitPeriod(o.Period),
			Description: o.Description, Status: apitypes.WorkOrderStatus(o.Status), Outcome: o.Outcome,
			FinishedAt: o.FinishedAt, Version: int(o.Version), CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt, Parts: used})
	}
	return out, nil
}
