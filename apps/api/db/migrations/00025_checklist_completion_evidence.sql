-- PROVISÓRIO (docs/adr/0022): a conclusão do checklist confere de novo, no banco, que cada foto respondida ainda é
-- foto do local verificada do projeto (a API já confere; esta é a última barreira).

-- +goose Up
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

-- +goose Down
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
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
