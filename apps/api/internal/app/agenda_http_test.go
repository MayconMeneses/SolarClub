package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// Agenda com visitas de pós-venda (ADR 0045): cada lista segue a própria permissão e o próprio alcance; só ordem
// aberta aparece, dentro do período; a instalação traz a equipe.
func TestAgendaWorkOrders(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := newTicketCase(t, s, "Solar Agenda")
	owner := c.cs.owner
	agenda := func(name string, cl *client, query string) apitypes.Agenda {
		t.Helper()
		res, body := cl.do(http.MethodGet, "/api/v1/agenda"+query, nil)
		expectStatus(t, "agenda: "+name, res, body, http.StatusOK)
		var ag apitypes.Agenda
		mustJSON(t, body, &ag)
		if ag.Items == nil || ag.WorkOrders == nil || ag.Surveys == nil {
			t.Fatalf("%s: listas vazias vêm como [], não null: %s", name, body)
		}
		return ag
	}
	expect := func(name string, cl *client, query string, installations, workOrders int) apitypes.Agenda {
		t.Helper()
		ag := agenda(name, cl, query)
		if len(ag.Items) != installations || len(ag.WorkOrders) != workOrders {
			t.Fatalf("%s: esperava %d instalações e %d visitas, veio %d e %d", name, installations, workOrders, len(ag.Items), len(ag.WorkOrders))
		}
		return ag
	}
	const feb3 = "?from=2030-02-01&days=5"

	// Dia de campo e visita de pós-venda no mesmo dia (2030-02-03).
	link := func(m uuid.UUID) {
		t.Helper()
		res, body := owner.do(http.MethodPost, c.cs.path+"/members", map[string]any{"membership_id": m})
		expectStatus(t, "vincular", res, body, http.StatusOK)
	}
	link(c.ten.Seller2Member)
	res, body := owner.do(http.MethodPost, c.cs.path+"/installations", nil)
	expectStatus(t, "planejar", res, body, http.StatusCreated)
	var in apitypes.Installation
	mustJSON(t, body, &in)
	ip := c.cs.path + "/installations/" + in.Id.String()
	res, body = owner.do(http.MethodPost, ip+"/visits", map[string]any{"visit_date": "2030-02-03", "period": "full_day", "notes": nil})
	expectStatus(t, "dia de campo", res, body, http.StatusCreated)
	if ag := expect("sem equipe", owner, feb3, 1, 0); ag.Items[0].Team == nil || len(ag.Items[0].Team) != 0 {
		t.Fatalf("instalação sem equipe vem com []: %+v", ag.Items[0])
	}
	res, body = owner.do(http.MethodPut, ip+"/team/"+c.ten.Seller2Member.String(), nil)
	expectStatus(t, "equipe", res, body, http.StatusOK)

	res, body = c.open(c.post, "Inversor sem comunicação", nil)
	expectStatus(t, "abrir chamado", res, body, http.StatusCreated)
	var tk apitypes.Ticket
	mustJSON(t, body, &tk)
	res, body = c.createWO(c.post, tk, c.ten.Seller2Member, "morning", "Medir strings")
	expectStatus(t, "agendar visita", res, body, http.StatusCreated)
	mustJSON(t, body, &tk)
	wo := tk.WorkOrders[0]

	ag := expect("pós-venda", c.post, feb3, 1, 1)
	got := ag.WorkOrders[0]
	if got.Id != wo.Id || got.ScheduledDate.String() != "2030-02-03" || got.Period != "morning" || got.Status != "scheduled" ||
		got.Description != "Medir strings" || got.Technician.MembershipId != c.ten.Seller2Member || got.Technician.Name != wo.TechnicianName ||
		got.TicketId != tk.Id || got.TicketTitle != tk.Title || got.ProjectId != ag.Items[0].ProjectId ||
		got.ProjectCode != ag.Items[0].ProjectCode || got.ProjectName != ag.Items[0].ProjectName {
		t.Fatalf("visita na agenda: %+v", got)
	}
	if team := ag.Items[0].Team; len(team) != 1 || team[0].MembershipId != c.ten.Seller2Member || team[0].Name != wo.TechnicianName {
		t.Fatalf("equipe na agenda: %+v", team)
	}
	expect("proprietária", owner, feb3, 1, 1)
	expect("técnico vinculado", c.tech, feb3, 1, 1)

	// Sem ticket.record.read: as instalações continuam, as visitas não aparecem.
	expect("vendedor da venda", c.seller, feb3, 1, 0)
	fin := s.newClient()
	fin.login(c.ten.FinanceEmail, sellerPassword)
	expect("financeiro", fin, feb3, 1, 0)
	// Alcances diferentes: vê projetos pela empresa (financeiro) e chamados só dos projetos vinculados (técnico).
	grantSystemRole(t, c.ten, c.ten.FinanceMember.String(), "internal_technician")
	expect("financeiro e técnico sem vínculo", fin, feb3, 1, 0)
	link(c.ten.FinanceMember)
	expect("financeiro e técnico vinculado", fin, feb3, 1, 1)

	// Outra empresa não vê nada.
	other := newTicketCase(t, s, "Solar Vizinha")
	expect("outra empresa", other.cs.owner, feb3, 0, 0)

	// Os dois limites do período entram; um dia fora, não.
	expect("último dia", c.post, "?from=2030-02-01&days=3", 1, 1)
	expect("primeiro dia", c.post, "?from=2030-02-03&days=1", 1, 1)
	expect("termina na véspera", c.post, "?from=2030-02-01&days=2", 0, 0)
	expect("começa no dia seguinte", c.post, "?from=2030-02-04&days=5", 0, 0)

	// Em execução continua; concluída e cancelada saem.
	res, body = c.patchWO(c.post, tk, wo, "in_progress", nil)
	expectStatus(t, "iniciar", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if ag = expect("em execução", c.post, feb3, 1, 1); ag.WorkOrders[0].Status != "in_progress" {
		t.Fatalf("em execução: %+v", ag.WorkOrders[0])
	}
	res, body = c.patchWO(c.post, tk, tk.WorkOrders[0], "completed", map[string]any{"outcome": "Conector refeito"})
	expectStatus(t, "concluir", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	expect("concluída sai", c.post, feb3, 1, 0)
	res, body = c.createWO(c.post, tk, c.ten.Seller2Member, "afternoon", "Voltar")
	expectStatus(t, "segunda visita", res, body, http.StatusCreated)
	mustJSON(t, body, &tk)
	expect("segunda visita", c.post, feb3, 1, 1)
	for _, w := range tk.WorkOrders {
		if w.Status == "scheduled" {
			res, body = c.patchWO(c.post, tk, w, "cancelled", map[string]any{"outcome": "Cliente viajou"})
			expectStatus(t, "cancelar", res, body, http.StatusOK)
		}
	}
	expect("cancelada sai", c.post, feb3, 1, 0)
}

// Vistoria na agenda (ADR 0051): só a agendada, dentro do período, no alcance do projeto.
func TestAgendaSurveys(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := newTicketCase(t, s, "Solar Agenda Vistoria")
	owner := c.cs.owner
	expect := func(name string, cl *client, query string, want int) []apitypes.AgendaSurvey {
		t.Helper()
		res, body := cl.do(http.MethodGet, "/api/v1/agenda"+query, nil)
		expectStatus(t, "agenda: "+name, res, body, http.StatusOK)
		var ag apitypes.Agenda
		mustJSON(t, body, &ag)
		if len(ag.Surveys) != want {
			t.Fatalf("%s: esperava %d vistorias, veio %s", name, want, body)
		}
		return ag.Surveys
	}
	const feb = "?from=2030-02-01&days=5"
	res, body := owner.do(http.MethodPost, c.cs.path+"/surveys", map[string]any{"scheduled_for": "2030-02-03"})
	expectStatus(t, "agendar vistoria", res, body, http.StatusCreated)
	var v apitypes.SiteSurvey
	mustJSON(t, body, &v)
	got := expect("proprietária", owner, feb, 1)[0]
	if got.Id != v.Id || got.ScheduledFor.String() != "2030-02-03" || got.Assignee.MembershipId != v.AssigneeMembershipId ||
		got.Assignee.Name != v.AssigneeName || got.ProjectCode == "" || got.ProjectName == "" || !strings.HasSuffix(c.cs.path, got.ProjectId.String()) {
		t.Fatalf("vistoria na agenda: %+v", got)
	}
	expect("vendedor da venda", c.seller, feb, 1)
	expect("técnico sem vínculo", c.tech, feb, 0)
	res, body = owner.do(http.MethodPost, c.cs.path+"/members", map[string]any{"membership_id": c.ten.Seller2Member})
	expectStatus(t, "vincular", res, body, http.StatusOK)
	expect("técnico vinculado", c.tech, feb, 1)
	expect("outra empresa", newTicketCase(t, s, "Solar Vizinha Vistoria").cs.owner, feb, 0)

	expect("último dia", owner, "?from=2030-02-01&days=3", 1)
	expect("primeiro dia", owner, "?from=2030-02-03&days=1", 1)
	expect("termina na véspera", owner, "?from=2030-02-01&days=2", 0)
	expect("começa no dia seguinte", owner, "?from=2030-02-04&days=5", 0)

	res, body = owner.do(http.MethodPatch, c.cs.path+"/surveys/"+v.Id.String(), map[string]any{"version": v.Version, "status": "cancelled",
		"scheduled_for": "2030-02-03", "assignee_membership_id": v.AssigneeMembershipId, "performed_on": nil, "roof_type": nil,
		"usable_area_m2": nil, "shading_notes": nil, "findings": nil, "cancel_reason": "Cliente viajou"})
	expectStatus(t, "cancelar vistoria", res, body, http.StatusOK)
	expect("cancelada sai", owner, feb, 0)
}
