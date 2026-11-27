-- RBAC: catálogo de permissões, papéis (de sistema ou do tenant), concessões e atribuições com escopo.
-- Modelo: User → TenantMembership → RoleAssignment → Role → PermissionGrant (Especificação Técnica §5.2).

-- +goose Up
-- Catálogo global, sem dado de empresa. Código no formato dominio.objeto.acao.
CREATE TABLE permissions (
  code        text        PRIMARY KEY CHECK (code ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
  description text        NOT NULL CHECK (length(btrim(description)) BETWEEN 1 AND 300),
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- tenant_id NULL = papel de sistema (pronto, igual para todos); preenchido = papel customizado do tenant.
CREATE TABLE roles (
  id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id   uuid        NULL REFERENCES tenants (id),
  key         text        NOT NULL CHECK (key ~ '^[a-z][a-z0-9_]{1,62}$'),
  name        text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
  description text        NULL CHECK (description IS NULL OR length(description) <= 500),
  is_system   boolean     NOT NULL GENERATED ALWAYS AS (tenant_id IS NULL) STORED,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT roles_tenant_key_uq UNIQUE NULLS NOT DISTINCT (tenant_id, key),
  CONSTRAINT roles_tenant_id_uq UNIQUE (tenant_id, id)
);
CREATE TRIGGER roles_updated_at BEFORE UPDATE ON roles FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE permission_grants (
  id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  role_id         uuid        NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
  tenant_id       uuid        NULL REFERENCES tenants (id),
  permission_code text        NOT NULL REFERENCES permissions (code),
  scope           text        NOT NULL CHECK (scope IN ('self', 'team', 'project', 'tenant', 'shared_resource')),
  created_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT permission_grants_role_permission_uq UNIQUE (role_id, permission_code),
  -- MATCH SIMPLE: para concessões de tenant impede apontar para papel de outra empresa.
  -- Concessões de sistema (tenant_id NULL) só podem ser criadas pelo papel de migration (ver políticas).
  CONSTRAINT permission_grants_role_tenant_fk FOREIGN KEY (tenant_id, role_id) REFERENCES roles (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE role_assignments (
  id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id          uuid        NOT NULL REFERENCES tenants (id),
  membership_id      uuid        NOT NULL,
  role_id            uuid        NOT NULL REFERENCES roles (id),
  scope_type         text        NOT NULL DEFAULT 'tenant' CHECK (scope_type IN ('tenant', 'team', 'project', 'shared_resource')),
  -- Escopo polimórfico (equipe, projeto, recurso): validado no backend até as tabelas-alvo existirem.
  scope_id           uuid        NULL,
  granted_by_user_id uuid        NULL REFERENCES users (id),
  valid_from         timestamptz NOT NULL DEFAULT now(),
  expires_at         timestamptz NULL,
  revoked_at         timestamptz NULL,
  created_at         timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT role_assignments_scope_ck CHECK ((scope_type = 'tenant') = (scope_id IS NULL)),
  CONSTRAINT role_assignments_validity_ck CHECK (expires_at IS NULL OR expires_at > valid_from),
  CONSTRAINT role_assignments_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT role_assignments_membership_fk FOREIGN KEY (tenant_id, membership_id)
    REFERENCES tenant_memberships (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX role_assignments_membership_idx ON role_assignments (tenant_id, membership_id) WHERE revoked_at IS NULL;
CREATE INDEX role_assignments_role_idx ON role_assignments (role_id);

-- O papel atribuído precisa ser de sistema ou do mesmo tenant da atribuição.
-- +goose StatementBegin
CREATE FUNCTION role_assignments_check_role() RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  v_role_tenant uuid;
  v_found boolean;
BEGIN
  SELECT r.tenant_id, true INTO v_role_tenant, v_found FROM roles r WHERE r.id = NEW.role_id;
  IF v_found IS NOT TRUE OR (v_role_tenant IS NOT NULL AND v_role_tenant <> NEW.tenant_id) THEN
    RAISE EXCEPTION 'papel % não pertence ao tenant da atribuição', NEW.role_id
      USING ERRCODE = 'foreign_key_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER role_assignments_check_role BEFORE INSERT OR UPDATE OF role_id, tenant_id ON role_assignments
  FOR EACH ROW EXECUTE FUNCTION role_assignments_check_role();

-- ---------- Privilégios ----------
GRANT SELECT ON permissions TO app_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON roles TO app_runtime;
GRANT SELECT, INSERT, DELETE ON permission_grants TO app_runtime;
GRANT SELECT, INSERT, UPDATE ON role_assignments TO app_runtime;

-- ---------- RLS ----------
ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE roles FORCE ROW LEVEL SECURITY;
CREATE POLICY roles_select ON roles FOR SELECT USING (tenant_id IS NULL OR tenant_id = app_current_tenant());
CREATE POLICY roles_insert ON roles FOR INSERT WITH CHECK (tenant_id = app_current_tenant());
CREATE POLICY roles_update ON roles FOR UPDATE USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
CREATE POLICY roles_delete ON roles FOR DELETE USING (tenant_id = app_current_tenant());

ALTER TABLE permission_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
CREATE POLICY permission_grants_select ON permission_grants FOR SELECT USING (tenant_id IS NULL OR tenant_id = app_current_tenant());
CREATE POLICY permission_grants_insert ON permission_grants FOR INSERT WITH CHECK (tenant_id = app_current_tenant());
CREATE POLICY permission_grants_delete ON permission_grants FOR DELETE USING (tenant_id = app_current_tenant());

ALTER TABLE role_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY role_assignments_tenant ON role_assignments FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS role_assignments;
DROP FUNCTION IF EXISTS role_assignments_check_role();
DROP TABLE IF EXISTS permission_grants;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS permissions;
