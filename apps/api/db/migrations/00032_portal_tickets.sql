-- PROVISÓRIO (docs/adr/0032): chamados abertos pelo cliente no portal e a conversa com a equipe.
-- As regras críticas ficam também aqui: chamado "portal" só nasce de conta de portal, no projeto do próprio cliente;
-- o texto do cliente não muda; a conversa só cresce; e quem é cliente na mensagem sai da conta, não de quem chama.

-- +goose Up
ALTER TABLE service_tickets DROP CONSTRAINT service_tickets_opened_via_check;
ALTER TABLE service_tickets ADD CONSTRAINT service_tickets_opened_via_check
  CHECK (opened_via IN ('phone', 'whatsapp', 'email', 'in_person', 'internal', 'other', 'portal'));

-- +goose StatementBegin
CREATE FUNCTION service_tickets_portal_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  account_customer uuid;
BEGIN
  IF TG_OP = 'INSERT' THEN
    SELECT a.customer_id INTO account_customer FROM customer_portal_accounts a
    WHERE a.tenant_id = NEW.tenant_id AND a.membership_id = NEW.created_by_membership_id;
    IF (NEW.opened_via = 'portal') <> (account_customer IS NOT NULL) THEN
      RAISE EXCEPTION 'origem portal só para conta de portal' USING ERRCODE = 'check_violation';
    END IF;
    IF account_customer IS NOT NULL AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.tenant_id = NEW.tenant_id
         AND p.id = NEW.project_id AND p.customer_id = account_customer) THEN
      RAISE EXCEPTION 'projeto de outro cliente' USING ERRCODE = 'check_violation';
    END IF;
  ELSIF OLD.opened_via = 'portal' AND (NEW.title <> OLD.title OR NEW.description <> OLD.description) THEN
    RAISE EXCEPTION 'o texto do cliente não muda' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER service_tickets_portal_guard BEFORE INSERT OR UPDATE ON service_tickets
  FOR EACH ROW EXECUTE FUNCTION service_tickets_portal_guard();

CREATE TABLE ticket_messages (
  id                    uuid        PRIMARY KEY,
  tenant_id             uuid        NOT NULL REFERENCES tenants (id),
  ticket_id             uuid        NOT NULL,
  author_membership_id  uuid        NOT NULL,
  from_customer         boolean     NOT NULL,
  body                  text        NOT NULL CHECK (length(btrim(body)) BETWEEN 1 AND 2000),
  created_at            timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT ticket_messages_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT ticket_messages_ticket_fk FOREIGN KEY (tenant_id, ticket_id) REFERENCES service_tickets (tenant_id, id),
  CONSTRAINT ticket_messages_author_fk FOREIGN KEY (tenant_id, author_membership_id) REFERENCES tenant_memberships (tenant_id, id)
);
CREATE INDEX ticket_messages_ticket_idx ON ticket_messages (tenant_id, ticket_id, created_at);

-- +goose StatementBegin
CREATE FUNCTION ticket_messages_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  account_customer uuid;
  ticket_customer uuid;
BEGIN
  SELECT p.customer_id INTO ticket_customer FROM service_tickets t
  JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
  WHERE t.tenant_id = NEW.tenant_id AND t.id = NEW.ticket_id AND t.opened_via = 'portal'
    AND t.status NOT IN ('resolved', 'closed');
  IF ticket_customer IS NULL THEN
    RAISE EXCEPTION 'mensagem só em chamado do portal ainda ativo' USING ERRCODE = 'check_violation';
  END IF;
  SELECT a.customer_id INTO account_customer FROM customer_portal_accounts a
  WHERE a.tenant_id = NEW.tenant_id AND a.membership_id = NEW.author_membership_id;
  IF NEW.from_customer <> (account_customer IS NOT NULL)
     OR (account_customer IS NOT NULL AND account_customer <> ticket_customer) THEN
    RAISE EXCEPTION 'autor da mensagem não confere' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER ticket_messages_guard BEFORE INSERT ON ticket_messages
  FOR EACH ROW EXECUTE FUNCTION ticket_messages_guard();

-- Só inclusão: sem UPDATE nem DELETE para a aplicação.
GRANT SELECT, INSERT ON ticket_messages TO app_runtime;
ALTER TABLE ticket_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY ticket_messages_tenant ON ticket_messages FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('customer.portal.ticket', 'Abrir chamado e conversar com a equipe pelo portal');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, 'customer.portal.ticket', 'self'
FROM roles r WHERE r.key = 'customer' AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code = 'customer.portal.ticket';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code = 'customer.portal.ticket';
DROP TABLE IF EXISTS ticket_messages;
DROP FUNCTION IF EXISTS ticket_messages_guard();
DROP TRIGGER IF EXISTS service_tickets_portal_guard ON service_tickets;
DROP FUNCTION IF EXISTS service_tickets_portal_guard();
-- Chamado do portal continua existindo, com origem "outro" (a origem não muda pela aplicação).
ALTER TABLE service_tickets NO FORCE ROW LEVEL SECURITY;
ALTER TABLE service_tickets DISABLE TRIGGER service_tickets_guard;
UPDATE service_tickets SET opened_via = 'other' WHERE opened_via = 'portal';
ALTER TABLE service_tickets ENABLE TRIGGER service_tickets_guard;
ALTER TABLE service_tickets FORCE ROW LEVEL SECURITY;
ALTER TABLE service_tickets DROP CONSTRAINT service_tickets_opened_via_check;
ALTER TABLE service_tickets ADD CONSTRAINT service_tickets_opened_via_check
  CHECK (opened_via IN ('phone', 'whatsapp', 'email', 'in_person', 'internal', 'other'));
