import { VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { json, mockFetch, sessionFixture } from '@/test/fetchMock'
import { ApiError } from '@/shared/api/client'
import { loginErrorMessage } from './loginErrors'

async function mountLogin() {
  vi.resetModules()
  const pinia = createPinia()
  const { createQueryClient } = await import('@/app/queryClient')
  const { createAppRouter } = await import('@/app/router')
  const qc = createQueryClient()
  const router = createAppRouter(qc)
  const { default: LoginPage } = await import('./LoginPage.vue')
  history.replaceState(null, '', '/entrar')
  const wrapper = mount(LoginPage, { global: { plugins: [pinia, router, [VueQueryPlugin, { queryClient: qc }]] } })
  await router.isReady().catch(() => {})
  return { wrapper, router }
}

describe('tela de entrada', () => {
  beforeEach(() => vi.unstubAllGlobals())

  it('campos vazios mostram erro sem chamar o servidor', async () => {
    const { calls } = mockFetch({ 'GET /api/v1/auth/session': () => json(401, { type: '/problems/unauthenticated', title: 'x', status: 401 }) })
    const { wrapper } = await mountLogin()
    const before = calls.length
    await wrapper.find('form').trigger('submit')
    expect(wrapper.text()).toContain('Informe o e-mail.')
    expect(wrapper.text()).toContain('Informe a senha.')
    expect(calls.filter((c) => c.url.endsWith('/auth/login'))).toHaveLength(0)
    expect(calls.length).toBe(before)
  })

  it('senha errada mostra mensagem genérica e não navega', async () => {
    mockFetch({
      'GET /api/v1/auth/session': () => json(401, { type: '/problems/unauthenticated', title: 'x', status: 401 }),
      'POST /api/v1/auth/login': () => json(401, { type: '/problems/invalid_credentials', title: 'x', status: 401 }),
    })
    const { wrapper, router } = await mountLogin()
    await wrapper.find('input[name="email"]').setValue('ana@exemplo.test')
    await wrapper.find('input[name="password"]').setValue('senha errada mas longa')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[data-testid="login-error"]').text()).toBe('E-mail ou senha incorretos.')
    expect(router.currentRoute.value.name).not.toBe('home')
  })

  it('login certo envia JSON com os campos do contrato e limpa a senha', async () => {
    const { calls } = mockFetch({
      'GET /api/v1/auth/session': () => json(401, { type: '/problems/unauthenticated', title: 'x', status: 401 }),
      'POST /api/v1/auth/login': () => json(200, sessionFixture()),
    })
    const { wrapper, router } = await mountLogin()
    await wrapper.find('input[name="email"]').setValue('ana@exemplo.test')
    await wrapper.find('input[name="password"]').setValue('frase longa e correta')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    // A rota inicial carrega a página sob demanda: em máquina lenta passa de 1 s (o padrão do waitFor).
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('home'), { timeout: 10_000 })
    const req = calls.find((c) => c.url.endsWith('/auth/login'))!
    expect(await req.clone().json()).toEqual({ email: 'ana@exemplo.test', password: 'frase longa e correta' })
    expect((wrapper.find('input[name="password"]').element as HTMLInputElement).value).toBe('')
  })
})

describe('mensagens de erro do login', () => {
  it.each([
    [new ApiError(0, 'network', ''), 'Sem conexão com o servidor. Verifique a internet e tente de novo.'],
    [new ApiError(401, 'invalid_credentials', ''), 'E-mail ou senha incorretos.'],
    [new ApiError(429, 'too_many_attempts', '', 61), 'Muitas tentativas. Aguarde 2 minutos e tente de novo.'],
    [new ApiError(429, 'too_many_attempts', '', 30), 'Muitas tentativas. Aguarde 1 minuto e tente de novo.'],
    [new ApiError(503, 'busy', ''), 'O serviço está ocupado agora. Tente de novo em instantes.'],
  ])('%#', (err, msg) => expect(loginErrorMessage(err)).toBe(msg))
})
