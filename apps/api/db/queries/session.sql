-- Consultas da camada de sessão (Fase 2). Rodam em database.InUserTx (app.user_id definido).

-- name: GetMe :one
SELECT id, display_name FROM users WHERE id = app_current_user();

-- Renovação por inatividade, limitada ao prazo absoluto e no máximo uma escrita por minuto.
-- name: TouchSession :execrows
UPDATE auth_sessions
SET last_seen_at = now(),
    idle_expires_at = LEAST(now() + make_interval(secs => @idle_seconds::int), absolute_expires_at)
WHERE id = @id
  AND user_id = app_current_user()
  AND revoked_at IS NULL
  AND last_seen_at < now() - interval '60 seconds';

-- Troca o token (e a empresa ativa) da sessão existente: evita fixação e invalida o CSRF anterior.
-- name: RotateSession :one
UPDATE auth_sessions
SET token_hash = @token_hash, active_tenant_id = @active_tenant_id, last_seen_at = now()
WHERE id = @id AND user_id = app_current_user() AND revoked_at IS NULL
RETURNING id, active_tenant_id, idle_expires_at, absolute_expires_at;

-- name: InsertSecurityEvent :exec
INSERT INTO security_events (id, event_type, outcome, user_id, session_id, reason_code, request_id)
VALUES (@id, @event_type, @outcome, @user_id, @session_id, @reason_code, @request_id);
