package commercial

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/httpserver"
)

// Peças usadas na visita (docs/adr/0052): só entram e saem com a ordem em execução, com ticket.record.write. Não mudam a
// versão da ordem: quem está com o formulário de conclusão aberto não perde o que digitou. As mesmas regras estão no banco
// (migration 00040).

func (h *Handlers) addWorkOrderPart(w http.ResponseWriter, r *http.Request) {
	var req apitypes.WorkOrderPartCreate
	h.changeWorkOrderPart(w, r, "project.ticket.work_order.part_add", http.StatusCreated,
		func() bool { return decodeFull(w, r, &req, "description", "quantity", "unit") },
		func(ctx context.Context, q *dbgen.Queries, orderID, membership uuid.UUID) (string, string, error) {
			desc, err := requiredText("description", req.Description, 300)
			if err != nil {
				return "", "", err
			}
			unit, err := requiredText("unit", req.Unit, 20)
			if err != nil {
				return "", "", err
			}
			if !quantityRe.MatchString(req.Quantity) || strings.Trim(req.Quantity, "0.") == "" {
				return "", "", invalidError{"quantity", "invalid"}
			}
			return "work_order_part_added", partText(req.Quantity, unit, desc), q.WorkOrderPartAdd(ctx, dbgen.WorkOrderPartAddParams{
				ID: mustV7(), WorkOrderID: orderID, Description: desc, Quantity: req.Quantity, Unit: unit, AddedByMembershipID: membership})
		})
}

func (h *Handlers) removeWorkOrderPart(w http.ResponseWriter, r *http.Request) {
	var part uuid.UUID
	h.changeWorkOrderPart(w, r, "project.ticket.work_order.part_remove", http.StatusOK,
		func() (ok bool) { part, ok = pathUUID(w, r, "partId"); return ok },
		func(ctx context.Context, q *dbgen.Queries, orderID, membership uuid.UUID) (string, string, error) {
			row, err := q.WorkOrderPartRemove(ctx, dbgen.WorkOrderPartRemoveParams{RemovedByMembershipID: membership, WorkOrderID: orderID, ID: part})
			if errors.Is(err, pgx.ErrNoRows) {
				return "", "", errNotFound
			}
			return "work_order_part_removed", partText(row.Quantity, row.Unit, row.Description), err
		})
}

// changeWorkOrderPart trava chamado e ordem (nessa ordem, como o resto do módulo), aplica a mudança e grava o histórico.
func (h *Handlers) changeWorkOrderPart(w http.ResponseWriter, r *http.Request, action string, status int, read func() bool,
	change func(ctx context.Context, q *dbgen.Queries, orderID, membership uuid.UUID) (kind, note string, err error)) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ticketID, ok := ticketPath(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "workOrderId")
	if !ok || !read() {
		return
	}
	ev := audit.Event{Action: action, ResourceType: "work_order", ResourceID: &id}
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
		if cur.Status != "in_progress" {
			return conflictError{"work_order_not_in_progress", "Peças só mudam com a ordem de serviço em execução"}
		}
		kind, note, err := change(ctx, q, id, a.membership)
		if err != nil {
			return err
		}
		if err := logTicketEvent(ctx, q, dbgen.TicketEventParams{ID: mustV7(), TicketID: ticketID, Kind: kind, Note: &note,
			WorkOrderID: &id, ActorMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = oneTicket(ctx, q, projectID, ticketID); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, status, out) })
}

// partText escreve a peça para o histórico: "2,5 m · Cabo 6 mm²".
func partText(quantity, unit, description string) string {
	if strings.Contains(quantity, ".") {
		quantity = strings.TrimRight(strings.TrimRight(quantity, "0"), ".")
	}
	return strings.Replace(quantity, ".", ",", 1) + " " + unit + " · " + description
}

// loadWorkOrderParts devolve as peças do chamado por ordem; as retiradas ficam só no histórico.
func loadWorkOrderParts(ctx context.Context, q *dbgen.Queries, ticketID uuid.UUID) (map[uuid.UUID][]apitypes.WorkOrderPart, error) {
	rows, err := q.WorkOrderPartList(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]apitypes.WorkOrderPart{}
	for _, x := range rows {
		out[x.WorkOrderID] = append(out[x.WorkOrderID], apitypes.WorkOrderPart{Id: x.ID, Description: x.Description,
			Quantity: x.Quantity, Unit: x.Unit, AddedByName: x.AddedByName, CreatedAt: x.CreatedAt})
	}
	return out, nil
}
