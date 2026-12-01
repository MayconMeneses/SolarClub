// Rótulos em linguagem simples para os códigos do catálogo (migration 00004). Código desconhecido aparece como está.
const labels: Record<string, string> = {
  'tenant.settings.manage': 'Alterar dados da empresa',
  'tenant.ownership.transfer': 'Transferir a propriedade da conta',
  'tenant.member.read': 'Ver membros',
  'tenant.member.manage': 'Gerenciar membros',
  'tenant.role.manage': 'Gerenciar papéis',
  'tenant.audit.read': 'Consultar auditoria',
  'customer.record.read': 'Ver clientes',
  'customer.record.write': 'Cadastrar e alterar clientes',
  'project.cost.read': 'Ver custos e margem',
  'proposal.discount.approve': 'Aprovar descontos',
  'document.file.download': 'Baixar documentos',
  'ticket.record.assign': 'Atribuir chamados',
  'project.contractor.invite': 'Convidar prestadores',
  'opportunity.record.read': 'Ver leads e oportunidades',
  'opportunity.record.write': 'Cadastrar e alterar oportunidades',
  'proposal.record.read': 'Ver propostas',
  'proposal.record.write': 'Criar e enviar propostas',
  'proposal.acceptance.record': 'Registrar aceite de proposta',
  'project.record.read': 'Ver projetos',
  'document.file.read': 'Ver documentos',
  'document.file.upload': 'Enviar documentos',
  'project.member.manage': 'Vincular pessoas a projetos',
  'project.pending.read': 'Ver pendências e protocolos do projeto',
  'project.pending.write': 'Acompanhar pendências e protocolos do projeto',
  'project.fact.record': 'Registrar aprovação da distribuidora',
  'project.cost.write': 'Registrar e acompanhar custos do projeto',
  'project.site.write': 'Cadastrar local e unidade consumidora do projeto',
  'project.survey.write': 'Agendar e registrar vistoria',
  'checklist.template.manage': 'Escrever e publicar modelos de checklist',
  'project.checklist.write': 'Aplicar e responder checklist do projeto',
  'project.installation.write': 'Conduzir a instalação: equipe, agenda e estados',
  'project.installation.exception': 'Concluir instalação por exceção autorizada',
}

export function permissionLabel(code: string): string {
  return labels[code] ?? code
}
