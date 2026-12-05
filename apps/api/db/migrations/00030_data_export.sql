-- PROVISÓRIO (docs/adr/0028): exportação de dados essenciais (Release 4).
-- Matriz §5.4, linha "Relatórios/exportação": proprietário e administrador gerenciam (G). A exportação da auditoria
-- usa tenant.audit.read, que já existe (00004). Exportações por escopo (comercial, técnico) ficam para depois.

-- +goose Up
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('tenant.data.export', 'Exportar os dados essenciais da empresa');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, 'tenant.data.export', 'tenant'
FROM roles r WHERE r.key IN ('owner', 'administrator') AND r.tenant_id IS NULL;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code = 'tenant.data.export';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code = 'tenant.data.export';
