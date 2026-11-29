-- PROVISORIO (docs/adr/0017): pendencias, protocolos e fatos externos do projeto.

-- name: PendList :many
SELECT t.id, t.title, t.source, t.status, t.responsible_membership_id, u.display_name AS responsible_name,
       t.next_action, t.next_action_due, t.protocol_number, t.resolution_note, t.closed_at, t.version,
       t.created_at, t.updated_at
FROM project_pendings t
JOIN tenant_memberships m ON m.tenant_id = t.tenant_id AND m.id = t.responsible_membership_id
JOIN users u ON u.id = m.user_id
WHERE t.tenant_id = app_current_tenant() AND t.project_id = @project_id
  AND (sqlc.narg(only_id)::uuid IS NULL OR t.id = sqlc.narg(only_id)::uuid)
ORDER BY (t.status IN ('resolved', 'cancelled')), t.next_action_due NULLS LAST, t.created_at
LIMIT 300;

-- name: PendCreate :exec
INSERT INTO project_pendings (id, tenant_id, project_id, title, source, responsible_membership_id, status,
                              next_action, next_action_due, protocol_number, created_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, @title, @source, @responsible_membership_id, @status,
        @next_action, @next_action_due, @protocol_number, @created_by_membership_id);

-- name: PendLock :one
SELECT id, status, version FROM project_pendings
WHERE tenant_id = app_current_tenant() AND project_id = @project_id AND id = @id
FOR UPDATE;

-- name: PendUpdate :execrows
UPDATE project_pendings
SET title = @title, source = @source, responsible_membership_id = @responsible_membership_id, status = @status,
    next_action = @next_action, next_action_due = @next_action_due, protocol_number = @protocol_number,
    resolution_note = @resolution_note,
    closed_at = CASE WHEN @status::text IN ('resolved', 'cancelled') THEN now() ELSE NULL END,
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;

-- name: PendOverdue :many
-- Atrasadas no alcance de quem pede (mesmos filtros de PrjList); today e a data no fuso da empresa.
SELECT t.id, t.title, t.status, t.next_action, t.next_action_due, t.protocol_number, u.display_name AS responsible_name,
       j.id AS project_id, j.code AS project_code, j.name AS project_name
FROM project_pendings t
JOIN projects j ON j.tenant_id = t.tenant_id AND j.id = t.project_id
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
JOIN tenant_memberships m ON m.tenant_id = t.tenant_id AND m.id = t.responsible_membership_id
JOIN users u ON u.id = m.user_id
WHERE t.tenant_id = app_current_tenant() AND t.status IN ('open', 'waiting_external')
  AND t.next_action_due < sqlc.arg(today)::date
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm
       WHERE pm.tenant_id = j.tenant_id AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid))
ORDER BY t.next_action_due, t.id
LIMIT 300;

-- name: FactList :many
SELECT f.id, f.kind, f.occurred_on, f.evidence_source, f.protocol_number, u.display_name AS recorded_by_name, f.recorded_at
FROM project_facts f
JOIN tenant_memberships m ON m.tenant_id = f.tenant_id AND m.id = f.recorded_by_membership_id
JOIN users u ON u.id = m.user_id
WHERE f.tenant_id = app_current_tenant() AND f.project_id = @project_id
ORDER BY f.occurred_on, f.recorded_at;

-- name: FactCreate :exec
INSERT INTO project_facts (id, tenant_id, project_id, kind, occurred_on, evidence_source, protocol_number, recorded_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, @kind, @occurred_on, @evidence_source, @protocol_number, @recorded_by_membership_id);
