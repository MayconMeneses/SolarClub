/** Média de avaliação com uma casa e vírgula decimal (ADR 0041). */
export function formatAverage(value: number | null | undefined): string {
  if (value === null || value === undefined) return '—'
  return value.toLocaleString('pt-BR', { minimumFractionDigits: 1, maximumFractionDigits: 1 })
}
