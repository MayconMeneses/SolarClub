-- PROVISORIO (docs/adr/0014): timeline da oportunidade (eventos automaticos + atividades registradas a mao).

-- name: EventInsert :exec
INSERT INTO opportunity_events (id, tenant_id, opportunity_id, kind, actor_membership_id, from_value, to_value, ref_id, ref_label)
VALUES (@id, app_current_tenant(), @opportunity_id, @kind, @actor_membership_id, @from_value, @to_value, @ref_id, @ref_label);

-- name: Timeline :many
SELECT t.id, t.source, t.kind, t.occurred_at, t.actor_name, t.body, t.from_value, t.to_value, t.ref_id, t.ref_label
FROM (
  SELECT e.id, 'event'::text AS source, e.kind, e.occurred_at, u.display_name AS actor_name, NULL::text AS body,
         e.from_value, e.to_value, e.ref_id, e.ref_label
  FROM opportunity_events e
  LEFT JOIN tenant_memberships m ON m.tenant_id = e.tenant_id AND m.id = e.actor_membership_id
  LEFT JOIN users u ON u.id = m.user_id
  WHERE e.tenant_id = app_current_tenant() AND e.opportunity_id = @opportunity_id
  UNION ALL
  SELECT a.id, 'activity'::text, a.kind, a.occurred_at, u.display_name, a.body, NULL::text, NULL::text, NULL::uuid, NULL::text
  FROM opportunity_activities a
  JOIN tenant_memberships m ON m.tenant_id = a.tenant_id AND m.id = a.author_membership_id
  JOIN users u ON u.id = m.user_id
  WHERE a.tenant_id = app_current_tenant() AND a.opportunity_id = @opportunity_id
) t
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT 300;

-- name: MembershipOfUser :one
SELECT id FROM tenant_memberships
WHERE tenant_id = app_current_tenant() AND user_id = @user_id AND status = 'active';

-- name: DocOpportunity :one
SELECT opportunity_id, original_name, ticket_id FROM documents WHERE tenant_id = app_current_tenant() AND id = @id;

-- name: CrmOpportunityOwner :one
SELECT owner_membership_id FROM opportunities WHERE tenant_id = app_current_tenant() AND id = @id;
