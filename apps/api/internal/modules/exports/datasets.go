package exports

import "strings"

// Conjunto exportado: um CSV no ZIP. Sem LIMIT de propósito: a exportação leva tudo (os testes comparam as contagens).
// Ficam de fora: sessões, credenciais (password_hash), eventos de segurança (acesso separado, §12), outbox, filas,
// contadores e a chave interna de armazenamento dos documentos. Os arquivos dos documentos também não vão.
// Do portal do cliente (ADR 0031) vão contas, convites e publicações, mas não o hash do token do convite.
type dataset struct {
	file string
	sql  string
}

// table monta "SELECT colunas FROM tabela WHERE tenant_id = app_current_tenant() ORDER BY ordem".
func table(file, name, cols, order string) dataset {
	return dataset{file: file, sql: "SELECT " + cols + " FROM " + name +
		" WHERE tenant_id = app_current_tenant() ORDER BY " + order}
}

var dataSets = []dataset{
	{file: "empresa.csv", sql: "SELECT id, name, status, timezone, created_at, updated_at FROM tenants WHERE id = app_current_tenant()"},
	{file: "membros.csv", sql: `SELECT m.id, u.display_name, u.email_normalized AS email, m.status, m.created_at, m.updated_at
		FROM tenant_memberships m JOIN users u ON u.id = m.user_id WHERE m.tenant_id = app_current_tenant() ORDER BY m.id`},
	{file: "papeis_dos_membros.csv", sql: `SELECT ra.id, ra.membership_id, r.key AS role, ra.scope_type, ra.scope_id, ra.valid_from,
		ra.expires_at, ra.revoked_at, ra.created_at
		FROM role_assignments ra JOIN roles r ON r.id = ra.role_id WHERE ra.tenant_id = app_current_tenant() ORDER BY ra.id`},
	table("clientes.csv", "customers", "id, kind, display_name, owner_membership_id, version, created_at, updated_at", "id"),
	table("contatos.csv", "contacts", "id, customer_id, name, email, phone, created_at, updated_at", "id"),
	table("locais_do_cliente.csv", "customer_sites", "id, customer_id, label, address, utility_name, uc_number, tariff_class, "+
		"connection_type, avg_monthly_kwh, version, created_by_membership_id, created_at, updated_at", "id"),
	table("oportunidades.csv", "opportunities", "id, customer_id, owner_membership_id, title, stage, estimated_value_cents, "+
		"next_action, next_action_due, lost_reason, closed_at, version, created_at, updated_at", "id"),
	table("oportunidade_atividades.csv", "opportunity_activities", "id, opportunity_id, author_membership_id, kind, body, occurred_at, created_at", "id"),
	table("oportunidade_eventos.csv", "opportunity_events", "id, opportunity_id, kind, actor_membership_id, from_value, to_value, "+
		"ref_id, ref_label, occurred_at", "id"),
	table("oportunidade_tarefas.csv", "opportunity_tasks", "id, opportunity_id, title, due_date, assignee_membership_id, status, "+
		"completed_at, completed_by_membership_id, created_by_membership_id, created_at", "id"),
	table("documentos.csv", "documents", "id, opportunity_id, ticket_id, kind, original_name, content_type, size, sha256, status, "+
		"reject_reason, uploaded_by_membership_id, created_at, uploaded_at, verified_at", "id"),
	table("propostas.csv", "proposals", "id, opportunity_id, code, title, created_by_membership_id, created_at", "id"),
	table("proposta_versoes.csv", "proposal_versions", "id, proposal_id, number, status, revision, valid_until, notes, "+
		"subtotal_cents, total_cents, created_by_membership_id, created_at, sent_at, accepted_at", "id"),
	table("proposta_linhas.csv", "proposal_lines", "id, version_id, position, description, quantity, unit, unit_price_cents, total_cents", "id"),
	table("projetos.csv", "projects", "id, code, name, status, customer_id, opportunity_id, proposal_id, proposal_version_id, "+
		"total_cents, created_by_membership_id, created_at", "id"),
	table("projeto_itens.csv", "project_items", "id, project_id, position, description, quantity, unit, unit_price_cents, total_cents", "id"),
	table("projeto_membros.csv", "project_members", "id, project_id, membership_id, added_by_membership_id, created_at", "id"),
	table("projeto_locais.csv", "project_sites", "project_id, site_id, created_at", "project_id, site_id"),
	table("projeto_pendencias.csv", "project_pendings", "id, project_id, title, source, responsible_membership_id, status, "+
		"next_action, next_action_due, protocol_number, resolution_note, closed_at, version, created_by_membership_id, created_at, updated_at", "id"),
	table("projeto_fatos.csv", "project_facts", "id, project_id, kind, occurred_on, evidence_source, protocol_number, "+
		"recorded_by_membership_id, recorded_at", "id"),
	table("projeto_custos.csv", "project_costs", "id, project_id, description, category, origin, origin_ref, amount_cents, "+
		"status, paid_on, committed_at, closed_at, version, created_by_membership_id, created_at, updated_at", "id"),
	table("vistorias.csv", "site_surveys", "id, project_id, status, scheduled_for, assignee_membership_id, performed_on, "+
		"roof_type, usable_area_m2, shading_notes, findings, cancel_reason, closed_at, version, created_by_membership_id, created_at, updated_at", "id"),
	table("checklist_modelos.csv", "checklist_templates", "id, name, archived_at, version, created_by_membership_id, created_at, updated_at", "id"),
	table("checklist_modelo_versoes.csv", "checklist_versions", "id, template_id, number, status, requirements_source, revision, "+
		"published_at, published_by_membership_id, created_by_membership_id, created_at, updated_at", "id"),
	table("checklist_modelo_itens.csv", "checklist_items", "id, version_id, position, label, kind, required, help_text", "id"),
	table("checklists.csv", "project_checklists", "id, project_id, version_id, survey_id, installation_id, status, closed_at, "+
		"closed_by_membership_id, version, created_by_membership_id, created_at, updated_at", "id"),
	table("checklist_respostas.csv", "checklist_responses", "id, checklist_id, item_id, checked, text_value, document_id, "+
		"answered_by_membership_id, answered_at", "id"),
	table("instalacoes.csv", "installations", "id, project_id, status, blocked_reason, materials_checked_at, materials_checked_by, "+
		"completed_at, completed_by, exception_reason, cancel_reason, version, created_by_membership_id, created_at, updated_at", "id"),
	table("instalacao_equipe.csv", "installation_assignments", "installation_id, membership_id, created_by_membership_id, created_at",
		"installation_id, membership_id"),
	table("instalacao_visitas.csv", "installation_visits", "id, installation_id, visit_date, period, notes, created_by_membership_id, created_at", "id"),
	table("equipamentos.csv", "serialized_assets", "id, project_id, installation_id, kind, manufacturer, model, serial, status, "+
		"replaces_asset_id, closed_reason, closed_at, version, created_by_membership_id, created_at, updated_at", "id"),
	table("equipamento_eventos.csv", "asset_events", "id, asset_id, kind, related_asset_id, reason, actor_membership_id, occurred_at", "id"),
	table("chamados.csv", "service_tickets", "id, project_id, asset_id, title, description, opened_via, priority, status, "+
		"assignee_membership_id, next_action, next_action_due, resolution, resolved_at, closed_at, version, created_by_membership_id, "+
		"created_at, updated_at", "id"),
	table("chamado_eventos.csv", "ticket_events", "id, ticket_id, work_order_id, kind, from_status, to_status, assignee_membership_id, "+
		"note, actor_membership_id, occurred_at", "id"),
	table("ordens_de_servico.csv", "work_orders", "id, ticket_id, technician_membership_id, scheduled_date, period, description, "+
		"status, outcome, finished_at, version, created_by_membership_id, created_at, updated_at", "id"),
	table("ordem_pecas.csv", "work_order_parts", "id, work_order_id, description, quantity, unit, added_by_membership_id, created_at, "+
		"removed_by_membership_id, removed_at", "id"),
	table("chamado_mensagens.csv", "ticket_messages", "id, ticket_id, author_membership_id, from_customer, body, created_at", "id"),
	table("chamado_avaliacoes.csv", "ticket_ratings", "ticket_id, author_membership_id, score, comment, resolved_at, created_at", "ticket_id"),
	table("portal_convites.csv", "customer_portal_invites", "id, customer_id, created_by_membership_id, expires_at, created_at, "+
		"redeemed_at, redeemed_membership_id, revoked_at", "id"),
	table("portal_contas.csv", "customer_portal_accounts", "membership_id, customer_id, invite_id, created_at", "membership_id"),
	table("documentos_publicados.csv", "document_customer_publications", "document_id, published_by_membership_id, published_at", "document_id"),
}

var auditSets = []dataset{
	{file: "auditoria.csv", sql: `SELECT a.id, a.occurred_at, a.actor_type, a.actor_user_id, u.display_name AS actor_name, a.action,
		a.resource_type, a.resource_id, a.outcome, a.reason, a.request_id, a.metadata
		FROM audit_events a LEFT JOIN users u ON u.id = a.actor_user_id
		WHERE a.tenant_id = app_current_tenant() ORDER BY a.occurred_at, a.id`},
}

// neutralize evita fórmula ao abrir no Excel/Calc (CSV injection): célula que começa com = + - @, tabulação ou
// retorno ganha um apóstrofo na frente. Número puro (ex.: -5) passa intacto.
func neutralize(v string) string {
	if v == "" || !strings.ContainsAny(v[:1], "=+-@\t\r") || isNumber(v) {
		return v
	}
	return "'" + v
}

func isNumber(v string) bool {
	if strings.HasPrefix(v, "-") {
		v = v[1:]
	}
	if v == "" {
		return false
	}
	dot := false
	for _, c := range v {
		switch {
		case c >= '0' && c <= '9':
		case c == '.' && !dot:
			dot = true
		default:
			return false
		}
	}
	return true
}
