-- PROVISORIO (docs/adr/0018): custos do projeto.

-- name: CostList :many
SELECT c.id, c.description, c.category, c.origin, c.origin_ref, c.amount_cents, c.status, c.paid_on,
       c.committed_at, c.closed_at, c.version, u.display_name AS created_by_name, c.created_at, c.updated_at
FROM project_costs c
JOIN tenant_memberships m ON m.tenant_id = c.tenant_id AND m.id = c.created_by_membership_id
JOIN users u ON u.id = m.user_id
WHERE c.tenant_id = app_current_tenant() AND c.project_id = @project_id
  AND (sqlc.narg(only_id)::uuid IS NULL OR c.id = sqlc.narg(only_id)::uuid)
ORDER BY c.created_at, c.id
LIMIT 500;

-- name: CostTotals :one
-- Cada estado é um total próprio (não acumulado); cancelados ficam fora.
SELECT COALESCE(sum(amount_cents) FILTER (WHERE status = 'estimated'), 0)::bigint AS estimated_cents,
       COALESCE(sum(amount_cents) FILTER (WHERE status = 'committed'), 0)::bigint AS committed_cents,
       COALESCE(sum(amount_cents) FILTER (WHERE status = 'paid'), 0)::bigint AS paid_cents
FROM project_costs
WHERE tenant_id = app_current_tenant() AND project_id = @project_id;

-- name: CostCreate :exec
INSERT INTO project_costs (id, tenant_id, project_id, description, category, origin, origin_ref, amount_cents,
                           created_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, @description, @category, @origin, @origin_ref, @amount_cents,
        @created_by_membership_id);

-- name: CostLock :one
SELECT id, status, version FROM project_costs
WHERE tenant_id = app_current_tenant() AND project_id = @project_id AND id = @id
FOR UPDATE;

-- name: CostUpdate :execrows
UPDATE project_costs
SET description = @description, category = @category, amount_cents = @amount_cents, status = @status,
    paid_on = @paid_on,
    committed_at = CASE WHEN @status::text = 'committed' AND committed_at IS NULL THEN now() ELSE committed_at END,
    closed_at = CASE WHEN @status::text IN ('paid', 'cancelled') THEN now() ELSE NULL END,
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;
