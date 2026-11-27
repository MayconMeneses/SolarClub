import { VueQueryPlugin } from '@tanstack/vue-query'
import { createPinia } from 'pinia'
import { createApp } from 'vue'
import App from './App.vue'
import { createQueryClient } from './app/queryClient'
import { registerServiceWorker } from './app/pwa'
import { createAppRouter } from './app/router'
import { setUnauthorizedHandler } from './shared/api/client'
import { resetClientState } from './shared/session/session'
import { useSessionStore } from './shared/session/store'
import './styles/main.css'

const queryClient = createQueryClient()
const pinia = createPinia()
const router = createAppRouter(queryClient)

// Sessão expirou ou foi revogada em qualquer chamada: limpa tudo e volta para a entrada.
setUnauthorizedHandler(() => {
  resetClientState(queryClient, useSessionStore(pinia))
  const current = router.currentRoute.value
  if (current.matched.length > 0 && !current.meta.public) void router.replace({ name: 'login', query: { voltar: current.fullPath, motivo: 'sessao' } })
})

createApp(App).use(pinia).use(router).use(VueQueryPlugin, { queryClient }).mount('#app')
registerServiceWorker()
