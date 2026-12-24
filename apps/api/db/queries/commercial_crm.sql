-- PROVISÓRIO (docs/adr/0011): clientes, contatos, oportunidades e atividades da Fase 4.
-- Posse (H6): sqlc.narg(owner) NULL = escopo de empresa; preenchido = só registros daquele responsável.

-- name: CrmIsActiveMember :one
SELECT EXISTS (
  SELECT 1 FROM tenant_memberships
  WHERE tenant_id = app_current_tenant() AND id = @membership_id AND status = 'active'
) AS ok;

-- name: CrmListCustomers :many
SELECT c.id, c.kind, c.display_name, c.owner_membership_id, c.version, c.created_at
FROM customers c
WHERE c.tenant_id = app_current_tenant()
  AND (sqlc.narg(owner)::uuid IS NULL OR c.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(search)::text IS NULL
       OR position(search_fold(sqlc.narg(search)::text) IN search_fold(c.display_name)) > 0
       OR EXISTS (SELECT 1 FROM contacts ct WHERE ct.tenant_id = c.tenant_id AND ct.customer_id = c.id
                  AND position(search_fold(sqlc.narg(search)::text) IN search_fold(ct.name)) > 0))
  AND (sqlc.narg(after_id)::uuid IS NULL OR c.id > sqlc.narg(after_id)::uuid)
ORDER BY c.id
LIMIT @page_size;

-- name: CrmGetCustomer :one
SELECT c.id, c.kind, c.display_name, c.owner_membership_id, c.version, c.created_at
FROM customers c
WHERE c.tenant_id = app_current_tenant() AND c.id = @id
  AND (sqlc.narg(owner)::uuid IS NULL OR c.owner_membership_id = sqlc.narg(owner)::uuid);

-- name: CrmUpdateCustomer :one
UPDATE customers
SET kind = @kind, display_name = @display_name, owner_membership_id = @owner_membership_id, version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version
  AND (sqlc.narg(owner)::uuid IS NULL OR owner_membership_id = sqlc.narg(owner)::uuid)
RETURNING id, kind, display_name, owner_membership_id, version, created_at;

-- name: CrmListContacts :many
SELECT id, customer_id, name, email, phone, created_at
FROM contacts
WHERE tenant_id = app_current_tenant() AND customer_id = @customer_id
ORDER BY id;

-- name: CrmCreateOpportunity :one
INSERT INTO opportunities (id, tenant_id, customer_id, owner_membership_id, title, estimated_value_cents,
                           next_action, next_action_due)
VALUES (@id, app_current_tenant(), @customer_id, @owner_membership_id, @title, @estimated_value_cents,
        @next_action, @next_action_due)
RETURNING id;

-- name: CrmListOpportunities :many
SELECT o.id, o.customer_id, c.display_name AS customer_name, o.owner_membership_id, u.display_name AS owner_name,
       o.title, o.stage, o.estimated_value_cents, o.next_action, o.next_action_due, o.lost_reason, o.closed_at,
       o.version, o.created_at, o.updated_at,
       COALESCE(o.stage NOT IN ('won', 'lost') AND o.next_action_due <
                (SELECT (now() AT TIME ZONE tz.timezone)::date FROM tenants tz WHERE tz.id = o.tenant_id), false)::boolean AS next_action_overdue
FROM opportunities o
JOIN customers c ON c.tenant_id = o.tenant_id AND c.id = o.customer_id
JOIN tenant_memberships m ON m.tenant_id = o.tenant_id AND m.id = o.owner_membership_id
JOIN users u ON u.id = m.user_id
WHERE o.tenant_id = app_current_tenant()
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(stage)::text IS NULL OR o.stage = sqlc.narg(stage)::text)
  AND (sqlc.narg(customer_id)::uuid IS NULL OR o.customer_id = sqlc.narg(customer_id)::uuid)
  AND (sqlc.narg(search)::text IS NULL
       OR position(search_fold(sqlc.narg(search)::text) IN search_fold(o.title)) > 0
       OR position(search_fold(sqlc.narg(search)::text) IN search_fold(c.display_name)) > 0)
  AND (sqlc.narg(after_id)::uuid IS NULL OR o.id > sqlc.narg(after_id)::uuid)
ORDER BY o.id
LIMIT @page_size;

-- name: CrmGetOpportunity :one
SELECT o.id, o.customer_id, c.display_name AS customer_name, o.owner_membership_id, u.display_name AS owner_name,
       o.title, o.stage, o.estimated_value_cents, o.next_action, o.next_action_due, o.lost_reason, o.closed_at,
       o.version, o.created_at, o.updated_at,
       COALESCE(o.stage NOT IN ('won', 'lost') AND o.next_action_due <
                (SELECT (now() AT TIME ZONE tz.timezone)::date FROM tenants tz WHERE tz.id = o.tenant_id), false)::boolean AS next_action_overdue
FROM opportunities o
JOIN customers c ON c.tenant_id = o.tenant_id AND c.id = o.customer_id
JOIN tenant_memberships m ON m.tenant_id = o.tenant_id AND m.id = o.owner_membership_id
JOIN users u ON u.id = m.user_id
WHERE o.tenant_id = app_current_tenant() AND o.id = @id
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid);

-- Lê a oportunidade bloqueando a linha (atualizações e aceite).
-- name: CrmLockOpportunity :one
SELECT id, customer_id, owner_membership_id, stage, version
FROM opportunities
WHERE tenant_id = app_current_tenant() AND id = @id
  AND (sqlc.narg(owner)::uuid IS NULL OR owner_membership_id = sqlc.narg(owner)::uuid)
FOR UPDATE;

-- name: CrmUpdateOpportunity :execrows
UPDATE opportunities
SET title = @title, stage = @stage, owner_membership_id = @owner_membership_id,
    estimated_value_cents = @estimated_value_cents, next_action = @next_action, next_action_due = @next_action_due,
    lost_reason = @lost_reason,
    closed_at = CASE WHEN @stage::text IN ('won', 'lost') THEN COALESCE(closed_at, now()) ELSE NULL END,
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;

-- name: CrmInsertActivity :one
INSERT INTO opportunity_activities (id, tenant_id, opportunity_id, author_membership_id, kind, body, occurred_at)
VALUES (@id, app_current_tenant(), @opportunity_id, @author_membership_id, @kind, @body, @occurred_at)
RETURNING id, created_at;

-- name: CrmListActivities :many
SELECT a.id, a.kind, a.body, a.occurred_at, a.created_at, a.author_membership_id, u.display_name AS author_name
FROM opportunity_activities a
JOIN tenant_memberships m ON m.tenant_id = a.tenant_id AND m.id = a.author_membership_id
JOIN users u ON u.id = m.user_id
WHERE a.tenant_id = app_current_tenant() AND a.opportunity_id = @opportunity_id
ORDER BY a.occurred_at DESC, a.id DESC
LIMIT 200;

-- name: CrmMemberName :one
SELECT u.display_name
FROM tenant_memberships m JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = app_current_tenant() AND m.id = @membership_id;

-- name: CrmListAssignableOwners :many
SELECT m.id AS membership_id, u.display_name
FROM tenant_memberships m JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = app_current_tenant() AND m.status = 'active'
ORDER BY u.display_name, m.id
LIMIT 500;
