-- PROVISÓRIO (docs/adr/0016): vínculo de pessoas ao projeto (ProjectMember da Especificação §11). É o que dá
-- alcance a quem tem permissão com escopo de projeto (engenharia, coordenação de instalação, técnico interno).

-- +goose Up
CREATE TABLE project_members (
  id                     uuid        PRIMARY KEY,
  tenant_id              uuid        NOT NULL REFERENCES tenants (id),
  project_id             uuid        NOT NULL,
  membership_id          uuid        NOT NULL,
  added_by_membership_id uuid        NOT NULL,
  created_at             timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT project_members_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT project_members_uq UNIQUE (tenant_id, project_id, membership_id),
  CONSTRAINT project_members_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT project_members_member_fk FOREIGN KEY (tenant_id, membership_id) REFERENCES tenant_memberships (tenant_id, id),
  CONSTRAINT project_members_added_by_fk FOREIGN KEY (tenant_id, added_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);
CREATE INDEX project_members_member_idx ON project_members (tenant_id, membership_id, project_id);

GRANT SELECT, INSERT, DELETE ON project_members TO app_runtime;
ALTER TABLE project_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_members FORCE ROW LEVEL SECURITY;
CREATE POLICY project_members_tenant ON project_members FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- H24: quem gerencia o vínculo. Proprietário, administrador e gestor comercial (empresa inteira).
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES ('project.member.manage', 'Vincular e desvincular pessoas de projetos');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  ('owner', 'project.member.manage', 'tenant'),
  ('administrator', 'project.member.manage', 'tenant'),
  ('commercial_manager', 'project.member.manage', 'tenant')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code = 'project.member.manage';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code = 'project.member.manage';
DROP TABLE IF EXISTS project_members;
