import { expect, test, type BrowserContext, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Cenário criado por cmd/seed-e2e: Alfa (Ana proprietária, Vitor vendedor) e Beta (Bruno proprietário;
// Ana é vendedora em Beta). Dados sintéticos; senha só pelo ambiente.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as {
  ownerA: string
  sellerA: string
  ownerB: string
  rita: Record<string, string>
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

// Toda requisição do app vai para a própria origem (sem fontes, scripts ou analytics de terceiros) e nenhuma
// página viola a CSP do servidor. Coleta por contexto (cobre abas extras e o service worker) e verifica no
// afterEach (assert dentro do listener não falharia o teste de forma confiável). Contextos criados no teste
// entram com watchContext.
let offOrigin: string[] = []
let cspViolations: string[] = []
async function watchContext(ctx: BrowserContext, baseURL: string) {
  const origin = new URL(baseURL).origin
  ctx.on('request', (req) => {
    const url = new URL(req.url())
    if (url.protocol.startsWith('http') && url.origin !== origin) offOrigin.push(req.url())
  })
  ctx.on('console', (msg) => {
    if (msg.text().startsWith('CSP-VIOLATION')) cspViolations.push(msg.text())
  })
  await ctx.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (e) =>
      console.error(`CSP-VIOLATION ${e.effectiveDirective} ${e.blockedURI} em ${e.sourceFile}:${e.lineNumber}`),
    )
  })
}
test.beforeEach(async ({ context, baseURL }) => {
  offOrigin = []
  cspViolations = []
  await watchContext(context, baseURL!)
})
test.afterEach(() => {
  expect(offOrigin, 'requisições para fora da origem').toEqual([])
  expect(cspViolations, 'violações de CSP').toEqual([])
})

// O Cache Storage só pode ter arquivos públicos listados no build (sw.js), nunca respostas da API.
async function publicCacheProblems(page: Page): Promise<string[]> {
  const precache = await page.evaluate(async () => {
    const src = await (await fetch('/sw.js')).text()
    return JSON.parse(/const PRECACHE = (\[.*?\])/.exec(src)?.[1] ?? '[]') as string[]
  })
  const entries = await page.evaluate(async () => {
    const out: string[] = []
    for (const name of await caches.keys()) for (const req of await (await caches.open(name)).keys()) out.push(`${name} ${req.url}`)
    return out
  })
  const origin = new URL(page.url()).origin
  return entries.filter((e) => {
    const [name, url] = e.split(' ') as [string, string]
    const u = new URL(url)
    return !name.startsWith('solar-public-') || u.origin !== origin || u.pathname.startsWith('/api') || !precache.includes(u.pathname)
  })
}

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
  }))
  // Única exceção: o vue-router guarda posições de rolagem por entrada do histórico (só números, sem dado da tela).
  expect(stored.sessionKeys.filter((k) => k !== 'vue-router:scroll')).toEqual([])
  for (const pos of Object.values(JSON.parse(stored.scroll ?? '{}') as Record<string, Record<string, unknown>>)) {
    expect(Object.values(pos).every((v) => typeof v === 'number')).toBe(true)
  }
  expect({ local: stored.local, idb: stored.idb }).toEqual({ local: 0, idb: 0 })
  expect(await publicCacheProblems(page), 'Cache Storage com algo além dos arquivos públicos do build').toEqual([])
  const cookies = await page.context().cookies()
  expect(cookies.map((c) => c.name)).toEqual(['__Host-session'])
  expect(cookies[0]).toMatchObject({ httpOnly: true, secure: true, path: '/' })
  // O WebKit para Windows relata sameSite "None" no armazenamento mesmo recebendo SameSite=Lax (conferido no cabeçalho acima).
  if (browserName !== 'webkit') expect(cookies[0]?.sameSite).toBe('Lax')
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
// Cada projeto do Playwright revoga a sua própria Rita (cmd/seed-e2e), então roda em todos sem disputar o cenário.
test('revogação aparece em tempo real e tira a empresa de quem foi revogado', async ({ page, browser }, testInfo) => {
  // Três sessões e três logins; no WebKit para Windows o teste isolado levou 44 s.
  test.setTimeout(120_000)
  const project = testInfo.project.name
  const ritaEmail = seed.rita[project]
  if (!ritaEmail) throw new Error(`seed sem Rita para o projeto ${project}`)
  const ritaName = `Rita Revogável ${project}`
  const baseURL = testInfo.project.use.baseURL!
  // Mesmo aparelho do projeto (celular continua celular nas abas extras).
  const { viewport, userAgent, deviceScaleFactor, isMobile, hasTouch } = testInfo.project.use
  const opts = { viewport, userAgent, deviceScaleFactor, isMobile, hasTouch, baseURL, ignoreHTTPSErrors: true }
  const actorCtx = await browser.newContext(opts)
  const ritaCtx = await browser.newContext(opts)
  await watchContext(actorCtx, baseURL)
  await watchContext(ritaCtx, baseURL)
  const actor = await actorCtx.newPage()
  const rita = await ritaCtx.newPage()

  const openMembersAsOwnerA = async (p: Page) => {
    await login(p, seed.ownerA)
    await p.getByRole('button', { name: seed.tenantAName }).click()
    await p.getByRole('link', { name: 'Membros' }).click()
    await expect(p.getByTestId('members-list')).toContainText(ritaName)
  }
  await openMembersAsOwnerA(page)
  const ritaRow = page.getByRole('listitem').filter({ hasText: ritaName })
  await expect(ritaRow).toContainText('Ativo')

  await login(rita, ritaEmail)
  await expect(rita.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()

  await openMembersAsOwnerA(actor)
  await actor.getByRole('listitem').filter({ hasText: ritaName }).getByRole('button', { name: 'Revogar acesso' }).click()
  await actor.getByRole('alertdialog').getByRole('button', { name: 'Revogar acesso' }).click()
  await expect(actor.getByRole('listitem').filter({ hasText: ritaName })).toContainText('Revogado')

  // A outra aba da proprietária recebe o aviso e recarrega a lista sozinha.
  await expect(ritaRow).toContainText('Revogado', { timeout: 10_000 })
  // A aba da Rita: o servidor manda session.changed e fecha o stream; a sessão volta sem empresa → escolha de empresa.
  await expect(rita.getByRole('heading', { name: 'Escolha a empresa' })).toBeVisible({ timeout: 20_000 })
  await expect(rita.getByText('Você não tem acesso a nenhuma empresa ativa')).toBeVisible()
  await expect(rita.getByText('Vitor Vendedor')).toHaveCount(0)

  await actorCtx.close()
  await ritaCtx.close()
})

test('servidor envia CSP e cabeçalhos de segurança', async ({ page }) => {
  const res = await page.goto('/entrar')
  const headers = res!.headers()
  expect(headers['content-security-policy']).toContain("script-src 'self'")
  expect(headers['content-security-policy']).not.toContain('unsafe-inline')
  expect(headers['content-security-policy']).toContain("frame-ancestors 'none'")
  expect(headers['x-content-type-options']).toBe('nosniff')
})

// PWA online-first (ADR 0010): o worker guarda só arquivos públicos, não toca na API e, sem rede, mostra a
// página offline estática (nunca uma tela guardada da aplicação).
test('PWA: manifesto, worker só com arquivos públicos, API fora do worker e página offline', async ({ page, context, browserName }) => {
  const manifest = (await (await page.request.get('/manifest.webmanifest')).json()) as { icons: { src: string }[] }
  for (const icon of manifest.icons) expect((await page.request.get(icon.src)).status(), icon.src).toBe(200)

  const apiFromWorker: string[] = []
  page.on('response', (r) => {
    if (new URL(r.url()).pathname.startsWith('/api/') && r.fromServiceWorker()) apiFromWorker.push(r.url())
  })
  await login(page, seed.ownerB)
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantBName })).toBeVisible()
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready
  })
  // Recarrega já controlada pelo worker e visita membros: as chamadas de API continuam indo para a rede.
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantBName })).toBeVisible()
  expect(await page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true)
  await page.getByRole('link', { name: 'Membros' }).click()
  await expect(page.getByTestId('members-list')).toBeVisible()
  expect(apiFromWorker, 'respostas da API servidas pelo worker').toEqual([])
  expect(await publicCacheProblems(page)).toEqual([])

  // O modo offline do Playwright nem sempre vale para as requisições do próprio worker no Chromium (trace: a
  // navegação offline voltava 200, vinda da rede). Além do modo offline, a rota derruba a navegação, inclusive a
  // que o worker faz, como faria uma rede caída. Só no Chromium: no Firefox e no WebKit a rota aborta a própria
  // navegação da página e o modo offline já vale para o worker.
  if (browserName === 'chromium') {
    await context.route((url) => url.pathname === '/membros', (route) => route.abort('internetdisconnected'))
  }
  await context.setOffline(true)
  try {
    await page.goto('/membros')
    // O modo offline do Firefox no Playwright serve a página pelo cache HTTP do navegador, sem passar pelo worker
    // (abre o index.html público; a API manda no-store, então nenhum dado volta). Lá só vale a 2ª checagem.
    if (browserName !== 'firefox') await expect(page.getByRole('heading', { name: 'Sem conexão' })).toBeVisible()
    await expect(page.getByText(seed.tenantBName)).toHaveCount(0)
  } finally {
    await context.setOffline(false)
    await context.unrouteAll()
  }
})
