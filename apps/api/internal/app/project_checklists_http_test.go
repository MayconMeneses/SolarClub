package app_test

import (
	"net/http"
	"testing"
	"time"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
)

// Checklist no projeto (ADR 0022): aplica a última versão publicada (fixada), respostas do tipo do item com autor,
// foto só verificada do projeto (conferida de novo na conclusão), obrigatórios para concluir, concluído é
// definitivo, vistoria realizada exige o checklist ligado concluído e cancelar a vistoria cancela o checklist.
func TestProjectChecklistFlow(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Checklist Projeto")
	c, opp := salesFlow(t, s, ten)
	docs := map[string]apitypes.Document{}
	for _, kind := range []string{"site_photo", "energy_bill"} {
		f := docFlow{t: t, s: s, c: c, opp: opp, kind: kind}
		d := f.sendAndComplete(pdfSintetico("checklist "+kind), "application/pdf")
		f.verify(d, commercial.VerifyDocumentArgs{TenantID: ten.ID, ActorUserID: ten.SellerUser})
		docs[kind] = d
	}
	pending := docFlow{t: t, s: s, c: c, opp: opp, kind: "site_photo"}.sendAndComplete(pdfSintetico("nao verificada"), "application/pdf")

	_, body := c.do(http.MethodPost, "/api/v1/opportunities/"+opp.Id.String()+"/proposals", map[string]any{"title": "P"})
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	c.do(http.MethodPut, v1, map[string]any{"revision": 1, "valid_until": validUntil(), "notes": nil,
		"lines": []map[string]any{{"description": "Kit", "quantity": "1", "unit": "un", "unit_price_cents": 100}}})
	c.do(http.MethodPost, v1+"/send", nil)
	res, body := c.do(http.MethodPost, v1+"/accept", nil)
	expectStatus(t, "aceite", res, body, http.StatusCreated)
	var prj apitypes.Project
	mustJSON(t, body, &prj)
	path := "/api/v1/projects/" + prj.Id.String()

	owner := s.newClient()
	owner.login(ten.OwnerEmail, ownerPassword)
	// Modelo publicado: conferência obrigatória, texto opcional, foto obrigatória.
	res, body = owner.do(http.MethodPost, "/api/v1/checklist-templates", map[string]any{"name": "Vistoria"})
	expectStatus(t, "modelo", res, body, http.StatusCreated)
	var tpl apitypes.ChecklistTemplate
	mustJSON(t, body, &tpl)
	tv := "/api/v1/checklist-templates/" + tpl.Id.String() + "/versions/1"
	res, body = owner.do(http.MethodPut, tv, map[string]any{"revision": 1, "requirements_source": "Procedimento interno sintético",
		"items": []map[string]any{
			{"label": "Conferir A", "kind": "check", "required": true, "help_text": nil},
			{"label": "Observação", "kind": "text", "required": false, "help_text": nil},
			{"label": "Foto B", "kind": "photo", "required": true, "help_text": nil},
		}})
	expectStatus(t, "itens", res, body, http.StatusOK)
	var ver apitypes.ChecklistVersion
	mustJSON(t, body, &ver)
	res, body = owner.do(http.MethodPost, tv+"/publish", map[string]any{"revision": ver.Revision})
	expectStatus(t, "publicar", res, body, http.StatusOK)
	// Modelo só com rascunho não aparece nem é aplicável.
	res, body = owner.do(http.MethodPost, "/api/v1/checklist-templates", map[string]any{"name": "Só rascunho"})
	var draftOnly apitypes.ChecklistTemplate
	mustJSON(t, body, &draftOnly)

	eng := s.newClient()
	eng.login(ten.EngineerEmail, sellerPassword)
	res, body = eng.do(http.MethodGet, path+"/checklist-templates", nil)
	expectStatus(t, "engenharia sem vínculo", res, body, http.StatusNotFound)
	res, body = eng.do(http.MethodPost, path+"/checklists", map[string]any{"template_id": tpl.Id})
	expectStatus(t, "engenharia sem vínculo aplica", res, body, http.StatusNotFound)
	res, body = owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": ten.EngineerMember})
	expectStatus(t, "vincular", res, body, http.StatusOK)

	var opts apitypes.ProjectChecklistOptionList
	res, body = eng.do(http.MethodGet, path+"/checklist-templates", nil)
	mustJSON(t, body, &opts)
	if res.StatusCode != http.StatusOK || len(opts.Items) != 1 || opts.Items[0].TemplateId != tpl.Id || opts.Items[0].ItemCount != 3 {
		t.Fatalf("opções: %d %s", res.StatusCode, body)
	}
	res, body = eng.do(http.MethodPost, path+"/checklists", map[string]any{"template_id": draftOnly.Id})
	expectProblem(t, "modelo sem publicada", res, body, http.StatusUnprocessableEntity, "validation_failed")
	// O vendedor lê, mas não aplica.
	res, body = c.do(http.MethodPost, path+"/checklists", map[string]any{"template_id": tpl.Id})
	expectStatus(t, "vendedor aplica", res, body, http.StatusForbidden)

	// Vistoria com checklist ligado.
	res, body = eng.do(http.MethodPost, path+"/surveys", map[string]any{"scheduled_for": validUntil()})
	expectStatus(t, "agendar", res, body, http.StatusCreated)
	var sv apitypes.SiteSurvey
	mustJSON(t, body, &sv)
	res, body = eng.do(http.MethodPost, path+"/checklists", map[string]any{"template_id": tpl.Id, "survey_id": sv.Id})
	expectStatus(t, "aplicar", res, body, http.StatusCreated)
	var ck apitypes.ProjectChecklist
	mustJSON(t, body, &ck)
	if ck.Status != "open" || ck.VersionNumber != 1 || len(ck.Items) != 3 || ck.SurveyId == nil || ck.RequirementsSource == nil {
		t.Fatalf("checklist aplicado: %s", body)
	}
	item := func(i int) string {
		return path + "/checklists/" + ck.Id.String() + "/items/" + ck.Items[i].ItemId.String()
	}
	answer := func(cl *client, i int, checked any, text any, doc any) (*http.Response, []byte) {
		return cl.do(http.MethodPut, item(i), map[string]any{"version": ck.Version, "checked": checked, "text_value": text, "document_id": doc})
	}
	keep := func(name string, res *http.Response, body []byte) {
		t.Helper()
		expectStatus(t, name, res, body, http.StatusOK)
		mustJSON(t, body, &ck)
	}

	// Nova versão do modelo depois de aplicado não muda o checklist (versão fixada).
	res, body = owner.do(http.MethodPost, "/api/v1/checklist-templates/"+tpl.Id.String()+"/versions", nil)
	expectStatus(t, "v2 do modelo", res, body, http.StatusCreated)

	survey := func(status string, extra map[string]any) (*http.Response, []byte) {
		b := map[string]any{"version": sv.Version, "status": status, "scheduled_for": sv.ScheduledFor, "assignee_membership_id": sv.AssigneeMembershipId,
			"performed_on": nil, "roof_type": nil, "usable_area_m2": nil, "shading_notes": nil, "findings": nil, "cancel_reason": nil}
		for k, v := range extra {
			b[k] = v
		}
		return eng.do(http.MethodPatch, path+"/surveys/"+sv.Id.String(), b)
	}
	done := map[string]any{"performed_on": time.Now().AddDate(0, 0, -1).Format("2006-01-02"), "roof_type": "ceramic_tile", "findings": "Sem sombra"}
	res, body = survey("done", done)
	expectProblem(t, "vistoria com checklist aberto", res, body, http.StatusConflict, "checklist_incomplete")

	res, body = answer(eng, 0, nil, "texto", nil)
	expectStatus(t, "tipo errado", res, body, http.StatusUnprocessableEntity)
	res, body = answer(eng, 2, nil, nil, pending.Id)
	expectProblem(t, "foto não verificada", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = answer(eng, 2, nil, nil, docs["energy_bill"].Id)
	expectProblem(t, "conta de luz como foto", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = answer(eng, 0, false, nil, nil)
	keep("conferência não feita", res, body)
	res, body = eng.do(http.MethodPost, path+"/checklists/"+ck.Id.String()+"/complete", map[string]any{"version": ck.Version})
	expectProblem(t, "concluir sem obrigatórios", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = answer(eng, 0, true, nil, nil)
	keep("conferência feita", res, body)
	res, body = answer(eng, 1, nil, "  Tudo certo  ", nil)
	keep("texto", res, body)
	if ck.Items[1].TextValue == nil || *ck.Items[1].TextValue != "Tudo certo" || ck.Items[1].AnsweredByName == nil || ck.Items[1].AnsweredAt == nil {
		t.Fatalf("resposta sem autor/data: %+v", ck.Items[1])
	}
	res, body = answer(eng, 1, nil, nil, nil)
	keep("limpar texto", res, body)
	if ck.Items[1].TextValue != nil {
		t.Fatalf("resposta deveria ter sido limpa")
	}
	res, body = eng.do(http.MethodPut, item(2), map[string]any{"version": ck.Version - 1, "checked": nil, "text_value": nil, "document_id": docs["site_photo"].Id})
	expectProblem(t, "versão velha", res, body, http.StatusConflict, "version_conflict")
	res, body = answer(eng, 2, nil, nil, docs["site_photo"].Id)
	keep("foto verificada", res, body)
	if ck.Items[2].DocumentName == nil || len(ck.Items) != 3 {
		t.Fatalf("foto sem nome ou versão mudou: %s", body)
	}
	res, body = eng.do(http.MethodPost, path+"/checklists/"+ck.Id.String()+"/complete", map[string]any{"version": ck.Version})
	keep("concluir", res, body)
	if ck.Status != "completed" || ck.ClosedAt == nil || ck.ClosedByName == nil {
		t.Fatalf("conclusão: %s", body)
	}
	res, body = answer(eng, 1, nil, "depois", nil)
	expectProblem(t, "responder concluído", res, body, http.StatusConflict, "checklist_closed")

	res, body = survey("done", done)
	expectStatus(t, "vistoria realizada", res, body, http.StatusOK)
	res, body = eng.do(http.MethodPost, path+"/checklists", map[string]any{"template_id": tpl.Id, "survey_id": sv.Id})
	expectProblem(t, "checklist em vistoria realizada", res, body, http.StatusConflict, "survey_closed")

	// Cancelar vistoria cancela o checklist aberto ligado a ela.
	res, body = eng.do(http.MethodPost, path+"/surveys", map[string]any{"scheduled_for": validUntil()})
	mustJSON(t, body, &sv)
	res, body = eng.do(http.MethodPost, path+"/checklists", map[string]any{"template_id": tpl.Id, "survey_id": sv.Id})
	expectStatus(t, "aplicar 2", res, body, http.StatusCreated)
	var ck2 apitypes.ProjectChecklist
	mustJSON(t, body, &ck2)
	res, body = survey("cancelled", map[string]any{"cancel_reason": "Cliente remarcou"})
	expectStatus(t, "cancelar vistoria", res, body, http.StatusOK)
	var list apitypes.ProjectChecklistList
	res, body = c.do(http.MethodGet, path+"/checklists", nil)
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 2 || list.Items[0].Id != ck2.Id || list.Items[0].Status != "cancelled" {
		t.Fatalf("vendedor lê; checklist da vistoria cancelada: %d %s", res.StatusCode, body)
	}

	// Checklist aberto ligado a vistoria agendada, para testar o banco direto (a API barra antes).
	res, body = eng.do(http.MethodPost, path+"/surveys", map[string]any{"scheduled_for": validUntil()})
	mustJSON(t, body, &sv)
	res, body = eng.do(http.MethodPost, path+"/checklists", map[string]any{"template_id": tpl.Id, "survey_id": sv.Id})
	expectStatus(t, "aplicar 3", res, body, http.StatusCreated)
	var ck3 apitypes.ProjectChecklist
	mustJSON(t, body, &ck3)
	requireAppSQLState(t, ten, "foto não verificada no banco", "23514",
		`INSERT INTO checklist_responses (id, tenant_id, checklist_id, item_id, document_id, answered_by_membership_id)
		 SELECT gen_random_uuid(), tenant_id, $1, $2, $3, $4 FROM project_checklists WHERE id = $1`, ck3.Id, ck3.Items[2].ItemId, pending.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "conta de luz como foto no banco", "23514",
		`INSERT INTO checklist_responses (id, tenant_id, checklist_id, item_id, document_id, answered_by_membership_id)
		 SELECT gen_random_uuid(), tenant_id, $1, $2, $3, $4 FROM project_checklists WHERE id = $1`, ck3.Id, ck3.Items[2].ItemId, docs["energy_bill"].Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "vistoria realizada com checklist aberto no banco", "23514",
		`UPDATE site_surveys SET status = 'done', performed_on = current_date - 1, roof_type = 'other', findings = 'x', closed_at = now()
		 WHERE id = $1 AND $2::uuid IS NOT NULL`, sv.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "concluir sem obrigatórios no banco", "23514",
		`UPDATE project_checklists SET status = 'completed', closed_at = now(), closed_by_membership_id = $2 WHERE id = $1`, ck3.Id, ten.OwnerMember)
	// Arquivado não é aplicado.
	var cur apitypes.ChecklistTemplate
	_, body = owner.do(http.MethodGet, "/api/v1/checklist-templates/"+tpl.Id.String(), nil)
	mustJSON(t, body, &cur)
	res, body = owner.do(http.MethodPatch, "/api/v1/checklist-templates/"+tpl.Id.String(), map[string]any{"version": cur.Version, "name": cur.Name, "archived": true})
	expectStatus(t, "arquivar", res, body, http.StatusOK)
	res, body = owner.do(http.MethodPost, path+"/checklists", map[string]any{"template_id": tpl.Id})
	expectProblem(t, "aplicar arquivado", res, body, http.StatusConflict, "template_archived")

	// O banco é a última barreira (como app_runtime).
	requireAppSQLState(t, ten, "reabrir concluído", "23514",
		"UPDATE project_checklists SET status = 'open', closed_at = NULL, closed_by_membership_id = NULL WHERE id = $1 AND $2::uuid IS NOT NULL", ck.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "resposta em concluído", "23514",
		"UPDATE checklist_responses SET checked = false WHERE checklist_id = $1 AND checked AND $2::uuid IS NOT NULL", ck.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "apagar resposta de concluído", "23514",
		"DELETE FROM checklist_responses WHERE checklist_id = $1 AND $2::uuid IS NOT NULL", ck.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "aplicar modelo arquivado", "23514",
		`INSERT INTO project_checklists (id, tenant_id, project_id, version_id, created_by_membership_id)
		 SELECT gen_random_uuid(), tenant_id, $1, version_id, $2 FROM project_checklists WHERE id = $3`, prj.Id, ten.OwnerMember, ck.Id)
	requireAppSQLState(t, ten, "apagar checklist", "42501", "DELETE FROM project_checklists WHERE id = $1 AND $2::uuid IS NOT NULL", ck.Id, ten.OwnerMember)
}
