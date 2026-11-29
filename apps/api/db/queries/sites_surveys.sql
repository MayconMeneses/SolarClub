-- PROVISORIO (docs/adr/0019): site/unidade consumidora do projeto e vistorias.

-- name: SiteOfProject :one
SELECT s.id, s.customer_id, s.label, s.address, s.utility_name, s.uc_number, s.tariff_class, s.connection_type,
       s.avg_monthly_kwh, s.version, s.updated_at
FROM project_sites ps
JOIN customer_sites s ON s.tenant_id = ps.tenant_id AND s.id = ps.site_id
WHERE ps.tenant_id = app_current_tenant() AND ps.project_id = @project_id;

-- name: SiteLockOfProject :one
SELECT s.id, s.version
FROM project_sites ps
JOIN customer_sites s ON s.tenant_id = ps.tenant_id AND s.id = ps.site_id
WHERE ps.tenant_id = app_current_tenant() AND ps.project_id = @project_id
FOR UPDATE OF s;

-- name: SiteCreate :exec
INSERT INTO customer_sites (id, tenant_id, customer_id, label, address, utility_name, uc_number, tariff_class,
                            connection_type, avg_monthly_kwh, created_by_membership_id)
VALUES (@id, app_current_tenant(), @customer_id, @label, @address, @utility_name, @uc_number, @tariff_class,
        @connection_type, @avg_monthly_kwh, @created_by_membership_id);

-- name: SiteLinkProject :exec
INSERT INTO project_sites (tenant_id, project_id, site_id) VALUES (app_current_tenant(), @project_id, @site_id);

-- name: SiteUpdate :execrows
UPDATE customer_sites
SET label = @label, address = @address, utility_name = @utility_name, uc_number = @uc_number,
    tariff_class = @tariff_class, connection_type = @connection_type, avg_monthly_kwh = @avg_monthly_kwh,
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;

-- name: ProjectCustomer :one
SELECT customer_id FROM projects WHERE tenant_id = app_current_tenant() AND id = @id;

-- name: SurveyList :many
SELECT v.id, v.status, v.scheduled_for, v.assignee_membership_id, u.display_name AS assignee_name, v.performed_on,
       v.roof_type, v.usable_area_m2, v.shading_notes, v.findings, v.cancel_reason,
       v.closed_at, v.version, v.created_at, v.updated_at
FROM site_surveys v
JOIN tenant_memberships m ON m.tenant_id = v.tenant_id AND m.id = v.assignee_membership_id
JOIN users u ON u.id = m.user_id
WHERE v.tenant_id = app_current_tenant() AND v.project_id = @project_id
  AND (sqlc.narg(only_id)::uuid IS NULL OR v.id = sqlc.narg(only_id)::uuid)
ORDER BY v.scheduled_for DESC, v.created_at DESC
LIMIT 100;

-- name: SurveyCreate :exec
INSERT INTO site_surveys (id, tenant_id, project_id, scheduled_for, assignee_membership_id, created_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, @scheduled_for, @assignee_membership_id, @created_by_membership_id);

-- name: SurveyLock :one
SELECT id, status, version FROM site_surveys
WHERE tenant_id = app_current_tenant() AND project_id = @project_id AND id = @id
FOR UPDATE;

-- name: SurveyUpdate :execrows
UPDATE site_surveys
SET status = @status, scheduled_for = @scheduled_for, assignee_membership_id = @assignee_membership_id,
    performed_on = @performed_on, roof_type = @roof_type,
    usable_area_m2 = CAST(sqlc.narg(usable_area_m2)::text AS numeric(9,2)), shading_notes = @shading_notes,
    findings = @findings, cancel_reason = @cancel_reason,
    closed_at = CASE WHEN @status::text IN ('done', 'cancelled') THEN now() ELSE NULL END,
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;
