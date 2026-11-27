<script setup lang="ts">
import { Building2, ChevronRight } from '@lucide/vue'
import { useSession } from '@/shared/session/session'
import AppMark from '@/shared/ui/AppMark.vue'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import { useLogout, useMyTenants, useSelectTenant } from './useTenants'

const { session } = useSession()
const tenants = useMyTenants()
const select = useSelectTenant()
const logout = useLogout()
</script>

<template>
  <main class="flex min-h-dvh items-start justify-center px-4 py-10 sm:items-center">
    <div class="w-full max-w-md">
      <AppMark class="mb-8" />
      <h1 class="text-2xl font-semibold tracking-tight text-ink">Escolha a empresa</h1>
      <p v-if="(tenants.data.value?.length ?? 0) > 1" class="mt-1 text-[15px] text-ink-muted">
        {{ session?.user.display_name }}, você tem acesso a mais de uma empresa. Escolha onde vai trabalhar agora.
      </p>

      <p v-if="tenants.isPending.value" class="mt-6 text-ink-muted" role="status">Carregando empresas…</p>
      <UiAlert v-else-if="tenants.isError.value" tone="danger" class="mt-6">
        Não foi possível carregar suas empresas.
        <button type="button" class="ml-1 font-medium underline" @click="tenants.refetch()">Tentar de novo</button>
      </UiAlert>
      <UiAlert v-else-if="tenants.data.value?.length === 0" tone="info" class="mt-6">
        Você não tem acesso a nenhuma empresa ativa no momento. Fale com o responsável pela conta da sua empresa.
      </UiAlert>
      <ul v-else class="mt-6 flex flex-col gap-2">
        <li v-for="t in tenants.data.value" :key="t.id">
          <button
            type="button"
            class="flex min-h-14 w-full items-center gap-3 rounded-lg border border-border bg-surface px-4 text-left hover:border-border-strong disabled:opacity-60"
            :disabled="select.isPending.value"
            @click="select.mutate(t.id)"
          >
            <Building2 class="size-5 shrink-0 text-ink-muted" aria-hidden="true" />
            <span class="flex-1 font-medium text-ink">{{ t.name }}</span>
            <span v-if="select.isPending.value && select.variables.value === t.id" class="text-sm text-ink-muted">Abrindo…</span>
            <ChevronRight v-else class="size-5 text-ink-muted" aria-hidden="true" />
          </button>
        </li>
      </ul>
      <UiAlert v-if="select.isError.value" tone="danger" class="mt-4">
        Não foi possível abrir essa empresa. Atualize a lista e tente de novo.
      </UiAlert>
      <UiButton variant="ghost" class="mt-6" :loading="logout.isPending.value" @click="logout.mutate()">Sair</UiButton>
    </div>
  </main>
</template>
