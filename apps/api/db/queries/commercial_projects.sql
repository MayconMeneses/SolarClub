-- PROVISORIO (docs/adr/0011): aceite e projetos. Posse herdada da oportunidade de origem (H6).

-- name: PropAccept :exec
UPDATE proposal_versions SET status = 'accepted', accepted_at = now()
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'sent';

-- name: CrmMarkWon :exec
UPDATE opportunities
SET stage = 'won', lost_reason = NULL, closed_at = now(), version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND stage NOT IN ('won', 'lost');

-- name: PrjCreate :exec
INSERT INTO projects (id, tenant_id, code, name, customer_id, opportunity_id, proposal_id, proposal_version_id,
                      total_cents, created_by_membership_id)
VALUES (@id, app_current_tenant(), @code, @name, @customer_id, @opportunity_id, @proposal_id, @proposal_version_id,
        @total_cents, @created_by_membership_id);

-- name: PrjCopyItems :exec
INSERT INTO project_items (id, tenant_id, project_id, position, description, quantity, unit, unit_price_cents, total_cents)
SELECT gen_random_uuid(), l.tenant_id, sqlc.arg(project_id)::uuid, l.position, l.description, l.quantity, l.unit,
       l.unit_price_cents, l.total_cents
FROM proposal_lines l
WHERE l.tenant_id = app_current_tenant() AND l.version_id = sqlc.arg(version_id)::uuid;

-- name: PrjIDByVersion :one
SELECT id FROM projects WHERE tenant_id = app_current_tenant() AND proposal_version_id = @version_id;

-- name: PrjGet :one
SELECT j.id, j.code, j.name, j.status, j.customer_id, c.display_name AS customer_name, j.opportunity_id,
       j.proposal_id, p.code AS proposal_code, v.number AS proposal_version_number, j.total_cents, j.created_at,
       COALESCE((SELECT i.status FROM installations i WHERE i.tenant_id = j.tenant_id AND i.project_id = j.id
                 ORDER BY i.id DESC LIMIT 1), '')::text AS installation_status
FROM projects j
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
JOIN customers c ON c.tenant_id = j.tenant_id AND c.id = j.customer_id
JOIN proposals p ON p.tenant_id = j.tenant_id AND p.id = j.proposal_id
JOIN proposal_versions v ON v.tenant_id = j.tenant_id AND v.id = j.proposal_version_id
WHERE j.tenant_id = app_current_tenant() AND j.id = @id
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm
       WHERE pm.tenant_id = j.tenant_id AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid));

-- name: PrjList :many
SELECT j.id, j.code, j.name, j.status, j.customer_id, c.display_name AS customer_name, j.opportunity_id,
       j.proposal_id, p.code AS proposal_code, v.number AS proposal_version_number, j.total_cents, j.created_at,
       COALESCE((SELECT i.status FROM installations i WHERE i.tenant_id = j.tenant_id AND i.project_id = j.id
                 ORDER BY i.id DESC LIMIT 1), '')::text AS installation_status
FROM projects j
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
JOIN customers c ON c.tenant_id = j.tenant_id AND c.id = j.customer_id
JOIN proposals p ON p.tenant_id = j.tenant_id AND p.id = j.proposal_id
JOIN proposal_versions v ON v.tenant_id = j.tenant_id AND v.id = j.proposal_version_id
WHERE j.tenant_id = app_current_tenant()
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm
       WHERE pm.tenant_id = j.tenant_id AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid))
  AND (sqlc.narg(search)::text IS NULL
       OR position(search_fold(sqlc.narg(search)::text) IN search_fold(j.code)) > 0
       OR position(search_fold(sqlc.narg(search)::text) IN search_fold(j.name)) > 0
       OR position(search_fold(sqlc.narg(search)::text) IN search_fold(c.display_name)) > 0)
  AND (sqlc.narg(after_id)::uuid IS NULL OR j.id > sqlc.narg(after_id)::uuid)
ORDER BY j.id
LIMIT @page_size;

-- name: PrjListItems :many
SELECT position, description, quantity::text AS quantity, unit, unit_price_cents, total_cents
FROM project_items
WHERE tenant_id = app_current_tenant() AND project_id = @project_id
ORDER BY position;

-- name: PrjMembers :many
SELECT pm.membership_id, u.display_name, pm.created_at
FROM project_members pm
JOIN tenant_memberships m ON m.tenant_id = pm.tenant_id AND m.id = pm.membership_id
JOIN users u ON u.id = m.user_id
WHERE pm.tenant_id = app_current_tenant() AND pm.project_id = @project_id
ORDER BY u.display_name, pm.membership_id;

-- name: PrjAddMember :execrows
INSERT INTO project_members (id, tenant_id, project_id, membership_id, added_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, @membership_id, @added_by_membership_id)
ON CONFLICT (tenant_id, project_id, membership_id) DO NOTHING;

-- name: PrjRemoveMember :execrows
DELETE FROM project_members
WHERE tenant_id = app_current_tenant() AND project_id = @project_id AND membership_id = @membership_id;
