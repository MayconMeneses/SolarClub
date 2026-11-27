import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Caminho comercial provisório (ADR 0011): cliente → lead → proposta → envio → aceite → projeto, pela tela, com o
// vendedor Vitor (empresa Alfa, escopo "self"). Gate do Release 1 parcial: versão, itens e valores; documentos
// ficam fora desta fase.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as {
  ownerA: string
  sellerA: string
  tenantAName: string
}
const password = process.env.E2E_PASSWORD ?? ''

async function login(page: Page, email: string) {
  await page.goto('/entrar')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Entrar' }).click()
}

// axe nas telas novas, claro e escuro; WebKit só com E2E_AXE_ALL=1 (mesmo motivo do a11y.spec.ts).
async function axe(page: Page, where: string, projectName: string) {
  if (!process.env.E2E_AXE_ALL && projectName === 'webkit') return
  for (const scheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: scheme })
    const result = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
    const summary = result.violations.map((v) => `${v.id} (${v.impact}): ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)
    expect(summary, `acessibilidade em ${where} (${scheme})`).toEqual([])
  }
  await page.emulateMedia({ colorScheme: 'light' })
}

// Sem rolagem horizontal da página; em falha, diz quais elementos passam da largura (fora de áreas com rolagem própria).
async function noHorizontalScroll(page: Page, where: string) {
  const wide = await page.evaluate(() => {
    const max = document.documentElement.clientWidth
    if (document.documentElement.scrollWidth <= max) return []
    return [...document.body.querySelectorAll('*')]
      .filter((el) => el.getBoundingClientRect().right > max + 1 && !el.parentElement?.closest('.overflow-x-auto'))
      .slice(0, 5)
      .map((el) => `${el.tagName.toLowerCase()}.${String(el.className).slice(0, 80)} → ${Math.round(el.getBoundingClientRect().right)}px`)
  })
  expect(wide, `rolagem horizontal em ${where}`).toEqual([])
}

// Item 16 do checklist: no Chromium desktop, varre 320, 768, 1366 e 1920 px; nos demais projetos, a largura deles.
async function widths(page: Page, where: string, projectName: string) {
  if (projectName !== 'chromium') return noHorizontalScroll(page, where)
  const original = page.viewportSize()
  for (const width of [320, 768, 1366, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    await noHorizontalScroll(page, `${where} a ${width} px`)
  }
  if (original) await page.setViewportSize(original)
}

function isoInDays(days: number): string {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return d.toISOString().slice(0, 10)
}

test('venda aceita vira projeto com a mesma versão, itens e valores', async ({ page, browser }, testInfo) => {
  // Firefox e WebKit para Windows são bem mais lentos sob carga (medido: 88 s no Firefox com 4 em paralelo).
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 180_000 : 90_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  await login(page, seed.sellerA)
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()

  await page.getByRole('link', { name: 'Clientes' }).click()
  await expect(page.getByRole('heading', { name: 'Clientes' })).toBeVisible()
  await axe(page, 'clientes', testInfo.project.name)
  await page.getByLabel('Nome do cliente').fill(`Cliente E2E ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Cliente E2E ${tag}` })).toBeVisible()

  await page.getByLabel('Nome do contato').fill('Contato Sintético')
  await page.getByLabel('E-mail (opcional)').fill('contato@exemplo.test')
  await page.getByRole('button', { name: 'Adicionar contato' }).click()
  await expect(page.getByTestId('contacts-list')).toContainText('Contato Sintético')
  await axe(page, 'cliente', testInfo.project.name)
  await widths(page, 'cliente', testInfo.project.name)

  await page.getByLabel('Título do lead').fill(`Usina E2E ${tag}`)
  await page.getByLabel('Valor estimado (R$, opcional)').fill('35.000,00')
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Usina E2E ${tag}` })).toBeVisible()
  await expect(page.getByTestId('opportunity-stage')).toHaveText('Lead')
  await expect(page.getByLabel('Responsável')).toHaveCount(0) // vendedor não escolhe responsável (H7)

  await page.getByLabel('O que aconteceu').fill('Primeira visita técnica combinada')
  await page.getByRole('button', { name: 'Registrar atividade' }).click()
  await expect(page.getByTestId('activities-list')).toContainText('Primeira visita técnica combinada')
  await axe(page, 'oportunidade', testInfo.project.name)
  await widths(page, 'oportunidade', testInfo.project.name)

  await page.getByLabel('Título da nova proposta').fill('Proposta E2E')
  await page.getByRole('button', { name: 'Criar proposta' }).click()
  await expect(page.getByRole('heading', { level: 1, name: /^P-\d{6,} · Proposta E2E$/ })).toBeVisible()

  // Rascunho: dois itens; 2,5 × R$ 1,99 = R$ 4,975 → R$ 4,98 (arredondamento do servidor, H9).
  await page.getByRole('button', { name: 'Adicionar item' }).click()
  await page.getByRole('button', { name: 'Adicionar item' }).click()
  await page.getByLabel('Descrição do item 1').fill('Kit 8 kWp')
  await page.getByLabel('Quantidade do item 1').fill('1')
  await page.getByLabel('Unidade do item 1').fill('kit')
  await page.getByLabel('Preço unitário do item 1').fill('32.000,00')
  await page.getByLabel('Descrição do item 2').fill('Instalação')
  await page.getByLabel('Quantidade do item 2').fill('2,5')
  await page.getByLabel('Unidade do item 2').fill('dia')
  await page.getByLabel('Preço unitário do item 2').fill('1,99')
  // Caminho de erro: sem validade o envio nem chega a pedir confirmação e a mensagem fica na tela.
  await page.getByRole('button', { name: 'Enviar versão' }).click()
  await expect(page.getByText('Informe até quando a proposta vale antes de enviar.')).toBeVisible()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await page.getByLabel('Válida até').fill(isoInDays(15))
  await expect(page.getByTestId('draft-total')).toHaveText(/32\.004,98/)
  await axe(page, 'rascunho de proposta', testInfo.project.name)
  await widths(page, 'rascunho de proposta', testInfo.project.name)
  await page.getByRole('button', { name: 'Salvar rascunho' }).click()
  await expect(page.getByRole('button', { name: /Versão 1 · Rascunho · R\$\s32\.004,98/ })).toBeVisible()

  await page.getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Enviar versão' }).click()
  await expect(page.getByTestId('version-status')).toHaveText('Enviada')
  await expect(page.getByTestId('version-total')).toHaveText(/32\.004,98/)
  // Versão enviada não tem campos de edição.
  await expect(page.getByLabel('Descrição do item 1')).toHaveCount(0)

  await page.getByRole('button', { name: 'Registrar aceite do cliente' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Registrar aceite' }).click()
  await expect(page.getByTestId('project-title')).toHaveText(new RegExp(`^PRJ-\\d{6,} · Usina E2E ${tag}$`))
  await expect(page.getByTestId('project-total')).toHaveText(/32\.004,98/)
  const items = page.getByTestId('project-items').getByRole('row')
  await expect(items).toHaveCount(2)
  await expect(items.nth(0)).toContainText('Kit 8 kWp')
  await expect(items.nth(0)).toContainText('32.000,00')
  await expect(items.nth(1)).toContainText('Instalação')
  await expect(items.nth(1)).toContainText('2,5')
  await expect(items.nth(1)).toContainText('4,98')
  await axe(page, 'projeto', testInfo.project.name)
  await widths(page, 'projeto', testInfo.project.name)

  // Nada de dado comercial guardado no navegador. Única exceção, a mesma do app.spec.ts: o vue-router guarda
  // posições de rolagem por entrada do histórico (só números; a chave tem o caminho, com IDs e sem nomes).
  const storage = await page.evaluate(async () => ({
    local: localStorage.length,
    sessionKeys: Object.keys(sessionStorage),
    scroll: sessionStorage.getItem('vue-router:scroll'),
    idb: (await indexedDB.databases()).length,
  }))
  expect(storage.sessionKeys.filter((k) => k !== 'vue-router:scroll')).toEqual([])
  for (const pos of Object.values(JSON.parse(storage.scroll ?? '{}') as Record<string, Record<string, unknown>>)) {
    expect(Object.values(pos).every((v) => typeof v === 'number')).toBe(true)
  }
  expect(storage.scroll ?? '').not.toContain(tag)
  expect({ local: storage.local, idb: storage.idb }).toEqual({ local: 0, idb: 0 })

  // A oportunidade ficou ganha e a proprietária vê o projeto na empresa inteira.
  await page.getByRole('link', { name: 'Oportunidades' }).click()
  await page.getByRole('link', { name: new RegExp(`Usina E2E ${tag}`) }).click()
  await expect(page.getByTestId('opportunity-stage')).toHaveText('Ganha')

  const ctx = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: testInfo.project.use.baseURL })
  const owner = await ctx.newPage()
  await login(owner, seed.ownerA)
  await owner.getByRole('button', { name: seed.tenantAName }).click()
  await owner.getByRole('link', { name: 'Projetos' }).click()
  await expect(owner.getByTestId('projects-list')).toContainText(`Usina E2E ${tag}`)
  // A proprietária (escopo de empresa) vê o seletor de responsável; o vendedor não (conferido no início).
  await owner.getByRole('link', { name: 'Oportunidades' }).click()
  await owner.getByRole('link', { name: new RegExp(`Usina E2E ${tag}`) }).click()
  await expect(owner.getByTestId('opportunity-stage')).toHaveText('Ganha')
  await ctx.close()
})

test('proprietária transfere o lead para o vendedor pelo seletor de responsável', async ({ page }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 120_000 : 60_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  await login(page, seed.ownerA)
  await page.getByRole('button', { name: seed.tenantAName }).click()
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Cliente Transferência ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Título do lead').fill(`Lead Transferência ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Lead Transferência ${tag}` })).toBeVisible()
  await page.getByLabel('Responsável').selectOption({ label: 'Vitor Vendedor' })
  await page.getByRole('button', { name: 'Salvar alterações' }).click()
  await expect(page.getByText('Responsável: Vitor Vendedor')).toBeVisible()
})
