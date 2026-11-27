package commercial

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

func (h *Handlers) listContacts(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "customerId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.contact.list", ResourceType: "customer", ResourceID: &id}
	out := apitypes.ContactList{Items: []apitypes.Contact{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "customer.record.read")
		if err != nil {
			return err
		}
		if _, err := reachCustomer(ctx, q, a, id); err != nil {
			return err
		}
		rows, err := q.CrmListContacts(ctx, id)
		for _, c := range rows {
			out.Items = append(out.Items, apitypes.Contact{Id: c.ID, CustomerId: c.CustomerID, Name: c.Name,
				Email: c.Email, Phone: c.Phone, CreatedAt: c.CreatedAt})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createContact(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	customerID, ok := pathUUID(w, r, "customerId")
	if !ok {
		return
	}
	var req apitypes.ContactCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "customer.contact.create", ResourceType: "contact", ResourceID: &id}
	var out apitypes.Contact
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "customer.record.write")
		if err != nil {
			return err
		}
		if _, err := reachCustomer(ctx, q, a, customerID); err != nil {
			return err
		}
		name, err := requiredText("name", req.Name, 200)
		if err != nil {
			return err
		}
		email, err := optionalEmail(req.Email)
		if err != nil {
			return err
		}
		phone, err := optionalText("phone", req.Phone, 30)
		if err != nil {
			return err
		}
		c, err := q.CreateContact(ctx, dbgen.CreateContactParams{ID: id, CustomerID: customerID, Name: name, Email: email, Phone: phone})
		if err != nil {
			return err
		}
		out = apitypes.Contact{Id: c.ID, CustomerId: c.CustomerID, Name: c.Name, Email: c.Email, Phone: c.Phone, CreatedAt: c.CreatedAt}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// optionalText: ausente ou só espaços vira NULL; acima do limite → 422.
func optionalText(field string, v *string, max int) (*string, error) {
	if v == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil, nil
	}
	if len([]rune(s)) > max {
		return nil, invalidError{field, "length"}
	}
	return &s, nil
}

// optionalEmail confere só o formato mínimo (algo@algo); não há envio de e-mail nesta fase.
func optionalEmail(v *string) (*string, error) {
	s, err := optionalText("email", v, 320)
	if err != nil || s == nil {
		return s, err
	}
	at := strings.Index(*s, "@")
	if at < 1 || at == len(*s)-1 || strings.ContainsAny(*s, " \t\r\n") {
		return nil, invalidError{"email", "invalid"}
	}
	return s, nil
}
