package app_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/authn"
)

func TestHealthEndpoints(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	c := s.newClient()
	for _, p := range []string{"/health/live", "/health/ready"} {
		res, body := c.do(http.MethodGet, p, nil)
		if res.StatusCode != http.StatusOK || !strings.Contains(string(body), `"ok"`) {
			t.Errorf("%s: %d %s", p, res.StatusCode, body)
		}
	}
}

func TestLoginSessionLogout(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar HTTP")
	c := s.newClient()

	res, body := c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "  " + strings.ToUpper(f.OwnerEmail) + " ", "password": ownerPassword})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login: %d %s", res.StatusCode, body)
	}
	raw := strings.Join(res.Header.Values("Set-Cookie"), "; ")
	for _, attr := range []string{"__Host-session=", "Path=/", "HttpOnly", "Secure", "SameSite=Lax"} {
		if !strings.Contains(raw, attr) {
			t.Errorf("Set-Cookie sem %q: %s", attr, raw)
		}
	}
	if strings.Contains(raw, "Domain=") {
		t.Errorf("cookie __Host- não pode ter Domain: %s", raw)
	}
	var info apitypes.SessionInfo
	mustJSON(t, body, &info)
	c.csrf = info.CsrfToken
	if info.ActiveTenant == nil || info.ActiveTenant.Id != f.ID {
		t.Fatalf("com uma empresa só, ela deveria ficar ativa: %+v", info.ActiveTenant)
	}
	if !hasPermission(info, "tenant.member.manage", "tenant") {
		t.Errorf("owner sem tenant.member.manage: %+v", info.Permissions)
	}
	oldCookie := c.sessionCookie().Value

	if res, _ := c.do(http.MethodGet, "/api/v1/auth/session", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("GET session: %d", res.StatusCode)
	}

	c.csrf = ""
	if res, body := c.do(http.MethodPost, "/api/v1/auth/logout", nil); res.StatusCode != http.StatusForbidden || problemType(t, body) != "/problems/csrf_invalid" {
		t.Fatalf("logout sem CSRF deveria dar 403 csrf_invalid: %d %s", res.StatusCode, body)
	}
	c.csrf = info.CsrfToken
	if res, _ := c.do(http.MethodPost, "/api/v1/auth/logout", nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", res.StatusCode)
	}
	if res, _ := c.do(http.MethodGet, "/api/v1/auth/session", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("depois do logout a sessão deveria valer 401, veio %d", res.StatusCode)
	}
	// Reaproveitar o cookie antigo (roubado, por exemplo) não funciona: a revogação é no servidor.
	replay := s.newClient()
	replay.http.Jar.SetCookies(mustURL(s.origin), []*http.Cookie{{Name: authn.CookieName, Value: oldCookie, Path: "/", Secure: true}})
	if res, _ := replay.do(http.MethodGet, "/api/v1/auth/session", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cookie revogado reaproveitado deveria dar 401, veio %d", res.StatusCode)
	}
}

// E-mail desconhecido, senha errada e conta bloqueada recebem a mesma resposta.
func TestLoginDoesNotRevealAccounts(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Enumeração")
	ownerExec(t, "UPDATE users SET status = 'locked' WHERE id = $1", f.AdminUser)
	c := s.newClient()
	var bodies []string
	for _, cred := range [][2]string{
		{"ninguem-" + f.ID.String()[:6] + "@exemplo.test", ownerPassword},
		{f.OwnerEmail, "senha errada mas longa o bastante"},
		{f.AdminEmail, adminPassword},
	} {
		res, body := c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": cred[0], "password": cred[1]})
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: esperava 401, veio %d", cred[0], res.StatusCode)
		}
		bodies = append(bodies, withoutRequestID(string(body)))
		if res.Header.Get("Set-Cookie") != "" {
			t.Errorf("login recusado não pode criar cookie")
		}
	}
	if bodies[0] != bodies[1] || bodies[1] != bodies[2] {
		t.Fatalf("respostas diferentes revelam a conta:\n%s\n%s\n%s", bodies[0], bodies[1], bodies[2])
	}
}

// Cookie plantado antes do login nunca vira a sessão autenticada.
func TestLoginRejectsSessionFixation(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Fixação")
	c := s.newClient()
	planted := "valor-plantado-por-um-atacante-0123456789abcdef"
	c.http.Jar.SetCookies(mustURL(s.origin), []*http.Cookie{{Name: authn.CookieName, Value: planted, Path: "/", Secure: true}})
	c.login(f.OwnerEmail, ownerPassword)
	if got := c.sessionCookie().Value; got == planted {
		t.Fatal("login reaproveitou o cookie plantado")
	}
	attacker := s.newClient()
	attacker.http.Jar.SetCookies(mustURL(s.origin), []*http.Cookie{{Name: authn.CookieName, Value: planted, Path: "/", Secure: true}})
	if res, _ := attacker.do(http.MethodGet, "/api/v1/auth/session", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cookie plantado não pode autenticar: %d", res.StatusCode)
	}
}

func TestCrossOriginAndCSRFRejected(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Origem")
	body := `{"email":"` + f.OwnerEmail + `","password":"` + ownerPassword + `"}`
	c := s.newClient()
	for name, hdr := range map[string]map[string]string{
		"origem alheia": {"Origin": "https://atacante.example"},
		"sem origem":    {},
		"cross-site":    {"Origin": s.origin, "Sec-Fetch-Site": "cross-site"},
	} {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, s.origin+"/api/v1/auth/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		res, b := c.send(req)
		if res.StatusCode != http.StatusForbidden || problemType(t, b) != "/problems/origin_rejected" {
			t.Errorf("%s: esperava 403 origin_rejected, veio %d %s", name, res.StatusCode, b)
		}
	}
	// CSRF de outra sessão não vale.
	a, b := s.newClient(), s.newClient()
	a.login(f.OwnerEmail, ownerPassword)
	b.login(f.AdminEmail, adminPassword)
	a.csrf = b.csrf
	if res, _ := a.do(http.MethodPost, "/api/v1/auth/logout", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("CSRF de outra sessão aceito: %d", res.StatusCode)
	}
}

func TestLoginRateLimited(t *testing.T) {
	limits := app.DefaultLimits()
	limits.LoginPerEmail, limits.LoginPerEmailWin = 3, time.Minute
	s := newServer(t, limits)
	f := newTenant(t, "Solar Força Bruta")
	c := s.newClient()
	for i := range 3 {
		if res, _ := c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": f.OwnerEmail, "password": "chute numero longo " + string(rune('a'+i))}); res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("tentativa %d: %d", i+1, res.StatusCode)
		}
	}
	res, body := c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": f.OwnerEmail, "password": ownerPassword})
	if res.StatusCode != http.StatusTooManyRequests || res.Header.Get("Retry-After") == "" {
		t.Fatalf("4ª tentativa (mesmo com a senha certa) deveria dar 429 com Retry-After: %d %s", res.StatusCode, body)
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM security_events WHERE event_type = 'auth.login.rate_limited'"); n < 1 {
		t.Fatal("bloqueio por excesso de tentativas não foi registrado em security_events")
	}
}

func TestRequestHardening(t *testing.T) {
	s := newServer(t, app.DefaultLimits(), func(r chi.Router) {
		r.Get("/test/panic", func(http.ResponseWriter, *http.Request) { panic("detalhe interno sigiloso") })
	})
	c := s.newClient()

	big := bytes.Repeat([]byte("a"), 20<<10)
	res, body := c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "x@exemplo.test", "password": string(big)})
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("corpo de 20 KiB: esperava 413, veio %d %s", res.StatusCode, body)
	}
	res, body = c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "x@exemplo.test", "password": "x", "tenant_id": "forjado"})
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "unknown_field") {
		t.Errorf("campo desconhecido: esperava 400 unknown_field, veio %d %s", res.StatusCode, body)
	}
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, s.origin+"/api/v1/auth/login", strings.NewReader("email=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", s.origin)
	if res, _ := c.send(req); res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("form-urlencoded: esperava 415, veio %d", res.StatusCode)
	}

	res, body = c.do(http.MethodGet, "/api/v1/test/panic", nil)
	if res.StatusCode != http.StatusInternalServerError || strings.Contains(string(body), "sigiloso") || strings.Contains(string(body), "goroutine") {
		t.Errorf("pânico deveria virar 500 genérico: %d %s", res.StatusCode, body)
	}
	for k, want := range map[string]string{"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'", "Referrer-Policy": "no-referrer"} {
		if got := res.Header.Get(k); got != want {
			t.Errorf("cabeçalho %s = %q, esperado %q", k, got, want)
		}
	}
	if res.Header.Get("X-Request-ID") == "" {
		t.Error("resposta sem X-Request-ID")
	}
}

func TestLogsDoNotContainSecrets(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Logs")
	c := s.newClient()
	c.login(f.OwnerEmail, ownerPassword)
	c.do(http.MethodGet, "/api/v1/members", nil)
	c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": f.SellerEmail, "password": "senha errada mas longa o bastante"})
	logs := s.logs.String()
	if !strings.Contains(logs, "http_request") {
		t.Fatal("log de acesso não foi produzido; o teste não estaria verificando nada")
	}
	for _, secret := range []string{ownerPassword, c.sessionCookie().Value, c.csrf, f.OwnerEmail, f.SellerEmail, "senha errada"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log contém dado sensível %q", secret)
		}
	}
}

func hasPermission(info apitypes.SessionInfo, code, scope string) bool {
	for _, p := range info.Permissions {
		if p.Code == code && string(p.Scope) == scope {
			return true
		}
	}
	return false
}

func withoutRequestID(body string) string {
	i := strings.Index(body, `"request_id"`)
	if i < 0 {
		return body
	}
	j := strings.Index(body[i:], ",")
	if j < 0 {
		j = strings.Index(body[i:], "}")
	}
	return body[:i] + body[i+j:]
}
