-- PROVISORIO (docs/adr/0021): modelos de checklist versionados.

-- name: ChkListTemplates :many
SELECT t.id, t.name, t.archived_at, t.version, t.updated_at,
       (SELECT COALESCE(max(v.number), 0) FROM checklist_versions v
        WHERE v.tenant_id = t.tenant_id AND v.template_id = t.id AND v.status = 'published')::integer AS published_number,
       EXISTS (SELECT 1 FROM checklist_versions v
               WHERE v.tenant_id = t.tenant_id AND v.template_id = t.id AND v.status = 'draft') AS has_draft
FROM checklist_templates t
WHERE t.tenant_id = app_current_tenant()
ORDER BY t.archived_at IS NOT NULL, lower(t.name)
LIMIT 200;

-- name: ChkGetTemplate :one
SELECT id, name, archived_at, version, created_at, updated_at
FROM checklist_templates WHERE tenant_id = app_current_tenant() AND id = @id;

-- name: ChkLockTemplate :one
SELECT id, version FROM checklist_templates
WHERE tenant_id = app_current_tenant() AND id = @id
FOR UPDATE;

-- name: ChkCreateTemplate :exec
INSERT INTO checklist_templates (id, tenant_id, name, created_by_membership_id)
VALUES (@id, app_current_tenant(), @name, @created_by_membership_id);

-- name: ChkUpdateTemplate :execrows
UPDATE checklist_templates
SET name = @name,
    archived_at = CASE WHEN @archived::boolean THEN COALESCE(archived_at, now()) ELSE NULL END,
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;

-- name: ChkListVersions :many
SELECT v.id, v.number, v.status, v.published_at, v.updated_at,
       (SELECT count(*) FROM checklist_items i WHERE i.tenant_id = v.tenant_id AND i.version_id = v.id)::integer AS item_count
FROM checklist_versions v
WHERE v.tenant_id = app_current_tenant() AND v.template_id = @template_id
ORDER BY v.number DESC;

-- name: ChkGetVersion :one
SELECT v.id, v.number, v.status, v.requirements_source, v.revision, v.published_at, v.updated_at,
       u.display_name AS published_by_name
FROM checklist_versions v
LEFT JOIN tenant_memberships m ON m.tenant_id = v.tenant_id AND m.id = v.published_by_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE v.tenant_id = app_current_tenant() AND v.template_id = @template_id AND v.number = @number;

-- name: ChkLockVersion :one
SELECT id, status, revision FROM checklist_versions
WHERE tenant_id = app_current_tenant() AND template_id = @template_id AND number = @number
FOR UPDATE;

-- name: ChkLatestPublished :one
SELECT id, number, requirements_source FROM checklist_versions
WHERE tenant_id = app_current_tenant() AND template_id = @template_id AND status = 'published'
ORDER BY number DESC
LIMIT 1;

-- name: ChkNextNumber :one
SELECT (COALESCE(max(number), 0) + 1)::integer AS next FROM checklist_versions
WHERE tenant_id = app_current_tenant() AND template_id = @template_id;

-- name: ChkCreateVersion :exec
INSERT INTO checklist_versions (id, tenant_id, template_id, number, requirements_source, created_by_membership_id)
VALUES (@id, app_current_tenant(), @template_id, @number, @requirements_source, @created_by_membership_id);

-- name: ChkSaveDraft :exec
UPDATE checklist_versions SET requirements_source = @requirements_source, revision = revision + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'draft';

-- name: ChkPublish :exec
UPDATE checklist_versions
SET status = 'published', published_at = now(), published_by_membership_id = @published_by_membership_id,
    revision = revision + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'draft';

-- name: ChkListItems :many
SELECT id, position, label, kind, required, help_text FROM checklist_items
WHERE tenant_id = app_current_tenant() AND version_id = @version_id
ORDER BY position;

-- name: ChkDeleteItems :exec
DELETE FROM checklist_items WHERE tenant_id = app_current_tenant() AND version_id = @version_id;

-- name: ChkInsertItem :exec
INSERT INTO checklist_items (id, tenant_id, version_id, position, label, kind, required, help_text)
VALUES (@id, app_current_tenant(), @version_id, @position, @label, @kind, @required, @help_text);
