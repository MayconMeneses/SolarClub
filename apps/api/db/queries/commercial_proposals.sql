-- PROVISORIO (docs/adr/0011): propostas, versoes e itens. Posse herdada da oportunidade (H6).

-- name: NextCounter :one
-- Proximo numero do contador da empresa; a linha fica bloqueada ate o fim da transacao (H8).
INSERT INTO tenant_counters (tenant_id, name, last_value)
VALUES (app_current_tenant(), @counter_name, 1)
ON CONFLICT (tenant_id, name) DO UPDATE SET last_value = tenant_counters.last_value + 1
RETURNING last_value;

-- name: PropCreate :exec
INSERT INTO proposals (id, tenant_id, opportunity_id, code, title, created_by_membership_id)
VALUES (@id, app_current_tenant(), @opportunity_id, @code, @title, @created_by_membership_id);

-- name: PropCreateVersion :exec
INSERT INTO proposal_versions (id, tenant_id, proposal_id, number, valid_until, notes, subtotal_cents, total_cents,
                               created_by_membership_id)
VALUES (@id, app_current_tenant(), @proposal_id, @number, @valid_until, @notes, @subtotal_cents, @subtotal_cents,
        @created_by_membership_id);

-- name: PropGet :one
SELECT p.id, p.code, p.title, p.opportunity_id, o.title AS opportunity_title, o.customer_id, c.display_name AS customer_name,
       o.owner_membership_id, o.stage AS opportunity_stage, p.created_at
FROM proposals p
JOIN opportunities o ON o.tenant_id = p.tenant_id AND o.id = p.opportunity_id
JOIN customers c ON c.tenant_id = o.tenant_id AND c.id = o.customer_id
WHERE p.tenant_id = app_current_tenant() AND p.id = @id
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid);

-- name: PropListByOpportunity :many
SELECT p.id, p.code, p.title, p.created_at,
       v.number AS latest_number, v.status AS latest_status, v.total_cents AS latest_total_cents
FROM proposals p
JOIN LATERAL (
  SELECT number, status, total_cents FROM proposal_versions
  WHERE tenant_id = p.tenant_id AND proposal_id = p.id ORDER BY number DESC LIMIT 1
) v ON true
WHERE p.tenant_id = app_current_tenant() AND p.opportunity_id = @opportunity_id
ORDER BY p.created_at, p.id;

-- name: PropListVersions :many
SELECT id, number, status, revision, valid_until, notes, subtotal_cents, total_cents, created_at, sent_at, accepted_at
FROM proposal_versions
WHERE tenant_id = app_current_tenant() AND proposal_id = @proposal_id
ORDER BY number;

-- name: PropLockVersion :one
-- Bloqueia a versao para editar, enviar ou aceitar.
SELECT id, number, status, revision, valid_until, notes, subtotal_cents, total_cents, created_at, sent_at, accepted_at
FROM proposal_versions
WHERE tenant_id = app_current_tenant() AND proposal_id = @proposal_id AND number = @number
FOR UPDATE;

-- name: PropGetVersion :one
SELECT id, number, status, revision, valid_until, notes, subtotal_cents, total_cents, created_at, sent_at, accepted_at
FROM proposal_versions
WHERE tenant_id = app_current_tenant() AND proposal_id = @proposal_id AND number = @number;

-- name: PropListLines :many
SELECT id, position, description, quantity::text AS quantity, unit, unit_price_cents, total_cents
FROM proposal_lines
WHERE tenant_id = app_current_tenant() AND version_id = @version_id
ORDER BY position;

-- name: PropDeleteLines :exec
DELETE FROM proposal_lines WHERE tenant_id = app_current_tenant() AND version_id = @version_id;

-- name: PropInsertLine :exec
INSERT INTO proposal_lines (id, tenant_id, version_id, position, description, quantity, unit, unit_price_cents, total_cents)
VALUES (@id, app_current_tenant(), @version_id, @position, @description, CAST(CAST(sqlc.arg(quantity) AS text) AS numeric), @unit,
        @unit_price_cents, @total_cents);

-- name: PropSaveDraft :exec
UPDATE proposal_versions
SET valid_until = @valid_until, notes = @notes, subtotal_cents = @subtotal_cents, total_cents = @subtotal_cents,
    revision = revision + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'draft';

-- name: PropSend :exec
UPDATE proposal_versions SET status = 'sent', sent_at = now()
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'draft';

-- name: PropCopyLines :exec
INSERT INTO proposal_lines (id, tenant_id, version_id, position, description, quantity, unit, unit_price_cents, total_cents)
SELECT gen_random_uuid(), l.tenant_id, sqlc.arg(to_version_id)::uuid, l.position, l.description, l.quantity, l.unit,
       l.unit_price_cents, l.total_cents
FROM proposal_lines l
WHERE l.tenant_id = app_current_tenant() AND l.version_id = sqlc.arg(from_version_id)::uuid;

-- name: PropLock :one
SELECT id FROM proposals WHERE tenant_id = app_current_tenant() AND id = @id FOR UPDATE;

-- name: TenantToday :one
SELECT (now() AT TIME ZONE timezone)::date AS today FROM tenants WHERE id = app_current_tenant();
