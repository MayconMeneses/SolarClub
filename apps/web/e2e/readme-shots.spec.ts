import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'

// Capturas do README (docs/images): o caminho comercial com dados sintéticos, em 1366 px (claro), uma tela escura e
// uma de celular. Só roda com E2E_README_SHOTS=1 e só no projeto chromium:
//   $env:E2E_README_SHOTS='1'; npm run e2e -- --project=chromium readme-shots.spec
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as { sellerA: string; tenantAName: string }
const out = (name: string) => `../../docs/images/${name}.png`

async function shot(page: Page, name: string) {
  await page.waitForTimeout(500) // sem 'networkidle': o SSE fica sempre aberto
  await page.screenshot({ path: out(name), fullPage: true, animations: 'disabled' })
}

function isoInDays(days: number): string {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return d.toISOString().slice(0, 10)
}

test('capturas do README', async ({ page }, testInfo) => {
  test.skip(!process.env.E2E_README_SHOTS || testInfo.project.name !== 'chromium', 'capturas só sob demanda, no Chromium')
  test.setTimeout(120_000)
  await page.setViewportSize({ width: 1366, height: 860 })
  await page.emulateMedia({ colorScheme: 'light' })

  await page.goto('/entrar')
  await expect(page.getByRole('heading', { name: 'Entrar' })).toBeVisible()
  await shot(page, '01-entrar')
  await page.getByLabel('E-mail').fill(seed.sellerA)
  await page.getByLabel('Senha', { exact: true }).fill(process.env.E2E_PASSWORD ?? '')
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page.getByRole('heading', { level: 1, name: seed.tenantAName })).toBeVisible()

  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill('Padaria Sol Nascente (exemplo)')
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByLabel('Nome do contato').fill('Contato de Exemplo')
  await page.getByLabel('E-mail (opcional)').fill('contato@exemplo.test')
  await page.getByRole('button', { name: 'Adicionar contato' }).click()
  await expect(page.getByTestId('contacts-list')).toContainText('Contato de Exemplo')
  await page.getByLabel('Título do lead').fill('Usina no telhado 12 kWp')
  await page.getByLabel('Valor estimado (R$, opcional)').fill('58.000,00')
  await page.getByLabel('Próxima ação (opcional)').fill('Visita técnica')
  await page.getByLabel('Data da próxima ação').fill(isoInDays(3))
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Usina no telhado 12 kWp' })).toBeVisible()
  await page.getByLabel('O que aconteceu').fill('Cliente enviou a conta de luz dos últimos 12 meses.')
  await page.getByRole('button', { name: 'Registrar atividade' }).click()
  await page.getByLabel('Nova tarefa').fill('Confirmar orientação do telhado')
  await page.getByLabel('Prazo (opcional)').fill(isoInDays(-1))
  await page.getByRole('button', { name: 'Criar tarefa' }).click()
  await expect(page.getByTestId('tasks-list')).toContainText('Confirmar orientação do telhado')
  await page.getByLabel('Arquivo (PDF, JPG ou PNG, até 20 MB)').setInputFiles({ name: 'conta-de-luz-exemplo.pdf', mimeType: 'application/pdf',
    buffer: Buffer.from('%PDF-1.4\n% documento sintetico\n%%EOF\n') })
  await page.getByRole('button', { name: 'Enviar documento' }).click()
  await expect(page.getByTestId('documents-list').getByTestId('document-status-verified')).toBeVisible({ timeout: 30_000 })
  await shot(page, '03-oportunidade')

  await page.getByLabel('Título da nova proposta').fill('Proposta 12 kWp')
  await page.getByRole('button', { name: 'Criar proposta' }).click()
  const rows: [string, string, string, string][] = [
    ['Módulo fotovoltaico 550 W', '22', 'un', '890,00'],
    ['Inversor 12 kW', '1', 'un', '9.800,00'],
    ['Estrutura e cabeamento', '1', 'kit', '4.200,00'],
    ['Instalação e homologação', '1', 'serv', '6.500,00'],
  ]
  for (const [i, r] of rows.entries()) {
    await page.getByRole('button', { name: 'Adicionar item' }).click()
    await page.getByLabel(`Descrição do item ${i + 1}`).fill(r[0])
    await page.getByLabel(`Quantidade do item ${i + 1}`).fill(r[1])
    await page.getByLabel(`Unidade do item ${i + 1}`).fill(r[2])
    await page.getByLabel(`Preço unitário do item ${i + 1}`).fill(r[3])
  }
  await page.getByLabel('Válida até').fill(isoInDays(15))
  await shot(page, '04-proposta-rascunho')
  await page.getByRole('button', { name: 'Enviar versão' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Enviar versão' }).click()
  await expect(page.getByTestId('version-status')).toHaveText('Enviada')
  await page.getByRole('button', { name: 'Registrar aceite do cliente' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Registrar aceite' }).click()
  await expect(page.getByTestId('project-title')).toBeVisible()
  await shot(page, '05-projeto')

  await page.getByRole('link', { name: 'Início' }).click()
  await expect(page.getByRole('heading', { name: 'Pendências comerciais' })).toBeVisible()
  await shot(page, '02-inicio-pendencias')

  await page.emulateMedia({ colorScheme: 'dark' })
  await page.getByRole('link', { name: 'Projetos' }).click()
  await expect(page.getByTestId('projects-list')).toBeVisible()
  await shot(page, '06-projetos-escuro')

  await page.emulateMedia({ colorScheme: 'light' })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('link', { name: 'Oportunidades' }).click()
  await expect(page.getByTestId('opportunities-list')).toBeVisible()
  await shot(page, '07-oportunidades-celular')
})
