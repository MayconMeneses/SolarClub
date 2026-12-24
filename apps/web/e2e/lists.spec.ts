import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Listas, atalhos e impressão, pela tela: busca (ADR 0047), selo de atraso, etapa da instalação, atalhos do projeto,
// contatos tocáveis e a folha da proposta (ADR 0048). Dados sintéticos.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as { sellerA: string }
const isoInDays = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString().slice(0, 10)

async function axe(page: Page, where: string, projectName: string) {
  // Mesmos limites dos outros arquivos: o WebKit só com E2E_AXE_ALL=1; no Firefox a página cai ao repetir o axe.
  if (projectName === 'firefox' || (projectName === 'webkit' && !process.env.E2E_AXE_ALL)) return
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`), where).toEqual([])
}
async function noHorizontalScroll(page: Page, where: string) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), where).toBeLessThanOrEqual(0)
}

test('listas: busca, atraso, etapa, atalhos, contatos e proposta impressa', async ({ page }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 180_000 : 90_000)
  const browserName = testInfo.project.name
  const tag = `${browserName}-${Date.now().toString(36)}`
  await page.goto('/entrar')
  await page.getByLabel('E-mail').fill(seed.sellerA)
  await page.getByLabel('Senha', { exact: true }).fill(process.env.E2E_PASSWORD ?? '')
  await page.getByRole('button', { name: 'Entrar' }).click()

  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Ótica São João ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Nome do contato').fill('Contato Sintético')
  await page.getByLabel('E-mail (opcional)').fill('contato@exemplo.test')
  await page.getByLabel('Telefone (opcional)').fill('(11) 5550-0100')
  await page.getByRole('button', { name: 'Adicionar contato' }).click()
  const contacts = page.getByTestId('contacts-list')
  await expect(contacts.getByRole('link', { name: '(11) 5550-0100' })).toHaveAttribute('href', 'tel:1155500100')
  await expect(contacts.getByRole('link', { name: 'contato@exemplo.test' })).toHaveAttribute('href', 'mailto:contato@exemplo.test')
  await page.getByLabel('Título do lead').fill(`Usina ${tag}`)
  await page.getByLabel('Próxima ação (opcional)').fill('Ligar')
  await page.getByLabel('Data da próxima ação').fill(isoInDays(-3))
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Usina ${tag}` })).toBeVisible()

  // Busca sem acento; o que não existe diz isso, e apagar traz a lista de volta.
  await page.getByRole('link', { name: 'Clientes' }).click()
  const search = page.getByLabel('Buscar por cliente ou contato')
  await search.fill(`otica sao joao ${tag}`)
  await expect(page.getByTestId('customers-list').getByRole('listitem')).toHaveCount(1)
  await axe(page, 'busca de clientes', browserName)
  await search.fill('nada parecido com isto')
  await expect(page.getByText('Nenhum cliente encontrado para “nada parecido com isto”.')).toBeVisible()
  await search.fill('')
  await expect(page.getByTestId('customers-list')).toBeVisible()

  await page.getByRole('link', { name: 'Oportunidades' }).click()
  await page.getByLabel('Buscar por oportunidade ou cliente').fill(`usina ${tag}`)
  const opps = page.getByTestId('opportunities-list').getByRole('listitem')
  await expect(opps).toHaveCount(1)
  await expect(opps.getByTestId('opportunity-overdue')).toHaveText('Atrasada')
  await axe(page, 'oportunidade atrasada', browserName)
  await opps.getByRole('link').click()

  await page.getByLabel('Título da nova proposta').fill(`Proposta ${tag}`)
  await page.getByRole('button', { name: 'Criar proposta' }).click()
  await page.getByRole('button', { name: 'Adicionar item' }).click()
  await page.getByLabel('Descrição do item 1').fill('Inversor 8 kW')
  await page.getByLabel('Quantidade do item 1').fill('2')
  await page.getByLabel('Unidade do item 1').fill('un')
  await page.getByLabel('Preço unitário do item 1').fill('7.500,00')
  await page.getByLabel('Válida até').fill(isoInDays(10))
  await page.getByLabel('Observações (opcional)').fill('Pagamento em duas vezes.')
  // Rascunho não vai para o papel.
  await expect(page.getByRole('button', { name: 'Imprimir ou salvar em PDF' })).toHaveCount(0)
  await expect(page.getByTestId('proposal-print')).toHaveCount(0)
  await page.getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Enviar versão' }).click()

  // O botão abre a impressão do navegador, com o código da proposta como nome sugerido do arquivo.
  await page.evaluate(() => {
    window.print = () => {
      document.documentElement.dataset.printed = document.title
      window.dispatchEvent(new Event('afterprint'))
    }
  })
  const before = await page.title()
  await page.getByRole('button', { name: 'Imprimir ou salvar em PDF' }).click()
  expect(await page.evaluate(() => document.documentElement.dataset.printed)).toMatch(/^Proposta \S+ v1$/)
  expect(await page.title()).toBe(before)
  const sheet = page.getByTestId('proposal-print')
  await expect(sheet).toBeHidden()
  // Quem usa o tema escuro também imprime em papel claro.
  await page.emulateMedia({ media: 'print', colorScheme: 'dark' })
  await expect(sheet).toBeVisible()
  await expect(sheet).toContainText('Inversor 8 kW')
  await expect(sheet).toContainText('15.000,00')
  await expect(sheet).toContainText('Pagamento em duas vezes.')
  await expect(sheet).toContainText('Válida até')
  await expect(sheet).toContainText(`Versão 1 · ${new Date().toLocaleDateString('pt-BR')}`)
  await expect(page.getByRole('navigation', { name: 'Principal' })).toBeHidden()
  await expect(page.getByRole('button', { name: 'Imprimir ou salvar em PDF' })).toBeHidden()
  expect(await sheet.evaluate((e) => getComputedStyle(e).color)).toBe('rgb(27, 35, 44)')
  await page.emulateMedia({ media: 'screen', colorScheme: 'light' })

  await page.getByRole('button', { name: 'Registrar aceite do cliente' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Registrar aceite' }).click()
  await expect(page.getByTestId('project-title')).toBeVisible()

  // Atalhos: levam à seção, com o foco nela. O vendedor só vê atalho do que pode abrir.
  const sections = page.getByRole('navigation', { name: 'Seções do projeto' })
  await expect(sections.getByRole('link', { name: 'Chamados' })).toHaveCount(0)
  await expect(sections.getByRole('link', { name: 'Custos' })).toHaveCount(0)
  await sections.getByRole('link', { name: 'Documentos' }).click()
  await expect(page).toHaveURL(/#documentos$/)
  await expect(page.locator('#documentos')).toBeFocused()
  await expect(page.locator('#documentos')).toBeInViewport()
  await axe(page, 'projeto com atalhos', browserName)
  await noHorizontalScroll(page, 'projeto com atalhos')

  await page.getByRole('link', { name: '← Projetos' }).click()
  await page.getByLabel('Buscar por código, projeto ou cliente').fill(`OTICA ${tag}`.replace(' ', ' são joão '))
  const projects = page.getByTestId('projects-list').getByRole('listitem')
  await expect(projects).toHaveCount(1)
  await expect(projects.getByTestId('project-stage')).toHaveText('Sem instalação')
  await axe(page, 'busca de projetos', browserName)
  await noHorizontalScroll(page, 'busca de projetos')
})

// Dado longo de verdade: com título curto a página cabia, e com título comprido a linha empurrava a tela para o lado.
test('cliente com oportunidade de título longo não rola para o lado', async ({ page }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 180_000 : 90_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  const title = `Usina solar de 12 kWp no telhado do galpão principal ${tag}`
  await page.goto('/entrar')
  await page.getByLabel('E-mail').fill(seed.sellerA)
  await page.getByLabel('Senha', { exact: true }).fill(process.env.E2E_PASSWORD ?? '')
  await page.getByRole('button', { name: 'Entrar' }).click()
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Mercado ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Título do lead').fill(title)
  await page.getByLabel('Valor estimado (R$, opcional)').fill('1.234.567,89')
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page.getByRole('heading', { level: 1, name: title })).toBeVisible()
  await page.getByRole('link', { name: `Mercado ${tag}` }).click()

  const row = page.getByRole('link', { name: title })
  for (const width of [320, 360, 768, 1366, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    await expect(row).toBeVisible()
    await noHorizontalScroll(page, `cliente com título longo a ${width} px`)
    // O título continua legível: não some para dar lugar ao valor.
    expect((await row.getByText(title).boundingBox())?.width ?? 0, `título a ${width} px`).toBeGreaterThan(150)
    const value = await row.getByText('1.234.567,89').boundingBox()
    expect((value?.x ?? width) + (value?.width ?? 0), `valor a ${width} px`).toBeLessThanOrEqual(width)
  }
})
