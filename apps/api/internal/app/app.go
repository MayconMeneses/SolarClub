// Package app monta o processo HTTP: dependências explícitas, middlewares e rotas.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
	"integradoras/api/internal/modules/exports"
	"integradoras/api/internal/modules/identity"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/config"
	"integradoras/api/internal/platform/events"
	"integradoras/api/internal/platform/httpserver"
	"integradoras/api/internal/platform/jobs"
	"integradoras/api/internal/platform/storage"
)

// Limits deixa os testes reduzirem janelas sem mudar o código de produção.
type Limits struct {
	LoginPerIP       int
	LoginPerIPWindow time.Duration
	LoginPerEmail    int
	LoginPerEmailWin time.Duration
	RequestBodyMax   int64
	RequestDeadline  time.Duration
	SSEHeartbeat     time.Duration
}

func DefaultLimits() Limits {
	return Limits{LoginPerIP: 30, LoginPerIPWindow: 5 * time.Minute, LoginPerEmail: 10, LoginPerEmailWin: 15 * time.Minute,
		RequestBodyMax: 16 << 10, RequestDeadline: 30 * time.Second, SSEHeartbeat: 25 * time.Second}
}

// Deps são as dependências do processo; nada global.
type Deps struct {
	Config config.Config
	Pool   *pgxpool.Pool
	Hasher *authn.Hasher
	Log    *slog.Logger
	Limits Limits
	// Hub de eventos (um por processo) e canal fechado no shutdown, para os streams SSE terminarem.
	Hub      *events.Hub
	Stopping <-chan struct{}
	// Documentos (ADR 0013): armazenamento e cliente River só de inserção (job de verificação).
	Storage storage.Runtime
	Jobs    *jobs.Client
}

// NewRouter devolve o handler completo. extra permite aos testes montar rotas de diagnóstico.
func NewRouter(d Deps, extra ...func(chi.Router)) http.Handler {
	csrf := authn.NewCSRF(d.Config.CSRFSecret)
	ids := &identity.Handlers{
		Pool: d.Pool, Hasher: d.Hasher, CSRF: csrf,
		LoginByIP:       authn.NewLimiter(d.Limits.LoginPerIP, d.Limits.LoginPerIPWindow),
		LoginByEmail:    authn.NewLimiter(d.Limits.LoginPerEmail, d.Limits.LoginPerEmailWin),
		SessionIdle:     d.Config.SessionIdle,
		SessionAbsolute: d.Config.SessionAbsolute,
		Log:             d.Log,
	}

	cm := &commercial.Handlers{Pool: d.Pool, Log: d.Log, Storage: d.Storage, Jobs: d.Jobs, Hasher: d.Hasher,
		RedeemByIP: authn.NewLimiter(d.Limits.LoginPerIP, d.Limits.LoginPerIPWindow), RedeemByInvite: commercial.NewRedeemByInviteLimiter(),
		PortalWrites: commercial.NewPortalWriteLimiter()}
	ex := &exports.Handlers{Pool: d.Pool, Log: d.Log}
	r := chi.NewRouter()
	r.Use(httpserver.WithRequestID, httpserver.Recover(d.Log), httpserver.AccessLog(d.Log), httpserver.SecurityHeaders)
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { httpserver.NotFound(w, r) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpserver.WriteProblem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Método não permitido")
	})

	r.Get("/health/live", func(w http.ResponseWriter, _ *http.Request) {
		httpserver.WriteJSON(w, http.StatusOK, apitypes.HealthStatus{Status: apitypes.Ok})
	})
	r.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := d.Pool.Ping(ctx); err != nil {
			httpserver.WriteJSON(w, http.StatusServiceUnavailable, apitypes.HealthStatus{Status: apitypes.Unavailable})
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, apitypes.HealthStatus{Status: apitypes.Ok})
	})

	requireSession := authn.RequireSession(d.Pool, csrf, d.Config.SessionIdle, d.Log)
	// Barreira do portal (ADR 0031): rotas da equipe recusam conta de portal; as do portal, o contrário.
	staffSession := func(next http.Handler) http.Handler { return requireSession(authn.StaffOnly(next)) }
	portalSession := func(next http.Handler) http.Handler { return requireSession(authn.PortalOnly(next)) }
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(httpserver.SameOrigin(d.Config.PublicOrigin))
		// Rotas comuns: prazo por requisição e limite de corpo.
		r.Group(func(r chi.Router) {
			r.Use(httpserver.Deadline(d.Limits.RequestDeadline), httpserver.LimitBody(d.Limits.RequestBodyMax))
			ids.Mount(r, requireSession, authn.StaffOnly)
			cm.Mount(r, staffSession)
			cm.MountPortal(r, portalSession)
			ex.Mount(r, staffSession)
			for _, f := range extra {
				f(r)
			}
		})
		// Envio e download de arquivos: sem sessão (o link assinado é a credencial), sem o limite de corpo e o prazo
		// das rotas comuns (o limite é o tamanho declarado na intenção).
		r.Group(func(r chi.Router) { cm.MountStorage(r) })
		// Stream SSE: conexão longa, sem o prazo das rotas comuns; termina com a sessão, o cliente ou o shutdown.
		stream := events.Stream{Pool: d.Pool, Hub: d.Hub, Heartbeat: d.Limits.SSEHeartbeat, Stopping: d.Stopping, Log: d.Log}
		r.Group(func(r chi.Router) {
			r.Use(authn.RequireSessionNoRenew(d.Pool, csrf, d.Log), authn.StaffOnly)
			r.Get("/events", stream.ServeHTTP)
		})
		r.Group(func(r chi.Router) { // o do cliente (ADR 0053) é outro canal: a equipe não entra, e vice-versa
			r.Use(authn.RequireSessionNoRenew(d.Pool, csrf, d.Log), authn.PortalOnly)
			r.Get("/portal/events", commercial.PortalEvents(stream).ServeHTTP)
		})
	})
	return r
}
