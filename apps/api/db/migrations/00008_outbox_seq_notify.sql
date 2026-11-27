-- Outbox como fonte de eventos em tempo real (ADR 0009).
-- seq: cursor monotônico para SSE (id: / Last-Event-ID). Não garante ordem de commit: eventos SSE são avisos
-- para o cliente recarregar dados, nunca a fonte da verdade.
-- NOTIFY sem conteúdo: só acorda os ouvintes; qualquer ouvinte do canal recebe o aviso, de qualquer empresa,
-- então nada da empresa vai no aviso. Os dados são lidos depois, com RLS.

-- +goose Up
ALTER TABLE outbox_events ADD COLUMN seq bigint GENERATED ALWAYS AS IDENTITY;
CREATE UNIQUE INDEX outbox_events_tenant_seq_idx ON outbox_events (tenant_id, seq);

-- +goose StatementBegin
CREATE FUNCTION outbox_events_notify() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  PERFORM pg_notify('outbox_events', '');
  RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER outbox_events_notify AFTER INSERT ON outbox_events
  FOR EACH STATEMENT EXECUTE FUNCTION outbox_events_notify();

-- Limpeza periódica de sessões (job do worker). Apaga sessões expiradas ou revogadas antes do corte e devolve só
-- a contagem. SECURITY DEFINER porque a RLS do papel de execução só enxerga as sessões do próprio usuário.
-- +goose StatementBegin
CREATE FUNCTION auth_purge_sessions(p_cutoff timestamptz) RETURNS bigint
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
REVOKE ALL ON FUNCTION auth_purge_sessions(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_purge_sessions(timestamptz) TO app_runtime;

-- +goose Down
DROP FUNCTION IF EXISTS auth_purge_sessions(timestamptz);
DROP TRIGGER IF EXISTS outbox_events_notify ON outbox_events;
DROP FUNCTION IF EXISTS outbox_events_notify();
DROP INDEX IF EXISTS outbox_events_tenant_seq_idx;
ALTER TABLE outbox_events DROP COLUMN IF EXISTS seq;
