package commercial

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"integradoras/api/db/generated/dbgen"
)

// logTicketEvent grava a trilha do chamado e o aviso de tempo real, na mesma transação.
func logTicketEvent(ctx context.Context, q *dbgen.Queries, e dbgen.TicketEventParams) error {
	if err := q.TicketEvent(ctx, e); err != nil {
		return err
	}
	return notifyTicket(ctx, q, e.TicketID)
}

// notifyTicket avisa que o chamado mudou (ADR 0050). O payload interno leva só o projeto, o responsável da
// venda e o cliente (ADR 0053), para o SSE escolher quem recebe; o navegador recebe apenas tipo e ID.
func notifyTicket(ctx context.Context, q *dbgen.Queries, ticket uuid.UUID) error {
	t, err := q.TicketNotifyTarget(ctx, ticket)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]uuid.UUID{"project_id": t.ProjectID, "owner_membership_id": t.OwnerMembershipID, "customer_id": t.CustomerID})
	if err != nil {
		return err
	}
	_, err = q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: mustV7(), EventType: "ticket.changed",
		AggregateType: "service_ticket", AggregateID: ticket, Payload: payload})
	return err
}
