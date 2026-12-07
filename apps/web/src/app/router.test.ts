import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { json, mockFetch, sessionFixture } from '@/test/fetchMock'

async function setup() {
  vi.resetModules()
  setActivePinia(createPinia())
  const { createQueryClient } = await import('./queryClient')
  const { createAppRouter } = await import('./router')
  const { useSessionStore } = await import('@/shared/session/store')
  const qc = createQueryClient()
  return { router: createAppRouter(qc), store: useSessionStore(), qc }
}

describe('guardas de rota', () => {
  beforeEach(() => {
    vi.unstubAllGlobals()
    history.replaceState(null, '', '/')
  })

  it('sem sessão manda para a entrada guardando o destino', async () => {
    mockFetch({ 'GET /api/v1/auth/session': () => json(401, { type: '/problems/unauthenticated', title: 'x', status: 401 }) })
    const { router } = await setup()
    await router.push('/membros')
    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.voltar).toBe('/membros')
  })

  it('sessão sem empresa ativa manda escolher a empresa', async () => {
    mockFetch({ 'GET /api/v1/auth/session': () => json(200, sessionFixture({ active_tenant: null, permissions: [] })) })
    const { router } = await setup()
    await router.push('/membros')
    expect(router.currentRoute.value.name).toBe('select-tenant')
  })

  it('sessão válida entra e já guarda o CSRF em memória', async () => {
    mockFetch({ 'GET /api/v1/auth/session': () => json(200, sessionFixture()) })
    const { router, store } = await setup()
    await router.push('/membros')
    expect(router.currentRoute.value.name).toBe('members')
    expect(store.csrfToken).toBe('csrf-token-de-teste-com-tamanho-suficiente')
  })

  it('logado indo para /entrar volta para o início', async () => {
    mockFetch({ 'GET /api/v1/auth/session': () => json(200, sessionFixture()) })
    const { router } = await setup()
    await router.push('/entrar')
    expect(router.currentRoute.value.name).toBe('home')
  })
})

describe('portal do cliente (ADR 0031)', () => {
  beforeEach(() => {
    vi.unstubAllGlobals()
    history.replaceState(null, '', '/')
  })
  const portalSession = () => sessionFixture({ permissions: [{ code: 'customer.portal.read', scope: 'self' }] })

  it('conta de portal que tenta tela da equipe vai para o portal', async () => {
    mockFetch({ 'GET /api/v1/auth/session': () => json(200, portalSession()) })
    const { router } = await setup()
    for (const path of ['/', '/membros', '/clientes', '/exportacao']) {
      await router.push(path)
      expect(router.currentRoute.value.name, path).toBe('portal')
    }
  })

  it('conta de portal logada indo para /entrar vai para o portal', async () => {
    mockFetch({ 'GET /api/v1/auth/session': () => json(200, portalSession()) })
    const { router } = await setup()
    await router.push('/entrar')
    expect(router.currentRoute.value.name).toBe('portal')
  })

  it('equipe que tenta o portal volta para o início', async () => {
    mockFetch({ 'GET /api/v1/auth/session': () => json(200, sessionFixture()) })
    const { router } = await setup()
    await router.push('/portal')
    expect(router.currentRoute.value.name).toBe('home')
  })

  it('o convite abre sem sessão', async () => {
    mockFetch({ 'GET /api/v1/auth/session': () => json(401, { type: '/problems/unauthenticated', title: 'x', status: 401 }) })
    const { router } = await setup()
    await router.push('/convite')
    expect(router.currentRoute.value.name).toBe('redeem-invite')
  })
})

describe('safeRedirect', () => {
  it('só aceita caminho interno', async () => {
    const { safeRedirect } = await import('./router')
    expect(safeRedirect('/membros?x=1')).toBe('/membros?x=1')
    for (const bad of ['//evil.example', 'https://evil.example', '/\\evil.example', undefined, 42]) {
      expect(safeRedirect(bad)).toBe('/')
    }
  })
})

describe('store da sessão', () => {
  it('recusa montar cabeçalho CSRF sem sessão carregada e esquece no reset', async () => {
    const { store } = await setup()
    expect(() => store.csrfHeader()).toThrow()
    store.apply(sessionFixture() as never)
    expect(store.csrfHeader()).toEqual({ 'X-CSRF-Token': 'csrf-token-de-teste-com-tamanho-suficiente' })
    store.reset()
    expect(store.csrfToken).toBeNull()
  })
})
