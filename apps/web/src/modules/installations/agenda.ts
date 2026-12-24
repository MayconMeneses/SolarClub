import type { Agenda, VisitPeriod } from '@/shared/api/client'
import { workOrderStatusLabel } from '@/modules/tickets/labels'
import { periodLabel, statusLabel } from './labels'

// Agenda de campo (ADRs 0045 e 0051): instalações, vistorias e visitas de pós-venda numa lista só, na ordem do dia.
export interface AgendaRow {
  key: string
  kind: string
  date: string
  /** Vistoria só tem dia: sem período, o horário é combinado fora do sistema. */
  period: VisitPeriod | null
  projectId: string
  projectCode: string
  projectName: string
  /** Ponto do projeto que a linha abre: a instalação ou o próprio chamado. */
  hash: string
  status: string
  /** Observação do dia de campo ou título do chamado. */
  detail: string | null
  people: { membership_id: string; name: string }[]
  /** Quem desta linha já tem outro compromisso no mesmo horário, em outro projeto. */
  clashes: string[]
  /** Quem tem outro compromisso no mesmo dia, em outro projeto, sem dar para saber se o horário coincide. */
  sameDay: string[]
}
/** Texto do período na tela. */
export const rowPeriod = (p: AgendaRow['period']) => (p ? periodLabel[p] : 'Horário a combinar')

const periodOrder: Record<VisitPeriod, number> = { full_day: 0, morning: 1, afternoon: 2 }
const order = (p: AgendaRow['period']) => (p ? periodOrder[p] : 3)
const overlaps = (a: AgendaRow['period'], b: AgendaRow['period']) => !!a && !!b && (a === b || a === 'full_day' || b === 'full_day')

export function agendaRows(agenda: Agenda | undefined): AgendaRow[] {
  if (!agenda) return []
  const rows: Omit<AgendaRow, 'clashes' | 'sameDay'>[] = [
    ...agenda.items.map((e) => ({
      key: `i-${e.visit_id}`, kind: 'Instalação', date: e.visit_date, period: e.period, projectId: e.project_id, projectCode: e.project_code,
      projectName: e.project_name, hash: '#instalacao', status: statusLabel[e.installation_status], detail: e.notes, people: e.team,
    })),
    ...agenda.work_orders.map((w) => ({
      key: `w-${w.id}`, kind: 'Visita de pós-venda', date: w.scheduled_date, period: w.period, projectId: w.project_id, projectCode: w.project_code,
      projectName: w.project_name, hash: `#chamado-${w.ticket_id}`, status: workOrderStatusLabel[w.status], detail: w.ticket_title, people: [w.technician],
    })),
    ...agenda.surveys.map((v) => ({
      key: `s-${v.id}`, kind: 'Vistoria', date: v.scheduled_for, period: null, projectId: v.project_id, projectCode: v.project_code,
      projectName: v.project_name, hash: '#vistoria', status: 'Agendada', detail: null, people: [v.assignee],
    })),
  ]
  rows.sort((a, b) => a.date.localeCompare(b.date) || order(a.period) - order(b.period) || a.projectCode.localeCompare(b.projectCode))
  // Mesmo projeto não conta: a pessoa já está no local.
  return rows.map((r) => {
    const others = (p: { membership_id: string }) =>
      rows.filter((o) => o.date === r.date && o.projectId !== r.projectId && o.people.some((x) => x.membership_id === p.membership_id))
    const clashing = r.people.filter((p) => others(p).some((o) => overlaps(o.period, r.period)))
    return {
      ...r,
      clashes: clashing.map((p) => p.name),
      sameDay: r.people.filter((p) => !clashing.includes(p) && others(p).some((o) => !o.period || !r.period)).map((p) => p.name),
    }
  })
}

/** Pessoas que aparecem na agenda, uma vez cada, por nome. */
export function agendaPeople(rows: AgendaRow[]): { value: string; label: string }[] {
  const byId = new Map(rows.flatMap((r) => r.people).map((p) => [p.membership_id, p.name]))
  return [...byId].map(([value, label]) => ({ value, label })).sort((a, b) => a.label.localeCompare(b.label))
}
