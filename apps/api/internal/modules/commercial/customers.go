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
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

func (h *Handlers) listCustomers(w http.ResponseWriter, r *http.Request) {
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
	ev := audit.Event{Action: "customer.record.list", ResourceType: "customer"}
	out := apitypes.CustomerPage{Items: []apitypes.Customer{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "customer.record.read")
		if err != nil {
			return err
		}
		rows, err := q.CrmListCustomers(ctx, dbgen.CrmListCustomersParams{Owner: a.owner(), Search: search, AfterID: after, PageSize: int32(limit + 1)})
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			next := rows[limit-1].ID
			out.NextCursor = &next
		}
		for _, c := range rows {
			out.Items = append(out.Items, customerDTO(dbgen.CrmGetCustomerRow(c)))
		}
		return nil
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createCustomer(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	var req apitypes.CustomerCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "customer.record.create", ResourceType: "customer", ResourceID: &id}
	var out apitypes.Customer
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "customer.record.write")
		if err != nil {
			return err
		}
		name, err := validCustomer(req.Kind, req.DisplayName)
		if err != nil {
			return err
		}
		owner := a.membership // H7: sem escolha explícita, o responsável é quem cadastra
		if req.OwnerMembershipId != nil {
			if owner, err = chooseOwner(ctx, q, a, *req.OwnerMembershipId); err != nil {
				return err
			}
		}
		c, err := q.CreateCustomer(ctx, dbgen.CreateCustomerParams{ID: id, Kind: string(req.Kind), DisplayName: name, OwnerMembershipID: &owner})
		if err != nil {
			return err
		}
		out = customerDTO(dbgen.CrmGetCustomerRow{ID: c.ID, Kind: c.Kind, DisplayName: c.DisplayName,
			OwnerMembershipID: c.OwnerMembershipID, Version: c.Version, CreatedAt: c.CreatedAt})
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) getCustomer(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "customerId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.record.read", ResourceType: "customer", ResourceID: &id}
	var out apitypes.Customer
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "customer.record.read")
		if err != nil {
			return err
		}
		c, err := reachCustomer(ctx, q, a, id)
		out = customerDTO(c)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) updateCustomer(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "customerId")
	if !ok {
		return
	}
	var req apitypes.CustomerUpdate
	if !decodeFull(w, r, &req, "version", "kind", "display_name", "owner_membership_id") {
		return
	}
	ev := audit.Event{Action: "customer.record.update", ResourceType: "customer", ResourceID: &id}
	var out apitypes.Customer
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "customer.record.write")
		if err != nil {
			return err
		}
		cur, err := reachCustomer(ctx, q, a, id)
		if err != nil {
			return err
		}
		if int(cur.Version) != req.Version {
			return conflictError{"version_conflict", "O cliente foi alterado por outra pessoa. Recarregue e tente de novo."}
		}
		name, err := validCustomer(req.Kind, req.DisplayName)
		if err != nil {
			return err
		}
		newOwner := req.OwnerMembershipId
		if !sameOwner(newOwner, cur.OwnerMembershipID) {
			if newOwner == nil {
				if !a.tenantWide() {
					return invalidError{"owner_membership_id", "not_allowed"}
				}
			} else if _, err := chooseOwner(ctx, q, a, *newOwner); err != nil {
				return err
			}
		}
		c, err := q.CrmUpdateCustomer(ctx, dbgen.CrmUpdateCustomerParams{Kind: string(req.Kind), DisplayName: name,
			OwnerMembershipID: newOwner, ID: id, ExpectedVersion: cur.Version, Owner: a.owner()})
		if errors.Is(err, pgx.ErrNoRows) {
			return conflictError{"version_conflict", "O cliente foi alterado por outra pessoa. Recarregue e tente de novo."}
		}
		if err != nil {
			return err
		}
		out = customerDTO(dbgen.CrmGetCustomerRow(c))
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// reachCustomer devolve o cliente se estiver no alcance de quem pede; fora dele → errNotFound (não revela).
func reachCustomer(ctx context.Context, q *dbgen.Queries, a access, id uuid.UUID) (dbgen.CrmGetCustomerRow, error) {
	c, err := q.CrmGetCustomer(ctx, dbgen.CrmGetCustomerParams{ID: id, Owner: a.owner()})
	if errors.Is(err, pgx.ErrNoRows) {
		return c, errNotFound
	}
	return c, err
}

// chooseOwner valida a escolha de responsável: quem não tem escopo de empresa só pode indicar a si (H7) e o
// escolhido precisa ser membro ativo.
func chooseOwner(ctx context.Context, q *dbgen.Queries, a access, owner uuid.UUID) (uuid.UUID, error) {
	if !a.tenantWide() && owner != a.membership {
		return uuid.Nil, invalidError{"owner_membership_id", "not_allowed"}
	}
	ok, err := q.CrmIsActiveMember(ctx, owner)
	if err != nil {
		return uuid.Nil, err
	}
	if !ok {
		return uuid.Nil, invalidError{"owner_membership_id", "not_active_member"}
	}
	return owner, nil
}

func validCustomer(kind apitypes.CustomerKind, name string) (string, error) {
	if !kind.Valid() {
		return "", invalidError{"kind", "invalid"}
	}
	return requiredText("display_name", name, 200)
}

func requiredText(field, v string, max int) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || len([]rune(v)) > max {
		return "", invalidError{field, "length"}
	}
	return v, nil
}

func sameOwner(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func customerDTO(c dbgen.CrmGetCustomerRow) apitypes.Customer {
	return apitypes.Customer{Id: c.ID, Kind: apitypes.CustomerKind(c.Kind), DisplayName: c.DisplayName,
		OwnerMembershipId: c.OwnerMembershipID, Version: int(c.Version), CreatedAt: c.CreatedAt}
}
