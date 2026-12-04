import { describe, expect, it } from 'vitest'
import { ApiError, type Ticket } from '@/shared/api/client'
import { eventText, isFinalWorkOrder, ticketError, workOrderNext } from './labels'

type Ev = Ticket['events'][number]
const ev = (over: Partial<Ev>): Ev => ({
  kind: 'opened',
  from_status: null,
  to_status: null,
  assignee_name: null,
  note: null,
  actor_name: 'Ana',
  occurred_at: '2030-01-01T10:00:00Z',
  work_order_id: null,
  work_order_from: null,
  work_order_to: null,
  ...over,
})

describe('ordens de serviço do chamado (ADR 0027)', () => {
  it('segue o mesmo mapa de estados do servidor', () => {
    expect(workOrderNext.scheduled).toEqual(['in_progress', 'cancelled'])
    expect(workOrderNext.in_progress).toEqual(['completed', 'cancelled'])
    expect(workOrderNext.completed).toEqual([])
    expect(workOrderNext.cancelled).toEqual([])
    expect(isFinalWorkOrder('completed')).toBe(true)
    expect(isFinalWorkOrder('in_progress')).toBe(false)
  })

  it('descreve os eventos de ordem na trilha do chamado', () => {
    expect(eventText(ev({ kind: 'work_order_created', assignee_name: 'Bia' }))).toBe('Ordem de serviço agendada com Bia')
    expect(eventText(ev({ kind: 'work_order_status_changed', work_order_from: 'scheduled', work_order_to: 'in_progress' }))).toBe(
      'Ordem de serviço: Agendada → Em execução',
    )
    expect(eventText(ev({ kind: 'status_changed', from_status: 'open', to_status: 'triaged' }))).toBe('Aberto → Triado')
  })

  it('traduz os erros novos', () => {
    expect(ticketError(new ApiError(409, 'work_orders_open', 'x'))).toContain('ordens de serviço')
    expect(ticketError(new ApiError(422, 'validation_failed', 'x', undefined, 'outcome'))).toBe('Descreva o resultado ou o motivo.')
  })
})
