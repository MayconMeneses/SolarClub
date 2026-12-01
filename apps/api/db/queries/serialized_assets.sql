-- PROVISORIO (docs/adr/0024): equipamentos com número de série e histórico.

-- name: AssetList :many
SELECT a.id, a.installation_id, a.kind, a.manufacturer, a.model, a.serial, a.status, a.replaces_asset_id,
       n.id AS replaced_by_asset_id,
       a.closed_reason, a.closed_at, a.version, a.created_at
FROM serialized_assets a
LEFT JOIN serialized_assets n ON n.tenant_id = a.tenant_id AND n.replaces_asset_id = a.id
WHERE a.tenant_id = app_current_tenant() AND a.project_id = @project_id
  AND (sqlc.narg(only_id)::uuid IS NULL OR a.id = sqlc.narg(only_id)::uuid)
ORDER BY a.kind, a.created_at
LIMIT 500;

-- name: AssetEvents :many
SELECT e.asset_id, e.kind, e.related_asset_id, e.reason, u.display_name AS actor_name, e.occurred_at
FROM asset_events e
JOIN serialized_assets a ON a.tenant_id = e.tenant_id AND a.id = e.asset_id
JOIN tenant_memberships m ON m.tenant_id = e.tenant_id AND m.id = e.actor_membership_id
JOIN users u ON u.id = m.user_id
WHERE e.tenant_id = app_current_tenant() AND a.project_id = @project_id
ORDER BY e.occurred_at, e.id;

-- name: AssetCreate :exec
INSERT INTO serialized_assets (id, tenant_id, project_id, installation_id, kind, manufacturer, model, serial, replaces_asset_id,
                               created_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, sqlc.narg(installation_id), @kind, @manufacturer, @model, @serial,
        sqlc.narg(replaces_asset_id), @created_by_membership_id);

-- name: AssetEvent :exec
INSERT INTO asset_events (id, tenant_id, asset_id, kind, related_asset_id, reason, actor_membership_id)
VALUES (@id, app_current_tenant(), @asset_id, @kind, sqlc.narg(related_asset_id), sqlc.narg(reason), @actor_membership_id);

-- name: AssetLock :one
SELECT id, kind, status, version, installation_id FROM serialized_assets
WHERE tenant_id = app_current_tenant() AND project_id = @project_id AND id = @id
FOR UPDATE;

-- name: AssetClose :execrows
UPDATE serialized_assets
SET status = @status, closed_reason = @closed_reason, closed_at = now(), version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version AND status = 'installed';

-- name: AssetInstallationOK :one
SELECT EXISTS (SELECT 1 FROM installations WHERE tenant_id = app_current_tenant() AND project_id = @project_id
               AND id = @id AND status <> 'cancelled') AS ok;
