package identity

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

const (
	defaultPageSize = 50
	maxPageSize     = 100
)

// authorize carrega as permissões na transação e nega por padrão. A negação é auditada fora da transação.
func (h *Handlers) authorize(ctx context.Context, q *dbgen.Queries, code string) (authorization.Grants, error) {
	g, err := authorization.Load(ctx, q)
	if errors.Is(err, authorization.ErrNoActiveMembership) {
		return g, errDenied
	}
	if err != nil {
		return g, err
	}
	if !g.Allows(code, authorization.ScopeTenant) {
		return g, errDenied
	}
	return g, nil
}

func (h *Handlers) denied(w http.ResponseWriter, r *http.Request, p *authn.Principal, ev audit.Event) {
	ev.ActorUserID, ev.RequestID = p.UserID, httpserver.RequestID(r.Context())
	if err := audit.RecordDenied(r.Context(), h.Pool, *p.TenantID, ev); err != nil {
		h.Log.ErrorContext(r.Context(), "auditar negação", "request_id", ev.RequestID, "err", err)
	}
	httpserver.Forbidden(w, r)
}

func (h *Handlers) listMembers(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	limit := defaultPageSize
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageSize {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
				httpserver.FieldError{Field: "limit", Code: "out_of_range"})
			return
		}
		limit = n
	}
	var after *uuid.UUID
	if v := r.URL.Query().Get("cursor"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
				httpserver.FieldError{Field: "cursor", Code: "invalid_uuid"})
			return
		}
		after = &id
	}
	ev := audit.Event{Action: "tenant.member.list", ResourceType: "tenant_membership"}
	page := apitypes.MemberPage{Items: []apitypes.Member{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := h.authorize(ctx, q, "tenant.member.read"); err != nil {
			return err
		}
		rows, err := q.ListMembersPage(ctx, dbgen.ListMembersPageParams{AfterID: after, PageSize: int32(limit + 1)})
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			next := rows[limit-1].MembershipID
			page.NextCursor = &next
		}
		for _, m := range rows {
			page.Items = append(page.Items, apitypes.Member{MembershipId: m.MembershipID, UserId: m.UserID,
				DisplayName: m.DisplayName, Email: m.EmailNormalized, Status: apitypes.MemberStatus(m.Status)})
		}
		return nil
	})
	if errors.Is(err, errDenied) {
		h.denied(w, r, p, ev)
		return
	}
	if err != nil {
		h.fail(w, r, "listar membros", err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, page)
}

func (h *Handlers) revokeMember(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	target, err := uuid.Parse(chi.URLParam(r, "membershipId"))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Identificador inválido",
			httpserver.FieldError{Field: "membershipId", Code: "invalid_uuid"})
		return
	}
	ev := audit.Event{Action: "tenant.member.revoke", ResourceType: "tenant_membership", ResourceID: &target}
	var notFound bool
	var conflict string
	err = database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		g, err := h.authorize(ctx, q, "tenant.member.manage")
		if err != nil {
			return err
		}
		m, err := q.GetMembershipForRevoke(ctx, target)
		if errors.Is(err, pgx.ErrNoRows) {
			notFound = true
			return nil
		}
		if err != nil {
			return err
		}
		switch {
		case m.ID == g.MembershipID:
			conflict = "cannot_revoke_self"
		case m.IsOwner:
			conflict = "cannot_revoke_owner" // transferência de propriedade é fluxo próprio
		case m.Status == "revoked":
			conflict = "already_revoked"
		}
		if conflict != "" {
			return nil
		}
		if _, err := q.RevokeMembership(ctx, target); err != nil {
			return err
		}
		if _, err := q.RevokeRoleAssignments(ctx, target); err != nil {
			return err
		}
		// Aviso em tempo real na mesma transação: só existe se a revogação confirmar (outbox, Especificação §9.2).
		eventID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: eventID, EventType: "tenant.member.revoked",
			AggregateType: "tenant_membership", AggregateID: target, Payload: []byte(`{}`)}); err != nil {
			return err
		}
		ev.ActorUserID, ev.Outcome, ev.RequestID = p.UserID, "success", httpserver.RequestID(ctx)
		return audit.Record(ctx, q, ev)
	})
	switch {
	case errors.Is(err, errDenied):
		h.denied(w, r, p, ev)
	case err != nil:
		h.fail(w, r, "revogar membro", err)
	case notFound:
		httpserver.NotFound(w, r)
	case conflict != "":
		httpserver.WriteProblem(w, r, http.StatusConflict, conflict, "Este membro não pode ser revogado")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
