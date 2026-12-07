import { ApiError } from '@/shared/api/client'

// Mensagens do comercial por código do servidor: dizem o que aconteceu e o que fazer, sem detalhe técnico.
const byCode: Record<string, string> = {
  version_conflict: 'Outra pessoa alterou este registro. Recarregue a página e tente de novo.',
  opportunity_closed: 'Esta oportunidade já está fechada e não muda mais.',
  version_locked: 'Esta versão já foi enviada e não pode ser alterada. Crie uma versão nova.',
  draft_exists: 'Já existe uma versão em rascunho desta proposta.',
  proposal_accepted: 'Esta proposta já foi aceita.',
  version_not_sent: 'Só uma versão enviada pode ser aceita.',
  proposal_expired: 'A validade desta versão venceu. Crie e envie uma versão nova.',
  task_done: 'Esta tarefa já foi concluída.',
  document_not_ready: 'O documento ainda está em verificação.',
  upload_missing: 'O arquivo ainda não foi enviado.',
  pending_closed: 'Esta pendência já foi resolvida ou cancelada e não muda mais.',
  fact_already_recorded: 'Este fato já foi registrado neste projeto.',
  survey_closed: 'Esta vistoria já foi registrada ou cancelada e não muda mais.',
  checklist_incomplete: 'Conclua o checklist ligado a esta vistoria antes de registrá-la como realizada.',
  member_assigned: 'Esta pessoa está na equipe da instalação ou é responsável por chamado ativo. Ajuste isso antes de desvinculá-la do projeto.',
  site_exists: 'Este projeto já tem local cadastrado. Recarregue a página para editar.',
  cost_closed: 'Este custo já foi pago ou cancelado e não muda mais.',
  invite_final: 'Este convite já foi usado ou cancelado.',
  invalid_transition: 'O custo só avança (estimado, comprometido, pago) e não muda de valor depois de comprometido.',
}

const byField: Record<string, string> = {
  owner_membership_id: 'Escolha um responsável válido.',
  customer_id: 'Cliente não encontrado.',
  lost_reason: 'Informe o motivo da perda.',
  stage: 'Etapa inválida. A oportunidade só fica "Ganha" pelo aceite de uma proposta.',
  lines: 'Inclua pelo menos um item.',
  valid_until: 'Informe uma validade a partir de hoje.',
  email: 'Confira o e-mail.',
  assignee_membership_id: 'Escolha um responsável válido para a tarefa.',
  next_action: 'Diga qual é a próxima ação.',
  next_action_due: 'Informe a data da próxima ação.',
  protocol_number: 'Informe o número do protocolo.',
  responsible_membership_id: 'Escolha um responsável válido.',
  occurred_on: 'Informe uma data até hoje.',
  evidence_source: 'Informe a fonte da evidência.',
  origin_ref: 'Informe o número do documento de origem.',
  amount_cents: 'Informe um valor maior que zero.',
  paid_on: 'Informe a data do pagamento, até hoje.',
}

export function commercialError(err: unknown, fallback = 'Não foi possível salvar agora. Tente de novo.'): string {
  if (!(err instanceof ApiError)) return err ? fallback : ''
  if (err.status === 0) return 'Sem conexão com o servidor. Verifique a internet e tente de novo.'
  if (err.status === 403) return 'Você não tem permissão para esta ação.'
  if (err.status === 404) return 'Registro não encontrado ou fora do seu acesso.'
  if (err.status === 503) return 'Documentos ainda não estão disponíveis neste ambiente.'
  const known = byCode[err.code]
  if (known) return known
  const field = err.status === 422 && err.field ? byField[err.field] : undefined
  if (field) return field
  if (err.status === 422) return 'Confira os dados informados.'
  return fallback
}
