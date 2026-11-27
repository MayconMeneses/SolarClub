-- name: ListVisibleRoles :many
SELECT id, tenant_id, key, name, is_system
FROM roles
ORDER BY is_system DESC, key;

-- name: GetSystemRoleByKey :one
SELECT id, tenant_id, key, name, is_system
FROM roles
WHERE key = @key AND tenant_id IS NULL;

-- name: CreateTenantRole :one
INSERT INTO roles (id, tenant_id, key, name, description)
VALUES (@id, app_current_tenant(), @key, @name, @description)
RETURNING id, tenant_id, key, name, is_system;

-- name: AssignRole :one
INSERT INTO role_assignments (id, tenant_id, membership_id, role_id, scope_type, scope_id, granted_by_user_id, expires_at)
VALUES (@id, app_current_tenant(), @membership_id, @role_id, @scope_type, @scope_id, @granted_by_user_id, @expires_at)
RETURNING id, tenant_id, membership_id, role_id, scope_type, scope_id, valid_from, expires_at;

-- Permissões efetivas de um membership: atribuições ativas e não expiradas → papéis → concessões.
-- name: ListEffectivePermissions :many
SELECT DISTINCT g.permission_code, g.scope, a.scope_type, a.scope_id
FROM role_assignments a
JOIN roles r ON r.id = a.role_id
JOIN permission_grants g ON g.role_id = r.id
WHERE a.tenant_id = app_current_tenant()
  AND a.membership_id = @membership_id
  AND a.revoked_at IS NULL
  AND a.valid_from <= now()
  AND (a.expires_at IS NULL OR a.expires_at > now())
ORDER BY g.permission_code, g.scope;
