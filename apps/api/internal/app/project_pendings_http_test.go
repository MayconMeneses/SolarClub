package app_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/database"
)

// Pendências e protocolos (ADR 0017): regra de pronto (responsável, estado, fonte, próxima ação), protocolo ao
// aguardar a distribuidora, versão, fechamento definitivo, alcance por projeto e fato externo com evidência.
func TestProjectPendingsAndFacts(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Pendência")
	seller, prj := sellAndAccept(t, s, f)
	path := "/api/v1/projects/" + prj.Id.String()
	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	eng := s.newClient()
	eng.login(f.EngineerEmail, sellerPassword)

	pend := map[string]any{"title": "Parecer de acesso", "source": "utility", "next_action": "Ligar para a distribuidora",
		"next_action_due": "2020-01-10"}
	res, body := eng.do(http.MethodPost, path+"/pendings", pend)
	expectStatus(t, "engenharia sem vínculo", res, body, http.StatusNotFound)
	res, body = owner.do(http.MethodPost, path+"/members", map[string]any{"membership_id": f.EngineerMember})
	expectStatus(t, "vincular", res, body, http.StatusOK)

	for name, bad := range map[string]map[string]any{
		"sem próxima ação": {"title": "X", "source": "internal", "next_action": " ", "next_action_due": "2030-01-01"},
		"sem data":         {"title": "X", "source": "internal", "next_action": "Fazer"},
		"aguardando a distribuidora sem protocolo": {"title": "X", "source": "utility", "status": "waiting_external",
			"next_action": "Cobrar", "next_action_due": "2030-01-01"},
		"responsável que não é membro": {"title": "X", "source": "internal", "next_action": "Fazer", "next_action_due": "2030-01-01",
			"responsible_membership_id": "01a00000-0000-7000-8000-000000000000"},
	} {
		res, body := eng.do(http.MethodPost, path+"/pendings", bad)
		expectStatus(t, name, res, body, http.StatusUnprocessableEntity)
	}
	res, body = seller.do(http.MethodPost, path+"/pendings", pend)
	expectStatus(t, "vendedor só lê", res, body, http.StatusForbidden)

	res, body = eng.do(http.MethodPost, path+"/pendings", pend)
	expectStatus(t, "criar pendência", res, body, http.StatusCreated)
	var p1 apitypes.ProjectPending
	mustJSON(t, body, &p1)
	if p1.ResponsibleMembershipId != f.EngineerMember || p1.Status != "open" || !p1.Overdue || p1.Version != 1 {
		t.Fatalf("pendência criada: %s", body)
	}
	res, body = seller.do(http.MethodGet, path+"/pendings", nil)
	expectStatus(t, "vendedor lê as da venda dele", res, body, http.StatusOK)

	upd := func(c *client, version int, status string, protocol, next, due, note any) (*http.Response, []byte) {
		return c.do(http.MethodPatch, path+"/pendings/"+p1.Id.String(), map[string]any{"version": version, "title": p1.Title,
			"source": "utility", "status": status, "responsible_membership_id": f.EngineerMember, "next_action": next,
			"next_action_due": due, "protocol_number": protocol, "resolution_note": note})
	}
	res, body = upd(eng, 1, "waiting_external", nil, "Cobrar", "2020-01-20", nil)
	expectStatus(t, "aguardando sem protocolo", res, body, http.StatusUnprocessableEntity)
	res, body = upd(eng, 1, "waiting_external", "PROT-2026-0001", "Cobrar resposta", "2020-01-20", nil)
	expectStatus(t, "aguardando com protocolo", res, body, http.StatusOK)
	res, body = upd(eng, 1, "waiting_external", "PROT-2026-0001", "Cobrar resposta", "2020-01-20", nil)
	expectStatus(t, "versão velha", res, body, http.StatusConflict)
	if problemType(t, body) != "/problems/version_conflict" {
		t.Fatalf("esperava version_conflict: %s", body)
	}

	// Atrasadas: no alcance de cada um. Outra venda, de outra vendedora, não aparece para a engenharia nem para o vendedor.
	other := s.newClient()
	other.login(f.Seller2Email, sellerPassword)
	_, prj2 := sellAndAcceptAs(t, s, f, other)
	res, body = owner.do(http.MethodPost, "/api/v1/projects/"+prj2.Id.String()+"/pendings", pend)
	expectStatus(t, "pendência em outro projeto", res, body, http.StatusCreated)
	for name, c := range map[string]struct {
		cl   *client
		want int
	}{"proprietária": {owner, 2}, "engenharia": {eng, 1}, "vendedor": {seller, 1}} {
		var list apitypes.OverduePendingList
		res, body := c.cl.do(http.MethodGet, "/api/v1/project-pendings/overdue", nil)
		expectStatus(t, "atrasadas "+name, res, body, http.StatusOK)
		mustJSON(t, body, &list)
		if len(list.Items) != c.want {
			t.Fatalf("atrasadas para %s: esperava %d, veio %s", name, c.want, body)
		}
		if c.want == 1 && list.Items[0].ProjectId != prj.Id {
			t.Fatalf("%s viu pendência de outro projeto: %s", name, body)
		}
	}

	res, body = upd(eng, 2, "resolved", "PROT-2026-0001", nil, nil, "Parecer recebido")
	expectStatus(t, "resolver", res, body, http.StatusOK)
	var closed apitypes.ProjectPending
	mustJSON(t, body, &closed)
	if closed.ClosedAt == nil || closed.Overdue || closed.Version != 3 {
		t.Fatalf("pendência resolvida: %s", body)
	}
	res, body = upd(eng, 3, "open", "PROT-2026-0001", "Reabrir", "2030-01-01", nil)
	expectStatus(t, "reabrir", res, body, http.StatusConflict)
	if problemType(t, body) != "/problems/pending_closed" {
		t.Fatalf("esperava pending_closed: %s", body)
	}

	// Fato externo: só com fonte e protocolo, um por tipo; só a aprovação da distribuidora nesta fase.
	fact := map[string]any{"kind": "utility_approved", "occurred_on": "2020-02-01", "evidence_source": "Portal da distribuidora",
		"protocol_number": "PROT-2026-0001"}
	res, body = seller.do(http.MethodPost, path+"/facts", fact)
	expectStatus(t, "vendedor registrando fato", res, body, http.StatusForbidden)
	for name, bad := range map[string]map[string]any{
		"tipo reservado": {"kind": "connected", "occurred_on": "2020-02-01", "evidence_source": "X", "protocol_number": "1"},
		"sem protocolo":  {"kind": "utility_approved", "occurred_on": "2020-02-01", "evidence_source": "X", "protocol_number": " "},
		"data no futuro": {"kind": "utility_approved", "occurred_on": "2099-01-01", "evidence_source": "X", "protocol_number": "1"},
		"sem data":       {"kind": "utility_approved", "evidence_source": "X", "protocol_number": "1"},
	} {
		res, body := eng.do(http.MethodPost, path+"/facts", bad)
		if res.StatusCode != http.StatusUnprocessableEntity && res.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: esperava 400/422, veio %d %s", name, res.StatusCode, body)
		}
	}
	res, body = eng.do(http.MethodPost, path+"/facts", fact)
	expectStatus(t, "registrar aprovação", res, body, http.StatusCreated)
	res, body = eng.do(http.MethodPost, path+"/facts", fact)
	expectStatus(t, "registrar de novo", res, body, http.StatusConflict)
	if problemType(t, body) != "/problems/fact_already_recorded" {
		t.Fatalf("esperava fact_already_recorded: %s", body)
	}
	var facts apitypes.ProjectFactList
	res, body = seller.do(http.MethodGet, path+"/facts", nil)
	expectStatus(t, "vendedor lê fatos", res, body, http.StatusOK)
	mustJSON(t, body, &facts)
	if len(facts.Items) != 1 || facts.Items[0].ProtocolNumber != "PROT-2026-0001" {
		t.Fatalf("fatos: %s", body)
	}

	// Desvincular corta também as pendências.
	res, body = owner.do(http.MethodDelete, path+"/members/"+f.EngineerMember.String(), nil)
	expectStatus(t, "desvincular", res, body, http.StatusNoContent)
	res, body = eng.do(http.MethodGet, path+"/pendings", nil)
	expectStatus(t, "engenharia depois de desvincular", res, body, http.StatusNotFound)

	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action IN ('project.pending.create', 'project.pending.update', 'project.fact.record') AND outcome = 'success'"); n != 5 {
		t.Fatalf("auditoria: %d", n)
	}
	// Coordenação de instalação recebe as permissões de pendência no escopo de projeto (sem usuário E2E desse papel).
	if n := ownerQueryInt(t, f.ID, `SELECT count(*) FROM permission_grants g JOIN roles r ON r.id = g.role_id
		WHERE r.key = 'installation_coordinator' AND r.tenant_id IS NULL AND g.scope = 'project'
		  AND g.permission_code IN ('project.record.read', 'project.pending.read', 'project.pending.write')`); n != 3 {
		t.Fatalf("permissões da coordenação de instalação: %d", n)
	}

	// Banco como última barreira, direto como app_runtime: os CHECKs valem mesmo sem a validação do Go.
	for name, sql := range map[string]string{
		"aberta sem próxima ação": `INSERT INTO project_pendings (id, tenant_id, project_id, title, source, responsible_membership_id,
			created_by_membership_id) VALUES (gen_random_uuid(), app_current_tenant(), $1, 'X', 'internal', $2, $2)`,
		"aguardando a distribuidora sem protocolo": `INSERT INTO project_pendings (id, tenant_id, project_id, title, source,
			responsible_membership_id, created_by_membership_id, status, next_action, next_action_due)
			VALUES (gen_random_uuid(), app_current_tenant(), $1, 'X', 'utility', $2, $2, 'waiting_external', 'Cobrar', '2030-01-01')`,
		"fechada sem data de fechamento": `INSERT INTO project_pendings (id, tenant_id, project_id, title, source,
			responsible_membership_id, created_by_membership_id, status) VALUES (gen_random_uuid(), app_current_tenant(), $1, 'X',
			'internal', $2, $2, 'resolved')`,
		"fato sem protocolo": `INSERT INTO project_facts (id, tenant_id, project_id, kind, occurred_on, evidence_source,
			protocol_number, recorded_by_membership_id) VALUES (gen_random_uuid(), app_current_tenant(), $1, 'connected',
			'2020-01-01', 'X', ' ', $2)`,
	} {
		requireAppSQLState(t, f, name, "23514", sql, prj.Id, f.OwnerMember)
	}
	requireAppSQLState(t, f, "apagar pendência", "42501", "DELETE FROM project_pendings WHERE project_id = $1 AND $2::uuid IS NOT NULL", prj.Id, f.OwnerMember)
	requireAppSQLState(t, f, "alterar fato", "42501", "UPDATE project_facts SET protocol_number = 'Y' WHERE project_id = $1 AND $2::uuid IS NOT NULL", prj.Id, f.OwnerMember)
}

// sellAndAcceptAs faz a venda com outro cliente HTTP já logado (outra pessoa vendedora).
func sellAndAcceptAs(t *testing.T, s *server, f tenantFixture, c *client) (*client, apitypes.Project) {
	t.Helper()
	res, body := c.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "Cliente 2"})
	expectStatus(t, "cliente 2", res, body, http.StatusCreated)
	var cust apitypes.Customer
	mustJSON(t, body, &cust)
	res, body = c.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": "Venda 2"})
	expectStatus(t, "oportunidade 2", res, body, http.StatusCreated)
	var opp apitypes.Opportunity
	mustJSON(t, body, &opp)
	_, body = c.do(http.MethodPost, "/api/v1/opportunities/"+opp.Id.String()+"/proposals", map[string]any{"title": "P2"})
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	c.do(http.MethodPut, v1, map[string]any{"revision": 1, "valid_until": validUntil(), "notes": nil,
		"lines": []map[string]any{{"description": "Módulo", "quantity": "10", "unit": "un", "unit_price_cents": 50_000}}})
	c.do(http.MethodPost, v1+"/send", nil)
	res, body = c.do(http.MethodPost, v1+"/accept", nil)
	expectStatus(t, "aceite 2", res, body, http.StatusCreated)
	var prj apitypes.Project
	mustJSON(t, body, &prj)
	return c, prj
}

// requireAppSQLState roda SQL como app_runtime, no contexto da empresa, e exige o código de erro do PostgreSQL.
func requireAppSQLState(t *testing.T, f tenantFixture, name, code, sql string, args ...any) {
	t.Helper()
	err := database.InTenantTx(context.Background(), env.AppPool, f.ID, f.OwnerUser, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("%s: esperava SQLSTATE %s, veio %v", name, code, err)
	}
}
