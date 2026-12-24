-- PROVISORIO (docs/adr/0023): instalação, equipe e agenda.

-- name: InstList :many
SELECT i.id, i.status, i.blocked_reason, i.materials_checked_at, mc.display_name AS materials_checked_by_name,
       i.completed_at, cu.display_name AS completed_by_name, i.exception_reason, i.cancel_reason, i.version,
       i.created_at, i.updated_at
FROM installations i
LEFT JOIN tenant_memberships m1 ON m1.tenant_id = i.tenant_id AND m1.id = i.materials_checked_by
LEFT JOIN users mc ON mc.id = m1.user_id
LEFT JOIN tenant_memberships m2 ON m2.tenant_id = i.tenant_id AND m2.id = i.completed_by
LEFT JOIN users cu ON cu.id = m2.user_id
WHERE i.tenant_id = app_current_tenant() AND i.project_id = @project_id
  AND (sqlc.narg(only_id)::uuid IS NULL OR i.id = sqlc.narg(only_id)::uuid)
ORDER BY i.created_at DESC
LIMIT 20;

-- name: InstTeam :many
SELECT a.membership_id, u.display_name, a.created_at
FROM installation_assignments a
JOIN tenant_memberships m ON m.tenant_id = a.tenant_id AND m.id = a.membership_id
JOIN users u ON u.id = m.user_id
WHERE a.tenant_id = app_current_tenant() AND a.installation_id = @installation_id
ORDER BY u.display_name;

-- name: InstVisits :many
SELECT id, visit_date, period, notes FROM installation_visits
WHERE tenant_id = app_current_tenant() AND installation_id = @installation_id
ORDER BY visit_date, period;

-- name: InstCreate :exec
INSERT INTO installations (id, tenant_id, project_id, created_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, @created_by_membership_id);

-- name: InstHasActive :one
SELECT EXISTS (SELECT 1 FROM installations WHERE tenant_id = app_current_tenant() AND project_id = @project_id
               AND status NOT IN ('completed', 'cancelled')) AS active;

-- name: InstLock :one
SELECT id, status, version FROM installations
WHERE tenant_id = app_current_tenant() AND project_id = @project_id AND id = @id
FOR UPDATE;

-- name: InstSetStatus :execrows
UPDATE installations
SET status = @status, blocked_reason = sqlc.narg(blocked_reason), cancel_reason = sqlc.narg(cancel_reason),
    materials_checked_at = CASE WHEN @status::text = 'material_checked' THEN now() ELSE materials_checked_at END,
    materials_checked_by = CASE WHEN @status::text = 'material_checked' THEN @actor::uuid ELSE materials_checked_by END,
    completed_at = CASE WHEN @status::text = 'completed' THEN now() ELSE NULL END,
    completed_by = CASE WHEN @status::text = 'completed' THEN @actor::uuid ELSE NULL END,
    exception_reason = sqlc.narg(exception_reason),
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;

-- name: InstTeamCount :one
SELECT count(*)::integer AS n FROM installation_assignments WHERE tenant_id = app_current_tenant() AND installation_id = @installation_id;

-- name: InstChecklistCounts :one
SELECT count(*) FILTER (WHERE status = 'open')::integer AS open,
       count(*) FILTER (WHERE status = 'completed')::integer AS completed
FROM project_checklists WHERE tenant_id = app_current_tenant() AND installation_id = @installation_id;

-- name: InstCancelOpenChecklists :execrows
UPDATE project_checklists
SET status = 'cancelled', closed_at = now(), closed_by_membership_id = @closed_by_membership_id, version = version + 1
WHERE tenant_id = app_current_tenant() AND installation_id = @installation_id AND status = 'open';

-- name: InstIsProjectMember :one
SELECT EXISTS (SELECT 1 FROM project_members WHERE tenant_id = app_current_tenant() AND project_id = @project_id
               AND membership_id = @membership_id) AS member;

-- name: InstAssign :execrows
INSERT INTO installation_assignments (tenant_id, installation_id, membership_id, created_by_membership_id)
VALUES (app_current_tenant(), @installation_id, @membership_id, @created_by_membership_id)
ON CONFLICT DO NOTHING;

-- name: InstUnassign :execrows
DELETE FROM installation_assignments
WHERE tenant_id = app_current_tenant() AND installation_id = @installation_id AND membership_id = @membership_id;

-- name: InstAddVisit :exec
INSERT INTO installation_visits (id, tenant_id, installation_id, visit_date, period, notes, created_by_membership_id)
VALUES (@id, app_current_tenant(), @installation_id, @visit_date, @period, @notes, @created_by_membership_id);

-- name: InstRemoveVisit :execrows
DELETE FROM installation_visits WHERE tenant_id = app_current_tenant() AND installation_id = @installation_id AND id = @id;

-- name: InstMemberAssignedActive :one
SELECT EXISTS (SELECT 1 FROM installation_assignments a
               JOIN installations i ON i.tenant_id = a.tenant_id AND i.id = a.installation_id
               WHERE a.tenant_id = app_current_tenant() AND i.project_id = @project_id AND a.membership_id = @membership_id
                 AND i.status NOT IN ('completed', 'cancelled')) AS assigned;

-- name: InstAgenda :many
-- Agenda no alcance da pessoa: empresa → tudo; vendedor → projetos das próprias vendas; projeto → vinculados.
SELECT v.id, v.visit_date, v.period, v.notes, i.id AS installation_id, i.status AS installation_status,
       j.id AS project_id, j.code AS project_code, j.name AS project_name
FROM installation_visits v
JOIN installations i ON i.tenant_id = v.tenant_id AND i.id = v.installation_id
JOIN projects j ON j.tenant_id = i.tenant_id AND j.id = i.project_id
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
WHERE v.tenant_id = app_current_tenant()
  AND v.visit_date BETWEEN @from_date AND @to_date
  AND i.status NOT IN ('completed', 'cancelled')
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.tenant_id = j.tenant_id
       AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid))
ORDER BY v.visit_date, v.period, j.code
LIMIT 200;

-- name: InstAgendaTeam :many
-- Equipe das instalações que aparecem na agenda (ADR 0045), numa consulta só.
SELECT a.installation_id, a.membership_id, u.display_name
FROM installation_assignments a
JOIN tenant_memberships m ON m.tenant_id = a.tenant_id AND m.id = a.membership_id
JOIN users u ON u.id = m.user_id
WHERE a.tenant_id = app_current_tenant() AND a.installation_id = ANY (@installation_ids::uuid[])
ORDER BY u.display_name, a.membership_id;
