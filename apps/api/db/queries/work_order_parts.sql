-- PROVISORIO (docs/adr/0052): pecas usadas na visita de pos-venda.

-- name: WorkOrderPartList :many
SELECT p.id, p.work_order_id, p.description, p.quantity::text AS quantity, p.unit, u.display_name AS added_by_name, p.created_at
FROM work_order_parts p
JOIN work_orders o ON o.tenant_id = p.tenant_id AND o.id = p.work_order_id
JOIN tenant_memberships m ON m.tenant_id = p.tenant_id AND m.id = p.added_by_membership_id
JOIN users u ON u.id = m.user_id
WHERE p.tenant_id = app_current_tenant() AND o.ticket_id = @ticket_id AND p.removed_at IS NULL
ORDER BY p.created_at, p.id;

-- name: WorkOrderPartAdd :exec
INSERT INTO work_order_parts (id, tenant_id, work_order_id, description, quantity, unit, added_by_membership_id)
VALUES (@id, app_current_tenant(), @work_order_id, @description, CAST(CAST(sqlc.arg(quantity) AS text) AS numeric), @unit,
        @added_by_membership_id);

-- name: WorkOrderPartRemove :one
UPDATE work_order_parts SET removed_at = now(), removed_by_membership_id = @removed_by_membership_id::uuid
WHERE tenant_id = app_current_tenant() AND work_order_id = @work_order_id AND id = @id AND removed_at IS NULL
RETURNING description, quantity::text AS quantity, unit;
