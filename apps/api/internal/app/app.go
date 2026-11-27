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
	"integradoras/api/internal/modules/identity"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/config"
	"integradoras/api/internal/platform/httpserver"
)

// Limits deixa os testes reduzirem janelas sem mudar o código de produção.
type Limits struct {
	LoginPerIP       int
	LoginPerIPWindow time.Duration
	LoginPerEmail    int
	LoginPerEmailWin time.Duration
	RequestBodyMax   int64
	RequestDeadline  time.Duration
}

func DefaultLimits() Limits {
	return Limits{LoginPerIP: 30, LoginPerIPWindow: 5 * time.Minute, LoginPerEmail: 10, LoginPerEmailWin: 15 * time.Minute,
		RequestBodyMax: 16 << 10, RequestDeadline: 30 * time.Second}
}

// Deps são as dependências do processo; nada global.
type Deps struct {
	Config config.Config
	Pool   *pgxpool.Pool
	Hasher *authn.Hasher
	Log    *slog.Logger
	Limits Limits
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

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(httpserver.Deadline(d.Limits.RequestDeadline), httpserver.LimitBody(d.Limits.RequestBodyMax),
			httpserver.SameOrigin(d.Config.PublicOrigin))
		ids.Mount(r, authn.RequireSession(d.Pool, csrf, d.Config.SessionIdle, d.Log))
		for _, f := range extra {
			f(r)
		}
	})
	return r
}
