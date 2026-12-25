package app_test

import (
	"net/http"
	"testing"
	"time"

	"integradoras/api/internal/httpapi/apitypes"
)

const portalEvents = "/api/v1/portal/events"

// expectPortalChanged: chegou aviso, e ele não carrega nada além do tipo e da impressão digital.
func expectPortalChanged(t *testing.T, step string, st *sseConn) string {
	t.Helper()
	ev, ok := st.next(t, 3*time.Second)
	if !ok || ev.Type != "portal.changed" {
		t.Fatalf("%s: faltou portal.changed: %+v (recebido=%v)", step, ev, ok)
	}
	if ev.Raw != "{}" || len(ev.ID) != 64 {
		t.Fatalf("%s: aviso com conteúdo a mais: %+v", step, ev)
	}
	return ev.ID
}

func expectQuiet(t *testing.T, step string, st *sseConn) {
	t.Helper()
	if ev, ok := st.next(t, 700*time.Millisecond); ok {
		t.Fatalf("%s: aviso indevido: %+v", step, ev)
	}
}

func ok2xx(t *testing.T, step string, res *http.Response, body []byte) {
	t.Helper()
	if res.StatusCode >= 300 {
		t.Fatalf("%s: %d %s", step, res.StatusCode, body)
	}
}

// Avisos do portal (ADR 0053): o cliente recebe quando muda algo que ele vê, e só isso; trabalho interno, outro cliente
// e outra empresa ficam em silêncio.
func TestPortalStreamOnlyWhatTheCustomerSees(t *testing.T) {
	pc := newPortalCase(t, "Solar SSE Portal")
	ana, bia := pc.customerClient(t), pc.customerB(t)
	foreignCase := newPortalCase(t, "Solar SSE Portal Outra")
	sa, sb := ana.openStreamAt(portalEvents, ""), bia.openStreamAt(portalEvents, "")
	sf := foreignCase.customerClient(t).openStreamAt(portalEvents, "")
	for n, st := range map[string]*sseConn{"A": sa, "B": sb, "outra empresa": sf} {
		expectPortalChanged(t, "primeiro aviso "+n, st)
	}
	prj := "/api/v1/projects/" + pc.prjA.Id.String()

	tk := pc.openTicket(t, ana, "Inversor desligando")
	expectPortalChanged(t, "chamado aberto", sa)
	base := prj + "/tickets/" + tk.Id.String()

	st := pc.staffTicket(t, tk.Id)
	res, body := pc.patchTicket(st, map[string]any{"status": "triaged"})
	expectStatus(t, "triagem", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	if portalTicketStatus(t, ana) != tk.Status {
		expectPortalChanged(t, "situação visível", sa)
	}

	// Trabalho interno: observação, prioridade e responsável.
	res, body = pc.patchTicket(st, map[string]any{"note": "cliente insistente", "priority": "high"})
	expectStatus(t, "nota interna", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	expectQuiet(t, "nota interna", sa)
	res, body = pc.owner.do(http.MethodPut, base+"/assignee", map[string]any{"version": st.Version, "membership_id": pc.ten.OwnerMember})
	ok2xx(t, "responsável", res, body)
	expectQuiet(t, "responsável", sa)
	// Chamado aberto pela equipe não aparece no portal.
	res, body = pc.owner.do(http.MethodPost, prj+"/tickets", map[string]any{"title": "Interno", "description": "Só da equipe",
		"priority": "normal", "opened_via": "phone", "asset_id": nil, "next_action": "Ver", "next_action_due": "2030-01-10"})
	ok2xx(t, "chamado interno", res, body)
	expectQuiet(t, "chamado da equipe", sa)

	res, body = pc.owner.do(http.MethodPost, base+"/messages", map[string]any{"body": "Vamos verificar."})
	expectStatus(t, "resposta", res, body, http.StatusCreated)
	expectPortalChanged(t, "resposta da equipe", sa)

	// Visita: marcar e mudar a data avisam; mudar só o serviço, não.
	res, body = pc.owner.do(http.MethodPost, base+"/work-orders", map[string]any{"technician_membership_id": pc.ten.OwnerMember,
		"scheduled_date": "2030-02-03", "period": "morning", "description": "Trocar disjuntor"})
	expectStatus(t, "visita", res, body, http.StatusCreated)
	expectPortalChanged(t, "visita marcada", sa)
	order := func(change map[string]any) {
		t.Helper()
		mustJSON(t, body, &st)
		wo := st.WorkOrders[0]
		req := map[string]any{"version": wo.Version, "technician_membership_id": wo.TechnicianMembershipId,
			"scheduled_date": wo.ScheduledDate.String(), "period": wo.Period, "description": wo.Description, "status": wo.Status, "outcome": nil}
		for k, v := range change {
			req[k] = v
		}
		res, body = pc.owner.do(http.MethodPatch, base+"/work-orders/"+wo.Id.String(), req)
		expectStatus(t, "mudar visita", res, body, http.StatusOK)
	}
	order(map[string]any{"description": "Trocar disjuntor e fusível"})
	expectQuiet(t, "serviço da visita", sa)
	order(map[string]any{"scheduled_date": "2030-02-04"})
	expectPortalChanged(t, "visita remarcada", sa)

	pc.staffSendPhoto(t, pc.owner, tk.Id, "quadro.png", fotoSintetica("quadro"))
	expectPortalChanged(t, "foto da equipe", sa)

	// Documento: publicar e retirar avisam; repetir a publicação, não.
	pc.publish(t, pc.docA.Id, true)
	expectPortalChanged(t, "documento publicado", sa)
	pc.publish(t, pc.docA.Id, true)
	expectQuiet(t, "publicação repetida", sa)
	pc.publish(t, pc.docA.Id, false)
	expectPortalChanged(t, "documento retirado", sa)

	// Projeto: instalação e equipamento.
	res, body = pc.owner.do(http.MethodPost, prj+"/installations", nil)
	ok2xx(t, "instalação", res, body)
	expectPortalChanged(t, "instalação planejada", sa)
	asset := func(kind, serial string) {
		t.Helper()
		res, body := pc.owner.do(http.MethodPost, prj+"/assets", map[string]any{"kind": kind, "manufacturer": "Sintético",
			"model": "M1", "serial": serial, "installation_id": nil})
		expectStatus(t, "equipamento "+kind, res, body, http.StatusCreated)
	}
	asset("module", "MOD-1") // o cliente não vê módulo
	expectQuiet(t, "módulo", sa)
	asset("inverter", "INV-1")
	expectPortalChanged(t, "inversor", sa)

	expectQuiet(t, "cliente B", sb)
	expectQuiet(t, "outra empresa", sf)
	pc.publish(t, pc.docB.Id, true)
	expectPortalChanged(t, "documento do cliente B", sb)
	expectQuiet(t, "documento do cliente B visto por A", sa)
}

func portalTicketStatus(t *testing.T, c *client) apitypes.PortalTicketStatus {
	t.Helper()
	items, _ := portalTicketList(t, c)
	return items[0].Status
}

// Reconexão: com a impressão digital atual não há aviso; se algo mudou enquanto estava fora, há um só.
func TestPortalStreamResume(t *testing.T) {
	pc := newPortalCase(t, "Solar SSE Portal Volta")
	ana := pc.customerClient(t)
	first := ana.openStreamAt(portalEvents, "")
	mark := expectPortalChanged(t, "primeiro", first)
	first.cancel()
	expectQuiet(t, "volta sem mudança", ana.openStreamAt(portalEvents, mark))
	pc.publish(t, pc.docA.Id, true)
	pc.openTicket(t, ana, "Enquanto estava fora")
	back := ana.openStreamAt(portalEvents, mark)
	if again := expectPortalChanged(t, "volta com mudança", back); again == mark {
		t.Fatal("impressão digital não mudou")
	}
	expectQuiet(t, "um aviso só", back)
	req, _ := http.NewRequest(http.MethodGet, pc.s.origin+portalEvents, nil)
	req.Header.Set("Last-Event-ID", "42")
	res, err := ana.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("Last-Event-ID inválido: %d", res.StatusCode)
	}
}

// Cada canal recusa o público do outro; revogar o acesso encerra o do cliente; a equipe não recebe o aviso do portal.
func TestPortalStreamAccess(t *testing.T) {
	pc := newPortalCase(t, "Solar SSE Portal Acesso")
	ana := pc.customerClient(t)
	res, body := pc.owner.do(http.MethodGet, portalEvents, nil)
	expectStatus(t, "equipe no canal do portal", res, body, http.StatusForbidden)
	res, body = ana.do(http.MethodGet, "/api/v1/events", nil)
	expectProblem(t, "cliente no canal da equipe", res, body, http.StatusForbidden, "portal_account")
	res, body = pc.s.newClient().do(http.MethodGet, portalEvents, nil)
	expectStatus(t, "sem sessão", res, body, http.StatusUnauthorized)

	staff := pc.owner.openStream("")
	st := ana.openStreamAt(portalEvents, "")
	expectPortalChanged(t, "primeiro", st)
	pc.publish(t, pc.docA.Id, true)
	expectPortalChanged(t, "publicação", st)
	expectQuiet(t, "equipe", staff)

	res, body = pc.owner.do(http.MethodGet, "/api/v1/customers/"+pc.custA.Id.String()+"/portal-access", nil)
	expectStatus(t, "acessos", res, body, http.StatusOK)
	var acc apitypes.PortalAccess
	mustJSON(t, body, &acc)
	res, body = pc.owner.do(http.MethodPost, "/api/v1/members/"+acc.Accounts[0].MembershipId.String()+"/revoke", nil)
	ok2xx(t, "revogar", res, body)
	endsWithSessionChanged(t, st)
}
