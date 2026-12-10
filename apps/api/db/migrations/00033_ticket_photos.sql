-- PROVISÓRIO (docs/adr/0033): foto enviada pelo cliente no chamado do portal. É um documento (mesma quarentena e
-- verificação da 00015), com tipo próprio e preso ao chamado; não aparece nos documentos comerciais.

-- +goose Up
ALTER TABLE documents ADD COLUMN ticket_id uuid NULL;
ALTER TABLE documents ADD CONSTRAINT documents_ticket_fk FOREIGN KEY (tenant_id, ticket_id)
  REFERENCES service_tickets (tenant_id, id);
ALTER TABLE documents DROP CONSTRAINT documents_kind_check;
ALTER TABLE documents ADD CONSTRAINT documents_kind_check
  CHECK (kind IN ('energy_bill', 'site_photo', 'contract', 'other', 'ticket_photo'));
ALTER TABLE documents ADD CONSTRAINT documents_ticket_ck CHECK ((kind = 'ticket_photo') = (ticket_id IS NOT NULL));
ALTER TABLE documents ADD CONSTRAINT documents_ticket_image_ck
  CHECK (ticket_id IS NULL OR content_type IN ('image/jpeg', 'image/png'));
CREATE INDEX documents_ticket_idx ON documents (tenant_id, ticket_id, created_at) WHERE ticket_id IS NOT NULL;

-- Foto só nasce da conta de portal, em chamado do portal ainda ativo e do próprio cliente; e essa conta não cria
-- nenhum outro documento.
-- +goose StatementBegin
CREATE FUNCTION documents_ticket_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  account_customer uuid;
BEGIN
  SELECT a.customer_id INTO account_customer FROM customer_portal_accounts a
  WHERE a.tenant_id = NEW.tenant_id AND a.membership_id = NEW.uploaded_by_membership_id;
  IF (NEW.ticket_id IS NOT NULL) <> (account_customer IS NOT NULL) THEN
    RAISE EXCEPTION 'foto de chamado só da conta de portal' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.ticket_id IS NOT NULL AND NOT EXISTS (
       SELECT 1 FROM service_tickets t JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
       WHERE t.tenant_id = NEW.tenant_id AND t.id = NEW.ticket_id AND t.opened_via = 'portal'
         AND t.status NOT IN ('resolved', 'closed')
         AND p.customer_id = account_customer AND p.opportunity_id = NEW.opportunity_id) THEN
    RAISE EXCEPTION 'chamado da foto não confere' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER documents_ticket_guard BEFORE INSERT ON documents
  FOR EACH ROW EXECUTE FUNCTION documents_ticket_guard();

-- O chamado da foto também não muda depois de criado.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION documents_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.status IN ('verified', 'rejected', 'expired') THEN
    RAISE EXCEPTION 'documento % é final', OLD.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.opportunity_id <> OLD.opportunity_id
     OR NEW.storage_key <> OLD.storage_key OR NEW.content_type <> OLD.content_type OR NEW.kind <> OLD.kind
     OR NEW.declared_size <> OLD.declared_size OR NEW.original_name <> OLD.original_name
     OR NEW.ticket_id IS DISTINCT FROM OLD.ticket_id THEN
    RAISE EXCEPTION 'identidade do documento não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF NOT ((OLD.status = 'pending' AND NEW.status IN ('uploaded', 'expired'))
       OR (OLD.status = 'uploaded' AND NEW.status IN ('quarantined', 'rejected'))
       OR (OLD.status = 'quarantined' AND NEW.status IN ('verified', 'rejected'))) THEN
    RAISE EXCEPTION 'transição % → % não permitida', OLD.status, NEW.status USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

-- A limpeza continua igual, mas não registra foto de chamado no histórico comercial.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION documents_expire_stale(p_pending_cutoff timestamptz, p_uploaded_cutoff timestamptz)
RETURNS TABLE (storage_key text)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
DECLARE
  v_tenant uuid;
BEGIN
  -- O chamador não amplia o efeito: intenção só vence depois de 1 hora; envio parado, depois de 1 dia.
  IF p_pending_cutoff IS NULL OR p_pending_cutoff > now() - interval '1 hour'
     OR p_uploaded_cutoff IS NULL OR p_uploaded_cutoff > now() - interval '1 day' THEN
    RAISE EXCEPTION 'cortes de limpeza de documentos curtos demais' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  FOR v_tenant IN SELECT t.id FROM public.tenants t LOOP
    PERFORM set_config('app.tenant_id', v_tenant::text, true);
    UPDATE public.documents d SET status = 'expired'
    WHERE d.tenant_id = v_tenant AND d.status = 'pending' AND d.upload_expires_at < p_pending_cutoff;
    RETURN QUERY
      WITH rejected AS (
        UPDATE public.documents d SET status = 'rejected', reject_reason = 'not_completed'
        WHERE d.tenant_id = v_tenant AND d.status = 'uploaded' AND d.uploaded_at < p_uploaded_cutoff
        RETURNING d.id, d.tenant_id, d.opportunity_id, d.original_name, d.storage_key, d.ticket_id
      ), logged AS (
        INSERT INTO public.opportunity_events (id, tenant_id, opportunity_id, kind, to_value, ref_id, ref_label)
        SELECT gen_random_uuid(), r.tenant_id, r.opportunity_id, 'document_rejected', 'not_completed', r.id, r.original_name
        FROM rejected r WHERE r.ticket_id IS NULL -- foto de chamado fica fora do histórico comercial
      )
      SELECT r.storage_key FROM rejected r;
  END LOOP;
  PERFORM set_config('app.tenant_id', '', true);
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION documents_expire_stale(p_pending_cutoff timestamptz, p_uploaded_cutoff timestamptz)
RETURNS TABLE (storage_key text)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
DECLARE
  v_tenant uuid;
BEGIN
  -- O chamador não amplia o efeito: intenção só vence depois de 1 hora; envio parado, depois de 1 dia.
  IF p_pending_cutoff IS NULL OR p_pending_cutoff > now() - interval '1 hour'
     OR p_uploaded_cutoff IS NULL OR p_uploaded_cutoff > now() - interval '1 day' THEN
    RAISE EXCEPTION 'cortes de limpeza de documentos curtos demais' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  FOR v_tenant IN SELECT t.id FROM public.tenants t LOOP
    PERFORM set_config('app.tenant_id', v_tenant::text, true);
    UPDATE public.documents d SET status = 'expired'
    WHERE d.tenant_id = v_tenant AND d.status = 'pending' AND d.upload_expires_at < p_pending_cutoff;
    RETURN QUERY
      WITH rejected AS (
        UPDATE public.documents d SET status = 'rejected', reject_reason = 'not_completed'
        WHERE d.tenant_id = v_tenant AND d.status = 'uploaded' AND d.uploaded_at < p_uploaded_cutoff
        RETURNING d.id, d.tenant_id, d.opportunity_id, d.original_name, d.storage_key
      ), logged AS (
        INSERT INTO public.opportunity_events (id, tenant_id, opportunity_id, kind, to_value, ref_id, ref_label)
        SELECT gen_random_uuid(), r.tenant_id, r.opportunity_id, 'document_rejected', 'not_completed', r.id, r.original_name
        FROM rejected r
      )
      SELECT r.storage_key FROM rejected r;
  END LOOP;
  PERFORM set_config('app.tenant_id', '', true);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION documents_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.status IN ('verified', 'rejected', 'expired') THEN
    RAISE EXCEPTION 'documento % é final', OLD.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.opportunity_id <> OLD.opportunity_id
     OR NEW.storage_key <> OLD.storage_key OR NEW.content_type <> OLD.content_type OR NEW.kind <> OLD.kind
     OR NEW.declared_size <> OLD.declared_size OR NEW.original_name <> OLD.original_name THEN
    RAISE EXCEPTION 'identidade do documento não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF NOT ((OLD.status = 'pending' AND NEW.status IN ('uploaded', 'expired'))
       OR (OLD.status = 'uploaded' AND NEW.status IN ('quarantined', 'rejected'))
       OR (OLD.status = 'quarantined' AND NEW.status IN ('verified', 'rejected'))) THEN
    RAISE EXCEPTION 'transição % → % não permitida', OLD.status, NEW.status USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
DROP TRIGGER documents_ticket_guard ON documents;
DROP FUNCTION documents_ticket_guard();
-- A foto continua existindo, como documento "outro" da oportunidade.
ALTER TABLE documents DROP CONSTRAINT documents_ticket_ck;
ALTER TABLE documents NO FORCE ROW LEVEL SECURITY;
ALTER TABLE documents DISABLE TRIGGER documents_guard;
UPDATE documents SET kind = 'other' WHERE kind = 'ticket_photo';
ALTER TABLE documents ENABLE TRIGGER documents_guard;
ALTER TABLE documents FORCE ROW LEVEL SECURITY;
ALTER TABLE documents DROP COLUMN ticket_id CASCADE;
ALTER TABLE documents DROP CONSTRAINT IF EXISTS documents_ticket_image_ck;
ALTER TABLE documents DROP CONSTRAINT documents_kind_check;
ALTER TABLE documents ADD CONSTRAINT documents_kind_check CHECK (kind IN ('energy_bill', 'site_photo', 'contract', 'other'));
