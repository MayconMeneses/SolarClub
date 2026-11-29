package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
)

// pdfSintetico gera um PDF mínimo, sem dado real (nunca uma conta de luz de verdade).
func pdfSintetico(extra string) []byte {
	return []byte("%PDF-1.4\n% documento sintetico de teste\n" + extra + "\n%%EOF\n")
}

// rawPut envia o arquivo para o link de envio, sem sessão (o link é a credencial).
func (c *client) rawPut(path, contentType string, body []byte) (*http.Response, []byte) {
	c.s.t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPut, c.s.origin+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Origin", c.s.origin)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	return c.send(req)
}

type docFlow struct {
	t    *testing.T
	s    *server
	c    *client
	opp  apitypes.Opportunity
	kind string // vazio → energy_bill
}

func (f docFlow) intent(name, contentType string, size int) (*http.Response, apitypes.UploadIntent, []byte) {
	f.t.Helper()
	res, body := f.c.do(http.MethodPost, "/api/v1/opportunities/"+f.opp.Id.String()+"/documents/upload-intents",
		map[string]any{"kind": f.docKind(), "original_name": name, "content_type": contentType, "size": size})
	var in apitypes.UploadIntent
	if res.StatusCode == http.StatusCreated {
		mustJSON(f.t, body, &in)
	}
	return res, in, body
}

func (f docFlow) docKind() string {
	if f.kind == "" {
		return "energy_bill"
	}
	return f.kind
}

// sendAndComplete faz o caminho feliz até a quarentena e devolve o documento.
func (f docFlow) sendAndComplete(data []byte, contentType string) apitypes.Document {
	f.t.Helper()
	res, in, body := f.intent("arquivo.pdf", contentType, len(data))
	expectStatus(f.t, "intenção", res, body, http.StatusCreated)
	res, body = f.s.newClient().rawPut(in.UploadUrl, contentType, data)
	expectStatus(f.t, "envio", res, body, http.StatusNoContent)
	sum := sha256.Sum256(data)
	res, body = f.c.do(http.MethodPost, "/api/v1/documents/"+in.Document.Id.String()+"/complete", map[string]any{"sha256": hex.EncodeToString(sum[:])})
	expectStatus(f.t, "concluir", res, body, http.StatusOK)
	var d apitypes.Document
	mustJSON(f.t, body, &d)
	return d
}

func (f docFlow) verify(f2 apitypes.Document, tenantUser commercial.VerifyDocumentArgs) {
	f.t.Helper()
	tenantUser.DocumentID = f2.Id
	if err := commercial.VerifyDocument(context.Background(), env.AppPool, f.s.docs, tenantUser); err != nil {
		f.t.Fatalf("verificar: %v", err)
	}
}

// Fluxo da Especificação §9.3 com o armazenamento local (ADR 0013): intenção, envio com link de uso único,
// conclusão com checksum, quarentena, verificação (como o worker faria), download curto e auditado, e o gate do
// Release 1: o projeto mostra os documentos da oportunidade.
func TestDocumentUploadVerifyDownload(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Documentos")
	c, opp := salesFlow(t, s, ten)
	f := docFlow{t: t, s: s, c: c, opp: opp}
	data := pdfSintetico("conta de luz sintetica")

	res, _, body := f.intent("x.svg", "image/svg+xml", 10)
	expectStatus(t, "SVG recusado", res, body, http.StatusUnprocessableEntity)
	res, _, body = f.intent("grande.pdf", "application/pdf", 2<<20)
	expectStatus(t, "acima do limite", res, body, http.StatusUnprocessableEntity)
	res, in, body := f.intent(`..\..\pasta/conta de luz.pdf`, "application/pdf", len(data))
	expectStatus(t, "intenção", res, body, http.StatusCreated)
	if in.Document.OriginalName != "conta de luz.pdf" || in.Document.Status != "pending" {
		t.Fatalf("nome não saneado ou estado errado: %+v", in.Document)
	}
	up := s.newClient()
	res, body = up.rawPut(in.UploadUrl, "image/png", data)
	expectStatus(t, "tipo diferente do declarado", res, body, http.StatusUnsupportedMediaType)
	res, body = up.rawPut(in.UploadUrl, "application/pdf", append(data, 'x'))
	expectStatus(t, "maior que o declarado", res, body, http.StatusRequestEntityTooLarge)
	res, body = up.rawPut(in.UploadUrl[:len(in.UploadUrl)-2]+"AA", "application/pdf", data)
	expectStatus(t, "link adulterado", res, body, http.StatusForbidden)
	res, body = up.rawPut(in.UploadUrl, "application/pdf", data)
	expectStatus(t, "envio", res, body, http.StatusNoContent)
	res, body = up.rawPut(in.UploadUrl, "application/pdf", data)
	expectStatus(t, "segundo envio no mesmo link", res, body, http.StatusConflict)

	docPath := "/api/v1/documents/" + in.Document.Id.String()
	res, body = c.do(http.MethodPost, docPath+"/download-url", nil)
	expectStatus(t, "download antes de concluir", res, body, http.StatusConflict)
	sum := sha256.Sum256(data)
	res, body = c.do(http.MethodPost, docPath+"/complete", map[string]any{"sha256": hex.EncodeToString(sum[:])})
	expectStatus(t, "concluir", res, body, http.StatusOK)
	var doc apitypes.Document
	mustJSON(t, body, &doc)
	if doc.Status != "quarantined" {
		t.Fatalf("depois de concluir: %+v", doc)
	}
	if n := ownerQueryInt(t, ten.ID, "SELECT count(*) FROM river.river_job WHERE kind = 'document.verify'"); n < 1 {
		t.Fatalf("job de verificação não enfileirado na mesma transação")
	}
	res, body = c.do(http.MethodPost, docPath+"/download-url", nil)
	expectStatus(t, "download em quarentena", res, body, http.StatusConflict)

	args := commercial.VerifyDocumentArgs{TenantID: ten.ID, ActorUserID: ten.SellerUser}
	f.verify(doc, args)
	f.verify(doc, args) // idempotente
	res, body = c.do(http.MethodPost, docPath+"/download-url", nil)
	expectStatus(t, "pedir download", res, body, http.StatusOK)
	var dl apitypes.DownloadUrl
	mustJSON(t, body, &dl)
	res, body = s.newClient().do(http.MethodGet, dl.Url, nil)
	expectStatus(t, "baixar", res, body, http.StatusOK)
	if !bytes.Equal(body, data) || res.Header.Get("Content-Type") != "application/pdf" || res.Header.Get("Cache-Control") != "no-store" ||
		res.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment;") {
		t.Fatalf("download: %v %q", res.Header, body)
	}
	res, body = s.newClient().do(http.MethodGet, strings.Replace(dl.Url, "/downloads/", "/uploads/", 1), nil)
	if res.StatusCode == http.StatusOK {
		t.Fatalf("link de download aceito como envio: %s", body)
	}
	if n := ownerQueryInt(t, ten.ID, "SELECT count(*) FROM audit_events WHERE action IN ('document.file.download_url', 'document.file.verify', 'document.file.upload')"); n != 3 {
		t.Fatalf("auditoria (envio, verificação, link de download): %d", n)
	}
	// Links são credenciais: nunca no log.
	logs := s.logs.String()
	for _, secret := range []string{in.UploadUrl[len("/api/v1/storage/uploads/"):], dl.Url[len("/api/v1/storage/downloads/"):]} {
		if strings.Contains(logs, secret) {
			t.Fatal("link assinado apareceu no log")
		}
	}

	// Alcance: colega 404, engenharia 403.
	other := s.newClient()
	other.login(ten.Seller2Email, sellerPassword)
	res, body = other.do(http.MethodGet, "/api/v1/opportunities/"+opp.Id.String()+"/documents", nil)
	expectStatus(t, "colega lista", res, body, http.StatusNotFound)
	res, body = other.do(http.MethodPost, docPath+"/download-url", nil)
	expectStatus(t, "colega pede download", res, body, http.StatusNotFound)
	eng := s.newClient()
	eng.login(ten.EngineerEmail, sellerPassword)
	res, body = eng.do(http.MethodGet, "/api/v1/opportunities/"+opp.Id.String()+"/documents", nil)
	expectStatus(t, "engenharia lista", res, body, http.StatusForbidden)

	// Checksum errado: documento recusado e registrado.
	res, in2, body := f.intent("b.pdf", "application/pdf", len(data))
	expectStatus(t, "intenção 2", res, body, http.StatusCreated)
	res, body = up.rawPut(in2.UploadUrl, "application/pdf", data)
	expectStatus(t, "envio 2", res, body, http.StatusNoContent)
	res, body = c.do(http.MethodPost, "/api/v1/documents/"+in2.Document.Id.String()+"/complete", map[string]any{"sha256": strings.Repeat("0", 64)})
	expectStatus(t, "checksum errado", res, body, http.StatusUnprocessableEntity)

	// Recusas na verificação: assinatura de teste de malware e tipo real diferente do declarado.
	eicar := f.sendAndComplete(pdfSintetico(`X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`), "application/pdf")
	f.verify(eicar, args)
	fake := f.sendAndComplete([]byte("<html><script>alert(1)</script></html>"), "application/pdf")
	f.verify(fake, args)

	var list apitypes.DocumentList
	res, body = c.do(http.MethodGet, "/api/v1/opportunities/"+opp.Id.String()+"/documents", nil)
	mustJSON(t, body, &list)
	got := map[string]string{}
	for _, d := range list.Items {
		reason := ""
		if d.RejectReason != nil {
			reason = *d.RejectReason
		}
		got[d.Id.String()] = string(d.Status) + ":" + reason
	}
	want := map[string]string{doc.Id.String(): "verified:", in2.Document.Id.String(): "rejected:checksum_mismatch",
		eicar.Id.String(): "rejected:malware_test_signature", fake.Id.String(): "rejected:type_mismatch"}
	for id, w := range want {
		if got[id] != w {
			t.Fatalf("estados: %v, esperava %v", got, want)
		}
	}
	res, _ = s.newClient().rawPut("/api/v1/storage/uploads/"+strings.Repeat("A", 80), "application/pdf", data)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("link inventado: %d", res.StatusCode)
	}
	_ = io.Discard
}

// Gate do Release 1: depois do aceite, o projeto mostra os documentos da oportunidade (H20, referência).
func TestProjectShowsOpportunityDocuments(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	ten := newTenant(t, "Solar Gate Documentos")
	c, opp := salesFlow(t, s, ten)
	f := docFlow{t: t, s: s, c: c, opp: opp}
	doc := f.sendAndComplete(pdfSintetico("projeto eletrico sintetico"), "application/pdf")
	f.verify(doc, commercial.VerifyDocumentArgs{TenantID: ten.ID, ActorUserID: ten.SellerUser})

	_, body := c.do(http.MethodPost, "/api/v1/opportunities/"+opp.Id.String()+"/proposals", map[string]any{"title": "P"})
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	c.do(http.MethodPut, v1, map[string]any{"revision": 1, "valid_until": validUntil(), "notes": nil,
		"lines": []map[string]any{{"description": "Kit", "quantity": "1", "unit": "un", "unit_price_cents": 100}}})
	c.do(http.MethodPost, v1+"/send", nil)
	res, body := c.do(http.MethodPost, v1+"/accept", nil)
	expectStatus(t, "aceite", res, body, http.StatusCreated)
	var prj apitypes.Project
	mustJSON(t, body, &prj)
	var list apitypes.DocumentList
	res, body = c.do(http.MethodGet, "/api/v1/projects/"+prj.Id.String()+"/documents", nil)
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 1 || list.Items[0].Id != doc.Id || list.Items[0].Status != "verified" {
		t.Fatalf("documentos do projeto: %d %s", res.StatusCode, body)
	}
	other := s.newClient()
	other.login(ten.Seller2Email, sellerPassword)
	res, body = other.do(http.MethodGet, "/api/v1/projects/"+prj.Id.String()+"/documents", nil)
	expectStatus(t, "colega", res, body, http.StatusNotFound)
}
