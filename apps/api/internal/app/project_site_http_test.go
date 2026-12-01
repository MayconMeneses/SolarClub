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

// Engenharia vinculada e documentos (ADR 0019 H33): vê e baixa só foto do local e conta de luz; contrato (com
// valores) fica fora, na lista e no download. Sem vínculo, nada.
func TestEngineeringSeesOnlyTechnicalDocuments(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Docs Técnicos")
	c, opp := salesFlow(t, s, ten)
	docs := map[string]apitypes.Document{}
	for _, kind := range []string{"energy_bill", "site_photo", "contract"} {
		f := docFlow{t: t, s: s, c: c, opp: opp, kind: kind}
		d := f.sendAndComplete(pdfSintetico("documento sintetico "+kind), "application/pdf")
		f.verify(d, commercial.VerifyDocumentArgs{TenantID: ten.ID, ActorUserID: ten.SellerUser})
		docs[kind] = d
	}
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
	eng := s.newClient()
	eng.login(ten.EngineerEmail, sellerPassword)

	res, body = eng.do(http.MethodGet, path+"/documents", nil)
	expectStatus(t, "engenharia sem vínculo", res, body, http.StatusNotFound)
	res, body = eng.do(http.MethodPost, "/api/v1/documents/"+docs["site_photo"].Id.String()+"/download-url", nil)
	expectStatus(t, "download sem vínculo", res, body, http.StatusNotFound)
	owner := s.newClient()
	owner.login(ten.OwnerEmail, ownerPassword)
	res, body = owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": ten.EngineerMember})
	expectStatus(t, "vincular", res, body, http.StatusOK)

	var list apitypes.DocumentList
	res, body = eng.do(http.MethodGet, path+"/documents", nil)
	expectStatus(t, "engenharia vinculada", res, body, http.StatusOK)
	mustJSON(t, body, &list)
	if len(list.Items) != 2 {
		t.Fatalf("engenharia deveria ver só conta de luz e foto: %s", body)
	}
	for _, d := range list.Items {
		if d.Kind == "contract" {
			t.Fatalf("contrato apareceu para a engenharia: %s", body)
		}
	}
	res, body = eng.do(http.MethodPost, "/api/v1/documents/"+docs["contract"].Id.String()+"/download-url", nil)
	expectStatus(t, "download de contrato pela engenharia", res, body, http.StatusNotFound)
	res, body = eng.do(http.MethodPost, "/api/v1/documents/"+docs["site_photo"].Id.String()+"/download-url", nil)
	expectStatus(t, "download de foto pela engenharia", res, body, http.StatusOK)
	var dl apitypes.DownloadUrl
	mustJSON(t, body, &dl)
	res, body = s.newClient().do(http.MethodGet, dl.Url, nil)
	expectStatus(t, "baixar foto", res, body, http.StatusOK)
	// A engenharia continua fora da oportunidade (comercial).
	res, body = eng.do(http.MethodGet, "/api/v1/opportunities/"+opp.Id.String()+"/documents", nil)
	expectStatus(t, "engenharia na oportunidade", res, body, http.StatusForbidden)
	res, body = c.do(http.MethodGet, path+"/documents", nil)
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 3 {
		t.Fatalf("vendedor deveria ver os 3: %d %s", res.StatusCode, body)
	}
	// Desvincular corta o download na hora, inclusive de link já emitido.
	res, body = owner.do(http.MethodDelete, path+"/members/"+ten.EngineerMember.String(), nil)
	expectStatus(t, "desvincular", res, body, http.StatusNoContent)
	res, body = s.newClient().do(http.MethodGet, dl.Url, nil)
	expectStatus(t, "link emitido antes de desvincular", res, body, http.StatusForbidden)
}

// Site/UC e vistoria (ADR 0019): cadastro progressivo (null = não informado), versão, um site por projeto do mesmo
// cliente, vistoria realizada com dados mínimos, definitiva, e o banco como última barreira.
func TestProjectSiteAndSurvey(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Vistoria")
	seller, prj := sellAndAccept(t, s, ten)
	path := "/api/v1/projects/" + prj.Id.String()
	owner := s.newClient()
	owner.login(ten.OwnerEmail, ownerPassword)
	eng := s.newClient()
	eng.login(ten.EngineerEmail, sellerPassword)
	res, body := owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": ten.EngineerMember})
	expectStatus(t, "vincular", res, body, http.StatusOK)

	var st apitypes.ProjectSiteState
	res, body = eng.do(http.MethodGet, path+"/site", nil)
	expectStatus(t, "site vazio", res, body, http.StatusOK)
	mustJSON(t, body, &st)
	if st.Site != nil {
		t.Fatalf("site deveria começar vazio: %s", body)
	}
	site := func(c *client, version any, kwh any, uc any) (*http.Response, []byte) {
		return c.do(http.MethodPut, path+"/site", map[string]any{"version": version, "label": "Casa do cliente", "address": nil,
			"utility_name": nil, "uc_number": uc, "tariff_class": nil, "connection_type": nil, "avg_monthly_kwh": kwh})
	}
	res, body = site(seller, nil, nil, nil)
	expectStatus(t, "vendedor cadastrando site", res, body, http.StatusForbidden)
	res, body = site(eng, nil, 0, nil)
	if res.StatusCode != http.StatusUnprocessableEntity && res.StatusCode != http.StatusBadRequest {
		t.Fatalf("consumo zero deveria ser recusado: %d %s", res.StatusCode, body)
	}
	res, body = site(eng, nil, nil, nil)
	expectStatus(t, "cadastrar site só com o nome", res, body, http.StatusOK)
	var s1 apitypes.ProjectSite
	mustJSON(t, body, &s1)
	if s1.AvgMonthlyKwh != nil || s1.UcNumber != nil || s1.Version != 1 {
		t.Fatalf("não informado deveria ficar null: %s", body)
	}
	res, body = site(eng, nil, nil, nil)
	expectStatus(t, "cadastrar de novo", res, body, http.StatusConflict)
	res, body = site(eng, 1, 450, "UC 0012345")
	expectStatus(t, "completar dados técnicos", res, body, http.StatusOK)
	res, body = site(eng, 1, 450, "UC 0012345")
	expectStatus(t, "versão velha", res, body, http.StatusConflict)
	res, body = seller.do(http.MethodGet, path+"/site", nil)
	mustJSON(t, body, &st)
	if res.StatusCode != http.StatusOK || st.Site == nil || st.Site.UcNumber == nil || *st.Site.UcNumber != "UC 0012345" ||
		st.Site.AvgMonthlyKwh == nil || *st.Site.AvgMonthlyKwh != 450 {
		t.Fatalf("vendedor lendo o site: %d %s", res.StatusCode, body)
	}

	// Vistoria
	res, body = eng.do(http.MethodPost, path+"/surveys", map[string]any{"scheduled_for": "2026-12-10", "assignee_membership_id": ten.OwnerMember})
	expectStatus(t, "engenharia atribuindo a outra pessoa", res, body, http.StatusUnprocessableEntity)
	res, body = eng.do(http.MethodPost, path+"/surveys", map[string]any{"scheduled_for": "2026-12-10"})
	expectStatus(t, "agendar", res, body, http.StatusCreated)
	var v1 apitypes.SiteSurvey
	mustJSON(t, body, &v1)
	if v1.AssigneeMembershipId != ten.EngineerMember || v1.Status != "scheduled" {
		t.Fatalf("vistoria agendada: %s", body)
	}
	upd := func(v apitypes.SiteSurvey, version int, status string, performed, roof, findings, reason any) (*http.Response, []byte) {
		return eng.do(http.MethodPatch, path+"/surveys/"+v.Id.String(), map[string]any{"version": version, "status": status,
			"scheduled_for": "2026-12-10", "assignee_membership_id": ten.EngineerMember, "performed_on": performed,
			"roof_type": roof, "usable_area_m2": 42.5, "shading_notes": nil, "findings": findings, "cancel_reason": reason})
	}
	for name, try := range map[string][]any{
		"realizada sem data":      {"done", nil, "ceramic_tile", "Telhado em bom estado", nil},
		"realizada sem telhado":   {"done", "2020-01-02", nil, "Telhado em bom estado", nil},
		"realizada sem resultado": {"done", "2020-01-02", "ceramic_tile", nil, nil},
		"realizada no futuro":     {"done", "2099-01-02", "ceramic_tile", "Telhado em bom estado", nil},
		"cancelada sem motivo":    {"cancelled", nil, nil, nil, nil},
	} {
		res, body := upd(v1, 1, try[0].(string), try[1], try[2], try[3], try[4])
		expectStatus(t, name, res, body, http.StatusUnprocessableEntity)
	}
	res, body = upd(v1, 1, "done", "2020-01-02", "ceramic_tile", "Telhado em bom estado, sem sombra à tarde", nil)
	expectStatus(t, "registrar vistoria", res, body, http.StatusOK)
	var done apitypes.SiteSurvey
	mustJSON(t, body, &done)
	if done.ClosedAt == nil || done.UsableAreaM2 == nil || *done.UsableAreaM2 != 42.5 || done.Version != 2 {
		t.Fatalf("vistoria realizada: %s", body)
	}
	res, body = upd(done, 2, "cancelled", nil, nil, nil, "Engano")
	expectStatus(t, "mexer em vistoria realizada", res, body, http.StatusConflict)
	if problemType(t, body) != "/problems/survey_closed" {
		t.Fatalf("esperava survey_closed: %s", body)
	}
	var list apitypes.SiteSurveyList
	res, body = seller.do(http.MethodGet, path+"/surveys", nil)
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 1 {
		t.Fatalf("vendedor lendo vistorias: %d %s", res.StatusCode, body)
	}
	res, body = seller.do(http.MethodPost, path+"/surveys", map[string]any{"scheduled_for": "2026-12-10"})
	expectStatus(t, "vendedor agendando", res, body, http.StatusForbidden)

	// Banco como última barreira, direto como app_runtime.
	requireAppSQLState(t, ten, "vistoria realizada sem resultado", "23514", `INSERT INTO site_surveys (id, tenant_id, project_id,
		status, scheduled_for, assignee_membership_id, created_by_membership_id, performed_on, roof_type, closed_at)
		VALUES (gen_random_uuid(), app_current_tenant(), $1, 'done', '2020-01-01', $2, $2, '2020-01-01', 'other', now())`,
		prj.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "alterar vistoria realizada", "23514",
		"UPDATE site_surveys SET findings = 'outro' WHERE id = $1 AND $2::uuid IS NOT NULL", done.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "apagar vistoria", "42501",
		"DELETE FROM site_surveys WHERE id = $1 AND $2::uuid IS NOT NULL", done.Id, ten.OwnerMember)
	// Site de outro cliente não pode ser ligado ao projeto.
	res, body = owner.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "Outro cliente"})
	expectStatus(t, "outro cliente", res, body, http.StatusCreated)
	var other apitypes.Customer
	mustJSON(t, body, &other)
	requireAppSQLState(t, ten, "site de outro cliente no projeto", "23514", `WITH s AS (INSERT INTO customer_sites (id, tenant_id,
		customer_id, label, created_by_membership_id) VALUES (gen_random_uuid(), app_current_tenant(), $2, 'Outro', $3) RETURNING id)
		UPDATE project_sites SET site_id = (SELECT id FROM s) WHERE project_id = $1`, prj.Id, other.Id, ten.OwnerMember)
}

// pngSintetico: assinatura PNG válida seguida de bytes sintéticos (a varredura de desenvolvimento confere a assinatura).
func pngSintetico(extra string) []byte {
	return append([]byte("\x89PNG\r\n\x1a\n"), []byte("imagem sintetica "+extra)...)
}

// Fotos da vistoria (ADR 0020): a engenharia vinculada envia pelo projeto só foto do local, em imagem; o documento
// vai para a oportunidade de origem, passa pela mesma verificação e aparece no projeto. Sem vínculo, nada; e o
// alcance de envio da engenharia não toca outros tipos.
func TestEngineeringUploadsSurveyPhoto(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Fotos Vistoria")
	seller, prj := sellAndAccept(t, s, ten)
	path := "/api/v1/projects/" + prj.Id.String()
	eng := s.newClient()
	eng.login(ten.EngineerEmail, sellerPassword)
	photo := pngSintetico("telhado")
	intent := func(c *client, kind, ct string, size int) (*http.Response, []byte) {
		return c.do(http.MethodPost, path+"/documents/upload-intents", map[string]any{"kind": kind, "original_name": "telhado.png",
			"content_type": ct, "size": size})
	}
	res, body := intent(eng, "site_photo", "image/png", len(photo))
	expectStatus(t, "engenharia sem vínculo", res, body, http.StatusNotFound)
	owner := s.newClient()
	owner.login(ten.OwnerEmail, ownerPassword)
	res, body = owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": ten.EngineerMember})
	expectStatus(t, "vincular", res, body, http.StatusOK)

	res, body = intent(eng, "contract", "image/png", len(photo))
	expectStatus(t, "engenharia enviando contrato", res, body, http.StatusUnprocessableEntity)
	res, body = intent(eng, "site_photo", "application/pdf", len(photo))
	expectStatus(t, "engenharia enviando PDF", res, body, http.StatusUnprocessableEntity)
	res, body = intent(eng, "site_photo", "image/png", len(photo))
	expectStatus(t, "engenharia pede envio de foto", res, body, http.StatusCreated)
	var in apitypes.UploadIntent
	mustJSON(t, body, &in)
	res, body = s.newClient().rawPut(in.UploadUrl, "image/png", photo)
	expectStatus(t, "envio da foto", res, body, http.StatusNoContent)
	sum := sha256.Sum256(photo)
	res, body = eng.do(http.MethodPost, "/api/v1/documents/"+in.Document.Id.String()+"/complete", map[string]any{"sha256": hex.EncodeToString(sum[:])})
	expectStatus(t, "engenharia conclui", res, body, http.StatusOK)
	if err := commercial.VerifyDocument(context.Background(), env.AppPool, s.docs, commercial.VerifyDocumentArgs{TenantID: ten.ID,
		DocumentID: in.Document.Id, ActorUserID: ten.OwnerUser}); err != nil {
		t.Fatalf("verificar: %v", err)
	}
	var list apitypes.DocumentList
	res, body = seller.do(http.MethodGet, path+"/documents", nil)
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 1 || list.Items[0].Kind != "site_photo" || list.Items[0].Status != "verified" ||
		list.Items[0].OpportunityId != prj.OpportunityId {
		t.Fatalf("foto da vistoria no projeto (vista pelo vendedor): %d %s", res.StatusCode, body)
	}

	// O vendedor envia um contrato pelo projeto; a engenharia não consegue concluir o envio dele (fora do alcance).
	contract := pdfSintetico("contrato sintetico")
	res, body = intent(seller, "contract", "application/pdf", len(contract))
	expectStatus(t, "vendedor envia contrato pelo projeto", res, body, http.StatusCreated)
	var cin apitypes.UploadIntent
	mustJSON(t, body, &cin)
	res, body = s.newClient().rawPut(cin.UploadUrl, "application/pdf", contract)
	expectStatus(t, "envio do contrato", res, body, http.StatusNoContent)
	csum := sha256.Sum256(contract)
	res, body = eng.do(http.MethodPost, "/api/v1/documents/"+cin.Document.Id.String()+"/complete", map[string]any{"sha256": hex.EncodeToString(csum[:])})
	expectStatus(t, "engenharia concluindo contrato", res, body, http.StatusNotFound)
	// Conta de luz enviada pelo vendedor: a engenharia vê, mas não conclui envio desse tipo.
	bill := pdfSintetico("conta de luz sintetica")
	res, body = intent(seller, "energy_bill", "application/pdf", len(bill))
	expectStatus(t, "vendedor envia conta de luz", res, body, http.StatusCreated)
	var bin apitypes.UploadIntent
	mustJSON(t, body, &bin)
	res, body = s.newClient().rawPut(bin.UploadUrl, "application/pdf", bill)
	expectStatus(t, "envio da conta", res, body, http.StatusNoContent)
	bsum := sha256.Sum256(bill)
	res, body = eng.do(http.MethodPost, "/api/v1/documents/"+bin.Document.Id.String()+"/complete", map[string]any{"sha256": hex.EncodeToString(bsum[:])})
	expectStatus(t, "engenharia concluindo conta de luz", res, body, http.StatusNotFound)

	// Link de envio emitido e vínculo retirado antes do envio: o link deixa de valer.
	res, body = intent(eng, "site_photo", "image/png", len(photo))
	expectStatus(t, "segunda foto", res, body, http.StatusCreated)
	var in2 apitypes.UploadIntent
	mustJSON(t, body, &in2)
	res, body = owner.do(http.MethodDelete, path+"/members/"+ten.EngineerMember.String(), nil)
	expectStatus(t, "desvincular", res, body, http.StatusNoContent)
	res, body = s.newClient().rawPut(in2.UploadUrl, "image/png", photo)
	expectStatus(t, "envio depois de desvincular", res, body, http.StatusForbidden)
}
