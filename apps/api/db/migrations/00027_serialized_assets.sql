-- PROVISÓRIO (docs/adr/0024): equipamentos com número de série (Release 3, fatia 6b).
-- Especificação §10.3 (SerializedAsset) e invariante 4: um equipamento pode ser substituído sem apagar o serial
-- anterior; a troca gera evento de ativo. O serial registrado não muda: erro de digitação é anulado com motivo.

-- +goose Up
CREATE TABLE serialized_assets (
  id                        uuid        PRIMARY KEY,
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  project_id                uuid        NOT NULL,
  installation_id           uuid        NULL,
  kind                      text        NOT NULL CHECK (kind IN ('module', 'inverter', 'microinverter', 'battery', 'meter', 'other')),
  manufacturer              text        NOT NULL CHECK (length(btrim(manufacturer)) BETWEEN 1 AND 120),
  model                     text        NOT NULL CHECK (length(btrim(model)) BETWEEN 1 AND 120),
  serial                    text        NOT NULL CHECK (length(btrim(serial)) BETWEEN 1 AND 80),
  status                    text        NOT NULL DEFAULT 'installed' CHECK (status IN ('installed', 'replaced', 'voided')),
  replaces_asset_id         uuid        NULL,
  closed_reason             text        NULL CHECK (closed_reason IS NULL OR length(btrim(closed_reason)) BETWEEN 1 AND 500),
  closed_at                 timestamptz NULL,
  version                   integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id  uuid        NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  updated_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT serialized_assets_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT serialized_assets_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT serialized_assets_installation_fk FOREIGN KEY (tenant_id, installation_id) REFERENCES installations (tenant_id, id),
  CONSTRAINT serialized_assets_replaces_fk FOREIGN KEY (tenant_id, replaces_asset_id) REFERENCES serialized_assets (tenant_id, id),
  CONSTRAINT serialized_assets_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT serialized_assets_closed_ck CHECK ((status = 'installed') = (closed_at IS NULL AND closed_reason IS NULL))
);
-- O mesmo serial (do mesmo fabricante e tipo) não fica instalado em dois lugares da empresa ao mesmo tempo.
CREATE UNIQUE INDEX serialized_assets_serial_installed ON serialized_assets (tenant_id, kind, lower(btrim(manufacturer)), lower(btrim(serial)))
  WHERE status = 'installed';
-- Cada equipamento é substituído no máximo uma vez.
CREATE UNIQUE INDEX serialized_assets_replaces_uq ON serialized_assets (tenant_id, replaces_asset_id) WHERE replaces_asset_id IS NOT NULL;
CREATE INDEX serialized_assets_project_idx ON serialized_assets (tenant_id, project_id);
CREATE TRIGGER serialized_assets_updated_at BEFORE UPDATE ON serialized_assets FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Histórico do ativo: só inclusão (sem UPDATE/DELETE para a aplicação).
CREATE TABLE asset_events (
  id                   uuid        PRIMARY KEY,
  tenant_id            uuid        NOT NULL REFERENCES tenants (id),
  asset_id             uuid        NOT NULL,
  kind                 text        NOT NULL CHECK (kind IN ('registered', 'replaced', 'replacement', 'voided')),
  related_asset_id     uuid        NULL,
  reason               text        NULL CHECK (reason IS NULL OR length(btrim(reason)) BETWEEN 1 AND 500),
  actor_membership_id  uuid        NOT NULL,
  occurred_at          timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT asset_events_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT asset_events_asset_fk FOREIGN KEY (tenant_id, asset_id) REFERENCES serialized_assets (tenant_id, id),
  CONSTRAINT asset_events_related_fk FOREIGN KEY (tenant_id, related_asset_id) REFERENCES serialized_assets (tenant_id, id),
  CONSTRAINT asset_events_actor_fk FOREIGN KEY (tenant_id, actor_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT asset_events_reason_ck CHECK (kind = 'registered' OR reason IS NOT NULL)
);
CREATE INDEX asset_events_asset_idx ON asset_events (tenant_id, asset_id, occurred_at);

-- Serial, fabricante, modelo, tipo e projeto não mudam. Só instalado → substituído | anulado, e é definitivo.
-- Na inclusão: instalação do mesmo projeto e não cancelada; substituto do mesmo projeto e tipo, de um ativo instalado.
-- +goose StatementBegin
CREATE FUNCTION serialized_assets_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NEW.status <> 'installed' THEN
      RAISE EXCEPTION 'equipamento começa instalado' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.installation_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM installations i WHERE i.tenant_id = NEW.tenant_id
         AND i.id = NEW.installation_id AND i.project_id = NEW.project_id AND i.status <> 'cancelled') THEN
      RAISE EXCEPTION 'instalação de outro projeto ou cancelada' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.replaces_asset_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM serialized_assets a WHERE a.tenant_id = NEW.tenant_id
         AND a.id = NEW.replaces_asset_id AND a.project_id = NEW.project_id AND a.kind = NEW.kind) THEN
      RAISE EXCEPTION 'substituto de outro projeto ou tipo' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.status <> 'installed' THEN
    RAISE EXCEPTION 'equipamento % é definitivo', OLD.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.serial <> OLD.serial OR NEW.manufacturer <> OLD.manufacturer OR NEW.model <> OLD.model OR NEW.kind <> OLD.kind
     OR NEW.project_id <> OLD.project_id OR NEW.installation_id IS DISTINCT FROM OLD.installation_id
     OR NEW.replaces_asset_id IS DISTINCT FROM OLD.replaces_asset_id OR NEW.created_by_membership_id <> OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'dados do equipamento não mudam; anule ou substitua' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER serialized_assets_guard BEFORE INSERT OR UPDATE ON serialized_assets
  FOR EACH ROW EXECUTE FUNCTION serialized_assets_guard();

GRANT SELECT, INSERT, UPDATE ON serialized_assets TO app_runtime;
GRANT SELECT, INSERT ON asset_events TO app_runtime;
ALTER TABLE serialized_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE serialized_assets FORCE ROW LEVEL SECURITY;
CREATE POLICY serialized_assets_tenant ON serialized_assets FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE asset_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_events FORCE ROW LEVEL SECURITY;
CREATE POLICY asset_events_tenant ON asset_events FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- H41: quem registra, substitui e anula: proprietário e administrador (empresa) e, nos projetos vinculados,
-- coordenador de instalação, técnico interno e pós-venda. Leitura segue project.record.read.
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('project.asset.write', 'Registrar, substituir e anular equipamentos com número de série');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'project.asset.write', 'tenant'),
  ('administrator', 'project.asset.write', 'tenant'),
  ('installation_coordinator', 'project.asset.write', 'project'),
  ('internal_technician', 'project.asset.write', 'project'),
  ('after_sales', 'project.asset.write', 'project')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code = 'project.asset.write';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code = 'project.asset.write';
DROP TABLE IF EXISTS asset_events;
DROP TABLE IF EXISTS serialized_assets;
DROP FUNCTION IF EXISTS serialized_assets_guard();
