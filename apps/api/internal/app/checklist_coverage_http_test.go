package app_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// Equipe de campo e foto do local (ADR 0046): técnico interno e coordenador de instalação concluem sozinhos um
// checklist com foto obrigatória no projeto vinculado, e pelos documentos só alcançam foto do local.
func TestFieldTeamSitePhotos(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	for _, role := range []string{"internal_technician", "installation_coordinator"} {
		ten := newTenant(t, "Solar Foto "+role)
		cs := newChecklistSetup(t, s, ten)
		grantSystemRole(t, ten, ten.FinanceMember.String(), role)
		// O Financeiro perde o papel original: aqui interessa só o que o papel de campo permite.
		ownerTenantExec(t, ten.ID, `DELETE FROM role_assignments WHERE membership_id = '`+ten.FinanceMember.String()+
			`' AND role_id NOT IN (SELECT id FROM roles WHERE key = '`+role+`')`)
		field := s.newClient()
		field.login(ten.FinanceEmail, sellerPassword)
		photo := fotoSintetica("campo " + role)
		intent := func(kind, ct string, size int) (*http.Response, []byte) {
			return field.do(http.MethodPost, cs.path+"/documents/upload-intents", map[string]any{"kind": kind,
				"original_name": "campo.png", "content_type": ct, "size": size})
		}
		// Documentos comerciais já no projeto, enviados pelo vendedor.
		others := map[string]apitypes.Document{}
		for _, kind := range []string{"energy_bill", "contract", "other"} {
			f := docFlow{t: t, s: s, c: cs.seller, opp: apitypes.Opportunity{Id: cs.project.OpportunityId}, kind: kind}
			d := f.sendAndComplete(pdfSintetico(role+kind), "application/pdf")
			f.verify(d, commercial.VerifyDocumentArgs{TenantID: ten.ID, ActorUserID: ten.SellerUser})
			others[kind] = d
		}

		// Sem vínculo com o projeto: nada.
		res, body := field.do(http.MethodGet, cs.path+"/documents", nil)
		expectStatus(t, role+" sem vínculo lista", res, body, http.StatusNotFound)
		res, body = intent("site_photo", "image/png", len(photo))
		expectStatus(t, role+" sem vínculo envia", res, body, http.StatusNotFound)
		res, body = field.do(http.MethodPost, "/api/v1/documents/"+cs.photo.Id.String()+"/download-url", nil)
		expectStatus(t, role+" sem vínculo baixa", res, body, http.StatusNotFound)

		res, body = cs.owner.do(http.MethodPost, cs.path+"/members", map[string]any{"membership_id": ten.FinanceMember})
		expectStatus(t, "vincular "+role, res, body, http.StatusOK)

		// Vinculado: vê só a foto; conta de luz, contrato e outros não aparecem nem baixam.
		var list apitypes.DocumentList
		res, body = field.do(http.MethodGet, cs.path+"/documents", nil)
		expectStatus(t, role+" lista", res, body, http.StatusOK)
		mustJSON(t, body, &list)
		if len(list.Items) != 1 || list.Items[0].Id != cs.photo.Id {
			t.Fatalf("%s deveria ver só a foto do local: %s", role, body)
		}
		for kind, d := range others {
			res, body = field.do(http.MethodPost, "/api/v1/documents/"+d.Id.String()+"/download-url", nil)
			expectStatus(t, role+" baixa "+kind, res, body, http.StatusNotFound)
			res, body = intent(kind, "image/png", len(photo))
			expectStatus(t, role+" envia "+kind, res, body, http.StatusUnprocessableEntity)
		}
		res, body = field.do(http.MethodGet, "/api/v1/opportunities/"+cs.project.OpportunityId.String()+"/documents", nil)
		expectStatus(t, role+" na oportunidade", res, body, http.StatusForbidden)

		// Caminho completo em campo: envia, conclui, a verificação passa, responde e conclui o checklist.
		res, body = intent("site_photo", "image/png", len(photo))
		expectStatus(t, role+" pede envio", res, body, http.StatusCreated)
		var in apitypes.UploadIntent
		mustJSON(t, body, &in)
		res, body = s.newClient().rawPut(in.UploadUrl, "image/png", photo)
		expectStatus(t, role+" envia", res, body, http.StatusNoContent)
		sum := sha256.Sum256(photo)
		res, body = field.do(http.MethodPost, "/api/v1/documents/"+in.Document.Id.String()+"/complete", map[string]any{"sha256": hex.EncodeToString(sum[:])})
		expectStatus(t, role+" conclui envio", res, body, http.StatusOK)
		if err := commercial.VerifyDocument(context.Background(), env.AppPool, s.docs, commercial.VerifyDocumentArgs{TenantID: ten.ID,
			DocumentID: in.Document.Id, ActorUserID: ten.OwnerUser}); err != nil {
			t.Fatalf("verificar: %v", err)
		}
		res, body = field.do(http.MethodPost, "/api/v1/documents/"+in.Document.Id.String()+"/download-url", nil)
		expectStatus(t, role+" baixa a foto", res, body, http.StatusOK)
		var dl apitypes.DownloadUrl
		mustJSON(t, body, &dl)
		res, body = s.newClient().do(http.MethodGet, dl.Url, nil)
		expectStatus(t, role+" abre a foto", res, body, http.StatusOK)

		res, body = field.do(http.MethodPost, cs.path+"/checklists", map[string]any{"template_id": cs.template.Id})
		expectStatus(t, role+" aplica", res, body, http.StatusCreated)
		var ck apitypes.ProjectChecklist
		mustJSON(t, body, &ck)
		for i, a := range []map[string]any{
			{"checked": true, "text_value": nil, "document_id": nil},
			{"checked": nil, "text_value": nil, "document_id": in.Document.Id},
		} {
			a["version"] = ck.Version
			res, body = field.do(http.MethodPut, cs.path+"/checklists/"+ck.Id.String()+"/items/"+ck.Items[i].ItemId.String(), a)
			expectStatus(t, role+" responde", res, body, http.StatusOK)
			mustJSON(t, body, &ck)
		}
		res, body = field.do(http.MethodPost, cs.path+"/checklists/"+ck.Id.String()+"/complete", map[string]any{"version": ck.Version})
		expectStatus(t, role+" conclui o checklist", res, body, http.StatusOK)
	}
}

// Quem acumula vendedor e técnico não perde os documentos das próprias vendas (ADR 0046).
func TestSellerWithFieldRoleKeepsOwnDocuments(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Papel Duplo")
	cs := newChecklistSetup(t, s, ten)
	path := "/api/v1/opportunities/" + cs.project.OpportunityId.String() + "/documents"
	res, body := cs.seller.do(http.MethodGet, path, nil)
	expectStatus(t, "vendedor", res, body, http.StatusOK)
	grantSystemRole(t, ten, ten.SellerMember.String(), "internal_technician")
	res, body = cs.seller.do(http.MethodGet, path, nil)
	expectStatus(t, "vendedor e técnico", res, body, http.StatusOK)
	res, body = cs.seller.do(http.MethodPost, "/api/v1/documents/"+cs.photo.Id.String()+"/download-url", nil)
	expectStatus(t, "vendedor e técnico baixa", res, body, http.StatusOK)

	// Vendedora e técnica no projeto do colega: sem vínculo, nada; com vínculo, só a foto do local, como a equipe de campo.
	bill := docFlow{t: t, s: s, c: cs.seller, opp: apitypes.Opportunity{Id: cs.project.OpportunityId}, kind: "energy_bill"}
	billDoc := bill.sendAndComplete(pdfSintetico("papel duplo"), "application/pdf")
	bill.verify(billDoc, commercial.VerifyDocumentArgs{TenantID: ten.ID, ActorUserID: ten.SellerUser})
	grantSystemRole(t, ten, ten.Seller2Member.String(), "internal_technician")
	colleague := s.newClient()
	colleague.login(ten.Seller2Email, sellerPassword)
	photo := fotoSintetica("papel duplo")
	intent := func(kind string) (*http.Response, []byte) {
		return colleague.do(http.MethodPost, cs.path+"/documents/upload-intents", map[string]any{"kind": kind,
			"original_name": "duplo.png", "content_type": "image/png", "size": len(photo)})
	}
	res, body = colleague.do(http.MethodGet, cs.path+"/documents", nil)
	expectStatus(t, "colega sem vínculo", res, body, http.StatusNotFound)
	res, body = colleague.do(http.MethodPost, "/api/v1/documents/"+cs.photo.Id.String()+"/download-url", nil)
	expectStatus(t, "colega sem vínculo baixa", res, body, http.StatusNotFound)
	res, body = cs.owner.do(http.MethodPost, cs.path+"/members", map[string]any{"membership_id": ten.Seller2Member})
	expectStatus(t, "vincular colega", res, body, http.StatusOK)
	res, body = colleague.do(http.MethodGet, cs.path+"/documents", nil)
	expectStatus(t, "colega vinculada lista", res, body, http.StatusOK)
	var list apitypes.DocumentList
	mustJSON(t, body, &list)
	if len(list.Items) != 1 || list.Items[0].Id != cs.photo.Id {
		t.Fatalf("colega vinculada deveria ver só a foto: %s", body)
	}
	res, body = colleague.do(http.MethodPost, "/api/v1/documents/"+billDoc.Id.String()+"/download-url", nil)
	expectStatus(t, "colega baixa conta de luz", res, body, http.StatusNotFound)
	res, body = colleague.do(http.MethodGet, path, nil)
	expectStatus(t, "colega na oportunidade", res, body, http.StatusNotFound)
	res, body = intent("contract")
	expectStatus(t, "colega envia contrato", res, body, http.StatusUnprocessableEntity)
	res, body = intent("site_photo")
	expectStatus(t, "colega envia foto", res, body, http.StatusCreated)
	var in apitypes.UploadIntent
	mustJSON(t, body, &in)
	res, body = s.newClient().rawPut(in.UploadUrl, "image/png", photo)
	expectStatus(t, "colega manda o arquivo", res, body, http.StatusNoContent)
	sum := sha256.Sum256(photo)
	res, body = colleague.do(http.MethodPost, "/api/v1/documents/"+in.Document.Id.String()+"/complete", map[string]any{"sha256": hex.EncodeToString(sum[:])})
	expectStatus(t, "colega conclui envio", res, body, http.StatusOK)
	res, body = colleague.do(http.MethodPost, "/api/v1/documents/"+cs.photo.Id.String()+"/download-url", nil)
	expectStatus(t, "colega baixa a foto", res, body, http.StatusOK)
	var dl apitypes.DownloadUrl
	mustJSON(t, body, &dl)
	res, body = s.newClient().do(http.MethodGet, dl.Url, nil)
	expectStatus(t, "colega abre a foto", res, body, http.StatusOK)
}
