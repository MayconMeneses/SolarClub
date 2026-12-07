// Package identity expõe autenticação, sessão, empresa ativa e membros (contrato em contracts/openapi/v1).
package identity

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/platform/authn"
)

// Handlers concentra as dependências explícitas do módulo; não há estado global.
type Handlers struct {
	Pool            *pgxpool.Pool
	Hasher          *authn.Hasher
	CSRF            authn.CSRF
	LoginByIP       *authn.Limiter
	LoginByEmail    *authn.Limiter
	SessionIdle     time.Duration
	SessionAbsolute time.Duration
	Log             *slog.Logger
}

// Mount registra as rotas sob /api/v1. requireSession protege tudo menos o login. Sessão, saída e empresas valem
// também para conta de portal; membros passam por staffOnly (ADR 0031).
func (h *Handlers) Mount(r chi.Router, requireSession, staffOnly func(http.Handler) http.Handler) {
	r.Post("/auth/login", h.login)
	r.Group(func(r chi.Router) {
		r.Use(requireSession)
		r.Get("/auth/session", h.getSession)
		r.Post("/auth/logout", h.logout)
		r.Get("/tenants", h.listMyTenants)
		r.Get("/tenants/current", h.getCurrentTenant)
		r.Post("/tenants/{tenantId}/select", h.selectTenant)
		r.With(staffOnly).Get("/members", h.listMembers)
		r.With(staffOnly).Post("/members/{membershipId}/revoke", h.revokeMember)
	})
}
