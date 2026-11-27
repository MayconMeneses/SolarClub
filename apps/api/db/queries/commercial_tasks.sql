-- PROVISORIO (docs/adr/0012): tarefas da oportunidade e painel de pendencias.

-- name: TaskList :many
SELECT t.id, t.title, t.due_date, t.status, t.assignee_membership_id, ua.display_name AS assignee_name,
       t.completed_at, t.created_at
FROM opportunity_tasks t
JOIN tenant_memberships ma ON ma.tenant_id = t.tenant_id AND ma.id = t.assignee_membership_id
JOIN users ua ON ua.id = ma.user_id
WHERE t.tenant_id = app_current_tenant() AND t.opportunity_id = @opportunity_id
ORDER BY (t.status = 'done'), t.due_date NULLS LAST, t.created_at
LIMIT 200;

-- name: TaskCreate :exec
INSERT INTO opportunity_tasks (id, tenant_id, opportunity_id, title, due_date, assignee_membership_id, created_by_membership_id)
VALUES (@id, app_current_tenant(), @opportunity_id, @title, @due_date, @assignee_membership_id, @created_by_membership_id);

-- name: TaskLock :one
SELECT id, status FROM opportunity_tasks
WHERE tenant_id = app_current_tenant() AND opportunity_id = @opportunity_id AND id = @id
FOR UPDATE;

-- name: TaskComplete :exec
UPDATE opportunity_tasks SET status = 'done', completed_at = now(), completed_by_membership_id = @completed_by
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'open';

-- name: CommercialExceptions :many
-- Pendencias calculadas na hora (H18), no alcance de quem pede; today e a data no fuso da empresa.
WITH opp AS (
  SELECT o.id, o.title, o.next_action, o.next_action_due, c.display_name AS customer_name, u.display_name AS owner_name
  FROM opportunities o
  JOIN customers c ON c.tenant_id = o.tenant_id AND c.id = o.customer_id
  JOIN tenant_memberships m ON m.tenant_id = o.tenant_id AND m.id = o.owner_membership_id
  JOIN users u ON u.id = m.user_id
  WHERE o.tenant_id = app_current_tenant() AND o.stage NOT IN ('won', 'lost')
    AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
)
SELECT x.kind, x.opportunity_id, x.opportunity_title, x.customer_name, x.owner_name, x.due, x.ref_id, x.ref_label
FROM (
  SELECT 'next_action_overdue'::text AS kind, opp.id AS opportunity_id, opp.title AS opportunity_title, opp.customer_name,
         opp.owner_name, opp.next_action_due AS due, NULL::uuid AS ref_id, opp.next_action AS ref_label
  FROM opp WHERE opp.next_action_due < sqlc.arg(today)::date
  UNION ALL
  SELECT 'next_action_missing', opp.id, opp.title, opp.customer_name, opp.owner_name, NULL::date, NULL::uuid, NULL::text
  FROM opp WHERE opp.next_action IS NULL AND opp.next_action_due IS NULL
  UNION ALL
  SELECT 'task_overdue', opp.id, opp.title, opp.customer_name, opp.owner_name, t.due_date, t.id, t.title
  FROM opp JOIN opportunity_tasks t ON t.tenant_id = app_current_tenant() AND t.opportunity_id = opp.id
  WHERE t.status = 'open' AND t.due_date < sqlc.arg(today)::date
  UNION ALL
  SELECT CASE WHEN v.valid_until < sqlc.arg(today)::date THEN 'proposal_expired' ELSE 'proposal_expiring' END,
         opp.id, opp.title, opp.customer_name, opp.owner_name, v.valid_until, p.id, p.code || ' v' || v.number
  FROM opp
  JOIN proposals p ON p.tenant_id = app_current_tenant() AND p.opportunity_id = opp.id
  JOIN proposal_versions v ON v.tenant_id = p.tenant_id AND v.proposal_id = p.id
  WHERE v.status = 'sent' AND v.valid_until <= sqlc.arg(today)::date + 7
    AND NOT EXISTS (SELECT 1 FROM proposal_versions a WHERE a.tenant_id = p.tenant_id AND a.proposal_id = p.id AND a.status = 'accepted')
) x
ORDER BY x.due NULLS LAST, x.kind, x.opportunity_id
LIMIT 300;
