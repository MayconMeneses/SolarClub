-- PROVISÓRIO (docs/adr/0039): até onde cada conta de portal leu a conversa de cada chamado, para o aviso de resposta
-- nova. Por conta, não por cliente: duas pessoas do mesmo cliente têm cada uma o seu aviso.
-- No banco também: a conta só marca chamado do portal do próprio cliente, e a marca só avança.

-- +goose Up
CREATE TABLE portal_ticket_reads (
  tenant_id      uuid        NOT NULL REFERENCES tenants (id),
  membership_id  uuid        NOT NULL,
  ticket_id      uuid        NOT NULL,
  read_up_to     timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, membership_id, ticket_id),
  CONSTRAINT portal_ticket_reads_account_fk FOREIGN KEY (tenant_id, membership_id)
    REFERENCES customer_portal_accounts (tenant_id, membership_id) ON DELETE CASCADE,
  CONSTRAINT portal_ticket_reads_ticket_fk FOREIGN KEY (tenant_id, ticket_id)
    REFERENCES service_tickets (tenant_id, id) ON DELETE CASCADE
);

-- +goose StatementBegin
CREATE FUNCTION portal_ticket_reads_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM customer_portal_accounts a
       JOIN service_tickets t ON t.tenant_id = a.tenant_id AND t.id = NEW.ticket_id AND t.opened_via = 'portal'
       JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id AND p.customer_id = a.customer_id
       WHERE a.tenant_id = NEW.tenant_id AND a.membership_id = NEW.membership_id) THEN
    RAISE EXCEPTION 'leitura só de chamado do portal do próprio cliente' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'UPDATE' AND (NEW.read_up_to < OLD.read_up_to OR NEW.membership_id <> OLD.membership_id
       OR NEW.ticket_id <> OLD.ticket_id) THEN
    RAISE EXCEPTION 'a marca de leitura só avança' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER portal_ticket_reads_guard BEFORE INSERT OR UPDATE ON portal_ticket_reads
  FOR EACH ROW EXECUTE FUNCTION portal_ticket_reads_guard();

GRANT SELECT, INSERT, UPDATE ON portal_ticket_reads TO app_runtime;
ALTER TABLE portal_ticket_reads ENABLE ROW LEVEL SECURITY;
ALTER TABLE portal_ticket_reads FORCE ROW LEVEL SECURITY;
CREATE POLICY portal_ticket_reads_tenant ON portal_ticket_reads FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS portal_ticket_reads;
DROP FUNCTION IF EXISTS portal_ticket_reads_guard();
