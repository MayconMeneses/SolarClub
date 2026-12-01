-- PROVISÓRIO (docs/adr/0021): modelos de checklist versionados (Release 2, fatia 5a).
-- Especificação Técnica §10.4 (checklist_templates / checklist_versions / checklist_items) e §12: o software não
-- fornece conteúdo de segurança (NR-10, NR-35); o modelo é escrito e aprovado pela empresa, que declara a origem
-- dos requisitos ao publicar. Versão publicada é imutável (no banco, não só na API); mudança gera nova versão.

-- +goose Up
CREATE TABLE checklist_templates (
  id                       uuid        PRIMARY KEY,
  tenant_id                uuid        NOT NULL REFERENCES tenants (id),
  name                     text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
  archived_at              timestamptz NULL,
  version                  integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id uuid        NOT NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  updated_at               timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT checklist_templates_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT checklist_templates_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);
CREATE UNIQUE INDEX checklist_templates_name_uq ON checklist_templates (tenant_id, lower(btrim(name)));
CREATE TRIGGER checklist_templates_updated_at BEFORE UPDATE ON checklist_templates
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Versão: rascunho → publicada (final). No máximo um rascunho por modelo. Publicar exige a origem dos requisitos.
CREATE TABLE checklist_versions (
  id                         uuid        PRIMARY KEY,
  tenant_id                  uuid        NOT NULL REFERENCES tenants (id),
  template_id                uuid        NOT NULL,
  number                     integer     NOT NULL CHECK (number >= 1),
  status                     text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
  requirements_source        text        NULL CHECK (requirements_source IS NULL OR length(btrim(requirements_source)) BETWEEN 1 AND 1000),
  revision                   integer     NOT NULL DEFAULT 1 CHECK (revision >= 1),
  published_at               timestamptz NULL,
  published_by_membership_id uuid        NULL,
  created_by_membership_id   uuid        NOT NULL,
  created_at                 timestamptz NOT NULL DEFAULT now(),
  updated_at                 timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT checklist_versions_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT checklist_versions_number_uq UNIQUE (tenant_id, template_id, number),
  CONSTRAINT checklist_versions_template_fk FOREIGN KEY (tenant_id, template_id) REFERENCES checklist_templates (tenant_id, id),
  CONSTRAINT checklist_versions_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT checklist_versions_publisher_fk FOREIGN KEY (tenant_id, published_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT checklist_versions_published_ck CHECK (status <> 'published'
    OR (requirements_source IS NOT NULL AND published_at IS NOT NULL AND published_by_membership_id IS NOT NULL))
);
CREATE UNIQUE INDEX checklist_versions_one_draft ON checklist_versions (tenant_id, template_id) WHERE status = 'draft';
CREATE TRIGGER checklist_versions_updated_at BEFORE UPDATE ON checklist_versions
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE checklist_items (
  id          uuid    PRIMARY KEY,
  tenant_id   uuid    NOT NULL REFERENCES tenants (id),
  version_id  uuid    NOT NULL,
  position    integer NOT NULL CHECK (position BETWEEN 1 AND 100),
  label       text    NOT NULL CHECK (length(btrim(label)) BETWEEN 1 AND 200),
  kind        text    NOT NULL CHECK (kind IN ('check', 'text', 'photo')),
  required    boolean NOT NULL,
  help_text   text    NULL CHECK (help_text IS NULL OR length(btrim(help_text)) BETWEEN 1 AND 500),
  CONSTRAINT checklist_items_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT checklist_items_position_uq UNIQUE (tenant_id, version_id, position),
  CONSTRAINT checklist_items_version_fk FOREIGN KEY (tenant_id, version_id) REFERENCES checklist_versions (tenant_id, id)
);

-- Versão publicada não muda nem é apagada; rascunho só vira publicado com pelo menos um item.
-- +goose StatementBegin
CREATE FUNCTION checklist_versions_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'versão de checklist não pode ser apagada' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.template_id <> OLD.template_id OR NEW.number <> OLD.number OR NEW.tenant_id <> OLD.tenant_id
     OR NEW.created_by_membership_id <> OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'identidade da versão não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF OLD.status = 'published' THEN
    RAISE EXCEPTION 'versão publicada é imutável' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status = 'published' AND NOT EXISTS (
       SELECT 1 FROM checklist_items WHERE tenant_id = NEW.tenant_id AND version_id = NEW.id) THEN
    RAISE EXCEPTION 'versão sem itens não pode ser publicada' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER checklist_versions_guard BEFORE UPDATE OR DELETE ON checklist_versions
  FOR EACH ROW EXECUTE FUNCTION checklist_versions_guard();

-- Itens só mudam enquanto a versão é rascunho.
-- +goose StatementBegin
CREATE FUNCTION checklist_items_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  v_status text;
  v_id uuid := CASE WHEN TG_OP = 'DELETE' THEN OLD.version_id ELSE NEW.version_id END;
  v_tenant uuid := CASE WHEN TG_OP = 'DELETE' THEN OLD.tenant_id ELSE NEW.tenant_id END;
BEGIN
  IF TG_OP = 'UPDATE' AND (NEW.version_id <> OLD.version_id OR NEW.tenant_id <> OLD.tenant_id) THEN
    RAISE EXCEPTION 'item não muda de versão' USING ERRCODE = 'check_violation';
  END IF;
  SELECT status INTO v_status FROM checklist_versions WHERE tenant_id = v_tenant AND id = v_id;
  IF v_status IS DISTINCT FROM 'draft' THEN
    RAISE EXCEPTION 'itens de versão % são imutáveis', COALESCE(v_status, 'inexistente') USING ERRCODE = 'check_violation';
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER checklist_items_guard BEFORE INSERT OR UPDATE OR DELETE ON checklist_items
  FOR EACH ROW EXECUTE FUNCTION checklist_items_guard();

GRANT SELECT, INSERT, UPDATE ON checklist_templates, checklist_versions TO app_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON checklist_items TO app_runtime;
ALTER TABLE checklist_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE checklist_templates FORCE ROW LEVEL SECURITY;
CREATE POLICY checklist_templates_tenant ON checklist_templates FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE checklist_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE checklist_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY checklist_versions_tenant ON checklist_versions FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE checklist_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE checklist_items FORCE ROW LEVEL SECURITY;
CREATE POLICY checklist_items_tenant ON checklist_items FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- H35: quem escreve modelos de checklist é a administração da empresa (proprietário e administrador, escopo de
-- empresa). Gestor comercial fica de fora: o conteúdo pode ser técnico ou de segurança e precisa de responsável
-- competente (§12). Coordenador de instalação e técnico interno usarão checklists na fatia 5b, sem editar modelos.
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('checklist.template.manage', 'Escrever, versionar e publicar modelos de checklist da empresa');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'checklist.template.manage', 'tenant'),
  ('administrator', 'checklist.template.manage', 'tenant')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code = 'checklist.template.manage';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code = 'checklist.template.manage';
DROP TABLE IF EXISTS checklist_items;
DROP TABLE IF EXISTS checklist_versions;
DROP TABLE IF EXISTS checklist_templates;
DROP FUNCTION IF EXISTS checklist_items_guard();
DROP FUNCTION IF EXISTS checklist_versions_guard();
