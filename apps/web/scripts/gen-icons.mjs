// Gera os ícones PNG do app a partir de design/logo-provisorio.png (logo enviado pelo proprietário, com o
// quadriculado de fundo removido), com o Chromium do Playwright (sem dependência nova).
// Rodar só quando o logo mudar: node scripts/gen-icons.mjs
// - favicon-32.png: aba do navegador, logo sobre fundo transparente.
// - icon-*.png: quadrado de cantos arredondados no azul-escuro da marca (#1f2a37) com o logo.
// - maskable-512.png e apple-touch-icon.png: fundo cheio e o logo dentro da zona segura, porque o sistema recorta
//   a forma (maskable: círculo de 80% do lado; iOS só arredonda os cantos).
import { chromium } from '@playwright/test'
import { mkdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const out = join(root, 'public', 'icons')
mkdirSync(out, { recursive: true })
const logo = `data:image/png;base64,${readFileSync(join(root, 'design', 'logo-provisorio.png')).toString('base64')}`

// scale: fração do lado ocupada pela largura do logo (o logo é mais largo que alto).
const icons = [
  { file: 'favicon-32.png', size: 32, scale: 1, background: 'transparent', radius: 0 },
  { file: 'icon-192.png', size: 192, scale: 0.86, background: '#1f2a37', radius: 0.22 },
  { file: 'icon-512.png', size: 512, scale: 0.86, background: '#1f2a37', radius: 0.22 },
  // Logo 1201×980: com 60% de largura a diagonal fica em ~77% do lado, dentro do círculo seguro de 80%.
  { file: 'maskable-512.png', size: 512, scale: 0.6, background: '#1f2a37', radius: 0 },
  { file: 'apple-touch-icon.png', size: 180, scale: 0.78, background: '#1f2a37', radius: 0 },
]

const browser = await chromium.launch()
try {
  for (const { file, size, scale, background, radius } of icons) {
    const page = await browser.newPage({ viewport: { width: size, height: size } })
    await page.setContent(
      `<html><body style="margin:0;background:transparent">
        <div style="width:${size}px;height:${size}px;display:grid;place-items:center;background:${background};border-radius:${radius * size}px">
          <img src="${logo}" style="width:${scale * size}px;height:auto" />
        </div>
      </body></html>`,
    )
    await page.locator('img').evaluate((img) => (img.complete ? null : new Promise((r) => (img.onload = r))))
    await page.screenshot({ path: join(out, file), omitBackground: true })
    await page.close()
    console.log('gerado', file)
  }
} finally {
  await browser.close()
}
