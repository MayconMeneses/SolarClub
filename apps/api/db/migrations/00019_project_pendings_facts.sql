-- PROVISÓRIO (docs/adr/0017): pendências e protocolo com a distribuidora como registros acompanháveis (Release 2),
-- e fatos externos do projeto, cada um com a sua evidência. Sem envio automático a portais.

-- +goose Up
CREATE TABLE project_pendings (
  id                        uuid        PRIMARY KEY,
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  project_id                uuid        NOT NULL,
  title                     text        NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
  -- Regra de pronto do Release 2: responsável, estado, fonte e próxima ação obrigatórios.
  source                    text        NOT NULL CHECK (source IN ('utility', 'customer', 'internal', 'supplier', 'other')),
  responsible_membership_id uuid        NOT NULL,
  status                    text        NOT NULL DEFAULT 'open'
                                        CHECK (status IN ('open', 'waiting_external', 'resolved', 'cancelled')),
  next_action               text        NULL CHECK (next_action IS NULL OR length(btrim(next_action)) BETWEEN 1 AND 300),
  next_action_due           date        NULL,
  protocol_number           text        NULL CHECK (protocol_number IS NULL OR length(btrim(protocol_number)) BETWEEN 1 AND 100),
  resolution_note           text        NULL CHECK (resolution_note IS NULL OR length(resolution_note) <= 1000),
  closed_at                 timestamptz NULL,
  version                   integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id  uuid        NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  updated_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT project_pendings_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT project_pendings_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT project_pendings_responsible_fk FOREIGN KEY (tenant_id, responsible_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT project_pendings_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  -- Aberta ou aguardando terceiro: sempre com próxima ação e data. Fechada: com data de fechamento.
  CONSTRAINT project_pendings_next_ck CHECK (status IN ('resolved', 'cancelled') OR (next_action IS NOT NULL AND next_action_due IS NOT NULL)),
  CONSTRAINT project_pendings_closed_ck CHECK ((status IN ('resolved', 'cancelled')) = (closed_at IS NOT NULL)),
  -- Aguardando a distribuidora sem número de protocolo não é acompanhável.
  CONSTRAINT project_pendings_protocol_ck CHECK (NOT (status = 'waiting_external' AND source = 'utility' AND protocol_number IS NULL))
);
CREATE INDEX project_pendings_project_idx ON project_pendings (tenant_id, project_id, status);
CREATE INDEX project_pendings_due_idx ON project_pendings (tenant_id, next_action_due) WHERE status IN ('open', 'waiting_external');
CREATE TRIGGER project_pendings_updated_at BEFORE UPDATE ON project_pendings FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Fatos externos são fatos diferentes ("aprovado pela distribuidora" ≠ "conectado" ≠ "comissionado" ≠ "entregue"),
-- cada um com evidência própria. Nesta fase a API registra só utility_approved; os outros ficam reservados.
CREATE TABLE project_facts (
  id                      uuid        PRIMARY KEY,
  tenant_id               uuid        NOT NULL REFERENCES tenants (id),
  project_id              uuid        NOT NULL,
  kind                    text        NOT NULL CHECK (kind IN ('utility_approved', 'connected', 'commissioned', 'delivered')),
  occurred_on             date        NOT NULL,
  -- Confirmado só com evidência de fonte e protocolo.
  evidence_source         text        NOT NULL CHECK (length(btrim(evidence_source)) BETWEEN 1 AND 200),
  protocol_number         text        NOT NULL CHECK (length(btrim(protocol_number)) BETWEEN 1 AND 100),
  recorded_by_membership_id uuid      NOT NULL,
  recorded_at             timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT project_facts_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT project_facts_one_per_kind UNIQUE (tenant_id, project_id, kind),
  CONSTRAINT project_facts_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT project_facts_recorder_fk FOREIGN KEY (tenant_id, recorded_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);

-- Pendência: a aplicação cria e altera, não apaga (cancelar é um estado). Fato: só inclusão.
GRANT SELECT, INSERT, UPDATE ON project_pendings TO app_runtime;
GRANT SELECT, INSERT ON project_facts TO app_runtime;
ALTER TABLE project_pendings ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_pendings FORCE ROW LEVEL SECURITY;
CREATE POLICY project_pendings_tenant ON project_pendings FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE project_facts ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_facts FORCE ROW LEVEL SECURITY;
CREATE POLICY project_facts_tenant ON project_facts FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- H27: permissões. Pendências: empresa (proprietário, administrador, gestor comercial), engenharia e coordenação
-- de instalação no escopo de projeto; vendedor lê as dos projetos das vendas dele. Fato externo: empresa e
-- engenharia (projeto).
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('project.pending.read',  'Ver pendências e protocolos do projeto'),
  ('project.pending.write', 'Criar e acompanhar pendências e protocolos do projeto'),
  ('project.fact.record',   'Registrar fato externo do projeto (ex.: aprovação da distribuidora) com evidência');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'project.pending.read', 'tenant'), ('owner', 'project.pending.write', 'tenant'), ('owner', 'project.fact.record', 'tenant'),
  ('administrator', 'project.pending.read', 'tenant'), ('administrator', 'project.pending.write', 'tenant'),
  ('administrator', 'project.fact.record', 'tenant'),
  ('commercial_manager', 'project.pending.read', 'tenant'), ('commercial_manager', 'project.pending.write', 'tenant'),
  ('seller', 'project.pending.read', 'self'),
  ('engineering', 'project.pending.read', 'project'), ('engineering', 'project.pending.write', 'project'),
  ('engineering', 'project.fact.record', 'project'),
  ('installation_coordinator', 'project.pending.read', 'project'), ('installation_coordinator', 'project.pending.write', 'project')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code IN ('project.pending.read', 'project.pending.write', 'project.fact.record');
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code IN ('project.pending.read', 'project.pending.write', 'project.fact.record');
DROP TABLE IF EXISTS project_facts;
DROP TABLE IF EXISTS project_pendings;
