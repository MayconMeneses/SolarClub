-- PROVISÓRIO (docs/adr/0026): chamados de pós-venda (Release 4, fatia 7a).
-- Especificação §11.4: OPEN → TRIAGED → ASSIGNED → WAITING_CUSTOMER / WAITING_PART / IN_PROGRESS → RESOLVED → CLOSED.
-- §10.4: service_tickets com abertura, ativo/projeto, prioridade, status e próxima ação; trilha imutável.
-- O chamado não tem custo nem garantia: garantia/RMA é P1, e o software não decide validade de garantia.

-- +goose Up
CREATE TABLE service_tickets (
  id                        uuid        PRIMARY KEY,
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  project_id                uuid        NOT NULL,
  asset_id                  uuid        NULL,
  title                     text        NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
  description               text        NOT NULL CHECK (length(btrim(description)) BETWEEN 1 AND 2000),
  opened_via                text        NOT NULL CHECK (opened_via IN ('phone', 'whatsapp', 'email', 'in_person', 'internal', 'other')),
  priority                  text        NOT NULL CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
  status                    text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'triaged', 'assigned',
                              'waiting_customer', 'waiting_part', 'in_progress', 'resolved', 'closed')),
  assignee_membership_id    uuid        NULL,
  next_action               text        NULL CHECK (next_action IS NULL OR length(btrim(next_action)) BETWEEN 1 AND 300),
  next_action_due           date        NULL,
  resolution                text        NULL CHECK (resolution IS NULL OR length(btrim(resolution)) BETWEEN 1 AND 1000),
  resolved_at               timestamptz NULL,
  closed_at                 timestamptz NULL,
  version                   integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id  uuid        NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  updated_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT service_tickets_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT service_tickets_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT service_tickets_asset_fk FOREIGN KEY (tenant_id, asset_id) REFERENCES serialized_assets (tenant_id, id),
  CONSTRAINT service_tickets_assignee_fk FOREIGN KEY (tenant_id, assignee_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT service_tickets_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  -- Chamado ativo tem próxima ação com data; resolvido e fechado não.
  CONSTRAINT service_tickets_next_action_ck CHECK (status IN ('resolved', 'closed')
    OR (next_action IS NOT NULL AND next_action_due IS NOT NULL)),
  -- Do "atribuído" em diante há responsável.
  CONSTRAINT service_tickets_assignee_ck CHECK (status IN ('open', 'triaged') OR assignee_membership_id IS NOT NULL),
  -- Resolução existe exatamente quando resolvido ou fechado.
  CONSTRAINT service_tickets_resolution_ck CHECK ((status IN ('resolved', 'closed')) = (resolution IS NOT NULL AND resolved_at IS NOT NULL)),
  CONSTRAINT service_tickets_closed_ck CHECK ((status = 'closed') = (closed_at IS NOT NULL))
);
CREATE INDEX service_tickets_project_idx ON service_tickets (tenant_id, project_id);
CREATE INDEX service_tickets_active_idx ON service_tickets (tenant_id, next_action_due) WHERE status NOT IN ('resolved', 'closed');
CREATE TRIGGER service_tickets_updated_at BEFORE UPDATE ON service_tickets FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Trilha do chamado: só inclusão (sem UPDATE/DELETE para a aplicação).
CREATE TABLE ticket_events (
  id                      uuid        PRIMARY KEY,
  tenant_id               uuid        NOT NULL REFERENCES tenants (id),
  ticket_id               uuid        NOT NULL,
  kind                    text        NOT NULL CHECK (kind IN ('opened', 'updated', 'status_changed', 'assigned')),
  from_status             text        NULL,
  to_status               text        NULL,
  assignee_membership_id  uuid        NULL,
  note                    text        NULL CHECK (note IS NULL OR length(btrim(note)) BETWEEN 1 AND 1000),
  actor_membership_id     uuid        NOT NULL,
  occurred_at             timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT ticket_events_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT ticket_events_ticket_fk FOREIGN KEY (tenant_id, ticket_id) REFERENCES service_tickets (tenant_id, id),
  CONSTRAINT ticket_events_assignee_fk FOREIGN KEY (tenant_id, assignee_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT ticket_events_actor_fk FOREIGN KEY (tenant_id, actor_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT ticket_events_status_ck CHECK ((kind = 'status_changed') = (from_status IS NOT NULL AND to_status IS NOT NULL)),
  CONSTRAINT ticket_events_assigned_ck CHECK ((kind = 'assigned') = (assignee_membership_id IS NOT NULL))
);
CREATE INDEX ticket_events_ticket_idx ON ticket_events (tenant_id, ticket_id, occurred_at);

-- Na inclusão: começa aberto; equipamento do mesmo projeto e instalado.
-- Na alteração: fechado é definitivo; projeto, equipamento, origem e autor não mudam; transições da §11.4.
-- Desvio registrado no ADR 0026: resolvido pode voltar a "em atendimento" (reabertura), e qualquer estado ativo
-- pode ir a resolvido (chamado inválido é resolvido com o motivo).
-- +goose StatementBegin
CREATE FUNCTION service_tickets_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  active text[] := ARRAY['waiting_customer', 'waiting_part', 'in_progress'];
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NEW.status <> 'open' THEN
      RAISE EXCEPTION 'chamado começa aberto' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.asset_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM serialized_assets a WHERE a.tenant_id = NEW.tenant_id
         AND a.id = NEW.asset_id AND a.project_id = NEW.project_id AND a.status = 'installed') THEN
      RAISE EXCEPTION 'equipamento de outro projeto ou fora de uso' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.status = 'closed' THEN
    RAISE EXCEPTION 'chamado fechado é definitivo' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.project_id <> OLD.project_id OR NEW.asset_id IS DISTINCT FROM OLD.asset_id OR NEW.opened_via <> OLD.opened_via
     OR NEW.created_by_membership_id <> OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'projeto, equipamento, origem e autor do chamado não mudam' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status <> OLD.status AND NOT (
       (OLD.status = 'open' AND NEW.status IN ('triaged', 'resolved'))
    OR (OLD.status = 'triaged' AND NEW.status IN ('assigned', 'resolved'))
    OR (OLD.status = 'assigned' AND (NEW.status = ANY (active) OR NEW.status = 'resolved'))
    OR (OLD.status = ANY (active) AND (NEW.status = ANY (active) OR NEW.status = 'resolved'))
    OR (OLD.status = 'resolved' AND NEW.status IN ('closed', 'in_progress'))
  ) THEN
    RAISE EXCEPTION 'transição de chamado inválida: % → %', OLD.status, NEW.status USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER service_tickets_guard BEFORE INSERT OR UPDATE ON service_tickets
  FOR EACH ROW EXECUTE FUNCTION service_tickets_guard();

GRANT SELECT, INSERT, UPDATE ON service_tickets TO app_runtime;
GRANT SELECT, INSERT ON ticket_events TO app_runtime;
ALTER TABLE service_tickets ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_tickets FORCE ROW LEVEL SECURITY;
CREATE POLICY service_tickets_tenant ON service_tickets FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE ticket_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket_events FORCE ROW LEVEL SECURITY;
CREATE POLICY ticket_events_tenant ON ticket_events FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- Matriz §5.4 (Ativos/garantia/RMA): pós-venda gerencia; campo age nos projetos vinculados.
-- Leitura e escrita: proprietário, administrador e pós-venda (empresa); coordenador de instalação e técnico interno
-- (projeto). Atribuir continua com ticket.record.assign (00004: proprietário, administrador e pós-venda).
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('ticket.record.read', 'Ver chamados de pós-venda'),
  ('ticket.record.write', 'Abrir e atualizar chamados de pós-venda');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'ticket.record.read', 'tenant'),
  ('administrator', 'ticket.record.read', 'tenant'),
  ('after_sales', 'ticket.record.read', 'tenant'),
  ('installation_coordinator', 'ticket.record.read', 'project'),
  ('internal_technician', 'ticket.record.read', 'project'),
  ('owner', 'ticket.record.write', 'tenant'),
  ('administrator', 'ticket.record.write', 'tenant'),
  ('after_sales', 'ticket.record.write', 'tenant'),
  ('installation_coordinator', 'ticket.record.write', 'project'),
  ('internal_technician', 'ticket.record.write', 'project')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code IN ('ticket.record.read', 'ticket.record.write');
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code IN ('ticket.record.read', 'ticket.record.write');
DROP TABLE IF EXISTS ticket_events;
DROP TABLE IF EXISTS service_tickets;
DROP FUNCTION IF EXISTS service_tickets_guard();
