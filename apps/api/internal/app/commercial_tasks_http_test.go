package app_test

import (
	"net/http"
	"testing"
	"time"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
)

func exceptionKinds(t *testing.T, c *client) map[string]int {
	t.Helper()
	res, body := c.do(http.MethodGet, "/api/v1/commercial/exceptions", nil)
	expectStatus(t, "pendências", res, body, http.StatusOK)
	var list apitypes.CommercialExceptionList
	mustJSON(t, body, &list)
	out := map[string]int{}
	for _, x := range list.Items {
		out[string(x.Kind)]++
	}
	return out
}

// Tarefas (ADR 0012 H15–H17) e painel de pendências (H18), no alcance de cada pessoa.
func TestTasksAndExceptionsPanel(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Pendências")
	c := s.newClient()
	c.login(f.SellerEmail, sellerPassword)
	yesterday := time.Now().AddDate(0, 0, -2).Format("2006-01-02")
	_, body := c.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "Cliente Pendência"})
	var cust apitypes.Customer
	mustJSON(t, body, &cust)
	_, body = c.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": "Atrasada",
		"next_action": "Ligar", "next_action_due": yesterday})
	var late apitypes.Opportunity
	mustJSON(t, body, &late)
	res, body := c.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": "Sem próxima ação"})
	expectStatus(t, "oportunidade sem ação", res, body, http.StatusCreated)

	tasks := "/api/v1/opportunities/" + late.Id.String() + "/tasks"
	res, body = c.do(http.MethodPost, tasks, map[string]any{"title": "Enviar conta de luz", "due_date": yesterday})
	expectStatus(t, "criar tarefa", res, body, http.StatusCreated)
	var task apitypes.Task
	mustJSON(t, body, &task)
	if task.Status != "open" || task.AssigneeMembershipId != f.SellerMember {
		t.Fatalf("tarefa criada: %+v", task)
	}
	res, body = c.do(http.MethodPost, tasks, map[string]any{"title": "x", "assignee_membership_id": f.OwnerMember})
	expectStatus(t, "vendedor atribuindo a outra pessoa", res, body, http.StatusUnprocessableEntity)

	// Proposta enviada que vence amanhã.
	_, body = c.do(http.MethodPost, "/api/v1/opportunities/"+late.Id.String()+"/proposals", map[string]any{"title": "P"})
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	c.do(http.MethodPut, v1, map[string]any{"revision": 1, "valid_until": time.Now().AddDate(0, 0, 1).Format("2006-01-02"), "notes": nil,
		"lines": []map[string]any{{"description": "Kit", "quantity": "1", "unit": "un", "unit_price_cents": 100}}})
	res, body = c.do(http.MethodPost, v1+"/send", nil)
	expectStatus(t, "enviar", res, body, http.StatusOK)

	got := exceptionKinds(t, c)
	want := map[string]int{"next_action_overdue": 1, "next_action_missing": 1, "task_overdue": 1, "proposal_expiring": 1}
	for k, n := range want {
		if got[k] != n {
			t.Fatalf("pendências do vendedor: %v, esperava %v", got, want)
		}
	}
	other := s.newClient()
	other.login(f.Seller2Email, sellerPassword)
	if got := exceptionKinds(t, other); len(got) != 0 {
		t.Fatalf("colega vê pendências alheias: %v", got)
	}
	res, body = other.do(http.MethodPost, tasks+"/"+task.Id.String()+"/complete", nil)
	expectStatus(t, "colega concluindo", res, body, http.StatusNotFound)
	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	if got := exceptionKinds(t, owner); got["task_overdue"] != 1 || got["next_action_missing"] != 1 {
		t.Fatalf("proprietária: %v", got)
	}

	res, body = c.do(http.MethodPost, tasks+"/"+task.Id.String()+"/complete", nil)
	expectStatus(t, "concluir", res, body, http.StatusOK)
	mustJSON(t, body, &task)
	if task.Status != "done" || task.CompletedAt == nil {
		t.Fatalf("tarefa concluída: %+v", task)
	}
	res, body = c.do(http.MethodPost, tasks+"/"+task.Id.String()+"/complete", nil)
	expectStatus(t, "concluir de novo", res, body, http.StatusConflict)
	if got := exceptionKinds(t, c); got["task_overdue"] != 0 {
		t.Fatalf("tarefa concluída ainda pendente: %v", got)
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action = 'opportunity.task.complete' AND outcome = 'success'"); n != 1 {
		t.Fatalf("conclusão auditada: %d", n)
	}
	eng := s.newClient()
	eng.login(f.EngineerEmail, sellerPassword)
	res, body = eng.do(http.MethodGet, "/api/v1/commercial/exceptions", nil)
	expectStatus(t, "engenharia no painel", res, body, http.StatusForbidden)
}
