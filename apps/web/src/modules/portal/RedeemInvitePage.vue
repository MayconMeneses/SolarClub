<script setup lang="ts">
import { Eye, EyeOff } from '@lucide/vue'
import { useMutation } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, call } from '@/shared/api/client'
import AppMark from '@/shared/ui/AppMark.vue'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { redeemErrorMessage } from './portalErrors'

// O token vem no fragmento (/convite#...), que o navegador não manda ao servidor nem põe no Referer (ADR 0031).
// Ele fica só na memória desta tela: sai da barra de endereço na hora e nunca vai para armazenamento do navegador.
// A troca passa pelo roteador para que nem o estado interno dele guarde o token.
const router = useRouter()
const token = window.location.hash.slice(1)
if (window.location.hash) void router.replace({ name: 'redeem-invite', hash: '' })

const name = ref('')
const email = ref('')
const password = ref('')
const showPassword = ref(false)
const fieldErrors = ref<{ name?: string; email?: string; password?: string }>({})
const validToken = computed(() => token.length >= 20 && token.length <= 100)

const redeem = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/portal/invites/redeem', {
        body: { token, display_name: name.value.trim(), email: email.value.trim(), password: password.value },
      }),
    ),
  onSuccess: () => {
    password.value = ''
  },
})

function submit(): void {
  const n = name.value.trim()
  const pw = [...password.value].length
  fieldErrors.value = {
    name: n ? undefined : 'Informe seu nome.',
    email: /^[^\s@]+@[^\s@]+$/.test(email.value.trim()) ? undefined : 'Informe um e-mail válido.',
    password: pw >= 15 && pw <= 128 ? undefined : 'A senha precisa ter de 15 a 128 caracteres.',
  }
  if (fieldErrors.value.name || fieldErrors.value.email || fieldErrors.value.password) return
  redeem.mutate()
}
</script>

<template>
  <main class="flex min-h-dvh items-start justify-center px-4 py-10 sm:items-center">
    <div class="w-full max-w-sm">
      <AppMark class="mb-8" />
      <h1 class="text-2xl font-semibold tracking-tight text-ink">Criar acesso ao portal</h1>

      <template v-if="redeem.isSuccess.value">
        <UiAlert tone="success" class="mt-6" data-testid="redeem-done">Acesso criado. Entre com o e-mail e a senha que você escolheu.</UiAlert>
        <RouterLink :to="{ name: 'login' }" class="mt-6 inline-flex h-11 items-center rounded-md bg-primary px-4 text-[15px] font-medium text-on-primary hover:bg-primary-hover">Entrar</RouterLink>
      </template>

      <UiAlert v-else-if="!validToken" tone="danger" class="mt-6" data-testid="redeem-error">
        Este link de convite está incompleto. Abra o link exatamente como recebeu ou peça um novo à empresa.
      </UiAlert>

      <template v-else>
        <p class="mt-1 text-[15px] text-ink-muted">Com este acesso você acompanha a instalação e baixa os documentos que a empresa compartilhar.</p>
        <UiAlert v-if="redeem.isError.value" tone="danger" class="mt-6" data-testid="redeem-error">
          {{ redeemErrorMessage(redeem.error.value) }}
        </UiAlert>
        <form class="mt-6 flex flex-col gap-4" novalidate @submit.prevent="submit">
          <UiTextField v-model="name" label="Seu nome" name="name" autocomplete="name" maxlength="120" :error="fieldErrors.name" />
          <UiTextField
            v-model="email"
            label="E-mail"
            type="email"
            name="email"
            autocomplete="username"
            inputmode="email"
            autocapitalize="none"
            spellcheck="false"
            maxlength="320"
            :error="fieldErrors.email"
          />
          <UiTextField
            v-model="password"
            label="Senha (de 15 a 128 caracteres)"
            :type="showPassword ? 'text' : 'password'"
            name="password"
            autocomplete="new-password"
            maxlength="128"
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
          <UiButton type="submit" block :loading="redeem.isPending.value">
            {{ redeem.isPending.value ? 'Criando…' : 'Criar acesso' }}
          </UiButton>
        </form>
      </template>
    </div>
  </main>
</template>
