import { VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { json, mockFetch } from '@/test/fetchMock'
import { ApiError } from '@/shared/api/client'
import { redeemErrorMessage } from './portalErrors'

const token = 'tok_' + 'x'.repeat(40)
const unauth = () => json(401, { type: '/problems/unauthenticated', title: 'x', status: 401 })

async function mountRedeem(hash: string) {
  vi.resetModules()
  history.replaceState(null, '', '/convite' + hash)
  const { createQueryClient } = await import('@/app/queryClient')
  const { createAppRouter } = await import('@/app/router')
  const qc = createQueryClient()
  const router = createAppRouter(qc)
  const { default: Page } = await import('./RedeemInvitePage.vue')
  const pinia = createPinia()
  const wrapper = mount(Page, { global: { plugins: [pinia, router, [VueQueryPlugin, { queryClient: qc }]] } })
  await router.isReady()
  await flushPromises()
  return { wrapper }
}

async function fill(wrapper: Awaited<ReturnType<typeof mountRedeem>>['wrapper']) {
  await wrapper.find('input[name="name"]').setValue('Carla Cliente')
  await wrapper.find('input[name="email"]').setValue('carla@exemplo.test')
  await wrapper.find('input[name="password"]').setValue('frase longa do portal')
  await wrapper.find('form').trigger('submit')
  await flushPromises()
}

describe('resgate do convite do portal', () => {
  beforeEach(() => vi.unstubAllGlobals())

  it('tira o token da barra de endereço e o envia só no corpo', async () => {
    const { calls } = mockFetch({ 'GET /api/v1/auth/session': unauth, 'POST /api/v1/portal/invites/redeem': () => new Response(null, { status: 201 }) })
    const { wrapper } = await mountRedeem('#' + token)
    expect(location.hash).toBe('')
    expect(location.href).not.toContain(token)
    await fill(wrapper)
    const req = calls.find((c) => c.url.endsWith('/portal/invites/redeem'))!
    expect(new URL(req.url).search).toBe('')
    expect(await req.clone().json()).toEqual({ token, display_name: 'Carla Cliente', email: 'carla@exemplo.test', password: 'frase longa do portal' })
    expect(wrapper.find('[data-testid="redeem-done"]').exists()).toBe(true)
    expect((wrapper.find('input[name="password"]').exists())).toBe(false)
  })

  it('senha curta não chama o servidor', async () => {
    const { calls } = mockFetch({ 'GET /api/v1/auth/session': unauth })
    const { wrapper } = await mountRedeem('#' + token)
    await wrapper.find('input[name="name"]').setValue('Carla')
    await wrapper.find('input[name="email"]').setValue('carla@exemplo.test')
    await wrapper.find('input[name="password"]').setValue('curta')
    await wrapper.find('form').trigger('submit')
    expect(wrapper.text()).toContain('A senha precisa ter de 15 a 128 caracteres.')
    expect(calls.filter((c) => c.url.endsWith('/redeem'))).toHaveLength(0)
  })

  it('link sem token não mostra formulário', async () => {
    mockFetch({ 'GET /api/v1/auth/session': unauth })
    const { wrapper } = await mountRedeem('')
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.find('[data-testid="redeem-error"]').text()).toContain('incompleto')
  })

  it('convite inválido mostra mensagem única', async () => {
    mockFetch({
      'GET /api/v1/auth/session': unauth,
      'POST /api/v1/portal/invites/redeem': () => json(410, { type: '/problems/invite_invalid', title: 'x', status: 410, code: 'invite_invalid' }),
    })
    const { wrapper } = await mountRedeem('#' + token)
    await fill(wrapper)
    expect(wrapper.find('[data-testid="redeem-error"]').text()).toContain('não vale mais')
  })

  it('mensagens por situação', () => {
    expect(redeemErrorMessage(new ApiError(409, 'email_taken', 'x'))).toContain('já tem uma conta')
    expect(redeemErrorMessage(new ApiError(429, 'too_many_attempts', 'x'))).toContain('Muitas tentativas')
    expect(redeemErrorMessage(new ApiError(0, 'network', 'x'))).toContain('Sem conexão')
    expect(redeemErrorMessage(null)).toBe('')
  })
})
