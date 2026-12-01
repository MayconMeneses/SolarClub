-- PROVISÓRIO (docs/adr/0023): instalação, equipe e agenda (Release 3, fatia 6a).
-- Especificação §10.4 (installations / assignments / visits) e §11.3: PLANNED → TEAM_CONFIRMED → MATERIAL_CHECKED →
-- IN_FIELD ↔ BLOCKED → COMPLETED. Invariante 6: a conclusão exige checklist ligado concluído (e nenhum aberto), salvo
-- exceção autorizada com motivo e auditoria. COMMISSIONED e HANDED_OVER são fatos separados (fatia de comissionamento).

-- +goose Up
CREATE TABLE installations (
  id                           uuid        PRIMARY KEY,
  tenant_id                    uuid        NOT NULL REFERENCES tenants (id),
  project_id                   uuid        NOT NULL,
  status                       text        NOT NULL DEFAULT 'planned'
                                           CHECK (status IN ('planned', 'team_confirmed', 'material_checked', 'in_field', 'blocked', 'completed', 'cancelled')),
  blocked_reason               text        NULL CHECK (blocked_reason IS NULL OR length(btrim(blocked_reason)) BETWEEN 1 AND 500),
  materials_checked_at         timestamptz NULL,
  materials_checked_by         uuid        NULL,
  completed_at                 timestamptz NULL,
  completed_by                 uuid        NULL,
  exception_reason             text        NULL CHECK (exception_reason IS NULL OR length(btrim(exception_reason)) BETWEEN 10 AND 1000),
  cancel_reason                text        NULL CHECK (cancel_reason IS NULL OR length(btrim(cancel_reason)) BETWEEN 1 AND 500),
  version                      integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id     uuid        NOT NULL,
  created_at                   timestamptz NOT NULL DEFAULT now(),
  updated_at                   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT installations_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT installations_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT installations_checker_fk FOREIGN KEY (tenant_id, materials_checked_by) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT installations_completer_fk FOREIGN KEY (tenant_id, completed_by) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT installations_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT installations_blocked_ck CHECK ((status = 'blocked') = (blocked_reason IS NOT NULL)),
  CONSTRAINT installations_materials_ck CHECK (status NOT IN ('material_checked', 'in_field', 'blocked', 'completed')
    OR (materials_checked_at IS NOT NULL AND materials_checked_by IS NOT NULL)),
  CONSTRAINT installations_completed_ck CHECK ((status = 'completed') = (completed_at IS NOT NULL AND completed_by IS NOT NULL)),
  CONSTRAINT installations_exception_ck CHECK (exception_reason IS NULL OR status = 'completed'),
  CONSTRAINT installations_cancel_ck CHECK ((status = 'cancelled') = (cancel_reason IS NOT NULL))
);
-- Uma instalação ativa por projeto (concluída ou cancelada não conta).
CREATE UNIQUE INDEX installations_one_active ON installations (tenant_id, project_id) WHERE status NOT IN ('completed', 'cancelled');
CREATE TRIGGER installations_updated_at BEFORE UPDATE ON installations FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Equipe interna: só membro vinculado ao projeto.
CREATE TABLE installation_assignments (
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  installation_id           uuid        NOT NULL,
  membership_id             uuid        NOT NULL,
  created_by_membership_id  uuid        NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, installation_id, membership_id),
  CONSTRAINT installation_assignments_installation_fk FOREIGN KEY (tenant_id, installation_id) REFERENCES installations (tenant_id, id),
  CONSTRAINT installation_assignments_member_fk FOREIGN KEY (tenant_id, membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT installation_assignments_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id)
);

-- Agenda: dias de campo por período.
CREATE TABLE installation_visits (
  id                        uuid        PRIMARY KEY,
  tenant_id                 uuid        NOT NULL REFERENCES tenants (id),
  installation_id           uuid        NOT NULL,
  visit_date                date        NOT NULL,
  period                    text        NOT NULL CHECK (period IN ('morning', 'afternoon', 'full_day')),
  notes                     text        NULL CHECK (notes IS NULL OR length(btrim(notes)) BETWEEN 1 AND 500),
  created_by_membership_id  uuid        NOT NULL,
  created_at                timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT installation_visits_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT installation_visits_slot_uq UNIQUE (tenant_id, installation_id, visit_date, period),
  CONSTRAINT installation_visits_installation_fk FOREIGN KEY (tenant_id, installation_id) REFERENCES installations (tenant_id, id),
  CONSTRAINT installation_visits_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id) REFERENCES tenant_memberships (tenant_id, id)
);
CREATE INDEX installation_visits_date_idx ON installation_visits (tenant_id, visit_date);

-- Checklist pode ser ligado a uma instalação (do mesmo projeto e ainda não encerrada).
ALTER TABLE project_checklists ADD COLUMN installation_id uuid NULL;
ALTER TABLE project_checklists ADD CONSTRAINT project_checklists_installation_fk
  FOREIGN KEY (tenant_id, installation_id) REFERENCES installations (tenant_id, id);
CREATE INDEX project_checklists_installation_idx ON project_checklists (tenant_id, installation_id) WHERE installation_id IS NOT NULL;

-- Transições da instalação (§11.3) e o portão da conclusão (invariante 6).
-- +goose StatementBegin
CREATE FUNCTION installations_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NEW.status <> 'planned' THEN
      RAISE EXCEPTION 'instalação começa planejada' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.status IN ('completed', 'cancelled') THEN
    RAISE EXCEPTION 'instalação % é definitiva', OLD.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.project_id <> OLD.project_id OR NEW.created_by_membership_id <> OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'identidade da instalação não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status <> OLD.status AND NOT (
       NEW.status = 'cancelled'
    OR (OLD.status = 'planned' AND NEW.status = 'team_confirmed')
    OR (OLD.status = 'team_confirmed' AND NEW.status = 'material_checked')
    OR (OLD.status = 'material_checked' AND NEW.status = 'in_field')
    OR (OLD.status = 'in_field' AND NEW.status IN ('blocked', 'completed'))
    OR (OLD.status = 'blocked' AND NEW.status IN ('in_field', 'completed'))) THEN
    RAISE EXCEPTION 'transição % → % não permitida', OLD.status, NEW.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status = 'team_confirmed' AND OLD.status = 'planned' AND NOT EXISTS (
       SELECT 1 FROM installation_assignments WHERE tenant_id = NEW.tenant_id AND installation_id = NEW.id) THEN
    RAISE EXCEPTION 'equipe vazia' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status IN ('completed', 'cancelled') AND EXISTS (SELECT 1 FROM project_checklists
       WHERE tenant_id = NEW.tenant_id AND installation_id = NEW.id AND status = 'open') THEN
    RAISE EXCEPTION 'instalação com checklist aberto' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status = 'completed' AND NEW.exception_reason IS NULL AND NOT EXISTS (SELECT 1 FROM project_checklists
       WHERE tenant_id = NEW.tenant_id AND installation_id = NEW.id AND status = 'completed') THEN
    RAISE EXCEPTION 'conclusão sem checklist concluído exige exceção autorizada' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER installations_guard BEFORE INSERT OR UPDATE ON installations
  FOR EACH ROW EXECUTE FUNCTION installations_guard();

-- Equipe e agenda só mudam com a instalação em andamento; equipe só de membros vinculados ao projeto; depois de
-- confirmada, a equipe não fica vazia.
-- +goose StatementBegin
CREATE FUNCTION installation_children_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  v_tenant uuid := CASE WHEN TG_OP = 'DELETE' THEN OLD.tenant_id ELSE NEW.tenant_id END;
  v_inst uuid := CASE WHEN TG_OP = 'DELETE' THEN OLD.installation_id ELSE NEW.installation_id END;
  i installations;
BEGIN
  IF TG_OP = 'UPDATE' THEN
    RAISE EXCEPTION 'registro de equipe/agenda não é alterado; remova e inclua de novo' USING ERRCODE = 'check_violation';
  END IF;
  SELECT * INTO i FROM installations WHERE tenant_id = v_tenant AND id = v_inst;
  IF i.status IS NULL OR i.status IN ('completed', 'cancelled') THEN
    RAISE EXCEPTION 'instalação encerrada' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_TABLE_NAME = 'installation_assignments' THEN
    IF TG_OP = 'INSERT' AND NOT EXISTS (SELECT 1 FROM project_members pm WHERE pm.tenant_id = NEW.tenant_id
         AND pm.project_id = i.project_id AND pm.membership_id = NEW.membership_id) THEN
      RAISE EXCEPTION 'equipe só com pessoa vinculada ao projeto' USING ERRCODE = 'check_violation';
    END IF;
    IF TG_OP = 'DELETE' AND i.status <> 'planned' AND NOT EXISTS (SELECT 1 FROM installation_assignments a
         WHERE a.tenant_id = OLD.tenant_id AND a.installation_id = OLD.installation_id AND a.membership_id <> OLD.membership_id) THEN
      RAISE EXCEPTION 'equipe confirmada não fica vazia' USING ERRCODE = 'check_violation';
    END IF;
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER installation_assignments_guard BEFORE INSERT OR UPDATE OR DELETE ON installation_assignments
  FOR EACH ROW EXECUTE FUNCTION installation_children_guard();
CREATE TRIGGER installation_visits_guard BEFORE INSERT OR UPDATE OR DELETE ON installation_visits
  FOR EACH ROW EXECUTE FUNCTION installation_children_guard();

-- Guarda do checklist: corpo da 00025 mais a ligação com a instalação (mesmo projeto, instalação em andamento).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION project_checklists_guard() RETURNS trigger LANGUAGE plpgsql AS $$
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
    IF NEW.installation_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM installations i WHERE i.tenant_id = NEW.tenant_id
         AND i.id = NEW.installation_id AND i.project_id = NEW.project_id AND i.status NOT IN ('completed', 'cancelled')) THEN
      RAISE EXCEPTION 'instalação de outro projeto ou já encerrada' USING ERRCODE = 'check_violation';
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
     OR NEW.installation_id IS DISTINCT FROM OLD.installation_id OR NEW.created_by_membership_id <> OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'identidade do checklist não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status = 'completed' AND EXISTS (
       SELECT 1 FROM checklist_items i
       WHERE i.tenant_id = NEW.tenant_id AND i.version_id = NEW.version_id AND i.required
         AND NOT EXISTS (SELECT 1 FROM checklist_responses r WHERE r.tenant_id = i.tenant_id AND r.checklist_id = NEW.id
                         AND r.item_id = i.id AND (i.kind <> 'check' OR r.checked))) THEN
    RAISE EXCEPTION 'item obrigatório sem resposta' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status = 'completed' AND EXISTS (
       SELECT 1 FROM checklist_responses r
       WHERE r.tenant_id = NEW.tenant_id AND r.checklist_id = NEW.id AND r.document_id IS NOT NULL
         AND NOT EXISTS (SELECT 1 FROM documents d JOIN projects j ON j.tenant_id = d.tenant_id AND j.opportunity_id = d.opportunity_id
                         WHERE d.tenant_id = r.tenant_id AND d.id = r.document_id AND j.id = NEW.project_id
                           AND d.kind = 'site_photo' AND d.status = 'verified')) THEN
    RAISE EXCEPTION 'evidência deixou de valer' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

GRANT SELECT, INSERT, UPDATE ON installations TO app_runtime;
GRANT SELECT, INSERT, DELETE ON installation_assignments, installation_visits TO app_runtime;
ALTER TABLE installations ENABLE ROW LEVEL SECURITY;
ALTER TABLE installations FORCE ROW LEVEL SECURITY;
CREATE POLICY installations_tenant ON installations FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE installation_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE installation_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY installation_assignments_tenant ON installation_assignments FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE installation_visits ENABLE ROW LEVEL SECURITY;
ALTER TABLE installation_visits FORCE ROW LEVEL SECURITY;
CREATE POLICY installation_visits_tenant ON installation_visits FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- H38: quem conduz a instalação: proprietário e administrador (empresa) e coordenador de instalação (projetos
-- vinculados). H39: exceção na conclusão só com escopo de empresa (proprietário e administrador).
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('project.installation.write', 'Planejar a instalação, equipe, agenda e estados'),
  ('project.installation.exception', 'Concluir instalação sem checklist concluído, com motivo (exceção auditada)');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'project.installation.write', 'tenant'),
  ('administrator', 'project.installation.write', 'tenant'),
  ('installation_coordinator', 'project.installation.write', 'project'),
  ('owner', 'project.installation.exception', 'tenant'),
  ('administrator', 'project.installation.exception', 'tenant')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code IN ('project.installation.write', 'project.installation.exception');
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code IN ('project.installation.write', 'project.installation.exception');
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION project_checklists_guard() RETURNS trigger LANGUAGE plpgsql AS $$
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
  IF NEW.status = 'completed' AND EXISTS (
       SELECT 1 FROM checklist_responses r
       WHERE r.tenant_id = NEW.tenant_id AND r.checklist_id = NEW.id AND r.document_id IS NOT NULL
         AND NOT EXISTS (SELECT 1 FROM documents d JOIN projects j ON j.tenant_id = d.tenant_id AND j.opportunity_id = d.opportunity_id
                         WHERE d.tenant_id = r.tenant_id AND d.id = r.document_id AND j.id = NEW.project_id
                           AND d.kind = 'site_photo' AND d.status = 'verified')) THEN
    RAISE EXCEPTION 'evidência deixou de valer' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
DROP INDEX IF EXISTS project_checklists_installation_idx;
ALTER TABLE project_checklists DROP CONSTRAINT IF EXISTS project_checklists_installation_fk;
ALTER TABLE project_checklists DROP COLUMN IF EXISTS installation_id;
DROP TABLE IF EXISTS installation_visits;
DROP TABLE IF EXISTS installation_assignments;
DROP TABLE IF EXISTS installations;
DROP FUNCTION IF EXISTS installation_children_guard();
DROP FUNCTION IF EXISTS installations_guard();
