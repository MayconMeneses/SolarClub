-- PROVISÓRIO (docs/adr/0011): projeto criado pelo aceite de uma versão de proposta (H12), com cópia (snapshot)
-- dos itens e do total. Um projeto por versão aceita e por oportunidade.

-- +goose Up
CREATE TABLE projects (
  id                       uuid        PRIMARY KEY,
  tenant_id                uuid        NOT NULL REFERENCES tenants (id),
  code                     text        NOT NULL CHECK (code ~ '^PRJ-[0-9]{6,}$'),
  name                     text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
  status                   text        NOT NULL DEFAULT 'active' CHECK (status IN ('active')),
  customer_id              uuid        NOT NULL,
  opportunity_id           uuid        NOT NULL,
  proposal_id              uuid        NOT NULL,
  proposal_version_id      uuid        NOT NULL,
  total_cents              bigint      NOT NULL CHECK (total_cents >= 0),
  created_by_membership_id uuid        NOT NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT projects_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT projects_code_uq UNIQUE (tenant_id, code),
  CONSTRAINT projects_version_uq UNIQUE (tenant_id, proposal_version_id),
  CONSTRAINT projects_opportunity_uq UNIQUE (tenant_id, opportunity_id),
  CONSTRAINT projects_customer_fk FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  CONSTRAINT projects_opportunity_fk FOREIGN KEY (tenant_id, opportunity_id) REFERENCES opportunities (tenant_id, id),
  CONSTRAINT projects_proposal_fk FOREIGN KEY (tenant_id, proposal_id) REFERENCES proposals (tenant_id, id),
  CONSTRAINT projects_version_fk FOREIGN KEY (tenant_id, proposal_version_id) REFERENCES proposal_versions (tenant_id, id),
  CONSTRAINT projects_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);

CREATE TABLE project_items (
  id               uuid           PRIMARY KEY,
  tenant_id        uuid           NOT NULL REFERENCES tenants (id),
  project_id       uuid           NOT NULL,
  position         integer        NOT NULL CHECK (position >= 1),
  description      text           NOT NULL,
  quantity         numeric(14, 3) NOT NULL CHECK (quantity > 0),
  unit             text           NOT NULL,
  unit_price_cents bigint         NOT NULL CHECK (unit_price_cents >= 0),
  total_cents      bigint         NOT NULL CHECK (total_cents >= 0),
  CONSTRAINT project_items_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT project_items_position_uq UNIQUE (tenant_id, project_id, position),
  CONSTRAINT project_items_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id)
);

-- Cópia do aceite: a aplicação só cria e lê nesta fase.
GRANT SELECT, INSERT ON projects, project_items TO app_runtime;

ALTER TABLE projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE projects FORCE ROW LEVEL SECURITY;
CREATE POLICY projects_tenant ON projects FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE project_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_items FORCE ROW LEVEL SECURITY;
CREATE POLICY project_items_tenant ON project_items FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS project_items;
DROP TABLE IF EXISTS projects;
