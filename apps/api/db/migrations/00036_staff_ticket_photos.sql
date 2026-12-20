-- PROVISÓRIO (docs/adr/0043): a equipe também envia foto no chamado do portal. O ramo da conta de portal continua
-- igual (só foto, no chamado ativo do próprio cliente, e nenhum outro documento). O ramo da equipe exige chamado do
-- portal ainda ativo e a oportunidade do projeto do chamado; a permissão (ticket.record.write no projeto) é da API.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION documents_ticket_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  account_customer uuid;
BEGIN
  SELECT a.customer_id INTO account_customer FROM customer_portal_accounts a
  WHERE a.tenant_id = NEW.tenant_id AND a.membership_id = NEW.uploaded_by_membership_id;
  IF account_customer IS NOT NULL THEN
    IF NEW.ticket_id IS NULL THEN
      RAISE EXCEPTION 'conta de portal só envia foto de chamado' USING ERRCODE = 'check_violation';
    END IF;
    IF NOT EXISTS (
         SELECT 1 FROM service_tickets t JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
         WHERE t.tenant_id = NEW.tenant_id AND t.id = NEW.ticket_id AND t.opened_via = 'portal'
           AND t.status NOT IN ('resolved', 'closed')
           AND p.customer_id = account_customer AND p.opportunity_id = NEW.opportunity_id) THEN
      RAISE EXCEPTION 'chamado da foto não confere' USING ERRCODE = 'check_violation';
    END IF;
  ELSIF NEW.ticket_id IS NOT NULL AND NOT EXISTS (
       SELECT 1 FROM service_tickets t JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
       WHERE t.tenant_id = NEW.tenant_id AND t.id = NEW.ticket_id AND t.opened_via = 'portal'
         AND t.status NOT IN ('resolved', 'closed') AND p.opportunity_id = NEW.opportunity_id) THEN
    RAISE EXCEPTION 'chamado da foto não confere' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION documents_ticket_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  account_customer uuid;
BEGIN
  SELECT a.customer_id INTO account_customer FROM customer_portal_accounts a
  WHERE a.tenant_id = NEW.tenant_id AND a.membership_id = NEW.uploaded_by_membership_id;
  IF (NEW.ticket_id IS NOT NULL) <> (account_customer IS NOT NULL) THEN
    RAISE EXCEPTION 'foto de chamado só da conta de portal' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.ticket_id IS NOT NULL AND NOT EXISTS (
       SELECT 1 FROM service_tickets t JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
       WHERE t.tenant_id = NEW.tenant_id AND t.id = NEW.ticket_id AND t.opened_via = 'portal'
         AND t.status NOT IN ('resolved', 'closed')
         AND p.customer_id = account_customer AND p.opportunity_id = NEW.opportunity_id) THEN
    RAISE EXCEPTION 'chamado da foto não confere' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
