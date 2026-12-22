-- PROVISORIO (docs/adr/0013): documentos da oportunidade.

-- name: DocCreate :exec
INSERT INTO documents (id, tenant_id, opportunity_id, kind, original_name, content_type, declared_size, storage_key,
                       uploaded_by_membership_id, upload_expires_at, ticket_id)
VALUES (@id, app_current_tenant(), @opportunity_id, @kind, @original_name, @content_type, @declared_size,
        @storage_key, @uploaded_by_membership_id, @upload_expires_at, sqlc.narg(ticket_id));

-- name: DocGet :one
SELECT d.id, d.opportunity_id, d.kind, d.original_name, d.content_type, d.declared_size, d.size, d.sha256, d.storage_key,
       d.status, d.reject_reason, d.created_at, d.uploaded_at, d.verified_at, d.upload_expires_at, pub.published_at AS customer_published_at,
       u.display_name AS uploaded_by_name
FROM documents d
JOIN opportunities o ON o.tenant_id = d.tenant_id AND o.id = d.opportunity_id
JOIN tenant_memberships m ON m.tenant_id = d.tenant_id AND m.id = d.uploaded_by_membership_id
JOIN users u ON u.id = m.user_id
LEFT JOIN document_customer_publications pub ON pub.tenant_id = d.tenant_id AND pub.document_id = d.id
-- Foto de chamado (ADR 0033) não é documento comercial: só se chega a ela pelo chamado.
WHERE d.tenant_id = app_current_tenant() AND d.id = @id AND d.ticket_id IS NULL
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  -- Escopo de projeto (ADR 0019 H33): só documento da oportunidade de origem de projeto vinculado, e só dos tipos
  -- liberados para o acesso técnico.
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM projects j JOIN project_members pm
       ON pm.tenant_id = j.tenant_id AND pm.project_id = j.id
       WHERE j.tenant_id = d.tenant_id AND j.opportunity_id = d.opportunity_id AND pm.membership_id = sqlc.narg(member)::uuid))
  AND (sqlc.narg(kinds)::text[] IS NULL OR d.kind = ANY (sqlc.narg(kinds)::text[]));

-- name: DocLock :one
SELECT id, status, storage_key, content_type, declared_size, size, sha256, upload_expires_at, kind
FROM documents WHERE tenant_id = app_current_tenant() AND id = @id FOR UPDATE;

-- name: DocList :many
SELECT d.id, d.opportunity_id, d.kind, d.original_name, d.content_type, d.declared_size, d.size, d.sha256, d.storage_key,
       d.status, d.reject_reason, d.created_at, d.uploaded_at, d.verified_at, d.upload_expires_at, pub.published_at AS customer_published_at,
       u.display_name AS uploaded_by_name
FROM documents d
JOIN tenant_memberships m ON m.tenant_id = d.tenant_id AND m.id = d.uploaded_by_membership_id
JOIN users u ON u.id = m.user_id
LEFT JOIN document_customer_publications pub ON pub.tenant_id = d.tenant_id AND pub.document_id = d.id
WHERE d.tenant_id = app_current_tenant() AND d.opportunity_id = @opportunity_id AND d.status <> 'expired' AND d.ticket_id IS NULL
  AND NOT (d.status = 'pending' AND d.upload_expires_at < now())
  AND (sqlc.narg(kinds)::text[] IS NULL OR d.kind = ANY (sqlc.narg(kinds)::text[]))
ORDER BY d.created_at, d.id
LIMIT 200;

-- name: DocMarkUploaded :exec
UPDATE documents SET status = 'uploaded', size = @size, sha256 = @sha256, uploaded_at = now()
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'pending';

-- name: DocMarkQuarantined :exec
UPDATE documents SET status = 'quarantined' WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'uploaded';

-- name: DocMarkVerified :exec
UPDATE documents SET status = 'verified', verified_at = clock_timestamp()
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'quarantined';

-- name: DocReject :exec
UPDATE documents SET status = 'rejected', reject_reason = @reason
WHERE tenant_id = app_current_tenant() AND id = @id AND status IN ('uploaded', 'quarantined');

-- name: DocProjectOpportunity :one
SELECT j.opportunity_id
FROM projects j JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
WHERE j.tenant_id = app_current_tenant() AND j.id = @project_id
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid);

-- Fotos do chamado (ADR 0033): só as que chegaram inteiras. from_customer: enviada por conta de portal (ADR 0043).
-- name: TicketPhotos :many
SELECT d.id, d.original_name, d.status, d.created_at,
       EXISTS (SELECT 1 FROM customer_portal_accounts a
         WHERE a.tenant_id = d.tenant_id AND a.membership_id = d.uploaded_by_membership_id)::boolean AS from_customer
FROM documents d
WHERE d.tenant_id = app_current_tenant() AND d.ticket_id = @ticket_id::uuid AND d.status IN ('quarantined', 'verified', 'rejected')
ORDER BY d.created_at, d.id
LIMIT 50;

-- Conta o que ocupa vaga, de um lado só (ADR 0043: as fotos da equipe não tiram vaga do cliente, nem o contrário):
-- recusada, vencida e envio abandonado não contam.
-- name: TicketPhotosCount :one
SELECT count(*) FROM documents d
WHERE d.tenant_id = app_current_tenant() AND d.ticket_id = @ticket_id::uuid AND d.status NOT IN ('rejected', 'expired')
  AND NOT (d.status = 'pending' AND d.upload_expires_at < now())
  AND EXISTS (SELECT 1 FROM customer_portal_accounts a
         WHERE a.tenant_id = d.tenant_id AND a.membership_id = d.uploaded_by_membership_id) = @from_customer::boolean;

-- Alcance: cliente (portal), ou equipe pelo projeto (dono da venda, vínculo ou empresa inteira).
-- name: TicketPhotoGet :one
SELECT d.id, d.original_name, d.content_type, d.size, d.storage_key, d.status, t.id AS ticket_id,
       EXISTS (SELECT 1 FROM customer_portal_accounts a
         WHERE a.tenant_id = d.tenant_id AND a.membership_id = d.uploaded_by_membership_id)::boolean AS from_customer
FROM documents d
JOIN service_tickets t ON t.tenant_id = d.tenant_id AND t.id = d.ticket_id
JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
JOIN opportunities o ON o.tenant_id = p.tenant_id AND o.id = p.opportunity_id
WHERE d.tenant_id = app_current_tenant() AND d.id = @id AND t.opened_via = 'portal'
  AND (sqlc.narg(project)::uuid IS NULL OR p.id = sqlc.narg(project)::uuid)
  AND (sqlc.narg(customer)::uuid IS NULL OR p.customer_id = sqlc.narg(customer)::uuid)
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM project_members pm
       WHERE pm.tenant_id = p.tenant_id AND pm.project_id = p.id AND pm.membership_id = sqlc.narg(member)::uuid));
