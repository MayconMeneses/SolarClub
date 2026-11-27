-- Auditoria de negócio (append-only) e outbox transacional (Especificação Técnica §9.2 e §12.2).
-- Eventos de segurança sem tenant (ex.: falha de login) terão tabela própria na Fase 2.

-- +goose Up
CREATE TABLE audit_events (
  id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id     uuid        NOT NULL REFERENCES tenants (id),
  occurred_at   timestamptz NOT NULL DEFAULT now(),
  actor_type    text        NOT NULL CHECK (actor_type IN ('user', 'system', 'support')),
  actor_user_id uuid        NULL REFERENCES users (id),
  action        text        NOT NULL CHECK (action ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
  resource_type text        NOT NULL CHECK (length(resource_type) BETWEEN 1 AND 64),
  resource_id   uuid        NULL,
  outcome       text        NOT NULL CHECK (outcome IN ('success', 'denied', 'failure')),
  reason        text        NULL CHECK (reason IS NULL OR length(reason) <= 500),
  request_id    text        NULL CHECK (request_id IS NULL OR length(request_id) <= 100),
  -- Metadados mínimos, sem PII nem cópia integral de antes/depois.
  metadata      jsonb       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(metadata) = 'object'),
  CONSTRAINT audit_events_actor_ck CHECK (actor_type <> 'user' OR actor_user_id IS NOT NULL),
  CONSTRAINT audit_events_tenant_id_uq UNIQUE (tenant_id, id)
);
CREATE INDEX audit_events_tenant_time_idx ON audit_events (tenant_id, occurred_at DESC);
CREATE INDEX audit_events_resource_idx ON audit_events (tenant_id, resource_type, resource_id);

-- Append-only também para o dono da tabela: UPDATE, DELETE e TRUNCATE falham.
-- Retenção/exclusão LGPD terá rotina própria, auditada, em migration futura.
-- +goose StatementBegin
CREATE FUNCTION audit_events_immutable() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'audit_events é append-only' USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd
CREATE TRIGGER audit_events_no_update BEFORE UPDATE OR DELETE ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_events_immutable();
CREATE TRIGGER audit_events_no_truncate BEFORE TRUNCATE ON audit_events
  FOR EACH STATEMENT EXECUTE FUNCTION audit_events_immutable();

CREATE TABLE outbox_events (
  id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id      uuid        NOT NULL REFERENCES tenants (id),
  event_type     text        NOT NULL CHECK (event_type ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
  aggregate_type text        NOT NULL CHECK (length(aggregate_type) BETWEEN 1 AND 64),
  aggregate_id   uuid        NOT NULL,
  payload        jsonb       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(payload) = 'object'),
  created_at     timestamptz NOT NULL DEFAULT now(),
  available_at   timestamptz NOT NULL DEFAULT now(),
  published_at   timestamptz NULL,
  attempts       integer     NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  last_error     text        NULL CHECK (last_error IS NULL OR length(last_error) <= 1000),
  CONSTRAINT outbox_events_tenant_id_uq UNIQUE (tenant_id, id)
);
CREATE INDEX outbox_events_pending_idx ON outbox_events (available_at) WHERE published_at IS NULL;
CREATE INDEX outbox_events_tenant_time_idx ON outbox_events (tenant_id, created_at);

-- ---------- Privilégios ----------
GRANT SELECT, INSERT ON audit_events TO app_runtime;
GRANT SELECT, INSERT ON outbox_events TO app_runtime;
GRANT UPDATE (available_at, published_at, attempts, last_error) ON outbox_events TO app_runtime;

-- ---------- RLS ----------
ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_events FORCE ROW LEVEL SECURITY;
CREATE POLICY audit_events_select ON audit_events FOR SELECT USING (tenant_id = app_current_tenant());
CREATE POLICY audit_events_insert ON audit_events FOR INSERT WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE outbox_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE outbox_events FORCE ROW LEVEL SECURITY;
CREATE POLICY outbox_events_tenant ON outbox_events FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS outbox_events;
DROP TABLE IF EXISTS audit_events;
DROP FUNCTION IF EXISTS audit_events_immutable();
