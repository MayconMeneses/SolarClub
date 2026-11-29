package app_test

import (
	"net/http"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// sellAndAccept cria uma venda aceita pelo vendedor e devolve o projeto.
func sellAndAccept(t *testing.T, s *server, f tenantFixture) (*client, apitypes.Project) {
	t.Helper()
	c, opp := salesFlow(t, s, f)
	_, body := c.do(http.MethodPost, "/api/v1/opportunities/"+opp.Id.String()+"/proposals", map[string]any{"title": "P"})
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	c.do(http.MethodPut, v1, map[string]any{"revision": 1, "valid_until": validUntil(), "notes": nil,
		"lines": []map[string]any{{"description": "Inversor", "quantity": "1", "unit": "un", "unit_price_cents": 980_000}}})
	c.do(http.MethodPost, v1+"/send", nil)
	res, body := c.do(http.MethodPost, v1+"/accept", nil)
	expectStatus(t, "aceite", res, body, http.StatusCreated)
	var prj apitypes.Project
	mustJSON(t, body, &prj)
	return c, prj
}

// Vínculo ao projeto (ADR 0016): engenharia vê só o projeto em que está vinculada, sem valores (H25); só quem
// gerencia vincula; desvincular corta o acesso na hora; o comercial continua fechado para a engenharia.
func TestProjectMembershipGrantsProjectScope(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Vínculo")
	seller, prj := sellAndAccept(t, s, f)
	path := "/api/v1/projects/" + prj.Id.String()
	eng := s.newClient()
	eng.login(f.EngineerEmail, sellerPassword)
	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)

	res, body := eng.do(http.MethodGet, path, nil)
	expectStatus(t, "engenharia antes do vínculo", res, body, http.StatusNotFound)
	res, body = seller.do(http.MethodPost, path+"/members", map[string]any{"membership_id": f.EngineerMember})
	expectStatus(t, "vendedor vinculando", res, body, http.StatusForbidden)
	res, body = owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": f.EngineerMember})
	expectStatus(t, "vincular", res, body, http.StatusOK)
	res, body = owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": f.EngineerMember})
	expectStatus(t, "vincular de novo (idempotente)", res, body, http.StatusOK)
	var members apitypes.ProjectMemberList
	mustJSON(t, body, &members)
	if len(members.Items) != 1 || members.Items[0].MembershipId != f.EngineerMember {
		t.Fatalf("vínculos: %s", body)
	}

	res, body = eng.do(http.MethodGet, path, nil)
	expectStatus(t, "engenharia vinculada", res, body, http.StatusOK)
	var tech apitypes.Project
	mustJSON(t, body, &tech)
	if tech.TotalCents != nil || len(tech.Items) != 1 || tech.Items[0].UnitPriceCents != nil || tech.Items[0].TotalCents != nil ||
		tech.Items[0].Description != "Inversor" {
		t.Fatalf("engenharia deveria ver o projeto sem valores: %s", body)
	}
	var list apitypes.ProjectPage
	res, body = eng.do(http.MethodGet, "/api/v1/projects", nil)
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 1 || list.Items[0].TotalCents != nil {
		t.Fatalf("lista da engenharia: %d %s", res.StatusCode, body)
	}
	for _, p := range []string{"/api/v1/opportunities", "/api/v1/customers", "/api/v1/opportunities/" + prj.OpportunityId.String()} {
		res, body := eng.do(http.MethodGet, p, nil)
		expectStatus(t, "engenharia no comercial "+p, res, body, http.StatusForbidden)
	}
	var full apitypes.Project
	_, body = owner.do(http.MethodGet, path, nil)
	mustJSON(t, body, &full)
	if full.TotalCents == nil || *full.TotalCents != 980_000 {
		t.Fatalf("proprietária deveria ver os valores: %s", body)
	}

	res, body = owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": "01a00000-0000-7000-8000-000000000000"})
	expectStatus(t, "vincular quem não é membro", res, body, http.StatusUnprocessableEntity)
	res, body = owner.do(http.MethodDelete, path+"/members/"+f.EngineerMember.String(), nil)
	expectStatus(t, "desvincular", res, body, http.StatusNoContent)
	res, body = eng.do(http.MethodGet, path, nil)
	expectStatus(t, "engenharia depois de desvincular", res, body, http.StatusNotFound)
	res, body = owner.do(http.MethodDelete, path+"/members/"+f.EngineerMember.String(), nil)
	expectStatus(t, "desvincular de novo", res, body, http.StatusNotFound)
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action IN ('project.member.add', 'project.member.remove') AND outcome = 'success'"); n != 3 {
		t.Fatalf("auditoria dos vínculos: %d", n)
	}
}
