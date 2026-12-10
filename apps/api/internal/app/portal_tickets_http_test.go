package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/httpapi/apitypes"
)

// Chamados do portal (ADR 0032): isolamento, o que o cliente não pode ver, conversa, limites e regras do banco.

func (pc portalCase) openTicket(t *testing.T, cust *client, title string) apitypes.PortalTicket {
	t.Helper()
	res, body := cust.do(http.MethodPost, "/api/v1/portal/tickets", map[string]any{
		"project_id": pc.prjA.Id, "title": title, "description": "O inversor apaga à tarde"})
	expectStatus(t, "abrir chamado", res, body, http.StatusCreated)
	var tk apitypes.PortalTicket
	mustJSON(t, body, &tk)
	return tk
}

func portalTicketList(t *testing.T, cust *client) ([]apitypes.PortalTicket, string) {
	t.Helper()
	res, body := cust.do(http.MethodGet, "/api/v1/portal/tickets", nil)
	expectStatus(t, "chamados do portal", res, body, http.StatusOK)
	var l apitypes.PortalTicketList
	mustJSON(t, body, &l)
	return l.Items, string(body)
}

func (pc portalCase) staffTicket(t *testing.T, id uuid.UUID) apitypes.Ticket {
	t.Helper()
	res, body := pc.owner.do(http.MethodGet, "/api/v1/projects/"+pc.prjA.Id.String()+"/tickets/"+id.String(), nil)
	expectStatus(t, "chamado pela equipe", res, body, http.StatusOK)
	var tk apitypes.Ticket
	mustJSON(t, body, &tk)
	return tk
}

func (pc portalCase) patchTicket(tk apitypes.Ticket, extra map[string]any) (*http.Response, []byte) {
	body := map[string]any{"version": tk.Version, "title": tk.Title, "description": tk.Description, "priority": tk.Priority,
		"status": tk.Status, "next_action": tk.NextAction, "next_action_due": tk.NextActionDue, "resolution": nil, "note": nil}
	for k, v := range extra {
		body[k] = v
	}
	return pc.owner.do(http.MethodPatch, "/api/v1/projects/"+pc.prjA.Id.String()+"/tickets/"+tk.Id.String(), body)
}

func awaitingReply(t *testing.T, c *client, id uuid.UUID) bool {
	t.Helper()
	res, body := c.do(http.MethodGet, "/api/v1/tickets", nil)
	expectStatus(t, "chamados ativos", res, body, http.StatusOK)
	var l apitypes.TicketOverviewList
	mustJSON(t, body, &l)
	for _, x := range l.Items {
		if x.Id == id {
			return x.AwaitingReply
		}
	}
	t.Fatalf("chamado %s fora da lista de ativos: %s", id, body)
	return false
}

// Caminho completo: o cliente abre, a equipe responde, o cliente volta a escrever, a equipe resolve.
// Gate crítico: nota interna, resolução, próxima ação, responsável e nomes da equipe não chegam ao cliente.
func TestPortalTicketConversation(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Conversa")
	cust := pc.customerClient(t)
	tk := pc.openTicket(t, cust, "Inversor desligando")
	if tk.Status != apitypes.PortalTicketStatusReceived || tk.ProjectId != pc.prjA.Id || len(tk.Messages) != 0 {
		t.Fatalf("chamado inesperado: %+v", tk)
	}
	st := pc.staffTicket(t, tk.Id)
	if st.OpenedVia != apitypes.TicketChannelPortal || st.Priority != "normal" || st.NextAction == nil || st.NextActionDue == nil {
		t.Fatalf("padrões do servidor: %+v", st)
	}
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM audit_events WHERE action = 'customer.portal.ticket.open' AND resource_id = $1", tk.Id); n != 1 {
		t.Fatalf("auditoria da abertura: %d", n)
	}
	if !awaitingReply(t, pc.owner, tk.Id) {
		t.Fatal("chamado novo do portal aguarda resposta")
	}

	msgPath := "/api/v1/projects/" + pc.prjA.Id.String() + "/tickets/" + tk.Id.String() + "/messages"
	res, body := pc.owner.do(http.MethodPost, msgPath, map[string]any{"body": "Vamos verificar amanhã."})
	expectStatus(t, "resposta da equipe", res, body, http.StatusCreated)
	if awaitingReply(t, pc.owner, tk.Id) {
		t.Fatal("depois da resposta não aguarda mais")
	}
	custMsg := "/api/v1/portal/tickets/" + tk.Id.String() + "/messages"
	res, body = cust.do(http.MethodPost, custMsg, map[string]any{"body": "Obrigado, estarei em casa."})
	expectStatus(t, "cliente responde", res, body, http.StatusCreated)
	if !awaitingReply(t, pc.owner, tk.Id) {
		t.Fatal("a última palavra é do cliente: aguarda resposta")
	}
	for _, bad := range []string{"", "   ", strings.Repeat("a", 2001)} {
		res, body = cust.do(http.MethodPost, custMsg, map[string]any{"body": bad})
		if res.StatusCode != http.StatusUnprocessableEntity && res.StatusCode != http.StatusBadRequest {
			t.Fatalf("texto inválido (%d caracteres): %d %s", len(bad), res.StatusCode, body)
		}
	}

	// O texto do cliente não muda pela equipe.
	st = pc.staffTicket(t, tk.Id)
	res, body = pc.patchTicket(st, map[string]any{"title": "Outro título"})
	expectField(t, "equipe muda o título", res, body, "title", "customer_text")

	// A equipe atribui, anota e resolve com textos internos: nada disso aparece para o cliente.
	base := "/api/v1/projects/" + pc.prjA.Id.String() + "/tickets/" + tk.Id.String()
	res, body = pc.patchTicket(st, map[string]any{"status": "triaged", "note": "SEGREDO-NOTA", "next_action": "SEGREDO-ACAO"})
	expectStatus(t, "triagem", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	res, body = pc.owner.do(http.MethodPut, base+"/assignee", map[string]any{"version": st.Version, "membership_id": pc.ten.OwnerMember})
	expectStatus(t, "atribuir", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	if l, _ := portalTicketList(t, cust); l[0].Status != apitypes.PortalTicketStatusReceived {
		t.Fatalf("triado aparece como recebido: %s", l[0].Status)
	}
	for _, s := range []struct{ staff, portal string }{{"assigned", "in_progress"}, {"waiting_customer", "waiting_customer"}, {"waiting_part", "in_progress"}, {"resolved", "resolved"}} {
		extra := map[string]any{"status": s.staff}
		if s.staff == "resolved" {
			extra["resolution"], extra["next_action"], extra["next_action_due"] = "SEGREDO-RESOLUCAO", nil, nil
		}
		res, body = pc.patchTicket(st, extra)
		expectStatus(t, "para "+s.staff, res, body, http.StatusOK)
		mustJSON(t, body, &st)
		if l, _ := portalTicketList(t, cust); len(l) != 1 || string(l[0].Status) != s.portal {
			t.Fatalf("%s no portal: %+v", s.staff, l)
		}
	}
	list, raw := portalTicketList(t, cust)
	for _, secret := range []string{"SEGREDO", "Owner ", "Responder ao cliente", "assignee", "next_action", "resolution", "priority", pc.ten.OwnerMember.String()} {
		if strings.Contains(raw, secret) {
			t.Fatalf("vazou %q para o cliente: %s", secret, raw)
		}
	}
	m := list[0].Messages
	if len(m) != 2 || m[0].FromCustomer || !m[1].FromCustomer || m[0].Body != "Vamos verificar amanhã." {
		t.Fatalf("conversa do cliente: %+v", m)
	}
	// Resolvido: ninguém escreve mais.
	res, body = cust.do(http.MethodPost, custMsg, map[string]any{"body": "oi"})
	expectProblem(t, "cliente em resolvido", res, body, http.StatusConflict, "ticket_not_active")
	res, body = pc.owner.do(http.MethodPost, msgPath, map[string]any{"body": "oi"})
	expectProblem(t, "equipe em resolvido", res, body, http.StatusConflict, "ticket_not_active")
}

// Gate crítico: o cliente B não vê, não abre e não escreve no que é do cliente A; chamado interno de A não aparece.
func TestPortalTicketIsolation(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Chamados Isolados")
	custA := pc.customerClient(t)
	tk := pc.openTicket(t, custA, "Chamado do A")

	_, token := pc.invite(t, pc.custB.Id)
	email := "portal-b-" + uuid.NewString()[:8] + "@exemplo.test"
	res, body := pc.redeem(token, email)
	expectStatus(t, "resgate B", res, body, http.StatusCreated)
	custB := pc.s.newClient()
	custB.login(email, portalPassword)

	if l, _ := portalTicketList(t, custB); len(l) != 0 {
		t.Fatalf("B viu chamados: %+v", l)
	}
	open := func(project uuid.UUID) (*http.Response, []byte) {
		return custB.do(http.MethodPost, "/api/v1/portal/tickets", map[string]any{"project_id": project, "title": "x", "description": "y"})
	}
	res, body = open(pc.prjA.Id)
	expectStatus(t, "B abre no projeto de A", res, body, http.StatusNotFound)
	res, body = open(uuid.New())
	expectStatus(t, "projeto inexistente", res, body, http.StatusNotFound)
	res, body = custB.do(http.MethodPost, "/api/v1/portal/tickets/"+tk.Id.String()+"/messages", map[string]any{"body": "invasão"})
	expectStatus(t, "B escreve no chamado de A", res, body, http.StatusNotFound)

	// Chamado aberto pela equipe no projeto de A: interno, sem conversa.
	base := "/api/v1/projects/" + pc.prjA.Id.String() + "/tickets"
	mk := func(via string) (*http.Response, []byte) {
		return pc.owner.do(http.MethodPost, base, map[string]any{"title": "Interno", "description": "não mostrar", "opened_via": via,
			"priority": "low", "asset_id": nil, "next_action": "Ver", "next_action_due": "2030-01-01"})
	}
	res, body = mk("internal")
	expectStatus(t, "chamado interno", res, body, http.StatusCreated)
	var internal apitypes.Ticket
	mustJSON(t, body, &internal)
	if l, raw := portalTicketList(t, custA); len(l) != 1 || strings.Contains(raw, "Interno") {
		t.Fatalf("chamado interno apareceu: %s", raw)
	}
	res, body = custA.do(http.MethodPost, "/api/v1/portal/tickets/"+internal.Id.String()+"/messages", map[string]any{"body": "x"})
	expectStatus(t, "A escreve no interno", res, body, http.StatusNotFound)
	res, body = pc.owner.do(http.MethodPost, base+"/"+internal.Id.String()+"/messages", map[string]any{"body": "x"})
	expectProblem(t, "equipe conversa no interno", res, body, http.StatusConflict, "ticket_not_portal")
	res, body = mk("portal")
	expectField(t, "equipe forja origem", res, body, "opened_via", "invalid")

	// Outra empresa e papel sem ticket.record.write não respondem.
	ten2 := newTenant(t, "Solar Portal Vizinha")
	stranger := pc.s.newClient()
	stranger.login(ten2.OwnerEmail, ownerPassword)
	res, body = stranger.do(http.MethodPost, base+"/"+tk.Id.String()+"/messages", map[string]any{"body": "x"})
	expectStatus(t, "outra empresa responde", res, body, http.StatusNotFound)
	seller := pc.s.newClient()
	seller.login(pc.ten.SellerEmail, sellerPassword)
	res, body = seller.do(http.MethodPost, base+"/"+tk.Id.String()+"/messages", map[string]any{"body": "x"})
	if res.StatusCode != http.StatusForbidden && res.StatusCode != http.StatusNotFound {
		t.Fatalf("vendedor responde: %d %s", res.StatusCode, body)
	}
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM ticket_messages"); n != 0 {
		t.Fatalf("mensagens gravadas apesar das recusas: %d", n)
	}
}

// Limites: 10 chamados ativos por cliente e envios por conta.
func TestPortalTicketLimits(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Limites")
	cust := pc.customerClient(t)
	for i := 0; i < 10; i++ {
		pc.openTicket(t, cust, "Chamado")
	}
	open := map[string]any{"project_id": pc.prjA.Id, "title": "a mais", "description": "x"}
	res, body := cust.do(http.MethodPost, "/api/v1/portal/tickets", open)
	expectProblem(t, "décimo primeiro", res, body, http.StatusConflict, "ticket_limit")
	for i := 0; i < 9; i++ { // 11 + 9 = 20 envios
		cust.do(http.MethodPost, "/api/v1/portal/tickets", open)
	}
	res, body = cust.do(http.MethodPost, "/api/v1/portal/tickets", open)
	expectStatus(t, "vigésimo primeiro envio", res, body, http.StatusTooManyRequests)
	if res.Header.Get("Retry-After") == "" {
		t.Fatal("429 sem Retry-After")
	}
	// Ler continua livre, e o limite é da conta, não da empresa.
	portalTicketList(t, cust)
	other := pc.customerClient(t)
	res, body = other.do(http.MethodPost, "/api/v1/portal/tickets", open)
	expectProblem(t, "outra conta do mesmo cliente", res, body, http.StatusConflict, "ticket_limit")
}

// As regras valem também por SQL, com o papel da aplicação.
func TestPortalTicketDatabaseGuards(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Banco")
	cust := pc.customerClient(t)
	tk := pc.openTicket(t, cust, "Guarda")
	run := func(sql string, args ...any) error {
		t.Helper()
		ctx := context.Background()
		tx, err := env.AppPool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true)", pc.ten.ID.String(), pc.ten.OwnerUser.String()); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, sql, args...)
		return err
	}
	reject := func(what, text string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), text) {
			t.Errorf("%s: esperava %q, veio %v", what, text, err)
		}
	}
	ins := `INSERT INTO service_tickets (id, tenant_id, project_id, title, description, opened_via, priority, next_action, next_action_due, created_by_membership_id)
	  VALUES (gen_random_uuid(), $1, $2, 't', 'd', $3, 'low', 'x', current_date, $4)`
	reject("equipe com origem portal", "origem portal", run(ins, pc.ten.ID, pc.prjA.Id, "portal", pc.ten.OwnerMember))
	reject("equipe com origem inexistente", "opened_via", run(ins, pc.ten.ID, pc.prjA.Id, "xpto", pc.ten.OwnerMember))
	reject("conta de portal com origem interna", "origem portal", run(
		`INSERT INTO service_tickets (id, tenant_id, project_id, title, description, opened_via, priority, next_action, next_action_due, created_by_membership_id)
		 SELECT gen_random_uuid(), tenant_id, project_id, 't', 'd', 'internal', 'low', 'x', current_date, created_by_membership_id FROM service_tickets WHERE id = $1`, tk.Id))
	reject("texto do cliente", "texto do cliente", run("UPDATE service_tickets SET description = 'outro' WHERE id = $1", tk.Id))
	msg := "INSERT INTO ticket_messages (id, tenant_id, ticket_id, author_membership_id, from_customer, body) VALUES (gen_random_uuid(), $1, $2, $3, $4, 'x')"
	if err := run(msg, pc.ten.ID, tk.Id, pc.ten.OwnerMember, false); err != nil {
		t.Errorf("mensagem válida recusada: %v", err)
	}
	reject("equipe se passando por cliente", "autor da mensagem", run(msg, pc.ten.ID, tk.Id, pc.ten.OwnerMember, true))
	reject("apagar mensagem", "permission denied", run("DELETE FROM ticket_messages"))
	reject("editar mensagem", "permission denied", run("UPDATE ticket_messages SET body = 'x'"))
	// Conta do cliente B escrevendo no chamado de A.
	_, token := pc.invite(t, pc.custB.Id)
	pc.redeem(token, "portal-sql-"+uuid.NewString()[:8]+"@exemplo.test")
	reject("cliente B no chamado de A", "autor da mensagem", run(
		`INSERT INTO ticket_messages (id, tenant_id, ticket_id, author_membership_id, from_customer, body)
		 SELECT gen_random_uuid(), $1, $2, membership_id, true, 'x' FROM customer_portal_accounts WHERE customer_id = $3`, pc.ten.ID, tk.Id, pc.custB.Id))
}
