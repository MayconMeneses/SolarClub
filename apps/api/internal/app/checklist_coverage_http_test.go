package app_test

import (
	"net/http"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
)

// checklistSetup: venda aceita virando projeto, uma foto do local verificada e um modelo publicado com uma
// conferência obrigatória e uma foto obrigatória.
type checklistSetup struct {
	seller, owner *client
	path          string
	project       apitypes.Project
	template      apitypes.ChecklistTemplate
	photo         apitypes.Document
}

func newChecklistSetup(t *testing.T, s *server, ten tenantFixture) checklistSetup {
	t.Helper()
	c, opp := salesFlow(t, s, ten)
	f := docFlow{t: t, s: s, c: c, opp: opp, kind: "site_photo"}
	photo := f.sendAndComplete(pdfSintetico("foto "+ten.OwnerEmail), "application/pdf")
	f.verify(photo, commercial.VerifyDocumentArgs{TenantID: ten.ID, ActorUserID: ten.SellerUser})
	prj := acceptOpportunity(t, c, opp)

	owner := s.newClient()
	owner.login(ten.OwnerEmail, ownerPassword)
	res, body := owner.do(http.MethodPost, "/api/v1/checklist-templates", map[string]any{"name": "Conferência"})
	expectStatus(t, "modelo", res, body, http.StatusCreated)
	var tpl apitypes.ChecklistTemplate
	mustJSON(t, body, &tpl)
	tv := "/api/v1/checklist-templates/" + tpl.Id.String() + "/versions/1"
	res, body = owner.do(http.MethodPut, tv, map[string]any{"revision": 1, "requirements_source": "Procedimento interno sintético",
		"items": []map[string]any{
			{"label": "Conferir A", "kind": "check", "required": true, "help_text": nil},
			{"label": "Foto B", "kind": "photo", "required": true, "help_text": nil},
		}})
	expectStatus(t, "itens", res, body, http.StatusOK)
	var ver apitypes.ChecklistVersion
	mustJSON(t, body, &ver)
	res, body = owner.do(http.MethodPost, tv+"/publish", map[string]any{"revision": ver.Revision})
	expectStatus(t, "publicar", res, body, http.StatusOK)
	return checklistSetup{seller: c, owner: owner, path: "/api/v1/projects/" + prj.Id.String(), project: prj, template: tpl, photo: photo}
}

// acceptOpportunity faz proposta, envio e aceite; devolve o projeto criado.
func acceptOpportunity(t *testing.T, c *client, opp apitypes.Opportunity) apitypes.Project {
	t.Helper()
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
	return prj
}

// grantSystemRole dá a um membro um papel de sistema a mais (preparo de teste, como dono do schema).
func grantSystemRole(t *testing.T, ten tenantFixture, member, role string) {
	t.Helper()
	ownerTenantExec(t, ten.ID, `INSERT INTO role_assignments (tenant_id, membership_id, role_id)
		SELECT app_current_tenant(), '`+member+`', id FROM roles WHERE key = '`+role+`' AND tenant_id IS NULL`)
}

// A foto é conferida de novo na conclusão (ADR 0022): se deixar de ser foto verificada depois de respondida, a API
// recusa (422 evidence) e o banco também. Hoje "verificado" é final pela aplicação; o teste simula a perda de
// validade desligando, só no preparo, o gatilho de documentos.
func TestChecklistCompletionRechecksEvidence(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Evidência")
	cs := newChecklistSetup(t, s, ten)
	res, body := cs.owner.do(http.MethodPost, cs.path+"/checklists", map[string]any{"template_id": cs.template.Id})
	expectStatus(t, "aplicar", res, body, http.StatusCreated)
	var ck apitypes.ProjectChecklist
	mustJSON(t, body, &ck)
	put := func(i int, checked, doc any) {
		t.Helper()
		res, body := cs.owner.do(http.MethodPut, cs.path+"/checklists/"+ck.Id.String()+"/items/"+ck.Items[i].ItemId.String(),
			map[string]any{"version": ck.Version, "checked": checked, "text_value": nil, "document_id": doc})
		expectStatus(t, "responder", res, body, http.StatusOK)
		mustJSON(t, body, &ck)
	}
	put(0, true, nil)
	put(1, nil, cs.photo.Id)

	ownerTenantExec(t, ten.ID,
		"ALTER TABLE documents DISABLE TRIGGER documents_guard",
		"UPDATE documents SET status = 'rejected', verified_at = NULL, reject_reason = 'perda simulada' WHERE id = '"+cs.photo.Id.String()+"'",
		"ALTER TABLE documents ENABLE TRIGGER documents_guard")

	res, body = cs.owner.do(http.MethodPost, cs.path+"/checklists/"+ck.Id.String()+"/complete", map[string]any{"version": ck.Version})
	expectProblem(t, "concluir com foto que deixou de valer", res, body, http.StatusUnprocessableEntity, "validation_failed")
	requireAppSQLState(t, ten, "concluir com foto inválida no banco", "23514",
		`UPDATE project_checklists SET status = 'completed', closed_at = now(), closed_by_membership_id = $2 WHERE id = $1`, ck.Id, ten.OwnerMember)
	// A recusa não muda nada: o checklist continua aberto.
	if n := ownerQueryInt(t, ten.ID, "SELECT count(*) FROM project_checklists WHERE id = $1 AND status = 'open'", ck.Id); n != 1 {
		t.Fatalf("checklist deveria continuar aberto: %d", n)
	}
}

// Papéis da matriz (ADR 0021 H35 e ADR 0022 H36): o gestor comercial não escreve modelos, mas aplica checklist em
// qualquer projeto; técnico interno e coordenador de instalação só nos projetos vinculados; o financeiro, que lê
// projetos, não aplica.
func TestChecklistRoles(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Papéis Checklist")
	cs := newChecklistSetup(t, s, ten)
	apply := map[string]any{"template_id": cs.template.Id}

	// Seller2 vira gestor comercial.
	grantSystemRole(t, ten, ten.Seller2Member.String(), "commercial_manager")
	mgr := s.newClient()
	mgr.login(ten.Seller2Email, sellerPassword)
	res, body := mgr.do(http.MethodGet, "/api/v1/checklist-templates", nil)
	expectStatus(t, "gestor lista modelos", res, body, http.StatusForbidden)
	res, body = mgr.do(http.MethodPost, "/api/v1/checklist-templates", map[string]any{"name": "Do gestor"})
	expectStatus(t, "gestor cria modelo", res, body, http.StatusForbidden)
	res, body = mgr.do(http.MethodPost, cs.path+"/checklists", apply)
	expectStatus(t, "gestor aplica sem vínculo", res, body, http.StatusCreated)

	// Financeiro lê o projeto, mas não aplica.
	fin := s.newClient()
	fin.login(ten.FinanceEmail, sellerPassword)
	res, body = fin.do(http.MethodGet, cs.path+"/checklists", nil)
	expectStatus(t, "financeiro lê", res, body, http.StatusOK)
	res, body = fin.do(http.MethodPost, cs.path+"/checklists", apply)
	expectStatus(t, "financeiro aplica", res, body, http.StatusForbidden)

	for _, role := range []string{"internal_technician", "installation_coordinator"} {
		g := newTenant(t, "Solar "+role)
		gs := newChecklistSetup(t, s, g)
		// O papel de campo vai para o Seller2, que deixa de ser só vendedor.
		grantSystemRole(t, g, g.Seller2Member.String(), role)
		field := s.newClient()
		field.login(g.Seller2Email, sellerPassword)
		res, body = field.do(http.MethodPost, gs.path+"/checklists", map[string]any{"template_id": gs.template.Id})
		expectStatus(t, role+" sem vínculo", res, body, http.StatusNotFound)
		res, body = field.do(http.MethodGet, "/api/v1/checklist-templates", nil)
		expectStatus(t, role+" lista modelos", res, body, http.StatusForbidden)
		res, body = gs.owner.do(http.MethodPost, gs.path+"/members", map[string]any{"membership_id": g.Seller2Member})
		expectStatus(t, "vincular "+role, res, body, http.StatusOK)
		res, body = field.do(http.MethodPost, gs.path+"/checklists", map[string]any{"template_id": gs.template.Id})
		expectStatus(t, role+" vinculado aplica", res, body, http.StatusCreated)
		var ck apitypes.ProjectChecklist
		mustJSON(t, body, &ck)
		res, body = field.do(http.MethodPut, gs.path+"/checklists/"+ck.Id.String()+"/items/"+ck.Items[0].ItemId.String(),
			map[string]any{"version": ck.Version, "checked": true, "text_value": nil, "document_id": nil})
		expectStatus(t, role+" responde", res, body, http.StatusOK)
	}
}
