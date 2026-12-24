import type { Agenda, VisitPeriod } from '@/shared/api/client'
import { workOrderStatusLabel } from '@/modules/tickets/labels'
import { statusLabel } from './labels'

// Agenda de campo (ADR 0045): dias de instalação e visitas de pós-venda numa lista só, na ordem do dia.
export interface AgendaRow {
  key: string
  kind: string
  date: string
  period: VisitPeriod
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
}

const periodOrder: Record<VisitPeriod, number> = { full_day: 0, morning: 1, afternoon: 2 }
const overlaps = (a: VisitPeriod, b: VisitPeriod) => a === b || a === 'full_day' || b === 'full_day'

export function agendaRows(agenda: Agenda | undefined): AgendaRow[] {
  if (!agenda) return []
  const rows: AgendaRow[] = [
    ...agenda.items.map((e) => ({
      key: `i-${e.visit_id}`, kind: 'Instalação', date: e.visit_date, period: e.period, projectId: e.project_id, projectCode: e.project_code,
      projectName: e.project_name, hash: '#instalacao', status: statusLabel[e.installation_status], detail: e.notes, people: e.team, clashes: [],
    })),
    ...agenda.work_orders.map((w) => ({
      key: `w-${w.id}`, kind: 'Visita de pós-venda', date: w.scheduled_date, period: w.period, projectId: w.project_id, projectCode: w.project_code,
      projectName: w.project_name, hash: `#chamado-${w.ticket_id}`, status: workOrderStatusLabel[w.status], detail: w.ticket_title, people: [w.technician], clashes: [],
    })),
  ]
  rows.sort((a, b) => a.date.localeCompare(b.date) || periodOrder[a.period] - periodOrder[b.period] || a.projectCode.localeCompare(b.projectCode))
  // Mesmo projeto não conta: a pessoa já está no local.
  return rows.map((r) => ({
    ...r,
    clashes: r.people
      .filter((p) =>
        rows.some((o) => o.date === r.date && o.projectId !== r.projectId && overlaps(o.period, r.period) && o.people.some((x) => x.membership_id === p.membership_id)),
      )
      .map((p) => p.name),
  }))
}

/** Pessoas que aparecem na agenda, uma vez cada, por nome. */
export function agendaPeople(rows: AgendaRow[]): { value: string; label: string }[] {
  const byId = new Map(rows.flatMap((r) => r.people).map((p) => [p.membership_id, p.name]))
  return [...byId].map(([value, label]) => ({ value, label })).sort((a, b) => a.label.localeCompare(b.label))
}
