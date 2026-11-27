import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import UiConfirmDialog from './UiConfirmDialog.vue'

// Regressão: confirmar não pode fechar o diálogo antes de quem chama tratar o "confirm" (o alvo sumia).
describe('diálogo de confirmação', () => {
  it('emite confirm com o diálogo ainda aberto', async () => {
    const open = ref(true)
    const confirmed: boolean[] = []
    const Host = defineComponent({
      setup: () => () =>
        h(UiConfirmDialog, {
          open: open.value,
          'onUpdate:open': (v: boolean) => (open.value = v),
          title: 'Revogar acesso?',
          description: 'x',
          confirmLabel: 'Revogar acesso',
          onConfirm: () => confirmed.push(open.value),
        }),
    })
    mount(Host, { attachTo: document.body })
    await flushPromises()
    const btn = [...document.querySelectorAll('button')].find((b) => b.textContent?.includes('Revogar acesso'))!
    btn.click()
    await flushPromises()
    expect(confirmed).toEqual([true])
    expect(open.value).toBe(true)
  })
})
