-- Seeds RBAC iniciais: catálogo de permissões e papéis de sistema (Especificação Técnica §5.3 e §5.4).
-- Cobre só os domínios que já existem no Release 0 mais as permissões que a especificação exige como
-- concessão explícita. A matriz detalhada (permissão × papel × escopo × condição) depende do Pacote MVP
-- e substituirá estas concessões por migration nova. "R limitado" da matriz (restrição por campo) ainda
-- não é representável aqui: fica registrado em docs/architecture/rbac-matrix.md.
-- "SaaS Support" não é papel de tenant: terá fluxo de acesso assistido próprio.

-- +goose Up
-- Papéis e concessões de sistema têm tenant_id NULL, que as políticas de escrita recusam de propósito.
-- Para semear, o papel de migration suspende o FORCE só dentro desta transação.
ALTER TABLE roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;

INSERT INTO permissions (code, description) VALUES
  ('tenant.settings.manage',     'Alterar dados e parâmetros da empresa'),
  ('tenant.ownership.transfer',  'Transferir a propriedade da conta da empresa'),
  ('tenant.member.read',         'Ver membros da empresa'),
  ('tenant.member.manage',       'Convidar, alterar e revogar membros da empresa'),
  ('tenant.role.manage',         'Criar papéis customizados e atribuir papéis'),
  ('tenant.audit.read',          'Consultar a trilha de auditoria da empresa'),
  ('customer.record.read',       'Ver clientes e contatos'),
  ('customer.record.write',      'Criar e alterar clientes e contatos'),
  ('project.cost.read',          'Ver custos e margem do projeto'),
  ('proposal.discount.approve',  'Aprovar desconto de proposta acima da alçada'),
  ('document.file.download',     'Baixar documentos'),
  ('ticket.record.assign',       'Atribuir chamados de pós-venda'),
  ('project.contractor.invite',  'Convidar prestador externo para projeto/tarefa');

INSERT INTO roles (tenant_id, key, name, description) VALUES
  (NULL, 'owner',                    'Proprietário',             'Administração integral e transferência de propriedade'),
  (NULL, 'administrator',            'Administrador',            'Administração da empresa, usuários e parâmetros'),
  (NULL, 'commercial_manager',       'Gestor comercial',         'Carteira comercial, equipe, leads, propostas e alçadas'),
  (NULL, 'seller',                   'Vendedor',                 'Leads, clientes e propostas atribuídos'),
  (NULL, 'engineering',              'Engenharia',               'Projetos técnicos atribuídos, vistorias, documentos e protocolo'),
  (NULL, 'installation_coordinator', 'Coordenador de instalação','Agenda, equipe, materiais e pendências de campo'),
  (NULL, 'internal_technician',      'Técnico interno',          'Projetos e tarefas atribuídos, checklists e evidências'),
  (NULL, 'external_contractor',      'Prestador externo',        'Projeto/tarefa compartilhados, com prazo e permissões mínimas'),
  (NULL, 'finance',                  'Financeiro',               'Custos, compras, recebíveis e relatórios financeiros permitidos'),
  (NULL, 'after_sales',              'Pós-venda',                'Ativos, chamados, garantias e manutenção'),
  (NULL, 'customer',                 'Cliente',                  'Própria instalação e documentos publicados (portal em fase posterior)');

INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, g.permission_code, g.scope
FROM (VALUES
  -- Empresa e usuários: só Owner/Admin (matriz §5.4).
  ('owner', 'tenant.settings.manage', 'tenant'),
  ('owner', 'tenant.ownership.transfer', 'tenant'),
  ('owner', 'tenant.member.read', 'tenant'),
  ('owner', 'tenant.member.manage', 'tenant'),
  ('owner', 'tenant.role.manage', 'tenant'),
  ('owner', 'tenant.audit.read', 'tenant'),
  ('administrator', 'tenant.settings.manage', 'tenant'),
  ('administrator', 'tenant.member.read', 'tenant'),
  ('administrator', 'tenant.member.manage', 'tenant'),
  ('administrator', 'tenant.role.manage', 'tenant'),
  ('administrator', 'tenant.audit.read', 'tenant'),
  -- CRM e clientes: G Owner/Admin; R/W comercial; R limitado engenharia, financeiro e pós-venda; T campo.
  ('owner', 'customer.record.read', 'tenant'),
  ('owner', 'customer.record.write', 'tenant'),
  ('administrator', 'customer.record.read', 'tenant'),
  ('administrator', 'customer.record.write', 'tenant'),
  ('commercial_manager', 'customer.record.read', 'tenant'),
  ('commercial_manager', 'customer.record.write', 'tenant'),
  ('seller', 'customer.record.read', 'self'),
  ('seller', 'customer.record.write', 'self'),
  ('engineering', 'customer.record.read', 'project'),
  ('installation_coordinator', 'customer.record.read', 'project'),
  ('internal_technician', 'customer.record.read', 'project'),
  ('finance', 'customer.record.read', 'tenant'),
  ('after_sales', 'customer.record.read', 'tenant'),
  -- Concessões explícitas citadas na especificação.
  ('owner', 'project.cost.read', 'tenant'),
  ('administrator', 'project.cost.read', 'tenant'),
  ('finance', 'project.cost.read', 'tenant'),
  ('owner', 'proposal.discount.approve', 'tenant'),
  ('administrator', 'proposal.discount.approve', 'tenant'),
  ('commercial_manager', 'proposal.discount.approve', 'team'),
  ('owner', 'document.file.download', 'tenant'),
  ('administrator', 'document.file.download', 'tenant'),
  ('owner', 'ticket.record.assign', 'tenant'),
  ('administrator', 'ticket.record.assign', 'tenant'),
  ('after_sales', 'ticket.record.assign', 'tenant'),
  ('owner', 'project.contractor.invite', 'tenant'),
  ('administrator', 'project.contractor.invite', 'tenant'),
  ('installation_coordinator', 'project.contractor.invite', 'project')
) AS g (role_key, permission_code, scope)
JOIN roles r ON r.key = g.role_key AND r.tenant_id IS NULL;

ALTER TABLE roles FORCE ROW LEVEL SECURITY;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE tenant_id IS NULL;
DELETE FROM roles WHERE tenant_id IS NULL;
DELETE FROM permissions;
ALTER TABLE roles FORCE ROW LEVEL SECURITY;
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
