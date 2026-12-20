package app_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/httpapi/apitypes"
)

// Foto enviada pela equipe no chamado do portal (ADR 0043).

func (pc portalCase) staffPhotosPath(ticket uuid.UUID) string {
	return "/api/v1/projects/" + pc.prjA.Id.String() + "/tickets/" + ticket.String() + "/photos"
}

// staffPhotoUpload pede o envio e manda o arquivo, sem concluir; devolve o id.
func (pc portalCase) staffPhotoUpload(t *testing.T, c *client, ticket uuid.UUID, name string, data []byte) uuid.UUID {
	t.Helper()
	res, body := c.do(http.MethodPost, pc.staffPhotosPath(ticket), map[string]any{"original_name": name, "content_type": "image/png", "size": len(data)})
	expectStatus(t, "equipe pede envio", res, body, http.StatusCreated)
	var in apitypes.TicketPhotoIntent
	mustJSON(t, body, &in)
	res, body = pc.s.newClient().rawPut(in.UploadUrl, "image/png", data)
	expectStatus(t, "equipe envia arquivo", res, body, http.StatusNoContent)
	return in.Id
}

func (pc portalCase) staffSendPhoto(t *testing.T, c *client, ticket uuid.UUID, name string, data []byte) uuid.UUID {
	t.Helper()
	id := pc.staffPhotoUpload(t, c, ticket, name, data)
	res, body := c.do(http.MethodPost, pc.staffPhotosPath(ticket)+"/"+id.String()+"/complete", map[string]any{"sha256": sumHex(data)})
	expectStatus(t, "equipe conclui", res, body, http.StatusOK)
	return id
}

func photoIs(t *testing.T, pc portalCase, id uuid.UUID, status string) bool {
	t.Helper()
	return ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM documents WHERE id = $1 AND status = $2", id, status) == 1
}

func TestStaffTicketPhoto(t *testing.T) {
	pc := newPortalCase(t, "Solar Foto Equipe")
	cust := pc.customerClient(t)
	tk := pc.openTicket(t, cust, "Inversor desligando")
	data := fotoSintetica("servico-feito")
	id := pc.staffSendPhoto(t, pc.owner, tk.Id, "servico-feito.png", data)
	pc.verifyPhoto(t, id)

	// A equipe e o cliente veem a foto como da empresa; o cliente baixa e os bytes conferem.
	if st := pc.staffTicket(t, tk.Id); len(st.Photos) != 1 || st.Photos[0].FromCustomer || st.Photos[0].Status != apitypes.TicketPhotoStatusAvailable {
		t.Fatalf("foto para a equipe: %+v", st.Photos)
	}
	l, raw := portalTicketList(t, cust)
	if len(l) != 1 || len(l[0].Photos) != 1 || l[0].Photos[0].FromCustomer || l[0].Photos[0].Id != id {
		t.Fatalf("foto para o cliente: %+v", l)
	}
	if strings.Contains(string(raw), pc.ten.OwnerMember.String()) || strings.Contains(string(raw), "Owner ") {
		t.Fatalf("o portal mostra quem enviou: %s", raw)
	}
	res, body := cust.do(http.MethodPost, photosPath(tk.Id)+"/"+id.String()+"/download-url", nil)
	expectStatus(t, "cliente pede link", res, body, http.StatusOK)
	var dl apitypes.DownloadUrl
	mustJSON(t, body, &dl)
	res, body = pc.s.newClient().do(http.MethodGet, dl.Url, nil)
	expectStatus(t, "cliente baixa", res, body, http.StatusOK)
	if !bytes.Equal(body, data) {
		t.Fatal("bytes da foto da equipe não conferem")
	}
	custB := pc.customerB(t)
	res, body = custB.do(http.MethodPost, photosPath(tk.Id)+"/"+id.String()+"/download-url", nil)
	expectStatus(t, "cliente B pede a foto", res, body, http.StatusNotFound)

	// Cada lado só conclui a própria foto: o outro recebe 404 e a foto continua como estava.
	mine := pc.staffPhotoUpload(t, pc.owner, tk.Id, "b.png", data)
	res, body = cust.do(http.MethodPost, photosPath(tk.Id)+"/"+mine.String()+"/complete", map[string]any{"sha256": strings.Repeat("0", 64)})
	expectStatus(t, "cliente conclui foto da equipe", res, body, http.StatusNotFound)
	if !photoIs(t, pc, mine, "uploaded") {
		t.Fatal("o cliente mexeu na foto da equipe")
	}
	res, body = photoIntent(cust, tk.Id, "c.png", "image/png", len(data))
	expectStatus(t, "cliente pede envio", res, body, http.StatusCreated)
	var in apitypes.TicketPhotoIntent
	mustJSON(t, body, &in)
	res, body = pc.s.newClient().rawPut(in.UploadUrl, "image/png", data)
	expectStatus(t, "cliente envia", res, body, http.StatusNoContent)
	res, body = pc.owner.do(http.MethodPost, pc.staffPhotosPath(tk.Id)+"/"+in.Id.String()+"/complete", map[string]any{"sha256": strings.Repeat("0", 64)})
	expectStatus(t, "equipe conclui foto do cliente", res, body, http.StatusNotFound)
	if !photoIs(t, pc, in.Id, "uploaded") {
		t.Fatal("a equipe mexeu na foto do cliente")
	}

	// Vagas separadas: a equipe chega a 5 (contando as em andamento) e o cliente ainda envia.
	for i := 0; i < 2; i++ {
		res, body = pc.owner.do(http.MethodPost, pc.staffPhotosPath(tk.Id), map[string]any{"original_name": "x.png", "content_type": "image/png", "size": 10})
		expectStatus(t, "equipe mais uma", res, body, http.StatusCreated)
	}
	dirty := []byte(strings.Replace(string(fotoSintetica("x")), pngBloco("IDAT", "x"), pngBloco("eXIf", "GPS -23.5")+pngBloco("IDAT", "x"), 1))
	bad := pc.staffSendPhoto(t, pc.owner, tk.Id, "com-gps.png", dirty)
	pc.verifyPhoto(t, bad)
	if !photoIs(t, pc, bad, "rejected") {
		t.Fatal("foto da equipe com localização não foi recusada")
	}
	res, body = pc.owner.do(http.MethodPost, pc.staffPhotosPath(tk.Id), map[string]any{"original_name": "y.png", "content_type": "image/png", "size": 10})
	expectStatus(t, "equipe com vaga liberada pela recusada", res, body, http.StatusCreated)
	res, body = pc.owner.do(http.MethodPost, pc.staffPhotosPath(tk.Id), map[string]any{"original_name": "z.png", "content_type": "image/png", "size": 10})
	expectProblem(t, "sexta da equipe", res, body, http.StatusConflict, "photo_limit")
	res, body = photoIntent(cust, tk.Id, "d.png", "image/png", 10)
	expectStatus(t, "cliente ainda tem vaga", res, body, http.StatusCreated)

	// Quem não pode: vendedor (sem chamados) → 403; técnico sem vínculo → 404.
	seller := pc.s.newClient()
	seller.login(pc.ten.SellerEmail, sellerPassword)
	res, body = seller.do(http.MethodPost, pc.staffPhotosPath(tk.Id), map[string]any{"original_name": "s.png", "content_type": "image/png", "size": 10})
	expectStatus(t, "vendedor envia", res, body, http.StatusForbidden)
	grantSystemRole(t, pc.ten, pc.ten.Seller2Member.String(), "internal_technician")
	tech := pc.s.newClient()
	tech.login(pc.ten.Seller2Email, sellerPassword)
	res, body = tech.do(http.MethodPost, pc.staffPhotosPath(tk.Id), map[string]any{"original_name": "s.png", "content_type": "image/png", "size": 10})
	expectStatus(t, "técnico sem vínculo envia", res, body, http.StatusNotFound)

	// Chamado que não veio do portal e chamado resolvido não recebem foto da equipe.
	res, body = pc.owner.do(http.MethodPost, "/api/v1/projects/"+pc.prjA.Id.String()+"/tickets", map[string]any{"title": "Por telefone",
		"description": "x", "opened_via": "phone", "priority": "low", "asset_id": nil, "next_action": "Ligar", "next_action_due": "2030-01-01"})
	expectStatus(t, "chamado por telefone", res, body, http.StatusCreated)
	var phone apitypes.Ticket
	mustJSON(t, body, &phone)
	res, body = pc.owner.do(http.MethodPost, pc.staffPhotosPath(phone.Id), map[string]any{"original_name": "p.png", "content_type": "image/png", "size": 10})
	expectProblem(t, "foto em chamado por telefone", res, body, http.StatusConflict, "ticket_not_portal")
	tk2 := pc.openTicket(t, cust, "Medidor")
	pc.resolveTicket(t, tk2.Id)
	res, body = pc.owner.do(http.MethodPost, pc.staffPhotosPath(tk2.Id), map[string]any{"original_name": "r.png", "content_type": "image/png", "size": 10})
	expectProblem(t, "foto em resolvido", res, body, http.StatusConflict, "ticket_not_active")
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM audit_events WHERE resource_id = $1 AND action IN ('project.ticket.photo_intent', 'project.ticket.photo')", id); n != 2 {
		t.Fatalf("auditoria da foto da equipe: %d", n)
	}
}

// O banco também confere a foto da equipe: chamado do portal, ativo e da mesma oportunidade.
func TestStaffTicketPhotoDatabaseGuards(t *testing.T) {
	pc := newPortalCase(t, "Solar Foto Equipe Banco")
	cust := pc.customerClient(t)
	active := pc.openTicket(t, cust, "Ativo")
	resolved := pc.openTicket(t, cust, "Resolvido")
	pc.resolveTicket(t, resolved.Id)
	res, body := pc.owner.do(http.MethodPost, "/api/v1/projects/"+pc.prjA.Id.String()+"/tickets", map[string]any{"title": "Por telefone",
		"description": "x", "opened_via": "phone", "priority": "low", "asset_id": nil, "next_action": "Ligar", "next_action_due": "2030-01-01"})
	expectStatus(t, "chamado por telefone", res, body, http.StatusCreated)
	var phone apitypes.Ticket
	mustJSON(t, body, &phone)
	ctx := context.Background()
	ins := func(ticket uuid.UUID, opp any) error {
		t.Helper()
		tx, err := env.AppPool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true)", pc.ten.ID.String(), pc.ten.OwnerUser.String()); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `WITH n AS (SELECT gen_random_uuid() AS id)
		  INSERT INTO documents (id, tenant_id, opportunity_id, kind, original_name, content_type, declared_size, storage_key,
		    uploaded_by_membership_id, upload_expires_at, ticket_id)
		  SELECT n.id, $1, $2, 'ticket_photo', 'x', 'image/png', 1, $1::uuid::text || '/' || n.id::text, $3, now() + interval '1 minute', $4 FROM n`,
			pc.ten.ID, opp, pc.ten.OwnerMember, ticket)
		return err
	}
	if err := ins(active.Id, pc.docA.OpportunityId); err != nil {
		t.Fatalf("foto válida da equipe recusada: %v", err)
	}
	for what, err := range map[string]error{
		"chamado resolvido":      ins(resolved.Id, pc.docA.OpportunityId),
		"chamado fora do portal": ins(phone.Id, pc.docA.OpportunityId),
		"outra oportunidade":     ins(active.Id, pc.docB.OpportunityId),
	} {
		if err == nil || !strings.Contains(err.Error(), "não confere") {
			t.Errorf("%s: esperava recusa do banco, veio %v", what, err)
		}
	}
}
