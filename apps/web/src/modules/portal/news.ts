import { formatDate } from '@/modules/commercial/format'
import { periodLabel } from '@/modules/installations/labels'
import type { components } from '@/shared/api/schema'

type News = components['schemas']['PortalTicketNews']

const text: Record<News['kind'], string> = {
  message: 'Resposta nova da empresa',
  photo: 'Foto nova da empresa',
  visit_scheduled: 'Visita marcada',
  visit_changed: 'Visita remarcada',
  visit_cancelled: 'Visita cancelada',
  resolved: 'Chamado resolvido',
}

/** Novidade do chamado como o cliente lê (ADR 0044). Na visita, a data e o período são os de agora. */
export function newsText(n: News): string {
  return n.visit ? `${text[n.kind]}: ${formatDate(n.visit.scheduled_date)} · ${periodLabel[n.visit.period]}` : text[n.kind]
}

/** Até onde a tela mostrou: a última novidade da lista (a API manda da mais antiga para a mais nova). */
export function seenUpTo(t: { news: News[]; created_at: string }): string {
  return t.news[t.news.length - 1]?.happened_at ?? t.created_at
}
