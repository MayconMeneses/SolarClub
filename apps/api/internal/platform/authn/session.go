package authn

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Principal é quem fez a requisição, resolvido no servidor a partir do cookie.
// TenantID só existe se o membership e a empresa estiverem ativos (migration 00006).
type Principal struct {
	SessionID         uuid.UUID
	UserID            uuid.UUID
	TenantID          *uuid.UUID
	TokenHash         []byte
	IdleExpiresAt     time.Time
	AbsoluteExpiresAt time.Time
	// PortalCustomerID não nulo: conta de portal do cliente (ADR 0031). Só vale junto com TenantID.
	PortalCustomerID *uuid.UUID
}

type principalKey struct{}

func PrincipalFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok
}

// WithPrincipal é usado pelos testes de handler e pelo middleware.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// RequireSession resolve o cookie em sessão válida, renova a inatividade (limitada ao prazo absoluto)
// e exige o token CSRF em métodos que alteram estado. Falha de sessão → 401 e cookie apagado.
func RequireSession(pool *pgxpool.Pool, csrf CSRF, idle time.Duration, log *slog.Logger) func(http.Handler) http.Handler {
	return requireSession(pool, csrf, idle, log, true)
}

// RequireSessionNoRenew valida a sessão (e o CSRF) sem renovar a inatividade. Usado no stream SSE: abrir ou
// reconectar o EventSource não é atividade da pessoa e não pode manter a sessão viva até o prazo absoluto.
func RequireSessionNoRenew(pool *pgxpool.Pool, csrf CSRF, log *slog.Logger) func(http.Handler) http.Handler {
	return requireSession(pool, csrf, 0, log, false)
}

func requireSession(pool *pgxpool.Pool, csrf CSRF, idle time.Duration, log *slog.Logger, renew bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(CookieName)
			if err != nil || c.Value == "" || len(c.Value) > 100 {
				httpserver.Unauthorized(w, r)
				return
			}
			hash := HashToken(c.Value)
			var s database.ResolvedSession
			err = database.InAnonymousTx(r.Context(), pool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
				var err error
				s, err = database.ResolveSession(ctx, tx, hash)
				return err
			})
			if errors.Is(err, pgx.ErrNoRows) {
				http.SetCookie(w, ClearedSessionCookie())
				httpserver.Unauthorized(w, r)
				return
			}
			if err != nil {
				log.ErrorContext(r.Context(), "resolver sessão", "request_id", httpserver.RequestID(r.Context()), "err", err)
				httpserver.Internal(w, r)
				return
			}
			p := &Principal{SessionID: s.SessionID, UserID: s.UserID, TenantID: s.ActiveTenantID, TokenHash: hash,
				IdleExpiresAt: s.IdleExpiresAt, AbsoluteExpiresAt: s.AbsoluteExpiresAt, PortalCustomerID: s.PortalCustomerID}

			if r.Method != http.MethodGet && r.Method != http.MethodHead && !csrf.Valid(hash, r.Header.Get("X-CSRF-Token")) {
				httpserver.WriteProblem(w, r, http.StatusForbidden, "csrf_invalid", "Token CSRF ausente ou inválido")
				return
			}

			if !renew {
				next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
				return
			}
			err = database.InUserTx(r.Context(), pool, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
				n, err := q.TouchSession(ctx, dbgen.TouchSessionParams{ID: p.SessionID, IdleSeconds: int32(idle / time.Second)})
				if err == nil && n == 1 {
					p.IdleExpiresAt = minTime(time.Now().Add(idle), p.AbsoluteExpiresAt)
				}
				return err
			})
			if err != nil {
				log.ErrorContext(r.Context(), "renovar sessão", "request_id", httpserver.RequestID(r.Context()), "err", err)
				httpserver.Internal(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
