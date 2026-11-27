import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { SessionInfo } from '@/shared/api/client'

/**
 * Estado global mínimo da sessão no navegador: só o token CSRF, em memória.
 * Nada vai para localStorage/sessionStorage/IndexedDB (Especificação Técnica §6.2). Os dados da sessão
 * (usuário, empresa, permissões) são estado do servidor e ficam no TanStack Query.
 */
export const useSessionStore = defineStore('session', () => {
  const csrfToken = ref<string | null>(null)

  /** Toda SessionInfo recebida (login, GET session, troca de empresa) atualiza o CSRF: ele gira junto com a sessão. */
  function apply(info: SessionInfo): void {
    csrfToken.value = info.csrf_token
  }

  function reset(): void {
    csrfToken.value = null
  }

  function csrfHeader(): { 'X-CSRF-Token': string } {
    if (!csrfToken.value) throw new Error('sessão sem token CSRF: carregue a sessão antes de alterar dados')
    return { 'X-CSRF-Token': csrfToken.value }
  }

  return { csrfToken, apply, reset, csrfHeader }
})
