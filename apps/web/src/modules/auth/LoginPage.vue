<script setup lang="ts">
import { Eye, EyeOff } from '@lucide/vue'
import { useMutation, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { safeRedirect } from '@/app/router'
import { api, call } from '@/shared/api/client'
import { resetClientState, sessionKey } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import AppMark from '@/shared/ui/AppMark.vue'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { loginErrorMessage } from './loginErrors'

const route = useRoute()
const router = useRouter()
const queryClient = useQueryClient()
const store = useSessionStore()

const email = ref('')
const password = ref('')
const showPassword = ref(false)
const fieldErrors = ref<{ email?: string; password?: string }>({})
const sessionExpired = computed(() => route.query.motivo === 'sessao')

const login = useMutation({
  mutationFn: () => call(() => api.POST('/api/v1/auth/login', { body: { email: email.value, password: password.value } })),
  onSuccess: async (info) => {
    // Usuário novo na mesma aba: nada do anterior pode sobrar no cache.
    resetClientState(queryClient, store)
    store.apply(info)
    queryClient.setQueryData(sessionKey, info)
    password.value = ''
    await router.replace(info.active_tenant ? safeRedirect(route.query.voltar) : { name: 'select-tenant' })
  },
})

function submit(): void {
  fieldErrors.value = {}
  if (!email.value.trim()) fieldErrors.value.email = 'Informe o e-mail.'
  if (!password.value) fieldErrors.value.password = 'Informe a senha.'
  if (fieldErrors.value.email || fieldErrors.value.password) return
  login.mutate()
}
</script>

<template>
  <main class="flex min-h-dvh items-start justify-center px-4 py-10 sm:items-center">
    <div class="w-full max-w-sm">
      <AppMark class="mb-8" />
      <h1 class="text-2xl font-semibold tracking-tight text-ink">Entrar</h1>
      <p class="mt-1 text-[15px] text-ink-muted">Use o e-mail e a senha cadastrados pela sua empresa.</p>

      <UiAlert v-if="sessionExpired && !login.isError.value" tone="warning" class="mt-6">
        Sua sessão terminou. Entre de novo para continuar.
      </UiAlert>
      <UiAlert v-if="login.isError.value" tone="danger" class="mt-6" data-testid="login-error">
        {{ loginErrorMessage(login.error.value) }}
      </UiAlert>

      <form class="mt-6 flex flex-col gap-4" novalidate @submit.prevent="submit">
        <UiTextField
          v-model="email"
          label="E-mail"
          type="email"
          name="email"
          autocomplete="username"
          inputmode="email"
          autocapitalize="none"
          spellcheck="false"
          :error="fieldErrors.email"
        />
        <UiTextField
          v-model="password"
          label="Senha"
          :type="showPassword ? 'text' : 'password'"
          name="password"
          autocomplete="current-password"
          :error="fieldErrors.password"
        >
          <template #trailing>
            <button
              type="button"
              class="absolute right-1 inline-flex size-9 items-center justify-center rounded-sm text-ink-muted hover:text-ink"
              :aria-label="showPassword ? 'Ocultar senha' : 'Mostrar senha'"
              :aria-pressed="showPassword"
              @click="showPassword = !showPassword"
            >
              <EyeOff v-if="showPassword" class="size-5" aria-hidden="true" />
              <Eye v-else class="size-5" aria-hidden="true" />
            </button>
          </template>
        </UiTextField>
        <UiButton type="submit" block :loading="login.isPending.value">
          {{ login.isPending.value ? 'Entrando…' : 'Entrar' }}
        </UiButton>
      </form>
      <p class="mt-6 text-sm text-ink-muted">Esqueceu a senha? A recuperação pelo sistema ainda não está disponível; fale com o responsável pela conta da sua empresa.</p>
    </div>
  </main>
</template>
