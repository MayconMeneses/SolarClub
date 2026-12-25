import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { CHECK_MS, useRealtime } from './realtime'

// EventSource falso: o jsdom não tem SSE. Registra instâncias para o teste disparar eventos.
class FakeEventSource {
  static CLOSED = 2
  static instances: FakeEventSource[] = []
  readyState = 0
  onerror: (() => void) | null = null
  listeners = new Map<string, Array<() => void>>()
  closed = false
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
    this.closed = true
    this.readyState = 2
  }
}

function setup(initial: boolean) {
  const enabled = ref(initial)
  const qc = new QueryClient()
  const spy = vi.spyOn(qc, 'invalidateQueries')
  const Comp = defineComponent({ setup: () => (useRealtime(enabled), () => h('div')) })
  const wrapper = mount(Comp, { global: { plugins: [[VueQueryPlugin, { queryClient: qc }]] } })
  return { enabled, spy, wrapper }
}

describe('tempo real', () => {
  beforeEach(() => {
    FakeEventSource.instances = []
    vi.stubGlobal('EventSource', FakeEventSource)
  })
  afterEach(() => vi.unstubAllGlobals())

  it('só abre com empresa ativa e fecha quando ela sai', async () => {
    const { enabled, wrapper } = setup(false)
    expect(FakeEventSource.instances).toHaveLength(0)
    enabled.value = true
    await wrapper.vm.$nextTick()
    expect(FakeEventSource.instances).toHaveLength(1)
    expect(FakeEventSource.instances[0]!.url).toBe('/api/v1/events')
    enabled.value = false
    await wrapper.vm.$nextTick()
    expect(FakeEventSource.instances[0]!.closed).toBe(true)
  })

  it('evento conhecido invalida só as consultas mapeadas; desconhecido é ignorado', () => {
    const { spy } = setup(true)
    const es = FakeEventSource.instances[0]!
    es.emit('tenant.member.revoked')
    expect(spy).toHaveBeenCalledWith({ queryKey: ['members'] })
    spy.mockClear()
    es.emit('qualquer.outro.evento')
    expect(spy).not.toHaveBeenCalled()
  })

  it('opportunity.changed recarrega as consultas comerciais, não as de membros nem a sessão', () => {
    const { spy } = setup(true)
    FakeEventSource.instances[0]!.emit('opportunity.changed')
    const keys = spy.mock.calls.map((c) => JSON.stringify((c[0] as { queryKey: unknown }).queryKey))
    expect(keys).toEqual(expect.arrayContaining(['["opportunities"]', '["opportunity"]', '["timeline"]', '["commercial-exceptions"]']))
    expect(keys).not.toContain('["members"]')
    expect(keys).not.toContain('["session"]')
  })

  it('ticket.changed recarrega chamados e agenda, não o comercial', () => {
    const { spy } = setup(true)
    FakeEventSource.instances[0]!.emit('ticket.changed')
    const keys = spy.mock.calls.map((c) => JSON.stringify((c[0] as { queryKey: unknown }).queryKey))
    expect(keys.sort()).toEqual(['["agenda"]', '["project-tickets"]', '["ticket-ratings"]', '["tickets-active"]'])
  })

  it('conexão encerrada sem erro (download no Firefox) reabre uma vez e busca o que mudou', () => {
    vi.useFakeTimers()
    try {
      const { spy, wrapper } = setup(true)
      vi.advanceTimersByTime(CHECK_MS * 3)
      expect(FakeEventSource.instances).toHaveLength(1)
      FakeEventSource.instances[0]!.readyState = FakeEventSource.CLOSED
      vi.advanceTimersByTime(CHECK_MS * 3)
      expect(FakeEventSource.instances).toHaveLength(2)
      // Só depois de conectar: antes disso ainda daria para perder um aviso.
      expect(spy).not.toHaveBeenCalled()
      FakeEventSource.instances[1]!.emit('open')
      const keys = spy.mock.calls.map((c) => JSON.stringify((c[0] as { queryKey: unknown }).queryKey))
      expect(keys).toEqual(expect.arrayContaining(['["project-tickets"]', '["opportunity"]']))
      expect(keys).not.toContain('["session"]')
      wrapper.unmount()
      vi.advanceTimersByTime(CHECK_MS * 3)
      expect(FakeEventSource.instances).toHaveLength(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it('stream recusado (sessão encerrada) não fica tentando de novo', () => {
    vi.useFakeTimers()
    try {
      setup(true)
      const es = FakeEventSource.instances[0]!
      es.readyState = FakeEventSource.CLOSED
      es.onerror?.()
      vi.advanceTimersByTime(CHECK_MS * 3)
      expect(FakeEventSource.instances).toHaveLength(1)
    } finally {
      vi.useRealTimers()
    }
  })

  it('stream fechado de vez recarrega a sessão; erro transitório não', () => {
    const { spy } = setup(true)
    const es = FakeEventSource.instances[0]!
    es.readyState = 0
    es.onerror?.()
    expect(spy).not.toHaveBeenCalled()
    es.readyState = FakeEventSource.CLOSED
    es.onerror?.()
    expect(spy).toHaveBeenCalledWith({ queryKey: ['session'] })
  })

  it('session.changed fecha o stream e recarrega a sessão, sem esperar o fim da conexão', () => {
    const { spy } = setup(true)
    const es = FakeEventSource.instances[0]!
    es.emit('session.changed')
    expect(es.closed).toBe(true)
    expect(spy).toHaveBeenCalledWith({ queryKey: ['session'] })
  })

  it('fecha ao desmontar (logout, troca de empresa)', () => {
    const { wrapper } = setup(true)
    wrapper.unmount()
    expect(FakeEventSource.instances[0]!.closed).toBe(true)
  })
})
