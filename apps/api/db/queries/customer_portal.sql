-- PROVISÓRIO (docs/adr/0031): portal do cliente.

-- name: PortalInviteCreate :exec
INSERT INTO customer_portal_invites (id, tenant_id, customer_id, token_hash, created_by_membership_id, expires_at)
VALUES (@id, app_current_tenant(), @customer_id, @token_hash, @created_by_membership_id, @expires_at);

-- name: PortalInviteList :many
SELECT i.id, i.created_at, i.expires_at, i.redeemed_at, i.revoked_at, u.display_name AS created_by_name
FROM customer_portal_invites i
JOIN tenant_memberships m ON m.tenant_id = i.tenant_id AND m.id = i.created_by_membership_id
JOIN users u ON u.id = m.user_id
WHERE i.tenant_id = app_current_tenant() AND i.customer_id = @customer_id
ORDER BY i.created_at DESC, i.id
LIMIT 50;

-- name: PortalInviteRevoke :one
UPDATE customer_portal_invites SET revoked_at = now()
WHERE tenant_id = app_current_tenant() AND id = @id AND redeemed_at IS NULL AND revoked_at IS NULL
RETURNING customer_id;

-- name: PortalInviteCustomer :one
SELECT customer_id FROM customer_portal_invites WHERE tenant_id = app_current_tenant() AND id = @id;

-- name: PortalInviteLock :one
SELECT id, customer_id, expires_at, redeemed_at, revoked_at
FROM customer_portal_invites
WHERE tenant_id = app_current_tenant() AND id = @id AND token_hash = @token_hash
FOR UPDATE;

-- name: PortalInviteMarkRedeemed :exec
UPDATE customer_portal_invites SET redeemed_at = now(), redeemed_membership_id = @membership_id
WHERE tenant_id = app_current_tenant() AND id = @id AND redeemed_at IS NULL AND revoked_at IS NULL;

-- name: PortalAccountCreate :exec
INSERT INTO customer_portal_accounts (tenant_id, membership_id, customer_id, invite_id)
VALUES (app_current_tenant(), @membership_id, @customer_id, @invite_id);

-- name: PortalAccountList :many
SELECT a.membership_id, a.created_at, m.status, u.display_name, u.email_normalized
FROM customer_portal_accounts a
JOIN tenant_memberships m ON m.tenant_id = a.tenant_id AND m.id = a.membership_id
JOIN users u ON u.id = m.user_id
WHERE a.tenant_id = app_current_tenant() AND a.customer_id = @customer_id
ORDER BY a.created_at, a.membership_id;

-- name: PortalAccountCustomer :one
-- Cliente da conta de portal do membership ativo (relido a cada requisição do portal).
SELECT a.customer_id, a.membership_id, c.display_name AS customer_name, t.name AS tenant_name
FROM customer_portal_accounts a
JOIN tenant_memberships m ON m.tenant_id = a.tenant_id AND m.id = a.membership_id AND m.status = 'active'
JOIN customers c ON c.tenant_id = a.tenant_id AND c.id = a.customer_id
JOIN tenants t ON t.id = a.tenant_id
WHERE a.tenant_id = app_current_tenant() AND a.membership_id = @membership_id;

-- name: PortalProjects :many
SELECT p.id, p.code, p.name, p.created_at, COALESCE(inst.status, '') AS installation_status, inst.completed_at
FROM projects p
LEFT JOIN LATERAL (
  SELECT i.status, i.completed_at FROM installations i
  WHERE i.tenant_id = p.tenant_id AND i.project_id = p.id AND i.status <> 'cancelled'
  ORDER BY i.created_at DESC, i.id DESC LIMIT 1
) inst ON true
WHERE p.tenant_id = app_current_tenant() AND p.customer_id = @customer_id
ORDER BY p.created_at DESC, p.id
LIMIT 100;

-- name: PortalDocuments :many
SELECT d.id, d.kind, d.original_name, d.content_type, d.size, pub.published_at, p.name AS project_name
FROM documents d
JOIN document_customer_publications pub ON pub.tenant_id = d.tenant_id AND pub.document_id = d.id
JOIN opportunities o ON o.tenant_id = d.tenant_id AND o.id = d.opportunity_id
LEFT JOIN projects p ON p.tenant_id = d.tenant_id AND p.opportunity_id = d.opportunity_id
WHERE d.tenant_id = app_current_tenant() AND o.customer_id = @customer_id
  AND d.status = 'verified'
ORDER BY pub.published_at DESC, d.id
LIMIT 200;

-- name: PortalDocumentGet :one
SELECT d.id, d.original_name, d.content_type, d.size, d.storage_key
FROM documents d
JOIN document_customer_publications pub ON pub.tenant_id = d.tenant_id AND pub.document_id = d.id
JOIN opportunities o ON o.tenant_id = d.tenant_id AND o.id = d.opportunity_id
WHERE d.tenant_id = app_current_tenant() AND d.id = @id AND o.customer_id = @customer_id
  AND d.status = 'verified';

-- name: DocPublishToCustomer :execrows
INSERT INTO document_customer_publications (tenant_id, document_id, published_by_membership_id)
SELECT d.tenant_id, d.id, @membership_id FROM documents d
WHERE d.tenant_id = app_current_tenant() AND d.id = @id AND d.status = 'verified'
ON CONFLICT (tenant_id, document_id) DO NOTHING;

-- name: DocUnpublishFromCustomer :execrows
DELETE FROM document_customer_publications WHERE tenant_id = app_current_tenant() AND document_id = @id;

-- Chamados do portal (ADR 0032): só os abertos pelo portal, nos projetos do cliente. Sem nota interna, resolução,
-- responsável nem próxima ação: o que o cliente vê sai daqui.
-- name: PortalTickets :many
SELECT t.id, t.project_id, p.name AS project_name, t.title, t.description, t.status, t.created_at,
       t.asset_id, a.kind AS asset_kind, a.manufacturer AS asset_manufacturer, a.serial AS asset_serial,
       rt.score AS rating_score, rt.comment AS rating_comment, rt.created_at AS rating_created_at,
       rt.resolved_at AS rating_resolved_at
FROM service_tickets t
JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
LEFT JOIN serialized_assets a ON a.tenant_id = t.tenant_id AND a.id = t.asset_id
LEFT JOIN ticket_ratings rt ON rt.tenant_id = t.tenant_id AND rt.ticket_id = t.id
WHERE t.tenant_id = app_current_tenant() AND t.opened_via = 'portal' AND p.customer_id = @customer_id
  AND (sqlc.narg(only_id)::uuid IS NULL OR t.id = sqlc.narg(only_id)::uuid)
ORDER BY (t.status IN ('resolved', 'closed')), t.created_at DESC, t.id
LIMIT 100;

-- Visitas técnicas que o cliente vê no chamado (ADR 0042): só data, período e situação, e só as que ainda vão
-- acontecer ou estão acontecendo. Técnico, serviço e resultado são da equipe e nem saem do banco.
-- name: PortalTicketVisits :many
SELECT w.scheduled_date, w.period, w.status
FROM work_orders w
WHERE w.tenant_id = app_current_tenant() AND w.ticket_id = @ticket_id AND w.status IN ('scheduled', 'in_progress')
ORDER BY w.scheduled_date, w.created_at, w.id;

-- Equipamentos que o cliente pode apontar no chamado (ADR 0035): instalados, nos projetos dele. Módulo fica fora: são
-- dezenas iguais, e do chão não se lê o número de série.
-- name: PortalAssets :many
SELECT a.id, a.project_id, a.kind, a.manufacturer, a.serial
FROM serialized_assets a
JOIN projects p ON p.tenant_id = a.tenant_id AND p.id = a.project_id
WHERE a.tenant_id = app_current_tenant() AND p.customer_id = @customer_id AND a.status = 'installed' AND a.kind <> 'module'
ORDER BY a.kind, a.created_at, a.id
LIMIT 500;

-- name: PortalTicketLock :one
SELECT t.id, t.status, t.project_id FROM service_tickets t
JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
WHERE t.tenant_id = app_current_tenant() AND t.id = @id AND t.opened_via = 'portal' AND p.customer_id = @customer_id
FOR UPDATE OF t;

-- name: PortalProjectOK :one
SELECT EXISTS (SELECT 1 FROM projects WHERE tenant_id = app_current_tenant() AND id = @id AND customer_id = @customer_id) AS ok;

-- name: PortalTicketsActiveCount :one
SELECT count(*) FROM service_tickets t
JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
WHERE t.tenant_id = app_current_tenant() AND t.opened_via = 'portal' AND p.customer_id = @customer_id
  AND t.status NOT IN ('resolved', 'closed');

-- name: TicketMessageCreate :exec
INSERT INTO ticket_messages (id, tenant_id, ticket_id, author_membership_id, from_customer, body, created_at)
VALUES (@id, app_current_tenant(), @ticket_id, @author_membership_id, @from_customer, @body, clock_timestamp());

-- name: TicketMessages :many
SELECT x.id, x.from_customer, u.display_name AS author_name, x.body, x.created_at
FROM ticket_messages x
JOIN tenant_memberships m ON m.tenant_id = x.tenant_id AND m.id = x.author_membership_id
JOIN users u ON u.id = m.user_id
WHERE x.tenant_id = app_current_tenant() AND x.ticket_id = @ticket_id
ORDER BY x.created_at, x.id;

-- O que a empresa fez no chamado depois da marca desta conta (ADR 0039 e 0044). Mensagens e fotos: uma linha cada, com a
-- mais recente. Visita: uma linha por visita, com a situação de agora; visita já concluída não é novidade. Só data e
-- período: técnico, serviço e motivo do cancelamento são da equipe e nem saem do banco.
-- name: PortalTicketNews :many
WITH mark AS (
  SELECT COALESCE((SELECT r.read_up_to FROM portal_ticket_reads r WHERE r.tenant_id = app_current_tenant()
    AND r.ticket_id = @ticket_id AND r.membership_id = @membership_id), '-infinity'::timestamptz) AS up_to
)
SELECT n.kind::text AS kind, n.happened_at::timestamptz AS happened_at, n.scheduled_date::date AS scheduled_date,
       COALESCE(n.period, '')::text AS period
FROM (
  SELECT 'message' AS kind, max(x.created_at) AS happened_at, NULL::date AS scheduled_date, NULL::text AS period
  FROM ticket_messages x, mark
  WHERE x.tenant_id = app_current_tenant() AND x.ticket_id = @ticket_id AND NOT x.from_customer AND x.created_at > mark.up_to
  HAVING count(*) > 0
  UNION ALL
  SELECT 'photo', max(d.verified_at), NULL, NULL
  FROM documents d, mark
  WHERE d.tenant_id = app_current_tenant() AND d.ticket_id = @ticket_id AND d.status = 'verified' AND d.verified_at > mark.up_to
    AND NOT EXISTS (SELECT 1 FROM customer_portal_accounts a
      WHERE a.tenant_id = d.tenant_id AND a.membership_id = d.uploaded_by_membership_id)
  HAVING count(*) > 0
  UNION ALL
  SELECT CASE WHEN w.status = 'cancelled' THEN 'visit_cancelled'
              WHEN bool_or(e.kind = 'work_order_created') THEN 'visit_scheduled' ELSE 'visit_changed' END,
         max(e.occurred_at), w.scheduled_date, w.period
  FROM mark, ticket_events e
  JOIN work_orders w ON w.tenant_id = e.tenant_id AND w.id = e.work_order_id
  WHERE e.tenant_id = app_current_tenant() AND e.ticket_id = @ticket_id AND e.occurred_at > mark.up_to
    AND w.status <> 'completed'
    AND (e.kind = 'work_order_created' OR e.visit_moved
         OR (e.kind = 'work_order_status_changed' AND e.to_status = 'cancelled'))
  GROUP BY w.id, w.status, w.scheduled_date, w.period
  UNION ALL
  SELECT 'resolved', max(e.occurred_at), NULL, NULL
  FROM mark, ticket_events e
  JOIN service_tickets t ON t.tenant_id = e.tenant_id AND t.id = e.ticket_id AND t.status IN ('resolved', 'closed')
  WHERE e.tenant_id = app_current_tenant() AND e.ticket_id = @ticket_id AND e.occurred_at > mark.up_to
    AND e.kind = 'status_changed' AND e.to_status IN ('resolved', 'closed') AND e.from_status NOT IN ('resolved', 'closed')
  HAVING count(*) > 0
) n
ORDER BY n.happened_at, n.kind;

-- Marca como lido até a última novidade que a tela mostrou (não "agora": o que chegou depois continua novo).
-- Nunca passa do último acontecimento do chamado e nunca volta atrás.
-- name: PortalTicketMarkRead :exec
INSERT INTO portal_ticket_reads (tenant_id, membership_id, ticket_id, read_up_to)
SELECT app_current_tenant(), @membership_id, @ticket_id, LEAST(@up_to::timestamptz, s.last)
FROM (SELECT GREATEST(
        (SELECT max(m.created_at) FROM ticket_messages m WHERE m.tenant_id = app_current_tenant() AND m.ticket_id = @ticket_id),
        (SELECT max(e.occurred_at) FROM ticket_events e WHERE e.tenant_id = app_current_tenant() AND e.ticket_id = @ticket_id),
        (SELECT max(d.verified_at) FROM documents d WHERE d.tenant_id = app_current_tenant() AND d.ticket_id = @ticket_id)
      ) AS last) s
WHERE s.last IS NOT NULL
ON CONFLICT (tenant_id, membership_id, ticket_id)
DO UPDATE SET read_up_to = GREATEST(portal_ticket_reads.read_up_to, EXCLUDED.read_up_to);

-- Avaliação do atendimento (ADR 0040): uma por chamado; a segunda não grava (o servidor responde 409).
-- name: TicketRatingCreate :execrows
INSERT INTO ticket_ratings (tenant_id, ticket_id, author_membership_id, score, comment, resolved_at)
VALUES (app_current_tenant(), @ticket_id, @author_membership_id, @score, sqlc.narg(comment), now())
ON CONFLICT (tenant_id, ticket_id) DO NOTHING;

-- Cliente de quem é o que mudou: decide quem recebe o aviso do portal (ADR 0053).
-- name: PortalCustomerOfProject :one
SELECT customer_id FROM projects WHERE tenant_id = app_current_tenant() AND id = @id;

-- name: PortalCustomerOfOpportunity :one
SELECT customer_id FROM opportunities WHERE tenant_id = app_current_tenant() AND id = @id;
