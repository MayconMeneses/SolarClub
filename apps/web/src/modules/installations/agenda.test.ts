import { describe, expect, it } from 'vitest'
import type { Agenda, VisitPeriod } from '@/shared/api/client'
import { agendaPeople, agendaRows, rowPeriod } from './agenda'

const ana = { membership_id: 'm-ana', name: 'Ana' }
const bia = { membership_id: 'm-bia', name: 'Bia' }
const inst = (id: string, date: string, period: VisitPeriod, project: string, team = [ana]): Agenda['items'][number] => ({
  visit_id: id, visit_date: date, period, notes: null, installation_id: `inst-${project}`, installation_status: 'planned',
  project_id: project, project_code: project, project_name: `Obra ${project}`, team,
})
const visit = (id: string, date: string, period: VisitPeriod, project: string, technician = ana): Agenda['work_orders'][number] => ({
  id, scheduled_date: date, period, status: 'scheduled', description: 'Medir', technician, ticket_id: `t-${id}`, ticket_title: `Chamado ${id}`,
  project_id: project, project_code: project, project_name: `Obra ${project}`,
})
const rows = (items: Agenda['items'], work_orders: Agenda['work_orders'] = [], surveys: Agenda['surveys'] = []) =>
  agendaRows({ from: '2030-02-01', to: '2030-03-02', items, work_orders, surveys })
const survey = (id: string, date: string, project: string, assignee = ana): Agenda['surveys'][number] => ({
  id, scheduled_for: date, assignee, project_id: project, project_code: project, project_name: `Obra ${project}`,
})

describe('agenda com visitas de pós-venda (ADR 0045)', () => {
  it('sem dados', () => {
    expect(agendaRows(undefined)).toEqual([])
    expect(rows([])).toEqual([])
  })

  it('junta as duas listas na ordem do dia e do período', () => {
    const got = rows(
      [inst('a', '2030-02-05', 'morning', 'P1'), inst('b', '2030-02-03', 'afternoon', 'P1')],
      [visit('c', '2030-02-04', 'morning', 'P2'), visit('d', '2030-02-03', 'morning', 'P2'), visit('e', '2030-02-03', 'full_day', 'P3')],
    )
    expect(got.map((r) => r.key)).toEqual(['w-e', 'w-d', 'i-b', 'w-c', 'i-a'])
  })

  it('diz o tipo, a situação e o detalhe', () => {
    const [i, w] = rows([inst('a', '2030-02-03', 'morning', 'P1')], [visit('b', '2030-02-04', 'morning', 'P2')])
    expect([i?.kind, i?.status, i?.detail]).toEqual(['Instalação', 'Planejada', null])
    expect([w?.kind, w?.status, w?.detail]).toEqual(['Visita de pós-venda', 'Agendada', 'Chamado b'])
    expect([i?.hash, w?.hash]).toEqual(['#instalacao', '#chamado-t-b'])
  })

  it('avisa a mesma pessoa em dois projetos no mesmo horário, nas duas linhas', () =>
    expect(rows([inst('a', '2030-02-03', 'morning', 'P1', [ana, bia])], [visit('b', '2030-02-03', 'morning', 'P2')]).map((r) => r.clashes)).toEqual([['Ana'], ['Ana']]))
  it('dia inteiro choca com qualquer período', () =>
    expect(rows([inst('a', '2030-02-03', 'full_day', 'P1')], [visit('b', '2030-02-03', 'afternoon', 'P2')]).map((r) => r.clashes)).toEqual([['Ana'], ['Ana']]))
  it.each([
    ['manhã e tarde', visit('b', '2030-02-03', 'afternoon', 'P2')],
    ['dias diferentes', visit('b', '2030-02-04', 'morning', 'P2')],
    ['mesmo projeto', visit('b', '2030-02-03', 'morning', 'P1')],
    ['outra pessoa de mesmo nome', visit('b', '2030-02-03', 'morning', 'P2', { membership_id: 'm-outra', name: 'Ana' })],
  ])('não avisa: %s', (_, w) => expect(rows([inst('a', '2030-02-03', 'morning', 'P1')], [w]).flatMap((r) => r.clashes)).toEqual([]))

  it('vistoria (ADR 0051) vem no fim do dia, sem inventar horário', () => {
    const got = rows([inst('a', '2030-02-03', 'afternoon', 'P1', [])], [], [survey('s', '2030-02-03', 'P2')])
    expect(got.map((r) => r.key)).toEqual(['i-a', 's-s'])
    expect([got[1]?.kind, got[1]?.hash, got[1]?.period, rowPeriod(null)]).toEqual(['Vistoria', '#vistoria', null, 'Horário a combinar'])
  })
  it('vistoria no mesmo dia pede para confirmar, sem afirmar que o horário coincide', () => {
    const got = rows([inst('a', '2030-02-03', 'full_day', 'P1')], [], [survey('s', '2030-02-03', 'P2')])
    expect(got.map((r) => [r.clashes, r.sameDay])).toEqual([[[], ['Ana']], [[], ['Ana']]])
  })
  it('vistoria no mesmo projeto, em outro dia ou de outra pessoa não avisa', () => {
    const got = rows([inst('a', '2030-02-03', 'morning', 'P1')], [], [survey('s', '2030-02-03', 'P1'), survey('u', '2030-02-04', 'P2'), survey('v', '2030-02-03', 'P3', bia)])
    expect(got.flatMap((r) => [...r.clashes, ...r.sameDay])).toEqual([])
  })
  it('conflito certo não repete o aviso de mesmo dia', () => {
    const got = rows([inst('a', '2030-02-03', 'morning', 'P1')], [visit('b', '2030-02-03', 'morning', 'P2')], [survey('s', '2030-02-03', 'P3')])
    expect(got.map((r) => [r.clashes, r.sameDay])).toEqual([[['Ana'], []], [['Ana'], []], [[], ['Ana']]])
  })

  it('lista cada pessoa uma vez, por nome', () =>
    expect(agendaPeople(rows([inst('a', '2030-02-03', 'morning', 'P1', [bia, ana])], [visit('b', '2030-02-04', 'morning', 'P2')]))).toEqual([
      { value: 'm-ana', label: 'Ana' },
      { value: 'm-bia', label: 'Bia' },
    ]))
})
