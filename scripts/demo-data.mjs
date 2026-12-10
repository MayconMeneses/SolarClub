// Preenche a empresa de demonstração com uma história completa, pela API de verdade (as mesmas regras e permissões da
// tela). Tudo fictício. Chamado por scripts/demo.ps1; com clientes já cadastrados, não faz nada.
import { createHash } from 'node:crypto'

const base = process.env.DEMO_URL ?? 'http://localhost:4180'
const password = process.env.SEED_PASSWORD ?? ''
if (!['localhost', '127.0.0.1'].includes(new URL(base).hostname)) throw new Error('demo-data: só no próprio computador')
if (password.length < 15) throw new Error('demo-data: SEED_PASSWORD ausente ou curta')

const day = (n) => {
  const d = new Date()
  d.setDate(d.getDate() + n)
  return new Intl.DateTimeFormat('sv-SE', { timeZone: 'America/Sao_Paulo' }).format(d)
}

/** Sessão de uma pessoa: cada passo é feito por quem faria na vida real. */
async function login(email) {
  let cookie = ''
  let csrf = ''
  async function call(method, path, body) {
    const res = await fetch(`${base}/api/v1${path}`, {
      method,
      headers: {
        Origin: base,
        ...(cookie && { Cookie: cookie }),
        ...(csrf && { 'X-CSRF-Token': csrf }),
        ...(body !== undefined && { 'Content-Type': 'application/json' }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    const set = res.headers.getSetCookie().find((c) => c.startsWith('__Host-session='))
    if (set) cookie = set.split(';')[0]
    const text = await res.text()
    if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${text}`)
    return text ? JSON.parse(text) : null
  }
  await call('POST', '/auth/login', { email, password })
  const info = await call('GET', '/auth/session')
  csrf = info.csrf_token
  return {
    member: info.active_tenant?.membership_id,
    get: (p) => call('GET', p),
    post: (p, b) => call('POST', p, b),
    put: (p, b) => call('PUT', p, b),
    patch: (p, b) => call('PATCH', p, b),
  }
}

/** PDF de uma página, legível, marcado como fictício. */
function pdf(title, lines) {
  const esc = (s) => s.replace(/[\\()]/g, '\\$&')
  const body = ['BT /F1 20 Tf 60 770 Td', `(${esc(title)}) Tj`, '/F1 11 Tf 0 -20 Td', '(DOCUMENTO FICTÍCIO - DEMONSTRAÇÃO) Tj']
  for (const l of lines) body.push('0 -22 Td', `(${esc(l)}) Tj`)
  body.push('ET')
  const stream = body.join('\n')
  const objs = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>',
    `<< /Length ${Buffer.byteLength(stream, 'latin1')} >>\nstream\n${stream}\nendstream`,
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>',
  ]
  let out = '%PDF-1.4\n'
  const at = objs.map((o, i) => {
    const pos = Buffer.byteLength(out, 'latin1')
    out += `${i + 1} 0 obj\n${o}\nendobj\n`
    return pos
  })
  const xref = Buffer.byteLength(out, 'latin1')
  out += `xref\n0 ${objs.length + 1}\n0000000000 65535 f \n${at.map((p) => `${String(p).padStart(10, '0')} 00000 n \n`).join('')}`
  out += `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`
  return Buffer.from(out, 'latin1')
}

async function upload(who, opp, kind, name, data) {
  const intent = await who.post(`/opportunities/${opp}/documents/upload-intents`, { kind, original_name: name, content_type: 'application/pdf', size: data.length })
  const res = await fetch(new URL(intent.upload_url, base), { method: 'PUT', headers: { 'Content-Type': 'application/pdf', Origin: base }, body: data })
  if (!res.ok) throw new Error(`envio de ${name}: ${res.status}`)
  await who.post(`/documents/${intent.document.id}/complete`, { sha256: createHash('sha256').update(data).digest('hex') })
  for (let i = 0; i < 40; i++) {
    const list = await who.get(`/opportunities/${opp}/documents`)
    if (list.items.find((d) => d.id === intent.document.id)?.status === 'verified') return intent.document.id
    await new Promise((r) => setTimeout(r, 1000))
  }
  throw new Error(`${name} não foi verificado: confira o worker`)
}

const ana = await login('proprietaria@demo.test')
if ((await ana.get('/customers')).items.length > 0) {
  console.log('dados de demonstração já existem; nada mudou')
  process.exit(0)
}
const vitor = await login('vendedor@demo.test')
const eva = await login('engenharia@demo.test')
const fabio = await login('financeiro@demo.test')
const paula = await login('posvenda@demo.test')
const tiago = await login('tecnico@demo.test')

async function customer(kind, name, contact, opp) {
  const c = await vitor.post('/customers', { kind, display_name: name })
  await vitor.post(`/customers/${c.id}/contacts`, contact)
  const o = await vitor.post('/opportunities', { customer_id: c.id, ...opp })
  return { c, o }
}
async function stage(o, stageName, extra = {}) {
  const cur = await vitor.get(`/opportunities/${o.id}`)
  const base = { version: cur.version, title: cur.title, stage: stageName, owner_membership_id: cur.owner_membership_id, estimated_value_cents: cur.estimated_value_cents ?? null, next_action: cur.next_action ?? null, next_action_due: cur.next_action_due ?? null, lost_reason: null }
  return vitor.patch(`/opportunities/${o.id}`, { ...base, ...extra })
}
async function proposal(o, title, kw, modules, { send = true, accept = false } = {}) {
  const p = await vitor.post(`/opportunities/${o.id}/proposals`, { title })
  const v = `/proposals/${p.id}/versions/1`
  await vitor.put(v, {
    revision: 1,
    valid_until: day(15),
    notes: 'Preço com instalação. Homologação conforme o prazo da distribuidora.',
    lines: [
      { description: 'Módulo fotovoltaico 550 W', quantity: String(modules), unit: 'un', unit_price_cents: 89_000 },
      { description: `Inversor ${kw} kW`, quantity: '1', unit: 'un', unit_price_cents: kw * 98_000 },
      { description: 'Estrutura e cabeamento', quantity: '1', unit: 'kit', unit_price_cents: modules * 19_000 },
      { description: 'Instalação e homologação', quantity: '1', unit: 'serv', unit_price_cents: modules * 29_500 },
    ],
  })
  if (send) await vitor.post(`${v}/send`)
  return accept ? vitor.post(`${v}/accept`) : null
}

// Checklist da casa, publicado uma vez e usado nos projetos.
const tpl = await ana.post('/checklist-templates', { name: 'Entrega da instalação (exemplo)' })
await ana.put(`/checklist-templates/${tpl.id}/versions/1`, {
  revision: 1,
  requirements_source: 'Exemplo fictício da demonstração. Os requisitos reais são definidos pela empresa e pelo responsável técnico.',
  items: [
    { label: 'Local limpo e sem sobra de material', kind: 'check', required: true, help_text: null },
    { label: 'Cliente orientado sobre o uso do sistema', kind: 'check', required: true, help_text: null },
    { label: 'Observações da entrega', kind: 'text', required: false, help_text: 'O que o cliente perguntou ou pediu.' },
  ],
})
await ana.post(`/checklist-templates/${tpl.id}/versions/1/publish`, { revision: 2 })

/** Instalação até o estado pedido. */
async function installation(prj, target, visitDay) {
  const root = `/projects/${prj}/installations`
  let inst = await ana.post(root)
  const ref = `${root}/${inst.id}`
  await ana.put(`${ref}/team/${tiago.member}`)
  await ana.post(`${ref}/visits`, { visit_date: day(visitDay), period: 'morning', notes: 'Levar escada e EPI' })
  const move = async (status) => {
    inst = (await ana.get(root)).items.find((i) => i.id === inst.id)
    await ana.patch(ref, { version: inst.version, status, blocked_reason: null, cancel_reason: null })
  }
  const steps = ['team_confirmed', 'material_checked', 'in_field', 'completed']
  for (const s of steps.slice(0, steps.indexOf(target) + 1)) {
    if (s === 'completed') {
      const ck = await ana.post(`/projects/${prj}/checklists`, { template_id: tpl.id, survey_id: null, installation_id: inst.id })
      for (const item of ck.items) {
        const cur = (await ana.get(`/projects/${prj}/checklists`)).items.find((x) => x.id === ck.id)
        await ana.put(`/projects/${prj}/checklists/${ck.id}/items/${item.item_id}`, { version: cur.version, checked: item.kind === 'check' ? true : null, text_value: item.kind === 'text' ? 'Cliente pediu ajuda para ver a geração pelo celular.' : null, document_id: null })
      }
      const done = (await ana.get(`/projects/${prj}/checklists`)).items.find((x) => x.id === ck.id)
      await ana.post(`/projects/${prj}/checklists/${ck.id}/complete`, { version: done.version })
    }
    await move(s)
  }
  return inst.id
}

// 1. Padaria: projeto entregue, com portal e chamado do cliente.
const padaria = await customer('company', 'Padaria Sol Nascente', { name: 'Carla Souza', email: 'carla@exemplo.test', phone: '(34) 90000-0001' }, { title: 'Usina 12 kWp no telhado', estimated_value_cents: 5_000_000 })
await vitor.post(`/opportunities/${padaria.o.id}/activities`, { kind: 'visit', body: 'Visita feita. Telhado voltado para o norte, sem sombra.' })
const contrato = await upload(ana, padaria.o.id, 'contract', 'Contrato Padaria Sol Nascente.pdf', pdf('Contrato de instalação', ['Cliente: Padaria Sol Nascente', 'Sistema: 22 módulos e inversor de 12 kW', 'Empresa: Solar Demonstração']))
await ana.put(`/documents/${contrato}/customer-publication`)
const prjPadaria = await proposal(padaria.o, 'Proposta 12 kWp', 12, 22, { accept: true })
await ana.post(`/projects/${prjPadaria.id}/members`, { membership_id: tiago.member })
await ana.post(`/projects/${prjPadaria.id}/members`, { membership_id: eva.member })
await ana.put(`/projects/${prjPadaria.id}/site`, { version: null, label: 'Loja', address: 'Rua Fictícia, 100, Centro', utility_name: 'Distribuidora Exemplo', uc_number: '000000000', tariff_class: 'commercial', connection_type: 'three_phase', avg_monthly_kwh: 1450 })
await ana.post(`/projects/${prjPadaria.id}/facts`, { kind: 'utility_approved', occurred_on: day(-6), evidence_source: 'Parecer de acesso (fictício)', protocol_number: 'EX-2026-001' })
const instPadaria = await installation(prjPadaria.id, 'completed', -1)
await ana.post(`/projects/${prjPadaria.id}/assets`, { kind: 'inverter', manufacturer: 'Fabricante Exemplo', model: 'INV-12K', serial: 'DEMO-INV-0001', installation_id: instPadaria })
for (let i = 1; i <= 4; i++) await ana.post(`/projects/${prjPadaria.id}/assets`, { kind: 'module', manufacturer: 'Fabricante Exemplo', model: 'MOD-550', serial: `DEMO-MOD-000${i}`, installation_id: instPadaria })
for (const [description, category, origin, amount_cents] of [
  ['Módulos e inversor', 'equipment', 'invoice', 2_450_000],
  ['Equipe de instalação', 'labor', 'manual', 380_000],
  ['Frete', 'logistics', 'receipt', 62_000],
]) await fabio.post(`/projects/${prjPadaria.id}/costs`, { description, category, origin, amount_cents, ...(origin !== 'manual' && { origin_ref: 'Documento fictício 001' }) })

const invite = await ana.post(`/customers/${padaria.c.id}/portal-invites`)
const redeem = await fetch(`${base}/api/v1/portal/invites/redeem`, { method: 'POST', headers: { Origin: base, 'Content-Type': 'application/json' }, body: JSON.stringify({ token: invite.url.split('#')[1], display_name: 'Carla Souza', email: 'cliente@demo.test', password }) })
if (!redeem.ok) throw new Error(`conta do portal: ${redeem.status} ${await redeem.text()}`)
const carla = await login('cliente@demo.test')
const chamado = await carla.post('/portal/tickets', { project_id: prjPadaria.id, title: 'Aplicativo não mostra a geração', description: 'Desde ontem o aplicativo aparece zerado, mas a luz do inversor está verde.' })
const chamadoUrl = `/projects/${prjPadaria.id}/tickets/${chamado.id}`
await paula.post(`${chamadoUrl}/messages`, { body: 'Oi, Carla! Deve ser a internet do inversor. Você trocou o roteador ou a senha do wi-fi?' })
await carla.post(`/portal/tickets/${chamado.id}/messages`, { body: 'Troquei a senha, sim! Como faço para arrumar?' })
await carla.post('/portal/tickets', { project_id: prjPadaria.id, title: 'Quando devo limpar os módulos?', description: 'Queria saber se precisa de limpeza e de quanto em quanto tempo.' })

// Chamado da equipe, com ordem de serviço agendada (interno: não aparece no portal).
let interno = await paula.post(`/projects/${prjPadaria.id}/tickets`, { title: 'Revisar aperto dos conectores', description: 'Revisão preventiva combinada na entrega.', opened_via: 'internal', priority: 'low', asset_id: null, next_action: 'Fazer a visita', next_action_due: day(5) })
interno = await paula.patch(`/projects/${prjPadaria.id}/tickets/${interno.id}`, { version: interno.version, title: interno.title, description: interno.description, priority: 'low', status: 'triaged', next_action: 'Fazer a visita', next_action_due: day(5), resolution: null, note: null })
await paula.put(`/projects/${prjPadaria.id}/tickets/${interno.id}/assignee`, { version: interno.version, membership_id: tiago.member })
await paula.post(`/projects/${prjPadaria.id}/tickets/${interno.id}/work-orders`, { technician_membership_id: tiago.member, scheduled_date: day(5), period: 'morning', description: 'Conferir conectores e fixação.' })

// 2. Mercado: projeto em andamento, com instalação marcada e pendência externa.
const mercado = await customer('company', 'Mercado Bom Preço', { name: 'Roberto Lima', email: 'roberto@exemplo.test', phone: '(34) 90000-0002' }, { title: 'Usina 30 kWp', estimated_value_cents: 11_500_000 })
const prjMercado = await proposal(mercado.o, 'Proposta 30 kWp', 30, 55, { accept: true })
await ana.post(`/projects/${prjMercado.id}/members`, { membership_id: tiago.member })
await ana.post(`/projects/${prjMercado.id}/members`, { membership_id: eva.member })
await ana.put(`/projects/${prjMercado.id}/site`, { version: null, label: 'Galpão', address: 'Avenida Exemplo, 2500', utility_name: 'Distribuidora Exemplo', uc_number: '111111111', tariff_class: 'commercial', connection_type: 'three_phase', avg_monthly_kwh: 3900 })
await ana.post(`/projects/${prjMercado.id}/pendings`, { title: 'Parecer de acesso da distribuidora', source: 'utility', status: 'waiting_external', next_action: 'Cobrar retorno no protocolo', next_action_due: day(2), protocol_number: 'EX-2026-014' })
await ana.post(`/projects/${prjMercado.id}/pendings`, { title: 'Cliente enviar foto do padrão de entrada', source: 'customer', status: 'open', next_action: 'Pedir pelo telefone', next_action_due: day(-1) })
await installation(prjMercado.id, 'material_checked', 1)
await ana.post(`/projects/${prjMercado.id}/checklists`, { template_id: tpl.id, survey_id: null, installation_id: null })
await fabio.post(`/projects/${prjMercado.id}/costs`, { description: 'Entrada do fornecedor', category: 'equipment', origin: 'supplier_quote', origin_ref: 'Orçamento fictício 014', amount_cents: 3_200_000 })

// 3. Residência: engenharia, vistoria marcada.
const andrade = await customer('person', 'Família Andrade', { name: 'Helena Andrade', email: 'helena@exemplo.test' }, { title: 'Residência 6 kWp', estimated_value_cents: 2_600_000 })
const prjAndrade = await proposal(andrade.o, 'Proposta 6 kWp', 6, 11, { accept: true })
await ana.post(`/projects/${prjAndrade.id}/members`, { membership_id: eva.member })
await ana.post(`/projects/${prjAndrade.id}/surveys`, { scheduled_for: day(3), assignee_membership_id: eva.member })

// 4 a 8. Funil comercial em cada etapa.
const clinica = await customer('company', 'Clínica Vida Leve', { name: 'Dra. Paula Reis', email: 'paula@exemplo.test' }, { title: 'Usina 18 kWp', estimated_value_cents: 7_200_000, next_action: 'Ligar para tirar dúvidas da proposta', next_action_due: day(0) })
await proposal(clinica.o, 'Proposta 18 kWp', 18, 33)
await stage(clinica.o, 'negotiation')
const oficina = await customer('company', 'Oficina do Beto', { name: 'Beto Martins', phone: '(34) 90000-0005' }, { title: 'Usina 9 kWp', estimated_value_cents: 3_800_000, next_action: 'Enviar a proposta', next_action_due: day(1) })
await proposal(oficina.o, 'Proposta 9 kWp', 9, 17, { send: false })
await stage(oficina.o, 'proposal')
const escola = await customer('company', 'Escola Pequeno Saber', { name: 'Marta Dias', email: 'marta@exemplo.test' }, { title: 'Usina 22 kWp', estimated_value_cents: 8_900_000, next_action: 'Pedir as contas de luz', next_action_due: day(-2) })
await stage(escola.o, 'qualified')
await vitor.post(`/opportunities/${escola.o.id}/tasks`, { title: 'Conferir área livre do telhado', due_date: day(1) })
await vitor.post(`/opportunities/${escola.o.id}/activities`, { kind: 'call', body: 'Diretora interessada. Pediu para ver com o conselho.' })
await customer('person', 'Sítio Boa Vista', { name: 'Seu Antônio', phone: '(34) 90000-0007' }, { title: 'Bombeamento e casa, 8 kWp', estimated_value_cents: 3_400_000, next_action: 'Primeiro contato', next_action_due: day(1) })
const condominio = await customer('company', 'Condomínio Jardim das Flores', { name: 'Síndica Lúcia' }, { title: 'Área comum 15 kWp', estimated_value_cents: 6_100_000 })
await stage(condominio.o, 'lost', { lost_reason: 'Assembleia adiou para o ano que vem.' })

console.log('dados de demonstração criados')
