package app_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// Custos (ADR 0018): só escopo de empresa; origem gravada e imutável; estado só avança; pago e cancelado definitivos;
// totais por estado ao lado do vendido.
func TestProjectCostsKeepOriginAndState(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Custos")
	seller, prj := sellAndAccept(t, s, f)
	path := "/api/v1/projects/" + prj.Id.String()
	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	fin := s.newClient()
	fin.login(f.FinanceEmail, sellerPassword)
	eng := s.newClient()
	eng.login(f.EngineerEmail, sellerPassword)
	res, body := owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": f.EngineerMember})
	expectStatus(t, "vincular engenharia", res, body, http.StatusOK)

	cost := map[string]any{"description": "Inversor 8 kW", "category": "equipment", "origin": "invoice",
		"origin_ref": "NF 1234", "amount_cents": 700_000}
	// Vendedor (vê o projeto pela venda) e engenharia vinculada (vê sem valores) não entram em custos.
	for name, c := range map[string]*client{"vendedor": seller, "engenharia": eng} {
		res, body := c.do(http.MethodGet, path+"/costs", nil)
		expectStatus(t, name+" lendo custos", res, body, http.StatusForbidden)
		res, body = c.do(http.MethodPost, path+"/costs", cost)
		expectStatus(t, name+" criando custo", res, body, http.StatusForbidden)
		res, body = c.do(http.MethodPatch, path+"/costs/01a00000-0000-7000-8000-000000000000", map[string]any{"version": 1,
			"description": "X", "category": "other", "amount_cents": 1, "status": "estimated", "paid_on": nil})
		expectStatus(t, name+" alterando custo", res, body, http.StatusForbidden)
	}

	for name, bad := range map[string]map[string]any{
		"nota sem número":  {"description": "X", "category": "equipment", "origin": "invoice", "amount_cents": 100},
		"valor zero":       {"description": "X", "category": "equipment", "origin": "manual", "amount_cents": 0},
		"categoria errada": {"description": "X", "category": "xyz", "origin": "manual", "amount_cents": 100},
	} {
		res, body := fin.do(http.MethodPost, path+"/costs", bad)
		if res.StatusCode != http.StatusUnprocessableEntity && res.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: esperava 400/422, veio %d %s", name, res.StatusCode, body)
		}
	}
	res, body = fin.do(http.MethodPost, path+"/costs", cost)
	expectStatus(t, "financeiro registra", res, body, http.StatusCreated)
	var c1 apitypes.ProjectCost
	mustJSON(t, body, &c1)
	if c1.Status != "estimated" || c1.Origin != "invoice" || c1.OriginRef == nil || *c1.OriginRef != "NF 1234" {
		t.Fatalf("custo criado: %s", body)
	}
	res, body = owner.do(http.MethodPost, path+"/costs", map[string]any{"description": "Mão de obra", "category": "labor",
		"origin": "manual", "amount_cents": 150_000})
	expectStatus(t, "proprietária registra", res, body, http.StatusCreated)
	var c2 apitypes.ProjectCost
	mustJSON(t, body, &c2)

	upd := func(c apitypes.ProjectCost, version int, status string, amount int64, paidOn any) (*http.Response, []byte) {
		return fin.do(http.MethodPatch, path+"/costs/"+c.Id.String(), map[string]any{"version": version, "description": c.Description,
			"category": c.Category, "amount_cents": amount, "status": status, "paid_on": paidOn})
	}
	res, body = fin.do(http.MethodPatch, path+"/costs/"+c1.Id.String(), map[string]any{"version": 1, "description": "X",
		"category": "equipment", "amount_cents": 1, "status": "estimated", "paid_on": nil, "origin": "manual"})
	expectStatus(t, "PATCH tentando trocar a origem", res, body, http.StatusBadRequest)
	res, body = upd(c1, 1, "estimated", 720_000, nil)
	expectStatus(t, "ajustar valor enquanto estimado", res, body, http.StatusOK)
	res, body = upd(c1, 2, "paid", 720_000, "2020-01-01")
	expectStatus(t, "pular para pago", res, body, http.StatusConflict)
	if problemType(t, body) != "/problems/invalid_transition" {
		t.Fatalf("esperava invalid_transition: %s", body)
	}
	res, body = upd(c1, 2, "committed", 720_000, nil)
	expectStatus(t, "comprometer", res, body, http.StatusOK)
	res, body = upd(c1, 3, "committed", 800_000, nil)
	expectStatus(t, "mudar valor depois de comprometido", res, body, http.StatusConflict)
	res, body = upd(c1, 3, "estimated", 720_000, nil)
	expectStatus(t, "voltar para estimado", res, body, http.StatusConflict)
	res, body = upd(c1, 3, "paid", 720_000, nil)
	expectStatus(t, "pago sem data", res, body, http.StatusUnprocessableEntity)
	res, body = upd(c1, 3, "paid", 720_000, "2099-01-01")
	expectStatus(t, "pago no futuro", res, body, http.StatusUnprocessableEntity)
	res, body = upd(c1, 3, "paid", 720_000, "2020-01-01")
	expectStatus(t, "pagar", res, body, http.StatusOK)
	res, body = upd(c1, 4, "cancelled", 720_000, nil)
	expectStatus(t, "mexer em custo pago", res, body, http.StatusConflict)
	if problemType(t, body) != "/problems/cost_closed" {
		t.Fatalf("esperava cost_closed: %s", body)
	}
	res, body = upd(c1, 3, "paid", 720_000, "2020-01-01")
	expectStatus(t, "versão velha", res, body, http.StatusConflict)

	// Totais: cada estado separado, cancelado fora, vendido ao lado.
	res, body = owner.do(http.MethodPost, path+"/costs", map[string]any{"description": "Frete", "category": "logistics",
		"origin": "supplier_quote", "origin_ref": "ORC 77", "amount_cents": 30_000})
	expectStatus(t, "frete", res, body, http.StatusCreated)
	var c3 apitypes.ProjectCost
	mustJSON(t, body, &c3)
	res, body = upd(c3, 1, "cancelled", 30_000, nil)
	expectStatus(t, "cancelar frete", res, body, http.StatusOK)
	var list apitypes.ProjectCostList
	res, body = fin.do(http.MethodGet, path+"/costs", nil)
	expectStatus(t, "lista", res, body, http.StatusOK)
	mustJSON(t, body, &list)
	if len(list.Items) != 3 || list.Totals.PaidCents != 720_000 || list.Totals.EstimatedCents != 150_000 ||
		list.Totals.CommittedCents != 0 || list.Totals.SoldCents != 980_000 {
		t.Fatalf("totais: %s", body)
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action IN ('project.cost.create', 'project.cost.update') AND outcome = 'success'"); n != 7 {
		t.Fatalf("auditoria: %d", n)
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action LIKE 'project.cost.%' AND outcome = 'denied'"); n < 6 {
		t.Fatalf("negações auditadas: %d", n)
	}

	// Mesmo com uma concessão de custos no escopo de projeto (papel próprio da empresa), a engenharia continua
	// fora: custo exige escopo de empresa (H30). Sem esta checagem no handler, este passo falha.
	ownerTenantExec(t, f.ID,
		`INSERT INTO roles (id, tenant_id, key, name) VALUES ('01a00000-0000-7000-8000-0000000c0575', app_current_tenant(), 'custo_tecnico', 'Custo técnico')`,
		`INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope) VALUES ('01a00000-0000-7000-8000-0000000c0575', app_current_tenant(), 'project.cost.read', 'project')`,
		`INSERT INTO role_assignments (tenant_id, membership_id, role_id) VALUES (app_current_tenant(), '`+f.EngineerMember.String()+`', '01a00000-0000-7000-8000-0000000c0575')`)
	res, body = eng.do(http.MethodGet, path+"/costs", nil)
	expectStatus(t, "engenharia com custo no escopo de projeto", res, body, http.StatusForbidden)

	// Banco como última barreira, direto como app_runtime.
	for name, sql := range map[string]string{
		"trocar a origem":           "UPDATE project_costs SET origin = 'manual', origin_ref = NULL WHERE id = $1 AND $2::uuid IS NOT NULL",
		"pago volta para estimado":  "UPDATE project_costs SET status = 'estimated', paid_on = NULL, closed_at = NULL WHERE id = $1 AND $2::uuid IS NOT NULL",
		"valor de custo pago":       "UPDATE project_costs SET amount_cents = 1 WHERE id = $1 AND $2::uuid IS NOT NULL",
		"estimado direto para pago": "UPDATE project_costs SET status = 'paid', paid_on = '2020-01-01', closed_at = now(), committed_at = now() WHERE id = $1 AND $2::uuid IS NOT NULL",
	} {
		id := c1.Id
		if name == "estimado direto para pago" {
			id = c2.Id
		}
		requireAppSQLState(t, f, name, "23514", sql, id, f.OwnerMember)
	}
	requireAppSQLState(t, f, "nota sem número no banco", "23514", `INSERT INTO project_costs (id, tenant_id, project_id, description,
		category, origin, amount_cents, created_by_membership_id) VALUES (gen_random_uuid(), app_current_tenant(), $1, 'X',
		'equipment', 'invoice', 100, $2)`, prj.Id, f.OwnerMember)
	requireAppSQLState(t, f, "apagar custo", "42501", "DELETE FROM project_costs WHERE id = $1 AND $2::uuid IS NOT NULL", c2.Id, f.OwnerMember)
}

// ownerTenantExec roda comandos como dono do schema dentro de uma transação com a empresa definida (preparo de teste).
func ownerTenantExec(t *testing.T, tenant uuid.UUID, sqls ...string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, env.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
		t.Fatal(err)
	}
	for _, q := range sqls {
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}
