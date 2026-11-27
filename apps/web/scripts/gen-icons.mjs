// Gera os ícones PNG do app a partir do desenho de public/favicon.svg, com o Chromium do Playwright
// (sem dependência nova). Rodar só quando o desenho mudar: node scripts/gen-icons.mjs
// - icon-*.png: o favicon em tamanho grande (cantos arredondados, fundo transparente).
// - maskable-512.png e apple-touch-icon.png: fundo cheio e o sol dentro da zona segura (80% central), porque o
//   sistema recorta a forma.
import { chromium } from '@playwright/test'
import { mkdirSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const out = join(resolve(dirname(fileURLToPath(import.meta.url)), '..'), 'public', 'icons')
mkdirSync(out, { recursive: true })

const sun =
  '<circle cx="16" cy="16" r="6" fill="#e0a020"/><path d="M16 4v4M16 24v4M4 16h4M24 16h4M7.5 7.5l2.8 2.8M21.7 21.7l2.8 2.8M7.5 24.5l2.8-2.8M21.7 10.3l2.8-2.8" stroke="#e0a020" stroke-width="2" stroke-linecap="round"/>'
const rounded = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="#1f2a37"/>${sun}</svg>`
// Sol reduzido a 62% e centralizado: cabe no círculo da zona segura.
const fullBleed = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" fill="#1f2a37"/><g transform="translate(6.08 6.08) scale(0.62)">${sun}</g></svg>`

const icons = [
  { file: 'icon-192.png', size: 192, svg: rounded },
  { file: 'icon-512.png', size: 512, svg: rounded },
  { file: 'maskable-512.png', size: 512, svg: fullBleed },
  { file: 'apple-touch-icon.png', size: 180, svg: fullBleed },
]

const browser = await chromium.launch()
try {
  for (const { file, size, svg } of icons) {
    const page = await browser.newPage({ viewport: { width: size, height: size } })
    await page.setContent(
      `<html><body style="margin:0;background:transparent">${svg.replace('<svg ', `<svg width="${size}" height="${size}" `)}</body></html>`,
    )
    await page.screenshot({ path: join(out, file), omitBackground: true })
    await page.close()
    console.log('gerado', file)
  }
} finally {
  await browser.close()
}
