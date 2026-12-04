-- PROVISÓRIO (docs/adr/0027): ordens de serviço do chamado de pós-venda (Release 4, fatia 7b).
-- A especificação só cita a rota /tickets/{id}/work-orders (§8.3) e a entidade WorkOrder; o desenho está no ADR 0027.
-- Ordem de serviço: visita agendada (data e período) com um técnico, descrição do serviço e resultado ao terminar.
-- Estados: agendada → em execução → concluída; agendada ou em execução → cancelada. Concluída e cancelada são finais.

-- +goose Up
CREATE TABLE work_orders (
  id                          uuid        PRIMARY KEY,
  tenant_id                   uuid        NOT NULL REFERENCES tenants (id),
  ticket_id                   uuid        NOT NULL,
  technician_membership_id    uuid        NOT NULL,
  scheduled_date              date        NOT NULL,
  period                      text        NOT NULL CHECK (period IN ('morning', 'afternoon', 'full_day')),
  description                 text        NOT NULL CHECK (length(btrim(description)) BETWEEN 1 AND 1000),
  status                      text        NOT NULL DEFAULT 'scheduled'
                                CHECK (status IN ('scheduled', 'in_progress', 'completed', 'cancelled')),
  outcome                     text        NULL CHECK (outcome IS NULL OR length(btrim(outcome)) BETWEEN 1 AND 1000),
  finished_at                 timestamptz NULL,
  version                     integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id    uuid        NOT NULL,
  created_at                  timestamptz NOT NULL DEFAULT now(),
  updated_at                  timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT work_orders_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT work_orders_ticket_fk FOREIGN KEY (tenant_id, ticket_id) REFERENCES service_tickets (tenant_id, id),
  CONSTRAINT work_orders_technician_fk FOREIGN KEY (tenant_id, technician_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT work_orders_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  -- Resultado e término existem exatamente quando concluída ou cancelada.
  CONSTRAINT work_orders_outcome_ck CHECK ((status IN ('completed', 'cancelled')) = (outcome IS NOT NULL AND finished_at IS NOT NULL))
);
CREATE INDEX work_orders_ticket_idx ON work_orders (tenant_id, ticket_id);
CREATE INDEX work_orders_open_idx ON work_orders (tenant_id, technician_membership_id) WHERE status IN ('scheduled', 'in_progress');
CREATE TRIGGER work_orders_updated_at BEFORE UPDATE ON work_orders FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Na inclusão: começa agendada, e o chamado não pode estar resolvido nem fechado.
-- Na alteração: finais não mudam; chamado e autor não mudam; transições acima; chamado resolvido ou fechado congela.
-- +goose StatementBegin
CREATE FUNCTION work_orders_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM service_tickets t WHERE t.tenant_id = NEW.tenant_id AND t.id = NEW.ticket_id
             AND t.status IN ('resolved', 'closed')) THEN
    RAISE EXCEPTION 'chamado resolvido ou fechado não aceita ordem de serviço' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'INSERT' THEN
    IF NEW.status <> 'scheduled' THEN
      RAISE EXCEPTION 'ordem de serviço começa agendada' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.status IN ('completed', 'cancelled') THEN
    RAISE EXCEPTION 'ordem de serviço concluída ou cancelada é definitiva' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.ticket_id <> OLD.ticket_id OR NEW.created_by_membership_id <> OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'chamado e autor da ordem de serviço não mudam' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status <> OLD.status AND NOT (
       (OLD.status = 'scheduled' AND NEW.status IN ('in_progress', 'cancelled'))
    OR (OLD.status = 'in_progress' AND NEW.status IN ('completed', 'cancelled'))
  ) THEN
    RAISE EXCEPTION 'transição de ordem de serviço inválida: % → %', OLD.status, NEW.status USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER work_orders_guard BEFORE INSERT OR UPDATE ON work_orders
  FOR EACH ROW EXECUTE FUNCTION work_orders_guard();

-- Lado do chamado: não resolve nem fecha com ordem de serviço agendada ou em execução.
-- Gatilho separado do service_tickets_guard (00028), para o Down só precisar removê-lo.
-- +goose StatementBegin
CREATE FUNCTION service_tickets_work_orders_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.status <> OLD.status AND NEW.status IN ('resolved', 'closed') AND EXISTS (
       SELECT 1 FROM work_orders o WHERE o.tenant_id = NEW.tenant_id AND o.ticket_id = NEW.id
       AND o.status IN ('scheduled', 'in_progress')) THEN
    RAISE EXCEPTION 'chamado com ordem de serviço aberta não pode ser resolvido' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER service_tickets_work_orders_guard BEFORE UPDATE ON service_tickets
  FOR EACH ROW EXECUTE FUNCTION service_tickets_work_orders_guard();

GRANT SELECT, INSERT, UPDATE ON work_orders TO app_runtime;
ALTER TABLE work_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE work_orders FORCE ROW LEVEL SECURITY;
CREATE POLICY work_orders_tenant ON work_orders FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- Trilha única do chamado: as ordens de serviço entram em ticket_events.
-- work_order_created e work_order_updated guardam o técnico em assignee_membership_id;
-- work_order_status_changed guarda os estados da ordem em from_status/to_status.
ALTER TABLE ticket_events ADD COLUMN work_order_id uuid NULL;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_work_order_fk
  FOREIGN KEY (tenant_id, work_order_id) REFERENCES work_orders (tenant_id, id);
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_kind_check;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_kind_check CHECK (kind IN ('opened', 'updated', 'status_changed',
  'assigned', 'work_order_created', 'work_order_updated', 'work_order_status_changed'));
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_status_ck;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_status_ck CHECK ((kind IN ('status_changed', 'work_order_status_changed'))
  = (from_status IS NOT NULL AND to_status IS NOT NULL));
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_assigned_ck;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_assigned_ck CHECK ((kind IN ('assigned', 'work_order_created',
  'work_order_updated')) = (assignee_membership_id IS NOT NULL));
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_work_order_ck CHECK ((kind LIKE 'work\_order\_%')
  = (work_order_id IS NOT NULL));

-- +goose Down
-- RLS forçada vale também para o dono: sem desligá-la, o DELETE não veria as linhas.
ALTER TABLE ticket_events NO FORCE ROW LEVEL SECURITY;
DELETE FROM ticket_events WHERE work_order_id IS NOT NULL;
ALTER TABLE ticket_events FORCE ROW LEVEL SECURITY;
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_work_order_ck;
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_assigned_ck;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_assigned_ck CHECK ((kind = 'assigned') = (assignee_membership_id IS NOT NULL));
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_status_ck;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_status_ck CHECK ((kind = 'status_changed') = (from_status IS NOT NULL AND to_status IS NOT NULL));
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_kind_check;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_kind_check CHECK (kind IN ('opened', 'updated', 'status_changed', 'assigned'));
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_work_order_fk;
ALTER TABLE ticket_events DROP COLUMN work_order_id;
DROP TRIGGER IF EXISTS service_tickets_work_orders_guard ON service_tickets;
DROP FUNCTION IF EXISTS service_tickets_work_orders_guard();
DROP TABLE IF EXISTS work_orders;
DROP FUNCTION IF EXISTS work_orders_guard();
