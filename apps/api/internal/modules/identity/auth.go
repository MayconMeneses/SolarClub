package identity

import (
	"context"
	"errors"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// NormalizeEmail é a única forma de comparar e-mails no sistema.
func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (h *Handlers) login(w http.ResponseWriter, r *http.Request) {
	var req apitypes.LoginRequest
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	email := NormalizeEmail(req.Email)
	if len(email) < 3 || len(email) > 320 || req.Password == "" || len(req.Password) > 1024 {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "E-mail ou senha em formato inválido")
		return
	}
	reqID := httpserver.RequestID(r.Context())

	okIP, retryIP := h.LoginByIP.Allow("ip:" + clientIP(r))
	okEmail, retryEmail := h.LoginByEmail.Allow("email:" + email)
	if !okIP || !okEmail {
		h.security(r, audit.SecurityEvent{Type: "auth.login.rate_limited", Outcome: "denied", RequestID: reqID})
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(max(retryIP, retryEmail).Seconds()))))
		httpserver.WriteProblem(w, r, http.StatusTooManyRequests, "too_many_attempts", "Muitas tentativas. Aguarde e tente de novo.")
		return
	}

	var rec database.LoginRecord
	err := database.InAnonymousTx(r.Context(), h.Pool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		var err error
		rec, err = database.FindLogin(ctx, tx, email)
		return err
	})
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		h.fail(w, r, "buscar login", err)
		return
	}
	phc := ""
	if found && rec.PasswordHash != nil {
		phc = *rec.PasswordHash
	}
	// Sempre um Verify (real ou fictício): o tempo não revela se a conta existe.
	match, err := h.Hasher.Verify(r.Context(), req.Password, phc)
	if err != nil && r.Context().Err() != nil {
		// Semáforo de hash cheio até o prazo da requisição: não é senha errada, é sobrecarga.
		httpserver.WriteProblem(w, r, http.StatusServiceUnavailable, "busy", "Serviço ocupado. Tente de novo em instantes.")
		return
	}
	if err != nil {
		h.fail(w, r, "verificar senha", err)
		return
	}
	reason := ""
	switch {
	case !found:
		reason = "unknown_user"
	case !match:
		reason = "bad_password"
	case rec.Status != "active":
		reason = "account_inactive"
	}
	if reason != "" {
		ev := audit.SecurityEvent{Type: "auth.login.failure", Outcome: "denied", ReasonCode: reason, RequestID: reqID}
		if found {
			ev.UserID = &rec.UserID
		}
		h.security(r, ev)
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "invalid_credentials", "E-mail ou senha incorretos")
		return
	}

	// Sessão sempre nova: nenhum cookie recebido é reaproveitado (fixação de sessão).
	token, err := authn.NewSessionToken()
	if err != nil {
		h.fail(w, r, "gerar token", err)
		return
	}
	sessionID, err := uuid.NewV7()
	if err != nil {
		h.fail(w, r, "gerar id", err)
		return
	}
	now := time.Now()
	p := &authn.Principal{SessionID: sessionID, UserID: rec.UserID, TokenHash: token.Hash,
		IdleExpiresAt: now.Add(h.SessionIdle), AbsoluteExpiresAt: now.Add(h.SessionAbsolute)}
	err = database.InUserTx(r.Context(), h.Pool, rec.UserID, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
		ms, err := database.ListMyMemberships(ctx, tx)
		if err != nil {
			return err
		}
		if len(ms) == 1 { // uma empresa só: já fica ativa
			p.TenantID = &ms[0].TenantID
		}
		_, err = q.CreateSession(ctx, dbgen.CreateSessionParams{ID: sessionID, TokenHash: token.Hash, ActiveTenantID: p.TenantID,
			IdleExpiresAt: p.IdleExpiresAt, AbsoluteExpiresAt: p.AbsoluteExpiresAt})
		return err
	})
	if err != nil {
		h.fail(w, r, "criar sessão", err)
		return
	}
	h.security(r, audit.SecurityEvent{Type: "auth.login.success", Outcome: "success",
		UserID: &rec.UserID, SessionID: &sessionID, RequestID: reqID})

	info, err := h.sessionInfo(r.Context(), p)
	if err != nil {
		h.fail(w, r, "montar sessão", err)
		return
	}
	http.SetCookie(w, authn.SessionCookie(token.Value, p.AbsoluteExpiresAt))
	httpserver.WriteJSON(w, http.StatusOK, info)
}

func (h *Handlers) getSession(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.PrincipalFrom(r.Context())
	info, err := h.sessionInfo(r.Context(), p)
	if err != nil {
		h.fail(w, r, "montar sessão", err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, info)
}

func (h *Handlers) logout(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.PrincipalFrom(r.Context())
	err := database.InUserTx(r.Context(), h.Pool, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		reason := "logout"
		_, err := q.RevokeSession(ctx, dbgen.RevokeSessionParams{ID: p.SessionID, Reason: &reason})
		return err
	})
	if err != nil {
		h.fail(w, r, "revogar sessão", err)
		return
	}
	h.security(r, audit.SecurityEvent{Type: "auth.logout", Outcome: "success",
		UserID: &p.UserID, SessionID: &p.SessionID, RequestID: httpserver.RequestID(r.Context())})
	http.SetCookie(w, authn.ClearedSessionCookie())
	w.WriteHeader(http.StatusNoContent)
}

// security grava o evento de segurança; falha na gravação é registrada em log, nunca descartada em silêncio.
func (h *Handlers) security(r *http.Request, ev audit.SecurityEvent) {
	if err := audit.RecordSecurity(r.Context(), h.Pool, ev); err != nil {
		h.Log.ErrorContext(r.Context(), "gravar evento de segurança", "request_id", httpserver.RequestID(r.Context()),
			"event_type", ev.Type, "err", err)
	}
}

// fail registra o erro interno (sem dados do usuário) e responde 500 genérico.
func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.Log.ErrorContext(r.Context(), op, "request_id", httpserver.RequestID(r.Context()), "err", err)
	httpserver.Internal(w, r)
}

// clientIP usa só RemoteAddr. X-Forwarded-For só será lido com proxy confiável configurado (hospedagem adiada).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
