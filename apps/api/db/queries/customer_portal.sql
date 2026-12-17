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
       -- Resposta nova (ADR 0039): mensagem da equipe depois do que esta conta marcou como lido.
       EXISTS (SELECT 1 FROM ticket_messages x WHERE x.tenant_id = t.tenant_id AND x.ticket_id = t.id AND NOT x.from_customer
         AND x.created_at > COALESCE((SELECT r.read_up_to FROM portal_ticket_reads r WHERE r.tenant_id = t.tenant_id
           AND r.ticket_id = t.id AND r.membership_id = @membership_id), '-infinity'))::boolean AS unread,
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
INSERT INTO ticket_messages (id, tenant_id, ticket_id, author_membership_id, from_customer, body)
VALUES (@id, app_current_tenant(), @ticket_id, @author_membership_id, @from_customer, @body);

-- name: TicketMessages :many
SELECT x.id, x.from_customer, u.display_name AS author_name, x.body, x.created_at
FROM ticket_messages x
JOIN tenant_memberships m ON m.tenant_id = x.tenant_id AND m.id = x.author_membership_id
JOIN users u ON u.id = m.user_id
WHERE x.tenant_id = app_current_tenant() AND x.ticket_id = @ticket_id
ORDER BY x.created_at, x.id;

-- Marca como lido até a última mensagem que a tela mostrou (não "agora": resposta que chegou depois continua nova).
-- Nunca passa da última mensagem do chamado e nunca volta atrás. Sem mensagem, nada a marcar.
-- name: PortalTicketMarkRead :exec
INSERT INTO portal_ticket_reads (tenant_id, membership_id, ticket_id, read_up_to)
SELECT app_current_tenant(), @membership_id, @ticket_id, LEAST(@up_to::timestamptz, s.last)
FROM (SELECT max(created_at) AS last FROM ticket_messages
      WHERE tenant_id = app_current_tenant() AND ticket_id = @ticket_id) s
WHERE s.last IS NOT NULL
ON CONFLICT (tenant_id, membership_id, ticket_id)
DO UPDATE SET read_up_to = GREATEST(portal_ticket_reads.read_up_to, EXCLUDED.read_up_to);

-- Avaliação do atendimento (ADR 0040): uma por chamado; a segunda não grava (o servidor responde 409).
-- name: TicketRatingCreate :execrows
INSERT INTO ticket_ratings (tenant_id, ticket_id, author_membership_id, score, comment, resolved_at)
VALUES (app_current_tenant(), @ticket_id, @author_membership_id, @score, sqlc.narg(comment), now())
ON CONFLICT (tenant_id, ticket_id) DO NOTHING;
