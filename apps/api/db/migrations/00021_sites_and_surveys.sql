-- PROVISÓRIO (docs/adr/0019): Site/Unidade Consumidora e vistoria (Release 2, fatia 4a).
-- Especificação Técnica §10: Site/ConsumerUnit é cadastro do cliente ("dados progressivos e minimizados"); o projeto
-- aponta para um site; informação não informada nunca vira zero (invariante 10). O projeto é imutável pela aplicação,
-- então o vínculo projeto → site fica numa tabela própria.

-- +goose Up
CREATE TABLE customer_sites (
  id                       uuid        PRIMARY KEY,
  tenant_id                uuid        NOT NULL REFERENCES tenants (id),
  customer_id              uuid        NOT NULL,
  label                    text        NOT NULL CHECK (length(btrim(label)) BETWEEN 1 AND 120),
  -- Todos os demais campos são opcionais: o cadastro cresce conforme o projeto avança.
  address                  text        NULL CHECK (address IS NULL OR length(btrim(address)) BETWEEN 1 AND 300),
  utility_name             text        NULL CHECK (utility_name IS NULL OR length(btrim(utility_name)) BETWEEN 1 AND 120),
  uc_number                text        NULL CHECK (uc_number IS NULL OR length(btrim(uc_number)) BETWEEN 1 AND 40),
  tariff_class             text        NULL CHECK (tariff_class IN ('residential', 'commercial', 'industrial', 'rural', 'public', 'other')),
  connection_type          text        NULL CHECK (connection_type IN ('single_phase', 'two_phase', 'three_phase')),
  avg_monthly_kwh          integer     NULL CHECK (avg_monthly_kwh IS NULL OR avg_monthly_kwh BETWEEN 1 AND 10000000),
  version                  integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id uuid        NOT NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  updated_at               timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT customer_sites_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT customer_sites_customer_fk FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  CONSTRAINT customer_sites_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);
CREATE INDEX customer_sites_customer_idx ON customer_sites (tenant_id, customer_id);
CREATE TRIGGER customer_sites_updated_at BEFORE UPDATE ON customer_sites FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Um site por projeto nesta fase. O site precisa ser do mesmo cliente do projeto (gatilho abaixo).
CREATE TABLE project_sites (
  tenant_id   uuid        NOT NULL REFERENCES tenants (id),
  project_id  uuid        NOT NULL,
  site_id     uuid        NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, project_id),
  CONSTRAINT project_sites_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT project_sites_site_fk FOREIGN KEY (tenant_id, site_id) REFERENCES customer_sites (tenant_id, id)
);

-- +goose StatementBegin
CREATE FUNCTION project_sites_same_customer() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM projects j JOIN customer_sites s ON s.tenant_id = j.tenant_id AND s.customer_id = j.customer_id
                 WHERE j.tenant_id = NEW.tenant_id AND j.id = NEW.project_id AND s.id = NEW.site_id) THEN
    RAISE EXCEPTION 'site de outro cliente' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER project_sites_same_customer BEFORE INSERT OR UPDATE ON project_sites
  FOR EACH ROW EXECUTE FUNCTION project_sites_same_customer();

-- Vistoria: agendada → realizada | cancelada (as duas finais). Realizada exige data (não futura, conferida na API
-- pelo fuso da empresa), tipo de telhado e resumo do que foi encontrado. Fotos entram na fatia 4b.
CREATE TABLE site_surveys (
  id                        uuid        PRIMARY KEY,
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  project_id                uuid        NOT NULL,
  status                    text        NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'done', 'cancelled')),
  scheduled_for             date        NOT NULL,
  assignee_membership_id    uuid        NOT NULL,
  performed_on              date        NULL,
  roof_type                 text        NULL CHECK (roof_type IN ('ceramic_tile', 'metal_sheet', 'fiber_cement', 'concrete_slab', 'ground', 'other')),
  usable_area_m2            numeric(9,2) NULL CHECK (usable_area_m2 IS NULL OR usable_area_m2 > 0),
  shading_notes             text        NULL CHECK (shading_notes IS NULL OR length(btrim(shading_notes)) BETWEEN 1 AND 1000),
  findings                  text        NULL CHECK (findings IS NULL OR length(btrim(findings)) BETWEEN 1 AND 2000),
  cancel_reason             text        NULL CHECK (cancel_reason IS NULL OR length(btrim(cancel_reason)) BETWEEN 1 AND 300),
  closed_at                 timestamptz NULL,
  version                   integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id  uuid        NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  updated_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT site_surveys_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT site_surveys_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT site_surveys_assignee_fk FOREIGN KEY (tenant_id, assignee_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT site_surveys_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT site_surveys_done_ck CHECK (status <> 'done' OR (performed_on IS NOT NULL AND roof_type IS NOT NULL AND findings IS NOT NULL)),
  CONSTRAINT site_surveys_cancel_ck CHECK (status <> 'cancelled' OR cancel_reason IS NOT NULL),
  CONSTRAINT site_surveys_closed_ck CHECK ((status IN ('done', 'cancelled')) = (closed_at IS NOT NULL))
);
CREATE INDEX site_surveys_project_idx ON site_surveys (tenant_id, project_id);
CREATE TRIGGER site_surveys_updated_at BEFORE UPDATE ON site_surveys FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose StatementBegin
CREATE FUNCTION site_surveys_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.status IN ('done', 'cancelled') THEN
    RAISE EXCEPTION 'vistoria % é definitiva', OLD.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.project_id IS DISTINCT FROM OLD.project_id OR NEW.created_by_membership_id IS DISTINCT FROM OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'vistoria não muda de projeto' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER site_surveys_guard BEFORE UPDATE ON site_surveys FOR EACH ROW EXECUTE FUNCTION site_surveys_guard();

GRANT SELECT, INSERT, UPDATE ON customer_sites TO app_runtime;
GRANT SELECT, INSERT, UPDATE ON project_sites TO app_runtime;
GRANT SELECT, INSERT, UPDATE ON site_surveys TO app_runtime;
ALTER TABLE customer_sites ENABLE ROW LEVEL SECURITY;
ALTER TABLE customer_sites FORCE ROW LEVEL SECURITY;
CREATE POLICY customer_sites_tenant ON customer_sites FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE project_sites ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_sites FORCE ROW LEVEL SECURITY;
CREATE POLICY project_sites_tenant ON project_sites FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE site_surveys ENABLE ROW LEVEL SECURITY;
ALTER TABLE site_surveys FORCE ROW LEVEL SECURITY;
CREATE POLICY site_surveys_tenant ON site_surveys FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- H32: quem registra site e vistoria: empresa (proprietário, administrador, gestor comercial) e engenharia no
-- escopo de projeto. Leitura segue project.record.read. H33: engenharia passa a baixar documentos dos projetos
-- vinculados (só foto do local e conta de luz; o filtro por tipo fica na consulta).
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('project.site.write', 'Registrar site/unidade consumidora e dados técnicos do projeto'),
  ('project.survey.write', 'Agendar e registrar vistoria do projeto');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'project.site.write', 'tenant'), ('owner', 'project.survey.write', 'tenant'),
  ('administrator', 'project.site.write', 'tenant'), ('administrator', 'project.survey.write', 'tenant'),
  ('commercial_manager', 'project.site.write', 'tenant'), ('commercial_manager', 'project.survey.write', 'tenant'),
  ('engineering', 'project.site.write', 'project'), ('engineering', 'project.survey.write', 'project'),
  ('engineering', 'document.file.download', 'project')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code IN ('project.site.write', 'project.survey.write');
DELETE FROM permission_grants g USING roles r
  WHERE g.role_id = r.id AND r.key = 'engineering' AND r.tenant_id IS NULL AND g.permission_code = 'document.file.download';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code IN ('project.site.write', 'project.survey.write');
DROP TABLE IF EXISTS site_surveys;
DROP TABLE IF EXISTS project_sites;
DROP TABLE IF EXISTS customer_sites;
DROP FUNCTION IF EXISTS site_surveys_guard();
DROP FUNCTION IF EXISTS project_sites_same_customer();
