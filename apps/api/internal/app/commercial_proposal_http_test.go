package app_test

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// salesFlow cria cliente e oportunidade do vendedor e devolve o cliente logado e a oportunidade.
func salesFlow(t *testing.T, s *server, f tenantFixture) (*client, apitypes.Opportunity) {
	t.Helper()
	c := s.newClient()
	c.login(f.SellerEmail, sellerPassword)
	res, body := c.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "Cliente Proposta"})
	expectStatus(t, "cliente", res, body, http.StatusCreated)
	var cust apitypes.Customer
	mustJSON(t, body, &cust)
	res, body = c.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": "Usina 8 kWp"})
	expectStatus(t, "oportunidade", res, body, http.StatusCreated)
	var opp apitypes.Opportunity
	mustJSON(t, body, &opp)
	return c, opp
}

func validUntil() string { return time.Now().AddDate(0, 0, 15).Format("2006-01-02") }

// Versões (H11) e cálculo no servidor (H9): rascunho editável, enviada congelada, versão nova copia a anterior.
func TestProposalVersionsAreImmutableAfterSend(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Propostas")
	c, opp := salesFlow(t, s, f)

	res, body := c.do(http.MethodPost, "/api/v1/opportunities/"+opp.Id.String()+"/proposals", map[string]any{"title": "Proposta inicial"})
	expectStatus(t, "criar proposta", res, body, http.StatusCreated)
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	if len(prop.Versions) != 1 || prop.Versions[0].Status != "draft" || len(prop.Code) < 8 || prop.Code[:2] != "P-" {
		t.Fatalf("proposta criada: %+v", prop)
	}
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	lines := []map[string]any{
		{"description": "Módulo 550 W", "quantity": "16", "unit": "un", "unit_price_cents": 89_900},
		{"description": "Instalação", "quantity": "2.5", "unit": "dia", "unit_price_cents": 199}, // 497,5 → 498
	}
	draft := map[string]any{"revision": 1, "valid_until": validUntil(), "notes": "Sintético", "lines": lines,
		"subtotal_cents": 1}
	res, body = c.do(http.MethodPut, v1, draft)
	expectStatus(t, "total enviado pelo cliente é campo desconhecido", res, body, http.StatusBadRequest)
	delete(draft, "subtotal_cents")
	res, body = c.do(http.MethodPut, v1, draft)
	expectStatus(t, "salvar rascunho", res, body, http.StatusOK)
	var ver apitypes.ProposalVersion
	mustJSON(t, body, &ver)
	if ver.TotalCents != 16*89_900+498 || ver.Revision != 2 || len(ver.Lines) != 2 || ver.Lines[1].Quantity != "2.500" {
		t.Fatalf("rascunho salvo: %+v", ver)
	}
	res, body = c.do(http.MethodPut, v1, draft) // revision 1 de novo
	expectStatus(t, "revisão antiga", res, body, http.StatusConflict)

	res, body = c.do(http.MethodPost, v1+"/send", nil)
	expectStatus(t, "enviar", res, body, http.StatusOK)
	mustJSON(t, body, &ver)
	if ver.Status != "sent" || ver.SentAt == nil {
		t.Fatalf("versão enviada: %+v", ver)
	}
	draft["revision"] = 2
	res, body = c.do(http.MethodPut, v1, draft)
	expectStatus(t, "editar enviada", res, body, http.StatusConflict)
	if problemType(t, body) != "/problems/version_locked" {
		t.Fatalf("esperava version_locked: %s", body)
	}

	res, body = c.do(http.MethodPost, "/api/v1/proposals/"+prop.Id.String()+"/versions", nil)
	expectStatus(t, "versão 2", res, body, http.StatusCreated)
	mustJSON(t, body, &ver)
	if ver.Number != 2 || ver.Status != "draft" || ver.TotalCents != 16*89_900+498 || len(ver.Lines) != 2 {
		t.Fatalf("versão 2 copiada: %+v", ver)
	}
	res, body = c.do(http.MethodPost, "/api/v1/proposals/"+prop.Id.String()+"/versions", nil)
	expectStatus(t, "segundo rascunho", res, body, http.StatusConflict)

	// Rascunho sem itens ou sem validade não é enviado.
	v2 := "/api/v1/proposals/" + prop.Id.String() + "/versions/2"
	res, body = c.do(http.MethodPut, v2, map[string]any{"revision": ver.Revision, "valid_until": nil, "notes": nil, "lines": []any{}})
	expectStatus(t, "esvaziar rascunho", res, body, http.StatusOK)
	res, body = c.do(http.MethodPost, v2+"/send", nil)
	expectStatus(t, "enviar vazio", res, body, http.StatusUnprocessableEntity)

	// A versão 1 enviada continua igual.
	res, body = c.do(http.MethodGet, v1, nil)
	mustJSON(t, body, &ver)
	if res.StatusCode != http.StatusOK || ver.Status != "sent" || ver.TotalCents != 16*89_900+498 {
		t.Fatalf("versão 1 mudou: %d %+v", res.StatusCode, ver)
	}

	// Colega não vê a proposta.
	other := s.newClient()
	other.login(f.Seller2Email, sellerPassword)
	for _, path := range []string{"/api/v1/proposals/" + prop.Id.String(), v1, "/api/v1/opportunities/" + opp.Id.String() + "/proposals"} {
		res, body := other.do(http.MethodGet, path, nil)
		expectStatus(t, "colega em "+path, res, body, http.StatusNotFound)
	}
	res, body = other.do(http.MethodPost, v1+"/accept", nil)
	expectStatus(t, "colega aceitando", res, body, http.StatusNotFound)
}

// Gate do Release 1 (parcial, sem documentos): a venda aceita vira projeto com a versão, os itens e os valores
// da proposta; dois aceites simultâneos criam um projeto só.
func TestAcceptanceCreatesProjectOnce(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Aceite")
	c, opp := salesFlow(t, s, f)
	_, body := c.do(http.MethodPost, "/api/v1/opportunities/"+opp.Id.String()+"/proposals", map[string]any{"title": "Proposta"})
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	res, body := c.do(http.MethodPost, v1+"/accept", nil)
	expectStatus(t, "aceitar rascunho", res, body, http.StatusConflict)
	res, body = c.do(http.MethodPut, v1, map[string]any{"revision": 1, "valid_until": validUntil(), "notes": nil,
		"lines": []map[string]any{{"description": "Kit 8 kWp", "quantity": "1", "unit": "kit", "unit_price_cents": 3_200_000},
			{"description": "Projeto elétrico", "quantity": "1", "unit": "un", "unit_price_cents": 150_000}}})
	expectStatus(t, "rascunho", res, body, http.StatusOK)
	res, body = c.do(http.MethodPost, v1+"/send", nil)
	expectStatus(t, "enviar", res, body, http.StatusOK)
	var sent apitypes.ProposalVersion
	mustJSON(t, body, &sent)

	type result struct {
		status  int
		project apitypes.Project
	}
	results := make([]result, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, body := c.do(http.MethodPost, v1+"/accept", nil)
			results[i].status = res.StatusCode
			if res.StatusCode < 300 {
				mustJSON(t, body, &results[i].project)
			}
		}()
	}
	wg.Wait()
	created := 0
	for _, r := range results {
		switch r.status {
		case http.StatusCreated:
			created++
		case http.StatusOK:
		default:
			t.Fatalf("aceite simultâneo: status %d", r.status)
		}
	}
	if created != 1 || results[0].project.Id != results[1].project.Id {
		t.Fatalf("esperava um projeto só: %+v", results)
	}
	prj := results[0].project
	if prj.TotalCents == nil || *prj.TotalCents != sent.TotalCents || prj.ProposalVersionNumber != 1 || prj.ProposalCode != prop.Code || len(prj.Items) != len(sent.Lines) {
		t.Fatalf("projeto não copia a versão: %+v / %+v", prj, sent)
	}
	for i, it := range prj.Items {
		l := sent.Lines[i]
		if it.Description != l.Description || it.Quantity != l.Quantity || it.UnitPriceCents == nil || *it.UnitPriceCents != l.UnitPriceCents ||
			it.TotalCents == nil || *it.TotalCents != l.TotalCents {
			t.Fatalf("item %d diferente: %+v / %+v", i, it, l)
		}
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM projects"); n != 1 {
		t.Fatalf("projetos no banco: %d", n)
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM outbox_events WHERE event_type = 'project.created'"); n != 1 {
		t.Fatalf("outbox project.created: %d", n)
	}

	var got apitypes.Opportunity
	_, body = c.do(http.MethodGet, "/api/v1/opportunities/"+opp.Id.String(), nil)
	mustJSON(t, body, &got)
	if got.Stage != "won" || got.ClosedAt == nil {
		t.Fatalf("oportunidade depois do aceite: %+v", got)
	}
	res, body = c.do(http.MethodPost, "/api/v1/proposals/"+prop.Id.String()+"/versions", nil)
	expectStatus(t, "versão nova depois do aceite", res, body, http.StatusConflict)
	res, body = c.do(http.MethodPost, "/api/v1/opportunities/"+opp.Id.String()+"/proposals", map[string]any{"title": "x"})
	expectStatus(t, "proposta nova em oportunidade ganha", res, body, http.StatusConflict)

	// Vendedor vê o próprio projeto; colega e engenharia (escopo de projeto, sem vínculo) não.
	res, body = c.do(http.MethodGet, "/api/v1/projects/"+prj.Id.String(), nil)
	expectStatus(t, "vendedor lê projeto", res, body, http.StatusOK)
	other := s.newClient()
	other.login(f.Seller2Email, sellerPassword)
	res, body = other.do(http.MethodGet, "/api/v1/projects/"+prj.Id.String(), nil)
	expectStatus(t, "colega lê projeto", res, body, http.StatusNotFound)
	eng := s.newClient()
	eng.login(f.EngineerEmail, sellerPassword)
	res, body = eng.do(http.MethodGet, "/api/v1/projects", nil)
	// ADR 0016: engenharia (escopo de projeto) lista só os projetos em que está vinculada; sem vínculo, nenhum.
	expectStatus(t, "engenharia lista projetos", res, body, http.StatusOK)
	var engPage apitypes.ProjectPage
	mustJSON(t, body, &engPage)
	if len(engPage.Items) != 0 {
		t.Fatalf("engenharia sem vínculo viu projetos: %s", body)
	}
	res, body = eng.do(http.MethodGet, "/api/v1/projects/"+prj.Id.String(), nil)
	expectStatus(t, "engenharia sem vínculo abre projeto", res, body, http.StatusNotFound)
	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	var page apitypes.ProjectPage
	res, body = owner.do(http.MethodGet, "/api/v1/projects", nil)
	mustJSON(t, body, &page)
	if res.StatusCode != http.StatusOK || len(page.Items) != 1 {
		t.Fatalf("projetos do proprietário: %d %s", res.StatusCode, body)
	}
}
