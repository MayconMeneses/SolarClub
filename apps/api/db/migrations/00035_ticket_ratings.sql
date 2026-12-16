-- PROVISÓRIO (docs/adr/0040): o cliente avalia, pelo portal, o atendimento de um chamado resolvido.
-- Uma avaliação por chamado, de qualquer conta do cliente, e ela não muda. No banco também: só chamado do portal,
-- resolvido ou fechado, avaliado por conta de portal do próprio cliente.

-- +goose Up
CREATE TABLE ticket_ratings (
  tenant_id             uuid        NOT NULL REFERENCES tenants (id),
  ticket_id             uuid        NOT NULL,
  author_membership_id  uuid        NOT NULL,
  score                 smallint    NOT NULL CHECK (score BETWEEN 1 AND 5),
  comment               text        CHECK (comment IS NULL OR length(btrim(comment)) BETWEEN 1 AND 1000),
  resolved_at           timestamptz NOT NULL,
  created_at            timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, ticket_id),
  CONSTRAINT ticket_ratings_ticket_fk FOREIGN KEY (tenant_id, ticket_id) REFERENCES service_tickets (tenant_id, id),
  CONSTRAINT ticket_ratings_author_fk FOREIGN KEY (tenant_id, author_membership_id) REFERENCES tenant_memberships (tenant_id, id)
);

-- +goose StatementBegin
CREATE FUNCTION ticket_ratings_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  ticket_customer uuid;
  ticket_resolved timestamptz;
BEGIN
  SELECT p.customer_id, t.resolved_at INTO ticket_customer, ticket_resolved FROM service_tickets t
  JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
  WHERE t.tenant_id = NEW.tenant_id AND t.id = NEW.ticket_id AND t.opened_via = 'portal'
    AND t.status IN ('resolved', 'closed');
  IF ticket_customer IS NULL THEN
    RAISE EXCEPTION 'avaliação só de chamado do portal resolvido' USING ERRCODE = 'check_violation';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM customer_portal_accounts a WHERE a.tenant_id = NEW.tenant_id
       AND a.membership_id = NEW.author_membership_id AND a.customer_id = ticket_customer) THEN
    RAISE EXCEPTION 'avaliação só pelo próprio cliente' USING ERRCODE = 'check_violation';
  END IF;
  NEW.resolved_at := ticket_resolved;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER ticket_ratings_guard BEFORE INSERT ON ticket_ratings
  FOR EACH ROW EXECUTE FUNCTION ticket_ratings_guard();

-- Só inclusão: a avaliação não muda nem some pela aplicação.
GRANT SELECT, INSERT ON ticket_ratings TO app_runtime;
ALTER TABLE ticket_ratings ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket_ratings FORCE ROW LEVEL SECURITY;
CREATE POLICY ticket_ratings_tenant ON ticket_ratings FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS ticket_ratings;
DROP FUNCTION IF EXISTS ticket_ratings_guard();
