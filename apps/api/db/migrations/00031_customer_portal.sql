-- PROVISÓRIO (docs/adr/0031): portal do cliente. Conta de portal ligada a um cliente, convite de uso único (só o hash
-- do token), publicação explícita de documento e a marca de portal na resolução da sessão.

-- +goose Up
CREATE TABLE customer_portal_invites (
  id                       uuid        PRIMARY KEY,
  tenant_id                uuid        NOT NULL REFERENCES tenants (id),
  customer_id              uuid        NOT NULL,
  token_hash               bytea       NOT NULL CHECK (length(token_hash) = 32),
  created_by_membership_id uuid        NOT NULL,
  expires_at               timestamptz NOT NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  redeemed_at              timestamptz NULL,
  redeemed_membership_id   uuid        NULL,
  revoked_at               timestamptz NULL,
  CONSTRAINT customer_portal_invites_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT customer_portal_invites_token_uq UNIQUE (token_hash),
  CONSTRAINT customer_portal_invites_customer_fk FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  CONSTRAINT customer_portal_invites_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT customer_portal_invites_redeemer_fk FOREIGN KEY (tenant_id, redeemed_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT customer_portal_invites_redeemed_ck CHECK ((redeemed_at IS NULL) = (redeemed_membership_id IS NULL)),
  CONSTRAINT customer_portal_invites_final_ck CHECK (redeemed_at IS NULL OR revoked_at IS NULL),
  CONSTRAINT customer_portal_invites_expiry_ck CHECK (expires_at > created_at)
);
CREATE INDEX customer_portal_invites_customer_idx ON customer_portal_invites (tenant_id, customer_id);

CREATE TABLE customer_portal_accounts (
  tenant_id     uuid        NOT NULL REFERENCES tenants (id),
  membership_id uuid        NOT NULL,
  customer_id   uuid        NOT NULL,
  invite_id     uuid        NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, membership_id),
  CONSTRAINT customer_portal_accounts_membership_fk FOREIGN KEY (tenant_id, membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT customer_portal_accounts_customer_fk FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  CONSTRAINT customer_portal_accounts_invite_fk FOREIGN KEY (tenant_id, invite_id)
    REFERENCES customer_portal_invites (tenant_id, id),
  CONSTRAINT customer_portal_accounts_invite_uq UNIQUE (tenant_id, invite_id)
);
CREATE INDEX customer_portal_accounts_customer_idx ON customer_portal_accounts (tenant_id, customer_id);

-- Publicação explícita para o cliente (regra 9 da Especificação §10.3). Tabela própria: documento verificado é final
-- (documents_guard, 00015) e não muda; publicar e retirar é inserir e apagar aqui. Só documento verificado entra.
CREATE TABLE document_customer_publications (
  tenant_id                  uuid        NOT NULL REFERENCES tenants (id),
  document_id                uuid        NOT NULL,
  published_by_membership_id uuid        NOT NULL,
  published_at               timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, document_id),
  CONSTRAINT document_customer_publications_document_fk FOREIGN KEY (tenant_id, document_id)
    REFERENCES documents (tenant_id, id),
  CONSTRAINT document_customer_publications_publisher_fk FOREIGN KEY (tenant_id, published_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);
-- +goose StatementBegin
CREATE FUNCTION document_customer_publications_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM documents d WHERE d.tenant_id = NEW.tenant_id AND d.id = NEW.document_id
                 AND d.status = 'verified') THEN
    RAISE EXCEPTION 'só documento verificado pode ser publicado' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER document_customer_publications_guard BEFORE INSERT OR UPDATE ON document_customer_publications
  FOR EACH ROW EXECUTE FUNCTION document_customer_publications_guard();
GRANT SELECT, INSERT, DELETE ON document_customer_publications TO app_runtime;
ALTER TABLE document_customer_publications ENABLE ROW LEVEL SECURITY;
ALTER TABLE document_customer_publications FORCE ROW LEVEL SECURITY;
CREATE POLICY document_customer_publications_tenant ON document_customer_publications FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

GRANT SELECT, INSERT, UPDATE ON customer_portal_invites TO app_runtime;
GRANT SELECT, INSERT ON customer_portal_accounts TO app_runtime;
-- Sem FORCE, como as tabelas de identidade da 00001: portal_find_invite e auth_resolve_session (SECURITY DEFINER,
-- donas = papel de migration) leem antes de existir contexto de empresa. O papel de execução continua sujeito à RLS.
ALTER TABLE customer_portal_invites ENABLE ROW LEVEL SECURITY;
CREATE POLICY customer_portal_invites_tenant ON customer_portal_invites FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE customer_portal_accounts ENABLE ROW LEVEL SECURITY;
CREATE POLICY customer_portal_accounts_tenant ON customer_portal_accounts FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- Resgate sem sessão: acha a empresa do convite só pelo hash do token. Devolve o mínimo; a validação final é feita
-- de novo, com o convite travado, dentro da transação da empresa.
-- +goose StatementBegin
CREATE FUNCTION portal_find_invite(p_token_hash bytea)
RETURNS TABLE (invite_id uuid, tenant_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT i.id, i.tenant_id FROM public.customer_portal_invites i
  JOIN public.tenants t ON t.id = i.tenant_id AND t.status = 'active'
  WHERE i.token_hash = p_token_hash
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION portal_find_invite(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION portal_find_invite(bytea) TO app_runtime;

-- A sessão passa a dizer se o membership da empresa ativa é conta de portal (barreira do ADR 0031).
DROP FUNCTION auth_resolve_session(bytea);
-- +goose StatementBegin
CREATE FUNCTION auth_resolve_session(p_token_hash bytea)
RETURNS TABLE (session_id uuid, user_id uuid, active_tenant_id uuid, idle_expires_at timestamptz,
               absolute_expires_at timestamptz, portal_customer_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT s.id, s.user_id,
         CASE WHEN m.id IS NOT NULL AND t.id IS NOT NULL THEN s.active_tenant_id END,
         s.idle_expires_at, s.absolute_expires_at,
         CASE WHEN m.id IS NOT NULL AND t.id IS NOT NULL THEN a.customer_id END
  FROM public.auth_sessions s
  JOIN public.users u ON u.id = s.user_id
  LEFT JOIN public.tenant_memberships m
         ON m.tenant_id = s.active_tenant_id AND m.user_id = s.user_id AND m.status = 'active'
  LEFT JOIN public.tenants t
         ON t.id = s.active_tenant_id AND t.status = 'active'
  LEFT JOIN public.customer_portal_accounts a
         ON a.tenant_id = m.tenant_id AND a.membership_id = m.id
  WHERE s.token_hash = p_token_hash
    AND s.revoked_at IS NULL
    AND s.idle_expires_at > now()
    AND s.absolute_expires_at > now()
    AND u.status = 'active'
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_resolve_session(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_resolve_session(bytea) TO app_runtime;

ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('customer.portal.invite', 'Convidar o cliente para o portal e revogar convites'),
  ('customer.portal.read', 'Ver no portal a própria instalação e os documentos publicados'),
  ('document.customer.publish', 'Publicar ou retirar documento do portal do cliente');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, p.code, 'tenant'
FROM roles r CROSS JOIN (VALUES ('customer.portal.invite'), ('document.customer.publish')) AS p (code)
WHERE r.key IN ('owner', 'administrator') AND r.tenant_id IS NULL;
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, 'customer.portal.read', 'self'
FROM roles r WHERE r.key = 'customer' AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants
WHERE permission_code IN ('customer.portal.invite', 'customer.portal.read', 'document.customer.publish');
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code IN ('customer.portal.invite', 'customer.portal.read', 'document.customer.publish');

DROP FUNCTION auth_resolve_session(bytea);
-- +goose StatementBegin
CREATE FUNCTION auth_resolve_session(p_token_hash bytea)
RETURNS TABLE (session_id uuid, user_id uuid, active_tenant_id uuid, idle_expires_at timestamptz, absolute_expires_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT s.id, s.user_id,
         CASE WHEN m.id IS NOT NULL AND t.id IS NOT NULL THEN s.active_tenant_id END,
         s.idle_expires_at, s.absolute_expires_at
  FROM public.auth_sessions s
  JOIN public.users u ON u.id = s.user_id
  LEFT JOIN public.tenant_memberships m
         ON m.tenant_id = s.active_tenant_id AND m.user_id = s.user_id AND m.status = 'active'
  LEFT JOIN public.tenants t
         ON t.id = s.active_tenant_id AND t.status = 'active'
  WHERE s.token_hash = p_token_hash
    AND s.revoked_at IS NULL
    AND s.idle_expires_at > now()
    AND s.absolute_expires_at > now()
    AND u.status = 'active'
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_resolve_session(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_resolve_session(bytea) TO app_runtime;
DROP FUNCTION IF EXISTS portal_find_invite(bytea);

DROP TABLE IF EXISTS document_customer_publications;
DROP FUNCTION IF EXISTS document_customer_publications_guard();
DROP TABLE IF EXISTS customer_portal_accounts;
DROP TABLE IF EXISTS customer_portal_invites;
