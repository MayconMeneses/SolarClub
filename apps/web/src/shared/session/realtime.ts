import { useQueryClient, type QueryKey } from '@tanstack/vue-query'
import { onScopeDispose, watch, type Ref } from 'vue'
import { sessionKey } from './session'

/**
 * Avisos em tempo real da equipe (SSE, GET /api/v1/events). O evento é só um sinal: invalida as consultas afetadas e os
 * dados voltam pela API, com autorização. Tipos fora do mapa são ignorados.
 */
export const invalidations: Record<string, QueryKey[]> = {
  'tenant.member.revoked': [['members']],
  // ADR 0015: o servidor só manda ao vendedor os avisos das oportunidades dele. Só as consultas abertas na tela
  // são buscadas de novo; as demais ficam marcadas como desatualizadas.
  'opportunity.changed': [
    ['opportunities'],
    ['opportunity'],
    ['timeline'],
    ['tasks'],
    ['documents'],
    ['proposals'],
    ['commercial-exceptions'],
    ['projects'],
  ],
  // ADR 0050: a visita do chamado também aparece na agenda.
  'ticket.changed': [['project-tickets'], ['tickets-active'], ['ticket-ratings'], ['agenda']],
}

/** De quanto em quanto tempo a tela confere, sem ir à rede, se o navegador encerrou a conexão calado. */
export const CHECK_MS = 5000

/** Canal do cliente (ADR 0053): um aviso só, e tudo o que as telas do portal mostram é buscado de novo. */
export const portalChannel: Channel = { url: '/api/v1/portal/events', invalidations: { 'portal.changed': [['portal']] } }

interface Channel {
  url: string
  invalidations: Record<string, QueryKey[]>
}

export function useRealtime(enabled: Ref<boolean>, channel: Channel = { url: '/api/v1/events', invalidations }): void {
  const queryClient = useQueryClient()
  let source: EventSource | null = null
  let timer: ReturnType<typeof setInterval> | undefined

  function close(): void {
    clearInterval(timer)
    source?.close()
    source = null
  }

  function open(missed = false): void {
    close()
    // Mesma origem: o cookie de sessão vai junto; o EventSource reconecta sozinho com Last-Event-ID.
    source = new EventSource(channel.url)
    for (const [type, keys] of Object.entries(channel.invalidations)) {
      source.addEventListener(type, () => {
        for (const queryKey of keys) void queryClient.invalidateQueries({ queryKey })
      })
    }
    // Conexão nova não traz os avisos perdidos: depois de conectar, busca de novo o que está na tela.
    if (missed) {
      source.addEventListener('open', () => {
        for (const queryKey of Object.values(channel.invalidations).flat()) void queryClient.invalidateQueries({ queryKey })
      }, { once: true })
    }
    // Uma navegação que não troca de página pode fazer o Firefox fechar o EventSource sem emitir erro nem reconectar.
    timer = setInterval(() => {
      if (source?.readyState === EventSource.CLOSED) open(true)
    }, CHECK_MS)
    // A sessão mudou no servidor (revogada, expirada, outra empresa): aviso explícito antes do fim do stream.
    // Não depende de o navegador perceber o fechamento da conexão (o WebKit atrás de proxy não percebeu).
    source.addEventListener('session.changed', () => {
      close()
      void queryClient.invalidateQueries({ queryKey: sessionKey })
    })
    source.onerror = () => {
      // Resposta diferente de 200 (sessão encerrada, sem empresa) fecha o EventSource de vez.
      // Recarregar a sessão aciona o fluxo normal: 401 → entrada; sem empresa → escolha de empresa.
      if (source?.readyState === EventSource.CLOSED) {
        close()
        void queryClient.invalidateQueries({ queryKey: sessionKey })
      }
    }
  }

  watch(enabled, (on) => (on ? open() : close()), { immediate: true })
  onScopeDispose(close)
}
