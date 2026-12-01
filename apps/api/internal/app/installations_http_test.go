package app_test

import (
	"net/http"
	"testing"
	"time"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// Instalação (ADR 0023): estados da §11.3, equipe só de vinculados, agenda no alcance de cada pessoa, conclusão
// só com checklist ligado concluído (invariante 6) ou por exceção autorizada com motivo e auditoria.
func TestInstallationLifecycle(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Instalação")
	cs := newChecklistSetup(t, s, ten)
	grantSystemRole(t, ten, ten.Seller2Member.String(), "installation_coordinator")
	coord := s.newClient()
	coord.login(ten.Seller2Email, sellerPassword)
	eng := s.newClient()
	eng.login(ten.EngineerEmail, sellerPassword)
	base := cs.path + "/installations"

	res, body := coord.do(http.MethodPost, base, nil)
	expectStatus(t, "coordenador sem vínculo", res, body, http.StatusNotFound)
	res, body = cs.seller.do(http.MethodPost, base, nil)
	expectStatus(t, "vendedor planeja", res, body, http.StatusForbidden)
	for _, m := range []string{ten.Seller2Member.String(), ten.EngineerMember.String()} {
		res, body = cs.owner.do(http.MethodPost, cs.path+"/members", map[string]any{"membership_id": m})
		expectStatus(t, "vincular", res, body, http.StatusOK)
	}
	res, body = eng.do(http.MethodPost, base, nil)
	expectStatus(t, "engenharia planeja", res, body, http.StatusForbidden)
	res, body = coord.do(http.MethodPost, base, nil)
	expectStatus(t, "planejar", res, body, http.StatusCreated)
	var in apitypes.Installation
	mustJSON(t, body, &in)
	res, body = coord.do(http.MethodPost, base, nil)
	expectProblem(t, "segunda ativa", res, body, http.StatusConflict, "installation_active")

	ip := base + "/" + in.Id.String()
	move := func(cl *client, status string, blocked, cancel any) (*http.Response, []byte) {
		return cl.do(http.MethodPatch, ip, map[string]any{"version": in.Version, "status": status, "blocked_reason": blocked, "cancel_reason": cancel})
	}
	keep := func(name string, res *http.Response, body []byte, want int) {
		t.Helper()
		expectStatus(t, name, res, body, want)
		mustJSON(t, body, &in)
	}

	res, body = move(coord, "team_confirmed", nil, nil)
	expectProblem(t, "confirmar sem equipe", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = coord.do(http.MethodPut, ip+"/team/"+ten.SellerMember.String(), nil)
	expectProblem(t, "equipe sem vínculo", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = coord.do(http.MethodPut, ip+"/team/"+ten.EngineerMember.String(), nil)
	keep("incluir engenharia", res, body, http.StatusOK)
	res, body = move(coord, "in_field", nil, nil)
	expectProblem(t, "pular etapas", res, body, http.StatusConflict, "invalid_transition")
	res, body = move(coord, "team_confirmed", nil, nil)
	keep("confirmar equipe", res, body, http.StatusOK)
	res, body = coord.do(http.MethodDelete, ip+"/team/"+ten.EngineerMember.String(), nil)
	expectProblem(t, "esvaziar equipe confirmada", res, body, http.StatusConflict, "team_empty")
	res, body = cs.owner.do(http.MethodDelete, cs.path+"/members/"+ten.EngineerMember.String(), nil)
	expectProblem(t, "desvincular quem está na equipe", res, body, http.StatusConflict, "member_assigned")
	res, body = move(coord, "material_checked", nil, nil)
	keep("material conferido", res, body, http.StatusOK)
	if in.MaterialsCheckedAt == nil || in.MaterialsCheckedByName == nil {
		t.Fatalf("material sem quem/quando: %s", body)
	}
	res, body = move(coord, "in_field", nil, nil)
	keep("em campo", res, body, http.StatusOK)
	res, body = move(coord, "blocked", nil, nil)
	expectProblem(t, "bloquear sem motivo", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = move(coord, "blocked", "Chuva forte", nil)
	keep("bloquear", res, body, http.StatusOK)
	res, body = move(coord, "in_field", nil, nil)
	keep("voltar a campo", res, body, http.StatusOK)
	if in.BlockedReason != nil {
		t.Fatalf("motivo do bloqueio deveria sair: %s", body)
	}
	res, body = cs.owner.do(http.MethodPatch, ip, map[string]any{"version": in.Version - 1, "status": "blocked", "blocked_reason": "x", "cancel_reason": nil})
	expectProblem(t, "versão velha", res, body, http.StatusConflict, "version_conflict")

	// Agenda: no alcance de cada pessoa.
	day := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
	res, body = coord.do(http.MethodPost, ip+"/visits", map[string]any{"visit_date": day, "period": "morning", "notes": "Levar escada"})
	keep("agendar", res, body, http.StatusCreated)
	res, body = coord.do(http.MethodPost, ip+"/visits", map[string]any{"visit_date": day, "period": "morning", "notes": nil})
	expectProblem(t, "mesmo período", res, body, http.StatusConflict, "visit_taken")
	res, body = coord.do(http.MethodPost, ip+"/visits", map[string]any{"visit_date": day, "period": "afternoon", "notes": nil})
	keep("tarde", res, body, http.StatusCreated)
	res, body = coord.do(http.MethodDelete, ip+"/visits/"+in.Visits[1].Id.String(), nil)
	keep("tirar tarde", res, body, http.StatusOK)
	if len(in.Visits) != 1 {
		t.Fatalf("agenda: %s", body)
	}
	for _, who := range []struct {
		name string
		c    *client
		want int
	}{{"engenharia vinculada", eng, 1}, {"vendedor da venda", cs.seller, 1}, {"proprietária", cs.owner, 1}} {
		var ag apitypes.Agenda
		res, body = who.c.do(http.MethodGet, "/api/v1/agenda", nil)
		mustJSON(t, body, &ag)
		if res.StatusCode != http.StatusOK || len(ag.Items) != who.want {
			t.Fatalf("agenda de %s: %d %s", who.name, res.StatusCode, body)
		}
	}
	res, body = cs.owner.do(http.MethodGet, "/api/v1/agenda?days=0", nil)
	expectStatus(t, "agenda com dias inválido", res, body, http.StatusBadRequest)

	// Conclusão: sem checklist ligado só por exceção; com checklist aberto, não.
	res, body = move(coord, "completed", nil, nil)
	expectProblem(t, "concluir sem checklist", res, body, http.StatusConflict, "checklist_missing")
	res, body = eng.do(http.MethodPost, cs.path+"/checklists", map[string]any{"template_id": cs.template.Id, "installation_id": in.Id})
	expectStatus(t, "checklist da instalação", res, body, http.StatusCreated)
	var ck apitypes.ProjectChecklist
	mustJSON(t, body, &ck)
	if ck.InstallationId == nil || *ck.InstallationId != in.Id {
		t.Fatalf("checklist sem instalação: %s", body)
	}
	res, body = move(coord, "completed", nil, nil)
	expectProblem(t, "concluir com checklist aberto", res, body, http.StatusConflict, "checklist_incomplete")

	// Exceção: só empresa, motivo de pelo menos 10 caracteres; cancela o checklist aberto; auditoria própria.
	exc := func(cl *client, reason string) (*http.Response, []byte) {
		return cl.do(http.MethodPost, ip+"/exception", map[string]any{"version": in.Version, "reason": reason})
	}
	res, body = exc(coord, "Cliente aceitou sem a foto final")
	expectStatus(t, "exceção pelo coordenador", res, body, http.StatusForbidden)
	// Papéis próprios da empresa: conduzir a instalação com escopo de empresa não dá exceção (permissão própria), e a
	// exceção concedida só no escopo de projeto não vale (exige empresa).
	ownerTenantExec(t, ten.ID,
		`INSERT INTO roles (id, tenant_id, key, name) VALUES ('01a00000-0000-7000-8000-00000000e001', app_current_tenant(), 'inst_empresa', 'Instalação empresa')`,
		`INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope) VALUES ('01a00000-0000-7000-8000-00000000e001', app_current_tenant(), 'project.installation.write', 'tenant')`,
		`INSERT INTO role_assignments (tenant_id, membership_id, role_id) VALUES (app_current_tenant(), '`+ten.FinanceMember.String()+`', '01a00000-0000-7000-8000-00000000e001')`,
		`INSERT INTO roles (id, tenant_id, key, name) VALUES ('01a00000-0000-7000-8000-00000000e002', app_current_tenant(), 'excecao_projeto', 'Exceção no projeto')`,
		`INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope) VALUES ('01a00000-0000-7000-8000-00000000e002', app_current_tenant(), 'project.installation.exception', 'project')`,
		`INSERT INTO role_assignments (tenant_id, membership_id, role_id) VALUES (app_current_tenant(), '`+ten.Seller2Member.String()+`', '01a00000-0000-7000-8000-00000000e002')`)
	fin := s.newClient()
	fin.login(ten.FinanceEmail, sellerPassword)
	res, body = exc(fin, "Cliente aceitou sem a foto final")
	expectStatus(t, "exceção por quem só conduz a instalação", res, body, http.StatusForbidden)
	res, body = exc(coord, "Cliente aceitou sem a foto final")
	expectStatus(t, "exceção no escopo de projeto", res, body, http.StatusForbidden)
	res, body = exc(cs.owner, "curto")
	expectProblem(t, "exceção sem motivo suficiente", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = exc(cs.owner, "Cliente aceitou sem a foto final; registro feito no contrato")
	keep("exceção", res, body, http.StatusOK)
	if in.Status != "completed" || in.ExceptionReason == nil || in.CompletedByName == nil || in.ChecklistsOpen != 0 {
		t.Fatalf("conclusão por exceção: %s", body)
	}
	if n := ownerQueryInt(t, ten.ID, "SELECT count(*) FROM audit_events WHERE action = 'project.installation.exception' AND outcome = 'success'"); n != 1 {
		t.Fatalf("auditoria da exceção: %d", n)
	}
	if n := ownerQueryInt(t, ten.ID, "SELECT count(*) FROM project_checklists WHERE id = $1 AND status = 'cancelled'", ck.Id); n != 1 {
		t.Fatalf("checklist aberto deveria ser cancelado pela exceção")
	}
	res, body = move(cs.owner, "blocked", "x", nil)
	expectProblem(t, "mexer em concluída", res, body, http.StatusConflict, "installation_closed")
	res, body = coord.do(http.MethodPost, ip+"/visits", map[string]any{"visit_date": day, "period": "full_day", "notes": nil})
	expectProblem(t, "agendar em concluída", res, body, http.StatusConflict, "installation_closed")
	var ag apitypes.Agenda
	_, body = cs.owner.do(http.MethodGet, "/api/v1/agenda", nil)
	mustJSON(t, body, &ag)
	if len(ag.Items) != 0 {
		t.Fatalf("concluída sai da agenda: %s", body)
	}

	// Nova instalação: cancelar cancela o checklist aberto.
	res, body = coord.do(http.MethodPost, base, nil)
	keep("planejar 2", res, body, http.StatusCreated)
	ip = base + "/" + in.Id.String()
	res, body = eng.do(http.MethodPost, cs.path+"/checklists", map[string]any{"template_id": cs.template.Id, "installation_id": in.Id})
	mustJSON(t, body, &ck)
	res, body = move(coord, "cancelled", nil, nil)
	expectProblem(t, "cancelar sem motivo", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = move(coord, "cancelled", nil, "Cliente desistiu da data")
	keep("cancelar", res, body, http.StatusOK)
	if n := ownerQueryInt(t, ten.ID, "SELECT count(*) FROM project_checklists WHERE id = $1 AND status = 'cancelled'", ck.Id); n != 1 {
		t.Fatalf("cancelar instalação deveria cancelar o checklist")
	}
	res, body = eng.do(http.MethodPost, cs.path+"/checklists", map[string]any{"template_id": cs.template.Id, "installation_id": in.Id})
	expectProblem(t, "checklist em instalação cancelada", res, body, http.StatusConflict, "installation_closed")

	// Caminho normal: checklist concluído com foto verificada, depois a instalação.
	res, body = coord.do(http.MethodPost, base, nil)
	keep("planejar 3", res, body, http.StatusCreated)
	ip = base + "/" + in.Id.String()
	coord.do(http.MethodPut, ip+"/team/"+ten.EngineerMember.String(), nil)
	for _, st := range []string{"team_confirmed", "material_checked", "in_field"} {
		res, body = move(coord, st, nil, nil)
		keep(st, res, body, http.StatusOK)
	}
	res, body = eng.do(http.MethodPost, cs.path+"/checklists", map[string]any{"template_id": cs.template.Id, "installation_id": in.Id})
	mustJSON(t, body, &ck)
	for i, v := range []map[string]any{{"checked": true, "document_id": nil}, {"checked": nil, "document_id": cs.photo.Id}} {
		res, body = eng.do(http.MethodPut, cs.path+"/checklists/"+ck.Id.String()+"/items/"+ck.Items[i].ItemId.String(),
			map[string]any{"version": ck.Version, "checked": v["checked"], "text_value": nil, "document_id": v["document_id"]})
		expectStatus(t, "responder", res, body, http.StatusOK)
		mustJSON(t, body, &ck)
	}
	res, body = eng.do(http.MethodPost, cs.path+"/checklists/"+ck.Id.String()+"/complete", map[string]any{"version": ck.Version})
	expectStatus(t, "concluir checklist", res, body, http.StatusOK)
	res, body = move(coord, "completed", nil, nil)
	keep("concluir instalação", res, body, http.StatusOK)
	if in.Status != "completed" || in.ExceptionReason != nil || in.ChecklistsCompleted != 1 {
		t.Fatalf("conclusão normal: %s", body)
	}
	completedID := in.Id

	// Banco como última barreira (como app_runtime), numa instalação em campo sem checklist.
	res, body = coord.do(http.MethodPost, base, nil)
	keep("planejar 4", res, body, http.StatusCreated)
	ip = base + "/" + in.Id.String()
	requireAppSQLState(t, ten, "confirmar sem equipe no banco", "23514",
		"UPDATE installations SET status = 'team_confirmed' WHERE id = $1 AND $2::uuid IS NOT NULL", in.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "equipe sem vínculo no banco", "23514",
		"INSERT INTO installation_assignments (tenant_id, installation_id, membership_id, created_by_membership_id) SELECT tenant_id, $1, $2, $2 FROM installations WHERE id = $1",
		in.Id, ten.SellerMember)
	coord.do(http.MethodPut, ip+"/team/"+ten.EngineerMember.String(), nil)
	for _, st := range []string{"team_confirmed", "material_checked", "in_field"} {
		res, body = move(coord, st, nil, nil)
		keep(st+" 4", res, body, http.StatusOK)
	}
	requireAppSQLState(t, ten, "concluir sem checklist nem exceção no banco", "23514",
		"UPDATE installations SET status = 'completed', completed_at = now(), completed_by = $2 WHERE id = $1", in.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "exceção curta no banco", "23514",
		"UPDATE installations SET status = 'completed', completed_at = now(), completed_by = $2, exception_reason = 'curto' WHERE id = $1", in.Id, ten.OwnerMember)
	res, body = eng.do(http.MethodPost, cs.path+"/checklists", map[string]any{"template_id": cs.template.Id, "installation_id": in.Id})
	expectStatus(t, "checklist aberto na 4", res, body, http.StatusCreated)
	requireAppSQLState(t, ten, "concluir com checklist aberto no banco (mesmo por exceção)", "23514",
		"UPDATE installations SET status = 'completed', completed_at = now(), completed_by = $2, exception_reason = 'Motivo longo o bastante' WHERE id = $1", in.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "pular para planejada no banco", "23514",
		"UPDATE installations SET status = 'planned' WHERE id = $1 AND $2::uuid IS NOT NULL", in.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "mexer em concluída no banco", "23514",
		"UPDATE installations SET status = 'blocked', blocked_reason = 'x', completed_at = NULL, completed_by = NULL WHERE id = $1 AND $2::uuid IS NOT NULL", completedID, ten.OwnerMember)
	requireAppSQLState(t, ten, "agenda de concluída no banco", "23514",
		"INSERT INTO installation_visits (id, tenant_id, installation_id, visit_date, period, created_by_membership_id) SELECT gen_random_uuid(), tenant_id, $1, current_date, 'morning', $2 FROM installations WHERE id = $1",
		completedID, ten.OwnerMember)
	requireAppSQLState(t, ten, "apagar instalação", "42501", "DELETE FROM installations WHERE id = $1 AND $2::uuid IS NOT NULL", in.Id, ten.OwnerMember)
}
