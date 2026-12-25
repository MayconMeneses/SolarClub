-- PROVISORIO (docs/adr/0026): chamados de pos-venda.

-- name: TicketList :many
SELECT t.id, t.project_id, t.asset_id, a.kind AS asset_kind, a.manufacturer AS asset_manufacturer, a.serial AS asset_serial,
       t.title, t.description, t.opened_via, t.priority, t.status, t.assignee_membership_id, u.display_name AS assignee_name,
       t.next_action, t.next_action_due, t.resolution, t.resolved_at, t.closed_at, t.version, t.created_at, t.updated_at,
       rt.score AS rating_score, rt.comment AS rating_comment, rt.created_at AS rating_created_at,
       rt.resolved_at AS rating_resolved_at
FROM service_tickets t
LEFT JOIN serialized_assets a ON a.tenant_id = t.tenant_id AND a.id = t.asset_id
LEFT JOIN ticket_ratings rt ON rt.tenant_id = t.tenant_id AND rt.ticket_id = t.id
LEFT JOIN tenant_memberships m ON m.tenant_id = t.tenant_id AND m.id = t.assignee_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE t.tenant_id = app_current_tenant() AND t.project_id = @project_id
  AND (sqlc.narg(only_id)::uuid IS NULL OR t.id = sqlc.narg(only_id)::uuid)
ORDER BY (t.status IN ('resolved', 'closed')), t.next_action_due NULLS LAST, t.created_at
LIMIT 300;

-- name: TicketAssetOK :one
SELECT EXISTS (SELECT 1 FROM serialized_assets WHERE tenant_id = app_current_tenant() AND project_id = @project_id
               AND id = @id AND status = 'installed') AS ok;

-- name: TicketCreate :exec
INSERT INTO service_tickets (id, tenant_id, project_id, asset_id, title, description, opened_via, priority,
                             next_action, next_action_due, created_by_membership_id)
VALUES (@id, app_current_tenant(), @project_id, @asset_id, @title, @description, @opened_via, @priority,
        @next_action, @next_action_due, @created_by_membership_id);

-- name: TicketLock :one
SELECT id, status, assignee_membership_id, version, opened_via, title, description FROM service_tickets
WHERE tenant_id = app_current_tenant() AND project_id = @project_id AND id = @id
FOR UPDATE;

-- name: TicketUpdate :execrows
UPDATE service_tickets
SET title = @title, description = @description, priority = @priority, status = @status,
    next_action = @next_action, next_action_due = @next_action_due, resolution = @resolution,
    resolved_at = CASE WHEN @status::text IN ('resolved', 'closed') THEN COALESCE(resolved_at, now()) ELSE NULL END,
    closed_at = CASE WHEN @status::text = 'closed' THEN now() ELSE NULL END,
    version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;

-- name: TicketAssign :execrows
UPDATE service_tickets SET assignee_membership_id = @assignee_membership_id, version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version;

-- clock_timestamp(), não now(): com o chamado travado, a hora sai na ordem em que as transações entraram, e uma marca de
-- leitura do portal (ADR 0044) não cobre um evento que ainda esperava a trava.
-- name: TicketEvent :exec
INSERT INTO ticket_events (id, tenant_id, ticket_id, kind, from_status, to_status, assignee_membership_id, note,
                           work_order_id, visit_moved, actor_membership_id, occurred_at)
VALUES (@id, app_current_tenant(), @ticket_id, @kind, sqlc.narg(from_status), sqlc.narg(to_status),
        sqlc.narg(assignee_membership_id), sqlc.narg(note), sqlc.narg(work_order_id), @visit_moved, @actor_membership_id,
        clock_timestamp());

-- name: TicketEvents :many
SELECT e.id, e.kind, e.from_status, e.to_status, au.display_name AS assignee_name, e.note, e.work_order_id,
       u.display_name AS actor_name, e.occurred_at
FROM ticket_events e
JOIN tenant_memberships m ON m.tenant_id = e.tenant_id AND m.id = e.actor_membership_id
JOIN users u ON u.id = m.user_id
LEFT JOIN tenant_memberships am ON am.tenant_id = e.tenant_id AND am.id = e.assignee_membership_id
LEFT JOIN users au ON au.id = am.user_id
WHERE e.tenant_id = app_current_tenant() AND e.ticket_id = @ticket_id
ORDER BY e.occurred_at, e.id;

-- Quem pode ser responsável: membro ativo com ticket.record.write no escopo da empresa, ou com essa permissão em
-- escopo de projeto e vinculado ao projeto. Vinculado sem a permissão (ex.: financeiro) não vê chamados.
-- name: TicketAssigneeEligible :one
SELECT EXISTS (
  SELECT 1 FROM tenant_memberships tm
  JOIN role_assignments ra ON ra.tenant_id = tm.tenant_id AND ra.membership_id = tm.id AND ra.revoked_at IS NULL
   AND ra.valid_from <= now() AND (ra.expires_at IS NULL OR ra.expires_at > now())
  JOIN permission_grants g ON g.role_id = ra.role_id AND g.permission_code = 'ticket.record.write'
  WHERE tm.tenant_id = app_current_tenant() AND tm.id = @membership_id AND tm.status = 'active'
    AND ((ra.scope_type = 'tenant' AND g.scope = 'tenant')
      OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.tenant_id = tm.tenant_id AND pm.project_id = @project_id
                 AND pm.membership_id = tm.id))
) AS eligible;

-- Responsável por chamado ativo do projeto, ou técnico de ordem de serviço aberta (ADR 0027), que perderia o acesso
-- ao ser desvinculado (sem ticket.record.write no escopo da empresa).
-- name: TicketMemberAssignedActive :one
SELECT EXISTS (
  SELECT 1 FROM service_tickets t
  WHERE t.tenant_id = app_current_tenant() AND t.project_id = @project_id
    AND ((t.assignee_membership_id = @membership_id AND t.status NOT IN ('resolved', 'closed'))
      OR EXISTS (SELECT 1 FROM work_orders o WHERE o.tenant_id = t.tenant_id AND o.ticket_id = t.id
                 AND o.technician_membership_id = @membership_id AND o.status IN ('scheduled', 'in_progress')))
    AND NOT EXISTS (SELECT 1 FROM role_assignments ra JOIN permission_grants g ON g.role_id = ra.role_id
                    WHERE ra.tenant_id = t.tenant_id AND ra.membership_id = @membership_id AND ra.revoked_at IS NULL
                      AND ra.valid_from <= now() AND (ra.expires_at IS NULL OR ra.expires_at > now())
                      AND ra.scope_type = 'tenant' AND g.scope = 'tenant' AND g.permission_code = 'ticket.record.write')
) AS assigned;

-- name: TicketActive :many
-- Chamados ativos no alcance de quem pede (mesmos filtros de PrjList).
SELECT t.id, t.title, t.priority, t.status, t.next_action, t.next_action_due, u.display_name AS assignee_name,
       j.id AS project_id, j.code AS project_code, j.name AS project_name,
       (t.opened_via = 'portal' AND COALESCE((SELECT x.from_customer FROM ticket_messages x
         WHERE x.tenant_id = t.tenant_id AND x.ticket_id = t.id ORDER BY x.created_at DESC, x.id DESC LIMIT 1), true))::boolean AS awaiting_reply
FROM service_tickets t
JOIN projects j ON j.tenant_id = t.tenant_id AND j.id = t.project_id
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
LEFT JOIN tenant_memberships m ON m.tenant_id = t.tenant_id AND m.id = t.assignee_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE t.tenant_id = app_current_tenant() AND t.status NOT IN ('resolved', 'closed')
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm
       WHERE pm.tenant_id = j.tenant_id AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid))
ORDER BY CASE t.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END, t.next_action_due, t.id
LIMIT 300;

-- name: TicketRatingScores :many
-- Avaliações do período por nota (ADR 0041), no alcance de quem pede (mesmos filtros de TicketActive).
SELECT rt.score, count(*)::int AS n
FROM ticket_ratings rt
JOIN service_tickets t ON t.tenant_id = rt.tenant_id AND t.id = rt.ticket_id
JOIN projects j ON j.tenant_id = t.tenant_id AND j.id = t.project_id
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
LEFT JOIN tenant_memberships m ON m.tenant_id = t.tenant_id AND m.id = t.assignee_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE rt.tenant_id = app_current_tenant() AND rt.created_at >= now() - make_interval(days => @days::int)
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm
       WHERE pm.tenant_id = j.tenant_id AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid))
GROUP BY rt.score;

-- name: TicketRatingByAssignee :many
-- Por responsável atual do chamado (ADR 0041).
SELECT t.assignee_membership_id AS assignee_id, u.display_name AS assignee_name, count(*)::int AS n,
       sum(rt.score)::int AS total
FROM ticket_ratings rt
JOIN service_tickets t ON t.tenant_id = rt.tenant_id AND t.id = rt.ticket_id
JOIN projects j ON j.tenant_id = t.tenant_id AND j.id = t.project_id
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
LEFT JOIN tenant_memberships m ON m.tenant_id = t.tenant_id AND m.id = t.assignee_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE rt.tenant_id = app_current_tenant() AND rt.created_at >= now() - make_interval(days => @days::int)
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm
       WHERE pm.tenant_id = j.tenant_id AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid))
GROUP BY t.assignee_membership_id, u.display_name
ORDER BY u.display_name NULLS LAST, t.assignee_membership_id;

-- name: TicketRatingRecent :many
-- As 100 avaliações mais recentes do período (ADR 0041).
SELECT t.id AS ticket_id, t.title, j.id AS project_id, j.code AS project_code, j.name AS project_name,
       u.display_name AS assignee_name, rt.score, rt.comment, rt.created_at, rt.resolved_at
FROM ticket_ratings rt
JOIN service_tickets t ON t.tenant_id = rt.tenant_id AND t.id = rt.ticket_id
JOIN projects j ON j.tenant_id = t.tenant_id AND j.id = t.project_id
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
LEFT JOIN tenant_memberships m ON m.tenant_id = t.tenant_id AND m.id = t.assignee_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE rt.tenant_id = app_current_tenant() AND rt.created_at >= now() - make_interval(days => @days::int)
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm
       WHERE pm.tenant_id = j.tenant_id AND pm.project_id = j.id AND pm.membership_id = sqlc.narg(member)::uuid))
ORDER BY rt.created_at DESC, t.id
LIMIT 100;

-- name: TicketNotifyTarget :one
-- Projeto do chamado, responsável da venda e cliente: decidem quem recebe o aviso de tempo real (ADR 0050 e 0053).
SELECT t.project_id, o.owner_membership_id, j.customer_id
FROM service_tickets t
JOIN projects j ON j.tenant_id = t.tenant_id AND j.id = t.project_id
JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
WHERE t.tenant_id = app_current_tenant() AND t.id = @id;
