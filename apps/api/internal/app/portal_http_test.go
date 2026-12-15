package app_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
)

// Portal do cliente (ADR 0031): convite, isolamento entre clientes da mesma empresa, publicação explícita e barreira.

const portalPassword = "frase longa do cliente sintético"

type portalCase struct {
	s            *server
	ten          tenantFixture
	owner        *client
	custA, custB apitypes.Customer
	docA, docB   apitypes.Document
	prjA         apitypes.Project
	dataA        []byte
}

// newPortalCase: dois clientes da mesma empresa, cada um com oportunidade e documento verificado; só A vira projeto.
func newPortalCase(t *testing.T, name string) portalCase {
	t.Helper()
	s := newServer(t, app.DefaultLimits())
	pc := portalCase{s: s, ten: newTenant(t, name)}
	pc.owner = s.newClient()
	pc.owner.login(pc.ten.OwnerEmail, ownerPassword)
	mk := func(label string) (apitypes.Customer, apitypes.Opportunity) {
		res, body := pc.owner.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "Cliente " + label})
		expectStatus(t, "cliente "+label, res, body, http.StatusCreated)
		var c apitypes.Customer
		mustJSON(t, body, &c)
		res, body = pc.owner.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": c.Id, "title": "Usina " + label})
		expectStatus(t, "oportunidade "+label, res, body, http.StatusCreated)
		var o apitypes.Opportunity
		mustJSON(t, body, &o)
		return c, o
	}
	var oppA, oppB apitypes.Opportunity
	pc.custA, oppA = mk("A")
	pc.custB, oppB = mk("B")
	pc.dataA = pdfSintetico("contrato do cliente A")
	fa := docFlow{t: t, s: s, c: pc.owner, opp: oppA}
	pc.docA = fa.sendAndComplete(pc.dataA, "application/pdf")
	fa.verify(pc.docA, commercial.VerifyDocumentArgs{TenantID: pc.ten.ID, ActorUserID: pc.ten.OwnerUser})
	fb := docFlow{t: t, s: s, c: pc.owner, opp: oppB}
	pc.docB = fb.sendAndComplete(pdfSintetico("contrato do cliente B"), "application/pdf")
	fb.verify(pc.docB, commercial.VerifyDocumentArgs{TenantID: pc.ten.ID, ActorUserID: pc.ten.OwnerUser})

	_, body := pc.owner.do(http.MethodPost, "/api/v1/opportunities/"+oppA.Id.String()+"/proposals", map[string]any{"title": "P"})
	var prop apitypes.Proposal
	mustJSON(t, body, &prop)
	v1 := "/api/v1/proposals/" + prop.Id.String() + "/versions/1"
	pc.owner.do(http.MethodPut, v1, map[string]any{"revision": 1, "valid_until": validUntil(), "notes": nil,
		"lines": []map[string]any{{"description": "Inversor", "quantity": "1", "unit": "un", "unit_price_cents": 980_000}}})
	pc.owner.do(http.MethodPost, v1+"/send", nil)
	res, body := pc.owner.do(http.MethodPost, v1+"/accept", nil)
	expectStatus(t, "aceite", res, body, http.StatusCreated)
	mustJSON(t, body, &pc.prjA)
	return pc
}

// invite gera um convite para o cliente e devolve o token (tirado do fragmento da URL).
func (pc portalCase) invite(t *testing.T, cust uuid.UUID) (apitypes.PortalInviteCreated, string) {
	t.Helper()
	res, body := pc.owner.do(http.MethodPost, "/api/v1/customers/"+cust.String()+"/portal-invites", nil)
	expectStatus(t, "convite", res, body, http.StatusCreated)
	var inv apitypes.PortalInviteCreated
	mustJSON(t, body, &inv)
	token, ok := strings.CutPrefix(inv.Url, "/convite#")
	if !ok || len(token) < 40 {
		t.Fatalf("url do convite fora do formato: %q", inv.Url)
	}
	return inv, token
}

func (pc portalCase) redeem(token, email string) (*http.Response, []byte) {
	return pc.s.newClient().do(http.MethodPost, "/api/v1/portal/invites/redeem", map[string]any{
		"token": token, "display_name": "Cliente do Portal", "email": email, "password": portalPassword})
}

// customerClient resgata um convite do cliente A e entra com a conta criada.
func (pc portalCase) customerClient(t *testing.T) *client {
	t.Helper()
	_, token := pc.invite(t, pc.custA.Id)
	email := "portal-" + uuid.NewString()[:8] + "@exemplo.test"
	res, body := pc.redeem(token, email)
	expectStatus(t, "resgate", res, body, http.StatusCreated)
	c := pc.s.newClient()
	c.login(email, portalPassword)
	return c
}

func (pc portalCase) publish(t *testing.T, doc uuid.UUID, on bool) {
	t.Helper()
	method := map[bool]string{true: http.MethodPut, false: http.MethodDelete}[on]
	res, body := pc.owner.do(method, "/api/v1/documents/"+doc.String()+"/customer-publication", nil)
	expectStatus(t, "publicação", res, body, http.StatusOK)
	var d apitypes.Document
	mustJSON(t, body, &d)
	if (d.CustomerPublishedAt != nil) != on {
		t.Fatalf("publicação = %v, esperava %v", d.CustomerPublishedAt, on)
	}
}

func portalDocs(t *testing.T, c *client) []apitypes.PortalDocument {
	t.Helper()
	res, body := c.do(http.MethodGet, "/api/v1/portal/documents", nil)
	expectStatus(t, "documentos do portal", res, body, http.StatusOK)
	var l apitypes.PortalDocumentList
	mustJSON(t, body, &l)
	return l.Items
}

// Gate crítico: o cliente A não vê projeto nem documento do cliente B (lista e ID), nem documento não publicado.
func TestPortalCustomerSeesOnlyOwnPublishedData(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Isolamento")
	cust := pc.customerClient(t)

	res, body := cust.do(http.MethodGet, "/api/v1/portal/overview", nil)
	expectStatus(t, "resumo", res, body, http.StatusOK)
	var ov apitypes.PortalOverview
	mustJSON(t, body, &ov)
	if ov.CustomerName != "Cliente A" || len(ov.Projects) != 1 || ov.Projects[0].Id != pc.prjA.Id {
		t.Fatalf("resumo do cliente A errado: %+v", ov)
	}
	if bytes.Contains(body, []byte("980")) || bytes.Contains(body, []byte("total")) {
		t.Fatalf("resumo do portal com valores: %s", body)
	}

	// Nada é publicado por padrão.
	if got := portalDocs(t, cust); len(got) != 0 {
		t.Fatalf("documento visível sem publicação: %+v", got)
	}
	res, body = cust.do(http.MethodPost, "/api/v1/portal/documents/"+pc.docA.Id.String()+"/download-url", nil)
	expectProblem(t, "download não publicado", res, body, http.StatusNotFound, "not_found")

	pc.publish(t, pc.docA.Id, true)
	pc.publish(t, pc.docB.Id, true)
	got := portalDocs(t, cust)
	if len(got) != 1 || got[0].Id != pc.docA.Id {
		t.Fatalf("cliente A deveria ver só o documento A: %+v", got)
	}
	// Documento do cliente B, mesmo publicado e com o ID certo: 404.
	res, body = cust.do(http.MethodPost, "/api/v1/portal/documents/"+pc.docB.Id.String()+"/download-url", nil)
	expectProblem(t, "download do cliente B", res, body, http.StatusNotFound, "not_found")

	res, body = cust.do(http.MethodPost, "/api/v1/portal/documents/"+pc.docA.Id.String()+"/download-url", nil)
	expectStatus(t, "link do portal", res, body, http.StatusOK)
	var dl apitypes.DownloadUrl
	mustJSON(t, body, &dl)
	res, content := cust.do(http.MethodGet, dl.Url, nil)
	if res.StatusCode != http.StatusOK || !bytes.Equal(content, pc.dataA) {
		t.Fatalf("download do portal: %d, %d bytes", res.StatusCode, len(content))
	}
	// A emissão do link do portal é auditada.
	if n := ownerQueryInt(t, pc.ten.ID, `SELECT count(*) FROM audit_events WHERE action = 'customer.portal.document.download_url'`); n != 1 {
		t.Fatalf("emissão do link do portal auditada %d vezes, esperava 1", n)
	}

	// Retirar a publicação corta o download na hora, mesmo com o link ainda válido.
	pc.publish(t, pc.docA.Id, false)
	res, body = cust.do(http.MethodGet, dl.Url, nil)
	expectProblem(t, "link depois de retirar", res, body, http.StatusForbidden, "invalid_link")
	if got := portalDocs(t, cust); len(got) != 0 {
		t.Fatalf("documento retirado continua visível: %+v", got)
	}
}

func TestPortalInviteIsSingleUseHashedAndGuarded(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Convite")
	inv, token := pc.invite(t, pc.custA.Id)

	// No banco fica só o hash.
	sum := sha256.Sum256([]byte(token))
	if n := ownerQueryInt(t, pc.ten.ID, `SELECT count(*) FROM customer_portal_invites WHERE id = $1 AND token_hash = $2`, inv.Id, sum[:]); n != 1 {
		t.Fatalf("hash do token não encontrado (%d)", n)
	}
	if n := ownerQueryInt(t, pc.ten.ID, `SELECT count(*) FROM customer_portal_invites WHERE position($1::bytea in token_hash) > 0`, []byte(token)); n != 0 {
		t.Fatal("token em claro no banco")
	}

	// E-mail de conta existente: 409, e o convite continua usável.
	res, body := pc.redeem(token, pc.ten.SellerEmail)
	expectProblem(t, "e-mail existente", res, body, http.StatusConflict, "email_taken")
	email := "portal-" + uuid.NewString()[:8] + "@exemplo.test"
	res, body = pc.redeem(token, email)
	expectStatus(t, "resgate", res, body, http.StatusCreated)
	// Uso único.
	res, body = pc.redeem(token, "outro-"+email)
	expectProblem(t, "reuso", res, body, http.StatusGone, "invite_invalid")
	// Inexistente.
	res, body = pc.redeem(strings.Repeat("A", 43), "x-"+email)
	expectProblem(t, "inexistente", res, body, http.StatusGone, "invite_invalid")
	// Vencido.
	inv2, token2 := pc.invite(t, pc.custA.Id)
	ownerTenantExec(t, pc.ten.ID, `UPDATE customer_portal_invites SET created_at = now() - interval '4 days', expires_at = now() - interval '1 day' WHERE id = '`+inv2.Id.String()+`'`)
	res, body = pc.redeem(token2, "y-"+email)
	expectProblem(t, "vencido", res, body, http.StatusGone, "invite_invalid")
	// Revogado.
	inv3, token3 := pc.invite(t, pc.custA.Id)
	res, body = pc.owner.do(http.MethodPost, "/api/v1/portal-invites/"+inv3.Id.String()+"/revoke", nil)
	expectStatus(t, "revogar", res, body, http.StatusNoContent)
	res, body = pc.owner.do(http.MethodPost, "/api/v1/portal-invites/"+inv3.Id.String()+"/revoke", nil)
	expectProblem(t, "revogar de novo", res, body, http.StatusConflict, "invite_final")
	res, body = pc.redeem(token3, "z-"+email)
	expectProblem(t, "revogado", res, body, http.StatusGone, "invite_invalid")

	// A equipe vê a conta criada e o estado de cada convite.
	res, body = pc.owner.do(http.MethodGet, "/api/v1/customers/"+pc.custA.Id.String()+"/portal-access", nil)
	expectStatus(t, "acesso", res, body, http.StatusOK)
	var acc apitypes.PortalAccess
	mustJSON(t, body, &acc)
	states := map[uuid.UUID]apitypes.PortalInviteStatus{}
	for _, i := range acc.Invites {
		states[i.Id] = i.Status
	}
	if len(acc.Accounts) != 1 || acc.Accounts[0].Email != email || states[inv.Id] != "redeemed" ||
		states[inv2.Id] != "expired" || states[inv3.Id] != "revoked" {
		t.Fatalf("acesso ao portal: %+v", acc)
	}
	for _, a := range []string{"customer.portal.invite", "customer.portal.invite.redeem", "customer.portal.invite.revoke"} {
		if n := ownerQueryInt(t, pc.ten.ID, `SELECT count(*) FROM audit_events WHERE action = $1`, a); n == 0 {
			t.Errorf("sem auditoria de %s", a)
		}
	}

	// Quem não tem a permissão (vendedor) não convida, não publica e não vê o acesso.
	seller := pc.s.newClient()
	seller.login(pc.ten.SellerEmail, sellerPassword)
	res, body = seller.do(http.MethodPost, "/api/v1/customers/"+pc.custA.Id.String()+"/portal-invites", nil)
	expectProblem(t, "vendedor convida", res, body, http.StatusForbidden, "forbidden")
	res, body = seller.do(http.MethodPut, "/api/v1/documents/"+pc.docA.Id.String()+"/customer-publication", nil)
	expectProblem(t, "vendedor publica", res, body, http.StatusForbidden, "forbidden")
}

// Barreira (ADR 0031): conta de portal recebe 403 em TODA rota da equipe; a equipe recebe 403 nas rotas do portal.
// Rota nova da equipe entra no teste sozinha.
func TestPortalAccountBlockedOnEveryStaffRoute(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Barreira")
	cust := pc.customerClient(t)
	cookie := cust.sessionCookie().Name + "=" + cust.sessionCookie().Value
	ownerCookie := pc.owner.sessionCookie().Name + "=" + pc.owner.sessionCookie().Value

	// Abertas à conta de portal: sessão, saída e empresas (não chamadas aqui para não encerrar a sessão).
	sharedRoutes := map[string]bool{
		"GET /api/v1/auth/session":               true,
		"POST /api/v1/auth/logout":               true,
		"GET /api/v1/tenants":                    true,
		"GET /api/v1/tenants/current":            true,
		"POST /api/v1/tenants/{tenantId}/select": true,
	}
	n := 0
	for _, r := range allRoutes(t, pc.s.srv.Config.Handler) {
		method, route, _ := strings.Cut(r, " ")
		if publicRoutes[r] || sharedRoutes[r] || !strings.HasPrefix(route, "/api/v1/") {
			continue
		}
		path := concrete(route)
		if strings.HasPrefix(route, "/api/v1/portal/") {
			if got := send(t, pc.s, method, path, pc.s.origin, ownerCookie, pc.owner.csrf); got != http.StatusForbidden {
				t.Errorf("%s com sessão da equipe: %d, esperava 403", r, got)
			}
			continue
		}
		n++
		if got := send(t, pc.s, method, path, pc.s.origin, cookie, cust.csrf); got != http.StatusForbidden {
			t.Errorf("%s com conta de portal: %d, esperava 403", r, got)
		}
	}
	if n < 50 {
		t.Fatalf("poucas rotas da equipe conferidas (%d)", n)
	}
	// Com dado real, não só com ID inexistente: lista de clientes e o projeto do próprio cliente.
	for _, p := range []string{"/api/v1/customers", "/api/v1/projects/" + pc.prjA.Id.String(), "/api/v1/customers/" + pc.custA.Id.String()} {
		res, body := cust.do(http.MethodGet, p, nil)
		expectProblem(t, "conta de portal em "+p, res, body, http.StatusForbidden, "portal_account")
	}
}

// A exportação da empresa (ADR 0028) leva o portal: convites, contas e publicações, com as contagens do banco
// conferidas em TestTenantExports. Aqui: os registros certos aparecem, e o token do convite não sai nem como hash.
func TestPortalDataInTenantExport(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Exporta")
	pc.publish(t, pc.docA.Id, true)
	cust := pc.customerClient(t)
	inv, token := pc.invite(t, pc.custB.Id)

	res, body := cust.do(http.MethodGet, "/api/v1/exports/data", nil)
	expectStatus(t, "conta de portal exporta", res, body, http.StatusForbidden)

	res, body = pc.owner.do(http.MethodGet, "/api/v1/exports/data", nil)
	expectZip(t, "proprietário exporta", res, body)
	files, text := unzipCSV(t, body)
	invites, accounts, pubs := files["portal_convites.csv"], files["portal_contas.csv"], files["documentos_publicados.csv"]
	if len(invites) != 3 || len(accounts) != 2 || len(pubs) != 2 {
		t.Fatalf("linhas: convites %d, contas %d, publicações %d", len(invites)-1, len(accounts)-1, len(pubs)-1)
	}
	if pubs[1][0] != pc.docA.Id.String() || accounts[1][1] != pc.custA.Id.String() || !strings.Contains(text, inv.Id.String()) {
		t.Fatalf("registros errados: %v %v", pubs[1], accounts[1])
	}
	hash := sha256.Sum256([]byte(token))
	for _, leak := range []string{token, hex.EncodeToString(hash[:]), "token_hash"} {
		if strings.Contains(text, leak) {
			t.Fatalf("token do convite na exportação: %q", leak)
		}
	}
}

// A tela diz que revogar em Membros tira o acesso do cliente: vale na sessão aberta, no link já emitido e no novo login.
func TestPortalAccountRevokedInMembersLosesAccess(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Revogado")
	pc.publish(t, pc.docA.Id, true)
	cust := pc.customerClient(t)
	res, body := cust.do(http.MethodPost, "/api/v1/portal/documents/"+pc.docA.Id.String()+"/download-url", nil)
	expectStatus(t, "link antes de revogar", res, body, http.StatusOK)
	var dl apitypes.DownloadUrl
	mustJSON(t, body, &dl)

	res, body = pc.owner.do(http.MethodGet, "/api/v1/customers/"+pc.custA.Id.String()+"/portal-access", nil)
	expectStatus(t, "acessos", res, body, http.StatusOK)
	var acc apitypes.PortalAccess
	mustJSON(t, body, &acc)
	if len(acc.Accounts) != 1 {
		t.Fatalf("contas: %+v", acc.Accounts)
	}
	res, body = pc.owner.do(http.MethodPost, "/api/v1/members/"+acc.Accounts[0].MembershipId.String()+"/revoke", nil)
	expectStatus(t, "revogar conta de portal", res, body, http.StatusNoContent)

	relogin := pc.s.newClient()
	relogin.login(string(acc.Accounts[0].Email), portalPassword)
	for who, c := range map[string]*client{"sessão aberta": cust, "novo login": relogin} {
		for _, path := range []string{"/api/v1/portal/overview", "/api/v1/portal/documents", "/api/v1/customers", "/api/v1/members", "/api/v1/exports/data"} {
			if res, body := c.do(http.MethodGet, path, nil); res.StatusCode != http.StatusForbidden && res.StatusCode != http.StatusConflict {
				t.Errorf("%s em %s: %d %s", who, path, res.StatusCode, body)
			}
		}
	}
	res, body = cust.do(http.MethodGet, dl.Url, nil)
	expectProblem(t, "link emitido antes da revogação", res, body, http.StatusForbidden, "invalid_link")
}

// Dois resgates ao mesmo tempo do mesmo convite: só um cria conta.
func TestPortalInviteConcurrentRedeemCreatesOneAccount(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Corrida")
	_, token := pc.invite(t, pc.custA.Id)
	const n = 4
	codes := make(chan int, n)
	for i := range n {
		c := pc.s.newClient()
		email := "corrida-" + uuid.NewString()[:8] + "@exemplo.test"
		go func() {
			res, _ := c.do(http.MethodPost, "/api/v1/portal/invites/redeem", map[string]any{
				"token": token, "display_name": "Cliente " + string(rune('A'+i)), "email": email, "password": portalPassword})
			codes <- res.StatusCode
		}()
	}
	got := map[int]int{}
	for range n {
		got[<-codes]++
	}
	if got[http.StatusCreated] != 1 || got[http.StatusGone] != n-1 {
		t.Fatalf("respostas: %v, esperava um 201 e %d 410", got, n-1)
	}
	if c := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM customer_portal_accounts"+" WHERE tenant_id = app_current_tenant()"); c != 1 {
		t.Fatalf("contas criadas: %d", c)
	}
}

// Um link de convite não serve para testar se um e-mail tem conta na plataforma (ADR 0038): depois de 5 tentativas
// na hora, o convite responde 429, mesmo com e-mail novo. Outro convite segue normal.
func TestPortalInviteLimitsEmailProbing(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Sondagem")
	_, token := pc.invite(t, pc.custA.Id)
	for i := range 5 {
		res, body := pc.redeem(token, pc.ten.SellerEmail)
		expectProblem(t, "e-mail existente "+strconv.Itoa(i+1), res, body, http.StatusConflict, "email_taken")
	}
	res, body := pc.redeem(token, "sondagem-"+uuid.NewString()[:8]+"@exemplo.test")
	expectProblem(t, "sexta tentativa no mesmo convite", res, body, http.StatusTooManyRequests, "too_many_attempts")
	if res.Header.Get("Retry-After") == "" {
		t.Error("429 sem Retry-After")
	}
	_, token2 := pc.invite(t, pc.custA.Id)
	res, body = pc.redeem(token2, "outro-"+uuid.NewString()[:8]+"@exemplo.test")
	expectStatus(t, "outro convite", res, body, http.StatusCreated)
}
