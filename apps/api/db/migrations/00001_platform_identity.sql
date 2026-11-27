-- Fundação: funções de contexto, tenants, usuários, sessões e memberships.
-- Ver docs/adr/0003 (papéis e RLS) e docs/adr/0004 (consultas antes do tenant).

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_runtime') THEN
    RAISE EXCEPTION 'papel app_runtime ausente: execute o bootstrap do ambiente (scripts/dev-db.ps1 init) antes das migrations';
  END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA public TO app_runtime;

-- Contexto da transação. NULLIF trata o valor '' que uma conexão reciclada do pool
-- devolve depois de um set_config(..., true): sem ele, ''::uuid lançaria erro.
-- +goose StatementBegin
CREATE FUNCTION app_current_tenant() RETURNS uuid
LANGUAGE sql STABLE PARALLEL SAFE
AS $$ SELECT NULLIF(current_setting('app.tenant_id', true), '')::uuid $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION app_current_user() RETURNS uuid
LANGUAGE sql STABLE PARALLEL SAFE
AS $$ SELECT NULLIF(current_setting('app.user_id', true), '')::uuid $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TABLE tenants (
  id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  name       text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
  status     text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'closed')),
  timezone   text        NOT NULL DEFAULT 'America/Sao_Paulo' CHECK (length(timezone) BETWEEN 1 AND 64),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER tenants_updated_at BEFORE UPDATE ON tenants FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Identidade global: um usuário pode ter memberships em várias empresas.
CREATE TABLE users (
  id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  email_normalized    text        NOT NULL UNIQUE
                      CHECK (email_normalized = lower(btrim(email_normalized))
                             AND length(email_normalized) BETWEEN 3 AND 320
                             AND position('@' IN email_normalized) > 1),
  display_name        text        NOT NULL CHECK (length(btrim(display_name)) BETWEEN 1 AND 200),
  password_hash       text        NULL CHECK (password_hash IS NULL OR password_hash LIKE '$argon2id$%'),
  status              text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'locked', 'disabled')),
  password_changed_at timestamptz NULL,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER users_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Sessão server-side: o navegador guarda só o token opaco; aqui fica o SHA-256 dele.
CREATE TABLE auth_sessions (
  id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id             uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  token_hash          bytea       NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  active_tenant_id    uuid        NULL REFERENCES tenants (id),
  created_at          timestamptz NOT NULL DEFAULT now(),
  last_seen_at        timestamptz NOT NULL DEFAULT now(),
  idle_expires_at     timestamptz NOT NULL,
  absolute_expires_at timestamptz NOT NULL,
  revoked_at          timestamptz NULL,
  revoke_reason       text        NULL CHECK (revoke_reason IS NULL OR length(revoke_reason) <= 100),
  CHECK (idle_expires_at <= absolute_expires_at),
  CHECK (absolute_expires_at > created_at)
);
CREATE INDEX auth_sessions_user_idx ON auth_sessions (user_id) WHERE revoked_at IS NULL;

CREATE TABLE tenant_memberships (
  id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id          uuid        NOT NULL REFERENCES tenants (id),
  user_id            uuid        NOT NULL REFERENCES users (id),
  status             text        NOT NULL DEFAULT 'invited' CHECK (status IN ('invited', 'active', 'suspended', 'revoked')),
  invited_by_user_id uuid        NULL REFERENCES users (id),
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, user_id),
  UNIQUE (tenant_id, id)
);
CREATE INDEX tenant_memberships_user_idx ON tenant_memberships (user_id);
CREATE TRIGGER tenant_memberships_updated_at BEFORE UPDATE ON tenant_memberships FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------- Privilégios do papel de execução ----------
GRANT SELECT, INSERT, UPDATE ON tenants TO app_runtime;
-- password_hash fica fora do SELECT: só a função auth_find_login o devolve.
GRANT SELECT (id, email_normalized, display_name, status, password_changed_at, created_at, updated_at) ON users TO app_runtime;
GRANT INSERT (id, email_normalized, display_name, password_hash, status, password_changed_at) ON users TO app_runtime;
GRANT UPDATE (display_name, password_hash, password_changed_at) ON users TO app_runtime;
GRANT SELECT, INSERT, UPDATE ON auth_sessions TO app_runtime;
GRANT SELECT, INSERT, UPDATE ON tenant_memberships TO app_runtime;

-- ---------- RLS ----------
-- Estas quatro tabelas não usam FORCE: as funções SECURITY DEFINER abaixo (donas = papel de migration)
-- precisam ler antes de existir contexto de tenant/usuário. O papel de execução continua sujeito à RLS.
ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenants_select ON tenants FOR SELECT USING (id = app_current_tenant());
CREATE POLICY tenants_insert ON tenants FOR INSERT WITH CHECK (id = app_current_tenant());
CREATE POLICY tenants_update ON tenants FOR UPDATE USING (id = app_current_tenant()) WITH CHECK (id = app_current_tenant());

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
-- Vê a si mesmo e os usuários com membership no tenant atual.
CREATE POLICY users_select ON users FOR SELECT USING (
  id = app_current_user()
  OR EXISTS (SELECT 1 FROM tenant_memberships m WHERE m.user_id = users.id AND m.tenant_id = app_current_tenant())
);
-- Cadastro e convite criam identidade global; a autorização de quem pode convidar fica no backend.
CREATE POLICY users_insert ON users FOR INSERT WITH CHECK (true);
CREATE POLICY users_update ON users FOR UPDATE USING (id = app_current_user()) WITH CHECK (id = app_current_user());

ALTER TABLE auth_sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY auth_sessions_own ON auth_sessions FOR ALL
  USING (user_id = app_current_user()) WITH CHECK (user_id = app_current_user());

ALTER TABLE tenant_memberships ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_memberships_tenant ON tenant_memberships FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- ---------- Funções para o momento anterior ao contexto ----------
-- Login: devolve o hash para verificação Argon2id no backend. Email desconhecido → zero linhas.
-- +goose StatementBegin
CREATE FUNCTION auth_find_login(p_email_normalized text)
RETURNS TABLE (user_id uuid, password_hash text, status text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT u.id, u.password_hash, u.status FROM public.users u WHERE u.email_normalized = p_email_normalized
$$;
-- +goose StatementEnd

-- Resolve o token (hash) em sessão válida: não revogada, dentro dos dois prazos, usuário ativo.
-- +goose StatementBegin
CREATE FUNCTION auth_resolve_session(p_token_hash bytea)
RETURNS TABLE (session_id uuid, user_id uuid, active_tenant_id uuid, idle_expires_at timestamptz, absolute_expires_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT s.id, s.user_id, s.active_tenant_id, s.idle_expires_at, s.absolute_expires_at
  FROM public.auth_sessions s
  JOIN public.users u ON u.id = s.user_id
  WHERE s.token_hash = p_token_hash
    AND s.revoked_at IS NULL
    AND s.idle_expires_at > now()
    AND s.absolute_expires_at > now()
    AND u.status = 'active'
$$;
-- +goose StatementEnd

-- Lista as empresas do usuário do contexto (app.user_id), nunca de um usuário passado por parâmetro.
-- +goose StatementBegin
CREATE FUNCTION auth_list_my_memberships()
RETURNS TABLE (membership_id uuid, tenant_id uuid, tenant_name text, membership_status text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT m.id, t.id, t.name, m.status
  FROM public.tenant_memberships m
  JOIN public.tenants t ON t.id = m.tenant_id
  WHERE m.user_id = public.app_current_user()
    AND m.status = 'active'
    AND t.status = 'active'
  ORDER BY t.name
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION auth_find_login(text), auth_resolve_session(bytea), auth_list_my_memberships() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_find_login(text), auth_resolve_session(bytea), auth_list_my_memberships() TO app_runtime;

-- +goose Down
DROP FUNCTION IF EXISTS auth_list_my_memberships();
DROP FUNCTION IF EXISTS auth_resolve_session(bytea);
DROP FUNCTION IF EXISTS auth_find_login(text);
-- A política de users referencia tenant_memberships: remover antes da tabela.
DROP POLICY IF EXISTS users_select ON users;
DROP TABLE IF EXISTS tenant_memberships;
DROP TABLE IF EXISTS auth_sessions;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS tenants;
DROP FUNCTION IF EXISTS set_updated_at();
DROP FUNCTION IF EXISTS app_current_user();
DROP FUNCTION IF EXISTS app_current_tenant();
REVOKE USAGE ON SCHEMA public FROM app_runtime;
