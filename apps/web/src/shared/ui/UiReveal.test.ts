import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import UiReveal from './UiReveal.vue'

describe('UiReveal', () => {
  it('abre e fecha pelo botão, sem apagar o que foi digitado', async () => {
    const w = mount(UiReveal, { props: { label: 'Novo chamado', context: 'Inversor' }, slots: { default: '<input />' }, attachTo: document.body })
    const button = w.get('button')
    expect(button.attributes('aria-label')).toBe('Novo chamado: Inversor')
    expect(button.attributes('aria-expanded')).toBe('false')
    expect(w.get('input').isVisible()).toBe(false)
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('true')
    expect(document.getElementById(button.attributes('aria-controls')!)).not.toBeNull()
    await w.get('input').setValue('texto')
    await button.trigger('click')
    await button.trigger('click')
    expect(w.get('input').isVisible()).toBe(true)
    expect((w.get('input').element as HTMLInputElement).value).toBe('texto')
    w.unmount()
  })
  it('sempre aberto não mostra botão', () => {
    const w = mount(UiReveal, { props: { label: 'X', alwaysOpen: true }, slots: { default: '<input />' } })
    expect(w.find('button').exists()).toBe(false)
  })
})
