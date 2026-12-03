package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// expectField confere 422 validation_failed no campo esperado.
func expectField(t *testing.T, what string, res *http.Response, body []byte, field, code string) {
	t.Helper()
	expectProblem(t, what, res, body, http.StatusUnprocessableEntity, "validation_failed")
	if !strings.Contains(string(body), `"field":"`+field+`","code":"`+code+`"`) {
		t.Fatalf("%s: esperava campo %s/%s: %s", what, field, code, body)
	}
}

type ticketCase struct {
	cs                 checklistSetup
	base               string
	tech, post, seller *client
	ten                tenantFixture
}

// Técnico interno (escopo de projeto) e pós-venda (escopo de empresa) sobre o projeto do fluxo comercial.
func newTicketCase(t *testing.T, s *server, name string) ticketCase {
	t.Helper()
	ten := newTenant(t, name)
	cs := newChecklistSetup(t, s, ten)
	grantSystemRole(t, ten, ten.Seller2Member.String(), "internal_technician")
	grantSystemRole(t, ten, ten.EngineerMember.String(), "after_sales")
	tech := s.newClient()
	tech.login(ten.Seller2Email, sellerPassword)
	post := s.newClient()
	post.login(ten.EngineerEmail, sellerPassword)
	return ticketCase{cs: cs, base: cs.path + "/tickets", tech: tech, post: post, seller: cs.seller, ten: ten}
}

func (c ticketCase) open(cl *client, title string, asset any) (*http.Response, []byte) {
	return cl.do(http.MethodPost, c.base, map[string]any{"title": title, "description": "Inversor desligando à tarde",
		"opened_via": "phone", "priority": "high", "asset_id": asset, "next_action": "Ligar para o cliente", "next_action_due": "2030-01-10"})
}

func (c ticketCase) patch(cl *client, tk apitypes.Ticket, status string, extra map[string]any) (*http.Response, []byte) {
	body := map[string]any{"version": tk.Version, "title": tk.Title, "description": tk.Description, "priority": tk.Priority,
		"status": status, "next_action": "Visita técnica", "next_action_due": "2030-01-12", "resolution": nil, "note": nil}
	for k, v := range extra {
		body[k] = v
	}
	return cl.do(http.MethodPatch, c.base+"/"+tk.Id.String(), body)
}

// Chamados de pós-venda (ADR 0026): estados da §11.4, responsável do "atribuído" em diante, próxima ação enquanto
// ativo, resolução ao resolver, fechado definitivo, trilha só de inclusão e alcance por projeto.
func TestServiceTickets(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := newTicketCase(t, s, "Solar Chamados")
	cs := c.cs

	// Permissões: vendedor não tem chamados; técnico sem vínculo não alcança o projeto; pós-venda alcança pela empresa.
	res, body := c.open(c.seller, "Sem permissão", nil)
	expectStatus(t, "vendedor abre", res, body, http.StatusForbidden)
	res, body = c.seller.do(http.MethodGet, "/api/v1/tickets", nil)
	expectStatus(t, "vendedor lista", res, body, http.StatusForbidden)
	res, body = c.open(c.tech, "Sem vínculo", nil)
	expectStatus(t, "técnico sem vínculo", res, body, http.StatusNotFound)

	// Validação.
	res, body = c.post.do(http.MethodPost, c.base, map[string]any{"title": "  ", "description": "x", "opened_via": "phone",
		"priority": "high", "asset_id": nil, "next_action": "Ligar", "next_action_due": "2030-01-10"})
	expectField(t, "título vazio", res, body, "title", "length")
	res, body = c.post.do(http.MethodPost, c.base, map[string]any{"title": "Sem data", "description": "x", "opened_via": "phone",
		"priority": "high", "asset_id": nil, "next_action": "Ligar"})
	if res.StatusCode != http.StatusBadRequest && res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("sem data da próxima ação: %d %s", res.StatusCode, body)
	}
	res, body = c.open(c.post, "Equipamento inexistente", uuid.New())
	expectField(t, "equipamento inexistente", res, body, "asset_id", "not_found")

	// Equipamento do projeto: instalado entra; anulado não.
	res, body = cs.owner.do(http.MethodPost, cs.path+"/assets", map[string]any{"kind": "inverter", "manufacturer": "Fabricante A",
		"model": "M-1", "serial": "TK-001", "installation_id": nil})
	expectStatus(t, "registrar equipamento", res, body, http.StatusCreated)
	var inv apitypes.Asset
	mustJSON(t, body, &inv)
	res, body = cs.owner.do(http.MethodPost, cs.path+"/assets", map[string]any{"kind": "meter", "manufacturer": "Fabricante B",
		"model": "M-2", "serial": "TK-002", "installation_id": nil})
	expectStatus(t, "registrar medidor", res, body, http.StatusCreated)
	var meter apitypes.Asset
	mustJSON(t, body, &meter)
	res, body = cs.owner.do(http.MethodPost, cs.path+"/assets/"+meter.Id.String()+"/void", map[string]any{"version": meter.Version, "reason": "Digitado errado"})
	expectStatus(t, "anular medidor", res, body, http.StatusOK)
	res, body = c.open(c.post, "Medidor anulado", meter.Id)
	expectField(t, "equipamento anulado", res, body, "asset_id", "not_found")

	res, body = c.open(c.post, " Inversor desligando ", inv.Id)
	expectStatus(t, "pós-venda abre", res, body, http.StatusCreated)
	var tk apitypes.Ticket
	mustJSON(t, body, &tk)
	if tk.Status != "open" || tk.Title != "Inversor desligando" || tk.Asset == nil || tk.Asset.Serial != "TK-001" ||
		tk.AssigneeMembershipId != nil || len(tk.Events) != 1 || tk.Events[0].Kind != "opened" || tk.Overdue {
		t.Fatalf("abertura: %s", body)
	}

	// Transições: aberto não pula para atribuído; atribuído exige responsável.
	res, body = c.patch(c.post, tk, "in_progress", nil)
	expectField(t, "pular estados", res, body, "status", "invalid_transition")
	res, body = c.patch(c.post, tk, "triaged", map[string]any{"next_action": nil})
	expectField(t, "ativo sem próxima ação", res, body, "next_action", "required")
	res, body = c.patch(c.post, tk, "triaged", map[string]any{"version": tk.Version + 1})
	expectProblem(t, "versão velha", res, body, http.StatusConflict, "version_conflict")
	res, body = c.patch(c.post, tk, "triaged", map[string]any{"note": "Triado por telefone"})
	expectStatus(t, "triar", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if tk.Status != "triaged" || len(tk.Events) != 2 || tk.Events[1].Kind != "status_changed" || tk.Events[1].Note == nil ||
		*tk.Events[1].FromStatus != "open" || *tk.Events[1].ToStatus != "triaged" {
		t.Fatalf("triagem: %s", body)
	}
	res, body = c.patch(c.post, tk, "assigned", nil)
	expectField(t, "atribuído sem responsável", res, body, "assignee", "required")

	// Responsável: só com ticket.record.assign; elegível = vinculado ao projeto ou chamados no escopo da empresa.
	assign := func(cl *client, version int, member uuid.UUID) (*http.Response, []byte) {
		return cl.do(http.MethodPut, c.base+"/"+tk.Id.String()+"/assignee", map[string]any{"version": version, "membership_id": member})
	}
	res, body = assign(c.post, tk.Version, c.ten.Seller2Member)
	expectField(t, "técnico sem vínculo", res, body, "membership_id", "not_eligible")
	res, body = cs.owner.do(http.MethodPost, cs.path+"/members", map[string]any{"membership_id": c.ten.Seller2Member})
	expectStatus(t, "vincular técnico", res, body, http.StatusOK)
	res, body = assign(c.tech, tk.Version, c.ten.Seller2Member)
	expectStatus(t, "técnico atribui", res, body, http.StatusForbidden)
	res, body = assign(c.post, tk.Version, c.ten.SellerMember)
	expectField(t, "vendedor não é elegível", res, body, "membership_id", "not_eligible")
	// Vinculado ao projeto, mas sem permissão de chamados (financeiro): não pode ser responsável.
	res, body = cs.owner.do(http.MethodPost, cs.path+"/members", map[string]any{"membership_id": c.ten.FinanceMember})
	expectStatus(t, "vincular financeiro", res, body, http.StatusOK)
	res, body = assign(c.post, tk.Version, c.ten.FinanceMember)
	expectField(t, "financeiro vinculado não é elegível", res, body, "membership_id", "not_eligible")
	res, body = assign(c.post, tk.Version, c.ten.Seller2Member)
	expectStatus(t, "atribuir técnico", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if tk.AssigneeMembershipId == nil || *tk.AssigneeMembershipId != c.ten.Seller2Member || tk.AssigneeName == nil ||
		tk.Events[len(tk.Events)-1].Kind != "assigned" || tk.Status != "triaged" {
		t.Fatalf("atribuição: %s", body)
	}

	// Desvincular o responsável com chamado ativo → 409; o pós-venda (escopo de empresa) seria elegível sem vínculo.
	res, body = cs.owner.do(http.MethodDelete, cs.path+"/members/"+c.ten.Seller2Member.String(), nil)
	expectProblem(t, "desvincular responsável", res, body, http.StatusConflict, "member_assigned")

	// O técnico vinculado vê e trabalha o chamado.
	res, body = c.patch(c.tech, tk, "assigned", nil)
	expectStatus(t, "atribuído", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	res, body = c.patch(c.tech, tk, "waiting_part", map[string]any{"priority": "urgent"})
	expectStatus(t, "aguardando peça", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	res, body = c.patch(c.tech, tk, "in_progress", nil)
	expectStatus(t, "em atendimento", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	res, body = c.patch(c.tech, tk, "closed", map[string]any{"resolution": "Trocado"})
	expectField(t, "fechar sem resolver", res, body, "status", "invalid_transition")
	res, body = c.patch(c.tech, tk, "resolved", nil)
	expectField(t, "resolver sem resolução", res, body, "resolution", "required")
	res, body = c.patch(c.tech, tk, "resolved", map[string]any{"resolution": "Fusível trocado"})
	expectStatus(t, "resolver", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if tk.Status != "resolved" || tk.ResolvedAt == nil || tk.NextAction != nil || tk.Resolution == nil || tk.Priority != "urgent" {
		t.Fatalf("resolvido: %s", body)
	}
	// Resolvido ainda aceita responsável (a reabertura exige um).
	res, body = assign(c.post, tk.Version, c.ten.Seller2Member)
	expectStatus(t, "reatribuir resolvido", res, body, http.StatusOK)
	mustJSON(t, body, &tk)

	// Reabrir (desvio do ADR 0026) limpa a resolução; resolver de novo e fechar.
	res, body = c.patch(c.tech, tk, "in_progress", map[string]any{"note": "Voltou a desligar"})
	expectStatus(t, "reabrir", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if tk.Resolution != nil || tk.ResolvedAt != nil {
		t.Fatalf("reaberto: %s", body)
	}
	res, body = c.patch(c.tech, tk, "resolved", map[string]any{"resolution": "Inversor substituído"})
	expectStatus(t, "resolver de novo", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	res, body = c.patch(c.post, tk, "closed", map[string]any{"resolution": "Inversor substituído"})
	expectStatus(t, "fechar", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if tk.Status != "closed" || tk.ClosedAt == nil || tk.ResolvedAt == nil {
		t.Fatalf("fechado: %s", body)
	}
	res, body = c.patch(c.post, tk, "closed", map[string]any{"resolution": "Outra"})
	expectProblem(t, "alterar fechado", res, body, http.StatusConflict, "ticket_closed")
	res, body = assign(c.post, tk.Version, c.ten.EngineerMember)
	expectProblem(t, "reatribuir fechado", res, body, http.StatusConflict, "ticket_closed")
	res, body = cs.owner.do(http.MethodDelete, cs.path+"/members/"+c.ten.Seller2Member.String(), nil)
	expectStatus(t, "desvincular depois de fechado", res, body, http.StatusNoContent)

	// Trilha completa e auditoria.
	res, body = c.post.do(http.MethodGet, c.base+"/"+tk.Id.String(), nil)
	expectStatus(t, "ler chamado", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	// aberto, triado, atribuído (responsável), atribuído (estado), aguardando peça, em atendimento, resolvido,
	// responsável de novo, reaberto, resolvido, fechado.
	if len(tk.Events) != 11 {
		t.Fatalf("trilha: %d eventos: %s", len(tk.Events), body)
	}
	if n := ownerQueryInt(t, c.ten.ID, "SELECT count(*) FROM audit_events WHERE action LIKE 'project.ticket.%' AND action IN ('project.ticket.open', 'project.ticket.update', 'project.ticket.assign') AND outcome = 'success'"); n != 11 {
		t.Fatalf("auditoria: %d", n)
	}

	// Banco como última barreira (app_runtime).
	requireAppSQLState(t, c.ten, "reabrir fechado", "23514",
		"UPDATE service_tickets SET status = 'in_progress', closed_at = NULL, resolution = NULL, resolved_at = NULL WHERE id = $1 AND $2::uuid IS NOT NULL", tk.Id, c.ten.OwnerMember)
	// Sem mudar de estado: só a regra "fechado é definitivo" barra.
	requireAppSQLState(t, c.ten, "editar fechado", "23514",
		"UPDATE service_tickets SET title = 'Outro título' WHERE id = $1 AND $2::uuid IS NOT NULL", tk.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "alterar trilha", "42501", "UPDATE ticket_events SET note = 'x' WHERE ticket_id = $1 AND $2::uuid IS NOT NULL", tk.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "apagar trilha", "42501", "DELETE FROM ticket_events WHERE ticket_id = $1 AND $2::uuid IS NOT NULL", tk.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "apagar chamado", "42501", "DELETE FROM service_tickets WHERE id = $1 AND $2::uuid IS NOT NULL", tk.Id, c.ten.OwnerMember)
}

// Barreiras do banco nos chamados ativos e alcance da lista geral (gate: escopo de projeto não vê outros projetos).
func TestServiceTicketsDatabaseAndReach(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := newTicketCase(t, s, "Solar Chamados Banco")
	cs := c.cs
	res, body := c.open(cs.owner, "Monitoramento parado", nil)
	expectStatus(t, "proprietário abre", res, body, http.StatusCreated)
	var tk apitypes.Ticket
	mustJSON(t, body, &tk)

	// Outro projeto da mesma empresa, sem vínculo do técnico.
	sc, opp := salesFlow(t, s, c.ten)
	other := struct{ path string }{"/api/v1/projects/" + acceptOpportunity(t, sc, opp).Id.String()}
	res, body = cs.owner.do(http.MethodPost, other.path+"/tickets", map[string]any{"title": "Outro projeto", "description": "x",
		"opened_via": "email", "priority": "low", "asset_id": nil, "next_action": "Responder", "next_action_due": "2020-01-01"})
	expectStatus(t, "chamado em outro projeto", res, body, http.StatusCreated)
	var late apitypes.Ticket
	mustJSON(t, body, &late)
	if !late.Overdue {
		t.Fatalf("data passada deveria aparecer atrasada: %s", body)
	}

	listIDs := func(cl *client) map[uuid.UUID]bool {
		t.Helper()
		res, body := cl.do(http.MethodGet, "/api/v1/tickets", nil)
		expectStatus(t, "lista geral", res, body, http.StatusOK)
		var l apitypes.TicketOverviewList
		mustJSON(t, body, &l)
		ids := map[uuid.UUID]bool{}
		for _, x := range l.Items {
			ids[x.Id] = true
		}
		return ids
	}
	if ids := listIDs(c.post); !ids[tk.Id] || !ids[late.Id] {
		t.Fatalf("pós-venda (empresa) deveria ver os dois: %v", ids)
	}
	if ids := listIDs(c.tech); len(ids) != 0 {
		t.Fatalf("técnico sem vínculo não vê chamados: %v", ids)
	}
	res, body = cs.owner.do(http.MethodPost, cs.path+"/members", map[string]any{"membership_id": c.ten.Seller2Member})
	expectStatus(t, "vincular técnico", res, body, http.StatusOK)
	if ids := listIDs(c.tech); !ids[tk.Id] || ids[late.Id] {
		t.Fatalf("técnico vê só o projeto vinculado: %v", ids)
	}
	res, body = c.tech.do(http.MethodGet, other.path+"/tickets", nil)
	expectStatus(t, "técnico no outro projeto", res, body, http.StatusNotFound)

	// Pós-venda é elegível sem vínculo e pode ser desvinculado mesmo responsável (continua com acesso pela empresa).
	res, body = c.post.do(http.MethodPut, c.base+"/"+tk.Id.String()+"/assignee", map[string]any{"version": tk.Version, "membership_id": c.ten.EngineerMember})
	expectStatus(t, "atribuir pós-venda", res, body, http.StatusOK)

	// Outra empresa não alcança.
	o := newTicketCase(t, s, "Solar Chamados Outra")
	res, body = o.post.do(http.MethodGet, c.base+"/"+tk.Id.String(), nil)
	expectStatus(t, "outra empresa", res, body, http.StatusNotFound)

	// Banco: começa aberto; equipamento de outro projeto; transição pulada; ativo sem próxima ação; atribuído sem
	// responsável; resolvido sem resolução; projeto não muda.
	ins := `INSERT INTO service_tickets (id, tenant_id, project_id, asset_id, title, description, opened_via, priority, status,
		next_action, next_action_due, created_by_membership_id)
		VALUES (gen_random_uuid(), app_current_tenant(), $1, NULL, 'T', 'D', 'phone', 'low', $3, 'N', current_date, $2)`
	requireAppSQLState(t, c.ten, "começa resolvido", "23514", ins, cs.project.Id, c.ten.OwnerMember, "triaged")
	res, body = cs.owner.do(http.MethodPost, other.path+"/assets", map[string]any{"kind": "inverter", "manufacturer": "F",
		"model": "M", "serial": "OUT-1", "installation_id": nil})
	expectStatus(t, "equipamento do outro projeto", res, body, http.StatusCreated)
	var otherAsset apitypes.Asset
	mustJSON(t, body, &otherAsset)
	requireAppSQLState(t, c.ten, "equipamento de outro projeto", "23514",
		`INSERT INTO service_tickets (id, tenant_id, project_id, asset_id, title, description, opened_via, priority,
		 next_action, next_action_due, created_by_membership_id)
		 VALUES (gen_random_uuid(), app_current_tenant(), $1, $3, 'T', 'D', 'phone', 'low', 'N', current_date, $2)`,
		cs.project.Id, c.ten.OwnerMember, otherAsset.Id)
	upd := "UPDATE service_tickets SET %s WHERE id = $1 AND $2::uuid IS NOT NULL"
	// tk está aberto e já tem responsável: só a regra de transição barra o salto.
	requireAppSQLState(t, c.ten, "pular para em atendimento", "23514",
		strings.Replace(upd, "%s", "status = 'in_progress'", 1), tk.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "ativo sem próxima ação", "23514",
		strings.Replace(upd, "%s", "next_action = NULL", 1), late.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "atribuído sem responsável", "23514",
		strings.Replace(upd, "%s", "status = 'assigned'", 1), late.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "resolvido sem resolução", "23514",
		strings.Replace(upd, "%s", "status = 'resolved', resolved_at = now(), next_action = NULL, next_action_due = NULL", 1), late.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "trocar projeto", "23514",
		strings.Replace(upd, "%s", "project_id = '"+cs.project.Id.String()+"'", 1), late.Id, c.ten.OwnerMember)

	// Chamado inválido é resolvido direto do "aberto", mas resolver exige responsável (API e banco); com ele, reabrir funciona.
	lp := other.path + "/tickets/" + late.Id.String()
	patchLate := func(version int, status string, resolution any) (*http.Response, []byte) {
		return cs.owner.do(http.MethodPatch, lp, map[string]any{"version": version, "title": late.Title, "description": late.Description,
			"priority": late.Priority, "status": status, "next_action": "Retornar", "next_action_due": "2030-01-01", "resolution": resolution, "note": nil})
	}
	res, body = patchLate(late.Version, "resolved", "Duplicado de outro chamado")
	expectField(t, "resolver sem responsável", res, body, "assignee", "required")
	res, body = c.post.do(http.MethodPut, lp+"/assignee", map[string]any{"version": late.Version, "membership_id": c.ten.EngineerMember})
	expectStatus(t, "responsável no aberto", res, body, http.StatusOK)
	mustJSON(t, body, &late)
	res, body = patchLate(late.Version, "resolved", "Duplicado de outro chamado")
	expectStatus(t, "resolver direto do aberto", res, body, http.StatusOK)
	mustJSON(t, body, &late)
	res, body = patchLate(late.Version, "in_progress", nil)
	expectStatus(t, "reabrir", res, body, http.StatusOK)
	mustJSON(t, body, &late)
	if late.Resolution != nil || late.AssigneeMembershipId == nil {
		t.Fatalf("reaberto: %+v", late)
	}
}
