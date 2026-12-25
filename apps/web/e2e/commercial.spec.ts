import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { reveal } from './reveal'

// Caminho comercial provisório (ADR 0011): cliente → lead → proposta → envio → aceite → projeto, pela tela, com o
// vendedor Vitor (empresa Alfa, escopo "self"). Gate do Release 1 parcial: versão, itens e valores; documentos
// ficam fora desta fase.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as {
  ownerA: string
  sellerA: string
  engineerA: string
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
// Firefox: o navegador de teste cai ("Page crashed") quando o axe roda de novo depois de navegação dentro do app
// (ver a11y.spec.ts). Lá a análise é feita numa aba nova do mesmo contexto, aberta no mesmo endereço e já
// carregada; a aba do teste segue intacta. O que fica fora: estado ainda não salvo da tela (ex.: rascunho).
async function axe(page: Page, where: string, projectName: string) {
  if (!process.env.E2E_AXE_ALL && projectName === 'webkit') return
  const target = projectName === 'firefox' ? await page.context().newPage() : page
  if (target !== page) {
    await target.goto(page.url())
    // Não usar 'networkidle': o stream de tempo real (SSE) fica sempre aberto. Espera o título da tela.
    await target.getByRole('heading', { level: 1 }).first().waitFor()
  }
  for (const scheme of ['light', 'dark'] as const) {
    await target.emulateMedia({ colorScheme: scheme })
    const result = await new AxeBuilder({ page: target }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
    const summary = result.violations.map((v) => `${v.id} (${v.impact}): ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)
    expect(summary, `acessibilidade em ${where} (${scheme})`).toEqual([])
  }
  if (target !== page) await target.close()
  else await page.emulateMedia({ colorScheme: 'light' })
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

// Vendedor faz cliente → lead → proposta → aceite; devolve o endereço do projeto criado.
async function sellProject(page: Page, name: string, tag: string): Promise<string> {
  await login(page, seed.sellerA)
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Cliente ${name} ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Título do lead').fill(`Obra ${name} ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await page.getByLabel('Título da nova proposta').fill('Proposta')
  await page.getByRole('button', { name: 'Criar proposta' }).click()
  await page.getByRole('button', { name: 'Adicionar item' }).click()
  await page.getByLabel('Descrição do item 1').fill('Kit solar')
  await page.getByLabel('Quantidade do item 1').fill('1')
  await page.getByLabel('Unidade do item 1').fill('un')
  await page.getByLabel('Preço unitário do item 1').fill('9.000,00')
  await page.getByLabel('Válida até').fill(isoInDays(10))
  await page.getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('button', { name: 'Registrar aceite do cliente' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Registrar aceite' }).click()
  await expect(page.getByTestId('project-title')).toBeVisible()
  return page.url()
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
  // Histórico automático (ADR 0014): mudança para Ganha, aceite e projeto, além da atividade registrada à mão.
  const history = page.getByTestId('activities-list')
  await expect(history).toContainText('Etapa: Lead → Ganha')
  await expect(history).toContainText(/Aceite registrado: P-\d{6,} v1/)
  await expect(history).toContainText(/Projeto PRJ-\d{6,} criado/)
  await expect(history).toContainText('Primeira visita técnica combinada')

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

test('tarefa atrasada aparece nas pendências do Início e sai ao ser concluída', async ({ page }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 120_000 : 60_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  await login(page, seed.sellerA)
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Cliente Tarefa ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Título do lead').fill(`Lead Tarefa ${tag}`)
  await page.getByLabel('Próxima ação (opcional)').fill('Ligar para confirmar visita')
  await page.getByLabel('Data da próxima ação').fill(isoInDays(1))
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Lead Tarefa ${tag}` })).toBeVisible()

  await page.getByLabel('Nova tarefa').fill(`Pedir conta de luz ${tag}`)
  await page.getByLabel('Prazo (opcional)').fill(isoInDays(-2))
  await page.getByRole('button', { name: 'Criar tarefa' }).click()
  await expect(page.getByTestId('tasks-list')).toContainText(`Pedir conta de luz ${tag}`)
  await axe(page, 'oportunidade com tarefa', testInfo.project.name)

  await page.getByRole('link', { name: 'Início' }).click()
  const panel = page.getByTestId('exceptions-list')
  await expect(panel.getByRole('link', { name: new RegExp(`Tarefa atrasada.*Pedir conta de luz ${tag}`) })).toBeVisible()
  await axe(page, 'início com pendências', testInfo.project.name)
  await widths(page, 'início com pendências', testInfo.project.name)

  await panel.getByRole('link', { name: new RegExp(`Pedir conta de luz ${tag}`) }).click()
  await page.getByRole('button', { name: `Concluir tarefa: Pedir conta de luz ${tag}` }).click()
  await expect(page.getByTestId('tasks-list')).toContainText('concluída')
  await page.getByRole('link', { name: 'Início' }).click()
  await expect(page.getByRole('heading', { name: 'Pendências comerciais' })).toBeVisible()
  await expect(page.getByText(`Pedir conta de luz ${tag}`)).toHaveCount(0)
})

test('documento: envio, verificação no worker, download e o mesmo documento no projeto', async ({ page }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 180_000 : 90_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  await login(page, seed.sellerA)
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Cliente Documento ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Título do lead').fill(`Lead Documento ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Lead Documento ${tag}` })).toBeVisible()

  // PDF sintético gerado no teste (nunca uma conta de luz real).
  const pdf = Buffer.from(`%PDF-1.4\n% conta de luz sintetica ${tag}\n%%EOF\n`)
  await page.getByLabel('Arquivo (PDF, JPG ou PNG, até 20 MB)').setInputFiles({ name: `conta-${tag}.pdf`, mimeType: 'application/pdf', buffer: pdf })
  await page.getByRole('button', { name: 'Enviar documento' }).click()
  const list = page.getByTestId('documents-list')
  await expect(list.getByText(`conta-${tag}.pdf`)).toBeVisible()
  // O worker verifica em segundo plano; a tela confere sozinha até ficar disponível.
  await expect(list.getByTestId('document-status-verified')).toBeVisible({ timeout: 30_000 })
  // O histórico mostra o envio e a verificação feitos pelo worker.
  await expect(page.getByTestId('activities-list')).toContainText(`Documento disponível: conta-${tag}.pdf`, { timeout: 15_000 })
  await expect(page.getByTestId('activities-list')).toContainText(`Documento enviado: conta-${tag}.pdf`)
  await axe(page, 'oportunidade com documento', testInfo.project.name)

  // Arquivo que diz ser PDF mas não é: recusado pela verificação.
  await page.getByLabel('Arquivo (PDF, JPG ou PNG, até 20 MB)').setInputFiles({ name: `falso-${tag}.pdf`, mimeType: 'application/pdf',
    buffer: Buffer.from('<html><script>alert(1)</script></html>') })
  await page.getByRole('button', { name: 'Enviar documento' }).click()
  await expect(list.getByTestId('document-status-rejected')).toBeVisible({ timeout: 30_000 })
  await expect(list).toContainText('type_mismatch')
  await expect(list.getByRole('button', { name: `Baixar falso-${tag}.pdf` })).toHaveCount(0)

  const download = page.waitForEvent('download')
  await list.getByRole('button', { name: `Baixar conta-${tag}.pdf` }).click()
  const file = await download
  expect(file.suggestedFilename()).toBe(`conta-${tag}.pdf`)
  const path = await file.path()
  expect(readFileSync(path).equals(pdf)).toBe(true)
  // Nada do documento no cache do navegador nem no armazenamento local.
  const cached = await page.evaluate(async () => {
    const out: string[] = []
    for (const name of await caches.keys()) for (const req of await (await caches.open(name)).keys()) out.push(req.url)
    return { cached: out.filter((u) => u.includes('/api/')), local: localStorage.length, idb: (await indexedDB.databases()).length }
  })
  expect(cached).toEqual({ cached: [], local: 0, idb: 0 })

  // Gate do Release 1: vende e o projeto mostra o mesmo documento.
  await page.getByLabel('Título da nova proposta').fill('Proposta com documento')
  await page.getByRole('button', { name: 'Criar proposta' }).click()
  await page.getByRole('button', { name: 'Adicionar item' }).click()
  await page.getByLabel('Descrição do item 1').fill('Kit')
  await page.getByLabel('Quantidade do item 1').fill('1')
  await page.getByLabel('Unidade do item 1').fill('un')
  await page.getByLabel('Preço unitário do item 1').fill('1.000,00')
  await page.getByLabel('Válida até').fill(isoInDays(10))
  await page.getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('button', { name: 'Registrar aceite do cliente' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Registrar aceite' }).click()
  await expect(page.getByTestId('project-title')).toBeVisible()
  await expect(page.getByTestId('documents-list').getByText(`conta-${tag}.pdf`)).toBeVisible()
  await expect(page.getByTestId('documents-list').getByTestId('document-status-verified')).toBeVisible()
  await widths(page, 'projeto com documentos', testInfo.project.name)
})

test('tempo real: mudança feita pela proprietária aparece sozinha na tela do vendedor', async ({ page, browser }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 120_000 : 60_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  await login(page, seed.sellerA)
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Cliente Tempo Real ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Título do lead').fill(`Lead Tempo Real ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page.getByTestId('opportunity-stage')).toHaveText('Lead')
  const oppUrl = page.url()

  const { viewport, userAgent, deviceScaleFactor, isMobile, hasTouch } = testInfo.project.use
  const ctx = await browser.newContext({ viewport, userAgent, deviceScaleFactor, isMobile, hasTouch, baseURL: testInfo.project.use.baseURL, ignoreHTTPSErrors: true })
  const owner = await ctx.newPage()
  await login(owner, seed.ownerA)
  await owner.getByRole('button', { name: seed.tenantAName }).click()
  await expect(owner.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await owner.goto(oppUrl)
  await owner.getByLabel('Etapa').selectOption({ label: 'Qualificada' })
  await owner.getByRole('button', { name: 'Salvar alterações' }).click()
  await expect(owner.getByTestId('opportunity-stage')).toHaveText('Qualificada')

  // Sem recarregar: o aviso opportunity.changed chega pelo SSE e a tela busca os dados de novo.
  await expect(page.getByTestId('opportunity-stage')).toHaveText('Qualificada', { timeout: 15_000 })
  await expect(page.getByTestId('activities-list')).toContainText('Etapa: Lead → Qualificada')
  await ctx.close()
})

test('engenharia vinculada vê o projeto sem valores, acompanha pendência e não entra no comercial', async ({ page, browser }, testInfo) => {
  // Com E2E_AXE_ALL=1 o axe também roda no WebKit, que é bem mais lento: o tempo dobra.
  test.setTimeout((['webkit', 'firefox'].includes(testInfo.project.name) ? 240_000 : 120_000) * (process.env.E2E_AXE_ALL ? 2 : 1))
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  // Venda rápida pelo vendedor até virar projeto.
  await login(page, seed.sellerA)
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Cliente Engenharia ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Título do lead').fill(`Obra Engenharia ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await page.getByLabel('Título da nova proposta').fill('Proposta')
  await page.getByRole('button', { name: 'Criar proposta' }).click()
  await page.getByRole('button', { name: 'Adicionar item' }).click()
  await page.getByLabel('Descrição do item 1').fill('Inversor 8 kW')
  await page.getByLabel('Quantidade do item 1').fill('1')
  await page.getByLabel('Unidade do item 1').fill('un')
  await page.getByLabel('Preço unitário do item 1').fill('7.500,00')
  await page.getByLabel('Válida até').fill(isoInDays(10))
  await page.getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('button', { name: 'Registrar aceite do cliente' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Registrar aceite' }).click()
  await expect(page.getByTestId('project-title')).toBeVisible()
  const projectUrl = page.url()

  const opts = { viewport: testInfo.project.use.viewport, userAgent: testInfo.project.use.userAgent, isMobile: testInfo.project.use.isMobile,
    hasTouch: testInfo.project.use.hasTouch, baseURL: testInfo.project.use.baseURL, ignoreHTTPSErrors: true }
  // A proprietária vincula a Eva (engenharia) ao projeto.
  const ownerCtx = await browser.newContext(opts)
  const owner = await ownerCtx.newPage()
  await login(owner, seed.ownerA)
  await owner.getByRole('button', { name: seed.tenantAName }).click()
  await expect(owner.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await owner.goto(projectUrl)
  await reveal(owner, 'Vincular alguém')
  await owner.getByLabel('Vincular pessoa').selectOption({ label: 'Eva Engenharia' })
  await owner.getByRole('button', { name: 'Vincular', exact: true }).click()
  await expect(owner.getByTestId('project-members')).toContainText('Eva Engenharia')
  await axe(owner, 'projeto com equipe', testInfo.project.name)

  // Custos (ADR 0018): origem documental exige número; estimado → comprometido → pago; totais por estado.
  await reveal(owner, 'Adicionar custo')
  const costForm = owner.getByTestId('cost-form')
  await costForm.getByLabel('Novo custo').fill('Inversor 8 kW (compra)')
  await costForm.getByLabel('Valor (R$)').fill('5.200,00')
  await costForm.getByRole('button', { name: 'Registrar custo' }).click()
  await expect(costForm.getByText('Informe o número do documento de origem.')).toBeVisible()
  await costForm.getByLabel('Número do documento de origem').fill('NF 4321')
  await costForm.getByRole('button', { name: 'Registrar custo' }).click()
  const costs = owner.getByTestId('costs-list')
  await expect(costs).toContainText('Nota fiscal NF 4321')
  await owner.getByRole('button', { name: 'Comprometer custo: Inversor 8 kW (compra)' }).click()
  await expect(costs).toContainText('Comprometido')
  await costs.getByLabel('Pago em (Inversor 8 kW (compra))').fill(isoInDays(-1))
  await owner.getByRole('button', { name: 'Marcar como pago: Inversor 8 kW (compra)' }).click()
  await expect(owner.getByTestId('cost-paid-total')).toContainText('5.200,00')
  await expect(owner.getByRole('button', { name: 'Cancelar custo: Inversor 8 kW (compra)' })).toHaveCount(0)
  await axe(owner, 'projeto com custos', testInfo.project.name)
  // Modelo de checklist da vistoria (ADR 0021), publicado pela proprietária; itens sintéticos e neutros.
  await owner.goto('/checklists')
  await owner.getByLabel('Nome do novo modelo').fill(`Vistoria ${tag}`)
  await owner.getByRole('button', { name: 'Criar modelo' }).click()
  await owner.getByRole('button', { name: 'Adicionar item' }).click()
  await owner.getByLabel('Item 1', { exact: true }).fill('Conferir acesso ao telhado')
  await owner.getByRole('button', { name: 'Adicionar item' }).click()
  await owner.getByLabel('Item 2', { exact: true }).fill('Foto do telhado')
  await owner.getByLabel('Tipo de resposta do item 2').selectOption({ label: 'Foto' })
  await owner.getByLabel('Origem dos requisitos (obrigatória para publicar)').fill('Procedimento interno sintético')
  await owner.getByRole('button', { name: 'Publicar versão' }).click()
  await owner.getByRole('alertdialog').getByRole('button', { name: 'Publicar versão' }).click()
  await expect(owner.getByTestId('published-version')).toBeVisible()
  await ownerCtx.close()

  const engCtx = await browser.newContext(opts)
  const eng = await engCtx.newPage()
  await login(eng, seed.engineerA)
  await expect(eng.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await expect(eng.getByRole('link', { name: 'Clientes' })).toHaveCount(0)
  await expect(eng.getByRole('link', { name: 'Oportunidades' })).toHaveCount(0)
  await eng.getByRole('link', { name: 'Projetos' }).click()
  await eng.getByRole('link', { name: new RegExp(`Obra Engenharia ${tag}`) }).click()
  await expect(eng.getByTestId('project-title')).toContainText(`Obra Engenharia ${tag}`)
  await expect(eng.getByTestId('project-items')).toContainText('Inversor 8 kW')
  await expect(eng.getByTestId('no-values')).toBeVisible()
  await expect(eng.getByTestId('project-items')).not.toContainText('7.500')
  await expect(eng.getByText('R$')).toHaveCount(0)
  await expect(eng.getByRole('heading', { name: 'Custos' })).toHaveCount(0)

  // Pendência com a distribuidora (ADR 0017): próxima ação obrigatória, protocolo ao aguardar, atrasada aparece em Projetos.
  await reveal(eng, 'Adicionar pendência')
  const pendingForm = eng.getByTestId('pending-form')
  await pendingForm.getByLabel('Nova pendência').fill(`Parecer de acesso ${tag}`)
  await pendingForm.getByRole('button', { name: 'Criar pendência' }).click()
  await expect(pendingForm.getByText('Diga qual é a próxima ação.')).toBeVisible()
  await pendingForm.getByLabel('Próxima ação', { exact: true }).fill('Ligar para a distribuidora')
  await pendingForm.getByLabel('Data da próxima ação').fill(isoInDays(-2))
  await pendingForm.getByRole('button', { name: 'Criar pendência' }).click()
  const pendings = eng.getByTestId('pendings-list')
  await expect(pendings).toContainText(`Parecer de acesso ${tag}`)
  await expect(pendings.getByTestId('pending-overdue')).toBeVisible()
  await eng.getByRole('button', { name: `Atualizar pendência: Parecer de acesso ${tag}` }).click()
  await pendings.getByLabel('Estado', { exact: true }).selectOption({ label: 'Aguardando terceiro' })
  await pendings.getByRole('button', { name: 'Salvar' }).click()
  await expect(pendings.getByText('Aguardando a distribuidora: informe o número do protocolo.')).toBeVisible()
  await pendings.getByLabel('Número do protocolo', { exact: true }).fill(`PROT-${tag}`)
  await pendings.getByRole('button', { name: 'Salvar' }).click()
  await expect(pendings).toContainText(`protocolo PROT-${tag}`)
  await expect(pendings).toContainText('Aguardando terceiro')
  await reveal(eng, 'Informar aprovação')
  const factForm = eng.getByTestId('fact-form')
  await factForm.getByLabel('Data da aprovação').fill(isoInDays(-1))
  await factForm.getByLabel('Número do protocolo').fill(`PROT-${tag}`)
  await factForm.getByLabel(/Fonte da evidência/).fill('Portal da distribuidora')
  await factForm.getByRole('button', { name: 'Registrar aprovação' }).click()
  await expect(eng.getByTestId('fact-approved')).toContainText(`PROT-${tag}`)
  // Local/UC e vistoria (ADR 0019): cadastro progressivo (o que falta aparece como "não informado") e vistoria
  // realizada só com data, telhado e resultado. A engenharia vê a área de documentos do projeto.
  await eng.getByRole('button', { name: 'Cadastrar local' }).click()
  const siteForm = eng.getByTestId('site-form')
  await siteForm.getByLabel('Nome do local').fill('Casa do cliente')
  await siteForm.getByLabel('Nº da unidade consumidora (opcional)').fill(`UC ${tag}`)
  await siteForm.getByRole('button', { name: 'Salvar local' }).click()
  await expect(eng.getByTestId('site-data')).toContainText(`UC ${tag}`)
  await expect(eng.getByTestId('site-data')).toContainText('não informado')
  const sched = eng.getByTestId('survey-schedule')
  await sched.getByLabel('Agendar vistoria para').fill(isoInDays(3))
  await sched.getByRole('button', { name: 'Agendar' }).click()
  await expect(eng.getByTestId('surveys-list')).toContainText('Agendada')
  // A vistoria aparece na agenda de campo e leva de volta a ela (ADR 0051).
  await eng.getByRole('navigation', { name: 'Principal' }).getByRole('link', { name: 'Agenda' }).click()
  const inAgenda = eng.getByTestId('agenda').getByRole('link', { name: new RegExp(`Obra Engenharia ${tag}`) })
  await expect(inAgenda).toContainText('Horário a combinar')
  await expect(inAgenda).toContainText('Vistoria · Agendada')
  await inAgenda.click()
  await expect(eng).toHaveURL(/#vistoria$/)
  await expect(eng.locator('#vistoria')).toBeInViewport()
  await expect(eng.getByTestId('surveys-list')).toContainText('Agendada')
  // Checklist ligado à vistoria (ADR 0022): sem ele concluído, a vistoria não fica realizada.
  await reveal(eng, 'Novo checklist')
  const apply = eng.getByTestId('checklist-apply')
  await apply.getByLabel('Modelo de checklist').selectOption({ label: `Vistoria ${tag} (versão 1)` })
  await apply.getByLabel('Ligar à vistoria (opcional)').selectOption({ index: 1 })
  await apply.getByRole('button', { name: 'Aplicar checklist' }).click()
  await expect(eng.getByTestId('checklist-open')).toContainText(`Vistoria ${tag} · versão 1 · Aberto`)
  // Foto da vistoria (ADR 0020): a engenharia envia pelo projeto, só imagem; passa pela verificação do worker.
  await expect(eng.getByLabel('Tipo de documento')).toHaveCount(0)
  await reveal(eng, 'Adicionar foto do local')
  await eng.getByLabel('Foto da vistoria (JPG ou PNG, até 20 MB)').setInputFiles({
    name: 'telhado.png',
    mimeType: 'image/png',
    // Com localização no arquivo: a tela remove; se não removesse, o servidor recusaria (ADR 0034).
    buffer: Buffer.from(
      '\x89PNG\r\n\x1a\n' + [['IHDR', 'h'], ['eXIf', 'GPS -23.5'], ['IDAT', tag], ['IEND', '']].map(([k, v]) => `\0\0\0${String.fromCharCode(v.length)}${k}${v}crc.`).join(''),
      'latin1',
    ),
  })
  await eng.getByRole('button', { name: 'Enviar foto' }).click()
  await expect(eng.getByTestId('documents-list').getByText('telhado.png')).toBeVisible()
  await expect(eng.getByText('Disponível')).toBeVisible({ timeout: 30_000 })
  const open = eng.getByTestId('checklist-open')
  await open.getByRole('button', { name: 'Concluir checklist' }).click()
  await eng.getByRole('alertdialog').getByRole('button', { name: 'Concluir checklist' }).click()
  await expect(open.getByText('Responda todos os itens obrigatórios')).toBeVisible()
  await open.getByLabel('Feito: Conferir acesso ao telhado').check()
  await expect(open.getByText(/Respondido por Eva Engenharia/)).toBeVisible()
  await open.getByLabel('Foto verificada: Foto do telhado').selectOption({ label: 'telhado.png' })
  await expect(open.getByText(/Respondido por Eva Engenharia/)).toHaveCount(2)
  await eng.getByRole('button', { name: /Registrar vistoria de/ }).click()
  await eng.getByTestId('survey-form').getByLabel('Data da vistoria').fill(isoInDays(-1))
  await eng.getByTestId('survey-form').getByLabel('Tipo de telhado').selectOption({ label: 'Telha cerâmica' })
  await eng.getByTestId('survey-form').getByLabel('O que foi encontrado').fill('Telhado em bom estado')
  await eng.getByTestId('survey-form').getByRole('button', { name: 'Salvar vistoria' }).click()
  await expect(eng.getByText('Conclua o checklist ligado a esta vistoria antes de registrá-la como realizada.')).toBeVisible()
  await axe(eng, 'checklist aberto no projeto (engenharia)', testInfo.project.name)
  await open.getByRole('button', { name: 'Concluir checklist' }).click()
  await eng.getByRole('alertdialog').getByRole('button', { name: 'Concluir checklist' }).click()
  const doneChecklist = eng.getByTestId('checklist-completed')
  await expect(doneChecklist).toContainText('Concluído em')
  await expect(doneChecklist).toContainText('telhado.png')
  await eng.reload()
  await eng.getByRole('button', { name: /Registrar vistoria de/ }).click()
  const surveyForm = eng.getByTestId('survey-form')
  await surveyForm.getByRole('button', { name: 'Salvar vistoria' }).click()
  await expect(surveyForm.getByText('Para registrar a vistoria: data, tipo de telhado e o que foi encontrado.')).toBeVisible()
  await surveyForm.getByLabel('Data da vistoria').fill(isoInDays(-1))
  await surveyForm.getByLabel('Tipo de telhado').selectOption({ label: 'Telha cerâmica' })
  await surveyForm.getByLabel('O que foi encontrado').fill('Telhado em bom estado, sem sombra à tarde')
  await surveyForm.getByRole('button', { name: 'Salvar vistoria' }).click()
  await expect(eng.getByTestId('surveys-list')).toContainText('Realizada')
  await expect(eng.getByTestId('surveys-list')).toContainText('Telha cerâmica')
  await expect(eng.getByRole('heading', { name: 'Documentos' })).toBeVisible()
  await axe(eng, 'projeto com pendências (engenharia)', testInfo.project.name)
  await eng.getByRole('link', { name: '← Projetos' }).click()
  await expect(eng.getByTestId('overdue-pendings')).toContainText(`Parecer de acesso ${tag}`)
  await engCtx.close()

  // O vendedor da venda lê as pendências, mas não cria nem registra fato.
  await page.goto(projectUrl)
  await expect(page.getByTestId('pendings-list')).toContainText(`Parecer de acesso ${tag}`)
  await expect(page.getByTestId('pending-form')).toHaveCount(0)
  await expect(page.getByTestId('fact-approved')).toBeVisible()
})

test('modelo de checklist: rascunho, origem obrigatória, publicação definitiva e versão nova', async ({ page, browser }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 120_000 : 60_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  await login(page, seed.ownerA)
  await page.getByRole('button', { name: seed.tenantAName }).click()
  await page.getByRole('link', { name: 'Checklists' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Modelos de checklist' })).toBeVisible()
  await expect(page.getByTestId('checklist-notice')).toContainText('escrito e aprovado pela sua empresa')
  await page.getByLabel('Nome do novo modelo').fill(`Modelo ${tag}`)
  await page.getByRole('button', { name: 'Criar modelo' }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Modelo ${tag}` })).toBeVisible()

  // Itens sintéticos e neutros: o conteúdo real é da empresa.
  await page.getByRole('button', { name: 'Adicionar item' }).click()
  await page.getByLabel('Item 1', { exact: true }).fill('Conferir item A')
  await page.getByRole('button', { name: 'Adicionar item' }).click()
  await page.getByLabel('Item 2', { exact: true }).fill('Foto do ponto B')
  await page.getByLabel('Tipo de resposta do item 2').selectOption({ label: 'Foto' })
  await page.getByRole('button', { name: 'Descer item 1' }).click()
  await expect(page.getByLabel('Item 1', { exact: true })).toHaveValue('Foto do ponto B')
  await page.getByRole('button', { name: 'Publicar versão' }).click()
  await expect(page.getByText('Informe a origem dos requisitos antes de publicar.')).toBeVisible()
  await page.getByLabel('Origem dos requisitos (obrigatória para publicar)').fill(`Procedimento interno sintético ${tag}`)
  await page.getByRole('button', { name: 'Salvar rascunho' }).click()
  await expect(page.getByRole('button', { name: /Versão 1 · Rascunho · 2 itens/ })).toBeVisible()
  await axe(page, 'rascunho de checklist', testInfo.project.name)
  await noHorizontalScroll(page, 'rascunho de checklist')

  await page.getByRole('button', { name: 'Publicar versão' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Publicar versão' }).click()
  const published = page.getByTestId('published-version')
  await expect(published).toContainText('não muda mais')
  await expect(published).toContainText('1. Foto do ponto B')
  await expect(published).toContainText(`Procedimento interno sintético ${tag}`)
  await expect(page.getByRole('button', { name: 'Salvar rascunho' })).toHaveCount(0)

  await page.getByRole('button', { name: 'Criar versão nova' }).click()
  await expect(page.getByRole('button', { name: /Versão 2 · Rascunho · 2 itens/ })).toBeVisible()
  await expect(page.getByLabel('Item 2', { exact: true })).toHaveValue('Conferir item A')
  await page.getByRole('link', { name: '← Modelos de checklist' }).click()
  const row = page.getByTestId('checklist-templates').getByRole('listitem').filter({ hasText: `Modelo ${tag}` })
  await expect(row).toContainText('Publicada: versão 1 · rascunho aberto')
  await axe(page, 'modelos de checklist', testInfo.project.name)

  // Vendedor não escreve modelos: sem menu e sem acesso à tela.
  const ctx = await browser.newContext()
  const seller = await ctx.newPage()
  await login(seller, seed.sellerA)
  await expect(seller.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await expect(seller.getByRole('link', { name: 'Checklists' })).toHaveCount(0)
  await seller.goto('/checklists')
  await expect(seller.getByTestId('no-permission')).toBeVisible()
  await ctx.close()
})

test('instalação: equipe, agenda, conclusão barrada sem checklist e exceção autorizada', async ({ page, browser }, testInfo) => {
  test.setTimeout((['webkit', 'firefox'].includes(testInfo.project.name) ? 240_000 : 120_000) * (process.env.E2E_AXE_ALL ? 2 : 1))
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  const projectUrl = await sellProject(page, 'Instalação', tag)

  const opts = { viewport: testInfo.project.use.viewport, userAgent: testInfo.project.use.userAgent, isMobile: testInfo.project.use.isMobile,
    hasTouch: testInfo.project.use.hasTouch, baseURL: testInfo.project.use.baseURL, ignoreHTTPSErrors: true }
  const ownerCtx = await browser.newContext(opts)
  const owner = await ownerCtx.newPage()
  await login(owner, seed.ownerA)
  await owner.getByRole('button', { name: seed.tenantAName }).click()
  await expect(owner.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await owner.goto(projectUrl)
  await reveal(owner, 'Vincular alguém')
  await owner.getByLabel('Vincular pessoa').selectOption({ label: 'Eva Engenharia' })
  await owner.getByRole('button', { name: 'Vincular', exact: true }).click()
  await expect(owner.getByTestId('project-members')).toContainText('Eva Engenharia')

  // Estados da §11.3: equipe antes de confirmar; material conferido com quem e quando.
  await owner.getByRole('button', { name: 'Planejar instalação' }).click()
  const inst = owner.getByTestId('installation-active')
  await expect(inst.getByTestId('installation-status')).toHaveText('Planejada')
  await inst.getByRole('button', { name: 'Confirmar equipe' }).click()
  await expect(inst.getByText('Inclua pelo menos uma pessoa na equipe antes de confirmar.')).toBeVisible()
  await reveal(owner, 'Adicionar pessoa à equipe')
  await inst.getByLabel('Incluir na equipe (pessoas vinculadas ao projeto)').selectOption({ label: 'Eva Engenharia' })
  await inst.getByRole('button', { name: 'Incluir', exact: true }).click()
  await expect(inst.getByTestId('installation-team')).toContainText('Eva Engenharia')
  await inst.getByRole('button', { name: 'Confirmar equipe' }).click()
  await expect(inst.getByTestId('installation-status')).toHaveText('Equipe confirmada')
  await inst.getByRole('button', { name: 'Confirmar material conferido' }).click()
  await expect(inst.getByText(/Material conferido em .* por Ana/)).toBeVisible()
  await inst.getByRole('button', { name: 'Iniciar em campo' }).click()
  await expect(inst.getByTestId('installation-status')).toHaveText('Em campo')
  await reveal(owner, 'Adicionar dia de campo')
  await inst.getByLabel('Dia de campo').fill(isoInDays(2))
  await inst.getByLabel('Período').selectOption({ label: 'Manhã' })
  await inst.getByLabel('Observação (opcional)').fill(`Levar escada ${tag}`)
  await inst.getByRole('button', { name: 'Agendar dia' }).click()
  await expect(inst.getByTestId('installation-visits')).toContainText(`Levar escada ${tag}`)
  await axe(owner, 'instalação em campo', testInfo.project.name)
  await noHorizontalScroll(owner, 'instalação em campo')

  // A engenharia vinculada vê o dia na agenda.
  const engCtx = await browser.newContext(opts)
  const eng = await engCtx.newPage()
  await login(eng, seed.engineerA)
  await expect(eng.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await eng.getByRole('link', { name: 'Agenda' }).click()
  await expect(eng.getByRole('heading', { level: 1, name: 'Agenda de campo' })).toBeVisible()
  await expect(eng.getByTestId('agenda')).toContainText(`Obra Instalação ${tag}`)
  await expect(eng.getByTestId('agenda')).toContainText(`Levar escada ${tag}`)
  await axe(eng, 'agenda de campo', testInfo.project.name)
  await engCtx.close()

  // Equipamentos (ADR 0024): serial registrado; troca guarda o anterior no histórico, com motivo.
  await reveal(owner, 'Adicionar equipamento')
  const assetForm = owner.getByTestId('asset-form')
  await assetForm.getByLabel('Tipo').selectOption({ label: 'Inversor' })
  await assetForm.getByLabel('Fabricante').fill('Fabricante Sintético')
  await assetForm.getByLabel('Modelo').fill('INV-8K')
  await assetForm.getByLabel('Nº de série').fill(`SN-${tag}`)
  await assetForm.getByRole('button', { name: 'Registrar' }).click()
  await expect(owner.getByTestId('assets-installed')).toContainText(`SN-${tag}`)
  await owner.getByRole('button', { name: `Substituir SN-${tag}` }).click()
  const repForm = owner.getByTestId(`replace-SN-${tag}`)
  await repForm.getByLabel('Motivo da troca').fill('Defeito na entrada')
  await repForm.getByLabel('Nº de série do novo').fill(`SN2-${tag}`)
  await repForm.getByRole('button', { name: 'Registrar troca' }).click()
  await expect(owner.getByTestId('assets-installed')).toContainText(`SN2-${tag}`)
  await expect(owner.getByTestId('assets-installed')).toContainText(`no lugar de SN-${tag}`)
  await owner.getByTestId('assets-history').getByText(/Histórico/).click()
  await expect(owner.getByTestId('assets-history')).toContainText('Motivo: Defeito na entrada')
  await axe(owner, 'equipamentos do projeto', testInfo.project.name)

  // Sem checklist concluído, só por exceção autorizada (invariante 6).
  await inst.getByRole('button', { name: 'Concluir instalação' }).click()
  await expect(inst.getByText('Sem checklist concluído ligado, a instalação só pode ser concluída por exceção autorizada.')).toBeVisible()
  const exc = owner.getByTestId('installation-exception')
  await exc.getByRole('button', { name: 'Concluir por exceção' }).click()
  await expect(inst.getByText('Explique o motivo da exceção (pelo menos 10 caracteres).')).toBeVisible()
  await exc.getByLabel('Motivo da exceção').fill(`Cliente aceitou sem checklist ${tag}`)
  await exc.getByRole('button', { name: 'Concluir por exceção' }).click()
  await owner.getByRole('alertdialog').getByRole('button', { name: 'Concluir por exceção' }).click()
  await expect(owner.getByTestId('installation-exception-reason')).toContainText(`Cliente aceitou sem checklist ${tag}`)
  await expect(owner.getByTestId('installation-active')).toHaveCount(0)
  await expect(owner.getByRole('button', { name: 'Planejar instalação' })).toBeVisible()
  await ownerCtx.close()

  // O vendedor da venda lê a instalação, sem botões.
  await page.goto(projectUrl)
  await expect(page.getByTestId('installation-history')).toContainText('Concluída')
  await expect(page.getByRole('button', { name: 'Planejar instalação' })).toHaveCount(0)
})

test('chamado de pós-venda: abertura com equipamento, triagem, responsável, resolução e fechamento', async ({ page, browser }, testInfo) => {
  test.setTimeout((['webkit', 'firefox'].includes(testInfo.project.name) ? 240_000 : 120_000) * (process.env.E2E_AXE_ALL ? 2 : 1))
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  const projectUrl = await sellProject(page, 'Chamado', tag)
  // O vendedor não tem chamados (ADR 0026): nem o painel, nem o menu.
  await expect(page.getByRole('heading', { name: 'Chamados de pós-venda' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Chamados' })).toHaveCount(0)

  const opts = { viewport: testInfo.project.use.viewport, userAgent: testInfo.project.use.userAgent, isMobile: testInfo.project.use.isMobile,
    hasTouch: testInfo.project.use.hasTouch, baseURL: testInfo.project.use.baseURL, ignoreHTTPSErrors: true }
  const ownerCtx = await browser.newContext(opts)
  const owner = await ownerCtx.newPage()
  await login(owner, seed.ownerA)
  await owner.getByRole('button', { name: seed.tenantAName }).click()
  await expect(owner.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await owner.goto(projectUrl)

  await reveal(owner, 'Adicionar equipamento')
  const assetForm = owner.getByTestId('asset-form')
  await assetForm.getByLabel('Tipo').selectOption({ label: 'Inversor' })
  await assetForm.getByLabel('Fabricante').fill('Fabricante Sintético')
  await assetForm.getByLabel('Modelo').fill('INV-5K')
  await assetForm.getByLabel('Nº de série').fill(`CH-${tag}`)
  await assetForm.getByRole('button', { name: 'Registrar' }).click()
  await expect(owner.getByTestId('assets-installed')).toContainText(`CH-${tag}`)

  // Abertura: campos obrigatórios; equipamento instalado do projeto.
  const title = `Inversor desligando ${tag}`
  await reveal(owner, 'Novo chamado')
  const form = owner.getByTestId('ticket-form')
  await form.getByRole('button', { name: 'Abrir chamado' }).click()
  await expect(owner.getByText('Informe título, descrição, próxima ação e a data dela.')).toBeVisible()
  await form.getByLabel('Título').fill(title)
  await form.getByLabel('Descrição do problema').fill('Desliga sozinho à tarde')
  await form.getByLabel('Recebido por').selectOption({ label: 'WhatsApp' })
  await form.getByLabel('Prioridade').selectOption({ label: 'Alta' })
  await form.getByLabel('Equipamento').selectOption({ label: `Fabricante Sintético · CH-${tag}` })
  await form.getByLabel('Próxima ação', { exact: true }).fill('Ligar para o cliente')
  await form.getByLabel('Data da próxima ação').fill(isoInDays(3))
  await form.getByRole('button', { name: 'Abrir chamado' }).click()
  const list = owner.getByTestId('tickets')
  await expect(list).toContainText(title)
  await expect(list).toContainText(`equipamento CH-${tag}`)
  await expect(list.getByTestId('ticket-status')).toHaveText('Aberto')
  await axe(owner, 'chamados do projeto', testInfo.project.name)
  await widths(owner, 'chamados do projeto', testInfo.project.name)

  // Aparece na lista geral enquanto ativo.
  await owner.getByRole('navigation', { name: 'Principal' }).getByRole('link', { name: 'Chamados' }).click()
  await expect(owner.getByRole('heading', { level: 1, name: 'Chamados de pós-venda' })).toBeVisible()
  await expect(owner.getByTestId('tickets-active')).toContainText(title)
  await axe(owner, 'chamados ativos', testInfo.project.name)
  await owner.goto(projectUrl)

  const edit = owner.getByTestId(`ticket-edit-${title}`)
  const save = async (status: string, fill?: () => Promise<void>) => {
    await owner.getByRole('button', { name: `Atualizar chamado ${title}` }).click()
    await edit.getByLabel('Estado').selectOption({ label: status })
    if (fill) await fill()
    await edit.getByRole('button', { name: 'Salvar' }).click()
  }
  await save('Triado', () => edit.getByLabel('Observação (vai para o histórico)').fill('Triado por telefone'))
  await expect(list.getByTestId('ticket-status')).toHaveText('Triado')

  // Atribuído exige responsável: a API recusa e a tela explica.
  await save('Atribuído')
  await expect(owner.getByText('Defina o responsável antes de avançar o chamado.')).toBeVisible()
  await edit.getByLabel('Responsável').selectOption({ label: 'Eu' })
  await edit.getByRole('button', { name: 'Definir responsável' }).click()
  await expect(list).toContainText('responsável: Ana')
  await edit.getByRole('button', { name: 'Desistir' }).click()
  await save('Atribuído')
  await expect(list.getByTestId('ticket-status')).toHaveText('Atribuído')

  // Ordem de serviço (ADR 0027): agendar, não resolver com ela aberta, executar e concluir com o resultado.
  const wos = owner.getByTestId(`work-orders-${title}`)
  await reveal(owner, `Nova ordem de serviço: ${title}`)
  const woForm = owner.getByTestId(`work-order-form-${title}`)
  await woForm.getByRole('button', { name: 'Agendar ordem de serviço' }).click()
  await expect(owner.getByText('Informe técnico, data e o serviço a fazer.')).toBeVisible()
  await woForm.getByLabel('Técnico da visita').selectOption({ label: 'Eu' })
  await woForm.getByLabel('Data da visita').fill(isoInDays(5))
  await woForm.getByLabel('Período').selectOption({ label: 'Tarde' })
  await woForm.getByLabel('Serviço a fazer').fill('Medir tensão das strings')
  await woForm.getByRole('button', { name: 'Agendar ordem de serviço' }).click()
  await expect(wos.getByTestId('work-order-status')).toHaveText('Agendada')
  await expect(wos).toContainText('Tarde · técnico: Ana')

  // A visita aberta entra na agenda (ADR 0045).
  await owner.getByRole('link', { name: 'Agenda' }).click()
  await expect(owner.getByRole('heading', { level: 1, name: 'Agenda de campo' })).toBeVisible()
  const visit = owner.getByTestId('agenda').getByRole('link').filter({ hasText: title })
  await expect(visit).toContainText('Visita de pós-venda · Agendada')
  await expect(visit).toContainText('Tarde')
  await expect(visit).toContainText('Ana')
  await axe(owner, 'agenda com visita de pós-venda', testInfo.project.name)
  await widths(owner, 'agenda com visita de pós-venda', testInfo.project.name)
  await visit.click()
  // Abre o projeto já no chamado da visita.
  await expect(owner).toHaveURL((u) => u.pathname === new URL(projectUrl).pathname && u.hash.startsWith('#chamado-'))
  await save('Resolvido', () => edit.getByLabel('Resolução').fill('Antes da visita'))
  await expect(owner.getByText('Conclua ou cancele as ordens de serviço antes de resolver o chamado.')).toBeVisible()
  await edit.getByRole('button', { name: 'Desistir' }).click()
  const saveWO = async (status: string, outcome?: string) => {
    await wos.getByRole('button', { name: 'Atualizar ordem de serviço Medir tensão das strings' }).click()
    await wos.getByLabel('Estado da ordem').selectOption({ label: status })
    if (outcome) await wos.getByLabel('Resultado do serviço').fill(outcome)
    await wos.getByRole('button', { name: 'Salvar ordem' }).click()
  }
  await saveWO('Em execução')
  await expect(wos.getByTestId('work-order-status')).toHaveText('Em execução')
  // Peças usadas (ADR 0052): registrar, tirar a errada e concluir com a lista guardada.
  const parts = owner.getByTestId('parts-Medir tensão das strings')
  await reveal(owner, 'Registrar peça: Medir tensão das strings')
  const addPart = async (name: string, qty: string, unit: string) => {
    await parts.getByLabel('Peça', { exact: true }).fill(name)
    await parts.getByLabel('Quantidade').fill(qty)
    await parts.getByLabel('Unidade').fill(unit)
    await parts.getByRole('button', { name: 'Adicionar peça' }).click()
  }
  await addPart('Conector MC4', '2', 'un')
  await expect(parts).toContainText('2 un · Conector MC4')
  await addPart('Cabo 6 mm²', '2,5', 'm')
  await expect(parts).toContainText('2,5 m · Cabo 6 mm²')
  await axe(owner, 'peças da ordem de serviço', testInfo.project.name)
  await widths(owner, 'peças da ordem de serviço', testInfo.project.name)
  await parts.getByRole('button', { name: 'Tirar peça Cabo 6 mm²' }).click()
  await expect(parts).not.toContainText('Cabo 6 mm²')
  await saveWO('Concluída')
  await expect(owner.getByText('Descreva o resultado ou o motivo.')).toBeVisible()
  await wos.getByLabel('Resultado do serviço').fill('Conector MC4 refeito')
  await wos.getByRole('button', { name: 'Salvar ordem' }).click()
  await expect(wos.getByTestId('work-order-status')).toHaveText('Concluída')
  await expect(wos).toContainText('Resultado: Conector MC4 refeito')
  await expect(parts).toContainText('2 un · Conector MC4')
  await expect(parts.getByRole('button')).toHaveCount(0)
  await axe(owner, 'ordem de serviço concluída', testInfo.project.name)
  await widths(owner, 'ordem de serviço concluída', testInfo.project.name)

  await save('Resolvido')
  await expect(owner.getByText('Descreva a resolução.')).toBeVisible()
  await edit.getByLabel('Resolução').fill('Disjuntor trocado')
  await edit.getByRole('button', { name: 'Salvar' }).click()
  await expect(list.getByTestId('ticket-status')).toHaveText('Resolvido')
  await expect(list).toContainText('Resolução: Disjuntor trocado')
  await expect(woForm).toHaveCount(0)
  await save('Fechado')
  await expect(list.getByTestId('ticket-status')).toHaveText('Fechado')
  await expect(owner.getByRole('button', { name: `Atualizar chamado ${title}` })).toHaveCount(0)
  await list.getByText(/Histórico/).click()
  await expect(list).toContainText('Resolvido → Fechado')
  await expect(list).toContainText('Ordem de serviço: Em execução → Concluída')
  await expect(list).toContainText('2,5 m · Cabo 6 mm²')
  await expect(list).toContainText('Triado por telefone')

  // Fechado sai da lista geral.
  await owner.getByRole('navigation', { name: 'Principal' }).getByRole('link', { name: 'Chamados' }).click()
  await expect(owner.getByRole('heading', { level: 1, name: 'Chamados de pós-venda' })).toBeVisible()
  await expect(owner.getByText(title)).toHaveCount(0)
  await ownerCtx.close()
})

test('exportação de dados: proprietário baixa os ZIPs; vendedor não vê nem consegue', async ({ page, browser }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 180_000 : 90_000)
  // Vendedor: sem item no menu e a API recusa (o servidor decide, não a tela).
  await login(page, seed.sellerA)
  // Uma empresa só: entra direto.
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Exportação' })).toHaveCount(0)
  expect((await page.request.get('/api/v1/exports/data')).status()).toBe(403)

  const opts = { viewport: testInfo.project.use.viewport, userAgent: testInfo.project.use.userAgent, isMobile: testInfo.project.use.isMobile,
    hasTouch: testInfo.project.use.hasTouch, baseURL: testInfo.project.use.baseURL, ignoreHTTPSErrors: true }
  const ownerCtx = await browser.newContext(opts)
  const owner = await ownerCtx.newPage()
  await login(owner, seed.ownerA)
  await owner.getByRole('button', { name: seed.tenantAName }).click()
  await expect(owner.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
  await owner.getByRole('link', { name: 'Exportação' }).click()
  await expect(owner.getByRole('heading', { level: 1, name: 'Exportação de dados' })).toBeVisible()
  await axe(owner, 'exportação de dados', testInfo.project.name)
  await widths(owner, 'exportação de dados', testInfo.project.name)

  for (const [link, name] of [['Baixar dados essenciais', 'dados'], ['Baixar auditoria', 'auditoria']] as const) {
    const [download] = await Promise.all([owner.waitForEvent('download'), owner.getByRole('link', { name: link }).click()])
    expect(download.suggestedFilename()).toMatch(/^exportacao-(dados|auditoria)-[0-9]{8}[.]zip$/)
    expect(download.suggestedFilename()).toContain(`-${name}-`)
    const file = await download.path()
    const head = readFileSync(file).subarray(0, 2).toString('latin1')
    expect(head).toBe('PK')
  }
  // A página continua aberta depois do download (nada de navegação para o arquivo).
  await expect(owner.getByRole('heading', { level: 1, name: 'Exportação de dados' })).toBeVisible()
  await ownerCtx.close()
})
