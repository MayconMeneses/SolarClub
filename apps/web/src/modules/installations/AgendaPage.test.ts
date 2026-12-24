import { VueQueryPlugin } from '@tanstack/vue-query'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { json, mockFetch } from '@/test/fetchMock'

const ana = { membership_id: 'm-ana', name: 'Ana Técnica' }
const bia = { membership_id: 'm-bia', name: 'Bia Coordenadora' }
const day = '2030-02-03'
const agenda = {
  from: '2030-02-01',
  to: '2030-03-02',
  items: [
    { visit_id: 'v1', visit_date: day, period: 'full_day', notes: 'Levar escada', installation_id: 'i1', installation_status: 'in_field', project_id: 'p1', project_code: 'PRJ-1', project_name: 'Obra Um', team: [ana, bia] },
    { visit_id: 'v2', visit_date: '2030-02-05', period: 'morning', notes: null, installation_id: 'i3', installation_status: 'planned', project_id: 'p3', project_code: 'PRJ-3', project_name: 'Obra Três', team: [] },
  ],
  work_orders: [
    { id: 'w1', scheduled_date: day, period: 'afternoon', status: 'scheduled', description: 'Medir', technician: ana, ticket_id: 't1', ticket_title: 'Inversor desligando', project_id: 'p2', project_code: 'PRJ-2', project_name: 'Obra Dois' },
  ],
  surveys: [{ id: 's1', scheduled_for: '2030-02-05', assignee: bia, project_id: 'p4', project_code: 'PRJ-4', project_name: 'Obra Quatro' }],
}
const session = {
  user: { id: 'u1', display_name: 'Ana', email: 'ana@exemplo.test' }, active_tenant: { id: 'e1', name: 'Solar Teste' }, tenants: [], csrf_token: 'c',
  permissions: [{ code: 'project.record.read', scope: 'tenant' }],
}

async function mountPage(load: () => Promise<{ default: object }>, body: unknown = agenda) {
  vi.resetModules()
  mockFetch({ 'GET /api/v1/auth/session': () => json(200, session), 'GET /api/v1/agenda': () => json(200, body) })
  const { createQueryClient } = await import('@/app/queryClient')
  const { createAppRouter } = await import('@/app/router')
  const qc = createQueryClient()
  const { default: Page } = await load()
  const wrapper = mount(Page, { global: { plugins: [createPinia(), createAppRouter(qc), [VueQueryPlugin, { queryClient: qc }]] } })
  await vi.waitFor(() => expect(wrapper.text()).not.toMatch(/Carregando/))
  await flushPromises()
  return wrapper
}

describe('telas com a agenda (ADR 0045)', () => {
  beforeEach(() => vi.unstubAllGlobals())

  it('Agenda: junta instalação e visita, avisa o mesmo horário e filtra por pessoa', async () => {
    const wrapper = await mountPage(() => import('./AgendaPage.vue'))
    const links = () => wrapper.findAll('[data-testid="agenda"] a').map((a) => a.text())
    expect(links()).toHaveLength(4)
    expect(links()[0]).toContain('Instalação · Em campo · Levar escada')
    expect(links()[0]).toContain('Ana Técnica, Bia Coordenadora')
    expect(links()[0]).toContain('Mesmo horário em outro projeto: Ana Técnica')
    expect(links()[1]).toContain('Visita de pós-venda · Agendada · Inversor desligando')
    expect(links()[1]).toContain('Mesmo horário em outro projeto: Ana Técnica')
    expect(links()[2]).toContain('Sem equipe definida')
    expect(links()[2]).not.toContain('Mesmo horário')
    expect(links()[3]).toContain('Horário a combinar · PRJ-4 · Obra Quatro')
    expect(links()[3]).toContain('Vistoria · Agendada')

    await wrapper.find('select').setValue('m-bia')
    expect(links()).toHaveLength(2)
    // O aviso da Ana continua: o filtro esconde linhas, não muda o que se sabe do dia.
    expect(links()[0]).toContain('Mesmo horário em outro projeto: Ana Técnica')
  })

  it('Agenda vazia: sem filtro e com o aviso', async () => {
    const wrapper = await mountPage(() => import('./AgendaPage.vue'), { ...agenda, items: [], work_orders: [], surveys: [] })
    expect(wrapper.text()).toContain('Nenhum dia de campo agendado neste período.')
    expect(wrapper.find('select').exists()).toBe(false)
  })

  it('Início: mostra as visitas junto com as instalações, na ordem do dia', async () => {
    const wrapper = await mountPage(() => import('@/modules/home/HomePage.vue'))
    const rows = wrapper.findAll('[data-testid="home-agenda"] li').map((li) => li.text())
    expect(rows).toHaveLength(4)
    expect(rows[0]).toContain('PRJ-1 · Instalação · Levar escada')
    expect(rows[1]).toContain('03/02/2030 · Tarde')
    expect(rows[1]).toContain('PRJ-2 · Visita de pós-venda · Inversor desligando')
    expect(rows[2]).toContain('Obra Três')
    expect(rows[3]).toContain('PRJ-4 · Vistoria')
  })
})
