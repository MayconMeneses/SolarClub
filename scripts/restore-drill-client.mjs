// Cliente do exercício de restore (docs/runbooks/backup-e-restore.md). Só dados sintéticos e ambiente local.
//
//   node scripts/restore-drill-client.mjs prepare --api URL --origin URL --email E --state ARQ
//     Antes do backup, na demonstração: entra (senha em DRILL_PASSWORD), envia 3 PDFs sintéticos, espera a
//     verificação, prova o download e deixa uma intenção de envio aberta (link de 10 min). Grava em ARQ o cookie,
//     o token CSRF, os documentos (id e SHA-256) e o link aberto. ARQ tem credencial: fica fora do repositório e é
//     apagado no fim do exercício.
//   node scripts/restore-drill-client.mjs check --api URL --origin URL --state ARQ --keys original|lost
//     Depois do restore, na API ligada ao banco restaurado: confere sessão antiga, CSRF antigo, link de envio
//     antigo, escrita nova e o download de cada documento com o mesmo SHA-256. Código de saída 1 se algo falhar.
import { createHash, randomBytes } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'

const [mode, ...rest] = process.argv.slice(2)
const opt = {}
for (let i = 0; i < rest.length; i += 2) opt[rest[i].replace(/^--/, '')] = rest[i + 1]
const sha = (buf) => createHash('sha256').update(buf).digest('hex')

function client(api, origin, cookie = '') {
  const jar = { cookie }
  async function call(method, path, { json, body, type, csrf } = {}) {
    const headers = { Origin: origin, 'Sec-Fetch-Site': 'same-origin' }
    if (jar.cookie) headers.Cookie = jar.cookie
    if (csrf) headers['X-CSRF-Token'] = csrf
    if (json !== undefined) { headers['Content-Type'] = 'application/json'; body = JSON.stringify(json) }
    if (type) headers['Content-Type'] = type
    const url = path.startsWith('http') ? path : api + path
    const res = await fetch(url, { method, headers, body, redirect: 'manual' })
    const set = res.headers.get('set-cookie')
    if (set && set.startsWith('__Host-session=')) jar.cookie = set.split(';')[0]
    const buf = Buffer.from(await res.arrayBuffer())
    return { status: res.status, buf, json: () => JSON.parse(buf.toString('utf8')) }
  }
  return { call, jar }
}

// PDF mínimo com conteúdo aleatório: cada execução gera arquivos diferentes.
function syntheticPdf(label) {
  const text = `exercicio de restore ${label} ${randomBytes(8).toString('hex')}`
  return Buffer.from(`%PDF-1.4\n1 0 obj<<>>endobj\n% ${text}\ntrailer<<>>\n%%EOF\n`)
}

async function upload(c, csrf, oppId, label) {
  const data = syntheticPdf(label)
  const r = await c.call('POST', `/api/v1/opportunities/${oppId}/documents/upload-intents`, {
    csrf, json: { kind: 'energy_bill', original_name: `restore-${label}.pdf`, content_type: 'application/pdf', size: data.length },
  })
  if (r.status !== 201) throw new Error(`intenção de envio: ${r.status} ${r.buf}`)
  const intent = r.json()
  return { intent, data }
}

async function prepare() {
  const c = client(opt.api, opt.origin)
  let r = await c.call('POST', '/api/v1/auth/login', { json: { email: opt.email, password: process.env.DRILL_PASSWORD } })
  if (r.status !== 200) throw new Error(`login: ${r.status}`)
  r = await c.call('GET', '/api/v1/auth/session')
  const session = r.json()
  if (!session.active_tenant) throw new Error('sessão sem empresa ativa')
  const csrf = session.csrf_token
  // Cliente e oportunidade sintéticos só para o exercício.
  r = await c.call('POST', '/api/v1/customers', { csrf, json: { kind: 'company', display_name: 'Exercício de restore (fictício)' } })
  if (r.status !== 201) throw new Error(`criar cliente: ${r.status} ${r.buf}`)
  r = await c.call('POST', '/api/v1/opportunities', { csrf, json: { customer_id: r.json().id, title: 'Exercício de restore' } })
  if (r.status !== 201) throw new Error(`criar oportunidade: ${r.status} ${r.buf}`)
  const opp = r.json()
  const docs = []
  for (const label of ['a', 'b', 'c']) {
    const { intent, data } = await upload(c, csrf, opp.id, label)
    let p = await c.call('PUT', intent.upload_url, { body: data, type: 'application/pdf' })
    if (p.status !== 204) throw new Error(`envio: ${p.status}`)
    p = await c.call('POST', `/api/v1/documents/${intent.document.id}/complete`, { csrf, json: { sha256: sha(data) } })
    if (p.status !== 200) throw new Error(`concluir: ${p.status}`)
    docs.push({ id: intent.document.id, sha256: sha(data) })
  }
  // O worker da demonstração verifica os documentos (quarentena -> verificado).
  for (let i = 0; i < 60; i++) {
    r = await c.call('GET', `/api/v1/opportunities/${opp.id}/documents`)
    const items = r.json().items ?? r.json()
    const ok = docs.every((d) => items.find((x) => x.id === d.id)?.status === 'verified')
    if (ok) break
    if (i === 59) throw new Error('documentos não verificados em 60 s (o worker da demonstração está ligado?)')
    await new Promise((s) => setTimeout(s, 1000))
  }
  r = await c.call('POST', `/api/v1/documents/${docs[0].id}/download-url`, { csrf })
  const dl = await c.call('GET', r.json().url)
  if (dl.status !== 200 || sha(dl.buf) !== docs[0].sha256) throw new Error('download antes do backup')
  const open = await upload(c, csrf, opp.id, 'aberto')
  writeFileSync(opt.state, JSON.stringify({
    cookie: c.jar.cookie, csrf, opportunityId: opp.id, docs,
    openUpload: { url: open.intent.upload_url, data: open.data.toString('base64'), createdAt: new Date().toISOString() },
  }))
  console.log(`prepare PASS: 3 documentos verificados e baixados; 1 envio aberto; estado em ${opt.state}`)
}

async function check() {
  const st = JSON.parse(readFileSync(opt.state, 'utf8'))
  const lost = opt.keys === 'lost'
  const c = client(opt.api, opt.origin, st.cookie)
  const results = []
  const gate = (name, pass, detail = '') => results.push({ name, state: pass === null ? 'NOT_RUN' : pass ? 'PASS' : 'FAIL', detail })

  let r = await c.call('GET', '/api/v1/auth/session')
  gate('sessão de antes do backup continua válida', r.status === 200, `status ${r.status}`)
  const fresh = r.status === 200 ? r.json().csrf_token : ''

  // CSRF antigo: vale com as chaves restauradas; com chaves novas tem de ser recusado (403).
  const probe = syntheticPdf('csrf')
  r = await c.call('POST', `/api/v1/opportunities/${st.opportunityId}/documents/upload-intents`, {
    csrf: st.csrf, json: { kind: 'energy_bill', original_name: 'restore-csrf.pdf', content_type: 'application/pdf', size: probe.length },
  })
  gate(lost ? 'CSRF antigo recusado com chave nova' : 'CSRF antigo aceito com a chave restaurada', lost ? r.status === 403 : r.status === 201, `status ${r.status}`)

  // Link de envio aberto antes do backup (10 min): prova a STORAGE_SIGNING_KEY.
  const age = (Date.now() - Date.parse(st.openUpload.createdAt)) / 60000
  if (age >= 9.5) {
    gate('link de envio antigo', null, `aberto há ${age.toFixed(1)} min, além do prazo de 10 min`)
  } else {
    r = await c.call('PUT', st.openUpload.url, { body: Buffer.from(st.openUpload.data, 'base64'), type: 'application/pdf' })
    gate(lost ? 'link de envio antigo recusado com chave nova' : 'link de envio antigo aceito com a chave restaurada',
      lost ? r.status === 403 : r.status === 204, `status ${r.status}, aberto há ${age.toFixed(1)} min`)
  }

  // Escrita nova com o token atual: envio completo no armazenamento restaurado.
  const { intent, data } = await upload(c, fresh, st.opportunityId, 'depois')
  r = await c.call('PUT', intent.upload_url, { body: data, type: 'application/pdf' })
  const put = r.status
  r = await c.call('POST', `/api/v1/documents/${intent.document.id}/complete`, { csrf: fresh, json: { sha256: sha(data) } })
  gate('escrita nova (envio e conclusão) no ambiente restaurado', put === 204 && r.status === 200, `envio ${put}, conclusão ${r.status}`)

  for (const d of st.docs) {
    r = await c.call('POST', `/api/v1/documents/${d.id}/download-url`, { csrf: fresh })
    let ok = false
    let detail = `link ${r.status}`
    if (r.status === 200) {
      const dl = await c.call('GET', r.json().url)
      ok = dl.status === 200 && sha(dl.buf) === d.sha256
      detail += `, download ${dl.status}, sha256 ${ok ? 'igual' : 'diferente'}`
    }
    gate(`documento ${d.id} baixado íntegro`, ok, detail)
  }
  for (const g of results) console.log(`${g.state.padEnd(7)} ${g.name} (${g.detail})`)
  const failed = results.filter((g) => g.state === 'FAIL').length
  console.log(failed ? `check FAIL: ${failed} falha(s)` : 'check PASS')
  process.exit(failed ? 1 : 0)
}

const run = { prepare, check }[mode]
if (!run) { console.error('uso: prepare | check (veja o cabeçalho)'); process.exit(2) }
run().catch((e) => { console.error(`FAIL ${e.message}`); process.exit(1) })
