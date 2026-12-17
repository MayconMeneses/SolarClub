package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/httpapi/apitypes"
)

// Visita técnica no chamado do portal (ADR 0042): o cliente vê data, período e situação das visitas agendadas ou em
// andamento do próprio chamado, e nada do que é da equipe (técnico, serviço, resultado).
func TestPortalTicketVisits(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Visitas")
	ana := pc.customerClient(t)
	tk := pc.openTicket(t, ana, "Inversor desligando")
	other := pc.openTicket(t, ana, "Medidor sem leitura")
	st := pc.staffTicket(t, tk.Id)
	res, body := pc.patchTicket(st, map[string]any{"status": "triaged"})
	expectStatus(t, "triagem", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	base := "/api/v1/projects/" + pc.prjA.Id.String() + "/tickets/" + tk.Id.String()
	res, body = pc.owner.do(http.MethodPut, base+"/assignee", map[string]any{"version": st.Version, "membership_id": pc.ten.OwnerMember})
	expectStatus(t, "atribuir", res, body, http.StatusOK)

	schedule := func(date, period, desc string) apitypes.WorkOrder {
		t.Helper()
		res, body := pc.owner.do(http.MethodPost, base+"/work-orders", map[string]any{"technician_membership_id": pc.ten.OwnerMember,
			"scheduled_date": date, "period": period, "description": desc})
		expectStatus(t, "agendar "+desc, res, body, http.StatusCreated)
		var cur apitypes.Ticket
		mustJSON(t, body, &cur)
		for _, x := range cur.WorkOrders {
			if x.Description == desc {
				return x
			}
		}
		t.Fatalf("ordem agendada não volta: %s", body)
		return apitypes.WorkOrder{}
	}
	move := func(wo apitypes.WorkOrder, status string, outcome any) apitypes.WorkOrder {
		t.Helper()
		res, body := pc.owner.do(http.MethodPatch, base+"/work-orders/"+wo.Id.String(), map[string]any{"version": wo.Version,
			"technician_membership_id": wo.TechnicianMembershipId, "scheduled_date": wo.ScheduledDate.String(), "period": wo.Period,
			"description": wo.Description, "status": status, "outcome": outcome})
		expectStatus(t, "ordem para "+status, res, body, http.StatusOK)
		var cur apitypes.Ticket
		mustJSON(t, body, &cur)
		for _, x := range cur.WorkOrders {
			if x.Id == wo.Id {
				return x
			}
		}
		t.Fatalf("ordem sumiu: %s", body)
		return wo
	}
	visit := schedule("2030-02-03", "afternoon", "SEGREDO-OS trocar disjuntor")
	done := schedule("2030-01-20", "morning", "SEGREDO-OS medir strings")
	done = move(move(done, "in_progress", nil), "completed", "SEGREDO-RESULTADO tudo certo")
	move(schedule("2030-01-25", "full_day", "SEGREDO-OS cancelada"), "cancelled", "SEGREDO-MOTIVO cliente viajou")

	listRaw := func() ([]apitypes.PortalTicket, []byte) {
		t.Helper()
		res, body := ana.do(http.MethodGet, "/api/v1/portal/tickets", nil)
		expectStatus(t, "lista do portal", res, body, http.StatusOK)
		var l apitypes.PortalTicketList
		mustJSON(t, body, &l)
		return l.Items, body
	}
	byID := func(items []apitypes.PortalTicket, id uuid.UUID) apitypes.PortalTicket {
		t.Helper()
		for _, x := range items {
			if x.Id == id {
				return x
			}
		}
		t.Fatalf("chamado %s fora da lista", id)
		return apitypes.PortalTicket{}
	}
	items, raw := listRaw()
	got := byID(items, tk.Id).Visits
	if len(got) != 1 || got[0].ScheduledDate.String() != "2030-02-03" || got[0].Period != apitypes.Afternoon || got[0].Status != apitypes.PortalVisitStatusScheduled {
		t.Fatalf("visitas do chamado: %+v", got)
	}
	if v := byID(items, other.Id).Visits; v == nil || len(v) != 0 {
		t.Fatalf("visita de outro chamado aparece: %+v", v)
	}
	for _, secret := range []string{"SEGREDO", "Owner ", pc.ten.OwnerMember.String(), "technician", "description\":\"SEG", "outcome", visit.Id.String(), done.Id.String()} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("o portal mostra %q: %s", secret, raw)
		}
	}
	move(visit, "in_progress", nil)
	items, _ = listRaw()
	if got = byID(items, tk.Id).Visits; len(got) != 1 || got[0].Status != apitypes.PortalVisitStatusInProgress {
		t.Fatalf("visita em andamento: %+v", got)
	}
	// O chamado único (depois de escrever) traz as mesmas visitas.
	res, body = ana.do(http.MethodPost, "/api/v1/portal/tickets/"+tk.Id.String()+"/messages", map[string]any{"body": "Combinado."})
	expectStatus(t, "mensagem", res, body, http.StatusCreated)
	var one apitypes.PortalTicket
	mustJSON(t, body, &one)
	if len(one.Visits) != 1 || strings.Contains(string(body), "SEGREDO") {
		t.Fatalf("chamado após mensagem: %s", body)
	}
}
