package app_test

import (
	"net/http"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// Modelos de checklist versionados (ADR 0021): só a administração da empresa escreve; publicar exige itens e a
// origem dos requisitos; versão publicada é imutável na API e no banco; nova versão copia a última publicada;
// arquivar não mexe nas versões; outra empresa não enxerga.
func TestChecklistTemplatesVersioned(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Checklists")
	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	admin := s.newClient()
	admin.login(f.AdminEmail, adminPassword)

	for _, who := range []struct{ name, email string }{{"vendedor", f.SellerEmail}, {"engenharia", f.EngineerEmail}, {"financeiro", f.FinanceEmail}} {
		c := s.newClient()
		c.login(who.email, sellerPassword)
		res, body := c.do(http.MethodGet, "/api/v1/checklist-templates", nil)
		expectStatus(t, who.name+" lista modelos", res, body, http.StatusForbidden)
		res, body = c.do(http.MethodPost, "/api/v1/checklist-templates", map[string]any{"name": "X"})
		expectStatus(t, who.name+" cria modelo", res, body, http.StatusForbidden)
	}

	res, body := owner.do(http.MethodPost, "/api/v1/checklist-templates", map[string]any{"name": "  Vistoria padrão  "})
	expectStatus(t, "criar modelo", res, body, http.StatusCreated)
	var tpl apitypes.ChecklistTemplate
	mustJSON(t, body, &tpl)
	if tpl.Name != "Vistoria padrão" || len(tpl.Versions) != 1 || tpl.Versions[0].Status != "draft" || tpl.Versions[0].Number != 1 {
		t.Fatalf("modelo novo deveria vir com o rascunho v1: %s", body)
	}
	res, body = admin.do(http.MethodPost, "/api/v1/checklist-templates", map[string]any{"name": "VISTORIA padrão"})
	if res.StatusCode == http.StatusCreated {
		t.Fatalf("nome repetido (sem diferenciar maiúsculas) deveria falhar: %s", body)
	}
	res, body = admin.do(http.MethodPost, "/api/v1/checklist-templates", map[string]any{"name": "Vistoria padrão"})
	expectProblem(t, "nome repetido", res, body, http.StatusConflict, "template_name_taken")

	base := "/api/v1/checklist-templates/" + tpl.Id.String()
	v1 := base + "/versions/1"
	items := []map[string]any{
		{"label": "Item de conferência A", "kind": "check", "required": true, "help_text": nil},
		{"label": "Observação geral", "kind": "text", "required": false, "help_text": "  Opcional  "},
		{"label": "Foto do local", "kind": "photo", "required": true, "help_text": nil},
	}
	// Rascunho: revisão, itens válidos, origem opcional até publicar.
	res, body = owner.do(http.MethodPut, v1, map[string]any{"revision": 1, "requirements_source": nil,
		"items": []map[string]any{{"label": "Y", "kind": "audio", "required": true, "help_text": nil}}})
	if res.StatusCode != http.StatusBadRequest && res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("tipo de item inválido deveria falhar: %d %s", res.StatusCode, body)
	}
	res, body = owner.do(http.MethodPut, v1, map[string]any{"revision": 1, "requirements_source": nil,
		"items": []map[string]any{{"label": "   ", "kind": "check", "required": true, "help_text": nil}}})
	expectStatus(t, "item sem texto", res, body, http.StatusUnprocessableEntity)
	res, body = owner.do(http.MethodPut, v1, map[string]any{"revision": 1, "requirements_source": nil, "items": []map[string]any{}})
	expectStatus(t, "rascunho vazio", res, body, http.StatusOK)
	var ver apitypes.ChecklistVersion
	mustJSON(t, body, &ver)
	res, body = owner.do(http.MethodPost, v1+"/publish", map[string]any{"revision": ver.Revision})
	expectProblem(t, "publicar sem itens", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = owner.do(http.MethodPut, v1, map[string]any{"revision": ver.Revision, "requirements_source": nil, "items": items})
	expectStatus(t, "salvar itens", res, body, http.StatusOK)
	mustJSON(t, body, &ver)
	if len(ver.Items) != 3 || ver.Items[2].Position != 3 || ver.Items[1].HelpText == nil || *ver.Items[1].HelpText != "Opcional" {
		t.Fatalf("itens salvos errados: %s", body)
	}
	res, body = admin.do(http.MethodPut, v1, map[string]any{"revision": ver.Revision - 1, "requirements_source": nil, "items": items})
	expectProblem(t, "revisão velha", res, body, http.StatusConflict, "version_conflict")
	res, body = owner.do(http.MethodPost, v1+"/publish", map[string]any{"revision": ver.Revision})
	expectProblem(t, "publicar sem origem", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = owner.do(http.MethodPut, v1, map[string]any{"revision": ver.Revision,
		"requirements_source": "Procedimento interno PI-01, aprovado pelo responsável técnico da empresa", "items": items})
	expectStatus(t, "salvar origem", res, body, http.StatusOK)
	mustJSON(t, body, &ver)
	res, body = admin.do(http.MethodPost, v1+"/publish", map[string]any{"revision": ver.Revision})
	expectStatus(t, "publicar", res, body, http.StatusOK)
	mustJSON(t, body, &ver)
	if ver.Status != "published" || ver.PublishedAt == nil || ver.PublishedByName == nil {
		t.Fatalf("publicação sem autor/data: %s", body)
	}

	// Publicada é definitiva na API.
	res, body = owner.do(http.MethodPut, v1, map[string]any{"revision": ver.Revision, "requirements_source": "x", "items": items})
	expectProblem(t, "editar publicada", res, body, http.StatusConflict, "version_published")
	res, body = owner.do(http.MethodPost, v1+"/publish", map[string]any{"revision": ver.Revision})
	expectProblem(t, "publicar de novo", res, body, http.StatusConflict, "version_published")

	// Nova versão copia itens e origem; só um rascunho por vez.
	res, body = owner.do(http.MethodPost, base+"/versions", nil)
	expectStatus(t, "nova versão", res, body, http.StatusCreated)
	var v2 apitypes.ChecklistVersion
	mustJSON(t, body, &v2)
	if v2.Number != 2 || v2.Status != "draft" || len(v2.Items) != 3 || v2.RequirementsSource == nil {
		t.Fatalf("v2 deveria copiar a v1: %s", body)
	}
	res, body = owner.do(http.MethodPost, base+"/versions", nil)
	expectProblem(t, "segundo rascunho", res, body, http.StatusConflict, "draft_exists")
	res, body = owner.do(http.MethodPut, base+"/versions/2", map[string]any{"revision": v2.Revision,
		"requirements_source": v2.RequirementsSource, "items": items[:1]})
	expectStatus(t, "editar v2", res, body, http.StatusOK)
	res, body = owner.do(http.MethodGet, v1, nil)
	mustJSON(t, body, &ver)
	if res.StatusCode != http.StatusOK || len(ver.Items) != 3 {
		t.Fatalf("editar v2 não pode mexer na v1: %s", body)
	}

	// Arquivar: some do uso, as versões ficam; não abre versão nova enquanto arquivado.
	res, body = owner.do(http.MethodPatch, base, map[string]any{"version": tpl.Version, "name": "Vistoria padrão", "archived": true})
	expectStatus(t, "arquivar", res, body, http.StatusOK)
	mustJSON(t, body, &tpl)
	if !tpl.Archived || len(tpl.Versions) != 2 {
		t.Fatalf("arquivar: %s", body)
	}
	res, body = owner.do(http.MethodPut, base+"/versions/2", map[string]any{"revision": 99, "requirements_source": "x", "items": items})
	expectProblem(t, "editar rascunho de modelo arquivado", res, body, http.StatusConflict, "template_archived")
	res, body = owner.do(http.MethodPost, base+"/versions/2/publish", map[string]any{"revision": 99})
	expectProblem(t, "publicar rascunho de modelo arquivado", res, body, http.StatusConflict, "template_archived")
	res, body = owner.do(http.MethodPost, base+"/versions", nil)
	expectProblem(t, "versão nova em modelo arquivado", res, body, http.StatusConflict, "template_archived")
	res, body = owner.do(http.MethodPatch, base, map[string]any{"version": tpl.Version - 1, "name": "Outro", "archived": false})
	expectProblem(t, "modelo com versão velha", res, body, http.StatusConflict, "version_conflict")
	res, body = owner.do(http.MethodPatch, base, map[string]any{"version": tpl.Version, "name": "Outro"})
	expectStatus(t, "patch sem archived", res, body, http.StatusBadRequest)
	var list apitypes.ChecklistTemplateList
	res, body = admin.do(http.MethodGet, "/api/v1/checklist-templates", nil)
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 1 || !list.Items[0].Archived || !list.Items[0].HasDraft ||
		list.Items[0].PublishedNumber == nil || *list.Items[0].PublishedNumber != 1 {
		t.Fatalf("lista de modelos: %s", body)
	}

	// Outra empresa não enxerga.
	g := newTenant(t, "Solar Checklists Outra")
	other := s.newClient()
	other.login(g.OwnerEmail, ownerPassword)
	res, body = other.do(http.MethodGet, base, nil)
	expectStatus(t, "modelo de outra empresa", res, body, http.StatusNotFound)
	res, body = other.do(http.MethodGet, v1, nil)
	expectStatus(t, "versão de outra empresa", res, body, http.StatusNotFound)

	// O banco é a última barreira (como app_runtime).
	requireAppSQLState(t, f, "alterar versão publicada", "23514",
		"UPDATE checklist_versions SET requirements_source = 'x' WHERE template_id = $1 AND number = 1 AND $2::uuid IS NOT NULL", tpl.Id, f.OwnerMember)
	requireAppSQLState(t, f, "alterar item publicado", "23514",
		`UPDATE checklist_items SET label = 'x' WHERE version_id = (SELECT id FROM checklist_versions WHERE template_id = $1 AND number = 1) AND $2::uuid IS NOT NULL`, tpl.Id, f.OwnerMember)
	requireAppSQLState(t, f, "apagar item publicado", "23514",
		`DELETE FROM checklist_items WHERE version_id = (SELECT id FROM checklist_versions WHERE template_id = $1 AND number = 1) AND $2::uuid IS NOT NULL`, tpl.Id, f.OwnerMember)
	requireAppSQLState(t, f, "incluir item em publicada", "23514",
		`INSERT INTO checklist_items (id, tenant_id, version_id, position, label, kind, required)
		 SELECT gen_random_uuid(), tenant_id, id, 9, 'x', 'check', true FROM checklist_versions WHERE template_id = $1 AND number = 1 AND $2::uuid IS NOT NULL`, tpl.Id, f.OwnerMember)
	requireAppSQLState(t, f, "apagar versão", "42501",
		"DELETE FROM checklist_versions WHERE template_id = $1 AND $2::uuid IS NOT NULL", tpl.Id, f.OwnerMember)
	requireAppSQLState(t, f, "publicar sem origem no banco", "23514",
		`UPDATE checklist_versions SET status = 'published', published_at = now(), published_by_membership_id = $2,
		 requirements_source = NULL WHERE template_id = $1 AND number = 2`, tpl.Id, f.OwnerMember)
}

// expectProblem exige o status e o código do Problem Details.
func expectProblem(t *testing.T, what string, res *http.Response, body []byte, want int, code string) {
	t.Helper()
	expectStatus(t, what, res, body, want)
	if got := problemType(t, body); got != "/problems/"+code {
		t.Fatalf("%s: esperava %s, veio %s (%s)", what, code, got, body)
	}
}
