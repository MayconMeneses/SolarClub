-- PROVISÓRIO (docs/adr/0014): eventos automáticos da timeline da oportunidade, gravados na mesma transação da ação.
-- Só inclusão: é registro do que aconteceu (como as atividades, H14).

-- +goose Up
CREATE TABLE opportunity_events (
  id                  uuid        PRIMARY KEY,
  tenant_id           uuid        NOT NULL REFERENCES tenants (id),
  opportunity_id      uuid        NOT NULL,
  kind                text        NOT NULL CHECK (kind IN ('created', 'stage_changed', 'owner_changed', 'proposal_created',
                                    'proposal_sent', 'proposal_accepted', 'project_created', 'document_added',
                                    'document_verified', 'document_rejected', 'task_created', 'task_completed')),
  actor_membership_id uuid        NULL,
  from_value          text        NULL CHECK (from_value IS NULL OR length(from_value) <= 200),
  to_value            text        NULL CHECK (to_value IS NULL OR length(to_value) <= 200),
  ref_id              uuid        NULL,
  ref_label           text        NULL CHECK (ref_label IS NULL OR length(ref_label) <= 200),
  occurred_at         timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT opportunity_events_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT opportunity_events_opportunity_fk FOREIGN KEY (tenant_id, opportunity_id) REFERENCES opportunities (tenant_id, id),
  CONSTRAINT opportunity_events_actor_fk FOREIGN KEY (tenant_id, actor_membership_id) REFERENCES tenant_memberships (tenant_id, id)
);
CREATE INDEX opportunity_events_opp_idx ON opportunity_events (tenant_id, opportunity_id, occurred_at DESC);

GRANT SELECT, INSERT ON opportunity_events TO app_runtime;
ALTER TABLE opportunity_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE opportunity_events FORCE ROW LEVEL SECURITY;
CREATE POLICY opportunity_events_tenant ON opportunity_events FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS opportunity_events;
