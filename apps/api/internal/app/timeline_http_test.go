package app_test

import (
	"net/http"
	"strings"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
)

// Timeline (ADR 0014): cada ação deixa seu evento automático, na ordem, junto com as atividades; colega não vê.
func TestTimelineRecordsEveryStep(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Timeline")
	c, opp := salesFlow(t, s, ten)
	oppPath := "/api/v1/opportunities/" + opp.Id.String()

	res, body := c.do(http.MethodPatch, oppPath, map[string]any{"version": opp.Version, "title": opp.Title, "stage": "qualified",
		"owner_membership_id": ten.SellerMember, "estimated_value_cents": nil, "next_action": nil, "next_action_due": nil, "lost_reason": nil})
	expectStatus(t, "qualificar", res, body, http.StatusOK)
	mustJSON(t, body, &opp)
	owner := s.newClient()
	owner.login(ten.OwnerEmail, ownerPassword)
	res, body = owner.do(http.MethodPatch, oppPath, map[string]any{"version": opp.Version, "title": opp.Title, "stage": "qualified",
		"owner_membership_id": ten.Seller2Member, "estimated_value_cents": nil, "next_action": nil, "next_action_due": nil, "lost_reason": nil})
	expectStatus(t, "transferir", res, body, http.StatusOK)
	mustJSON(t, body, &opp)
	res, body = owner.do(http.MethodPatch, oppPath, map[string]any{"version": opp.Version, "title": opp.Title, "stage": "qualified",
		"owner_membership_id": ten.SellerMember, "estimated_value_cents": nil, "next_action": nil, "next_action_due": nil, "lost_reason": nil})
	expectStatus(t, "devolver", res, body, http.StatusOK)

	res, body = c.do(http.MethodPost, oppPath+"/activities", map[string]any{"kind": "call", "body": "Ligação de apresentação"})
	expectStatus(t, "atividade", res, body, http.StatusCreated)
	res, body = c.do(http.MethodPost, oppPath+"/tasks", map[string]any{"title": "Pedir conta de luz"})
	expectStatus(t, "tarefa", res, body, http.StatusCreated)
	var task apitypes.Task
	mustJSON(t, body, &task)
	res, body = c.do(http.MethodPost, oppPath+"/tasks/"+task.Id.String()+"/complete", nil)
	expectStatus(t, "concluir tarefa", res, body, http.StatusOK)

	f := docFlow{t: t, s: s, c: c, opp: opp}
	doc := f.sendAndComplete(pdfSintetico("timeline"), "application/pdf")
	f.verify(doc, commercial.VerifyDocumentArgs{TenantID: ten.ID, ActorUserID: ten.SellerUser})

	_, body = c.do(http.MethodPost, oppPath+"/proposals", map[string]any{"title": "Proposta"})
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	c.do(http.MethodPut, v1, map[string]any{"revision": 1, "valid_until": validUntil(), "notes": nil,
		"lines": []map[string]any{{"description": "Kit", "quantity": "1", "unit": "un", "unit_price_cents": 100}}})
	res, body = c.do(http.MethodPost, v1+"/send", nil)
	expectStatus(t, "enviar", res, body, http.StatusOK)
	res, body = c.do(http.MethodPost, v1+"/accept", nil)
	expectStatus(t, "aceitar", res, body, http.StatusCreated)
	var prj apitypes.Project
	mustJSON(t, body, &prj)

	res, body = c.do(http.MethodGet, oppPath+"/timeline", nil)
	expectStatus(t, "timeline", res, body, http.StatusOK)
	var tl apitypes.TimelineList
	mustJSON(t, body, &tl)
	// Do mais antigo para o mais novo (a API devolve o mais recente primeiro).
	var got []string
	for i := len(tl.Items) - 1; i >= 0; i-- {
		it := tl.Items[i]
		entry := string(it.Source) + ":" + it.Kind
		if it.FromValue != nil || it.ToValue != nil {
			entry += "(" + deref(it.FromValue) + ">" + deref(it.ToValue) + ")"
		}
		if it.RefLabel != nil && (it.Kind == "proposal_sent" || it.Kind == "proposal_accepted" || it.Kind == "project_created") {
			entry += "[" + *it.RefLabel + "]"
		}
		got = append(got, entry)
	}
	want := []string{"event:created", "event:stage_changed(lead>qualified)", "event:owner_changed(>Vendedora 2 Solar Timeline)",
		"event:owner_changed(>Vendedor Solar Timeline)", "activity:call", "event:task_created", "event:task_completed",
		"event:document_added", "event:document_verified", "event:proposal_created", "event:proposal_sent[" + prop.Code + " v1]",
		"event:stage_changed(qualified>won)", "event:proposal_accepted[" + prop.Code + " v1]", "event:project_created[" + prj.Code + "]"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("timeline:\n%s\n\nesperava:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	other := s.newClient()
	other.login(ten.Seller2Email, sellerPassword)
	res, body = other.do(http.MethodGet, oppPath+"/timeline", nil)
	expectStatus(t, "colega", res, body, http.StatusNotFound)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
