import { beforeEach, describe, expect, it, vi } from 'vitest'
import { json, mockFetch } from '@/test/fetchMock'

// openapi-fetch captura o fetch global na criação: o módulo é reimportado a cada teste, depois do mock.
async function load() {
  vi.resetModules()
  return import('./client')
}

describe('call()', () => {
  beforeEach(() => vi.unstubAllGlobals())

  it('devolve o corpo em 2xx', async () => {
    mockFetch({ 'GET /api/v1/tenants': () => json(200, { items: [] }) })
    const { api, call } = await load()
    await expect(call(() => api.GET('/api/v1/tenants'))).resolves.toEqual({ items: [] })
  })

  it('converte Problem Details em ApiError com código e Retry-After', async () => {
    mockFetch({
      'POST /api/v1/auth/login': () =>
        json(429, { type: '/problems/too_many_attempts', title: 'Muitas tentativas', status: 429 }, { 'Retry-After': '120' }),
    })
    const { api, call, ApiError } = await load()
    const err = await call(() => api.POST('/api/v1/auth/login', { body: { email: 'a@b.test', password: 'x' } })).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 429, code: 'too_many_attempts', retryAfterSeconds: 120 })
    expect((err as InstanceType<typeof ApiError>).isClientError).toBe(true)
  })

  it('falha de rede vira status 0, código network', async () => {
    mockFetch({})
    const { api, call } = await load()
    await expect(call(() => api.GET('/api/v1/tenants'))).rejects.toMatchObject({ status: 0, code: 'network' })
  })
})

describe('tratamento global de 401', () => {
  beforeEach(() => vi.unstubAllGlobals())

  it('dispara em rotas comuns, mas não no login nem na consulta de sessão', async () => {
    const unauth = () => json(401, { type: '/problems/unauthenticated', title: 'x', status: 401 })
    mockFetch({ 'GET /api/v1/members': unauth, 'POST /api/v1/auth/login': unauth, 'GET /api/v1/auth/session': unauth })
    const { api, call, setUnauthorizedHandler } = await load()
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    await call(() => api.POST('/api/v1/auth/login', { body: { email: 'a@b.test', password: 'x' } })).catch(() => {})
    await call(() => api.GET('/api/v1/auth/session')).catch(() => {})
    expect(handler).not.toHaveBeenCalled()
    await call(() => api.GET('/api/v1/members')).catch(() => {})
    expect(handler).toHaveBeenCalledOnce()
  })
})
