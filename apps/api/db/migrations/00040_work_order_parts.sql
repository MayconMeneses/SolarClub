-- PROVISÓRIO (docs/adr/0052): peças usadas na visita de pós-venda. Registro do que foi usado, sem preço nem estoque.
-- Só entra ou sai peça com a ordem em execução e o chamado ativo. Tirar não apaga: a linha guarda quem tirou e quando.

-- +goose Up
CREATE TABLE work_order_parts (
  id                        uuid          PRIMARY KEY,
  tenant_id                 uuid          NOT NULL REFERENCES tenants (id),
  work_order_id             uuid          NOT NULL,
  description               text          NOT NULL CHECK (length(btrim(description)) BETWEEN 1 AND 300),
  quantity                  numeric(14,3) NOT NULL CHECK (quantity > 0),
  unit                      text          NOT NULL CHECK (length(btrim(unit)) BETWEEN 1 AND 20),
  added_by_membership_id    uuid          NOT NULL,
  created_at                timestamptz   NOT NULL DEFAULT now(),
  removed_by_membership_id  uuid          NULL,
  removed_at                timestamptz   NULL,
  CONSTRAINT work_order_parts_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT work_order_parts_order_fk FOREIGN KEY (tenant_id, work_order_id) REFERENCES work_orders (tenant_id, id),
  CONSTRAINT work_order_parts_added_fk FOREIGN KEY (tenant_id, added_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT work_order_parts_removed_fk FOREIGN KEY (tenant_id, removed_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT work_order_parts_removed_ck CHECK ((removed_at IS NULL) = (removed_by_membership_id IS NULL))
);
CREATE INDEX work_order_parts_order_idx ON work_order_parts (tenant_id, work_order_id);

-- +goose StatementBegin
CREATE FUNCTION work_order_parts_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM work_orders o JOIN service_tickets t ON t.tenant_id = o.tenant_id AND t.id = o.ticket_id
       WHERE o.tenant_id = NEW.tenant_id AND o.id = NEW.work_order_id AND o.status = 'in_progress'
         AND t.status NOT IN ('resolved', 'closed')) THEN
    RAISE EXCEPTION 'peça só muda com a ordem de serviço em execução' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'INSERT' AND NEW.removed_at IS NOT NULL THEN
    RAISE EXCEPTION 'peça não entra já retirada' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'UPDATE' AND OLD.removed_at IS NOT NULL THEN
    RAISE EXCEPTION 'peça retirada é definitiva' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER work_order_parts_guard BEFORE INSERT OR UPDATE ON work_order_parts
  FOR EACH ROW EXECUTE FUNCTION work_order_parts_guard();

-- A aplicação só inclui e marca como retirada: descrição, quantidade e autor não mudam, e nada é apagado.
GRANT SELECT, INSERT ON work_order_parts TO app_runtime;
GRANT UPDATE (removed_at, removed_by_membership_id) ON work_order_parts TO app_runtime;
ALTER TABLE work_order_parts ENABLE ROW LEVEL SECURITY;
ALTER TABLE work_order_parts FORCE ROW LEVEL SECURITY;
CREATE POLICY work_order_parts_tenant ON work_order_parts FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- Histórico do chamado: a peça vai na observação, como estava no momento.
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_kind_check;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_kind_check CHECK (kind IN ('opened', 'updated', 'status_changed',
  'assigned', 'work_order_created', 'work_order_updated', 'work_order_status_changed', 'work_order_part_added',
  'work_order_part_removed'));

-- +goose Down
-- RLS forçada vale também para o dono: sem desligá-la, o DELETE não veria as linhas.
ALTER TABLE ticket_events NO FORCE ROW LEVEL SECURITY;
DELETE FROM ticket_events WHERE kind IN ('work_order_part_added', 'work_order_part_removed');
ALTER TABLE ticket_events FORCE ROW LEVEL SECURITY;
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_kind_check;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_kind_check CHECK (kind IN ('opened', 'updated', 'status_changed',
  'assigned', 'work_order_created', 'work_order_updated', 'work_order_status_changed'));
DROP TABLE IF EXISTS work_order_parts;
DROP FUNCTION IF EXISTS work_order_parts_guard();
