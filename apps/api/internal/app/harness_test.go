package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
	"integradoras/api/internal/modules/identity"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/config"
	"integradoras/api/internal/platform/events"
	"integradoras/api/internal/platform/jobs"
	"integradoras/api/internal/platform/storage"
	"integradoras/api/internal/platform/testdb"
)

const specPath = "../../../../contracts/openapi/v1/openapi.yaml"

// Senhas sintéticas de teste (não são credenciais reais).
const (
	ownerPassword  = "frase longa do proprietario sintetico"
	sellerPassword = "frase longa do vendedor sintetico"
	adminPassword  = "frase longa do administrador sintetico"
)

var (
	env      *testdb.Env
	setupErr error
	hasher   *authn.Hasher
)

func TestMain(m *testing.M) {
	h, err := authn.NewHasher(4)
	if err != nil {
		panic(err)
	}
	hasher = h
	testdb.Main(m, &env, &setupErr)
}

// server é uma API completa sobre TLS (o cookie __Host- exige Secure; não existe opção para desligar).
type server struct {
	t        *testing.T
	srv      *httptest.Server
	origin   string
	logs     *syncBuffer
	spec     *openapi3.T
	router   routers.Router
	stopping chan struct{}
	docs     storage.Runtime
}

func newServer(t *testing.T, limits app.Limits, extra ...func(chi.Router)) *server {
	t.Helper()
	testdb.Require(t, setupErr)
	s := &server{t: t, logs: &syncBuffer{}}
	s.srv = httptest.NewUnstartedServer(nil)
	s.srv.StartTLS()
	t.Cleanup(s.srv.Close)
	s.origin = s.srv.URL
	cfg := config.Config{PublicOrigin: s.origin, CSRFSecret: []byte("segredo-csrf-de-teste-com-32-bytes!!"),
		SessionIdle: 30 * time.Minute, SessionAbsolute: 12 * time.Hour, LogLevel: "debug"}
	log := slog.New(slog.NewJSONHandler(s.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	if limits.SSEHeartbeat == 0 || limits.SSEHeartbeat > time.Second {
		limits.SSEHeartbeat = 200 * time.Millisecond
	}
	hub := events.NewHub(log)
	hubCtx, stopHub := context.WithCancel(context.Background())
	go hub.Run(hubCtx, env.AppURL)
	stopping := make(chan struct{})
	s.stopping = stopping
	s.srv.Config.RegisterOnShutdown(func() { close(stopping) })
	t.Cleanup(stopHub)
	s.docs = storage.Runtime{Enabled: true, Store: storage.Local{Dir: t.TempDir()}, Scanner: storage.DevScanner{},
		Signer: storage.NewSigner([]byte("chave-de-assinatura-de-teste-32b!")), MaxSize: 1 << 20}
	jobsClient, err := jobs.NewInsertOnlyClient(env.AppPool, commercial.RegisterWorkers(env.AppPool, s.docs, log))
	if err != nil {
		t.Fatal(err)
	}
	s.srv.Config.Handler = app.NewRouter(app.Deps{Config: cfg, Pool: env.AppPool, Hasher: hasher, Log: log, Limits: limits,
		Hub: hub, Stopping: stopping, Storage: s.docs, Jobs: jobsClient}, extra...)
	s.loadSpec()
	return s
}

func (s *server) loadSpec() {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(specPath)
	if err != nil {
		s.t.Fatalf("carregar contrato: %v", err)
	}
	doc.Servers = openapi3.Servers{{URL: s.origin}}
	r, err := legacy.NewRouter(doc)
	if err != nil {
		s.t.Fatalf("roteador do contrato: %v", err)
	}
	s.spec, s.router = doc, r
}

// client é um navegador simulado: cookie jar próprio e todas as respostas validadas contra o contrato.
type client struct {
	s    *server
	http *http.Client
	csrf string
}

func (s *server) newClient() *client {
	jar, _ := cookiejar.New(nil)
	// srv.Client() devolve sempre o MESMO *http.Client: cada navegador simulado precisa do seu (jar próprio).
	hc := &http.Client{Jar: jar, Transport: &contractTransport{s: s, next: s.srv.Client().Transport}}
	return &client{s: s, http: hc}
}

type contractTransport struct {
	s    *server
	next http.RoundTripper
}

func (ct *contractTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := ct.next.RoundTrip(req)
	if err != nil || strings.HasPrefix(req.URL.Path, "/api/v1/test/") {
		return res, err
	}
	// Stream SSE: não dá para ler o corpo até o fim; confere só status e tipo, o resto fica com o leitor SSE.
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		if res.StatusCode != http.StatusOK {
			ct.s.t.Errorf("stream SSE com status %d", res.StatusCode)
		}
		return res, nil
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	res.Body = io.NopCloser(bytes.NewReader(body))
	route, params, ferr := ct.s.router.FindRoute(req)
	if ferr != nil {
		if res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusMethodNotAllowed {
			ct.s.t.Errorf("rota fora do contrato: %s %s (%v)", req.Method, req.URL.Path, ferr)
		}
		return res, nil
	}
	in := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route,
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}},
		Status: res.StatusCode, Header: res.Header, Body: io.NopCloser(bytes.NewReader(body)),
		// Arquivos (download) não têm decodificador no validador: confere status e tipo, não o corpo binário.
		Options: &openapi3filter.Options{IncludeResponseStatus: true, ExcludeResponseBody: strings.HasPrefix(req.URL.Path, "/api/v1/storage/")},
	}
	if verr := openapi3filter.ValidateResponse(req.Context(), in); verr != nil {
		ct.s.t.Errorf("resposta fora do contrato em %s %s (%d): %v\ncorpo: %s", req.Method, req.URL.Path, res.StatusCode, verr, body)
	}
	return res, nil
}

// do envia uma requisição como o frontend faria: mesma origem, JSON e CSRF quando houver.
func (c *client) do(method, path string, body any) (*http.Response, []byte) {
	c.s.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(context.Background(), method, c.s.origin+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Origin", c.s.origin)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	return c.send(req)
}

func (c *client) send(req *http.Request) (*http.Response, []byte) {
	c.s.t.Helper()
	res, err := c.http.Do(req)
	if err != nil {
		c.s.t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}

// login entra e guarda o CSRF devolvido.
func (c *client) login(email, password string) apitypes.SessionInfo {
	c.s.t.Helper()
	res, body := c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": password})
	if res.StatusCode != http.StatusOK {
		c.s.t.Fatalf("login de %s: %d %s", email, res.StatusCode, body)
	}
	var info apitypes.SessionInfo
	mustJSON(c.s.t, body, &info)
	c.csrf = info.CsrfToken
	return info
}

func (c *client) sessionCookie() *http.Cookie {
	for _, ck := range c.http.Jar.Cookies(mustURL(c.s.origin)) {
		if ck.Name == authn.CookieName {
			return ck
		}
	}
	return nil
}

// tenantWith cria uma empresa sintética: owner, admin e vendedor (e-mails únicos por teste).
type tenantFixture struct {
	ID                                     uuid.UUID
	OwnerEmail, AdminEmail, SellerEmail    string
	OwnerUser, AdminUser, SellerUser       uuid.UUID
	OwnerMember, AdminMember, SellerMember uuid.UUID
	// Segundo vendedor e engenharia: escopo "self" entre colegas e papel sem acesso comercial (ADR 0011 H6).
	Seller2Email, EngineerEmail   string
	Seller2Member, EngineerMember uuid.UUID
	// Financeiro: lê e registra custos (ADR 0018).
	FinanceEmail  string
	FinanceMember uuid.UUID
}

func newTenant(t *testing.T, name string) tenantFixture {
	t.Helper()
	tag := uuid.NewString()[:8]
	f := tenantFixture{OwnerEmail: "owner-" + tag + "@exemplo.test", AdminEmail: "admin-" + tag + "@exemplo.test",
		SellerEmail: "vendedor-" + tag + "@exemplo.test", Seller2Email: "vendedor2-" + tag + "@exemplo.test",
		EngineerEmail: "engenharia-" + tag + "@exemplo.test", FinanceEmail: "financeiro-" + tag + "@exemplo.test"}
	res, err := identity.BootstrapTenant(context.Background(), env.AppPool, hasher, name, []identity.NewMember{
		{Email: f.OwnerEmail, DisplayName: "Owner " + name, Password: ownerPassword, RoleKey: "owner"},
		{Email: f.AdminEmail, DisplayName: "Admin " + name, Password: adminPassword, RoleKey: "administrator"},
		{Email: f.SellerEmail, DisplayName: "Vendedor " + name, Password: sellerPassword, RoleKey: "seller"},
		{Email: f.Seller2Email, DisplayName: "Vendedora 2 " + name, Password: sellerPassword, RoleKey: "seller"},
		{Email: f.EngineerEmail, DisplayName: "Engenharia " + name, Password: sellerPassword, RoleKey: "engineering"},
		{Email: f.FinanceEmail, DisplayName: "Financeiro " + name, Password: sellerPassword, RoleKey: "finance"},
	})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	f.ID = res.TenantID
	f.OwnerUser, f.AdminUser, f.SellerUser = res.UserIDs[0], res.UserIDs[1], res.UserIDs[2]
	f.OwnerMember, f.AdminMember, f.SellerMember = res.MembershipIDs[0], res.MembershipIDs[1], res.MembershipIDs[2]
	f.Seller2Member, f.EngineerMember, f.FinanceMember = res.MembershipIDs[3], res.MembershipIDs[4], res.MembershipIDs[5]
	return f
}

// ownerExec roda SQL como dono do schema, com o tenant definido (para inspecionar auditoria em testes).
func ownerQueryInt(t *testing.T, tenant uuid.UUID, sql string, args ...any) int {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), env.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(context.Background(), "SELECT set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
		t.Fatal(err)
	}
	// security_events não tem política de SELECT (nem o dono lê com FORCE): só para inspeção de teste,
	// o FORCE é suspenso dentro desta transação, que é sempre desfeita.
	if _, err := tx.Exec(context.Background(), "ALTER TABLE security_events NO FORCE ROW LEVEL SECURITY"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func ownerExec(t *testing.T, sql string, args ...any) {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), env.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func mustJSON(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("JSON inválido: %v\n%s", err, b)
	}
}

func problemType(t *testing.T, b []byte) string {
	t.Helper()
	var p struct {
		Type string `json:"type"`
	}
	mustJSON(t, b, &p)
	return p.Type
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func mustURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return u
}
