import { describe, expect, it } from 'vitest'
import { newsText, seenUpTo } from './news'

const visit = { scheduled_date: '2030-02-03', period: 'afternoon' } as const
const at = '2026-12-22T12:00:00.123456Z'

describe('novidades do chamado (ADR 0044)', () => {
  it.each([
    ['message', null, 'Resposta nova da empresa'],
    ['photo', null, 'Foto nova da empresa'],
    ['visit_scheduled', visit, 'Visita marcada: 03/02/2030 · Tarde'],
    ['visit_changed', visit, 'Visita remarcada: 03/02/2030 · Tarde'],
    ['visit_cancelled', visit, 'Visita cancelada: 03/02/2030 · Tarde'],
    ['resolved', null, 'Chamado resolvido'],
  ] as const)('%s', (kind, v, text) => expect(newsText({ kind, visit: v, happened_at: at })).toBe(text))

  it('marca até a última novidade mostrada, sem perder a precisão da hora', () =>
    expect(
      seenUpTo({
        created_at: '2026-12-01T00:00:00Z',
        news: [
          { kind: 'photo', visit: null, happened_at: '2026-12-21T00:00:00Z' },
          { kind: 'message', visit: null, happened_at: at },
        ],
      }),
    ).toBe(at))
})
