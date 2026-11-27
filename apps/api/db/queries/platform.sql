-- name: InsertAuditEvent :one
INSERT INTO audit_events (id, tenant_id, actor_type, actor_user_id, action, resource_type, resource_id, outcome, reason, request_id, metadata)
VALUES (@id, app_current_tenant(), @actor_type, @actor_user_id, @action, @resource_type, @resource_id, @outcome, @reason, @request_id, @metadata)
RETURNING id, occurred_at;

-- name: ListAuditEvents :many
SELECT id, occurred_at, actor_type, actor_user_id, action, resource_type, resource_id, outcome
FROM audit_events
WHERE tenant_id = app_current_tenant()
ORDER BY occurred_at DESC, id DESC
LIMIT @max_rows;

-- name: InsertOutboxEvent :one
INSERT INTO outbox_events (id, tenant_id, event_type, aggregate_type, aggregate_id, payload)
VALUES (@id, app_current_tenant(), @event_type, @aggregate_type, @aggregate_id, @payload)
RETURNING id, created_at;
