import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Cenário criado por cmd/seed-e2e: Alfa (Ana proprietária, Vitor vendedor) e Beta (Bruno proprietário;
// Ana é vendedora em Beta). Dados sintéticos; senha só pelo ambiente.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as {
  ownerA: string
  sellerA: string
  ownerB: string
  ritaA: string
  tenantAName: string
  tenantBName: string
}
const password = process.env.E2E_PASSWORD ?? ''

async function login(page: Page, email: string, pass = password) {
  await page.goto('/entrar')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha', { exact: true }).fill(pass)
  await page.getByRole('button', { name: 'Entrar' }).click()
}

// Toda requisição do app vai para a própria origem: sem fontes, scripts ou analytics de terceiros.
// Coleta no listener e verifica no afterEach (assert dentro do listener não falharia o teste de forma confiável).
const offOrigin = new WeakMap<Page, string[]>()
test.beforeEach(async ({ page, baseURL }) => {
  const list: string[] = []
  offOrigin.set(page, list)
  page.on('request', (req) => {
    const url = new URL(req.url())
    if (url.protocol.startsWith('http') && url.origin !== new URL(baseURL!).origin) list.push(req.url())
  })
})
test.afterEach(async ({ page }) => {
  expect(offOrigin.get(page), 'requisições para fora da origem').toEqual([])
})

test('senha errada mostra mensagem genérica e não entra', async ({ page }) => {
  await login(page, seed.sellerA, 'senha errada mas bem longa')
  await expect(page.getByTestId('login-error')).toHaveText('E-mail ou senha incorretos.')
  await expect(page).toHaveURL(/\/entrar/)
})

test('vendedor entra direto na única empresa e não vê membros', async ({ page }) => {
  await login(page, seed.sellerA)
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Membros' })).toHaveCount(0)
  await page.goto('/membros')
  await expect(page.getByTestId('no-permission')).toBeVisible()
  await expect(page.getByTestId('members-list')).toHaveCount(0)
})

test('proprietária escolhe a empresa, vê membros e troca para a outra empresa sem herdar dados', async ({ page }) => {
  await login(page, seed.ownerA)
  await expect(page.getByRole('heading', { name: 'Escolha a empresa' })).toBeVisible()
  await page.getByRole('button', { name: seed.tenantAName }).click()
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()

  await page.getByRole('link', { name: 'Membros' }).click()
  const list = page.getByTestId('members-list')
  await expect(list).toContainText('Ana Proprietária')
  await expect(list).toContainText('Vitor Vendedor')

  await page.getByRole('button', { name: 'Menu da conta' }).click()
  await page.getByRole('menuitem', { name: 'Trocar de empresa' }).click()
  await page.getByRole('button', { name: seed.tenantBName }).click()
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantBName })).toBeVisible()
  // Em Beta a Ana é vendedora: nada de membros, e nada de Alfa na tela.
  await expect(page.getByRole('link', { name: 'Membros' })).toHaveCount(0)
  await page.goto('/membros')
  await expect(page.getByTestId('no-permission')).toBeVisible()
  await expect(page.getByText('Vitor Vendedor')).toHaveCount(0)
})

test('sair encerra a sessão e protege as rotas', async ({ page }) => {
  await login(page, seed.ownerB)
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantBName })).toBeVisible()
  await page.getByRole('button', { name: 'Menu da conta' }).click()
  await page.getByRole('menuitem', { name: 'Sair' }).click()
  await expect(page).toHaveURL(/\/entrar/)
  await page.goto('/membros')
  await expect(page).toHaveURL(/\/entrar\?voltar=(%2F|\/)membros/)
})

test('entrada só pelo teclado', async ({ page }) => {
  await page.goto('/entrar')
  await page.getByLabel('E-mail').focus()
  await page.keyboard.type(seed.ownerB)
  await page.keyboard.press('Tab')
  await page.keyboard.type(password)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantBName })).toBeVisible()
})

test('nada de dado privado guardado no navegador', async ({ page, browserName }) => {
  const loginResponse = page.waitForResponse((r) => r.url().endsWith('/api/v1/auth/login'))
  await login(page, seed.ownerB)
  const setCookie = (await (await loginResponse).headerValue('set-cookie')) ?? ''
  for (const attr of ['__Host-session=', 'Secure', 'HttpOnly', 'SameSite=Lax', 'Path=/']) expect(setCookie).toContain(attr)
  expect(setCookie).not.toContain('Domain=')
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantBName })).toBeVisible()
  await page.getByRole('link', { name: 'Membros' }).click()
  await expect(page.getByTestId('members-list')).toBeVisible()
  const stored = await page.evaluate(async () => ({
    local: localStorage.length,
    sessionKeys: Object.keys(sessionStorage),
    scroll: sessionStorage.getItem('vue-router:scroll'),
    idb: (await indexedDB.databases()).length,
    caches: 'caches' in self ? (await caches.keys()).length : 0,
  }))
  // Única exceção: o vue-router guarda posições de rolagem por entrada do histórico (só números, sem dado da tela).
  expect(stored.sessionKeys.filter((k) => k !== 'vue-router:scroll')).toEqual([])
  for (const pos of Object.values(JSON.parse(stored.scroll ?? '{}') as Record<string, Record<string, unknown>>)) {
    expect(Object.values(pos).every((v) => typeof v === 'number')).toBe(true)
  }
  expect({ local: stored.local, idb: stored.idb, caches: stored.caches }).toEqual({ local: 0, idb: 0, caches: 0 })
  const cookies = await page.context().cookies()
  expect(cookies.map((c) => c.name)).toEqual(['__Host-session'])
  expect(cookies[0]).toMatchObject({ httpOnly: true, secure: true, path: '/' })
  // O WebKit para Windows relata sameSite "None" no armazenamento mesmo recebendo SameSite=Lax (conferido no cabeçalho acima).
  if (browserName !== 'webkit') expect(cookies[0]!.sameSite).toBe('Lax')
})

test('sem rolagem horizontal de 320 a 1920 px na entrada e no início', async ({ page }) => {
  const widths = [320, 360, 768, 1366, 1920]
  const check = async (where: string) => {
    for (const width of widths) {
      await page.setViewportSize({ width, height: 800 })
      const ok = await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)
      expect(ok, `${where} com ${width}px tem rolagem horizontal`).toBe(true)
    }
  }
  await page.goto('/entrar')
  await check('entrada')
  await login(page, seed.sellerA)
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await check('início')
})

test('endereço inexistente mostra 404 com caminho de volta', async ({ page }) => {
  await page.goto('/nao-existe')
  await expect(page.getByRole('heading', { name: 'Página não encontrada' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Ir para o início' })).toBeVisible()
})

// Tempo real (SSE): revogar numa aba atualiza a outra sem recarregar, e a aba da pessoa revogada perde a empresa.
// Altera o cenário compartilhado (Rita fica revogada), então roda em um projeto só.
test('revogação aparece em tempo real e tira a empresa de quem foi revogado', async ({ page, browser }, testInfo) => {
  test.skip(testInfo.project.name !== 'chromium', 'altera o cenário compartilhado')
  test.setTimeout(60_000)
  const opts = { baseURL: testInfo.project.use.baseURL, ignoreHTTPSErrors: true }
  const actorCtx = await browser.newContext(opts)
  const ritaCtx = await browser.newContext(opts)
  const actor = await actorCtx.newPage()
  const rita = await ritaCtx.newPage()

  const openMembersAsOwnerA = async (p: Page) => {
    await login(p, seed.ownerA)
    await p.getByRole('button', { name: seed.tenantAName }).click()
    await p.getByRole('link', { name: 'Membros' }).click()
    await expect(p.getByTestId('members-list')).toContainText('Rita Revogável')
  }
  await openMembersAsOwnerA(page)
  const ritaRow = page.getByRole('listitem').filter({ hasText: 'Rita Revogável' })
  await expect(ritaRow).toContainText('Ativo')

  await login(rita, seed.ritaA)
  await expect(rita.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()

  await openMembersAsOwnerA(actor)
  await actor.getByRole('listitem').filter({ hasText: 'Rita Revogável' }).getByRole('button', { name: 'Revogar acesso' }).click()
  await actor.getByRole('alertdialog').getByRole('button', { name: 'Revogar acesso' }).click()
  await expect(actor.getByRole('listitem').filter({ hasText: 'Rita Revogável' })).toContainText('Revogado')

  // A outra aba da proprietária recebe o aviso e recarrega a lista sozinha.
  await expect(ritaRow).toContainText('Revogado', { timeout: 10_000 })
  // A aba da Rita: o stream termina, o EventSource fecha, a sessão volta sem empresa → escolha de empresa.
  await expect(rita.getByRole('heading', { name: 'Escolha a empresa' })).toBeVisible({ timeout: 20_000 })
  await expect(rita.getByText('Você não tem acesso a nenhuma empresa ativa')).toBeVisible()
  await expect(rita.getByText('Vitor Vendedor')).toHaveCount(0)

  await actorCtx.close()
  await ritaCtx.close()
})
