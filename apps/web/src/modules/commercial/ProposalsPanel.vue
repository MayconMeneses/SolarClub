<script setup lang="ts">
import { useMutation, useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, call } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from './errors'
import { formatCents, versionStatusLabel } from './format'

const props = defineProps<{ opportunityId: string; closed: boolean }>()
const { canWork } = useSession()
const store = useSessionStore()
const router = useRouter()
const params = computed(() => ({ path: { opportunityId: props.opportunityId } }))
const proposals = useQuery({
  queryKey: ['proposals', () => props.opportunityId],
  queryFn: () => call(() => api.GET('/api/v1/opportunities/{opportunityId}/proposals', { params: params.value })),
})

const title = ref('')
const titleError = ref('')
const create = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/opportunities/{opportunityId}/proposals', {
        params: { ...params.value, header: store.csrfHeader() },
        body: { title: title.value.trim() },
      }),
    ),
  onSuccess: (p) => router.push({ name: 'proposal', params: { id: p.id } }),
})
function submit() {
  titleError.value = title.value.trim() ? '' : 'Informe um título para a proposta.'
  if (!titleError.value) create.mutate()
}
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Propostas</h2>
    <p v-if="proposals.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando propostas…</p>
    <p v-else-if="proposals.data.value?.items.length === 0" class="mt-2 text-ink-muted">Nenhuma proposta ainda.</p>
    <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="proposals-list">
      <li v-for="p in proposals.data.value?.items" :key="p.id">
        <RouterLink :to="{ name: 'proposal', params: { id: p.id } }" class="flex items-center justify-between gap-4 px-4 py-3 hover:bg-surface-muted">
          <span class="min-w-0 truncate"><span class="font-medium text-ink">{{ p.code }}</span> <span class="text-ink-muted">{{ p.title }}</span></span>
          <span class="shrink-0 text-sm text-ink-muted">v{{ p.latest_version_number }} {{ versionStatusLabel[p.latest_status] }} · {{ formatCents(p.latest_total_cents) }}</span>
        </RouterLink>
      </li>
    </ul>
    <form v-if="canWork('proposal.record.write') && !closed" class="mt-4 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate @submit.prevent="submit">
      <UiTextField v-model="title" label="Título da nova proposta" maxlength="200" autocomplete="off" :error="titleError" />
      <UiAlert v-if="create.isError.value" tone="danger">{{ commercialError(create.error.value) }}</UiAlert>
      <UiButton type="submit" class="w-fit" :loading="create.isPending.value">Criar proposta</UiButton>
    </form>
  </div>
</template>
