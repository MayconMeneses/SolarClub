import { VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { json, mockFetch, sessionFixture } from '@/test/fetchMock'

// Portal ao vivo (ADR 0053): o aviso busca tudo de novo, e o rascunho do cliente sobrevive, inclusive se a busca falhar.
class FakeEventSource {
  static CLOSED = 2
  static instances: FakeEventSource[] = []
  readyState = 1
  onerror: (() => void) | null = null
  listeners = new Map<string, Array<() => void>>()
  constructor(readonly url: string) {
    FakeEventSource.instances.push(this)
  }
  addEventListener(type: string, fn: () => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn])
  }
  emit(type: string) {
    for (const fn of this.listeners.get(type) ?? []) fn()
  }
  close() {
    this.readyState = 2
  }
}

const project = { id: 'p1', code: 'PRJ-000001', name: 'Usina', installation_status: null, installation_completed_at: null, assets: [] }
const ticket = (messages: unknown[]) => ({
  id: 't1', project_id: 'p1', project_name: 'Usina', title: 'Inversor apagado', description: 'Apaga à tarde', status: 'received',
  created_at: '2026-12-25T12:00:00Z', asset: null, rating: null, unread: false, news: [], photos: [], visits: [], messages,
})
const denied = () => json(403, { type: '/problems/forbidden', title: 'x', status: 403 })

async function setup() {
  vi.resetModules()
  history.replaceState(null, '', '/portal')
  const state = { fail: false, tenant: true, messages: [] as unknown[] }
  const session = () => json(200, sessionFixture({ permissions: [{ code: 'customer.portal.read', scope: 'self' }], ...(state.tenant ? {} : { active_tenant: null, permissions: [] }) }))
  const guard = (body: () => unknown) => () => (state.fail ? denied() : json(200, body()))
  const { calls } = mockFetch({
    'GET /api/v1/auth/session': session,
    'GET /api/v1/portal/overview': guard(() => ({ tenant_name: 'Solar Alfa', customer_name: 'Carla', projects: [project] })),
    'GET /api/v1/portal/documents': guard(() => ({ items: [] })),
    'GET /api/v1/portal/tickets': guard(() => ({ items: [ticket(state.messages)] })),
  })
  const { createQueryClient } = await import('@/app/queryClient')
  const { createAppRouter } = await import('@/app/router')
  const { default: Page } = await import('./PortalPage.vue')
  const qc = createQueryClient()
  const pinia = createPinia()
  const { setActivePinia } = await import('pinia')
  setActivePinia(pinia)
  const router = createAppRouter(qc)
  await router.push('/portal')
  const wrapper = mount(Page, { global: { plugins: [pinia, router, [VueQueryPlugin, { queryClient: qc }]] } })
  await vi.waitFor(() => expect(wrapper.text()).toContain('Inversor apagado'))
  const source = FakeEventSource.instances[0]!
  const draft = async () => {
    await wrapper.findAll('button').find((b) => b.text().includes('Responder'))!.trigger('click')
    await wrapper.find('textarea').setValue('Ainda estou escrevendo')
  }
  return { wrapper, source, state, calls, router, draft }
}

describe('portal ao vivo', () => {
  beforeEach(() => {
    vi.unstubAllGlobals()
    FakeEventSource.instances = []
    vi.stubGlobal('EventSource', FakeEventSource)
  })
  afterEach(() => vi.unstubAllGlobals())

  it('usa o canal do portal e mostra a novidade sem perder o rascunho', async () => {
    const { wrapper, source, state, calls, draft } = await setup()
    expect(FakeEventSource.instances.map((x) => x.url)).toEqual(['/api/v1/portal/events'])
    await draft()
    calls.length = 0
    state.messages = [{ from_customer: false, body: 'Vamos aí amanhã.', created_at: '2026-12-25T13:00:00Z' }]
    source.emit('portal.changed')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Vamos aí amanhã.'))
    expect(calls.map((c) => new URL(c.url).pathname).sort()).toEqual(['/api/v1/portal/documents', '/api/v1/portal/overview', '/api/v1/portal/tickets'])
    expect(wrapper.find('textarea').element.value).toBe('Ainda estou escrevendo')
    wrapper.unmount()
    expect(source.readyState).toBe(2)
  })

  it('atualização que falha avisa, mas mantém a tela e o rascunho', async () => {
    const { wrapper, source, state, draft } = await setup()
    await draft()
    state.fail = true
    source.emit('portal.changed')
    await vi.waitFor(() => expect(wrapper.findAll('[role="alert"]').length).toBeGreaterThan(0))
    await flushPromises()
    expect(wrapper.text()).toContain('Inversor apagado')
    expect(wrapper.find('textarea').element.value).toBe('Ainda estou escrevendo')
    wrapper.unmount()
  })

  it('acesso retirado limpa a tela e leva à escolha de empresa', async () => {
    const { wrapper, source, state, router } = await setup()
    state.tenant = false
    source.emit('session.changed')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('select-tenant'))
    expect(source.readyState).toBe(2)
    wrapper.unmount()
  })
})
