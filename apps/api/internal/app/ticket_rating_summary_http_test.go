package app_test

import (
	"net/http"
	"testing"

	"integradoras/api/internal/httpapi/apitypes"
)

// Painel das avaliações (ADR 0041): período, média com uma casa, notas, por responsável e alcance de quem vê.
func TestTicketRatingSummary(t *testing.T) {
	pc := newPortalCase(t, "Solar Avaliacoes Painel")
	summary := func(c *client, query string) apitypes.TicketRatingSummary {
		t.Helper()
		res, body := c.do(http.MethodGet, "/api/v1/tickets/ratings"+query, nil)
		expectStatus(t, "resumo "+query, res, body, http.StatusOK)
		var out apitypes.TicketRatingSummary
		mustJSON(t, body, &out)
		return out
	}
	empty := summary(pc.owner, "")
	if empty.Days != 30 || empty.Count != 0 || empty.Average != nil || len(empty.Scores) != 5 || len(empty.Items) != 0 || len(empty.ByAssignee) != 0 {
		t.Fatalf("resumo vazio: %+v", empty)
	}

	ana := pc.customerClient(t)
	rate := func(title string, score int, comment any) string {
		t.Helper()
		tk := pc.openTicket(t, ana, title)
		pc.resolveTicket(t, tk.Id)
		res, body := ana.do(http.MethodPost, "/api/v1/portal/tickets/"+tk.Id.String()+"/rating", map[string]any{"score": score, "comment": comment})
		expectStatus(t, "avaliar "+title, res, body, http.StatusCreated)
		return tk.Id.String()
	}
	old := rate("Chamado antigo", 4, nil)
	rate("Inversor desligando", 5, "Ótimo")
	rate("Medidor sem leitura", 2, "Demorou")
	ownerTenantExec(t, pc.ten.ID, "UPDATE ticket_ratings SET created_at = now() - interval '100 days' WHERE ticket_id = '"+old+"'")

	got := summary(pc.owner, "?days=30")
	if got.Count != 2 || got.Average == nil || *got.Average != 3.5 {
		t.Fatalf("30 dias: %+v", got)
	}
	want := map[int]int{5: 1, 4: 0, 3: 0, 2: 1, 1: 0}
	for i, sc := range got.Scores {
		if sc.Score != 5-i || sc.Count != want[sc.Score] {
			t.Fatalf("notas: %+v", got.Scores)
		}
	}
	owner := "Owner Solar Avaliacoes Painel"
	if len(got.ByAssignee) != 1 || got.ByAssignee[0].AssigneeName == nil || *got.ByAssignee[0].AssigneeName != owner ||
		got.ByAssignee[0].Count != 2 || got.ByAssignee[0].Average != 3.5 {
		t.Fatalf("por responsável: %+v", got.ByAssignee)
	}
	if len(got.Items) != 2 || got.Items[0].Title != "Medidor sem leitura" || got.Items[0].Score != 2 ||
		got.Items[0].Comment == nil || *got.Items[0].Comment != "Demorou" || got.Items[0].ProjectId != pc.prjA.Id {
		t.Fatalf("mais recentes: %+v", got.Items)
	}
	if year := summary(pc.owner, "?days=365"); year.Count != 3 || year.Average == nil || *year.Average != 3.7 || len(year.Items) != 3 {
		t.Fatalf("365 dias: %+v", year)
	}
	res, body := pc.owner.do(http.MethodGet, "/api/v1/tickets/ratings?days=7", nil)
	expectStatus(t, "período fora da lista", res, body, http.StatusBadRequest)

	// Alcance: técnico (escopo de projeto) só vê depois de vinculado ao projeto. Cliente do portal não entra.
	grantSystemRole(t, pc.ten, pc.ten.Seller2Member.String(), "internal_technician")
	tech := pc.s.newClient()
	tech.login(pc.ten.Seller2Email, sellerPassword)
	if out := summary(tech, ""); out.Count != 0 || len(out.Items) != 0 || len(out.ByAssignee) != 0 {
		t.Fatalf("técnico sem vínculo vê avaliações: %+v", out)
	}
	res, body = pc.owner.do(http.MethodPost, "/api/v1/projects/"+pc.prjA.Id.String()+"/members", map[string]any{"membership_id": pc.ten.Seller2Member})
	expectStatus(t, "vincular técnico", res, body, http.StatusOK)
	if out := summary(tech, ""); out.Count != 2 {
		t.Fatalf("técnico vinculado: %+v", out)
	}
	res, body = ana.do(http.MethodGet, "/api/v1/tickets/ratings", nil)
	expectStatus(t, "cliente no painel da equipe", res, body, http.StatusForbidden)
}
