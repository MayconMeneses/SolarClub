import { QueryClient } from '@tanstack/vue-query'
import { ApiError } from '@/shared/api/client'

/**
 * Cache só em memória (sem persister, Especificação Técnica §6.2). Erros 4xx não são repetidos:
 * 401/403/404 não melhoram tentando de novo. Rede e 5xx: no máximo 2 novas tentativas.
 */
export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: (count, err) => !(err instanceof ApiError && err.isClientError) && count < 2,
      },
      mutations: { retry: false },
    },
  })
}
