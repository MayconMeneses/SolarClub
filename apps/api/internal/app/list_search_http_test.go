package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// Busca das listas (ADR 0047): acha sem acento nem maiúscula, trata % e _ como texto e nunca sai do alcance de quem
// busca nem da empresa.
func TestListSearchStaysInReach(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Busca")
	g := newTenant(t, "Solar Busca Vizinha")
	login := func(email, password string) *client {
		c := s.newClient()
		c.login(email, password)
		return c
	}
	seller, colleague, neighbor := login(f.SellerEmail, sellerPassword), login(f.Seller2Email, sellerPassword), login(g.SellerEmail, sellerPassword)
	create := func(c *client, name, contact, title string) apitypes.Opportunity {
		t.Helper()
		res, body := c.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": name})
		expectStatus(t, "cliente", res, body, http.StatusCreated)
		var cust apitypes.Customer
		mustJSON(t, body, &cust)
		res, body = c.do(http.MethodPost, "/api/v1/customers/"+cust.Id.String()+"/contacts", map[string]any{"name": contact})
		expectStatus(t, "contato", res, body, http.StatusCreated)
		res, body = c.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": title})
		expectStatus(t, "oportunidade", res, body, http.StatusCreated)
		var opp apitypes.Opportunity
		mustJSON(t, body, &opp)
		return opp
	}
	create(seller, "João Conceição", "Íris Araújo", "Usina do Galpão")
	create(seller, "Padaria 100% Sol", "Beto", "Telhado_norte")
	create(colleague, "João da Colega", "Íris Colega", "Usina da colega")
	create(neighbor, "João Vizinho", "Íris Vizinha", "Usina vizinha")

	customers := func(c *client, search string) string {
		t.Helper()
		res, body := c.do(http.MethodGet, "/api/v1/customers?search="+url.QueryEscape(search), nil)
		expectStatus(t, "buscar clientes "+search, res, body, http.StatusOK)
		var p apitypes.CustomerPage
		mustJSON(t, body, &p)
		var names []string
		for _, x := range p.Items {
			names = append(names, x.DisplayName)
		}
		return strings.Join(names, "|")
	}
	opportunities := func(c *client, search string) string {
		t.Helper()
		res, body := c.do(http.MethodGet, "/api/v1/opportunities?search="+url.QueryEscape(search), nil)
		expectStatus(t, "buscar oportunidades "+search, res, body, http.StatusOK)
		var p apitypes.OpportunityPage
		mustJSON(t, body, &p)
		var titles []string
		for _, x := range p.Items {
			titles = append(titles, x.Title)
		}
		return strings.Join(titles, "|")
	}
	owner := login(f.OwnerEmail, ownerPassword)
	for _, c := range []struct{ what, got, want string }{
		{"sem acento", customers(seller, "joao conc"), "João Conceição"},
		{"com acento e maiúscula", customers(seller, " JOÃO "), "João Conceição"},
		{"pelo contato", customers(seller, "iris"), "João Conceição"},
		{"porcentagem é texto", customers(seller, "%"), "Padaria 100% Sol"},
		{"só espaços não busca", customers(seller, "   "), "João Conceição|Padaria 100% Sol"},
		{"sem resultado", customers(seller, "vizinho"), ""},
		{"proprietária vê a empresa", customers(owner, "joao"), "João Conceição|João da Colega"},
		{"pelo título", opportunities(seller, "galpao"), "Usina do Galpão"},
		{"pelo cliente", opportunities(seller, "conceicao"), "Usina do Galpão"},
		{"sublinhado é texto", opportunities(seller, "_"), "Telhado_norte"},
		{"colega não aparece", opportunities(seller, "colega"), ""},
		{"vizinha não aparece", opportunities(owner, "vizinha"), ""},
	} {
		if c.got != c.want {
			t.Errorf("%s: veio %q, esperado %q", c.what, c.got, c.want)
		}
	}
	for _, path := range []string{"customers", "opportunities", "projects"} {
		res, body := seller.do(http.MethodGet, "/api/v1/"+path+"?search="+strings.Repeat("a", 101), nil)
		expectStatus(t, path+" busca longa demais", res, body, http.StatusBadRequest)
		res, body = seller.do(http.MethodGet, "/api/v1/"+path+"?search=%00", nil)
		expectStatus(t, path+" byte nulo", res, body, http.StatusBadRequest)
	}
}

// A lista de projetos mostra a etapa da instalação mais recente e busca só no alcance de quem pede.
func TestProjectListStageAndSearch(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Etapa")
	cs := newChecklistSetup(t, s, ten)
	list := func(c *client, search string) []apitypes.Project {
		t.Helper()
		res, body := c.do(http.MethodGet, "/api/v1/projects?search="+url.QueryEscape(search), nil)
		expectStatus(t, "projetos "+search, res, body, http.StatusOK)
		var p apitypes.ProjectPage
		mustJSON(t, body, &p)
		return p.Items
	}
	if got := list(cs.owner, cs.project.Code); len(got) != 1 || got[0].InstallationStatus != nil {
		t.Fatalf("sem instalação: %+v", got)
	}
	res, body := cs.owner.do(http.MethodPost, cs.path+"/installations", nil)
	expectStatus(t, "abrir instalação", res, body, http.StatusCreated)
	got := list(cs.owner, strings.ToLower(cs.project.CustomerName))
	if len(got) != 1 || got[0].InstallationStatus == nil || *got[0].InstallationStatus != apitypes.InstallationStatusPlanned {
		t.Fatalf("instalação planejada: %+v", got)
	}
	if got := list(cs.owner, "não existe"); len(got) != 0 {
		t.Fatalf("busca sem resultado: %+v", got)
	}
	colleague := s.newClient()
	colleague.login(ten.Seller2Email, sellerPassword)
	if got := list(colleague, cs.project.Code); len(got) != 0 {
		t.Fatalf("vendedora colega achou o projeto do outro: %+v", got)
	}
}

// Próxima ação atrasada: só com data vencida e oportunidade em aberto.
func TestOpportunityNextActionOverdue(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Atraso")
	c, opp := salesFlow(t, s, f)
	path := "/api/v1/opportunities/" + opp.Id.String()
	patch := func(what string, change map[string]any, want bool) {
		t.Helper()
		payload := map[string]any{"version": opp.Version, "title": opp.Title, "stage": opp.Stage, "owner_membership_id": opp.OwnerMembershipId,
			"estimated_value_cents": nil, "next_action": opp.NextAction, "next_action_due": opp.NextActionDue, "lost_reason": nil}
		for k, v := range change {
			payload[k] = v
		}
		res, body := c.do(http.MethodPatch, path, payload)
		expectStatus(t, what, res, body, http.StatusOK)
		mustJSON(t, body, &opp)
		if opp.NextActionOverdue != want {
			t.Errorf("%s: atrasada=%v, esperado %v", what, opp.NextActionOverdue, want)
		}
		res, body = c.do(http.MethodGet, "/api/v1/opportunities", nil)
		expectStatus(t, "lista", res, body, http.StatusOK)
		var p apitypes.OpportunityPage
		mustJSON(t, body, &p)
		if len(p.Items) != 1 || p.Items[0].NextActionOverdue != want {
			t.Errorf("%s na lista: %+v", what, p.Items)
		}
	}
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }
	if opp.NextActionOverdue {
		t.Error("sem próxima ação não atrasa")
	}
	patch("vencida", map[string]any{"next_action": "Ligar", "next_action_due": day(-2)}, true)
	patch("futura", map[string]any{"next_action": "Ligar", "next_action_due": day(2)}, false)
	patch("vencida de novo", map[string]any{"next_action": "Ligar", "next_action_due": day(-2)}, true)
	patch("perdida", map[string]any{"stage": "lost", "lost_reason": "Desistiu"}, false)
}
