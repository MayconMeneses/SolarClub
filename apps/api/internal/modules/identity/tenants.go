package identity

import (
	"context"
	"errors"
	"net/http"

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

// sessionInfo monta a resposta SessionInfo: usuário, empresa ativa, permissões efetivas e token CSRF.
func (h *Handlers) sessionInfo(ctx context.Context, p *authn.Principal) (apitypes.SessionInfo, error) {
	info := apitypes.SessionInfo{CsrfToken: h.CSRF.Token(p.TokenHash), IdleExpiresAt: p.IdleExpiresAt.UTC(),
		AbsoluteExpiresAt: p.AbsoluteExpiresAt.UTC(), Permissions: []apitypes.PermissionGrant{}}
	err := database.InUserTx(ctx, h.Pool, p.UserID, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
		me, err := q.GetMe(ctx)
		if err != nil {
			return err
		}
		info.User = apitypes.SessionUser{Id: me.ID, DisplayName: me.DisplayName}
		if p.TenantID == nil {
			return nil
		}
		ms, err := database.ListMyMemberships(ctx, tx)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if m.TenantID == *p.TenantID {
				info.ActiveTenant = &apitypes.TenantSummary{Id: m.TenantID, Name: m.TenantName, MembershipId: m.MembershipID}
			}
		}
		return nil
	})
	if err != nil || info.ActiveTenant == nil {
		return info, err
	}
	err = database.InTenantTx(ctx, h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		g, err := authorization.Load(ctx, q)
		if err != nil {
			return err
		}
		for _, gr := range g.List() {
			info.Permissions = append(info.Permissions, apitypes.PermissionGrant{Code: gr.Code, Scope: apitypes.PermissionGrantScope(gr.Scope)})
		}
		return nil
	})
	return info, err
}

func (h *Handlers) listMyTenants(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.PrincipalFrom(r.Context())
	items := []apitypes.TenantSummary{}
	err := database.InUserTx(r.Context(), h.Pool, p.UserID, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		ms, err := database.ListMyMemberships(ctx, tx)
		for _, m := range ms {
			items = append(items, apitypes.TenantSummary{Id: m.TenantID, Name: m.TenantName, MembershipId: m.MembershipID})
		}
		return err
	})
	if err != nil {
		h.fail(w, r, "listar empresas", err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handlers) getCurrentTenant(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	var t apitypes.Tenant
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		row, err := q.GetCurrentTenant(ctx)
		t = apitypes.Tenant{Id: row.ID, Name: row.Name, Status: apitypes.TenantStatus(row.Status), Timezone: row.Timezone}
		return err
	})
	if err != nil {
		h.fail(w, r, "empresa atual", err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, t)
}

// selectTenant troca a empresa ativa e gira o token: o cookie e o CSRF anteriores deixam de valer.
func (h *Handlers) selectTenant(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.PrincipalFrom(r.Context())
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Identificador inválido",
			httpserver.FieldError{Field: "tenantId", Code: "invalid_uuid"})
		return
	}
	token, err := authn.NewSessionToken()
	if err != nil {
		h.fail(w, r, "gerar token", err)
		return
	}
	var notMember bool
	err = database.InUserTx(r.Context(), h.Pool, p.UserID, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
		ms, err := database.ListMyMemberships(ctx, tx)
		if err != nil {
			return err
		}
		notMember = true
		for _, m := range ms {
			if m.TenantID == tenantID {
				notMember = false
			}
		}
		if notMember {
			return nil
		}
		row, err := q.RotateSession(ctx, dbgen.RotateSessionParams{ID: p.SessionID, TokenHash: token.Hash, ActiveTenantID: &tenantID})
		if err != nil {
			return err
		}
		p.TenantID, p.TokenHash, p.IdleExpiresAt, p.AbsoluteExpiresAt = row.ActiveTenantID, token.Hash, row.IdleExpiresAt, row.AbsoluteExpiresAt
		return nil
	})
	if err != nil {
		h.fail(w, r, "selecionar empresa", err)
		return
	}
	if notMember {
		// Mesma resposta para empresa inexistente e empresa alheia.
		_ = audit.RecordSecurity(r.Context(), h.Pool, audit.SecurityEvent{Type: "auth.tenant.select", Outcome: "denied",
			UserID: &p.UserID, SessionID: &p.SessionID, ReasonCode: "not_member", RequestID: httpserver.RequestID(r.Context())})
		httpserver.NotFound(w, r)
		return
	}
	_ = audit.RecordSecurity(r.Context(), h.Pool, audit.SecurityEvent{Type: "auth.tenant.select", Outcome: "success",
		UserID: &p.UserID, SessionID: &p.SessionID, RequestID: httpserver.RequestID(r.Context())})
	info, err := h.sessionInfo(r.Context(), p)
	if err != nil {
		h.fail(w, r, "montar sessão", err)
		return
	}
	http.SetCookie(w, authn.SessionCookie(token.Value, p.AbsoluteExpiresAt))
	httpserver.WriteJSON(w, http.StatusOK, info)
}

// requireTenant responde 409 quando a sessão não tem empresa ativa (nenhuma escolhida, ou membership suspenso).
func requireTenant(w http.ResponseWriter, r *http.Request) (*authn.Principal, bool) {
	p, _ := authn.PrincipalFrom(r.Context())
	if p == nil || p.TenantID == nil {
		httpserver.WriteProblem(w, r, http.StatusConflict, "tenant_not_selected", "Escolha uma empresa para continuar")
		return nil, false
	}
	return p, true
}

var errDenied = errors.New("identity: permissão negada")
