-- PROVISÓRIO (docs/adr/0020): a engenharia envia fotos da vistoria pelo projeto (Release 2, fatia 4b).
-- O escopo de projeto só envia o tipo site_photo (imagem); a regra fica na API e no filtro de alcance da consulta.

-- +goose Up
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, 'document.file.upload', 'project'
FROM roles r WHERE r.tenant_id IS NULL AND r.key = 'engineering';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants g USING roles r
  WHERE g.role_id = r.id AND r.key = 'engineering' AND r.tenant_id IS NULL AND g.permission_code = 'document.file.upload';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
