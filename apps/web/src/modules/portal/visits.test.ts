import { describe, expect, it } from 'vitest'
import { visitText } from './visits'

describe('visita técnica no portal (ADR 0042)', () => {
  it('marcada', () =>
    expect(visitText({ scheduled_date: '2030-02-03', period: 'afternoon', status: 'scheduled' })).toBe('Visita técnica marcada: 03/02/2030 · Tarde'))
  it('em andamento', () =>
    expect(visitText({ scheduled_date: '2030-02-03', period: 'full_day', status: 'in_progress' })).toBe(
      'Visita técnica em andamento: 03/02/2030 · Dia inteiro',
    ))
})
