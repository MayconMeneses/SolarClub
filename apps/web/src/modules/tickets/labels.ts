import { ApiError, type Ticket, type TicketChannel, type TicketPriority, type TicketStatus } from '@/shared/api/client'
import { commercialError } from '@/modules/commercial/errors'

// Chamados de pós-venda (ADR 0026). O texto não fala em garantia: o sistema registra, não decide cobertura.
export const statusLabel: Record<TicketStatus, string> = {
  open: 'Aberto',
  triaged: 'Triado',
  assigned: 'Atribuído',
  waiting_customer: 'Aguardando cliente',
  waiting_part: 'Aguardando peça',
  in_progress: 'Em atendimento',
  resolved: 'Resolvido',
  closed: 'Fechado',
}

export const priorityLabel: Record<TicketPriority, string> = { low: 'Baixa', normal: 'Normal', high: 'Alta', urgent: 'Urgente' }

export const channelLabel: Record<TicketChannel, string> = {
  phone: 'Telefone',
  whatsapp: 'WhatsApp',
  email: 'E-mail',
  in_person: 'Presencial',
  internal: 'Interno',
  other: 'Outro',
}

const work: TicketStatus[] = ['waiting_customer', 'waiting_part', 'in_progress']

/** Próximos estados aceitos pela API (o mesmo mapa do servidor; desvios no ADR 0026). */
export const nextStatuses: Record<TicketStatus, TicketStatus[]> = {
  open: ['triaged', 'resolved'],
  triaged: ['assigned', 'resolved'],
  assigned: [...work, 'resolved'],
  waiting_customer: [...work.filter((s) => s !== 'waiting_customer'), 'resolved'],
  waiting_part: [...work.filter((s) => s !== 'waiting_part'), 'resolved'],
  in_progress: [...work.filter((s) => s !== 'in_progress'), 'resolved'],
  resolved: ['closed', 'in_progress'],
  closed: [],
}

export const isClosed = (s: TicketStatus) => s === 'resolved' || s === 'closed'

export const eventText = (e: Ticket['events'][number]): string => {
  switch (e.kind) {
    case 'opened':
      return 'Aberto'
    case 'assigned':
      return `Responsável: ${e.assignee_name ?? '—'}`
    case 'status_changed':
      return `${e.from_status ? statusLabel[e.from_status] : ''} → ${e.to_status ? statusLabel[e.to_status] : ''}`
    default:
      return 'Atualizado'
  }
}

const byCode: Record<string, string> = {
  ticket_closed: 'Este chamado já foi resolvido ou fechado e não aceita esta mudança.',
}
const byField: Record<string, string> = {
  status: 'Esta mudança de estado não é permitida agora.',
  assignee: 'Defina o responsável antes de avançar o chamado.',
  membership_id: 'Esta pessoa não pode ser responsável: vincule-a ao projeto antes.',
  resolution: 'Descreva a resolução.',
  next_action: 'Informe a próxima ação.',
  next_action_due: 'Informe a data da próxima ação.',
  asset_id: 'Escolha um equipamento instalado deste projeto.',
  title: 'Informe o título.',
  description: 'Descreva o problema.',
}

export function ticketError(err: unknown, fallback?: string): string {
  if (err instanceof ApiError) {
    const known = byCode[err.code] ?? (err.status === 422 && err.field ? byField[err.field] : undefined)
    if (known) return known
  }
  return commercialError(err, fallback)
}
