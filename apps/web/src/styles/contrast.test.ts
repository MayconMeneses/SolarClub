import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

// Contraste WCAG 2.x medido nos tokens reais do main.css (não a olho). Texto normal ≥ 4,5:1; foco/UI ≥ 3:1.
const css = readFileSync(resolve(process.cwd(), 'src/styles/main.css'), 'utf8')

function tokens(block: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const m of block.matchAll(/--color-([a-z-]+):\s*(#[0-9a-f]{6})/gi)) out[m[1]!] = m[2]!
  return out
}
const light = tokens(css.slice(css.indexOf('@theme'), css.indexOf('@layer base')))
const dark = tokens(css.slice(css.indexOf('prefers-color-scheme: dark')))

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) =>
    c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4,
  ) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
function ratio(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p) as [number, number]
  return (x + 0.05) / (y + 0.05)
}

const textPairs: Array<[string, string]> = [
  ['ink', 'bg'], ['ink', 'surface'], ['ink', 'surface-muted'], ['ink-muted', 'bg'], ['ink-muted', 'surface'],
  ['on-primary', 'primary'], ['on-danger', 'danger'], ['accent', 'surface'], ['success', 'success-bg'], ['danger', 'danger-bg'],
  ['warning', 'warning-bg'], ['danger', 'surface'],
]
const uiPairs: Array<[string, string]> = [['focus', 'bg'], ['focus', 'surface'], ['border-strong', 'surface']]

describe.each([['claro', light], ['escuro', dark]] as const)('tema %s', (_, t) => {
  it.each(textPairs)('texto %s sobre %s ≥ 4,5:1', (fg, bg) => {
    expect(t[fg], `token ${fg}`).toBeDefined()
    expect(ratio(t[fg]!, t[bg]!)).toBeGreaterThanOrEqual(4.5)
  })
  it.each(uiPairs)('elemento de interface %s sobre %s ≥ 3:1', (fg, bg) => {
    expect(ratio(t[fg]!, t[bg]!)).toBeGreaterThanOrEqual(3)
  })
})
