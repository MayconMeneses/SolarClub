package app_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// Equipamentos com número de série (ADR 0024): serial não muda; substituir guarda o anterior e gera evento nos dois;
// anular exige motivo; o mesmo serial não fica instalado duas vezes na empresa; histórico só de inclusão.
func TestSerializedAssets(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Equipamentos")
	cs := newChecklistSetup(t, s, ten)
	base := cs.path + "/assets"
	grantSystemRole(t, ten, ten.Seller2Member.String(), "internal_technician")
	tech := s.newClient()
	tech.login(ten.Seller2Email, sellerPassword)
	reg := func(cl *client, kind, maker, serial string, inst any) (*http.Response, []byte) {
		return cl.do(http.MethodPost, base, map[string]any{"kind": kind, "manufacturer": maker, "model": "M-1", "serial": serial, "installation_id": inst})
	}

	res, body := reg(tech, "inverter", "Fabricante A", "INV-001", nil)
	expectStatus(t, "técnico sem vínculo", res, body, http.StatusNotFound)
	res, body = reg(cs.seller, "inverter", "Fabricante A", "INV-001", nil)
	expectStatus(t, "vendedor registra", res, body, http.StatusForbidden)
	res, body = cs.owner.do(http.MethodPost, cs.path+"/members", map[string]any{"membership_id": ten.Seller2Member})
	expectStatus(t, "vincular técnico", res, body, http.StatusOK)

	res, body = reg(tech, "turbina", "Fabricante A", "INV-001", nil)
	if res.StatusCode != http.StatusBadRequest && res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("tipo inválido: %d %s", res.StatusCode, body)
	}
	res, body = reg(tech, "inverter", "Fabricante A", "   ", nil)
	expectProblem(t, "serial vazio", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = reg(tech, "inverter", "Fabricante A", "INV-001", uuid.New())
	expectProblem(t, "instalação inexistente", res, body, http.StatusUnprocessableEntity, "validation_failed")

	res, body = cs.owner.do(http.MethodPost, cs.path+"/installations", nil)
	expectStatus(t, "planejar instalação", res, body, http.StatusCreated)
	var inst apitypes.Installation
	mustJSON(t, body, &inst)
	res, body = reg(tech, "inverter", "Fabricante A", " INV-001 ", inst.Id)
	expectStatus(t, "registrar", res, body, http.StatusCreated)
	var inv apitypes.Asset
	mustJSON(t, body, &inv)
	if inv.Serial != "INV-001" || inv.Status != "installed" || inv.InstallationId == nil || len(inv.Events) != 1 || inv.Events[0].Kind != "registered" {
		t.Fatalf("registro: %s", body)
	}
	res, body = reg(cs.owner, "inverter", "fabricante a", "inv-001", nil)
	expectProblem(t, "serial já instalado", res, body, http.StatusConflict, "serial_in_use")
	res, body = reg(cs.owner, "battery", "Fabricante A", "INV-001", nil)
	expectStatus(t, "mesmo serial em outro tipo", res, body, http.StatusCreated)
	other := newTenant(t, "Solar Equipamentos Outra")
	os := newChecklistSetup(t, s, other)
	res, body = os.owner.do(http.MethodPost, os.path+"/assets", map[string]any{"kind": "inverter", "manufacturer": "Fabricante A", "model": "M-1", "serial": "INV-001", "installation_id": nil})
	expectStatus(t, "mesmo serial em outra empresa", res, body, http.StatusCreated)

	// Substituir: o anterior fica guardado e ligado ao novo; eventos nos dois.
	rep := func(cl *client, a apitypes.Asset, version int, reason, serial string) (*http.Response, []byte) {
		return cl.do(http.MethodPost, base+"/"+a.Id.String()+"/replace", map[string]any{"version": version, "reason": reason,
			"manufacturer": "Fabricante B", "model": "M-2", "serial": serial})
	}
	res, body = rep(tech, inv, inv.Version, "  ", "INV-900")
	expectProblem(t, "substituir sem motivo", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = rep(tech, inv, inv.Version+1, "Defeito", "INV-900")
	expectProblem(t, "versão velha", res, body, http.StatusConflict, "version_conflict")
	res, body = rep(tech, inv, inv.Version, "Defeito na placa", "INV-900")
	expectStatus(t, "substituir", res, body, http.StatusCreated)
	var nw apitypes.Asset
	mustJSON(t, body, &nw)
	if nw.ReplacesAssetId == nil || *nw.ReplacesAssetId != inv.Id || nw.Kind != "inverter" || nw.InstallationId == nil ||
		len(nw.Events) != 1 || nw.Events[0].Kind != "replacement" || nw.Events[0].Reason == nil {
		t.Fatalf("substituto: %s", body)
	}
	var list apitypes.AssetList
	_, body = cs.seller.do(http.MethodGet, base, nil)
	mustJSON(t, body, &list)
	var old apitypes.Asset
	for _, a := range list.Items {
		if a.Id == inv.Id {
			old = a
		}
	}
	if old.Status != "replaced" || old.Serial != "INV-001" || old.ReplacedByAssetId == nil || *old.ReplacedByAssetId != nw.Id ||
		len(old.Events) != 2 || old.Events[1].Kind != "replaced" || old.ClosedReason == nil {
		t.Fatalf("anterior deveria ficar guardado e ligado: %+v", old)
	}
	res, body = rep(tech, old, old.Version, "De novo", "INV-901")
	expectProblem(t, "substituir já substituído", res, body, http.StatusConflict, "asset_closed")
	res, body = reg(tech, "inverter", "Fabricante A", "INV-001", nil)
	expectStatus(t, "serial antigo livre depois da troca", res, body, http.StatusCreated)

	// Anular: registro errado, com motivo; continua guardado.
	res, body = tech.do(http.MethodPost, base+"/"+nw.Id.String()+"/void", map[string]any{"version": nw.Version, "reason": ""})
	expectProblem(t, "anular sem motivo", res, body, http.StatusUnprocessableEntity, "validation_failed")
	res, body = tech.do(http.MethodPost, base+"/"+nw.Id.String()+"/void", map[string]any{"version": nw.Version, "reason": "Serial digitado errado"})
	expectStatus(t, "anular", res, body, http.StatusOK)
	mustJSON(t, body, &nw)
	if nw.Status != "voided" || nw.ClosedAt == nil || len(nw.Events) != 2 || nw.Events[1].Kind != "voided" {
		t.Fatalf("anulado: %s", body)
	}
	res, body = tech.do(http.MethodPost, base+"/"+nw.Id.String()+"/void", map[string]any{"version": nw.Version, "reason": "De novo"})
	expectProblem(t, "anular de novo", res, body, http.StatusConflict, "asset_closed")
	if n := ownerQueryInt(t, ten.ID, "SELECT count(*) FROM audit_events WHERE action LIKE 'project.asset.%' AND action <> 'project.asset.list' AND outcome = 'success'"); n != 5 {
		t.Fatalf("auditoria: %d", n)
	}

	// 5 = registrar, registrar bateria, substituir, registrar de novo, anular (a outra empresa conta na dela).
	// Banco como última barreira (app_runtime).
	requireAppSQLState(t, ten, "trocar serial", "23514",
		"UPDATE serialized_assets SET serial = 'X' WHERE status = 'installed' AND project_id = $1 AND $2::uuid IS NOT NULL", cs.project.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "reabrir substituído", "23514",
		"UPDATE serialized_assets SET status = 'installed', closed_at = NULL, closed_reason = NULL WHERE id = $1 AND $2::uuid IS NOT NULL", inv.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "substituto de outro tipo", "23514",
		`INSERT INTO serialized_assets (id, tenant_id, project_id, kind, manufacturer, model, serial, replaces_asset_id, created_by_membership_id)
		 SELECT gen_random_uuid(), tenant_id, project_id, 'battery', 'F', 'M', 'S-9', id, $2 FROM serialized_assets WHERE id = $1`, inv.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "serial duplicado instalado", "23505",
		`INSERT INTO serialized_assets (id, tenant_id, project_id, kind, manufacturer, model, serial, created_by_membership_id)
		 SELECT gen_random_uuid(), tenant_id, project_id, 'inverter', 'FABRICANTE A', 'M', ' inv-001 ', $2 FROM serialized_assets WHERE id = $1`, inv.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "alterar histórico", "42501", "UPDATE asset_events SET reason = 'x' WHERE asset_id = $1 AND $2::uuid IS NOT NULL", inv.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "apagar histórico", "42501", "DELETE FROM asset_events WHERE asset_id = $1 AND $2::uuid IS NOT NULL", inv.Id, ten.OwnerMember)
	requireAppSQLState(t, ten, "apagar equipamento", "42501", "DELETE FROM serialized_assets WHERE id = $1 AND $2::uuid IS NOT NULL", inv.Id, ten.OwnerMember)
}
