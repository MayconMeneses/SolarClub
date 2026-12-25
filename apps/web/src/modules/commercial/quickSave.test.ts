import { VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { json, mockFetch, sessionFixture } from '@/test/fetchMock'

// Quem salva e já clica no botão seguinte, com a rede lenta: a tela não pode mandar a versão antiga do registro e
// receber "Outra pessoa alterou este registro". Aqui a releitura depois de salvar fica presa até o teste soltar.
let wrapper: VueWrapper | undefined
let slow = false
let release: (() => void)[] = []
let reload: (key: string) => Promise<void> = async () => {}
const read = async (body: () => unknown) => {
  if (slow) await new Promise<void>((r) => release.push(r))
  return json(200, body())
}
async function letGo() {
  slow = false
  while (release.length) {
    release.splice(0).forEach((r) => r())
    await flushPromises()
  }
}
const conflict = () => json(409, { type: 'about:blank', title: 'Conflito', status: 409, code: 'version_conflict' })

async function mountPage(load: () => Promise<{ default: object }>, props: Record<string, string>, codes: string[], routes: Parameters<typeof mockFetch>[0]) {
  vi.resetModules()
  const session = sessionFixture({ tenants: [], permissions: codes.map((code) => ({ code, scope: 'tenant' })) })
  const { calls } = mockFetch({ 'GET /api/v1/auth/session': () => json(200, session), ...routes })
  const { createQueryClient } = await import('@/app/queryClient')
  const { createAppRouter } = await import('@/app/router')
  const qc = createQueryClient()
  reload = (key) => qc.invalidateQueries({ queryKey: [key] })
  const { default: Page } = await load()
  wrapper = mount(Page, { props, attachTo: document.body, global: { plugins: [createPinia(), createAppRouter(qc), [VueQueryPlugin, { queryClient: qc }]] } })
  await vi.waitFor(() => expect(wrapper?.text()).not.toMatch(/Carregando/))
  await flushPromises()
  return calls
}
const button = (label: string, root: ParentNode = document.body) => {
  const b = [...root.querySelectorAll('button')].find((x) => x.textContent?.trim() === label)
  if (!b) throw new Error(`botão "${label}" não está na tela`)
  return b
}
async function press(label: string, inDialog = false) {
  const root = inDialog ? document.querySelector('[role="alertdialog"]') : document.body
  if (!root) throw new Error('confirmação não abriu')
  button(label, root).click()
  await flushPromises()
}
async function type(selector: string, value: string) {
  const el = document.querySelector<HTMLInputElement>(selector)
  if (!el) throw new Error(`campo ${selector} não está na tela`)
  el.value = value
  el.dispatchEvent(new Event('input'))
  await flushPromises()
}

describe('salvar e continuar sem esperar a releitura', () => {
  beforeEach(() => {
    slow = false
    release = []
  })
  afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
    vi.unstubAllGlobals()
  })

  it('proposta: salva o rascunho e envia em seguida', async () => {
    const v = { id: 'v1', number: 1, status: 'draft', revision: 1, valid_until: '2030-01-10', notes: null, subtotal_cents: 100, total_cents: 100, created_at: '2026-01-01T00:00:00Z', sent_at: null, accepted_at: null, lines: [{ position: 1, description: 'Kit', quantity: '1', unit: 'un', unit_price_cents: 100, total_cents: 100 }] }
    const base = '/api/v1/proposals/p1'
    const calls = await mountPage(() => import('./ProposalPage.vue'), { id: 'p1' }, ['proposal.record.read', 'proposal.record.write'], {
      [`GET ${base}`]: () => read(() => ({ id: 'p1', code: 'PRO-1', title: 'Obra', customer_name: 'Cliente', opportunity_id: 'o1', opportunity_title: 'Obra', versions: [v] })),
      [`GET ${base}/versions/1`]: () => read(() => ({ ...v })),
      [`PUT ${base}/versions/1`]: async (req) => {
        const body = (await req.json()) as { revision: number }
        if (body.revision !== v.revision) return conflict()
        v.revision++
        return json(200, { ...v })
      },
      [`POST ${base}/versions/1/send`]: () => {
        v.status = 'sent'
        return json(200, { ...v })
      },
    })
    slow = true
    await press('Salvar rascunho')
    await vi.waitFor(() => expect(button('Enviar versão').disabled).toBe(false))
    await press('Enviar versão')
    await press('Enviar versão', true)
    await vi.waitFor(() => expect(calls.filter((c) => c.method === 'PUT')).toHaveLength(2))
    await flushPromises()
    await letGo()
    expect(document.body.textContent).not.toContain('Outra pessoa alterou')
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1)
  })

  function checklist() {
    const v = { id: 'v1', number: 1, status: 'draft', revision: 1, requirements_source: 'Procedimento interno', published_at: null, published_by_name: null, updated_at: '2026-01-01T00:00:00Z', items: [{ id: 'i1', position: 1, label: 'Cabos', kind: 'check', required: true, help_text: null as string | null }] }
    const base = '/api/v1/checklist-templates/t1'
    const mounted = () =>
      mountPage(() => import('@/modules/checklists/ChecklistTemplatePage.vue'), { id: 't1' }, ['checklist.template.read', 'checklist.template.write'], {
        [`GET ${base}`]: () => read(() => ({ id: 't1', name: 'Modelo', archived: false, version: 1, versions: [v] })),
        [`GET ${base}/versions/1`]: () => read(() => structuredClone(v)),
        [`PUT ${base}/versions/1`]: async (req) => {
          const body = (await req.json()) as { revision: number; items: { label: string }[] }
          if (body.revision !== v.revision) return conflict()
          v.revision++
          v.items = v.items.map((it, i) => ({ ...it, label: body.items[i]?.label ?? it.label }))
          return json(200, structuredClone(v))
        },
        [`POST ${base}/versions/1/publish`]: () => {
          v.status = 'published'
          return json(200, structuredClone(v))
        },
      })
    return { v, mounted }
  }

  it('modelo de checklist: salva, publica em seguida e a versão sai', async () => {
    const calls = await checklist().mounted()
    slow = true
    await press('Salvar rascunho')
    await vi.waitFor(() => expect(button('Salvar rascunho').disabled).toBe(false))
    await press('Publicar versão')
    await press('Publicar versão', true)
    await vi.waitFor(() => expect(calls.filter((c) => c.method === 'PUT')).toHaveLength(2))
    await flushPromises()
    await letGo()
    expect(document.body.textContent).not.toContain('outra pessoa')
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1)
  })

  it('modelo de checklist: o que foi digitado depois de salvar não some com a releitura', async () => {
    await checklist().mounted()
    slow = true
    await press('Salvar rascunho')
    await type('#item-label-0', 'Cabos e conectores')
    await letGo()
    expect(document.querySelector<HTMLInputElement>('#item-label-0')?.value).toBe('Cabos e conectores')
  })

  it('modelo de checklist: mudança de outra pessoa ainda é mostrada, com o aviso', async () => {
    const { v, mounted } = checklist()
    await mounted()
    v.revision = 5
    v.items = v.items.map((it) => ({ ...it, label: 'Texto da outra pessoa' }))
    await press('Publicar versão')
    await press('Publicar versão', true)
    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#item-label-0')?.value).toBe('Texto da outra pessoa'))
    expect(document.querySelector('[role="alert"]')?.textContent).toBeTruthy()
  })

  it('checklist do projeto: não dá para concluir enquanto uma resposta está sendo salva', async () => {
    const c = { id: 'c1', template_name: 'Vistoria', version_number: 1, status: 'open', version: 1, survey_id: null, installation_id: null, closed_at: null, closed_by_name: null, items: [{ item_id: 'i1', position: 1, label: 'Obs', kind: 'text', required: true, help_text: null, checked: null, text_value: null as string | null, document_id: null, answered_at: null }] }
    const base = '/api/v1/projects/p1'
    await mountPage(() => import('@/modules/checklists/ChecklistsPanel.vue'), { projectId: 'p1' }, ['project.checklist.write'], {
      [`GET ${base}/checklists`]: () => read(() => ({ items: [structuredClone(c)] })),
      [`GET ${base}/checklist-templates`]: () => json(200, { items: [] }),
      [`GET ${base}/surveys`]: () => json(200, { items: [] }),
      [`GET ${base}/installations`]: () => json(200, { items: [] }),
      [`PUT ${base}/checklists/c1/items/i1`]: () => {
        c.version++
        return json(200, structuredClone(c))
      },
    })
    slow = true
    await type('#ck-text-i1', 'tudo certo')
    await press('Salvar resposta')
    expect(button('Concluir checklist').disabled).toBe(true)
    await letGo()
    await vi.waitFor(() => expect(button('Concluir checklist').disabled).toBe(false))
  })

  it('chamado: salvar e definir responsável não correm ao mesmo tempo', async () => {
    const t = { id: 't1', title: 'Inversor parado', description: 'Sem gerar', status: 'open', priority: 'normal', opened_via: 'phone', asset: null, assignee_membership_id: null, assignee_name: null, next_action: 'Ligar', next_action_due: '2030-01-10', overdue: false, resolution: null, customer_rating: null, version: 1, events: [], messages: [], photos: [], work_orders: [] }
    const base = '/api/v1/projects/p1'
    await mountPage(() => import('@/modules/tickets/TicketsPanel.vue'), { projectId: 'p1' }, ['ticket.record.read', 'ticket.record.write', 'ticket.record.assign'], {
      [`GET ${base}/tickets`]: () => read(() => ({ items: [structuredClone(t)] })),
      [`GET ${base}/assets`]: () => json(200, { items: [] }),
      [`GET ${base}/members`]: () => json(200, { items: [{ membership_id: 'm1', display_name: 'Ana' }] }),
      [`PUT ${base}/tickets/t1/assignee`]: () => {
        t.version++
        return json(200, structuredClone(t))
      },
    })
    await press('Atualizar')
    const select = [...document.querySelectorAll('select')].find((s) => [...s.options].some((o) => o.value === 'm1'))
    if (!select) throw new Error('sem lista de responsáveis')
    select.value = 'm1'
    select.dispatchEvent(new Event('change'))
    slow = true
    await press('Definir responsável')
    expect(button('Salvar').disabled).toBe(true)
    await letGo()
    await vi.waitFor(() => expect(button('Salvar').disabled).toBe(false))
  })

  it('chamado e ordem de serviço: o formulário só fecha com os dados novos na lista', async () => {
    const wo = { id: 'w1', status: 'scheduled', version: 1, description: 'Trocar disjuntor', technician_membership_id: 'm1', technician_name: 'Ana', scheduled_date: '2030-01-10', period: 'morning', outcome: null, parts: [] }
    const t = { id: 't1', title: 'Inversor parado', description: 'Sem gerar', status: 'open', priority: 'normal', opened_via: 'phone', asset: null, assignee_membership_id: null, assignee_name: null, next_action: 'Ligar', next_action_due: '2030-01-10', overdue: false, resolution: null, customer_rating: null, version: 1, events: [], messages: [], photos: [], work_orders: [wo] }
    const base = '/api/v1/projects/p1'
    await mountPage(() => import('@/modules/tickets/TicketsPanel.vue'), { projectId: 'p1' }, ['ticket.record.read', 'ticket.record.write', 'ticket.record.assign'], {
      [`GET ${base}/tickets`]: () => read(() => ({ items: [structuredClone(t)] })),
      [`GET ${base}/assets`]: () => json(200, { items: [] }),
      [`GET ${base}/members`]: () => json(200, { items: [{ membership_id: 'm1', display_name: 'Ana' }] }),
      [`PATCH ${base}/tickets/t1`]: () => {
        t.version++
        return json(200, structuredClone(t))
      },
      [`PATCH ${base}/tickets/t1/work-orders/w1`]: () => {
        wo.version++
        return json(200, structuredClone(t))
      },
    })
    for (const [open, save] of [['Atualizar', 'Salvar'], ['Atualizar ordem', 'Salvar ordem']] as const) {
      await press(open)
      slow = true
      await press(save)
      await vi.waitFor(() => expect(release).toHaveLength(1))
      expect(button(save).disabled, save).toBe(true)
      await letGo()
      await vi.waitFor(() => expect(button(open).disabled).toBe(false))
    }
  })

  it('chamado e ordem: mudança de outra pessoa que chega sozinha não é apagada por quem estava editando', async () => {
    const wo = { id: 'w1', status: 'scheduled', version: 1, description: 'Trocar disjuntor', technician_membership_id: 'm1', technician_name: 'Ana', scheduled_date: '2030-01-10', period: 'morning', outcome: null, parts: [] }
    const t = { id: 't1', title: 'Inversor parado', description: 'Sem gerar', status: 'open', priority: 'normal', opened_via: 'phone', asset: null, assignee_membership_id: null, assignee_name: null, next_action: 'Ligar', next_action_due: '2030-01-10', overdue: false, resolution: null, customer_rating: null, version: 1, events: [], messages: [], photos: [], work_orders: [wo] }
    const base = '/api/v1/projects/p1'
    const sent: number[] = []
    const save = (row: { version: number }) => async (req: Request) => {
      const body = (await req.json()) as { version: number }
      sent.push(body.version)
      return body.version === row.version ? json(200, structuredClone(t)) : conflict()
    }
    await mountPage(() => import('@/modules/tickets/TicketsPanel.vue'), { projectId: 'p1' }, ['ticket.record.read', 'ticket.record.write', 'ticket.record.assign'], {
      [`GET ${base}/tickets`]: () => read(() => ({ items: [structuredClone(t)] })),
      [`GET ${base}/assets`]: () => json(200, { items: [] }),
      [`GET ${base}/members`]: () => json(200, { items: [{ membership_id: 'm1', display_name: 'Ana' }] }),
      [`PATCH ${base}/tickets/t1`]: save(t),
      [`PATCH ${base}/tickets/t1/work-orders/w1`]: save(wo),
    })
    await press('Atualizar')
    await press('Atualizar ordem')
    expect(document.body.textContent).not.toContain('mudou enquanto você editava')
    Object.assign(t, { version: 2, next_action: 'Levar peça' })
    wo.version = 2
    await reload('project-tickets')
    await flushPromises()
    expect(document.body.textContent).toContain('Este chamado mudou enquanto você editava')
    expect(document.body.textContent).toContain('Esta ordem mudou enquanto você editava')
    await press('Salvar')
    await press('Salvar ordem')
    await vi.waitFor(() => expect(sent).toEqual([1, 1]))
  })

  it('peça usada: vai com a quantidade no formato do contrato, aparece na lista e só muda com a ordem em execução', async () => {
    const part = { id: 'pc1', description: 'Cabo 6 mm²', quantity: '2.500', unit: 'm', added_by_name: 'Ana', created_at: '2030-01-10T10:00:00Z' }
    const wo = { id: 'w1', status: 'in_progress', version: 1, description: 'Trocar disjuntor', technician_membership_id: 'm1', technician_name: 'Ana', scheduled_date: '2030-01-10', period: 'morning', outcome: null as string | null, parts: [] as (typeof part)[] }
    const t = { id: 't1', title: 'Inversor parado', description: 'Sem gerar', status: 'open', priority: 'normal', opened_via: 'phone', asset: null, assignee_membership_id: null, assignee_name: null, next_action: 'Ligar', next_action_due: '2030-01-10', overdue: false, resolution: null, customer_rating: null, version: 1, events: [], messages: [], photos: [], work_orders: [wo] }
    const base = '/api/v1/projects/p1'
    const sent: unknown[] = []
    await mountPage(() => import('@/modules/tickets/TicketsPanel.vue'), { projectId: 'p1' }, ['ticket.record.read', 'ticket.record.write'], {
      [`GET ${base}/tickets`]: () => json(200, { items: [structuredClone(t)] }),
      [`GET ${base}/assets`]: () => json(200, { items: [] }),
      [`GET ${base}/members`]: () => json(200, { items: [] }),
      [`POST ${base}/tickets/t1/work-orders/w1/parts`]: async (req: Request) => {
        sent.push(await req.json())
        wo.parts.push(part)
        return json(201, structuredClone(t))
      },
      [`DELETE ${base}/tickets/t1/work-orders/w1/parts/pc1`]: () => {
        wo.parts.length = 0
        return json(200, structuredClone(t))
      },
    })
    const box = () => document.querySelector('[data-testid="parts-Trocar disjuntor"]')
    expect(box()?.textContent).toContain('Nenhuma peça registrada.')
    await press('Registrar peça')
    const inputs = [...(box()?.querySelectorAll('input') ?? [])]
    const fill = (i: number, v: string) => {
      const el = inputs[i]
      if (!el) throw new Error(`sem campo ${i}`)
      el.value = v
      el.dispatchEvent(new Event('input'))
    }
    fill(0, 'Cabo 6 mm²')
    fill(1, '0')
    fill(2, 'm')
    await press('Adicionar peça')
    expect(document.body.textContent).toContain('uma quantidade maior que zero')
    expect(sent).toEqual([])
    fill(1, '2,5')
    await press('Adicionar peça')
    await vi.waitFor(() => expect(box()?.textContent).toContain('2,5 m · Cabo 6 mm²'))
    expect(sent).toEqual([{ description: 'Cabo 6 mm²', quantity: '2.5', unit: 'm' }])
    await press('Tirar')
    await vi.waitFor(() => expect(box()?.textContent).toContain('Nenhuma peça registrada.'))
    // Concluída com peça: a lista fica, sem botões.
    wo.parts.push(part)
    Object.assign(wo, { status: 'completed', outcome: 'Feito' })
    await reload('project-tickets')
    await vi.waitFor(() => expect(box()?.textContent).toContain('2,5 m · Cabo 6 mm²'))
    expect(box()?.querySelectorAll('button').length).toBe(0)
  })

  it('equipamento: depois da troca, o antigo não reaparece com "Substituir" ativo', async () => {
    const old = { id: 'a1', kind: 'inverter', manufacturer: 'Fab', model: 'M1', serial: 'SN-1', status: 'installed', version: 1, replaces_asset_id: null, replaced_by_asset_id: null as string | null, closed_reason: null as string | null, events: [] }
    const items = [old]
    const base = '/api/v1/projects/p1'
    await mountPage(() => import('@/modules/installations/AssetsPanel.vue'), { projectId: 'p1' }, ['project.asset.write', 'project.installation.write'], {
      [`GET ${base}/assets`]: () => read(() => ({ items: structuredClone(items) })),
      [`POST ${base}/assets/a1/replace`]: () => {
        Object.assign(old, { status: 'replaced', replaced_by_asset_id: 'a2', closed_reason: 'Defeito' })
        items.push({ ...old, id: 'a2', serial: 'SN-2', status: 'installed', replaced_by_asset_id: null, closed_reason: null })
        return json(201, structuredClone(items[1]))
      },
    })
    await press('Substituir')
    const fields = [...document.querySelectorAll<HTMLInputElement>('[data-testid="replace-SN-1"] input')]
    fields.forEach((el) => {
      el.value = 'Defeito'
      el.dispatchEvent(new Event('input'))
    })
    slow = true
    await press('Registrar troca')
    await vi.waitFor(() => expect(release).toHaveLength(1))
    expect(document.querySelector('[data-testid="assets-installed"]')?.textContent).not.toContain('Substituir')
    await letGo()
    await vi.waitFor(() => expect(document.querySelector('[data-testid="assets-installed"]')?.textContent).toContain('SN-2'))
    expect(document.querySelector('[data-testid="replace-SN-1"]')).toBeNull()
  })

  it('instalação: bloquear, cancelar e concluir por exceção esperam a gravação em curso', async () => {
    const i = { id: 'i1', status: 'in_field', version: 1, team: [], visits: [], checklists_completed: 0, checklists_open: 0, blocked_reason: null, cancel_reason: null, exception_reason: null, materials_checked_at: null, completed_at: null }
    const base = '/api/v1/projects/p1'
    await mountPage(() => import('@/modules/installations/InstallationPanel.vue'), { projectId: 'p1' }, ['project.installation.write', 'project.installation.exception'], {
      [`GET ${base}/installations`]: () => read(() => ({ items: [structuredClone(i)] })),
      [`GET ${base}/members`]: () => json(200, { items: [] }),
      [`PATCH ${base}/installations/i1`]: () => {
        i.version++
        return json(200, structuredClone(i))
      },
    })
    slow = true
    await press('Concluir instalação')
    for (const label of ['Bloquear', 'Cancelar instalação', 'Concluir por exceção']) expect(button(label).disabled, label).toBe(true)
    await letGo()
    await vi.waitFor(() => expect(button('Bloquear').disabled).toBe(false))
  })
})
