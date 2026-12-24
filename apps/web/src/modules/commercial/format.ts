// Formatação e leitura de valores do comercial (ADR 0011 H9): dinheiro sempre em centavos inteiros, nunca float.

const brl = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })

export function formatCents(cents: number | null | undefined): string {
  return cents == null ? '—' : brl.format(cents / 100)
}

/** Lê "1.234,56", "1234,5", "1234" ou "R$ 10,00" como centavos. Vazio → null; inválido → undefined. */
export function parseMoney(input: string): number | null | undefined {
  const s = input.replace(/R\$/g, '').replace(/\s/g, '')
  if (s === '') return null
  if (!/^\d{1,3}(\.\d{3})*(,\d{1,2})?$|^\d+(,\d{1,2})?$/.test(s)) return undefined
  const [whole, frac = ''] = s.replace(/\./g, '').split(',')
  const cents = Number(whole) * 100 + Number((frac + '00').slice(0, 2))
  return Number.isSafeInteger(cents) ? cents : undefined
}

/** Centavos para o campo de edição ("1234,50"). */
export function centsToInput(cents: number | null | undefined): string {
  if (cents == null) return ''
  return `${Math.trunc(cents / 100)},${String(cents % 100).padStart(2, '0')}`
}

/** Quantidade digitada com vírgula ou ponto → formato do contrato ("2.5"). Inválida → undefined. */
export function parseQuantity(input: string): string | undefined {
  const s = input.trim().replace(',', '.')
  return /^\d{1,11}(\.\d{1,3})?$/.test(s) && Number(s) > 0 ? s : undefined
}

/** Quantidade do servidor ("2.500") para exibir ("2,5"). */
export function formatQuantity(q: string): string {
  return q.replace(/\.?0+$/, '').replace('.', ',')
}

/** Data ISO (AAAA-MM-DD) para exibir (DD/MM/AAAA), sem passar por fuso horário. */
export function formatDate(iso: string | null | undefined): string {
  if (!iso) return '—'
  const [y, m, d] = iso.slice(0, 10).split('-')
  return `${d}/${m}/${y}`
}

/** Dia de um instante, no fuso de quem lê (o dia em UTC pode ser o seguinte). */
export function formatDay(iso: string): string {
  return new Date(iso).toLocaleDateString('pt-BR')
}

export function formatDateTime(iso: string): string {
  return new Date(iso).toLocaleString('pt-BR', { dateStyle: 'short', timeStyle: 'short' })
}

export const stageLabel = {
  lead: 'Lead',
  qualified: 'Qualificada',
  proposal: 'Proposta',
  negotiation: 'Negociação',
  won: 'Ganha',
  lost: 'Perdida',
} as const

export const versionStatusLabel = { draft: 'Rascunho', sent: 'Enviada', accepted: 'Aceita' } as const

export const activityKindLabel = {
  note: 'Anotação',
  call: 'Ligação',
  meeting: 'Reunião',
  visit: 'Visita',
  message: 'Mensagem',
} as const
