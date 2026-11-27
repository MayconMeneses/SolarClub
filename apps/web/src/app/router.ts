import type { QueryClient } from '@tanstack/vue-query'
import { createRouter, createWebHistory, type Router } from 'vue-router'
import { ApiError, type SessionInfo } from '@/shared/api/client'
import { fetchSession, sessionKey } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'

declare module 'vue-router' {
  interface RouteMeta {
    /** Telas que não exigem sessão (login). */
    public?: boolean
    /** Telas que funcionam sem empresa ativa (escolha de empresa). */
    noTenant?: boolean
    title?: string
  }
}

export function createAppRouter(queryClient: QueryClient): Router {
  const router = createRouter({
    history: createWebHistory(),
    routes: [
      { path: '/entrar', name: 'login', component: () => import('@/modules/auth/LoginPage.vue'), meta: { public: true, title: 'Entrar' } },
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
      return to.name === 'login' && session ? { name: session.active_tenant ? 'home' : 'select-tenant' } : true
    }
    if (!session) return { name: 'login', query: to.fullPath !== '/' ? { voltar: to.fullPath } : {} }
    if (!session.active_tenant && !to.meta.noTenant) return { name: 'select-tenant' }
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
