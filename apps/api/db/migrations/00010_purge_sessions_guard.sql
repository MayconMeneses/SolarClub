-- Endurece auth_purge_sessions (00008): o chamador não pode ampliar o efeito. Um corte no futuro apagaria todas
-- as sessões válidas (todo mundo deslogado, de todas as empresas). Agora o corte precisa ser de pelo menos 1 dia
-- atrás; qualquer outro valor é recusado com erro.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION auth_purge_sessions(p_cutoff timestamptz) RETURNS bigint
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
DECLARE
  v_count bigint;
BEGIN
  IF p_cutoff IS NULL OR p_cutoff > now() - interval '1 day' THEN
    RAISE EXCEPTION 'corte de limpeza precisa ser de pelo menos 1 dia atrás' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  DELETE FROM public.auth_sessions WHERE absolute_expires_at < p_cutoff OR revoked_at < p_cutoff;
  GET DIAGNOSTICS v_count = ROW_COUNT;
  RETURN v_count;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION auth_purge_sessions(p_cutoff timestamptz) RETURNS bigint
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  WITH gone AS (
    DELETE FROM public.auth_sessions
    WHERE absolute_expires_at < p_cutoff OR revoked_at < p_cutoff
    RETURNING 1
  )
  SELECT count(*) FROM gone
$$;
-- +goose StatementEnd
