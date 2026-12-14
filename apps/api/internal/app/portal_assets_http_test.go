package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/httpapi/apitypes"
)

// Equipamento no chamado do portal (ADR 0035): o cliente só vê e só aponta o que está instalado nos projetos dele.
func TestPortalTicketAsset(t *testing.T) {
	pc := newPortalCase(t, "Solar Equipamento Portal")
	add := func(prj uuid.UUID, kind, serial string) apitypes.Asset {
		t.Helper()
		res, body := pc.owner.do(http.MethodPost, "/api/v1/projects/"+prj.String()+"/assets", map[string]any{"kind": kind,
			"manufacturer": "Fabricante A", "model": "M-SECRETO", "serial": serial, "installation_id": nil})
		expectStatus(t, "registrar "+serial, res, body, http.StatusCreated)
		var a apitypes.Asset
		mustJSON(t, body, &a)
		return a
	}
	// Vizinho: outro cliente da mesma empresa, com projeto e inversor.
	sc, opp := salesFlow(t, pc.s, pc.ten)
	other := acceptOpportunity(t, sc, opp)
	theirs := add(other.Id, "inverter", "PT-VIZINHO")
	// Segundo projeto do próprio cliente: o equipamento de um não serve no outro.
	res, body := pc.owner.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": pc.custA.Id, "title": "Segunda usina"})
	expectStatus(t, "segunda oportunidade", res, body, http.StatusCreated)
	var opp2 apitypes.Opportunity
	mustJSON(t, body, &opp2)
	second := acceptOpportunity(t, pc.owner, opp2)
	inv2 := add(second.Id, "inverter", "PT-SEGUNDO")
	inv := add(pc.prjA.Id, "inverter", "PT-INV")
	module := add(pc.prjA.Id, "module", "PT-MOD")
	gone := add(pc.prjA.Id, "meter", "PT-ANULADO")
	res, body = pc.owner.do(http.MethodPost, "/api/v1/projects/"+pc.prjA.Id.String()+"/assets/"+gone.Id.String()+"/void",
		map[string]any{"version": gone.Version, "reason": "Digitado errado"})
	expectStatus(t, "anular", res, body, http.StatusOK)

	cust := pc.customerClient(t)
	res, body = cust.do(http.MethodGet, "/api/v1/portal/overview", nil)
	expectStatus(t, "portal", res, body, http.StatusOK)
	var ov apitypes.PortalOverview
	mustJSON(t, body, &ov)
	want := map[uuid.UUID]apitypes.Asset{pc.prjA.Id: inv, second.Id: inv2}
	if len(ov.Projects) != 2 {
		t.Fatalf("projetos do cliente: %s", body)
	}
	for _, x := range ov.Projects {
		if len(x.Assets) != 1 || x.Assets[0].Id != want[x.Id].Id || x.Assets[0].Serial != want[x.Id].Serial {
			t.Fatalf("equipamentos do cliente: %s", body)
		}
	}
	for _, leak := range []string{"PT-VIZINHO", "PT-MOD", "PT-ANULADO", "M-SECRETO"} {
		if strings.Contains(string(body), leak) {
			t.Errorf("o portal mostrou %s", leak)
		}
	}

	open := func(prj uuid.UUID, asset any) (*http.Response, []byte) {
		return cust.do(http.MethodPost, "/api/v1/portal/tickets", map[string]any{"project_id": prj, "asset_id": asset,
			"title": "Inversor", "description": "Apaga"})
	}
	for what, id := range map[string]uuid.UUID{"do vizinho": theirs.Id, "do outro projeto": inv2.Id, "módulo": module.Id, "anulado": gone.Id, "inexistente": uuid.New()} {
		res, body = open(pc.prjA.Id, id)
		expectField(t, "equipamento "+what, res, body, "asset_id", "not_found")
	}
	res, body = open(other.Id, theirs.Id)
	expectStatus(t, "projeto do vizinho", res, body, http.StatusNotFound)
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM service_tickets"); n != 0 {
		t.Fatalf("chamado recusado ficou gravado: %d", n)
	}

	res, body = open(pc.prjA.Id, inv.Id)
	expectStatus(t, "abrir com equipamento", res, body, http.StatusCreated)
	var tk apitypes.PortalTicket
	mustJSON(t, body, &tk)
	if tk.Asset == nil || tk.Asset.Serial != "PT-INV" {
		t.Fatalf("equipamento no chamado do cliente: %s", body)
	}
	if st := pc.staffTicket(t, tk.Id); st.Asset == nil || st.Asset.Id != inv.Id {
		t.Fatalf("equipamento para a equipe: %+v", st.Asset)
	}
	res, body = open(pc.prjA.Id, nil)
	expectStatus(t, "abrir sem equipamento", res, body, http.StatusCreated)
	var bare apitypes.PortalTicket
	mustJSON(t, body, &bare)
	if bare.Asset != nil {
		t.Fatalf("não escolheu, mas veio: %+v", bare.Asset)
	}
}
