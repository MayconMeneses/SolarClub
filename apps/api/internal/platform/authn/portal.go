package authn

import (
	"net/http"

	"integradoras/api/internal/platform/httpserver"
)

// Barreira do portal do cliente (docs/adr/0031). Vem depois de RequireSession.
//
// StaffOnly recusa conta de portal antes de qualquer handler da equipe: uma rota nova da equipe já nasce fechada
// para o cliente, sem depender de cada handler conferir permissão.
func StaffOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := PrincipalFrom(r.Context()); ok && p.PortalCustomerID != nil {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "portal_account", "Esta conta acessa só o portal do cliente")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// PortalOnly deixa passar só conta de portal com empresa ativa.
func PortalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFrom(r.Context())
		if !ok || p.PortalCustomerID == nil || p.TenantID == nil {
			httpserver.Forbidden(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
