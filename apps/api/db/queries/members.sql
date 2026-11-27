-- Consultas de membros da empresa ativa. Rodam em database.InTenantTx.

-- Membership ativo do usuário do contexto na empresa do contexto.
-- name: GetMyActiveMembership :one
SELECT id, status FROM tenant_memberships
WHERE tenant_id = app_current_tenant() AND user_id = app_current_user() AND status = 'active';

-- name: ListMembersPage :many
SELECT m.id AS membership_id, m.user_id, m.status, u.display_name, u.email_normalized
FROM tenant_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = app_current_tenant()
  AND (sqlc.narg(after_id)::uuid IS NULL OR m.id > sqlc.narg(after_id)::uuid)
ORDER BY m.id
LIMIT @page_size;

-- name: GetMembershipForRevoke :one
SELECT m.id, m.user_id, m.status,
       EXISTS (
         SELECT 1 FROM role_assignments a JOIN roles r ON r.id = a.role_id
         WHERE a.tenant_id = m.tenant_id AND a.membership_id = m.id AND a.revoked_at IS NULL
           AND r.tenant_id IS NULL AND r.key = 'owner'
       ) AS is_owner
FROM tenant_memberships m
WHERE m.tenant_id = app_current_tenant() AND m.id = @id
FOR UPDATE OF m;

-- name: RevokeMembership :execrows
UPDATE tenant_memberships SET status = 'revoked'
WHERE tenant_id = app_current_tenant() AND id = @id AND status <> 'revoked';

-- name: RevokeRoleAssignments :execrows
UPDATE role_assignments SET revoked_at = now()
WHERE tenant_id = app_current_tenant() AND membership_id = @membership_id AND revoked_at IS NULL;
