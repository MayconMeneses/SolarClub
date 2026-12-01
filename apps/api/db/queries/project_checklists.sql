-- PROVISORIO (docs/adr/0022): checklist aplicado ao projeto e respostas.

-- name: PchkAvailable :many
SELECT DISTINCT ON (t.id) t.id AS template_id, t.name, v.number,
       (SELECT count(*) FROM checklist_items i WHERE i.tenant_id = v.tenant_id AND i.version_id = v.id)::integer AS item_count
FROM checklist_templates t
JOIN checklist_versions v ON v.tenant_id = t.tenant_id AND v.template_id = t.id AND v.status = 'published'
WHERE t.tenant_id = app_current_tenant() AND t.archived_at IS NULL
ORDER BY t.id, v.number DESC;

-- name: PchkLatestOfTemplate :one
SELECT v.id, t.archived_at FROM checklist_templates t
JOIN checklist_versions v ON v.tenant_id = t.tenant_id AND v.template_id = t.id AND v.status = 'published'
WHERE t.tenant_id = app_current_tenant() AND t.id = @template_id
ORDER BY v.number DESC
LIMIT 1;

-- name: PchkCreate :exec
INSERT INTO project_checklists (id, tenant_id, project_id, version_id, survey_id, installation_id, created_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, @version_id, sqlc.narg(survey_id), sqlc.narg(installation_id), @created_by_membership_id);

-- name: PchkList :many
SELECT c.id, c.status, c.survey_id, c.installation_id, c.version_id, t.id AS template_id, t.name AS template_name, v.number AS version_number,
       v.requirements_source, c.closed_at, u.display_name AS closed_by_name, c.version, c.created_at
FROM project_checklists c
JOIN checklist_versions v ON v.tenant_id = c.tenant_id AND v.id = c.version_id
JOIN checklist_templates t ON t.tenant_id = v.tenant_id AND t.id = v.template_id
LEFT JOIN tenant_memberships m ON m.tenant_id = c.tenant_id AND m.id = c.closed_by_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE c.tenant_id = app_current_tenant() AND c.project_id = @project_id
  AND (sqlc.narg(only_id)::uuid IS NULL OR c.id = sqlc.narg(only_id)::uuid)
ORDER BY c.created_at DESC
LIMIT 50;

-- name: PchkItems :many
SELECT i.id, i.position, i.label, i.kind, i.required, i.help_text,
       r.checked, r.text_value, r.document_id, d.original_name AS document_name, u.display_name AS answered_by_name, r.answered_at
FROM checklist_items i
LEFT JOIN checklist_responses r ON r.tenant_id = i.tenant_id AND r.checklist_id = @checklist_id AND r.item_id = i.id
LEFT JOIN documents d ON d.tenant_id = r.tenant_id AND d.id = r.document_id
LEFT JOIN tenant_memberships m ON m.tenant_id = r.tenant_id AND m.id = r.answered_by_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE i.tenant_id = app_current_tenant() AND i.version_id = @version_id
ORDER BY i.position;

-- name: PchkLock :one
SELECT id, status, version, version_id FROM project_checklists
WHERE tenant_id = app_current_tenant() AND project_id = @project_id AND id = @id
FOR UPDATE;

-- name: PchkItemKind :one
SELECT kind FROM checklist_items WHERE tenant_id = app_current_tenant() AND version_id = @version_id AND id = @id;

-- name: PchkEvidenceOK :one
SELECT EXISTS (
  SELECT 1 FROM documents d JOIN projects j ON j.tenant_id = d.tenant_id AND j.opportunity_id = d.opportunity_id
  WHERE d.tenant_id = app_current_tenant() AND d.id = @document_id AND j.id = @project_id
    AND d.kind = 'site_photo' AND d.status = 'verified') AS ok;

-- name: PchkUpsertResponse :exec
INSERT INTO checklist_responses (id, tenant_id, checklist_id, item_id, checked, text_value, document_id, answered_by_membership_id)
VALUES (@id, app_current_tenant(), @checklist_id, @item_id, sqlc.narg(checked), sqlc.narg(text_value), sqlc.narg(document_id),
        @answered_by_membership_id)
ON CONFLICT (tenant_id, checklist_id, item_id) DO UPDATE
SET checked = EXCLUDED.checked, text_value = EXCLUDED.text_value, document_id = EXCLUDED.document_id,
    answered_by_membership_id = EXCLUDED.answered_by_membership_id, answered_at = now();

-- name: PchkDeleteResponse :exec
DELETE FROM checklist_responses WHERE tenant_id = app_current_tenant() AND checklist_id = @checklist_id AND item_id = @item_id;

-- name: PchkBump :exec
UPDATE project_checklists SET version = version + 1 WHERE tenant_id = app_current_tenant() AND id = @id;

-- name: PchkMissing :many
SELECT i.position, i.kind FROM checklist_items i
WHERE i.tenant_id = app_current_tenant() AND i.version_id = @version_id AND i.required
  AND NOT EXISTS (SELECT 1 FROM checklist_responses r WHERE r.tenant_id = i.tenant_id AND r.checklist_id = @checklist_id
                  AND r.item_id = i.id AND (i.kind <> 'check' OR r.checked))
ORDER BY i.position;

-- name: PchkBadEvidence :many
SELECT i.position FROM checklist_responses r
JOIN checklist_items i ON i.tenant_id = r.tenant_id AND i.id = r.item_id
JOIN project_checklists c ON c.tenant_id = r.tenant_id AND c.id = r.checklist_id
WHERE r.tenant_id = app_current_tenant() AND r.checklist_id = @checklist_id AND r.document_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM documents d JOIN projects j ON j.tenant_id = d.tenant_id AND j.opportunity_id = d.opportunity_id
                  WHERE d.tenant_id = r.tenant_id AND d.id = r.document_id AND j.id = c.project_id
                    AND d.kind = 'site_photo' AND d.status = 'verified')
ORDER BY i.position;

-- name: PchkClose :exec
UPDATE project_checklists
SET status = @status, closed_at = now(), closed_by_membership_id = @closed_by_membership_id, version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'open';

-- name: PchkCancelOpenOfSurvey :execrows
UPDATE project_checklists
SET status = 'cancelled', closed_at = now(), closed_by_membership_id = @closed_by_membership_id, version = version + 1
WHERE tenant_id = app_current_tenant() AND survey_id = @survey_id AND status = 'open';

-- name: PchkOpenOfSurvey :one
SELECT count(*)::integer AS open FROM project_checklists
WHERE tenant_id = app_current_tenant() AND survey_id = @survey_id AND status = 'open';
