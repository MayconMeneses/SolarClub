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
