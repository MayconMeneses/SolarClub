package app_test

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"strings"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// Arquivo do ZIP → tabela contada pelo banco (mesmo tenant, sob RLS). A lista precisa ser a da exportação inteira:
// conjunto a mais, a menos ou cortado (LIMIT) quebra o teste.
var exportTables = map[string]string{
	"empresa.csv": "tenants WHERE id = app_current_tenant()", "membros.csv": "tenant_memberships",
	"papeis_dos_membros.csv": "role_assignments", "clientes.csv": "customers", "contatos.csv": "contacts",
	"locais_do_cliente.csv": "customer_sites", "oportunidades.csv": "opportunities",
	"oportunidade_atividades.csv": "opportunity_activities", "oportunidade_eventos.csv": "opportunity_events",
	"oportunidade_tarefas.csv": "opportunity_tasks", "documentos.csv": "documents", "propostas.csv": "proposals",
	"proposta_versoes.csv": "proposal_versions", "proposta_linhas.csv": "proposal_lines", "projetos.csv": "projects",
	"projeto_itens.csv": "project_items", "projeto_membros.csv": "project_members", "projeto_locais.csv": "project_sites",
	"projeto_pendencias.csv": "project_pendings", "projeto_fatos.csv": "project_facts", "projeto_custos.csv": "project_costs",
	"vistorias.csv": "site_surveys", "checklist_modelos.csv": "checklist_templates",
	"checklist_modelo_versoes.csv": "checklist_versions", "checklist_modelo_itens.csv": "checklist_items",
	"checklists.csv": "project_checklists", "checklist_respostas.csv": "checklist_responses",
	"instalacoes.csv": "installations", "instalacao_equipe.csv": "installation_assignments",
	"instalacao_visitas.csv": "installation_visits", "equipamentos.csv": "serialized_assets",
	"equipamento_eventos.csv": "asset_events", "chamados.csv": "service_tickets", "chamado_eventos.csv": "ticket_events",
	"ordens_de_servico.csv": "work_orders", "ordem_pecas.csv": "work_order_parts", "portal_convites.csv": "customer_portal_invites", "chamado_mensagens.csv": "ticket_messages", "chamado_avaliacoes.csv": "ticket_ratings",
	"portal_contas.csv": "customer_portal_accounts", "documentos_publicados.csv": "document_customer_publications",
}

// unzipCSV devolve, por arquivo, as linhas do CSV (cabeçalho incluído) e o texto inteiro.
func unzipCSV(t *testing.T, body []byte) (map[string][][]string, string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("zip inválido: %v", err)
	}
	out := map[string][][]string{}
	var all strings.Builder
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
			t.Fatalf("%s sem BOM UTF-8", f.Name)
		}
		all.Write(raw)
		rows, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
		if err != nil {
			t.Fatalf("%s: csv inválido: %v", f.Name, err)
		}
		out[f.Name] = rows
	}
	return out, all.String()
}

func expectZip(t *testing.T, what string, res *http.Response, body []byte) {
	t.Helper()
	expectStatus(t, what, res, body, http.StatusOK)
	if res.Header.Get("Content-Type") != "application/zip" || res.Header.Get("Cache-Control") != "no-store" ||
		!strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment;") {
		t.Fatalf("%s: cabeçalhos %v", what, res.Header)
	}
}

// Exportação de dados essenciais e da auditoria (ADR 0028): só proprietário e administrador; um CSV por conjunto,
// completo (contagem igual à do banco); nada de outra empresa (§13.4); auditoria gravada; fórmula neutralizada.
func TestTenantExports(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := newTicketCase(t, s, "Solar Exporta")
	res, body := c.open(c.post, "Chamado exportado", nil)
	expectStatus(t, "abrir chamado", res, body, http.StatusCreated)
	var tk apitypes.Ticket
	mustJSON(t, body, &tk)
	res, body = c.createWO(c.post, tk, c.ten.EngineerMember, "morning", "Visita exportada")
	expectStatus(t, "ordem", res, body, http.StatusCreated)
	res, body = c.seller.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "=1+1"})
	expectStatus(t, "cliente com fórmula", res, body, http.StatusCreated)

	// Outra empresa com dados próprios: nada dela pode aparecer.
	o := newTicketCase(t, s, "Solar Exporta Outra")
	res, body = o.open(o.post, "Chamado da outra", nil)
	expectStatus(t, "chamado da outra", res, body, http.StatusCreated)
	var otk apitypes.Ticket
	mustJSON(t, body, &otk)
	foreign := []string{o.ten.ID.String(), o.cs.project.Id.String(), otk.Id.String(), o.ten.OwnerEmail, o.ten.OwnerMember.String()}

	// Permissões: vendedor, pós-venda e financeiro não exportam; pós-venda não exporta a auditoria.
	fin := s.newClient()
	fin.login(c.ten.FinanceEmail, sellerPassword)
	for name, cl := range map[string]*client{"vendedor": c.seller, "pós-venda": c.post, "financeiro": fin} {
		res, body = cl.do(http.MethodGet, "/api/v1/exports/data", nil)
		expectProblem(t, name+" exporta", res, body, http.StatusForbidden, "forbidden")
	}
	res, body = c.post.do(http.MethodGet, "/api/v1/exports/audit", nil)
	expectProblem(t, "pós-venda exporta auditoria", res, body, http.StatusForbidden, "forbidden")
	if n := ownerQueryInt(t, c.ten.ID, "SELECT count(*) FROM audit_events WHERE action = 'tenant.data.export' AND outcome = 'denied'"); n != 3 {
		t.Fatalf("negações auditadas: %d", n)
	}

	admin := s.newClient()
	admin.login(c.ten.AdminEmail, adminPassword)
	res, body = admin.do(http.MethodGet, "/api/v1/exports/data", nil)
	expectZip(t, "administrador exporta", res, body)
	files, text := unzipCSV(t, body)
	if len(files) != len(exportTables) {
		t.Fatalf("conjuntos: %d, esperava %d", len(files), len(exportTables))
	}
	for file, tbl := range exportTables {
		rows, ok := files[file]
		if !ok {
			t.Fatalf("faltou %s", file)
		}
		from := tbl
		if !strings.Contains(tbl, " WHERE ") {
			from = tbl + " WHERE tenant_id = app_current_tenant()"
		}
		if want := ownerQueryInt(t, c.ten.ID, "SELECT count(*) FROM "+from); len(rows)-1 != want {
			t.Fatalf("%s: %d linhas, banco tem %d", file, len(rows)-1, want)
		}
	}
	for _, f := range []string{"chamados.csv", "ordens_de_servico.csv", "documentos.csv", "clientes.csv"} {
		if len(files[f]) < 2 {
			t.Fatalf("%s deveria ter dados", f)
		}
	}
	for _, v := range foreign {
		if strings.Contains(text, v) {
			t.Fatalf("dado de outra empresa na exportação: %s", v)
		}
	}
	if !strings.Contains(text, "'=1+1") || strings.Contains(text, ",=1+1") {
		t.Fatalf("fórmula não neutralizada")
	}
	if strings.Contains(strings.Join(files["documentos.csv"][0], ","), "storage_key") ||
		strings.Contains(strings.Join(files["membros.csv"][0], ","), "password") {
		t.Fatalf("coluna interna exportada: %v %v", files["documentos.csv"][0], files["membros.csv"][0])
	}
	if n := ownerQueryInt(t, c.ten.ID, "SELECT count(*) FROM audit_events WHERE action = 'tenant.data.export' AND outcome = 'success'"); n != 1 {
		t.Fatalf("auditoria da exportação: %d", n)
	}

	// Auditoria: proprietário exporta; inclui o próprio pedido e a exportação de dados, nada da outra empresa.
	res, body = c.cs.owner.do(http.MethodGet, "/api/v1/exports/audit", nil)
	expectZip(t, "proprietário exporta auditoria", res, body)
	files, text = unzipCSV(t, body)
	rows := files["auditoria.csv"]
	if len(files) != 1 || len(rows) < 3 {
		t.Fatalf("auditoria: %d arquivos", len(files))
	}
	if want := ownerQueryInt(t, c.ten.ID, "SELECT count(*) FROM audit_events WHERE tenant_id = app_current_tenant()"); len(rows)-1 != want {
		t.Fatalf("auditoria: %d linhas, banco tem %d", len(rows)-1, want)
	}
	if !strings.Contains(text, "tenant.data.export") || !strings.Contains(text, "tenant.audit.export") {
		t.Fatalf("auditoria sem as exportações")
	}
	for _, v := range foreign {
		if strings.Contains(text, v) {
			t.Fatalf("auditoria de outra empresa: %s", v)
		}
	}
}

// F6 (ADR 0030): navegação vinda de outro site não dispara exportação, nem grava auditoria em nome de quem está logado.
func TestExportsRefuseCrossSiteNavigation(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Exportação Cruzada")
	c := s.newClient()
	c.login(ten.OwnerEmail, ownerPassword)
	cookie := c.sessionCookie().Name + "=" + c.sessionCookie().Value
	count := func() int {
		return ownerQueryInt(t, ten.ID, "SELECT count(*) FROM audit_events WHERE action IN ('tenant.data.export', 'tenant.audit.export')")
	}
	before := count()
	for _, path := range []string{"/api/v1/exports/data", "/api/v1/exports/audit"} {
		for site, want := range map[string]int{"cross-site": http.StatusForbidden, "same-site": http.StatusForbidden,
			"same-origin": http.StatusOK, "none": http.StatusOK} {
			req, _ := http.NewRequest(http.MethodGet, s.origin+path, nil)
			req.Header.Set("Cookie", cookie)
			req.Header.Set("Sec-Fetch-Site", site)
			res, err := s.srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if res.StatusCode != want {
				t.Errorf("%s com Sec-Fetch-Site %s: %d, esperava %d", path, site, res.StatusCode, want)
			}
		}
	}
	// Só as 4 navegações aceitas (same-origin e none, nas duas rotas) entram na auditoria.
	if got := count() - before; got != 4 {
		t.Errorf("auditorias de exportação: %d, esperava 4", got)
	}
}
