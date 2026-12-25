import { ApiError, type Ticket, type TicketChannel, type TicketPriority, type TicketStatus, type WorkOrderStatus } from '@/shared/api/client'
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
  portal: 'Portal do cliente',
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

// Ordens de serviço (ADR 0027): agendada → em execução → concluída; agendada ou em execução → cancelada.
export const workOrderStatusLabel: Record<WorkOrderStatus, string> = {
  scheduled: 'Agendada',
  in_progress: 'Em execução',
  completed: 'Concluída',
  cancelled: 'Cancelada',
}
export const workOrderNext: Record<WorkOrderStatus, WorkOrderStatus[]> = {
  scheduled: ['in_progress', 'cancelled'],
  in_progress: ['completed', 'cancelled'],
  completed: [],
  cancelled: [],
}
export const isFinalWorkOrder = (s: WorkOrderStatus) => s === 'completed' || s === 'cancelled'

export const eventText = (e: Ticket['events'][number]): string => {
  switch (e.kind) {
    case 'opened':
      return 'Aberto'
    case 'assigned':
      return `Responsável: ${e.assignee_name ?? '—'}`
    case 'status_changed':
      return `${e.from_status ? statusLabel[e.from_status] : ''} → ${e.to_status ? statusLabel[e.to_status] : ''}`
    case 'work_order_created':
      return `Ordem de serviço agendada com ${e.assignee_name ?? '—'}`
    case 'work_order_updated':
      return `Ordem de serviço alterada (técnico: ${e.assignee_name ?? '—'})`
    case 'work_order_status_changed':
      return `Ordem de serviço: ${e.work_order_from ? workOrderStatusLabel[e.work_order_from] : ''} → ${e.work_order_to ? workOrderStatusLabel[e.work_order_to] : ''}`
    case 'work_order_part_added':
      return 'Peça usada na visita'
    case 'work_order_part_removed':
      return 'Peça retirada da visita'
    default:
      return 'Atualizado'
  }
}

const byCode: Record<string, string> = {
  ticket_closed: 'Este chamado já foi resolvido ou fechado e não aceita esta mudança.',
  ticket_not_active: 'Este chamado já foi resolvido ou fechado e não aceita ordens de serviço nem mensagens.',
  ticket_not_portal: 'Só chamado aberto pelo portal tem conversa com o cliente.',
  work_orders_open: 'Conclua ou cancele as ordens de serviço antes de resolver o chamado.',
  work_order_not_in_progress: 'As peças só podem mudar com a ordem de serviço em execução.',
  work_order_final: 'Esta ordem de serviço já foi concluída ou cancelada.',
}
const byField: Record<string, string> = {
  status: 'Esta mudança de estado não é permitida agora.',
  assignee: 'Defina o responsável antes de avançar o chamado.',
  membership_id: 'Esta pessoa não pode ser responsável: vincule-a ao projeto antes.',
  resolution: 'Descreva a resolução.',
  next_action: 'Informe a próxima ação.',
  next_action_due: 'Informe a data da próxima ação.',
  asset_id: 'Escolha um equipamento instalado deste projeto.',
  body: 'Escreva a mensagem.',
  title: 'Informe o título.',
  description: 'Descreva o problema.',
  technician_membership_id: 'Esta pessoa não pode ser o técnico: vincule-a ao projeto antes.',
  scheduled_date: 'Informe a data da visita.',
  period: 'Escolha o período da visita.',
  outcome: 'Descreva o resultado ou o motivo.',
  quantity: 'Informe uma quantidade maior que zero, com até 3 casas decimais.',
  unit: 'Informe a unidade.',
}

export function ticketError(err: unknown, fallback?: string): string {
  if (err instanceof ApiError) {
    const known = byCode[err.code] ?? (err.status === 422 && err.field ? byField[err.field] : undefined)
    if (known) return known
  }
  return commercialError(err, fallback)
}
