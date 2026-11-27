import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { useRouter } from 'vue-router'
import { api, call } from '@/shared/api/client'
import { resetClientState, sessionKey } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'

export function useMyTenants() {
  return useQuery({ queryKey: ['my-tenants'], queryFn: () => call(() => api.GET('/api/v1/tenants')).then((r) => r.items) })
}

/** Troca de empresa: o servidor gira cookie e CSRF; o cliente descarta todo o cache antes de mostrar a nova empresa. */
export function useSelectTenant() {
  const store = useSessionStore()
  const queryClient = useQueryClient()
  const router = useRouter()
  return useMutation({
    mutationFn: (tenantId: string) =>
      call(() => api.POST('/api/v1/tenants/{tenantId}/select', { params: { path: { tenantId }, header: store.csrfHeader() } })),
    onSuccess: async (info) => {
      resetClientState(queryClient, store)
      store.apply(info)
      queryClient.setQueryData(sessionKey, info)
      await router.replace({ name: 'home' })
    },
  })
}

export function useLogout() {
  const store = useSessionStore()
  const queryClient = useQueryClient()
  const router = useRouter()
  return useMutation({
    mutationFn: () => call(() => api.POST('/api/v1/auth/logout', { params: { header: store.csrfHeader() } })),
    onSettled: async () => {
      resetClientState(queryClient, store)
      await router.replace({ name: 'login' })
    },
  })
}
