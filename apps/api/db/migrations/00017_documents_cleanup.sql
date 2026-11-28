-- Limpeza de documentos abandonados (docs/adr/0013, pendência "limpeza física"): roda no worker, sem empresa no
-- contexto. A tabela documents tem RLS forçado (nem o dono passa sem empresa); a função percorre as empresas
-- (tenants não tem RLS forçado) e ativa o contexto de cada uma, então a política continua valendo por empresa.
-- Devolve só as chaves dos objetos a apagar (empresa/documento, sem dado pessoal).

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION documents_expire_stale(p_pending_cutoff timestamptz, p_uploaded_cutoff timestamptz)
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
REVOKE ALL ON FUNCTION documents_expire_stale(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION documents_expire_stale(timestamptz, timestamptz) TO app_runtime;

-- +goose Down
DROP FUNCTION IF EXISTS documents_expire_stale(timestamptz, timestamptz);
