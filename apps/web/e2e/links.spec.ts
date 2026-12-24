import { expect, test } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Checklist dos 20 itens, item 19 (links quebrados): varre os links das telas autenticadas a partir do menu, segue
// cada link interno (até um limite) e exige que nenhum caia na página 404. Também exige zero links externos, fora os
// três destinos do ADR 0049 (ligar, escrever e abrir o endereço no mapa). Rodar num navegador basta: o destino do link não muda com ele.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as { ownerA: string; tenantAName: string }
const password = process.env.E2E_PASSWORD ?? ''
const LIMIT = 60
const contact = /^(tel:[+\d]+|mailto:[^?]+@[^?]+|https:\/\/www\.google\.com\/maps\/search\/\?api=1&query=[^&]+)$/

test('nenhum link interno quebrado e nenhum link externo nas telas autenticadas', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'chromium', 'destino dos links não depende do navegador')
  test.setTimeout(180_000)
  await page.goto('/entrar')
  await page.getByLabel('E-mail').fill(seed.ownerA)
  await page.getByLabel('Senha', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Entrar' }).click()
  await page.getByRole('button', { name: seed.tenantAName }).click()
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()

  const origin = new URL(page.url()).origin
  const queue: string[] = ['/']
  const seen = new Set<string>()
  const broken: string[] = []
  const external = new Set<string>()
  while (queue.length && seen.size < LIMIT) {
    const path = queue.shift()!
    if (seen.has(path)) continue
    seen.add(path)
    await page.goto(path)
    await page.getByRole('heading', { level: 1 }).first().waitFor()
    if (await page.getByRole('heading', { name: 'Página não encontrada' }).count()) {
      broken.push(path)
      continue
    }
    // Link de download (ex.: exportação, ADR 0028) não é tela: confere pela resposta, sem navegar.
    const downloads = await page.locator('a[href][data-download]').evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href))
    for (const href of downloads) {
      const res = await page.request.get(href)
      if (!res.ok()) broken.push(`${href} (${res.status()})`)
      seen.add(new URL(href).pathname)
    }
    const hrefs = await page.locator('a[href]:not([data-download])').evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href))
    for (const href of hrefs) {
      const u = new URL(href)
      if (u.origin !== origin) {
        if (!contact.test(href)) external.add(href)
        continue
      }
      const next = u.pathname + u.search
      if (!seen.has(next) && !queue.includes(next)) queue.push(next)
    }
  }
  testInfo.annotations.push({ type: 'páginas visitadas', description: String(seen.size) })
  expect(seen.size, 'a varredura deveria passar por várias telas').toBeGreaterThan(5)
  expect(broken, 'links internos que caem na página 404').toEqual([])
  expect([...external], 'links externos nas telas autenticadas').toEqual([])
})
