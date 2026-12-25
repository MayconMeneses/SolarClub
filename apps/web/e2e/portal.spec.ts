import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page, type Locator } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { reveal } from './reveal'

// Portal do cliente (ADR 0031), pela tela: a proprietária gera o convite e publica um documento verificado; o
// cliente cria o acesso pelo link, entra, vê só o que é dele e baixa; o link não serve de novo; tirar do portal
// some na hora. Dados sintéticos.
const seed = JSON.parse(readFileSync(new URL('./.seed.json', import.meta.url), 'utf8')) as { ownerA: string; tenantAName: string }
const password = process.env.E2E_PASSWORD ?? ''
const customerPassword = 'frase longa do portal do cliente'

// Imagem de verdade (40×20) para as fotos do chamado, sem o marcador inicial do JPEG.
const imagem = Buffer.from(
  '/9j/2wCEABALDA4MChAODQ4SERATGCgaGBYWGDEjJR0oOjM9PDkzODdASFxOQERXRTc4UG1RV19iZ2hnPk1xeXBkeFxlZ2MBERISGBUYLxoaL2NCOEJjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY//AAAsIABQAKAEBEQD/xADSAAABBQEBAQEBAQAAAAAAAAAAAQIDBAUGBwgJCgsQAAIBAwMCBAMFBQQEAAABfQECAwAEEQUSITFBBhNRYQcicRQygZGhCCNCscEVUtHwJDNicoIJChYXGBkaJSYnKCkqNDU2Nzg5OkNERUZHSElKU1RVVldYWVpjZGVmZ2hpanN0dXZ3eHl6g4SFhoeIiYqSk5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFxsfIycrS09TV1tfY2drh4uPk5ebn6Onq8fLz9PX29/j5+v/aAAgBAQAAPwCOiiiiiiiiiiiiiiv/2Q==',
  'base64',
).subarray(2)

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
    // Os botões mudam de cor em 150 ms: mede a cor final, não a do meio da troca de tema.
    await page.evaluate(() => Promise.allSettled(document.getAnimations().filter((x) => x instanceof CSSTransition).map((x) => x.finished)))
    const result = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
    const summary = result.violations.map((v) => `${v.id} (${v.impact}): ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)
    expect(summary, `acessibilidade em ${where} (${scheme})`).toEqual([])
  }
  await page.emulateMedia({ colorScheme: 'light' })
}

// Igual ao commercial.spec.ts: quando há rolagem, diz quais elementos passam da largura.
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

// Projeto do cliente: a proposta aceita vira projeto, sem sair da tela da oportunidade.
async function acceptProposal(page: Page, title: string) {
  const csrf = (await (await page.request.get('/api/v1/auth/session')).json()) as { csrf_token: string }
  const opp = new URL(page.url()).pathname.split('/').pop() ?? ''
  const headers = { 'X-CSRF-Token': csrf.csrf_token, Origin: new URL(page.url()).origin }
  const api = async (method: 'post' | 'put', path: string, data?: unknown) => {
    const res = await page.request[method](path, { headers, data: data as Record<string, unknown> | undefined })
    expect(res.ok(), `${path}: ${res.status()} ${await res.text()}`).toBe(true)
    return (await res.json()) as { id: string }
  }
  const prop = await api('post', `/api/v1/opportunities/${opp}/proposals`, { title })
  const v1 = `/api/v1/proposals/${prop.id}/versions/1`
  await api('put', v1, {
    revision: 1,
    valid_until: new Date(Date.now() + 20 * 86_400_000).toISOString().slice(0, 10),
    notes: null,
    lines: [{ description: 'Inversor', quantity: '1', unit: 'un', unit_price_cents: 980_000 }],
  })
  await api('post', `${v1}/send`)
  return (await api('post', `${v1}/accept`)).id
}

// Chamado pelo portal (ADR 0032): o cliente abre, a equipe responde, o cliente lê e responde, a equipe vê.
test('portal: chamado aberto pelo cliente e conversa com a equipe', async ({ page, browser }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 240_000 : 120_000)
  const tag = `${testInfo.project.name}-${Date.now().toString(36)}`
  const title = `Inversor desligando ${tag}`
  await login(page, seed.ownerA)
  await page.getByRole('button', { name: seed.tenantAName }).click()
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Cliente Chamado ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByRole('button', { name: 'Gerar link de convite' }).click()
  const inviteUrl = await page.getByLabel('Link de convite').inputValue()
  await page.getByLabel('Título do lead').fill(`Usina ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page).toHaveURL(/\/oportunidades\/[0-9a-f-]{36}$/)
  const projectId = await acceptProposal(page, `Proposta ${tag}`)
  // Equipamento registrado pela equipe: o cliente aponta no chamado (ADR 0035).
  await page.goto(`/projetos/${projectId}`)
  await reveal(page, 'Adicionar equipamento')
  const assetForm = page.getByTestId('asset-form')
  await assetForm.getByLabel('Tipo').selectOption({ label: 'Inversor' })
  await assetForm.getByLabel('Fabricante').fill('Fabricante Sintético')
  await assetForm.getByLabel('Modelo').fill('INV-5K')
  await assetForm.getByLabel('Nº de série').fill(`PT-${tag}`)
  await assetForm.getByRole('button', { name: 'Registrar' }).click()
  await expect(page.getByTestId('assets-installed')).toContainText(`PT-${tag}`)

  const custCtx = await browser.newContext()
  const cust = await custCtx.newPage()
  await redeem(cust, inviteUrl, `chamado-${tag}@exemplo.test`)
  await cust.getByRole('link', { name: 'Entrar' }).click()
  await login(cust, `chamado-${tag}@exemplo.test`, customerPassword)
  await expect(cust).toHaveURL(/\/portal$/)
  await expect(cust.getByText('Você ainda não abriu nenhum chamado.')).toBeVisible()
  await cust.getByRole('button', { name: 'Abrir chamado' }).click()
  await cust.getByRole('button', { name: 'Enviar chamado' }).click()
  await expect(cust.getByText('Preencha o assunto')).toBeVisible()
  await cust.getByLabel('Equipamento com problema (opcional)').selectOption({ label: `Inversor Fabricante Sintético · PT-${tag}` })
  await cust.getByLabel('Assunto').fill(title)
  await cust.getByLabel('O que está acontecendo?').fill('Apaga todo dia às 15h.')
  await cust.getByRole('button', { name: 'Enviar chamado' }).click()
  const ticket = cust.getByTestId('portal-ticket-list').locator('> li')
  await expect(ticket).toHaveCount(1)
  await expect(ticket.getByTestId('portal-ticket-status')).toHaveText('Recebido')
  // A equipe está parada no projeto: o chamado aparece sozinho, sem recarregar (ADR 0050).
  await expect(page.getByTestId('tickets')).toContainText(title, { timeout: 20_000 })
  await expect(ticket.getByTestId('portal-ticket-asset')).toHaveText(`Equipamento: Inversor Fabricante Sintético · PT-${tag}`)

  // O cliente anexa uma foto; depois de verificada, fica disponível (ADR 0033).
  // JPEG com a localização no EXIF: o que chega à equipe é o mesmo arquivo sem ela, só com a orientação (ADR 0034).
  const bloco = (m: number, body: string) => Buffer.concat([Buffer.from([0xff, m, 0, body.length + 2]), Buffer.from(body, 'latin1')])
  const exif = (n: string, rest: string) => bloco(0xe1, `Exif\0\0MM\0\x2a\0\0\0\x08\0${n}\x01\x12\0\x03\0\0\0\x01\0\x06\0\0${rest}`)
  const inicio = Buffer.from([0xff, 0xd8])
  // A imagem de verdade (topo do arquivo) confere também que a foto aparece na tela, e em pé.
  const verFoto = async (onde: Locator) => {
    await onde.getByRole('button', { name: `Ver foto inversor-${tag}.jpg` }).click()
    const img = onde.getByRole('img', { name: new RegExp(`no chamado: inversor-${tag}\\.jpg$`) })
    await expect.poll(() => img.evaluate((i: HTMLImageElement) => [i.naturalWidth, i.naturalHeight])).toEqual([20, 40])
  }
  const comLocal = Buffer.concat([inicio, exif('\x02', '\x88\x25\0\x04\0\0\0\x01\0\0\0\x26\0\0\0\0-23.5505'), imagem])
  const semLocal = Buffer.concat([inicio, exif('\x01', '\0\0\0\0'), imagem])
  await reveal(ticket, `Responder: ${title}`)
  const photoInput = ticket.getByLabel('Foto do problema (JPG ou PNG, até 10 MB)')
  await photoInput.setInputFiles({ name: 'nota.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4') })
  await ticket.getByRole('button', { name: `Enviar foto em ${title}` }).click()
  await expect(ticket.getByText('Envie a foto em JPG ou PNG.')).toBeVisible()
  await photoInput.setInputFiles({ name: `inversor-${tag}.jpg`, mimeType: 'image/jpeg', buffer: comLocal })
  await ticket.getByRole('button', { name: `Enviar foto em ${title}` }).click()
  await expect(ticket.getByTestId('photo-available')).toBeVisible({ timeout: 30_000 })
  await expect(ticket.getByText('Envie a foto em JPG ou PNG.')).toHaveCount(0)
  await verFoto(ticket)

  // O cliente deixa uma mensagem pela metade: a tela vai se atualizar sozinha e não pode apagá-la (ADR 0053).
  await ticket.getByLabel('Escrever mensagem').fill('Rascunho do cliente')

  // A equipe vê que o cliente espera, responde pelo projeto e registra uma observação interna.
  await page.getByRole('navigation', { name: 'Principal' }).getByRole('link', { name: 'Chamados' }).click()
  const row = page.getByTestId('tickets-active').locator('li', { hasText: title })
  await expect(row.getByTestId('ticket-awaiting')).toBeVisible()
  await axe(page, 'chamados com cliente aguardando', testInfo.project.name)
  await row.getByRole('link').click()
  // O clique abre o projeto já no chamado escolhido, com o foco nele.
  await expect(page).toHaveURL(new RegExp(`${projectId}#chamado-`))
  await expect(page.getByTestId('tickets').locator('> li', { hasText: title })).toBeFocused()
  await expect(page.getByTestId('tickets').locator('> li', { hasText: title })).toBeInViewport()
  const staffTicket = page.getByTestId('tickets').locator('> li', { hasText: title })
  await expect(staffTicket).toContainText('Portal do cliente')
  await expect(staffTicket).toContainText(`PT-${tag}`)
  await verFoto(staffTicket)
  const [photo] = await Promise.all([page.waitForEvent('download'), staffTicket.getByRole('button', { name: `Baixar foto inversor-${tag}.jpg` }).click()])
  expect(readFileSync(await photo.path())).toEqual(semLocal)
  await reveal(staffTicket, `Responder ao cliente: ${title}`)
  await staffTicket.getByLabel('Resposta ao cliente').fill('Vamos aí amanhã às 9h.')
  await staffTicket.getByRole('button', { name: 'Enviar ao cliente' }).click()
  await expect(staffTicket.getByTestId('ticket-conversation')).toContainText('Vamos aí amanhã às 9h.')
  await staffTicket.getByRole('button', { name: `Atualizar chamado ${title}` }).click()
  await staffTicket.getByLabel('Observação (vai para o histórico)').fill('cliente insistente, nao contar')
  await staffTicket.getByRole('button', { name: 'Salvar' }).click()
  await expect(staffTicket.getByRole('button', { name: 'Salvar' })).toHaveCount(0)
  await axe(page, 'projeto com conversa', testInfo.project.name)
  await noHorizontalScroll(page, 'projeto com conversa')

  // O cliente lê a resposta, sem a observação interna, e responde.
  await expect(ticket).toContainText('Vamos aí amanhã às 9h.', { timeout: 20_000 })
  await expect(ticket.getByLabel('Escrever mensagem')).toHaveValue('Rascunho do cliente')
  await cust.reload()
  await expect(ticket).toContainText('Vamos aí amanhã às 9h.')
  await expect(cust.locator('body')).not.toContainText('cliente insistente')
  // Aviso de novidade (ADR 0039 e 0044): fica até o cliente marcar como visto, mesmo recarregando.
  await expect(ticket.getByTestId('portal-ticket-unread')).toHaveText('Resposta nova da empresa')
  await expect(cust.getByTestId('portal-unread-count')).toHaveText('1 com novidade')
  await axe(cust, 'portal com resposta nova', testInfo.project.name)
  await cust.reload()
  await expect(ticket.getByTestId('portal-ticket-unread')).toBeVisible()
  await ticket.getByRole('button', { name: `Marcar como visto em ${title}` }).click()
  await expect(ticket.getByTestId('portal-ticket-unread')).toHaveCount(0)
  await expect(cust.getByTestId('portal-unread-count')).toHaveCount(0)
  await cust.reload()
  await expect(ticket).toContainText('Vamos aí amanhã às 9h.')
  await expect(ticket.getByTestId('portal-ticket-unread')).toHaveCount(0)
  await reveal(ticket, `Responder: ${title}`)
  await ticket.getByLabel('Escrever mensagem').fill('Combinado.')
  await ticket.getByRole('button', { name: `Enviar mensagem em ${title}` }).click()
  await expect(ticket.getByRole('list', { name: `Conversa: ${title}` })).toContainText('Combinado.')
  await expect(ticket.getByLabel('Escrever mensagem')).toHaveValue('')
  await verFoto(ticket)
  await axe(cust, 'portal com chamado', testInfo.project.name)
  await noHorizontalScroll(cust, 'portal com chamado')
  // A resposta chega sozinha à tela da equipe, sem recarregar (ADR 0050).
  await expect(staffTicket.getByTestId('ticket-conversation')).toContainText('Combinado.', { timeout: 20_000 })
  await page.reload()
  await expect(staffTicket.getByTestId('ticket-conversation')).toContainText('Combinado.')
  // A equipe resolve; o cliente avalia o atendimento uma vez, e a equipe vê (ADR 0040).
  await staffTicket.getByRole('button', { name: `Atualizar chamado ${title}` }).click()
  const edit = page.getByTestId(`ticket-edit-${title}`)
  await edit.getByLabel('Responsável').selectOption({ label: 'Eu' })
  await edit.getByRole('button', { name: 'Definir responsável' }).click()
  await expect(staffTicket).toContainText('responsável: Ana')
  // Visita técnica (ADR 0042): a equipe agenda; o cliente vê data e período, sem técnico nem o serviço; a equipe cancela.
  const day = new Date(Date.now() + 5 * 86_400_000)
  const pad = (n: number) => String(n).padStart(2, '0')
  await reveal(staffTicket, `Nova ordem de serviço: ${title}`)
  const woForm = page.getByTestId(`work-order-form-${title}`)
  await woForm.getByLabel('Técnico da visita').selectOption({ label: 'Eu' })
  await woForm.getByLabel('Data da visita').fill(`${day.getFullYear()}-${pad(day.getMonth() + 1)}-${pad(day.getDate())}`)
  await woForm.getByLabel('Período').selectOption({ label: 'Tarde' })
  await woForm.getByLabel('Serviço a fazer').fill('Trocar disjuntor interno')
  await woForm.getByRole('button', { name: 'Agendar ordem de serviço' }).click()
  const wos = page.getByTestId(`work-orders-${title}`)
  await expect(wos.getByTestId('work-order-status')).toHaveText('Agendada')
  // Daqui em diante a equipe trabalha e a tela do cliente muda sem recarregar (ADR 0053).
  await expect(ticket.getByTestId('portal-ticket-visits')).toHaveText(
    `Visita técnica marcada: ${pad(day.getDate())}/${pad(day.getMonth() + 1)}/${day.getFullYear()} · Tarde`,
    { timeout: 20_000 },
  )
  const visitDay = `${pad(day.getDate())}/${pad(day.getMonth() + 1)}/${day.getFullYear()} · Tarde`
  await expect(ticket.getByTestId('portal-ticket-unread')).toHaveText(`Visita marcada: ${visitDay}`)
  await expect(ticket).not.toContainText('Trocar disjuntor interno')
  await expect(ticket).not.toContainText('Ana')
  await axe(cust, 'portal com visita', testInfo.project.name)
  await wos.getByRole('button', { name: 'Atualizar ordem de serviço Trocar disjuntor interno' }).click()
  await wos.getByLabel('Estado da ordem').selectOption({ label: 'Cancelada' })
  await wos.getByLabel('Motivo do cancelamento').fill('Cliente resolveu no disjuntor')
  await wos.getByRole('button', { name: 'Salvar ordem' }).click()
  await expect(wos.getByTestId('work-order-status')).toHaveText('Cancelada')
  await expect(ticket.getByTestId('portal-ticket-visits')).toHaveCount(0, { timeout: 20_000 })
  await expect(ticket.getByTestId('portal-ticket-unread')).toHaveText(`Visita cancelada: ${visitDay}`)
  await expect(ticket).not.toContainText('Cliente resolveu no disjuntor')
  await edit.getByLabel('Estado').selectOption({ label: 'Resolvido' })
  await edit.getByLabel('Resolução').fill('Disjuntor trocado')
  await edit.getByRole('button', { name: 'Salvar' }).click()
  await expect(edit).toHaveCount(0)
  await expect(ticket.getByTestId('portal-ticket-unread').getByRole('listitem')).toHaveText([`Visita cancelada: ${visitDay}`, 'Chamado resolvido'], { timeout: 20_000 })
  await noHorizontalScroll(cust, 'portal com duas novidades')
  await axe(cust, 'portal com duas novidades', testInfo.project.name)
  await ticket.getByRole('button', { name: `Marcar como visto em ${title}` }).click()
  await expect(ticket.getByTestId('portal-ticket-unread')).toHaveCount(0)
  const rating = ticket.getByTestId('portal-rating-form')
  await rating.getByRole('button', { name: `Enviar avaliação de ${title}` }).click()
  await expect(rating).toContainText('Escolha uma nota de 1 a 5.')
  await axe(cust, 'portal com avaliação', testInfo.project.name)
  await rating.getByLabel('4 — Bom').check()
  await rating.getByLabel('Comentário (opcional)').fill('Rápidos e educados.')
  await rating.getByRole('button', { name: `Enviar avaliação de ${title}` }).click()
  await expect(ticket.getByTestId('portal-ticket-rating')).toHaveText('Sua avaliação: 4 de 5 · “Rápidos e educados.”')
  await expect(ticket.getByTestId('portal-rating-form')).toHaveCount(0)
  await cust.reload()
  await expect(ticket.getByTestId('portal-ticket-rating')).toContainText('4 de 5')
  await noHorizontalScroll(cust, 'portal com avaliação')
  await page.reload()
  await expect(staffTicket.getByTestId('ticket-rating')).toContainText('Avaliação do cliente: 4 de 5 · “Rápidos e educados.”')
  await axe(page, 'projeto com avaliação', testInfo.project.name)
  // Painel das avaliações na página de chamados (ADR 0041).
  await page.goto('/chamados')
  const ratings = page.getByTestId('ticket-ratings')
  await expect(ratings.getByTestId('ticket-ratings-average')).toContainText(/Média \d,\d de 5/)
  const mine = ratings.getByTestId('ticket-ratings-items').getByRole('link', { name: new RegExp(title) })
  await expect(mine).toContainText('Nota 4 de 5')
  await expect(mine).toContainText('“Rápidos e educados.”')
  await ratings.getByLabel('Período').selectOption({ label: 'Últimos 12 meses' })
  await expect(mine).toBeVisible()
  await noHorizontalScroll(page, 'painel de avaliações')
  await axe(page, 'painel de avaliações', testInfo.project.name)
  const stored = await storedInBrowser(cust)
  expect({ ...stored, raw: '' }).toEqual({ local: 0, session: [], raw: '', idb: 0 })
  await custCtx.close()
})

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

  // A proprietária tira do portal: some para o cliente na hora, sem recarregar (ADR 0053).
  await list.getByRole('button', { name: `Tirar do portal: contrato-${tag}.pdf` }).click()
  await expect(list.getByTestId('document-published')).toHaveCount(0)
  await expect(cust.getByText('A empresa ainda não compartilhou documentos com você.')).toBeVisible({ timeout: 20_000 })

  // E vê a conta criada no cliente (link da oportunidade para o cliente; a lista de clientes é paginada).
  await page.getByRole('link', { name: customerName, exact: true }).click()
  await expect(page.getByTestId('portal-accounts')).toContainText(customerEmail)
  await expect(page.getByTestId('portal-invites').getByTestId('portal-invite-redeemed')).toHaveCount(1)
  await custCtx.close()
})

// A equipe manda foto no chamado do portal (ADR 0043); o cliente vê como "Foto da empresa", sem a localização.
test('portal: a equipe envia foto no chamado', async ({ page, browser }, testInfo) => {
  test.setTimeout(['webkit', 'firefox'].includes(testInfo.project.name) ? 240_000 : 120_000)
  const tag = `${testInfo.project.name}-foto-${Date.now().toString(36)}`
  const title = `Foto da equipe ${tag}`
  await login(page, seed.ownerA)
  await page.getByRole('button', { name: seed.tenantAName }).click()
  await page.getByRole('link', { name: 'Clientes' }).click()
  await page.getByLabel('Nome do cliente').fill(`Cliente Foto ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar cliente' }).click()
  await page.getByRole('button', { name: 'Gerar link de convite' }).click()
  const inviteUrl = await page.getByLabel('Link de convite').inputValue()
  await page.getByLabel('Título do lead').fill(`Usina ${tag}`)
  await page.getByRole('button', { name: 'Cadastrar lead' }).click()
  await expect(page).toHaveURL(/\/oportunidades\/[0-9a-f-]{36}$/)
  const projectId = await acceptProposal(page, `Proposta ${tag}`)

  const custCtx = await browser.newContext()
  const cust = await custCtx.newPage()
  await redeem(cust, inviteUrl, `foto-${tag}@exemplo.test`)
  await cust.getByRole('link', { name: 'Entrar' }).click()
  await login(cust, `foto-${tag}@exemplo.test`, customerPassword)
  await expect(cust).toHaveURL(/\/portal$/)
  await cust.getByRole('button', { name: 'Abrir chamado' }).click()
  await cust.getByLabel('Assunto').fill(title)
  await cust.getByLabel('O que está acontecendo?').fill('Quero ver como ficou.')
  await cust.getByRole('button', { name: 'Enviar chamado' }).click()
  const ticket = cust.getByTestId('portal-ticket-list').locator('> li')
  await expect(ticket).toHaveCount(1)

  // A equipe manda a foto com a localização no EXIF; ela sai do arquivo antes do envio.
  await page.goto(`/projetos/${projectId}`)
  const staffTicket = page.getByTestId('tickets').locator('> li', { hasText: title })
  const bloco = (m: number, body: string) => Buffer.concat([Buffer.from([0xff, m, 0, body.length + 2]), Buffer.from(body, 'latin1')])
  const exif = (n: string, rest: string) => bloco(0xe1, `Exif\0\0MM\0\x2a\0\0\0\x08\0${n}\x01\x12\0\x03\0\0\0\x01\0\x06\0\0${rest}`)
  await reveal(staffTicket, `Responder ao cliente: ${title}`)
  await staffTicket.getByLabel('Foto para o cliente (JPG ou PNG, até 10 MB)').setInputFiles({
    name: `servico-${tag}.jpg`,
    mimeType: 'image/jpeg',
    buffer: Buffer.concat([Buffer.from([0xff, 0xd8]), exif('\x02', '\x88\x25\0\x04\0\0\0\x01\0\0\0\x26\0\0\0\0-23.5505'), imagem]),
  })
  await staffTicket.getByRole('button', { name: `Enviar foto em ${title}` }).click()
  await expect(staffTicket.getByTestId('photo-available')).toBeVisible({ timeout: 30_000 })
  await expect(staffTicket.getByTestId('photo-origin')).toHaveText('Enviada pela equipe')
  await axe(page, 'projeto com foto da equipe', testInfo.project.name)

  await cust.reload()
  await expect(ticket.getByTestId('photo-origin')).toHaveText('Foto da empresa')
  await expect(ticket.getByTestId('portal-ticket-unread')).toHaveText('Foto nova da empresa')
  await ticket.getByRole('button', { name: `Ver foto servico-${tag}.jpg` }).click()
  const img = ticket.getByRole('img', { name: `Foto da empresa no chamado: servico-${tag}.jpg` })
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0)
  const [file] = await Promise.all([cust.waitForEvent('download'), ticket.getByRole('button', { name: `Baixar foto servico-${tag}.jpg` }).click()])
  expect(readFileSync(await file.path()).includes(Buffer.from('-23.5505'))).toBe(false)
  // A vaga do cliente continua livre.
  await reveal(ticket, `Responder: ${title}`)
  await expect(ticket.getByLabel('Foto do problema (JPG ou PNG, até 10 MB)')).toBeVisible()
  await axe(cust, 'portal com foto da empresa', testInfo.project.name)
  await noHorizontalScroll(cust, 'portal com foto da empresa')
  await custCtx.close()
})
