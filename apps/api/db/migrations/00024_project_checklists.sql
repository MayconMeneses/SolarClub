-- PROVISÓRIO (docs/adr/0022): checklist aplicado ao projeto e respostas (Release 2, fatia 5b).
-- O checklist do projeto fixa uma versão publicada (ADR 0021). Respostas guardam autor e data; cada mudança gera
-- evento de auditoria. Concluído ou cancelado é definitivo. Item de foto aponta para foto do local verificada da
-- oportunidade de origem. Vistoria com checklist ligado só fica "realizada" com o checklist concluído.

-- +goose Up
CREATE TABLE project_checklists (
  id                        uuid        PRIMARY KEY,
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  project_id                uuid        NOT NULL,
  version_id                uuid        NOT NULL,
  survey_id                 uuid        NULL,
  status                    text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'completed', 'cancelled')),
  closed_at                 timestamptz NULL,
  closed_by_membership_id   uuid        NULL,
  version                   integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id  uuid        NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  updated_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT project_checklists_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT project_checklists_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT project_checklists_version_fk FOREIGN KEY (tenant_id, version_id) REFERENCES checklist_versions (tenant_id, id),
  CONSTRAINT project_checklists_survey_fk FOREIGN KEY (tenant_id, survey_id) REFERENCES site_surveys (tenant_id, id),
  CONSTRAINT project_checklists_closer_fk FOREIGN KEY (tenant_id, closed_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT project_checklists_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT project_checklists_closed_ck CHECK ((status = 'open') = (closed_at IS NULL AND closed_by_membership_id IS NULL))
);
CREATE INDEX project_checklists_project_idx ON project_checklists (tenant_id, project_id);
CREATE INDEX project_checklists_survey_idx ON project_checklists (tenant_id, survey_id) WHERE survey_id IS NOT NULL;
CREATE TRIGGER project_checklists_updated_at BEFORE UPDATE ON project_checklists
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Resposta atual de cada item (uma por item). Exatamente um valor, do tipo do item.
CREATE TABLE checklist_responses (
  id                         uuid        PRIMARY KEY,
  tenant_id                  uuid        NOT NULL REFERENCES tenants (id),
  checklist_id               uuid        NOT NULL,
  item_id                    uuid        NOT NULL,
  checked                    boolean     NULL,
  text_value                 text        NULL CHECK (text_value IS NULL OR length(btrim(text_value)) BETWEEN 1 AND 2000),
  document_id                uuid        NULL,
  answered_by_membership_id  uuid        NOT NULL,
  answered_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT checklist_responses_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT checklist_responses_item_uq UNIQUE (tenant_id, checklist_id, item_id),
  CONSTRAINT checklist_responses_checklist_fk FOREIGN KEY (tenant_id, checklist_id) REFERENCES project_checklists (tenant_id, id),
  CONSTRAINT checklist_responses_item_fk FOREIGN KEY (tenant_id, item_id) REFERENCES checklist_items (tenant_id, id),
  CONSTRAINT checklist_responses_document_fk FOREIGN KEY (tenant_id, document_id) REFERENCES documents (tenant_id, id),
  CONSTRAINT checklist_responses_answerer_fk FOREIGN KEY (tenant_id, answered_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT checklist_responses_one_value_ck CHECK (num_nonnulls(checked, text_value, document_id) = 1)
);

-- Aplicar: só versão publicada de modelo não arquivado; vistoria do mesmo projeto e ainda agendada.
-- Depois: aberto → concluído (todos os obrigatórios respondidos) | cancelado; os dois são definitivos.
-- +goose StatementBegin
CREATE FUNCTION project_checklists_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NOT EXISTS (SELECT 1 FROM checklist_versions v JOIN checklist_templates t ON t.tenant_id = v.tenant_id AND t.id = v.template_id
                   WHERE v.tenant_id = NEW.tenant_id AND v.id = NEW.version_id AND v.status = 'published' AND t.archived_at IS NULL) THEN
      RAISE EXCEPTION 'checklist exige versão publicada de modelo ativo' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.survey_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM site_surveys s WHERE s.tenant_id = NEW.tenant_id
         AND s.id = NEW.survey_id AND s.project_id = NEW.project_id AND s.status = 'scheduled') THEN
      RAISE EXCEPTION 'vistoria de outro projeto ou já encerrada' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.status <> 'open' THEN
      RAISE EXCEPTION 'checklist começa aberto' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.status <> 'open' THEN
    RAISE EXCEPTION 'checklist % é definitivo', OLD.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.project_id <> OLD.project_id OR NEW.version_id <> OLD.version_id OR NEW.survey_id IS DISTINCT FROM OLD.survey_id
     OR NEW.created_by_membership_id <> OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'identidade do checklist não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status = 'completed' AND EXISTS (
       SELECT 1 FROM checklist_items i
       WHERE i.tenant_id = NEW.tenant_id AND i.version_id = NEW.version_id AND i.required
         AND NOT EXISTS (SELECT 1 FROM checklist_responses r WHERE r.tenant_id = i.tenant_id AND r.checklist_id = NEW.id
                         AND r.item_id = i.id AND (i.kind <> 'check' OR r.checked))) THEN
    RAISE EXCEPTION 'item obrigatório sem resposta' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER project_checklists_guard BEFORE INSERT OR UPDATE ON project_checklists
  FOR EACH ROW EXECUTE FUNCTION project_checklists_guard();

-- Resposta só em checklist aberto, para item da versão fixada, com valor do tipo do item. Foto: documento
-- site_photo verificado da oportunidade de origem do projeto.
-- +goose StatementBegin
CREATE FUNCTION checklist_responses_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  r checklist_responses;
  c project_checklists;
  v_kind text;
BEGIN
  r := CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
  IF TG_OP = 'UPDATE' AND (NEW.checklist_id <> OLD.checklist_id OR NEW.item_id <> OLD.item_id OR NEW.tenant_id <> OLD.tenant_id) THEN
    RAISE EXCEPTION 'resposta não muda de item' USING ERRCODE = 'check_violation';
  END IF;
  SELECT * INTO c FROM project_checklists WHERE tenant_id = r.tenant_id AND id = r.checklist_id;
  IF c.status IS DISTINCT FROM 'open' THEN
    RAISE EXCEPTION 'checklist % não aceita resposta', COALESCE(c.status, 'inexistente') USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  SELECT kind INTO v_kind FROM checklist_items WHERE tenant_id = r.tenant_id AND id = r.item_id AND version_id = c.version_id;
  IF v_kind IS NULL THEN
    RAISE EXCEPTION 'item de outra versão' USING ERRCODE = 'check_violation';
  END IF;
  IF (v_kind = 'check' AND r.checked IS NULL) OR (v_kind = 'text' AND r.text_value IS NULL)
     OR (v_kind = 'photo' AND r.document_id IS NULL) THEN
    RAISE EXCEPTION 'resposta não combina com o tipo do item' USING ERRCODE = 'check_violation';
  END IF;
  IF r.document_id IS NOT NULL AND NOT EXISTS (
       SELECT 1 FROM documents d JOIN projects j ON j.tenant_id = d.tenant_id AND j.opportunity_id = d.opportunity_id
       WHERE d.tenant_id = r.tenant_id AND d.id = r.document_id AND j.id = c.project_id
         AND d.kind = 'site_photo' AND d.status = 'verified') THEN
    RAISE EXCEPTION 'evidência precisa ser foto verificada do projeto' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER checklist_responses_guard BEFORE INSERT OR UPDATE OR DELETE ON checklist_responses
  FOR EACH ROW EXECUTE FUNCTION checklist_responses_guard();

-- Vistoria com checklist aberto não fica realizada nem cancelada (a API cancela o checklist antes de cancelar a
-- vistoria). Vistoria sem checklist segue como antes.
-- +goose StatementBegin
CREATE FUNCTION site_surveys_checklist_gate() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.status IN ('done', 'cancelled') AND EXISTS (SELECT 1 FROM project_checklists
       WHERE tenant_id = NEW.tenant_id AND survey_id = NEW.id AND status = 'open') THEN
    RAISE EXCEPTION 'vistoria com checklist aberto' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER site_surveys_checklist_gate BEFORE UPDATE ON site_surveys
  FOR EACH ROW EXECUTE FUNCTION site_surveys_checklist_gate();

GRANT SELECT, INSERT, UPDATE ON project_checklists TO app_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON checklist_responses TO app_runtime;
ALTER TABLE project_checklists ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_checklists FORCE ROW LEVEL SECURITY;
CREATE POLICY project_checklists_tenant ON project_checklists FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE checklist_responses ENABLE ROW LEVEL SECURITY;
ALTER TABLE checklist_responses FORCE ROW LEVEL SECURITY;
CREATE POLICY checklist_responses_tenant ON checklist_responses FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- H36: quem aplica e responde checklist no projeto: empresa (proprietário, administrador, gestor comercial) e, no
-- escopo de projeto, engenharia, coordenador de instalação e técnico interno. Leitura segue project.record.read.
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('project.checklist.write', 'Aplicar e responder checklist do projeto');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'project.checklist.write', 'tenant'),
  ('administrator', 'project.checklist.write', 'tenant'),
  ('commercial_manager', 'project.checklist.write', 'tenant'),
  ('engineering', 'project.checklist.write', 'project'),
  ('installation_coordinator', 'project.checklist.write', 'project'),
  ('internal_technician', 'project.checklist.write', 'project')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code = 'project.checklist.write';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code = 'project.checklist.write';
DROP TRIGGER IF EXISTS site_surveys_checklist_gate ON site_surveys;
DROP FUNCTION IF EXISTS site_surveys_checklist_gate();
DROP TABLE IF EXISTS checklist_responses;
DROP TABLE IF EXISTS project_checklists;
DROP FUNCTION IF EXISTS checklist_responses_guard();
DROP FUNCTION IF EXISTS project_checklists_guard();
