package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/httpapi/apitypes"
)

// Avaliação do atendimento (ADR 0040): só depois de resolvido, uma por chamado (de qualquer conta do cliente), não
// muda, outro cliente não alcança, e a equipe vê. O banco também barra.
func TestPortalTicketRating(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Avaliacao")
	ana := pc.customerClient(t)
	bia := pc.customerClient(t) // outra conta do mesmo cliente
	tk := pc.openTicket(t, ana, "Inversor desligando")
	ratePath := "/api/v1/portal/tickets/" + tk.Id.String() + "/rating"
	rate := func(c *client, body map[string]any) (*http.Response, []byte) {
		return c.do(http.MethodPost, ratePath, body)
	}

	res, body := rate(ana, map[string]any{"score": 5})
	expectProblem(t, "avaliar chamado ativo", res, body, http.StatusConflict, "ticket_not_resolved")

	pc.resolveTicket(t, tk.Id)

	for _, bad := range []map[string]any{{"score": 0}, {"score": 6}, {"score": 4, "comment": strings.Repeat("a", 1001)}} {
		res, body = rate(ana, bad)
		if res.StatusCode != http.StatusUnprocessableEntity && res.StatusCode != http.StatusBadRequest {
			t.Fatalf("avaliação inválida %v: %d %s", bad, res.StatusCode, body)
		}
	}
	res, body = rate(ana, map[string]any{"score": 4, "comment": "  Resolveram rápido.  "})
	expectStatus(t, "avaliar", res, body, http.StatusCreated)
	var got apitypes.PortalTicket
	mustJSON(t, body, &got)
	if got.Rating == nil || got.Rating.Score != 4 || got.Rating.Comment == nil || *got.Rating.Comment != "Resolveram rápido." {
		t.Fatalf("avaliação devolvida: %+v", got.Rating)
	}
	// Uma por chamado: nem a mesma conta nem a outra conta do cliente avaliam de novo.
	res, body = rate(ana, map[string]any{"score": 1})
	expectProblem(t, "avaliar de novo", res, body, http.StatusConflict, "already_rated")
	res, body = rate(bia, map[string]any{"score": 1})
	expectProblem(t, "outra conta avalia de novo", res, body, http.StatusConflict, "already_rated")
	items, _ := portalTicketList(t, bia)
	if len(items) != 1 || items[0].Rating == nil || items[0].Rating.Score != 4 {
		t.Fatalf("a outra conta vê a avaliação: %+v", items)
	}

	// A equipe vê, com a data da resolução avaliada.
	st := pc.staffTicket(t, tk.Id)
	if st.CustomerRating == nil || st.CustomerRating.Score != 4 || st.ResolvedAt == nil || !st.CustomerRating.ResolvedAt.Equal(*st.ResolvedAt) {
		t.Fatalf("avaliação para a equipe: %+v (resolvido em %v)", st.CustomerRating, st.ResolvedAt)
	}
	// Reaberto, a avaliação continua (da resolução anterior) e não há segunda.
	res, body = pc.patchTicket(st, map[string]any{"status": "in_progress", "resolution": nil, "next_action": "Voltar ao local", "next_action_due": "2030-01-10"})
	expectStatus(t, "reabrir", res, body, http.StatusOK)
	if st = pc.staffTicket(t, tk.Id); st.CustomerRating == nil || st.CustomerRating.Score != 4 {
		t.Fatalf("avaliação some ao reabrir: %+v", st.CustomerRating)
	}

	// Outro cliente: 404. Equipe na rota do portal: 403. Chamado inexistente: 404.
	_, token := pc.invite(t, pc.custB.Id)
	email := "portal-b-" + uuid.NewString()[:8] + "@exemplo.test"
	res, body = pc.redeem(token, email)
	expectStatus(t, "resgate B", res, body, http.StatusCreated)
	other := pc.s.newClient()
	other.login(email, portalPassword)
	res, body = rate(other, map[string]any{"score": 1})
	expectProblem(t, "outro cliente avalia", res, body, http.StatusNotFound, "not_found")
	res, body = rate(pc.owner, map[string]any{"score": 1})
	expectStatus(t, "equipe na rota do portal", res, body, http.StatusForbidden)
	res, body = ana.do(http.MethodPost, "/api/v1/portal/tickets/"+uuid.NewString()+"/rating", map[string]any{"score": 3})
	expectProblem(t, "chamado inexistente", res, body, http.StatusNotFound, "not_found")
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM audit_events WHERE action = 'customer.portal.ticket.rate' AND resource_id = $1", tk.Id); n != 1 {
		t.Fatalf("auditoria da avaliação: %d", n)
	}

	// Banco: avaliação não muda nem some; chamado ativo e autor que não é o cliente são recusados.
	requireAppSQLState(t, pc.ten, "alterar avaliação", "42501", "UPDATE ticket_ratings SET score = 1 WHERE ticket_id = $1", tk.Id)
	requireAppSQLState(t, pc.ten, "apagar avaliação", "42501", "DELETE FROM ticket_ratings WHERE ticket_id = $1", tk.Id)
	tk2 := pc.openTicket(t, ana, "Medidor sem leitura")
	requireAppSQLState(t, pc.ten, "avaliar ativo pelo banco", "23514",
		"INSERT INTO ticket_ratings (tenant_id, ticket_id, author_membership_id, score, resolved_at) SELECT app_current_tenant(), $1, a.membership_id, 5, now() FROM customer_portal_accounts a LIMIT 1", tk2.Id)
	pc.resolveTicket(t, tk2.Id)
	requireAppSQLState(t, pc.ten, "equipe como autora", "23514",
		"INSERT INTO ticket_ratings (tenant_id, ticket_id, author_membership_id, score, resolved_at) VALUES (app_current_tenant(), $1, $2, 5, now())",
		tk2.Id, pc.ten.OwnerMember)
}

// resolveTicket faz o caminho da equipe até resolver: triagem, responsável e resolução.
func (pc portalCase) resolveTicket(t *testing.T, id uuid.UUID) {
	t.Helper()
	st := pc.staffTicket(t, id)
	res, body := pc.patchTicket(st, map[string]any{"status": "triaged"})
	expectStatus(t, "triagem", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	res, body = pc.owner.do(http.MethodPut, "/api/v1/projects/"+pc.prjA.Id.String()+"/tickets/"+id.String()+"/assignee",
		map[string]any{"version": st.Version, "membership_id": pc.ten.OwnerMember})
	expectStatus(t, "atribuir", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	res, body = pc.patchTicket(st, map[string]any{"status": "resolved", "resolution": "Disjuntor trocado", "next_action": nil, "next_action_due": nil})
	expectStatus(t, "resolver", res, body, http.StatusOK)
}
