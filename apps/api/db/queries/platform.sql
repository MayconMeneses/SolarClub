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

-- Cursor inicial do SSE: começa do evento mais recente da empresa, sem reenviar histórico.
-- name: CurrentOutboxSeq :one
SELECT COALESCE(max(seq), 0)::bigint AS seq FROM outbox_events WHERE tenant_id = app_current_tenant();

-- name: ListOutboxAfter :many
SELECT seq, event_type, aggregate_id, payload, created_at
FROM outbox_events
WHERE tenant_id = app_current_tenant() AND seq > @after_seq::bigint
ORDER BY seq
LIMIT @max_rows;

-- name: MemberProjectIDs :many
-- Projetos a que a pessoa está vinculada agora: alcance dos avisos de quem tem escopo de projeto (ADR 0050).
SELECT project_id FROM project_members WHERE tenant_id = app_current_tenant() AND membership_id = @membership_id;
