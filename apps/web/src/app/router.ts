import type { QueryClient } from '@tanstack/vue-query'
import { createRouter, createWebHistory, type Router } from 'vue-router'
import { ApiError, type SessionInfo } from '@/shared/api/client'
import { fetchSession, isPortalSession, sessionKey } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'

declare module 'vue-router' {
  interface RouteMeta {
    /** Telas que não exigem sessão (login). */
    public?: boolean
    /** Telas que funcionam sem empresa ativa (escolha de empresa). */
    noTenant?: boolean
    /** Telas do portal do cliente (ADR 0031): só conta de portal entra, e conta de portal só entra nelas. */
    portal?: boolean
    title?: string
  }
}

export function createAppRouter(queryClient: QueryClient): Router {
  const router = createRouter({
    history: createWebHistory(),
    routes: [
      { path: '/entrar', name: 'login', component: () => import('@/modules/auth/LoginPage.vue'), meta: { public: true, title: 'Entrar' } },
      {
        path: '/convite',
        name: 'redeem-invite',
        component: () => import('@/modules/portal/RedeemInvitePage.vue'),
        meta: { public: true, title: 'Criar acesso ao portal' },
      },
      { path: '/portal', name: 'portal', component: () => import('@/modules/portal/PortalPage.vue'), meta: { portal: true, title: 'Portal do cliente' } },
      {
        path: '/empresas',
        name: 'select-tenant',
        component: () => import('@/modules/auth/TenantSelectPage.vue'),
        meta: { noTenant: true, title: 'Escolher empresa' },
      },
      {
        path: '/',
        component: () => import('@/app/AppLayout.vue'),
        children: [
          { path: '', name: 'home', component: () => import('@/modules/home/HomePage.vue'), meta: { title: 'Início' } },
          { path: 'membros', name: 'members', component: () => import('@/modules/members/MembersPage.vue'), meta: { title: 'Membros' } },
          { path: 'clientes', name: 'customers', component: () => import('@/modules/commercial/CustomersPage.vue'), meta: { title: 'Clientes' } },
          { path: 'clientes/:id', name: 'customer', props: true, component: () => import('@/modules/commercial/CustomerPage.vue'), meta: { title: 'Cliente' } },
          { path: 'oportunidades', name: 'opportunities', component: () => import('@/modules/commercial/OpportunitiesPage.vue'), meta: { title: 'Oportunidades' } },
          { path: 'oportunidades/:id', name: 'opportunity', props: true, component: () => import('@/modules/commercial/OpportunityPage.vue'), meta: { title: 'Oportunidade' } },
          { path: 'propostas/:id', name: 'proposal', props: true, component: () => import('@/modules/commercial/ProposalPage.vue'), meta: { title: 'Proposta' } },
          { path: 'projetos', name: 'projects', component: () => import('@/modules/commercial/ProjectsPage.vue'), meta: { title: 'Projetos' } },
          { path: 'agenda', name: 'agenda', component: () => import('@/modules/installations/AgendaPage.vue'), meta: { title: 'Agenda de campo' } },
          { path: 'chamados', name: 'tickets', component: () => import('@/modules/tickets/TicketsPage.vue'), meta: { title: 'Chamados de pós-venda' } },
          { path: 'exportacao', name: 'exports', component: () => import('@/modules/exports/ExportsPage.vue'), meta: { title: 'Exportação de dados' } },
          { path: 'checklists', name: 'checklist-templates', component: () => import('@/modules/checklists/ChecklistTemplatesPage.vue'), meta: { title: 'Modelos de checklist' } },
          { path: 'checklists/:id', name: 'checklist-template', props: true, component: () => import('@/modules/checklists/ChecklistTemplatePage.vue'), meta: { title: 'Modelo de checklist' } },
          { path: 'projetos/:id', name: 'project', props: true, component: () => import('@/modules/commercial/ProjectPage.vue'), meta: { title: 'Projeto' } },
        ],
      },
      { path: '/:rest(.*)*', name: 'not-found', component: () => import('@/app/NotFoundPage.vue'), meta: { public: true, title: 'Página não encontrada' } },
    ],
  })

  // Guardas servem à experiência; a autorização real acontece no backend em cada requisição.
  router.beforeEach(async (to) => {
    const store = useSessionStore()
    let session: SessionInfo | undefined
    try {
      session = await queryClient.fetchQuery({ queryKey: sessionKey, queryFn: () => fetchSession(store), staleTime: 30_000 })
    } catch (err) {
      if (!(err instanceof ApiError && err.status === 401)) throw err
    }
    if (to.meta.public) {
      if (to.name === 'login' && session) return { name: !session.active_tenant ? 'select-tenant' : isPortalSession(session) ? 'portal' : 'home' }
      return true
    }
    if (!session) return { name: 'login', query: to.fullPath !== '/' ? { voltar: to.fullPath } : {} }
    if (!session.active_tenant && !to.meta.noTenant) return { name: 'select-tenant' }
    if (session.active_tenant && isPortalSession(session) !== !!to.meta.portal && !to.meta.noTenant) {
      return { name: isPortalSession(session) ? 'portal' : 'home' }
    }
    return true
  })
  router.afterEach((to) => {
    document.title = to.meta.title ? `${to.meta.title} · Operação solar` : 'Operação solar'
  })
  return router
}

/** Só aceita voltar para caminhos internos (evita redirecionamento aberto via ?voltar=). */
export function safeRedirect(target: unknown): string {
  return typeof target === 'string' && target.startsWith('/') && !target.startsWith('//') && !target.includes('\\') ? target : '/'
}
