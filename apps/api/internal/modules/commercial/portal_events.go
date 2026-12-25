package commercial

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/events"
)

// Avisos em tempo real do portal (ADR 0053).

// PortalEvents monta GET /portal/events sobre o stream comum.
func PortalEvents(s events.Stream) http.Handler {
	return &events.PortalStream{
		Stream: s,
		Account: func(ctx context.Context, q *dbgen.Queries, p *authn.Principal) (dbgen.PortalAccountCustomerRow, error) {
			acct, err := portalAccount(ctx, q, p)
			if errors.Is(err, errDenied) {
				return acct, events.ErrStreamEnd
			}
			return acct, err
		},
		View: portalView,
	}
}

// portalView reúne o que as telas do portal mostram, pelas mesmas funções das rotas: o aviso não tem como divergir
// do que o cliente vê.
func portalView(ctx context.Context, q *dbgen.Queries, acct dbgen.PortalAccountCustomerRow) (any, error) {
	var v struct {
		Overview  apitypes.PortalOverview
		Documents []apitypes.PortalDocument
		Tickets   []apitypes.PortalTicket
	}
	var err error
	if v.Overview, err = portalOverview(ctx, q, acct); err != nil {
		return nil, err
	}
	if v.Documents, err = portalDocuments(ctx, q, acct); err != nil {
		return nil, err
	}
	v.Tickets, err = portalTickets(ctx, q, acct, nil)
	return v, err
}

// notifyPortalProject avisa que algo do projeto que o cliente pode ver mudou (instalação ou equipamento).
func notifyPortalProject(ctx context.Context, q *dbgen.Queries, project uuid.UUID) error {
	customer, err := q.PortalCustomerOfProject(ctx, project)
	if err != nil {
		return err
	}
	return notifyPortal(ctx, q, customer)
}

// notifyPortal grava o aviso interno, na mesma transação da mudança. Só o cliente é identificado.
func notifyPortal(ctx context.Context, q *dbgen.Queries, customer uuid.UUID) error {
	payload, err := json.Marshal(map[string]uuid.UUID{"customer_id": customer})
	if err != nil {
		return err
	}
	_, err = q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: mustV7(), EventType: events.PortalChanged,
		AggregateType: "customer", AggregateID: customer, Payload: payload})
	return err
}
