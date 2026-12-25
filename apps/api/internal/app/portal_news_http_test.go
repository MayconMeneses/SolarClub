package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"integradoras/api/internal/httpapi/apitypes"
)

// Novidades do chamado no portal (ADR 0044): foto da equipe, visita marcada, remarcada ou cancelada e chamado resolvido
// avisam cada conta; mudança interna (técnico, serviço, início da visita, triagem) não avisa nem aparece.
func TestPortalTicketNews(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Novidades")
	ana, bia := pc.customerClient(t), pc.customerClient(t)
	tk := pc.openTicket(t, ana, "Inversor desligando")
	otherTk := pc.openTicket(t, ana, "Medidor sem leitura")
	base := "/api/v1/projects/" + pc.prjA.Id.String() + "/tickets/" + tk.Id.String()
	var raw string
	view := func(c *client, id uuid.UUID) apitypes.PortalTicket {
		t.Helper()
		items, body := portalTicketList(t, c)
		raw = string(body)
		for _, x := range items {
			if x.Id == id {
				if x.Unread != (len(x.News) > 0) {
					t.Fatalf("unread não bate com news: %s", raw)
				}
				return x
			}
		}
		t.Fatalf("chamado fora da lista: %s", raw)
		return apitypes.PortalTicket{}
	}
	// kinds escreve cada novidade como "tipo" ou "tipo data período", na ordem da resposta.
	kinds := func(c *client) []string {
		t.Helper()
		out := []string{}
		for _, n := range view(c, tk.Id).News {
			k := string(n.Kind)
			if n.Visit != nil {
				k += " " + n.Visit.ScheduledDate.String() + " " + string(n.Visit.Period)
			}
			out = append(out, k)
		}
		return out
	}
	want := func(step string, c *client, exp ...string) {
		t.Helper()
		if got := kinds(c); !slices.Equal(got, exp) {
			t.Fatalf("%s: novidades %q, esperava %q", step, got, exp)
		}
	}
	seen := func(c *client, upTo time.Time) {
		t.Helper()
		res, body := c.do(http.MethodPost, "/api/v1/portal/tickets/"+tk.Id.String()+"/read", map[string]any{"read_up_to": upTo})
		expectStatus(t, "marcar como visto", res, body, http.StatusNoContent)
	}
	seeAll := func(c *client) {
		t.Helper()
		news := view(c, tk.Id).News
		seen(c, news[len(news)-1].HappenedAt)
		want("depois de marcar", c)
	}
	order := func(method, path string, status int, body map[string]any) apitypes.WorkOrder {
		t.Helper()
		res, b := pc.owner.do(method, path, body)
		expectStatus(t, "ordem de serviço", res, b, status)
		var cur apitypes.Ticket
		mustJSON(t, b, &cur)
		for _, x := range cur.WorkOrders {
			if x.Description == body["description"] {
				return x
			}
		}
		t.Fatalf("ordem não volta: %s", b)
		return apitypes.WorkOrder{}
	}
	schedule := func(date, period, desc string) apitypes.WorkOrder {
		t.Helper()
		return order(http.MethodPost, base+"/work-orders", http.StatusCreated, map[string]any{
			"technician_membership_id": pc.ten.OwnerMember, "scheduled_date": date, "period": period, "description": desc})
	}
	change := func(wo apitypes.WorkOrder, extra map[string]any) apitypes.WorkOrder {
		t.Helper()
		b := map[string]any{"version": wo.Version, "technician_membership_id": wo.TechnicianMembershipId,
			"scheduled_date": wo.ScheduledDate.String(), "period": wo.Period, "description": wo.Description, "status": wo.Status, "outcome": nil}
		for k, v := range extra {
			b[k] = v
		}
		return order(http.MethodPatch, base+"/work-orders/"+wo.Id.String(), http.StatusOK, b)
	}

	want("chamado recém-aberto", ana)
	// Triagem e responsável são assunto da equipe.
	st := pc.staffTicket(t, tk.Id)
	res, body := pc.patchTicket(st, map[string]any{"status": "triaged"})
	expectStatus(t, "triagem", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	res, body = pc.owner.do(http.MethodPut, base+"/assignee", map[string]any{"version": st.Version, "membership_id": pc.ten.OwnerMember})
	expectStatus(t, "atribuir", res, body, http.StatusOK)
	want("triagem e responsável", ana)

	// Foto: a do cliente não avisa; a da equipe só avisa depois de verificada.
	custPhoto := pc.sendPhoto(t, ana, tk.Id, fotoSintetica("cliente"))
	pc.verifyPhoto(t, custPhoto)
	want("foto do cliente", ana)
	staffPhoto := pc.staffSendPhoto(t, pc.owner, tk.Id, "equipe.png", fotoSintetica("equipe"))
	want("foto da equipe em verificação", ana)
	pc.verifyPhoto(t, staffPhoto)
	want("foto da equipe", ana, "photo")
	seeAll(ana)
	want("a outra conta continua com o aviso", bia, "photo")

	// Visita: marcada, remarcada e cancelada avisam; técnico, serviço e início, não.
	visit := schedule("2030-02-03", "afternoon", "SEGREDO-OS trocar disjuntor")
	want("visita marcada", ana, "visit_scheduled 2030-02-03 afternoon")
	shown := view(ana, tk.Id).News[0].HappenedAt
	visit = change(visit, map[string]any{"scheduled_date": "2030-02-05"})
	want("marcada e remarcada sem ver", ana, "visit_scheduled 2030-02-05 afternoon")
	seen(ana, shown)
	want("remarcada depois do que a tela mostrou", ana, "visit_changed 2030-02-05 afternoon")
	seeAll(ana)
	visit = change(visit, map[string]any{"description": "SEGREDO-OS trocar inversor"})
	want("mudou só o serviço", ana)
	visit = change(visit, map[string]any{"period": "morning"})
	want("mudou o período", ana, "visit_changed 2030-02-05 morning")
	seeAll(ana)
	visit = change(visit, map[string]any{"status": "in_progress"})
	want("visita começou", ana)
	// Peça usada é assunto da equipe (ADR 0052): não avisa nem aparece.
	res, body = pc.owner.do(http.MethodPost, base+"/work-orders/"+visit.Id.String()+"/parts", map[string]any{
		"description": "SEGREDO-PECA disjuntor", "quantity": "1", "unit": "un"})
	expectStatus(t, "peça usada", res, body, http.StatusCreated)
	want("peça usada", ana)
	if strings.Contains(raw, "SEGREDO") {
		t.Fatalf("o portal mostra a peça: %s", raw)
	}
	// Responder não apaga o aviso de visita: a cancelada sai da lista, e o aviso é o único lugar que conta.
	visit = change(visit, map[string]any{"status": "cancelled", "outcome": "SEGREDO-MOTIVO técnico doente"})
	reply := func(text string) {
		t.Helper()
		res, body := ana.do(http.MethodPost, "/api/v1/portal/tickets/"+tk.Id.String()+"/messages", map[string]any{"body": text})
		expectStatus(t, "cliente responde", res, body, http.StatusCreated)
	}
	reply("Tudo certo?")
	want("cancelada, depois de responder", ana, "visit_cancelled 2030-02-05 morning")
	if v := view(ana, tk.Id).Visits; len(v) != 0 {
		t.Fatalf("visita cancelada na lista: %+v", v)
	}
	for _, secret := range []string{"SEGREDO", "Owner ", pc.ten.OwnerMember.String(), visit.Id.String()} {
		if strings.Contains(raw, secret) {
			t.Fatalf("o portal mostra %q: %s", secret, raw)
		}
	}
	seeAll(ana)
	// Visita que já terminou não é novidade.
	done := schedule("2030-03-01", "full_day", "SEGREDO-OS vistoria")
	done = change(done, map[string]any{"status": "in_progress"})
	change(done, map[string]any{"status": "completed", "outcome": "SEGREDO-RESULTADO ok"})
	want("visita concluída", ana)

	// Resolver avisa; reabrir tira o aviso; resolver de novo avisa de novo. Mensagem e resolução convivem, em ordem.
	resolve := func(status string, resolution any) {
		t.Helper()
		extra := map[string]any{"status": status, "resolution": resolution, "note": "SEGREDO-NOTA", "next_action": nil, "next_action_due": nil}
		if status == "in_progress" {
			extra["next_action"], extra["next_action_due"] = "SEGREDO-ACAO revisar", "2030-04-01"
		}
		res, body := pc.patchTicket(pc.staffTicket(t, tk.Id), extra)
		expectStatus(t, "chamado para "+status, res, body, http.StatusOK)
	}
	res, body = pc.owner.do(http.MethodPost, base+"/messages", map[string]any{"body": "Serviço feito."})
	expectStatus(t, "mensagem da equipe", res, body, http.StatusCreated)
	resolve("resolved", "SEGREDO-RESOLUCAO disjuntor trocado")
	want("resolvido", ana, "message", "resolved")
	if strings.Contains(raw, "SEGREDO") {
		t.Fatalf("texto interno no portal: %s", raw)
	}
	resolve("in_progress", nil)
	want("reaberto", ana, "message")
	resolve("resolved", "SEGREDO-RESOLUCAO agora sim")
	seeAll(ana)
	// Fechar um chamado já resolvido não muda nada para o cliente.
	resolve("closed", "SEGREDO-RESOLUCAO agora sim")
	want("fechado depois de resolvido", ana)
	want("a outra conta vê tudo o que perdeu", bia, "photo", "visit_cancelled 2030-02-05 morning", "message", "resolved")
	if n := view(ana, otherTk.Id).News; len(n) != 0 {
		t.Fatalf("novidade em outro chamado: %+v", n)
	}
	// No banco: a marca de remarcação só cabe em evento de visita.
	requireAppSQLState(t, pc.ten, "remarcação fora de visita", "23514",
		"INSERT INTO ticket_events (id, tenant_id, ticket_id, kind, visit_moved, actor_membership_id) VALUES ($1, app_current_tenant(), $2, 'updated', true, $3)",
		uuid.New(), tk.Id, pc.ten.OwnerMember)
}
