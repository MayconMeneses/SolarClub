-- PROVISÓRIO (docs/adr/0013): documentos da oportunidade com o fluxo da Especificação Técnica §9.3
-- (intenção → envio → conclusão com checksum → quarentena → verificação no worker → disponível).

-- +goose Up
CREATE TABLE documents (
  id                        uuid        PRIMARY KEY,
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  opportunity_id            uuid        NOT NULL,
  kind                      text        NOT NULL CHECK (kind IN ('energy_bill', 'site_photo', 'contract', 'other')),
  original_name             text        NOT NULL CHECK (length(original_name) BETWEEN 1 AND 200),
  content_type              text        NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
  declared_size             bigint      NOT NULL CHECK (declared_size BETWEEN 1 AND 104857600),
  size                      bigint      NULL,
  sha256                    bytea       NULL CHECK (sha256 IS NULL OR length(sha256) = 32),
  storage_key               text        NOT NULL,
  status                    text        NOT NULL DEFAULT 'pending'
                                        CHECK (status IN ('pending', 'uploaded', 'quarantined', 'verified', 'rejected', 'expired')),
  reject_reason             text        NULL CHECK (reject_reason IS NULL OR length(reject_reason) <= 100),
  uploaded_by_membership_id uuid        NOT NULL,
  upload_expires_at         timestamptz NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  uploaded_at               timestamptz NULL,
  verified_at               timestamptz NULL,
  CONSTRAINT documents_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT documents_key_uq UNIQUE (storage_key),
  CONSTRAINT documents_key_ck CHECK (storage_key = tenant_id::text || '/' || id::text),
  CONSTRAINT documents_opportunity_fk FOREIGN KEY (tenant_id, opportunity_id) REFERENCES opportunities (tenant_id, id),
  CONSTRAINT documents_uploader_fk FOREIGN KEY (tenant_id, uploaded_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  -- Arquivo recebido tem tamanho e hash; verificado tem data; recusado tem motivo.
  CONSTRAINT documents_received_ck CHECK (status IN ('pending', 'expired') OR (size IS NOT NULL AND sha256 IS NOT NULL AND uploaded_at IS NOT NULL)),
  CONSTRAINT documents_verified_ck CHECK ((status = 'verified') = (verified_at IS NOT NULL)),
  CONSTRAINT documents_rejected_ck CHECK ((status = 'rejected') = (reject_reason IS NOT NULL))
);
CREATE INDEX documents_opportunity_idx ON documents (tenant_id, opportunity_id, created_at);
CREATE INDEX documents_pending_idx ON documents (upload_expires_at) WHERE status = 'pending';

-- Estados só avançam (verificado/recusado/expirado são finais).
-- +goose StatementBegin
CREATE FUNCTION documents_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.status IN ('verified', 'rejected', 'expired') THEN
    RAISE EXCEPTION 'documento % é final', OLD.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.opportunity_id <> OLD.opportunity_id
     OR NEW.storage_key <> OLD.storage_key OR NEW.content_type <> OLD.content_type OR NEW.kind <> OLD.kind
     OR NEW.declared_size <> OLD.declared_size OR NEW.original_name <> OLD.original_name THEN
    RAISE EXCEPTION 'identidade do documento não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF NOT ((OLD.status = 'pending' AND NEW.status IN ('uploaded', 'expired'))
       OR (OLD.status = 'uploaded' AND NEW.status IN ('quarantined', 'rejected'))
       OR (OLD.status = 'quarantined' AND NEW.status IN ('verified', 'rejected'))) THEN
    RAISE EXCEPTION 'transição % → % não permitida', OLD.status, NEW.status USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER documents_guard BEFORE UPDATE ON documents FOR EACH ROW EXECUTE FUNCTION documents_guard();

GRANT SELECT, INSERT, UPDATE ON documents TO app_runtime;
ALTER TABLE documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE documents FORCE ROW LEVEL SECURITY;
CREATE POLICY documents_tenant ON documents FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- Permissões (H19): ler a lista e enviar seguem a oportunidade; baixar ganha gestor comercial e vendedor (self).
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('document.file.read',   'Ver a lista de documentos'),
  ('document.file.upload', 'Enviar documentos');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'document.file.read', 'tenant'),
  ('owner', 'document.file.upload', 'tenant'),
  ('administrator', 'document.file.read', 'tenant'),
  ('administrator', 'document.file.upload', 'tenant'),
  ('commercial_manager', 'document.file.read', 'tenant'),
  ('commercial_manager', 'document.file.upload', 'tenant'),
  ('commercial_manager', 'document.file.download', 'tenant'),
  ('seller', 'document.file.read', 'self'),
  ('seller', 'document.file.upload', 'self'),
  ('seller', 'document.file.download', 'self'),
  ('engineering', 'document.file.read', 'project')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE tenant_id IS NULL AND (permission_code IN ('document.file.read', 'document.file.upload')
  OR (permission_code = 'document.file.download' AND role_id IN (SELECT id FROM roles WHERE tenant_id IS NULL AND key IN ('commercial_manager', 'seller'))));
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code IN ('document.file.read', 'document.file.upload');
DROP TABLE IF EXISTS documents;
DROP FUNCTION IF EXISTS documents_guard();
