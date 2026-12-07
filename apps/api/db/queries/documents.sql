-- PROVISORIO (docs/adr/0013): documentos da oportunidade.

-- name: DocCreate :exec
INSERT INTO documents (id, tenant_id, opportunity_id, kind, original_name, content_type, declared_size, storage_key,
                       uploaded_by_membership_id, upload_expires_at)
VALUES (@id, app_current_tenant(), @opportunity_id, @kind, @original_name, @content_type, @declared_size,
        @storage_key, @uploaded_by_membership_id, @upload_expires_at);

-- name: DocGet :one
SELECT d.id, d.opportunity_id, d.kind, d.original_name, d.content_type, d.declared_size, d.size, d.sha256, d.storage_key,
       d.status, d.reject_reason, d.created_at, d.uploaded_at, d.verified_at, d.upload_expires_at, pub.published_at AS customer_published_at,
       u.display_name AS uploaded_by_name
FROM documents d
JOIN opportunities o ON o.tenant_id = d.tenant_id AND o.id = d.opportunity_id
JOIN tenant_memberships m ON m.tenant_id = d.tenant_id AND m.id = d.uploaded_by_membership_id
JOIN users u ON u.id = m.user_id
LEFT JOIN document_customer_publications pub ON pub.tenant_id = d.tenant_id AND pub.document_id = d.id
WHERE d.tenant_id = app_current_tenant() AND d.id = @id
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid)
  -- Escopo de projeto (ADR 0019 H33): só documento da oportunidade de origem de projeto vinculado, e só dos tipos
  -- liberados para o acesso técnico.
  AND (sqlc.narg(member)::uuid IS NULL OR EXISTS (SELECT 1 FROM projects j JOIN project_members pm
       ON pm.tenant_id = j.tenant_id AND pm.project_id = j.id
       WHERE j.tenant_id = d.tenant_id AND j.opportunity_id = d.opportunity_id AND pm.membership_id = sqlc.narg(member)::uuid))
  AND (sqlc.narg(kinds)::text[] IS NULL OR d.kind = ANY (sqlc.narg(kinds)::text[]));

-- name: DocLock :one
SELECT id, status, storage_key, content_type, declared_size, size, sha256, upload_expires_at
FROM documents WHERE tenant_id = app_current_tenant() AND id = @id FOR UPDATE;

-- name: DocList :many
SELECT d.id, d.opportunity_id, d.kind, d.original_name, d.content_type, d.declared_size, d.size, d.sha256, d.storage_key,
       d.status, d.reject_reason, d.created_at, d.uploaded_at, d.verified_at, d.upload_expires_at, pub.published_at AS customer_published_at,
       u.display_name AS uploaded_by_name
FROM documents d
JOIN tenant_memberships m ON m.tenant_id = d.tenant_id AND m.id = d.uploaded_by_membership_id
JOIN users u ON u.id = m.user_id
LEFT JOIN document_customer_publications pub ON pub.tenant_id = d.tenant_id AND pub.document_id = d.id
WHERE d.tenant_id = app_current_tenant() AND d.opportunity_id = @opportunity_id AND d.status <> 'expired'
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
UPDATE documents SET status = 'verified', verified_at = now()
WHERE tenant_id = app_current_tenant() AND id = @id AND status = 'quarantined';

-- name: DocReject :exec
UPDATE documents SET status = 'rejected', reject_reason = @reason
WHERE tenant_id = app_current_tenant() AND id = @id AND status IN ('uploaded', 'quarantined');

-- name: DocProjectOpportunity :one
SELECT j.opportunity_id
FROM projects j JOIN opportunities o ON o.tenant_id = j.tenant_id AND o.id = j.opportunity_id
WHERE j.tenant_id = app_current_tenant() AND j.id = @project_id
  AND (sqlc.narg(owner)::uuid IS NULL OR o.owner_membership_id = sqlc.narg(owner)::uuid);
