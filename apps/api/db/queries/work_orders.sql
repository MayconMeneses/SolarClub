-- PROVISORIO (docs/adr/0027): ordens de servico do chamado de pos-venda.

-- name: WorkOrderList :many
SELECT o.id, o.ticket_id, o.technician_membership_id, u.display_name AS technician_name, o.scheduled_date, o.period,
       o.description, o.status, o.outcome, o.finished_at, o.version, o.created_at, o.updated_at
FROM work_orders o
JOIN tenant_memberships m ON m.tenant_id = o.tenant_id AND m.id = o.technician_membership_id
JOIN users u ON u.id = m.user_id
WHERE o.tenant_id = app_current_tenant() AND o.ticket_id = @ticket_id
ORDER BY (o.status IN ('completed', 'cancelled')), o.scheduled_date, o.created_at;

-- name: WorkOrderCreate :exec
INSERT INTO work_orders (id, tenant_id, ticket_id, technician_membership_id, scheduled_date, period, description,
                         created_by_membership_id)
VALUES (@id, app_current_tenant(), @ticket_id, @technician_membership_id, @scheduled_date, @period, @description,
        @created_by_membership_id);

-- name: WorkOrderLock :one
SELECT id, status, technician_membership_id, scheduled_date, period, version FROM work_orders
WHERE tenant_id = app_current_tenant() AND ticket_id = @ticket_id AND id = @id
FOR UPDATE;

-- name: WorkOrderUpdate :execrows
UPDATE work_orders
SET technician_membership_id = @technician_membership_id, scheduled_date = @scheduled_date, period = @period,
    description = @description, status = @status, outcome = @outcome,
    finished_at = CASE WHEN @status::text IN ('completed', 'cancelled') THEN now() ELSE NULL END,
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;

-- name: WorkOrdersOpen :one
SELECT EXISTS (SELECT 1 FROM work_orders WHERE tenant_id = app_current_tenant() AND ticket_id = @ticket_id
               AND status IN ('scheduled', 'in_progress')) AS open;

-- name: WorkOrderAgenda :many
-- Visitas de pós-venda abertas do período (ADR 0045), no alcance de ticket.record.read (mesmos filtros de TicketActive).
SELECT w.id, w.scheduled_date, w.period, w.status, w.description, w.technician_membership_id,
       u.display_name AS technician_name, t.id AS ticket_id, t.title AS ticket_title,
       j.id AS project_id, j.code AS project_code, j.name AS project_name
FROM work_orders w
JOIN service_tickets t ON t.tenant_id = w.tenant_id AND t.id = w.ticket_id
JOIN projects j ON j.tenant_id = t.tenant_id AND j.id = t.project_id
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
JOIN tenant_memberships m ON m.tenant_id = w.tenant_id AND m.id = w.technician_membership_id
JOIN users u ON u.id = m.user_id
WHERE w.tenant_id = app_current_tenant()
  AND w.scheduled_date BETWEEN @from_date AND @to_date
  AND w.status IN ('scheduled', 'in_progress')
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.tenant_id = j.tenant_id
       AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid))
ORDER BY w.scheduled_date, j.code, w.id
LIMIT 200;
