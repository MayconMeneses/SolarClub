-- PROVISÓRIO (docs/adr/0046): quem responde checklist em campo (técnico interno e coordenador de instalação) envia e
-- vê a foto do local dos projetos vinculados; sem isso, item de foto obrigatória não tinha como ser concluído por eles.
-- Permissão própria, e não document.file.*: o escopo mais amplo substitui o menor, e quem acumula vendedor e técnico
-- perderia os documentos das próprias vendas (escopo "self").

-- +goose Up
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES
  ('project.site_photo.write', 'Enviar e ver fotos do local do projeto');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, 'project.site_photo.write', 'project'
FROM roles r WHERE r.tenant_id IS NULL AND r.key IN ('installation_coordinator', 'internal_technician');
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code = 'project.site_photo.write';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code = 'project.site_photo.write';
