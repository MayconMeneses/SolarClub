import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Portal do cliente (ADR 0031), pela tela: a proprietária gera o convite e publica um documento verificado; o
// cliente cria o acesso pelo link, entra, vê só o que é dele e baixa; o link não serve de novo; tirar do portal
// some na hora. Dados sintéticos.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as { ownerA: string; tenantAName: string }
const password = process.env.E2E_PASSWORD ?? ''
const customerPassword = 'frase longa do portal do cliente'

async function login(page: Page, email: string, pass = password) {
  await page.goto('/entrar')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha', { exact: true }).fill(pass)
  await page.getByRole('button', { name: 'Entrar' }).click()
}

// Mesmo critério do commercial.spec.ts: axe claro e escuro, fora do WebKit e do Firefox (ver a11y.spec.ts).
async function axe(page: Page, where: string, projectName: string) {
  if (!['chromium', 'mobile'].includes(projectName)) return
  for (const scheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: scheme })
    const result = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
    const summary = result.violations.map((v) => `${v.id} (${v.impact}): ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)
    expect(summary, `acessibilidade em ${where} (${scheme})`).toEqual([])
  }
  await page.emulateMedia({ colorScheme: 'light' })
}

async function noHorizontalScroll(page: Page, where: string) {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)
  expect(wide, `rolagem horizontal em ${where}`).toBe(false)
}

// Nada do navegador pode guardar dado privado nem o token do convite. Única exceção do projeto (app.spec.ts): o
// vue-router guarda posições de rolagem em 'vue-router:scroll'.
async function storedInBrowser(page: Page) {
  return page.evaluate(async () => ({
    local: localStorage.length,
    session: Object.keys(sessionStorage).filter((k) => k !== 'vue-router:scroll'),
    raw: Object.keys(sessionStorage).map((k) => k + '=' + sessionStorage.getItem(k)).join(';'),
    idb: (await indexedDB.databases()).length,
  }))
}

async function redeem(page: Page, url: string, email: string) {
  await page.goto(url)
  await page.getByLabel('Seu nome').fill('Carla Cliente')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha (de 15 a 128 caracteres)').fill(customerPassword)
  await page.getByRole('button', { name: 'Criar acesso' }).click()
}

test('portal: convite, resgate, documento publicado, isolamento e retirada', async ({ page, browser }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 180_000 : 90_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  const customerName = `Cliente Portal ${tag}`
  const customerEmail = `portal-${tag}@exemplo.test`

  // A proprietária Ana tem duas empresas: escolhe a Alfa.
  await login(page, seed.ownerA)
  await page.getByRole('button', { name: seed.tenantAName }).click()
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(customerName)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await expect(page.getByRole('heading', { level: 1, name: customerName })).toBeVisible()

  await page.getByRole('button', { name: 'Gerar link de convite' }).click()
  const inviteUrl = await page.getByLabel('Link de convite').inputValue()
  expect(inviteUrl).toMatch(/\/convite#[A-Za-z0-9_-]{20,}$/)
  await expect(page.getByTestId('portal-invites').getByTestId('portal-invite-pending')).toHaveCount(1)
  await axe(page, 'cliente com convite', testInfo.project.name)

  // Documento verificado e publicado no portal.
  await page.getByLabel('Título do lead').fill(`Lead Portal ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  const pdf = Buffer.from(`%PDF-1.4\n% contrato sintetico ${tag}\n%%EOF\n`)
  await page.getByLabel('Arquivo (PDF, JPG ou PNG, até 20 MB)').setInputFiles({ name: `contrato-${tag}.pdf`, mimeType: 'application/pdf', buffer: pdf })
  await page.getByRole('button', { name: 'Enviar documento' }).click()
  const list = page.getByTestId('documents-list')
  await expect(list.getByTestId('document-status-verified')).toBeVisible({ timeout: 30_000 })
  await list.getByRole('button', { name: `Publicar no portal: contrato-${tag}.pdf` }).click()
  await expect(list.getByTestId('document-published')).toBeVisible()

  // O cliente, em outro navegador (sem a sessão da proprietária).
  const custCtx = await browser.newContext()
  const cust = await custCtx.newPage()
  await redeem(cust, inviteUrl, customerEmail)
  await expect(cust.getByTestId('redeem-done')).toBeVisible()
  // O token sai da barra de endereço.
  expect(new URL(cust.url()).hash).toBe('')
  const afterRedeem = await storedInBrowser(cust)
  expect(afterRedeem.raw).not.toContain(inviteUrl.split('#')[1])
  expect({ ...afterRedeem, raw: '' }).toEqual({ local: 0, session: [], raw: '', idb: 0 })
  await axe(cust, 'convite resgatado', testInfo.project.name)

  await cust.getByRole('link', { name: 'Entrar' }).click()
  await login(cust, customerEmail, customerPassword)
  await expect(cust).toHaveURL(/\/portal$/)
  await expect(cust.getByTestId('portal-customer')).toHaveText(customerName)
  const docs = cust.getByTestId('portal-documents')
  await expect(docs.getByText(`contrato-${tag}.pdf`)).toBeVisible()
  await expect(docs.locator('li')).toHaveCount(1)
  await axe(cust, 'portal do cliente', testInfo.project.name)
  await noHorizontalScroll(cust, 'portal do cliente')

  const download = cust.waitForEvent('download')
  await docs.getByRole('button', { name: `Baixar contrato-${tag}.pdf` }).click()
  const file = await download
  expect(file.suggestedFilename()).toBe(`contrato-${tag}.pdf`)
  expect(readFileSync(await file.path()).equals(pdf)).toBe(true)

  // Tela da equipe não abre para a conta de portal; o servidor também recusa.
  await cust.goto('/clientes')
  await expect(cust).toHaveURL(/\/portal$/)
  const staffApi = await cust.request.get('/api/v1/customers')
  expect(staffApi.status()).toBe(403)
  const stored = await storedInBrowser(cust)
  expect(stored.raw).not.toContain(inviteUrl.split('#')[1])
  expect({ ...stored, raw: '' }).toEqual({ local: 0, session: [], raw: '', idb: 0 })

  // O mesmo link não serve de novo.
  const otherCtx = await browser.newContext()
  const other = await otherCtx.newPage()
  await redeem(other, inviteUrl, `outra-${tag}@exemplo.test`)
  await expect(other.getByTestId('redeem-error')).toContainText('não vale mais')
  await otherCtx.close()

  // A proprietária tira do portal: some para o cliente na hora.
  await list.getByRole('button', { name: `Tirar do portal: contrato-${tag}.pdf` }).click()
  await expect(list.getByTestId('document-published')).toHaveCount(0)
  await cust.reload()
  await expect(cust.getByText('A empresa ainda não compartilhou documentos com você.')).toBeVisible()

  // E vê a conta criada no cliente (link da oportunidade para o cliente; a lista de clientes é paginada).
  await page.getByRole('link', { name: customerName, exact: true }).click()
  await expect(page.getByTestId('portal-accounts')).toContainText(customerEmail)
  await expect(page.getByTestId('portal-invites').getByTestId('portal-invite-redeemed')).toHaveCount(1)
  await custCtx.close()
})
