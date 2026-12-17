import { formatDate } from '@/modules/commercial/format'
import { periodLabel } from '@/modules/installations/labels'
import type { components } from '@/shared/api/schema'

/** Visita técnica como o cliente lê no chamado (ADR 0042): data, período e situação, nada interno. */
export function visitText(v: components['schemas']['PortalVisit']): string {
  const when = `${formatDate(v.scheduled_date)} · ${periodLabel[v.period]}`
  return v.status === 'in_progress' ? `Visita técnica em andamento: ${when}` : `Visita técnica marcada: ${when}`
}
