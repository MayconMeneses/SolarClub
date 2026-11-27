import { expect, test } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Capturas para revisão visual (skill sem-cara-de-ia): 360 e 1366 px, claro e escuro. Só roda com E2E_SCREENS=1.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as { sellerA: string; tenantAName: string }
test.skip(!process.env.E2E_SCREENS, 'capturas só sob demanda')

for (const scheme of ['light', 'dark'] as const) {
  for (const width of [360, 1366]) {
    test(`capturas ${scheme} ${width}px`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme })
      await page.setViewportSize({ width, height: width === 360 ? 780 : 860 })
      await page.goto('/entrar')
      await expect(page.getByRole('heading', { name: 'Entrar' })).toBeVisible()
      await page.screenshot({ path: `screens/entrar-${scheme}-${width}.png`, fullPage: true })
      await page.getByLabel('E-mail').fill(seed.sellerA)
      await page.getByLabel('Senha', { exact: true }).fill(process.env.E2E_PASSWORD ?? '')
      await page.getByRole('button', { name: 'Entrar' }).click()
      await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
      await page.screenshot({ path: `screens/inicio-${scheme}-${width}.png`, fullPage: true })
    })
  }
}
