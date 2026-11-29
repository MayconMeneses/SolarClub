package app_test

import (
	"net/http"
	"strings"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// expectStatus falha com o corpo da resposta quando o status não é o esperado.
func expectStatus(t *testing.T, what string, res *http.Response, body []byte, want int) {
	t.Helper()
	if res.StatusCode != want {
		t.Fatalf("%s: esperava %d, veio %d %s", what, want, res.StatusCode, body)
	}
}

// Cadastro progressivo, posse do vendedor (H6/H7) e 404 para registros de colega.
func TestCRMSellerOwnershipAndScope(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar CRM")
	seller := s.newClient()
	seller.login(f.SellerEmail, sellerPassword)

	res, body := seller.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "  Cliente Sintético  "})
	expectStatus(t, "criar cliente", res, body, http.StatusCreated)
	var cust apitypes.Customer
	mustJSON(t, body, &cust)
	if cust.DisplayName != "Cliente Sintético" || cust.OwnerMembershipId == nil || *cust.OwnerMembershipId != f.SellerMember {
		t.Fatalf("cliente do vendedor: %+v", cust)
	}
	res, body = seller.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "X",
		"owner_membership_id": f.OwnerMember})
	expectStatus(t, "vendedor escolhendo outro responsável", res, body, http.StatusUnprocessableEntity)
	res, body = seller.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "alien", "display_name": "X"})
	expectStatus(t, "tipo inválido", res, body, http.StatusUnprocessableEntity)

	cpath := "/api/v1/customers/" + cust.Id.String()
	res, body = seller.do(http.MethodPost, cpath+"/contacts", map[string]any{"name": "Contato Sintético", "email": "contato@exemplo.test"})
	expectStatus(t, "criar contato", res, body, http.StatusCreated)
	res, body = seller.do(http.MethodPost, cpath+"/contacts", map[string]any{"name": "Sem arroba", "email": "invalido"})
	expectStatus(t, "e-mail inválido", res, body, http.StatusUnprocessableEntity)

	res, body = seller.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id,
		"title": "Usina telhado 8 kWp", "estimated_value_cents": 3_500_000, "next_action": "Ligar", "next_action_due": "2026-12-01"})
	expectStatus(t, "criar oportunidade", res, body, http.StatusCreated)
	var opp apitypes.Opportunity
	mustJSON(t, body, &opp)
	if opp.Stage != "lead" || opp.OwnerMembershipId != f.SellerMember || opp.CustomerName != "Cliente Sintético" {
		t.Fatalf("oportunidade criada: %+v", opp)
	}
	opath := "/api/v1/opportunities/" + opp.Id.String()
	res, body = seller.do(http.MethodPost, opath+"/activities", map[string]any{"kind": "call", "body": "Primeiro contato"})
	expectStatus(t, "registrar atividade", res, body, http.StatusCreated)

	// Colega vendedora: nada do outro aparece, e tudo responde 404 (não revela existência).
	other := s.newClient()
	other.login(f.Seller2Email, sellerPassword)
	for _, path := range []string{cpath, cpath + "/contacts", opath, opath + "/activities"} {
		res, body := other.do(http.MethodGet, path, nil)
		expectStatus(t, "colega lendo "+path, res, body, http.StatusNotFound)
	}
	res, body = other.do(http.MethodPatch, opath, map[string]any{"version": 1, "title": "x", "stage": "qualified",
		"owner_membership_id": f.Seller2Member, "estimated_value_cents": nil, "next_action": nil, "next_action_due": nil, "lost_reason": nil})
	expectStatus(t, "colega alterando", res, body, http.StatusNotFound)
	res, body = other.do(http.MethodPost, opath+"/activities", map[string]any{"kind": "note", "body": "x"})
	expectStatus(t, "colega registrando atividade", res, body, http.StatusNotFound)
	res, body = other.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": "x"})
	expectStatus(t, "colega usando cliente alheio", res, body, http.StatusUnprocessableEntity)
	var opage apitypes.OpportunityPage
	res, body = other.do(http.MethodGet, "/api/v1/opportunities", nil)
	mustJSON(t, body, &opage)
	if res.StatusCode != http.StatusOK || len(opage.Items) != 0 {
		t.Fatalf("lista da colega: %d, %d itens", res.StatusCode, len(opage.Items))
	}
	var cpage apitypes.CustomerPage
	res, body = other.do(http.MethodGet, "/api/v1/customers", nil)
	mustJSON(t, body, &cpage)
	if res.StatusCode != http.StatusOK || len(cpage.Items) != 0 {
		t.Fatalf("clientes da colega: %d, %d itens", res.StatusCode, len(cpage.Items))
	}

	// Proprietário vê a empresa inteira; engenharia não tem acesso comercial.
	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	res, body = owner.do(http.MethodGet, "/api/v1/opportunities?stage=lead", nil)
	mustJSON(t, body, &opage)
	if res.StatusCode != http.StatusOK || len(opage.Items) != 1 || opage.Items[0].Id != opp.Id {
		t.Fatalf("lista do proprietário: %d %s", res.StatusCode, body)
	}
	eng := s.newClient()
	eng.login(f.EngineerEmail, sellerPassword)
	for _, path := range []string{"/api/v1/opportunities", "/api/v1/customers", opath} {
		res, body := eng.do(http.MethodGet, path, nil)
		expectStatus(t, "engenharia em "+path, res, body, http.StatusForbidden)
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE outcome = 'denied' AND action LIKE 'opportunity.%'"); n < 2 {
		t.Fatalf("negações da engenharia auditadas: %d", n)
	}
}

// Etapas (H4), concorrência otimista (H13) e PATCH de estado completo.
func TestOpportunityStagesAndVersion(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Etapas")
	c := s.newClient()
	c.login(f.SellerEmail, sellerPassword)
	_, body := c.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "company", "display_name": "Empresa Sintética"})
	var cust apitypes.Customer
	mustJSON(t, body, &cust)
	_, body = c.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": "Galpão"})
	var opp apitypes.Opportunity
	mustJSON(t, body, &opp)
	path := "/api/v1/opportunities/" + opp.Id.String()
	update := func(version int, stage string, reason any) (*http.Response, []byte) {
		return c.do(http.MethodPatch, path, map[string]any{"version": version, "title": "Galpão", "stage": stage,
			"owner_membership_id": f.SellerMember, "estimated_value_cents": nil, "next_action": "Visitar",
			"next_action_due": "2026-12-10", "lost_reason": reason})
	}

	res, body := update(1, "qualified", nil)
	expectStatus(t, "qualificar", res, body, http.StatusOK)
	mustJSON(t, body, &opp)
	if opp.Version != 2 || opp.Stage != "qualified" || opp.NextAction == nil || *opp.NextAction != "Visitar" {
		t.Fatalf("depois de qualificar: %+v", opp)
	}
	res, body = update(1, "proposal", nil)
	expectStatus(t, "versão antiga", res, body, http.StatusConflict)
	if problemType(t, body) != "/problems/version_conflict" {
		t.Fatalf("esperava version_conflict: %s", body)
	}
	res, body = update(2, "won", nil)
	expectStatus(t, "ganhar sem aceite", res, body, http.StatusUnprocessableEntity)
	res, body = update(2, "lost", nil)
	expectStatus(t, "perder sem motivo", res, body, http.StatusUnprocessableEntity)
	res, body = c.do(http.MethodPatch, path, map[string]any{"version": 2, "title": "Galpão", "stage": "lost"})
	expectStatus(t, "PATCH sem todos os campos", res, body, http.StatusBadRequest)
	res, body = update(2, "lost", "Preço")
	expectStatus(t, "perder com motivo", res, body, http.StatusOK)
	mustJSON(t, body, &opp)
	if opp.ClosedAt == nil || opp.LostReason == nil {
		t.Fatalf("perdida sem data ou motivo: %+v", opp)
	}
	res, body = update(3, "lead", nil)
	expectStatus(t, "reabrir fechada", res, body, http.StatusConflict)
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action = 'opportunity.record.update' AND outcome = 'success'"); n != 2 {
		t.Fatalf("alterações auditadas: %d", n)
	}
}

// Escolha de responsável (H7): lista só para escopo de empresa, sem e-mail; transferir muda quem vê.
func TestAssignableOwnersAndTransfer(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Responsável")
	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	res, body := owner.do(http.MethodGet, "/api/v1/commercial/owners", nil)
	expectStatus(t, "lista de responsáveis", res, body, http.StatusOK)
	var list apitypes.OwnerList
	mustJSON(t, body, &list)
	if len(list.Items) != 6 || strings.Contains(string(body), "@") {
		t.Fatalf("lista: %d itens; sem e-mail? %s", len(list.Items), body)
	}
	seller := s.newClient()
	seller.login(f.SellerEmail, sellerPassword)
	res, body = seller.do(http.MethodGet, "/api/v1/commercial/owners", nil)
	expectStatus(t, "vendedor pedindo a lista", res, body, http.StatusForbidden)

	_, body = owner.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "Cliente Transferido",
		"owner_membership_id": f.SellerMember})
	var cust apitypes.Customer
	mustJSON(t, body, &cust)
	res, body = owner.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": "Transferir",
		"owner_membership_id": f.SellerMember})
	expectStatus(t, "oportunidade para o vendedor", res, body, http.StatusCreated)
	var opp apitypes.Opportunity
	mustJSON(t, body, &opp)
	path := "/api/v1/opportunities/" + opp.Id.String()
	res, body = seller.do(http.MethodGet, path, nil)
	expectStatus(t, "vendedor vê a dele", res, body, http.StatusOK)
	res, body = owner.do(http.MethodPatch, path, map[string]any{"version": opp.Version, "title": opp.Title, "stage": "lead",
		"owner_membership_id": f.Seller2Member, "estimated_value_cents": nil, "next_action": nil, "next_action_due": nil, "lost_reason": nil})
	expectStatus(t, "transferir", res, body, http.StatusOK)
	res, body = seller.do(http.MethodGet, path, nil)
	expectStatus(t, "antigo responsável", res, body, http.StatusNotFound)
	other := s.newClient()
	other.login(f.Seller2Email, sellerPassword)
	res, body = other.do(http.MethodGet, path, nil)
	expectStatus(t, "novo responsável", res, body, http.StatusOK)
}
