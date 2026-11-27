-- PROVISÓRIO (docs/adr/0011): Fase 4 sem o Pacote MVP. Oportunidades (lead e oportunidade na mesma entidade, H4),
-- atividades só de inclusão (H14) e as permissões comerciais da fase. Evolução por migrations novas.

-- +goose Up
CREATE TABLE opportunities (
  id                    uuid        PRIMARY KEY,
  tenant_id             uuid        NOT NULL REFERENCES tenants (id),
  customer_id           uuid        NOT NULL,
  owner_membership_id   uuid        NOT NULL,
  title                 text        NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
  stage                 text        NOT NULL DEFAULT 'lead'
                                    CHECK (stage IN ('lead', 'qualified', 'proposal', 'negotiation', 'won', 'lost')),
  estimated_value_cents bigint      NULL CHECK (estimated_value_cents IS NULL OR estimated_value_cents >= 0),
  next_action           text        NULL CHECK (next_action IS NULL OR length(btrim(next_action)) BETWEEN 1 AND 300),
  next_action_due       date        NULL,
  lost_reason           text        NULL CHECK (lost_reason IS NULL OR length(btrim(lost_reason)) BETWEEN 1 AND 500),
  closed_at             timestamptz NULL,
  version               integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT opportunities_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT opportunities_customer_fk FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  CONSTRAINT opportunities_owner_fk FOREIGN KEY (tenant_id, owner_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  -- Perdida exige motivo; fechada (ganha/perdida) tem data de fechamento.
  CONSTRAINT opportunities_lost_reason_ck CHECK ((stage = 'lost') = (lost_reason IS NOT NULL)),
  CONSTRAINT opportunities_closed_ck CHECK ((stage IN ('won', 'lost')) = (closed_at IS NOT NULL))
);
CREATE INDEX opportunities_owner_idx ON opportunities (tenant_id, owner_membership_id, id);
CREATE INDEX opportunities_customer_idx ON opportunities (tenant_id, customer_id);
CREATE INDEX customers_owner_idx ON customers (tenant_id, owner_membership_id, id);
CREATE TRIGGER opportunities_updated_at BEFORE UPDATE ON opportunities FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE opportunity_activities (
  id                   uuid        PRIMARY KEY,
  tenant_id            uuid        NOT NULL REFERENCES tenants (id),
  opportunity_id       uuid        NOT NULL,
  author_membership_id uuid        NOT NULL,
  kind                 text        NOT NULL CHECK (kind IN ('note', 'call', 'meeting', 'visit', 'message')),
  body                 text        NOT NULL CHECK (length(btrim(body)) BETWEEN 1 AND 4000),
  occurred_at          timestamptz NOT NULL,
  created_at           timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT opportunity_activities_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT opportunity_activities_opportunity_fk FOREIGN KEY (tenant_id, opportunity_id)
    REFERENCES opportunities (tenant_id, id),
  CONSTRAINT opportunity_activities_author_fk FOREIGN KEY (tenant_id, author_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);
CREATE INDEX opportunity_activities_opp_idx ON opportunity_activities (tenant_id, opportunity_id, occurred_at DESC);

-- Atividade é registro do que aconteceu: a aplicação só insere e lê (H14).
GRANT SELECT, INSERT, UPDATE ON opportunities TO app_runtime;
GRANT SELECT, INSERT ON opportunity_activities TO app_runtime;

ALTER TABLE opportunities ENABLE ROW LEVEL SECURITY;
ALTER TABLE opportunities FORCE ROW LEVEL SECURITY;
CREATE POLICY opportunities_tenant ON opportunities FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE opportunity_activities ENABLE ROW LEVEL SECURITY;
ALTER TABLE opportunity_activities FORCE ROW LEVEL SECURITY;
CREATE POLICY opportunity_activities_tenant ON opportunity_activities FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- Permissões comerciais da Fase 4 (todas de uma vez; propostas e projetos chegam nas migrations seguintes).
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;

INSERT INTO permissions (code, description) VALUES
  ('opportunity.record.read',    'Ver leads, oportunidades e atividades'),
  ('opportunity.record.write',   'Criar e alterar leads e oportunidades e registrar atividades'),
  ('proposal.record.read',       'Ver propostas e versões'),
  ('proposal.record.write',      'Criar propostas, editar rascunhos e enviar versões'),
  ('proposal.acceptance.record', 'Registrar o aceite de uma proposta (cria o projeto)'),
  ('project.record.read',        'Ver projetos');

INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'opportunity.record.read', 'tenant'),
  ('owner', 'opportunity.record.write', 'tenant'),
  ('owner', 'proposal.record.read', 'tenant'),
  ('owner', 'proposal.record.write', 'tenant'),
  ('owner', 'proposal.acceptance.record', 'tenant'),
  ('owner', 'project.record.read', 'tenant'),
  ('administrator', 'opportunity.record.read', 'tenant'),
  ('administrator', 'opportunity.record.write', 'tenant'),
  ('administrator', 'proposal.record.read', 'tenant'),
  ('administrator', 'proposal.record.write', 'tenant'),
  ('administrator', 'proposal.acceptance.record', 'tenant'),
  ('administrator', 'project.record.read', 'tenant'),
  ('commercial_manager', 'opportunity.record.read', 'tenant'),
  ('commercial_manager', 'opportunity.record.write', 'tenant'),
  ('commercial_manager', 'proposal.record.read', 'tenant'),
  ('commercial_manager', 'proposal.record.write', 'tenant'),
  ('commercial_manager', 'proposal.acceptance.record', 'tenant'),
  ('commercial_manager', 'project.record.read', 'tenant'),
  -- Vendedor: só o que é dele (H6).
  ('seller', 'opportunity.record.read', 'self'),
  ('seller', 'opportunity.record.write', 'self'),
  ('seller', 'proposal.record.read', 'self'),
  ('seller', 'proposal.record.write', 'self'),
  ('seller', 'proposal.acceptance.record', 'self'),
  ('seller', 'project.record.read', 'self'),
  -- Proposta em leitura para quem a matriz dá "R técnico / R resumo"; projeto no escopo de projeto (negado até
  -- existir vínculo com projeto, H6) e financeiro em toda a empresa.
  ('engineering', 'project.record.read', 'project'),
  ('installation_coordinator', 'project.record.read', 'project'),
  ('internal_technician', 'project.record.read', 'project'),
  ('finance', 'project.record.read', 'tenant'),
  ('finance', 'proposal.record.read', 'tenant'),
  ('after_sales', 'project.record.read', 'tenant')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;

ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code IN ('opportunity.record.read', 'opportunity.record.write',
  'proposal.record.read', 'proposal.record.write', 'proposal.acceptance.record', 'project.record.read');
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code IN ('opportunity.record.read', 'opportunity.record.write',
  'proposal.record.read', 'proposal.record.write', 'proposal.acceptance.record', 'project.record.read');
DROP TABLE IF EXISTS opportunity_activities;
DROP TABLE IF EXISTS opportunities;
DROP INDEX IF EXISTS customers_owner_idx;
