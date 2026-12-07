import { useQuery, type QueryClient } from '@tanstack/vue-query'
import { computed } from 'vue'
import { api, call, type SessionInfo } from '@/shared/api/client'
import { useSessionStore } from './store'

export const sessionKey = ['session'] as const

/** Busca a sessão no servidor e já atualiza o CSRF em memória. */
export async function fetchSession(store: ReturnType<typeof useSessionStore>): Promise<SessionInfo> {
  const info = await call(() => api.GET('/api/v1/auth/session'))
  store.apply(info)
  return info
}

/**
 * Conta de portal do cliente (ADR 0031): só ela recebe `customer.portal.read`. Serve para levar a pessoa à tela
 * certa; o backend barra a conta de portal em toda rota da equipe, e a equipe em toda rota do portal.
 */
export function isPortalSession(s: SessionInfo | undefined): boolean {
  return !!s?.permissions.some((p) => p.code === 'customer.portal.read')
}

export function useSession() {
  const store = useSessionStore()
  const query = useQuery({ queryKey: sessionKey, queryFn: () => fetchSession(store), staleTime: 30_000 })
  const session = computed(() => query.data.value)
  /** Só para mostrar/esconder interface. Quem decide de verdade é o backend, em cada operação. */
  function can(code: string, scope: 'tenant' | 'project' | 'team' | 'self' | 'shared_resource' = 'tenant'): boolean {
    const order = ['self', 'shared_resource', 'project', 'team', 'tenant']
    const p = session.value?.permissions.find((x) => x.code === code)
    return !!p && order.indexOf(p.scope) >= order.indexOf(scope)
  }
  /** Acesso comercial: empresa inteira ou só os próprios registros (ADR 0011 H6); escopo de projeto não vale. */
  function canWork(code: string): boolean {
    const p = session.value?.permissions.find((x) => x.code === code)
    return !!p && (p.scope === 'tenant' || p.scope === 'self')
  }
  return { query, session, can, canWork }
}

/** Troca de usuário ou de empresa: nenhum dado do contexto anterior pode aparecer na tela nova. */
export function resetClientState(queryClient: QueryClient, store: ReturnType<typeof useSessionStore>): void {
  queryClient.clear()
  store.reset()
}
