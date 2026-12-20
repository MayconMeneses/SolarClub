import { VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import TicketPhotoList from './TicketPhotoList.vue'

const photo = (id: string, status: 'available' | 'processing' | 'rejected' = 'available', fromCustomer = true) => ({
  id,
  original_name: `${id}.jpg`,
  status,
  created_at: '2026-12-10T12:00:00Z',
  from_customer: fromCustomer,
})
function build(
  photos: ReturnType<typeof photo>[],
  link = vi.fn((id: string) => Promise.resolve({ url: `/dl/${id}` })),
  viewer: 'customer' | 'staff' = 'staff',
) {
  const w = mount(TicketPhotoList, { props: { title: 'x', photos, link, viewer }, global: { plugins: [VueQueryPlugin] } })
  return { w, link, click: async (label: string) => (await w.get(`button[aria-label="${label}"]`).trigger('click'), await flushPromises()) }
}

describe('ver a foto do chamado na tela', () => {
  it('nada é pedido até clicar; abre uma por vez e oculta', async () => {
    const { w, link, click } = build([photo('a'), photo('b')])
    expect(link).not.toHaveBeenCalled()
    await click('Ver foto a.jpg')
    expect(w.get('img').attributes()).toMatchObject({ src: '/dl/a', alt: 'Enviada pelo cliente no chamado: a.jpg' })
    await click('Ver foto b.jpg')
    expect(w.findAll('img').map((i) => i.attributes('src'))).toEqual(['/dl/b'])
    await click('Ocultar foto b.jpg')
    expect(w.find('img').exists()).toBe(false)
    expect(link).toHaveBeenCalledTimes(2)
  })
  it('só a foto disponível pode ser vista', () => expect(build([photo('a', 'processing'), photo('b', 'rejected')]).w.find('button').exists()).toBe(false))
  it('link negado ou imagem que não abre mostram aviso', async () => {
    const denied = build([photo('a')], vi.fn(() => Promise.reject(new Error('x'))))
    await denied.click('Ver foto a.jpg')
    expect(denied.w.text()).toContain('Não foi possível mostrar a foto')
    const bad = build([photo('a')])
    await bad.click('Ver foto a.jpg')
    await bad.w.get('img').trigger('error')
    expect(bad.w.find('img').exists()).toBe(false)
    expect(bad.w.text()).toContain('Não foi possível mostrar a foto')
  })
})

describe('quem enviou a foto (ADR 0043)', () => {
  it.each([
    ['customer', true, 'Sua foto'],
    ['customer', false, 'Foto da empresa'],
    ['staff', true, 'Enviada pelo cliente'],
    ['staff', false, 'Enviada pela equipe'],
  ] as const)('%s vê %s', (viewer, fromCustomer, text) =>
    expect(build([photo('a', 'available', fromCustomer)], undefined, viewer).w.get('[data-testid="photo-origin"]').text()).toBe(text),
  )
})
