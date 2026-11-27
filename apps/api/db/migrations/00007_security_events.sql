-- Eventos de segurança (login, logout, bloqueio por excesso de tentativas, negação de acesso sem tenant).
-- Separados da auditoria de negócio (Especificação Técnica §12.2): o papel de execução só insere; leitura será
-- feita por papel/rotina própria de segurança. Sem PII: nada de e-mail, IP, senha, token ou cookie.

-- +goose Up
CREATE TABLE security_events (
  id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  occurred_at timestamptz NOT NULL DEFAULT now(),
  event_type  text        NOT NULL CHECK (event_type ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
  outcome     text        NOT NULL CHECK (outcome IN ('success', 'denied', 'failure')),
  user_id     uuid        NULL REFERENCES users (id),
  session_id  uuid        NULL,
  reason_code text        NULL CHECK (reason_code IS NULL OR reason_code ~ '^[a-z][a-z_]{1,62}$'),
  request_id  text        NULL CHECK (request_id IS NULL OR length(request_id) <= 100)
);
CREATE INDEX security_events_time_idx ON security_events (occurred_at DESC);
CREATE INDEX security_events_user_idx ON security_events (user_id, occurred_at DESC) WHERE user_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION security_events_immutable() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'security_events é append-only' USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd
CREATE TRIGGER security_events_no_update BEFORE UPDATE OR DELETE ON security_events
  FOR EACH ROW EXECUTE FUNCTION security_events_immutable();
CREATE TRIGGER security_events_no_truncate BEFORE TRUNCATE ON security_events
  FOR EACH STATEMENT EXECUTE FUNCTION security_events_immutable();

GRANT INSERT ON security_events TO app_runtime;

ALTER TABLE security_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE security_events FORCE ROW LEVEL SECURITY;
-- Sem política de SELECT/UPDATE/DELETE: o papel de execução não lê nem altera.
CREATE POLICY security_events_insert ON security_events FOR INSERT WITH CHECK (true);

-- +goose Down
DROP TABLE IF EXISTS security_events;
DROP FUNCTION IF EXISTS security_events_immutable();
