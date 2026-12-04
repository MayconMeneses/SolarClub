package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

func (c ticketCase) createWO(cl *client, tk apitypes.Ticket, tech uuid.UUID, period, desc string) (*http.Response, []byte) {
	return cl.do(http.MethodPost, c.base+"/"+tk.Id.String()+"/work-orders", map[string]any{"technician_membership_id": tech,
		"scheduled_date": "2030-02-03", "period": period, "description": desc})
}

func (c ticketCase) patchWO(cl *client, tk apitypes.Ticket, wo apitypes.WorkOrder, status string, extra map[string]any) (*http.Response, []byte) {
	body := map[string]any{"version": wo.Version, "technician_membership_id": wo.TechnicianMembershipId,
		"scheduled_date": wo.ScheduledDate.String(), "period": wo.Period, "description": wo.Description, "status": status, "outcome": nil}
	for k, v := range extra {
		body[k] = v
	}
	return cl.do(http.MethodPatch, c.base+"/"+tk.Id.String()+"/work-orders/"+wo.Id.String(), body)
}

func lastEvent(tk apitypes.Ticket) apitypes.TicketEvent { return tk.Events[len(tk.Events)-1] }

// Ordens de serviço do chamado (ADR 0027): agendar e trocar técnico com ticket.record.assign; estado e resultado com
// ticket.record.write; técnico elegível como o responsável; chamado não resolve com ordem aberta; finais não mudam;
// trilha única do chamado; desvincular técnico de ordem aberta bloqueado.
func TestTicketWorkOrders(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := newTicketCase(t, s, "Solar Ordens")
	cs := c.cs
	res, body := c.open(c.post, "Inversor sem comunicação", nil)
	expectStatus(t, "abrir chamado", res, body, http.StatusCreated)
	var tk apitypes.Ticket
	mustJSON(t, body, &tk)
	if len(tk.WorkOrders) != 0 {
		t.Fatalf("chamado novo sem ordens: %s", body)
	}
	for _, m := range []uuid.UUID{c.ten.Seller2Member, c.ten.FinanceMember} {
		res, body = cs.owner.do(http.MethodPost, cs.path+"/members", map[string]any{"membership_id": m})
		expectStatus(t, "vincular", res, body, http.StatusOK)
	}

	// Permissões e técnico elegível.
	res, body = c.createWO(c.seller, tk, c.ten.Seller2Member, "morning", "Visita")
	expectStatus(t, "vendedor agenda", res, body, http.StatusForbidden)
	res, body = c.createWO(c.tech, tk, c.ten.Seller2Member, "morning", "Visita")
	expectStatus(t, "técnico agenda (sem assign)", res, body, http.StatusForbidden)
	res, body = c.createWO(c.post, tk, c.ten.FinanceMember, "morning", "Visita")
	expectField(t, "financeiro vinculado", res, body, "technician_membership_id", "not_eligible")
	res, body = c.createWO(c.post, tk, c.ten.SellerMember, "morning", "Visita")
	expectField(t, "vendedor como técnico", res, body, "technician_membership_id", "not_eligible")
	res, body = c.createWO(c.post, tk, c.ten.Seller2Member, "night", "Visita")
	expectField(t, "período inválido", res, body, "period", "invalid")
	res, body = c.createWO(c.post, tk, c.ten.Seller2Member, "morning", "   ")
	expectField(t, "descrição vazia", res, body, "description", "length")

	res, body = c.createWO(c.post, tk, c.ten.Seller2Member, "morning", " Medir tensão das strings ")
	expectStatus(t, "agendar", res, body, http.StatusCreated)
	mustJSON(t, body, &tk)
	if len(tk.WorkOrders) != 1 {
		t.Fatalf("agendada: %s", body)
	}
	wo := tk.WorkOrders[0]
	if wo.Status != "scheduled" || wo.Description != "Medir tensão das strings" || wo.TechnicianName == "" || wo.Outcome != nil ||
		wo.FinishedAt != nil || lastEvent(tk).Kind != "work_order_created" || lastEvent(tk).WorkOrderId == nil ||
		*lastEvent(tk).WorkOrderId != wo.Id || lastEvent(tk).AssigneeName == nil || lastEvent(tk).FromStatus != nil {
		t.Fatalf("agendada: %s", body)
	}

	// O chamado não tem responsável: o bloqueio ao desvincular vem só da ordem aberta.
	res, body = cs.owner.do(http.MethodDelete, cs.path+"/members/"+c.ten.Seller2Member.String(), nil)
	expectProblem(t, "desvincular técnico da ordem", res, body, http.StatusConflict, "member_assigned")

	// Técnico (write) remarca, mas não troca o técnico (assign).
	res, body = c.patchWO(c.tech, tk, wo, "scheduled", map[string]any{"technician_membership_id": c.ten.EngineerMember})
	expectStatus(t, "técnico troca técnico", res, body, http.StatusForbidden)
	res, body = c.patchWO(c.tech, tk, wo, "scheduled", map[string]any{"scheduled_date": "2030-02-05", "period": "afternoon"})
	expectStatus(t, "remarcar", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if wo = tk.WorkOrders[0]; wo.ScheduledDate.String() != "2030-02-05" || wo.Period != "afternoon" || lastEvent(tk).Kind != "work_order_updated" {
		t.Fatalf("remarcada: %s", body)
	}
	res, body = c.patchWO(c.tech, tk, wo, "in_progress", map[string]any{"version": wo.Version - 1})
	expectProblem(t, "versão velha", res, body, http.StatusConflict, "version_conflict")
	res, body = c.patchWO(c.tech, tk, wo, "completed", map[string]any{"outcome": "Feito"})
	expectField(t, "pular para concluída", res, body, "status", "invalid_transition")
	res, body = c.patchWO(c.tech, tk, wo, "in_progress", nil)
	expectStatus(t, "iniciar", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	wo = tk.WorkOrders[0]
	if e := lastEvent(tk); e.Kind != "work_order_status_changed" || e.WorkOrderFrom == nil || *e.WorkOrderFrom != "scheduled" ||
		e.WorkOrderTo == nil || *e.WorkOrderTo != "in_progress" || e.FromStatus != nil || e.AssigneeName != nil {
		t.Fatalf("iniciada: %s", body)
	}

	// Chamado com ordem aberta não resolve.
	res, body = c.post.do(http.MethodPut, c.base+"/"+tk.Id.String()+"/assignee", map[string]any{"version": tk.Version, "membership_id": c.ten.EngineerMember})
	expectStatus(t, "responsável", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	res, body = c.patch(c.post, tk, "resolved", map[string]any{"resolution": "Resolvido"})
	expectProblem(t, "resolver com ordem aberta", res, body, http.StatusConflict, "work_orders_open")

	res, body = c.patchWO(c.tech, tk, wo, "completed", nil)
	expectField(t, "concluir sem resultado", res, body, "outcome", "required")
	res, body = c.patchWO(c.tech, tk, wo, "completed", map[string]any{"outcome": "Conector MC4 refeito"})
	expectStatus(t, "concluir", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if wo = tk.WorkOrders[0]; wo.Status != "completed" || wo.Outcome == nil || wo.FinishedAt == nil || lastEvent(tk).Note == nil ||
		*lastEvent(tk).Note != "Conector MC4 refeito" {
		t.Fatalf("concluída: %s", body)
	}
	res, body = c.patchWO(c.post, tk, wo, "completed", map[string]any{"outcome": "Outro"})
	expectProblem(t, "alterar concluída", res, body, http.StatusConflict, "work_order_final")

	// Segunda ordem, cancelada direto da agendada (motivo obrigatório).
	res, body = c.createWO(c.post, tk, c.ten.Seller2Member, "full_day", "Trocar inversor")
	expectStatus(t, "segunda ordem", res, body, http.StatusCreated)
	mustJSON(t, body, &tk)
	if len(tk.WorkOrders) != 2 || tk.WorkOrders[1].Status != "completed" {
		t.Fatalf("abertas primeiro: %s", body)
	}
	second := tk.WorkOrders[0]
	res, body = c.patchWO(c.post, tk, second, "cancelled", map[string]any{"outcome": "Cliente remarcou"})
	expectStatus(t, "cancelar", res, body, http.StatusOK)
	mustJSON(t, body, &tk)

	// Sem ordem aberta: desvincula e resolve.
	res, body = cs.owner.do(http.MethodDelete, cs.path+"/members/"+c.ten.Seller2Member.String(), nil)
	expectStatus(t, "desvincular sem ordem aberta", res, body, http.StatusNoContent)
	res, body = c.patch(c.post, tk, "resolved", map[string]any{"resolution": "Conector refeito"})
	expectStatus(t, "resolver", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	res, body = c.createWO(c.post, tk, c.ten.EngineerMember, "morning", "Revisita")
	expectProblem(t, "agendar no resolvido", res, body, http.StatusConflict, "ticket_not_active")
	res, body = c.patchWO(c.post, tk, second, "cancelled", map[string]any{"outcome": "Outro"})
	expectProblem(t, "alterar ordem do resolvido", res, body, http.StatusConflict, "ticket_not_active")

	// Trilha: aberto, agendada, remarcada, iniciada, responsável, concluída, segunda agendada, cancelada, resolvido.
	if len(tk.Events) != 9 {
		t.Fatalf("trilha: %d eventos: %s", len(tk.Events), body)
	}
	if n := ownerQueryInt(t, c.ten.ID, "SELECT count(*) FROM audit_events WHERE action LIKE 'project.ticket.work_order.%' AND outcome = 'success'"); n != 6 {
		t.Fatalf("auditoria das ordens: %d", n)
	}

	// Banco como última barreira (app_runtime).
	insWO := `INSERT INTO work_orders (id, tenant_id, ticket_id, technician_membership_id, scheduled_date, period, description,
		status, created_by_membership_id) VALUES (gen_random_uuid(), app_current_tenant(), $1, $2, current_date, 'morning', 'D', $3, $2)`
	requireAppSQLState(t, c.ten, "ordem em chamado resolvido", "23514", insWO, tk.Id, c.ten.OwnerMember, "scheduled")
	requireAppSQLState(t, c.ten, "alterar ordem do resolvido", "23514",
		"UPDATE work_orders SET description = 'x' WHERE id = $1 AND $2::uuid IS NOT NULL", wo.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "apagar ordem", "42501", "DELETE FROM work_orders WHERE id = $1 AND $2::uuid IS NOT NULL", wo.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "evento de ordem sem ordem", "23514",
		`INSERT INTO ticket_events (id, tenant_id, ticket_id, kind, actor_membership_id)
		 VALUES (gen_random_uuid(), app_current_tenant(), $1, 'work_order_status_changed', $2)`, tk.Id, c.ten.OwnerMember)

	// Chamados ativos para isolar cada regra do gatilho.
	res, body = c.open(c.post, "Ativo A", nil)
	expectStatus(t, "chamado A", res, body, http.StatusCreated)
	var a apitypes.Ticket
	mustJSON(t, body, &a)
	res, body = c.open(c.post, "Ativo B", nil)
	expectStatus(t, "chamado B", res, body, http.StatusCreated)
	var b apitypes.Ticket
	mustJSON(t, body, &b)
	requireAppSQLState(t, c.ten, "ordem começa em execução", "23514", insWO, a.Id, c.ten.OwnerMember, "in_progress")
	res, body = c.createWO(c.post, a, c.ten.EngineerMember, "morning", "Ordem aberta")
	expectStatus(t, "ordem em A", res, body, http.StatusCreated)
	mustJSON(t, body, &a)
	openWO := a.WorkOrders[0]
	res, body = c.createWO(c.post, a, c.ten.EngineerMember, "morning", "Ordem cancelada")
	expectStatus(t, "segunda ordem em A", res, body, http.StatusCreated)
	mustJSON(t, body, &a)
	res, body = c.patchWO(c.post, a, a.WorkOrders[1], "cancelled", map[string]any{"outcome": "Não precisa"})
	expectStatus(t, "cancelar em A", res, body, http.StatusOK)
	mustJSON(t, body, &a)
	var cancelled apitypes.WorkOrder
	for _, o := range a.WorkOrders {
		if o.Status == "cancelled" {
			cancelled = o
		}
	}
	updWO := "UPDATE work_orders SET %s WHERE id = $1 AND $2::uuid IS NOT NULL"
	requireAppSQLState(t, c.ten, "editar cancelada", "23514", sqlSet(updWO, "description = 'Outra'"), cancelled.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "pular para concluída", "23514",
		sqlSet(updWO, "status = 'completed', outcome = 'x', finished_at = now()"), openWO.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "trocar chamado da ordem", "23514",
		sqlSet(updWO, "ticket_id = '"+b.Id.String()+"'"), openWO.Id, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "resultado sem concluir", "23514",
		sqlSet(updWO, "outcome = 'x', finished_at = now()"), openWO.Id, c.ten.OwnerMember)
	// A tem responsável; só a ordem aberta impede resolver pelo banco.
	res, body = c.post.do(http.MethodPut, c.base+"/"+a.Id.String()+"/assignee", map[string]any{"version": a.Version, "membership_id": c.ten.EngineerMember})
	expectStatus(t, "responsável em A", res, body, http.StatusOK)
	requireAppSQLState(t, c.ten, "resolver com ordem aberta", "23514",
		"UPDATE service_tickets SET status = 'resolved', resolution = 'x', resolved_at = now(), next_action = NULL, next_action_due = NULL WHERE id = $1 AND $2::uuid IS NOT NULL",
		a.Id, c.ten.OwnerMember)
}

func sqlSet(tpl, set string) string { return strings.Replace(tpl, "%s", set, 1) }
