package app_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

func expectTicketChanged(t *testing.T, step string, st *sseConn, id string) {
	t.Helper()
	for {
		ev, ok := st.next(t, 3*time.Second)
		if !ok {
			t.Fatalf("%s: faltou ticket.changed", step)
		}
		if ev.Type != "ticket.changed" {
			continue
		}
		if ev.Data.AggregateID != id {
			t.Fatalf("%s: aviso de outro chamado: %+v", step, ev)
		}
		if strings.Contains(ev.Raw, "project_id") || strings.Contains(ev.Raw, "owner") {
			t.Fatalf("%s: aviso expôs o payload interno: %s", step, ev.Raw)
		}
		return
	}
}

func expectNoTicketChanged(t *testing.T, step string, st *sseConn) {
	t.Helper()
	for {
		ev, ok := st.next(t, 700*time.Millisecond)
		if !ok {
			return
		}
		if ev.Type == "ticket.changed" {
			t.Fatalf("%s: recebeu aviso fora do alcance: %+v", step, ev)
		}
	}
}

// ticket.changed (ADR 0050): escopo de empresa recebe; técnico só enquanto vinculado ao projeto; vendedor sem a
// permissão e outra empresa nunca.
func TestStreamTicketChangedRespectsReach(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := newTicketCase(t, s, "Solar SSE Chamado")
	other := s.newClient()
	other.login(newTenant(t, "Solar SSE Chamado Outra").OwnerEmail, ownerPassword)
	post, tech, seller, foreign := c.post.openStream(""), c.tech.openStream(""), c.seller.openStream(""), other.openStream("")

	res, body := c.open(c.cs.owner, "Antes do vínculo", nil)
	expectStatus(t, "abrir", res, body, http.StatusCreated)
	var tk apitypes.Ticket
	mustJSON(t, body, &tk)
	expectTicketChanged(t, "pós-venda", post, tk.Id.String())
	expectNoTicketChanged(t, "técnico sem vínculo", tech)

	res, body = c.cs.owner.do(http.MethodPost, c.cs.path+"/members", map[string]any{"membership_id": c.ten.Seller2Member})
	if res.StatusCode >= 300 {
		t.Fatalf("vincular: %d %s", res.StatusCode, body)
	}
	res, body = c.patch(c.cs.owner, tk, "triaged", nil)
	expectStatus(t, "triar", res, body, http.StatusOK)
	expectTicketChanged(t, "técnico vinculado", tech, tk.Id.String())

	res, body = c.cs.owner.do(http.MethodDelete, c.cs.path+"/members/"+c.ten.Seller2Member.String(), nil)
	if res.StatusCode >= 300 {
		t.Fatalf("desvincular: %d %s", res.StatusCode, body)
	}
	mustGet := func() {
		res, body = c.cs.owner.do(http.MethodGet, c.base+"/"+tk.Id.String(), nil)
		expectStatus(t, "ler", res, body, http.StatusOK)
		mustJSON(t, body, &tk)
	}
	mustGet()
	res, body = c.patch(c.cs.owner, tk, "triaged", map[string]any{"note": "mais uma"})
	expectStatus(t, "anotar", res, body, http.StatusOK)
	expectNoTicketChanged(t, "técnico desvinculado", tech)
	expectNoTicketChanged(t, "vendedor sem permissão", seller)
	expectNoTicketChanged(t, "outra empresa", foreign)
}

// O que o cliente faz no portal chega à equipe: abrir, escrever e avaliar. A resposta da equipe também avisa.
func TestStreamTicketChangedFromPortal(t *testing.T) {
	pc := newPortalCase(t, "Solar SSE Portal")
	cust := pc.customerClient(t)
	st := pc.owner.openStream("")
	tk := pc.openTicket(t, cust, "Inversor apagado")
	id := tk.Id.String()
	expectTicketChanged(t, "abertura", st, id)

	res, body := cust.do(http.MethodPost, "/api/v1/portal/tickets/"+id+"/messages", map[string]any{"body": "Voltou a apagar"})
	expectStatus(t, "mensagem do cliente", res, body, http.StatusCreated)
	expectTicketChanged(t, "mensagem do cliente", st, id)
	base := "/api/v1/projects/" + pc.prjA.Id.String() + "/tickets/" + id
	res, body = pc.owner.do(http.MethodPost, base+"/messages", map[string]any{"body": "Vamos ver"})
	expectStatus(t, "mensagem da equipe", res, body, http.StatusCreated)
	expectTicketChanged(t, "mensagem da equipe", st, id)

	cur := pc.staffTicket(t, tk.Id)
	res, body = pc.patchTicket(cur, map[string]any{"status": "triaged"})
	expectStatus(t, "triar", res, body, http.StatusOK)
	mustJSON(t, body, &cur)
	expectTicketChanged(t, "triagem", st, id)
	res, body = pc.owner.do(http.MethodPut, base+"/assignee", map[string]any{"version": cur.Version, "membership_id": pc.ten.OwnerMember})
	expectStatus(t, "atribuir", res, body, http.StatusOK)
	mustJSON(t, body, &cur)
	expectTicketChanged(t, "responsável", st, id)
	res, body = pc.patchTicket(cur, map[string]any{"status": "resolved", "resolution": "Trocado", "next_action": nil, "next_action_due": nil})
	expectStatus(t, "resolver", res, body, http.StatusOK)
	expectTicketChanged(t, "resolvido", st, id)
	res, body = cust.do(http.MethodPost, "/api/v1/portal/tickets/"+id+"/rating", map[string]any{"score": 5, "comment": nil})
	if res.StatusCode >= 300 {
		t.Fatalf("avaliar: %d %s", res.StatusCode, body)
	}
	expectTicketChanged(t, "avaliação", st, id)
}
