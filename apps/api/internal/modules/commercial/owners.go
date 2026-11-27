package commercial

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// listAssignableOwners devolve só ID e nome dos membros ativos, para quem pode escolher responsável (escopo de
// empresa, H7). Sem e-mail: quem não tem `tenant.member.read` não ganha a lista de membros por este caminho.
func (h *Handlers) listAssignableOwners(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "commercial.owner.list", ResourceType: "tenant_membership"}
	out := apitypes.OwnerList{}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "opportunity.record.write")
		if err != nil {
			return err
		}
		if !a.tenantWide() {
			return errDenied
		}
		rows, err := q.CrmListAssignableOwners(ctx)
		out.Items = make([]apitypes.Owner, 0, len(rows))
		for _, m := range rows {
			out.Items = append(out.Items, apitypes.Owner{DisplayName: m.DisplayName, MembershipId: m.MembershipID})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}
