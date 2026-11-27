import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Acessibilidade automática (axe-core, regras WCAG 2.0/2.1/2.2 A e AA) em cada tela, nos temas claro e escuro.
// axe pega só parte dos problemas (contraste, nomes, rótulos, ARIA, hierarquia); leitor de tela real segue manual.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as {
  ownerA: string
  tenantAName: string
}
const password = process.env.E2E_PASSWORD ?? ''

// Firefox: o navegador de teste cai ("Page crashed") ao repetir o axe depois de navegação dentro do app (isolado
// em experimento; sem axe não cai). Lá a análise roda numa aba nova do mesmo contexto, aberta no mesmo endereço.
// Estados que só existem na aba do teste (menu aberto, diálogo) ficam com o Chromium: `stateful` pula no Firefox.
let projectName = ''
async function expectNoViolations(page: Page, where: string, stateful = false) {
  const firefox = projectName === 'firefox'
  if (firefox && stateful) return
  const target = firefox ? await page.context().newPage() : page
  if (firefox) {
    await target.emulateMedia({ colorScheme: (await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches)) ? 'dark' : 'light' })
    await target.goto(page.url())
    // Não usar 'networkidle': o stream de tempo real (SSE) fica sempre aberto. Espera o título da tela.
    await target.getByRole('heading', { level: 1 }).first().waitFor()
  }
  const result = await new AxeBuilder({ page: target }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
  if (firefox) await target.close()
  const summary = result.violations.map((v) => `${v.id} (${v.impact}): ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)
  expect(summary, `violações de acessibilidade em ${where}`).toEqual([])
}

// Padrão: Chromium (desktop e celular 360 px) e Firefox. No WebKit para Windows cada análise leva dezenas de
// segundos: E2E_AXE_ALL=1 inclui o WebKit, com prazo maior.
const axeAll = !!process.env.E2E_AXE_ALL
for (const scheme of ['light', 'dark'] as const) {
  test(`axe: todas as telas sem violações (${scheme})`, async ({ page }, testInfo) => {
    test.skip(!axeAll && testInfo.project.name === 'webkit', 'axe no WebKit só com E2E_AXE_ALL=1 (ver comentário)')
    test.setTimeout(axeAll ? 240_000 : testInfo.project.name === 'firefox' ? 120_000 : 60_000)
    projectName = testInfo.project.name
    await page.emulateMedia({ colorScheme: scheme })

    await page.goto('/entrar')
    await expect(page.getByRole('heading', { name: 'Entrar' })).toBeVisible()
    await expectNoViolations(page, 'entrada')

    await page.goto('/offline.html')
    await expect(page.getByRole('heading', { name: 'Sem conexão' })).toBeVisible()
    await expectNoViolations(page, 'página offline')

    await page.goto('/entrar')
    await page.getByLabel('E-mail').fill(seed.ownerA)
    await page.getByLabel('Senha', { exact: true }).fill(password)
    await page.getByRole('button', { name: 'Entrar' }).click()
    await expect(page.getByRole('heading', { name: 'Escolha a empresa' })).toBeVisible()
    await expectNoViolations(page, 'escolha de empresa')

    await page.getByRole('button', { name: seed.tenantAName }).click()
    await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()
    await expectNoViolations(page, 'início')

    await page.getByRole('button', { name: 'Menu da conta' }).click()
    await expect(page.getByRole('menuitem', { name: 'Sair' })).toBeVisible()
    await expectNoViolations(page, 'menu da conta aberto', true)
    await page.keyboard.press('Escape')

    await page.getByRole('link', { name: 'Membros' }).click()
    await expect(page.getByTestId('members-list')).toBeVisible()
    await expectNoViolations(page, 'membros')

    // Linha do Vitor: nenhum teste o revoga (as Ritas mudam em paralelo no teste de tempo real).
    await page.getByRole('listitem').filter({ hasText: 'Vitor Vendedor' }).getByRole('button', { name: 'Revogar acesso' }).click()
    await expect(page.getByRole('alertdialog')).toBeVisible()
    await expectNoViolations(page, 'diálogo de revogação', true)
    await page.getByRole('alertdialog').getByRole('button', { name: 'Cancelar' }).click()

    await page.goto('/nao-existe')
    await expect(page.getByRole('heading', { name: 'Página não encontrada' })).toBeVisible()
    await expectNoViolations(page, '404')
  })
}
