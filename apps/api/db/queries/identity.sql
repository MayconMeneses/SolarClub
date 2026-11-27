-- Consultas de identidade e tenancy. Toda consulta a tabela com RLS roda dentro de
-- database.InTenantTx ou database.InUserTx, que definem app.tenant_id / app.user_id na transação.

-- name: CreateTenant :one
INSERT INTO tenants (id, name, timezone)
VALUES (@id, @name, @timezone)
RETURNING id, name, status, timezone, created_at, updated_at;

-- name: GetCurrentTenant :one
SELECT id, name, status, timezone, created_at, updated_at
FROM tenants
WHERE id = app_current_tenant();

-- Sem RETURNING: no convite o novo usuário ainda não é visível pela política de SELECT
-- (nem é o usuário do contexto, nem tem membership). O backend já conhece o ID que gerou.
-- name: CreateUser :exec
INSERT INTO users (id, email_normalized, display_name, password_hash, status)
VALUES (@id, @email_normalized, @display_name, @password_hash, @status);

-- name: CreateMembership :one
INSERT INTO tenant_memberships (id, tenant_id, user_id, status, invited_by_user_id)
VALUES (@id, app_current_tenant(), @user_id, @status, @invited_by_user_id)
RETURNING id, tenant_id, user_id, status, invited_by_user_id, created_at, updated_at;

-- name: ListMembers :many
SELECT m.id AS membership_id, m.status, u.id AS user_id, u.display_name, u.email_normalized
FROM tenant_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = app_current_tenant()
ORDER BY u.display_name, m.id;

-- name: CreateSession :one
INSERT INTO auth_sessions (id, user_id, token_hash, active_tenant_id, idle_expires_at, absolute_expires_at)
VALUES (@id, app_current_user(), @token_hash, @active_tenant_id, @idle_expires_at, @absolute_expires_at)
RETURNING id, user_id, active_tenant_id, idle_expires_at, absolute_expires_at;

-- name: RevokeSession :execrows
UPDATE auth_sessions
SET revoked_at = now(), revoke_reason = @reason
WHERE id = @id AND user_id = app_current_user() AND revoked_at IS NULL;

-- auth_find_login, auth_resolve_session e auth_list_my_memberships são chamadas em
-- internal/platform/database/auth.go: o sqlc não infere colunas de funções RETURNS TABLE.
