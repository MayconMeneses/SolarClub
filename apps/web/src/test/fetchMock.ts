import { vi } from 'vitest'

type Handler = (req: Request) => Response | Promise<Response>

/** Substitui fetch global por rotas fixas; registra as requisições feitas. Nada sai da máquina. */
export function mockFetch(routes: Record<string, Handler>) {
  const calls: Request[] = []
  const fn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const req = input instanceof Request ? input : new Request(new URL(String(input), location.origin), init)
    calls.push(req)
    const key = `${req.method} ${new URL(req.url).pathname}`
    const h = routes[key]
    if (!h) throw new TypeError(`rede indisponível no teste: ${key}`)
    return h(req)
  })
  vi.stubGlobal('fetch', fn)
  return { calls, fn }
}

export function json(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  const type = status >= 400 ? 'application/problem+json' : 'application/json'
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': type, ...headers } })
}

export const sessionFixture = (overrides: Record<string, unknown> = {}) => ({
  user: { id: '01a21a00-0000-7000-8000-000000000001', display_name: 'Ana Proprietária' },
  active_tenant: { id: '01a21a00-0000-7000-8000-0000000000a1', name: 'Solar Alfa', membership_id: '01a21a00-0000-7000-8000-0000000000b1' },
  csrf_token: 'csrf-token-de-teste-com-tamanho-suficiente',
  idle_expires_at: '2026-11-27T12:00:00Z',
  absolute_expires_at: '2026-11-27T20:00:00Z',
  permissions: [{ code: 'tenant.member.read', scope: 'tenant' }],
  ...overrides,
})
