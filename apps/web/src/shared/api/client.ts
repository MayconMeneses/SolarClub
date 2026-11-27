import createClient, { type Middleware } from 'openapi-fetch'
import type { components, paths } from './schema'

export type SessionInfo = components['schemas']['SessionInfo']
export type TenantSummary = components['schemas']['TenantSummary']
export type Tenant = components['schemas']['Tenant']
export type Member = components['schemas']['Member']
export type MemberPage = components['schemas']['MemberPage']
type Problem = components['schemas']['Problem']

/** Erro de API já classificado: status HTTP (0 = sem conexão), código do Problem Details e Retry-After. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly retryAfterSeconds?: number,
  ) {
    super(message)
    this.name = 'ApiError'
  }
  get isClientError(): boolean {
    return this.status >= 400 && this.status < 500
  }
}

/** Mesma origem; o cookie de sessão vai sozinho (HttpOnly, nunca lido por JavaScript). */
// baseUrl = origem da própria página (mesma origem); URL absoluta também funciona no Request do Node/jsdom.
export const api = createClient<paths>({ baseUrl: globalThis.location?.origin ?? '', credentials: 'same-origin' })

let onUnauthorized: (() => void) | undefined
/** O app registra o que fazer com 401 fora do login: limpar estado e voltar para a tela de entrada. */
export function setUnauthorizedHandler(fn: () => void): void {
  onUnauthorized = fn
}

const unauthorized: Middleware = {
  onResponse({ request, response }) {
    // 401 no login significa credencial errada; 401 em GET /auth/session é tratado pelo guarda do roteador
    // (e pela tela, que observa a consulta da sessão). Os demais 401 significam sessão perdida.
    const path = new URL(request.url, location.origin).pathname
    if (response.status === 401 && !path.endsWith('/auth/login') && !path.endsWith('/auth/session')) {
      onUnauthorized?.()
    }
    return undefined
  },
}
api.use(unauthorized)

/** Converte o resultado do openapi-fetch em dado ou ApiError. Falha de rede vira status 0. */
export async function call<T>(
  request: () => Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  let res: { data?: T; error?: unknown; response: Response }
  try {
    res = await request()
  } catch {
    throw new ApiError(0, 'network', 'Sem conexão com o servidor.')
  }
  if (res.response.ok) return res.data as T
  const problem = (res.error ?? {}) as Partial<Problem>
  const code = typeof problem.type === 'string' ? problem.type.replace('/problems/', '') : 'unknown'
  const retry = Number(res.response.headers.get('Retry-After'))
  throw new ApiError(res.response.status, code, problem.title ?? 'Erro inesperado.', Number.isFinite(retry) && retry > 0 ? retry : undefined)
}
