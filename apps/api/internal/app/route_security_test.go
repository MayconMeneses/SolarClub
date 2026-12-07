package app_test

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"integradoras/api/internal/app"
)

// Revisão de segurança do Release 4 (ADR 0030): garantias para TODA rota, não só para as testadas uma a uma.
// Rota nova entra automaticamente: se esquecer a sessão, o CSRF ou a mesma origem, este teste falha.
//
// Públicas de propósito (cada uma com motivo):
//   - health: sondas da hospedagem, sem dado;
//   - login: cria a sessão;
//   - storage: links curtos assinados (ADR 0013); o token na URL é a credencial;
//   - resgate do convite do portal (ADR 0031): o token do convite, no corpo, é a credencial; uso único e limite por IP.
var publicRoutes = map[string]bool{
	"POST /api/v1/portal/invites/redeem":    true,
	"GET /health/live":                      true,
	"GET /health/ready":                     true,
	"POST /api/v1/auth/login":               true,
	"PUT /api/v1/storage/uploads/{token}":   true,
	"GET /api/v1/storage/downloads/{token}": true,
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

func allRoutes(t *testing.T, h http.Handler) []string {
	t.Helper()
	var out []string
	err := chi.Walk(h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		out = append(out, method+" "+strings.TrimSuffix(route, "/"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// Parâmetros viram um UUID que não existe (ou "1" no número da versão): o teste é sobre a porta, não o recurso.
func concrete(route string) string {
	return pathParam.ReplaceAllStringFunc(route, func(p string) string {
		if p == "{number}" {
			return "1"
		}
		return "01900000-0000-7000-8000-000000000000"
	})
}

func send(t *testing.T, s *server, method, path, origin, cookie, csrf string) int {
	t.Helper()
	req, _ := http.NewRequest(method, s.origin+path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
		req.Header.Set("Sec-Fetch-Site", map[bool]string{true: "same-origin", false: "cross-site"}[origin == s.origin])
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	// Cliente sem jar e sem a validação de contrato: as respostas de recusa são o objeto do teste.
	res, err := s.srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	res.Body.Close()
	return res.StatusCode
}

func isWrite(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func TestEveryRouteEnforcesSessionCSRFAndOrigin(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	routes := allRoutes(t, s.srv.Config.Handler)
	if len(routes) < 50 {
		t.Fatalf("poucas rotas encontradas (%d): o Walk mudou?", len(routes))
	}
	for r := range publicRoutes {
		found := false
		for _, x := range routes {
			found = found || x == r
		}
		if !found {
			t.Errorf("rota pública listada mas inexistente: %s", r)
		}
	}

	ten := newTenant(t, "Solar Rotas")
	c := s.newClient()
	c.login(ten.OwnerEmail, ownerPassword)
	cookie := c.sessionCookie().Name + "=" + c.sessionCookie().Value

	for _, r := range routes {
		method, route, _ := strings.Cut(r, " ")
		path := concrete(route)
		if !publicRoutes[r] {
			// 1. Sem sessão: 401, mesmo vindo da própria origem.
			if got := send(t, s, method, path, s.origin, "", ""); got != http.StatusUnauthorized {
				t.Errorf("%s sem sessão: %d, esperava 401", r, got)
			}
		}
		if !isWrite(method) {
			continue
		}
		if strings.HasPrefix(route, "/api/") {
			// 2. Escrita vinda de outra origem: 403 antes de qualquer outra coisa, inclusive no login e nos links.
			if got := send(t, s, method, path, "https://atacante.example", cookie, c.csrf); got != http.StatusForbidden {
				t.Errorf("%s de outra origem: %d, esperava 403", r, got)
			}
		}
		if !publicRoutes[r] {
			// 3. Sessão válida, mesma origem, sem o token CSRF: 403.
			if got := send(t, s, method, path, s.origin, cookie, ""); got != http.StatusForbidden {
				t.Errorf("%s sem CSRF: %d, esperava 403", r, got)
			}
		}
	}
}
