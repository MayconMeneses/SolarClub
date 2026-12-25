package app_test

import (
	"net/http"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

// Peças usadas na visita (ADR 0052): só com a ordem em execução, com ticket.record.write e alcance; retirar guarda o
// histórico; a versão da ordem não muda.
func TestWorkOrderParts(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := newTicketCase(t, s, "Solar Pecas")
	res, body := c.cs.owner.do(http.MethodPost, c.cs.path+"/members", map[string]any{"membership_id": c.ten.Seller2Member})
	expectStatus(t, "vincular técnico", res, body, http.StatusOK)
	res, body = c.open(c.post, "Inversor sem comunicação", nil)
	expectStatus(t, "abrir chamado", res, body, http.StatusCreated)
	var tk apitypes.Ticket
	mustJSON(t, body, &tk)
	res, body = c.createWO(c.post, tk, c.ten.Seller2Member, "morning", "Trocar conector")
	expectStatus(t, "agendar", res, body, http.StatusCreated)
	mustJSON(t, body, &tk)
	if tk.WorkOrders[0].Parts == nil || len(tk.WorkOrders[0].Parts) != 0 {
		t.Fatalf("ordem nova vem com peças []: %s", body)
	}
	path := c.base + "/" + tk.Id.String() + "/work-orders/" + tk.WorkOrders[0].Id.String() + "/parts"
	add := func(cl *client, desc, qty, unit string) (*http.Response, []byte) {
		return cl.do(http.MethodPost, path, map[string]any{"description": desc, "quantity": qty, "unit": unit})
	}
	res, body = add(c.tech, "Conector", "2", "un")
	expectProblem(t, "ordem só agendada", res, body, http.StatusConflict, "work_order_not_in_progress")
	res, body = c.patchWO(c.tech, tk, tk.WorkOrders[0], "in_progress", nil)
	expectStatus(t, "iniciar", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	version := tk.WorkOrders[0].Version

	res, body = add(c.seller, "Conector", "2", "un")
	expectStatus(t, "vendedor", res, body, http.StatusForbidden)
	other := newTicketCase(t, s, "Solar Pecas Vizinha")
	res, body = add(other.post, "Conector", "2", "un")
	expectStatus(t, "outra empresa", res, body, http.StatusNotFound)
	for _, q := range []string{"0", "0.000", "1,5", "-1", "1.2345", ""} {
		res, body = add(c.tech, "Conector", q, "un")
		expectField(t, "quantidade "+q, res, body, "quantity", "invalid")
	}
	res, body = add(c.tech, "  ", "1", "un")
	expectField(t, "sem descrição", res, body, "description", "length")
	res, body = add(c.tech, "Conector", "1", " ")
	expectField(t, "sem unidade", res, body, "unit", "length")

	res, body = add(c.tech, " Cabo 6 mm² ", "2.5", "m")
	expectStatus(t, "registrar cabo", res, body, http.StatusCreated)
	res, body = add(c.tech, "Conector MC4", "10", "un")
	expectStatus(t, "registrar conector", res, body, http.StatusCreated)
	mustJSON(t, body, &tk)
	wo := tk.WorkOrders[0]
	if len(wo.Parts) != 2 || wo.Parts[0].Description != "Cabo 6 mm²" || wo.Parts[0].Quantity != "2.500" || wo.Parts[0].Unit != "m" ||
		wo.Parts[0].AddedByName != wo.TechnicianName || wo.Version != version {
		t.Fatalf("peças da ordem: %+v", wo)
	}
	if e := lastEvent(tk); e.Kind != "work_order_part_added" || e.Note == nil || *e.Note != "10 un · Conector MC4" || e.WorkOrderId == nil || *e.WorkOrderId != wo.Id {
		t.Fatalf("histórico da peça: %+v", e)
	}
	cableID := wo.Parts[0].Id // guardado antes: a próxima leitura de tk reaproveita a memória de wo
	cable := path + "/" + cableID.String()
	res, body = c.seller.do(http.MethodDelete, cable, nil)
	expectStatus(t, "vendedor retira", res, body, http.StatusForbidden)
	res, body = c.tech.do(http.MethodDelete, cable, nil)
	expectStatus(t, "retirar", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if e := lastEvent(tk); len(tk.WorkOrders[0].Parts) != 1 || e.Kind != "work_order_part_removed" || e.Note == nil || *e.Note != "2,5 m · Cabo 6 mm²" {
		t.Fatalf("retirada: %s", body)
	}
	res, body = c.tech.do(http.MethodDelete, cable, nil)
	expectStatus(t, "retirar de novo", res, body, http.StatusNotFound)

	// Banco como última barreira (app_runtime), com a ordem em execução.
	kept := tk.WorkOrders[0].Parts[0].Id
	const rm = "UPDATE work_order_parts SET removed_at = now(), removed_by_membership_id = $2 WHERE id = $1"
	requireAppSQLState(t, c.ten, "mexer na retirada", "23514", rm, cableID, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "mudar quantidade", "42501", "UPDATE work_order_parts SET quantity = 9 WHERE id = $1 AND $2::uuid IS NOT NULL", kept, c.ten.OwnerMember)
	requireAppSQLState(t, c.ten, "apagar peça", "42501", "DELETE FROM work_order_parts WHERE id = $1 AND $2::uuid IS NOT NULL", kept, c.ten.OwnerMember)
	const ins = `INSERT INTO work_order_parts (id, tenant_id, work_order_id, description, quantity, unit, added_by_membership_id)
		VALUES (gen_random_uuid(), app_current_tenant(), $1, 'P', 0, 'un', $2)`
	requireAppSQLState(t, c.ten, "quantidade zero", "23514", ins, wo.Id, c.ten.OwnerMember)

	// Concluída: a lista não muda mais, pela API nem pelo banco.
	res, body = c.patchWO(c.tech, tk, tk.WorkOrders[0], "completed", map[string]any{"outcome": "Trocado"})
	expectStatus(t, "concluir com a versão de antes das peças", res, body, http.StatusOK)
	mustJSON(t, body, &tk)
	if len(tk.WorkOrders[0].Parts) != 1 {
		t.Fatalf("a concluída mantém as peças: %s", body)
	}
	res, body = add(c.tech, "Fusível", "1", "un")
	expectProblem(t, "registrar na concluída", res, body, http.StatusConflict, "work_order_not_in_progress")
	res, body = c.tech.do(http.MethodDelete, path+"/"+kept.String(), nil)
	expectProblem(t, "retirar da concluída", res, body, http.StatusConflict, "work_order_not_in_progress")
	requireAppSQLState(t, c.ten, "retirar da concluída no banco", "23514", rm, kept, c.ten.OwnerMember)
	if n := ownerQueryInt(t, c.ten.ID, "SELECT count(*) FROM audit_events WHERE action LIKE 'project.ticket.work_order.part_%' AND outcome = 'success'"); n != 3 {
		t.Fatalf("auditoria das peças: %d", n)
	}
}
