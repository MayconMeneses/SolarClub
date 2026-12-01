<script setup lang="ts">
import { useMutation, useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError, call } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import ContentNotice from './ContentNotice.vue'
import { checklistError } from './labels'

const { can } = useSession()
const store = useSessionStore()
const router = useRouter()
const allowed = computed(() => can('checklist.template.manage', 'tenant'))

const templates = useQuery({
  queryKey: ['checklist-templates'],
  enabled: allowed,
  queryFn: () => call(() => api.GET('/api/v1/checklist-templates')),
})
const rows = computed(() => templates.data.value?.items ?? [])
const forbidden = computed(() => !allowed.value || (templates.error.value instanceof ApiError && templates.error.value.status === 403))

const name = ref('')
const nameError = ref('')
const create = useMutation({
  mutationFn: () =>
    call(() => api.POST('/api/v1/checklist-templates', { params: { header: store.csrfHeader() }, body: { name: name.value.trim() } })),
  onSuccess: (t) => router.push({ name: 'checklist-template', params: { id: t.id } }),
})
function submit() {
  nameError.value = name.value.trim() ? '' : 'Informe o nome do modelo.'
  if (!nameError.value) create.mutate()
}
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">Modelos de checklist</h1>
    <UiAlert v-if="forbidden" tone="info" class="mt-6" data-testid="no-permission">
      Só a administração da empresa escreve modelos de checklist. Se precisar, fale com um administrador.
    </UiAlert>
    <template v-else>
      <ContentNotice class="mt-4" />
      <form class="mt-6 grid gap-4 rounded-lg border border-border bg-surface p-4 sm:grid-cols-[1fr_auto] sm:items-end" novalidate @submit.prevent="submit">
        <UiTextField v-model="name" label="Nome do novo modelo" maxlength="120" autocomplete="off" :error="nameError" />
        <UiButton type="submit" :loading="create.isPending.value">Criar modelo</UiButton>
        <UiAlert v-if="create.isError.value" tone="danger" class="sm:col-span-2">{{ checklistError(create.error.value) }}</UiAlert>
      </form>

      <p v-if="templates.isPending.value" class="mt-6 text-ink-muted" role="status">Carregando modelos…</p>
      <UiAlert v-else-if="templates.isError.value" tone="danger" class="mt-6">
        Não foi possível carregar os modelos.
        <button type="button" class="ml-1 font-medium underline" @click="templates.refetch()">Tentar de novo</button>
      </UiAlert>
      <p v-else-if="rows.length === 0" class="mt-6 text-ink-muted">Nenhum modelo ainda. Crie o primeiro acima.</p>
      <ul v-else class="mt-6 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="checklist-templates">
        <li v-for="t in rows" :key="t.id">
          <RouterLink :to="{ name: 'checklist-template', params: { id: t.id } }" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-4 py-3 hover:bg-surface-muted">
            <span class="min-w-0 truncate font-medium text-ink">{{ t.name }}</span>
            <span class="shrink-0 text-sm text-ink-muted">
              {{ t.archived ? 'Arquivado · ' : '' }}{{ t.published_number ? `Publicada: versão ${t.published_number}` : 'Nenhuma versão publicada' }}{{ t.has_draft ? ' · rascunho aberto' : '' }}
            </span>
          </RouterLink>
        </li>
      </ul>
    </template>
  </section>
</template>
