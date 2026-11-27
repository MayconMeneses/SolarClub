-- PROVISÓRIO (docs/adr/0012): tarefas da oportunidade (H15–H17).

-- +goose Up
CREATE TABLE opportunity_tasks (
  id                        uuid        PRIMARY KEY,
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  opportunity_id            uuid        NOT NULL,
  title                     text        NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
  due_date                  date        NULL,
  assignee_membership_id    uuid        NOT NULL,
  status                    text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done')),
  completed_at              timestamptz NULL,
  completed_by_membership_id uuid       NULL,
  created_by_membership_id  uuid        NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT opportunity_tasks_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT opportunity_tasks_opportunity_fk FOREIGN KEY (tenant_id, opportunity_id) REFERENCES opportunities (tenant_id, id),
  CONSTRAINT opportunity_tasks_assignee_fk FOREIGN KEY (tenant_id, assignee_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT opportunity_tasks_completed_by_fk FOREIGN KEY (tenant_id, completed_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT opportunity_tasks_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT opportunity_tasks_done_ck CHECK ((status = 'done') = (completed_at IS NOT NULL AND completed_by_membership_id IS NOT NULL))
);
CREATE INDEX opportunity_tasks_opp_idx ON opportunity_tasks (tenant_id, opportunity_id, status, due_date);

-- Concluída não reabre nem muda (H17); aberta só pode virar concluída.
-- +goose StatementBegin
CREATE FUNCTION opportunity_tasks_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.status = 'done' THEN
    RAISE EXCEPTION 'tarefa concluída é imutável' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.opportunity_id <> OLD.opportunity_id
     OR NEW.title <> OLD.title OR NEW.due_date IS DISTINCT FROM OLD.due_date
     OR NEW.assignee_membership_id <> OLD.assignee_membership_id
     OR NEW.created_by_membership_id <> OLD.created_by_membership_id OR NEW.created_at <> OLD.created_at THEN
    RAISE EXCEPTION 'só a conclusão altera a tarefa' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER opportunity_tasks_guard BEFORE UPDATE ON opportunity_tasks
  FOR EACH ROW EXECUTE FUNCTION opportunity_tasks_guard();

GRANT SELECT, INSERT, UPDATE ON opportunity_tasks TO app_runtime;

ALTER TABLE opportunity_tasks ENABLE ROW LEVEL SECURITY;
ALTER TABLE opportunity_tasks FORCE ROW LEVEL SECURITY;
CREATE POLICY opportunity_tasks_tenant ON opportunity_tasks FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS opportunity_tasks;
DROP FUNCTION IF EXISTS opportunity_tasks_guard();
