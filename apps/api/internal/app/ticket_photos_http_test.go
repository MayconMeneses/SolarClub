package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
	"integradoras/api/internal/platform/storage"
)

// Fotos do chamado do portal (ADR 0033): caminho completo, isolamento, limites, revogação e regras do banco.

func photosPath(ticket uuid.UUID) string {
	return "/api/v1/portal/tickets/" + ticket.String() + "/photos"
}

func photoIntent(c *client, ticket uuid.UUID, name, contentType string, size int) (*http.Response, []byte) {
	return c.do(http.MethodPost, photosPath(ticket), map[string]any{"original_name": name, "content_type": contentType, "size": size})
}

// fotoSintetica é um PNG bem formado, sem metadados; extra entra na área da imagem.
func fotoSintetica(extra string) []byte {
	return []byte("\x89PNG\r\n\x1a\n" + pngBloco("IHDR", "sintetico") + pngBloco("IDAT", extra) + pngBloco("IEND", ""))
}

func pngBloco(kind, body string) string {
	return string(binary.BigEndian.AppendUint32(nil, uint32(len(body)))) + kind + body + "crc."
}

func sumHex(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// sendPhoto leva a foto até a quarentena (sem verificar) e devolve o id.
func (pc portalCase) sendPhoto(t *testing.T, cust *client, ticket uuid.UUID, data []byte) uuid.UUID {
	t.Helper()
	res, body := photoIntent(cust, ticket, "inversor.png", "image/png", len(data))
	expectStatus(t, "pedir envio da foto", res, body, http.StatusCreated)
	var in apitypes.TicketPhotoIntent
	mustJSON(t, body, &in)
	res, body = pc.s.newClient().rawPut(in.UploadUrl, "image/png", data)
	expectStatus(t, "enviar foto", res, body, http.StatusNoContent)
	res, body = cust.do(http.MethodPost, photosPath(ticket)+"/"+in.Id.String()+"/complete", map[string]any{"sha256": sumHex(data)})
	expectStatus(t, "concluir foto", res, body, http.StatusOK)
	return in.Id
}

func (pc portalCase) verifyPhoto(t *testing.T, id uuid.UUID) {
	t.Helper()
	if err := commercial.VerifyDocument(context.Background(), env.AppPool, pc.s.docs, commercial.VerifyDocumentArgs{
		TenantID: pc.ten.ID, DocumentID: id, ActorUserID: pc.ten.OwnerUser}); err != nil {
		t.Fatal(err)
	}
}

func (pc portalCase) customerB(t *testing.T) *client {
	t.Helper()
	_, token := pc.invite(t, pc.custB.Id)
	email := "portal-b-" + uuid.NewString()[:8] + "@exemplo.test"
	res, body := pc.redeem(token, email)
	expectStatus(t, "resgate B", res, body, http.StatusCreated)
	c := pc.s.newClient()
	c.login(email, portalPassword)
	return c
}

func (pc portalCase) staffPhotoURL(ticket, photo uuid.UUID) string {
	return "/api/v1/projects/" + pc.prjA.Id.String() + "/tickets/" + ticket.String() + "/photos/" + photo.String() + "/download-url"
}

func TestTicketPhotoFullPath(t *testing.T) {
	pc := newPortalCase(t, "Solar Foto Caminho")
	cust := pc.customerClient(t)
	tk := pc.openTicket(t, cust, "Com foto")
	data := fotoSintetica("inversor")
	id := pc.sendPhoto(t, cust, tk.Id, data)
	own := photosPath(tk.Id) + "/" + id.String() + "/download-url"

	// Em verificação: aparece para os dois, mas ninguém baixa.
	l, _ := portalTicketList(t, cust)
	if len(l[0].Photos) != 1 || l[0].Photos[0].Status != apitypes.TicketPhotoStatusProcessing {
		t.Fatalf("foto em verificação: %+v", l[0].Photos)
	}
	res, body := cust.do(http.MethodPost, own, nil)
	expectProblem(t, "cliente antes da verificação", res, body, http.StatusConflict, "document_not_ready")
	res, body = pc.owner.do(http.MethodPost, pc.staffPhotoURL(tk.Id, id), nil)
	expectProblem(t, "equipe antes da verificação", res, body, http.StatusConflict, "document_not_ready")

	pc.verifyPhoto(t, id)
	if st := pc.staffTicket(t, tk.Id); len(st.Photos) != 1 || st.Photos[0].Status != apitypes.TicketPhotoStatusAvailable {
		t.Fatalf("foto para a equipe: %+v", st.Photos)
	}
	for who, x := range map[string]struct {
		c    *client
		path string
	}{"cliente": {cust, own}, "equipe": {pc.owner, pc.staffPhotoURL(tk.Id, id)}} {
		res, body = x.c.do(http.MethodPost, x.path, nil)
		expectStatus(t, who+" pede o link", res, body, http.StatusOK)
		var dl apitypes.DownloadUrl
		mustJSON(t, body, &dl)
		res, body = pc.s.newClient().do(http.MethodGet, dl.Url, nil)
		expectStatus(t, who+" baixa", res, body, http.StatusOK)
		if !bytes.Equal(body, data) || res.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment;") {
			t.Fatalf("%s baixou: %v", who, res.Header)
		}
	}

	// Foto do chamado não entra nos documentos comerciais, nem no histórico da venda, nem pode ser publicada.
	opp := pc.docA.OpportunityId.String()
	for _, path := range []string{"/api/v1/opportunities/" + opp + "/documents", "/api/v1/projects/" + pc.prjA.Id.String() + "/documents",
		"/api/v1/opportunities/" + opp + "/timeline"} {
		res, body = pc.owner.do(http.MethodGet, path, nil)
		expectStatus(t, path, res, body, http.StatusOK)
		if strings.Contains(string(body), "inversor.png") || strings.Contains(string(body), id.String()) {
			t.Fatalf("a foto apareceu em %s: %s", path, body)
		}
	}
	doc := "/api/v1/documents/" + id.String()
	res, body = pc.owner.do(http.MethodPut, doc+"/customer-publication", nil)
	expectStatus(t, "publicar a foto", res, body, http.StatusNotFound)
	res, body = pc.owner.do(http.MethodPost, doc+"/download-url", nil)
	expectStatus(t, "baixar como documento", res, body, http.StatusNotFound)
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM audit_events WHERE resource_id = $1 AND action IN ('customer.portal.ticket.photo_intent', 'customer.portal.ticket.photo', 'customer.portal.ticket.photo_url', 'project.ticket.photo_url')", id); n != 4 {
		t.Fatalf("auditoria da foto: %d", n)
	}
}

// Gate crítico: nem o outro cliente, nem outra empresa, nem papel sem chamado chega à foto.
func TestTicketPhotoIsolation(t *testing.T) {
	pc := newPortalCase(t, "Solar Foto Isolada")
	custA, custB := pc.customerClient(t), pc.customerB(t)
	tk := pc.openTicket(t, custA, "Do A")
	data := fotoSintetica("a")
	id := pc.sendPhoto(t, custA, tk.Id, data)
	pc.verifyPhoto(t, id)

	res, body := photoIntent(custB, tk.Id, "x.png", "image/png", 10)
	expectStatus(t, "B envia no chamado de A", res, body, http.StatusNotFound)
	one := photosPath(tk.Id) + "/" + id.String()
	res, body = custB.do(http.MethodPost, one+"/download-url", nil)
	expectStatus(t, "B baixa de A", res, body, http.StatusNotFound)
	res, body = custB.do(http.MethodPost, one+"/complete", map[string]any{"sha256": sumHex(data)})
	expectStatus(t, "B conclui de A", res, body, http.StatusNotFound)

	// Foto pedida por outro chamado do mesmo cliente também não serve.
	other := pc.openTicket(t, custA, "Outro do A")
	res, body = custA.do(http.MethodPost, photosPath(other.Id)+"/"+id.String()+"/download-url", nil)
	expectStatus(t, "foto por outro chamado", res, body, http.StatusNotFound)
	res, body = pc.owner.do(http.MethodPost, pc.staffPhotoURL(other.Id, id), nil)
	expectStatus(t, "equipe por outro chamado", res, body, http.StatusNotFound)

	ten2 := newTenant(t, "Solar Foto Vizinha")
	stranger := pc.s.newClient()
	stranger.login(ten2.OwnerEmail, ownerPassword)
	res, body = stranger.do(http.MethodPost, pc.staffPhotoURL(tk.Id, id), nil)
	expectStatus(t, "outra empresa", res, body, http.StatusNotFound)
	seller := pc.s.newClient()
	seller.login(pc.ten.SellerEmail, sellerPassword)
	res, body = seller.do(http.MethodPost, pc.staffPhotoURL(tk.Id, id), nil)
	if res.StatusCode != http.StatusForbidden && res.StatusCode != http.StatusNotFound {
		t.Fatalf("vendedor: %d %s", res.StatusCode, body)
	}
}

// Links param de valer quando a conta perde o acesso, e cada link só serve para o seu fim.
func TestTicketPhotoLinksAreRevalidated(t *testing.T) {
	pc := newPortalCase(t, "Solar Foto Links")
	cust := pc.customerClient(t)
	tk := pc.openTicket(t, cust, "Links")
	data := fotoSintetica("links")
	id := pc.sendPhoto(t, cust, tk.Id, data)
	pc.verifyPhoto(t, id)
	url := func(c *client, path string) string {
		res, body := c.do(http.MethodPost, path, nil)
		expectStatus(t, "link", res, body, http.StatusOK)
		var dl apitypes.DownloadUrl
		mustJSON(t, body, &dl)
		return dl.Url
	}
	custURL := url(cust, photosPath(tk.Id)+"/"+id.String()+"/download-url")
	staffURL := url(pc.owner, pc.staffPhotoURL(tk.Id, id))
	res, body := photoIntent(cust, tk.Id, "b.png", "image/png", len(data))
	expectStatus(t, "segunda foto", res, body, http.StatusCreated)
	var in apitypes.TicketPhotoIntent
	mustJSON(t, body, &in)
	res, _ = pc.s.newClient().do(http.MethodGet, strings.Replace(in.UploadUrl, "/uploads/", "/downloads/", 1), nil)
	expectStatus(t, "link de envio usado para baixar", res, nil, http.StatusForbidden)

	err := pgx.BeginFunc(context.Background(), env.AppPool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), "SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true)", pc.ten.ID.String(), pc.ten.OwnerUser.String()); err != nil {
			return err
		}
		_, err := tx.Exec(context.Background(), "UPDATE tenant_memberships SET status = 'revoked' WHERE tenant_id = $1", pc.ten.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for who, u := range map[string]string{"cliente": custURL, "equipe": staffURL} {
		res, body = pc.s.newClient().do(http.MethodGet, u, nil)
		expectProblem(t, who+" revogado baixa", res, body, http.StatusForbidden, "invalid_link")
	}
	res, body = pc.s.newClient().rawPut(in.UploadUrl, "image/png", data)
	expectProblem(t, "cliente revogado envia", res, body, http.StatusForbidden, "invalid_link")
}

func TestTicketPhotoLimitsAndRejection(t *testing.T) {
	pc := newPortalCase(t, "Solar Foto Limites")
	cust := pc.customerClient(t)
	tk := pc.openTicket(t, cust, "Limites")
	for _, bad := range []struct {
		field, ct string
		size      int
	}{{"content_type", "application/pdf", 10}, {"content_type", "image/svg+xml", 10}, {"size", "image/png", 11 << 20}} {
		res, body := photoIntent(cust, tk.Id, "x.png", bad.ct, bad.size)
		if res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s/%d: %d %s", bad.ct, bad.size, res.StatusCode, body)
		}
	}
	// Checksum diferente recusa; arquivo que não é imagem é recusado na verificação. Recusada não ocupa vaga.
	data := fotoSintetica("z")
	res, body := photoIntent(cust, tk.Id, "x.png", "image/png", len(data))
	expectStatus(t, "pedir", res, body, http.StatusCreated)
	var in apitypes.TicketPhotoIntent
	mustJSON(t, body, &in)
	complete := photosPath(tk.Id) + "/" + in.Id.String() + "/complete"
	res, body = cust.do(http.MethodPost, complete, map[string]any{"sha256": sumHex(data)})
	expectProblem(t, "concluir sem enviar", res, body, http.StatusConflict, "upload_missing")
	pc.s.newClient().rawPut(in.UploadUrl, "image/png", data)
	res, body = cust.do(http.MethodPost, complete, map[string]any{"sha256": sumHex([]byte("outro"))})
	expectProblem(t, "checksum", res, body, http.StatusUnprocessableEntity, "checksum_mismatch")

	fake := pc.sendPhoto(t, cust, tk.Id, []byte("<html><script>alert(1)</script></html>"))
	pc.verifyPhoto(t, fake)
	l, _ := portalTicketList(t, cust)
	if n := len(l[0].Photos); n != 2 || l[0].Photos[1].Status != apitypes.TicketPhotoStatusRejected {
		t.Fatalf("recusadas: %+v", l[0].Photos)
	}
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM opportunity_events WHERE ref_id = $1", fake); n != 0 {
		t.Fatal("foto recusada entrou no histórico comercial")
	}
	for i := 0; i < 5; i++ {
		pc.sendPhoto(t, cust, tk.Id, data)
	}
	res, body = photoIntent(cust, tk.Id, "sexta.png", "image/png", 10)
	expectProblem(t, "sexta foto", res, body, http.StatusConflict, "photo_limit")

	// Chamado resolvido não recebe foto.
	done := pc.openTicket(t, cust, "Resolvido")
	res, body = pc.owner.do(http.MethodPut, "/api/v1/projects/"+pc.prjA.Id.String()+"/tickets/"+done.Id.String()+"/assignee",
		map[string]any{"version": 1, "membership_id": pc.ten.OwnerMember})
	expectStatus(t, "atribuir", res, body, http.StatusOK)
	res, body = pc.patchTicket(pc.staffTicket(t, done.Id), map[string]any{"status": "resolved", "resolution": "ok", "next_action": nil, "next_action_due": nil})
	expectStatus(t, "resolver", res, body, http.StatusOK)
	res, body = photoIntent(cust, done.Id, "x.png", "image/png", 10)
	expectProblem(t, "foto em resolvido", res, body, http.StatusConflict, "ticket_not_active")
}

// As regras valem também por SQL, com o papel da aplicação.
func TestTicketPhotoDatabaseGuards(t *testing.T) {
	pc := newPortalCase(t, "Solar Foto Banco")
	cust := pc.customerClient(t)
	pc.customerB(t)
	tk := pc.openTicket(t, cust, "Guarda")
	ctx := context.Background()
	run := func(sql string, args ...any) error {
		t.Helper()
		tx, err := env.AppPool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true)", pc.ten.ID.String(), pc.ten.OwnerUser.String()); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, sql, args...)
		return err
	}
	ins := func(kind, ct, ticket, member string) error {
		return run(`WITH n AS (SELECT gen_random_uuid() AS id)
		  INSERT INTO documents (id, tenant_id, opportunity_id, kind, original_name, content_type, declared_size, storage_key,
		    uploaded_by_membership_id, upload_expires_at, ticket_id)
		  SELECT n.id, $1, $2, $3, 'x', $4, 1, $1::uuid::text || '/' || n.id::text, (`+member+`), now() + interval '1 minute', `+ticket+` FROM n`,
			pc.ten.ID, pc.docA.OpportunityId, kind, ct)
	}
	id := "'" + tk.Id.String() + "'::uuid"
	acct := func(c uuid.UUID) string {
		return "SELECT membership_id FROM customer_portal_accounts WHERE customer_id = '" + c.String() + "'"
	}
	owner := "SELECT '" + pc.ten.OwnerMember.String() + "'::uuid"
	if err := ins("ticket_photo", "image/png", id, acct(pc.custA.Id)); err != nil {
		t.Errorf("foto válida recusada: %v", err)
	}
	// Desde a ADR 0043 a equipe também envia foto no chamado ativo do portal (os casos recusados estão em
	// TestStaffTicketPhotoDatabaseGuards).
	if err := ins("ticket_photo", "image/png", id, owner); err != nil {
		t.Errorf("foto da equipe recusada: %v", err)
	}
	for what, x := range map[string]struct {
		err  error
		text string
	}{
		"cliente com documento comum": {ins("contract", "image/png", "NULL", acct(pc.custA.Id)), "conta de portal"},
		"cliente B no chamado de A":   {ins("ticket_photo", "image/png", id, acct(pc.custB.Id)), "não confere"},
		"pdf no chamado":              {ins("ticket_photo", "application/pdf", id, acct(pc.custA.Id)), "documents_ticket_image_ck"},
		"tipo trocado":                {ins("site_photo", "image/png", id, acct(pc.custA.Id)), "documents_ticket_ck"},
	} {
		if x.err == nil || !strings.Contains(x.err.Error(), x.text) {
			t.Errorf("%s: esperava %q, veio %v", what, x.text, x.err)
		}
	}
	data := fotoSintetica("g")
	photo := pc.sendPhoto(t, cust, tk.Id, data)
	if err := run("UPDATE documents SET ticket_id = NULL, kind = 'other', status = 'verified', verified_at = now() WHERE id = $1", photo); err == nil {
		t.Error("foto virou documento comum")
	}
}

// Gate crítico: foto com localização, mandada por fora da tela, é recusada e o arquivo é apagado (ADR 0034).
func TestTicketPhotoWithLocationIsRefused(t *testing.T) {
	pc := newPortalCase(t, "Solar Foto Local")
	cust := pc.customerClient(t)
	tk := pc.openTicket(t, cust, "Local")
	clean := string(fotoSintetica("x"))
	data := []byte(strings.Replace(clean, pngBloco("IDAT", "x"), pngBloco("eXIf", "GPS -23.5")+pngBloco("IDAT", "x"), 1))
	id := pc.sendPhoto(t, cust, tk.Id, data)
	pc.verifyPhoto(t, id)
	l, _ := portalTicketList(t, cust)
	if len(l[0].Photos) != 1 || l[0].Photos[0].Status != apitypes.TicketPhotoStatusRejected {
		t.Fatalf("esperava recusada: %+v", l[0].Photos)
	}
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM documents WHERE id = $1 AND reject_reason = 'image_metadata'", id); n != 1 {
		t.Fatal("motivo da recusa")
	}
	if f, err := pc.s.docs.Store.Open(context.Background(), storage.Key(pc.ten.ID, id)); err == nil {
		f.Close()
		t.Fatal("o arquivo com localização continua guardado")
	}
}

// O mesmo vale para as fotos enviadas pela equipe, de qualquer tipo de documento (ADR 0036): foto da vistoria, conta
// de luz ou contrato fotografados. PDF não muda.
func TestSurveyPhotoWithLocationIsRefused(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Vistoria Local")
	seller, prj := sellAndAccept(t, s, ten)
	clean := fotoSintetica("x")
	dirty := []byte(strings.Replace(string(clean), pngBloco("IDAT", "x"), pngBloco("eXIf", "GPS -23.5")+pngBloco("IDAT", "x"), 1))
	for _, x := range []struct {
		kind, ct, status, reason string
		data                     []byte
	}{
		{"site_photo", "image/png", "verified", "", clean},
		{"site_photo", "image/png", "rejected", "image_metadata", dirty},
		{"site_photo", "application/pdf", "verified", "", pdfSintetico("foto")},
		{"energy_bill", "image/png", "rejected", "image_metadata", dirty},
		{"contract", "image/png", "rejected", "image_metadata", dirty},
		{"other", "image/png", "rejected", "image_metadata", dirty},
		{"energy_bill", "image/png", "verified", "", clean},
		{"contract", "application/pdf", "verified", "", pdfSintetico("contrato")},
	} {
		d := docFlow{t: t, s: s, c: seller, opp: apitypes.Opportunity{Id: prj.OpportunityId}, kind: x.kind}.sendAndComplete(x.data, x.ct)
		if err := commercial.VerifyDocument(context.Background(), env.AppPool, s.docs, commercial.VerifyDocumentArgs{
			TenantID: ten.ID, DocumentID: d.Id, ActorUserID: ten.OwnerUser}); err != nil {
			t.Fatal(err)
		}
		if n := ownerQueryInt(t, ten.ID, "SELECT count(*) FROM documents WHERE id = $1 AND status = $2 AND coalesce(reject_reason, '') = $3", d.Id, x.status, x.reason); n != 1 {
			t.Errorf("%s %s: esperava %s %s", x.kind, x.ct, x.status, x.reason)
		}
		f, err := s.docs.Store.Open(context.Background(), storage.Key(ten.ID, d.Id))
		if err == nil {
			f.Close()
		}
		if kept := err == nil; kept != (x.status == "verified") {
			t.Errorf("%s %s: arquivo guardado = %v", x.kind, x.ct, kept)
		}
	}
}
