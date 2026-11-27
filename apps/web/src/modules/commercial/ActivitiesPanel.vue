<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { api, call, type Activity } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import { commercialError } from './errors'
import { activityKindLabel, formatDateTime } from './format'

const props = defineProps<{ opportunityId: string }>()
const { canWork } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const params = computed(() => ({ path: { opportunityId: props.opportunityId } }))
const activities = useQuery({
  queryKey: ['activities', () => props.opportunityId],
  queryFn: () => call(() => api.GET('/api/v1/opportunities/{opportunityId}/activities', { params: params.value })),
})

const kindOptions = (Object.keys(activityKindLabel) as Activity['kind'][]).map((value) => ({ value, label: activityKindLabel[value] }))
const kind = ref<Activity['kind']>('note')
const body = ref('')
const bodyError = ref('')
const add = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/opportunities/{opportunityId}/activities', {
        params: { ...params.value, header: store.csrfHeader() },
        body: { kind: kind.value, body: body.value.trim() },
      }),
    ),
  // A atividade confirmada pelo servidor entra na lista na hora; a nova busca só confirma em segundo plano.
  onSuccess: async (created) => {
    body.value = ''
    queryClient.setQueryData<{ items: Activity[] }>(['activities', props.opportunityId], (old) => ({ items: [created, ...(old?.items ?? [])] }))
    await queryClient.invalidateQueries({ queryKey: ['activities'] })
  },
})
function submit() {
  bodyError.value = body.value.trim() ? '' : 'Descreva o que aconteceu.'
  if (!bodyError.value) add.mutate()
}
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Atividades</h2>
    <form v-if="canWork('opportunity.record.write')" class="mt-2 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate @submit.prevent="submit">
      <UiSelect v-model="kind" label="Tipo" :options="kindOptions" />
      <UiTextArea v-model="body" label="O que aconteceu" maxlength="4000" :error="bodyError" />
      <UiAlert v-if="add.isError.value" tone="danger">{{ commercialError(add.error.value) }}</UiAlert>
      <UiButton type="submit" variant="secondary" class="w-fit" :loading="add.isPending.value">Registrar atividade</UiButton>
    </form>
    <p v-if="activities.isPending.value" class="mt-4 text-ink-muted" role="status">Carregando atividades…</p>
    <p v-else-if="activities.data.value?.items.length === 0" class="mt-4 text-ink-muted">Nenhuma atividade registrada.</p>
    <ol v-else class="mt-4 space-y-3" data-testid="activities-list">
      <li v-for="a in activities.data.value?.items" :key="a.id" class="rounded-lg border border-border bg-surface px-4 py-3">
        <p class="text-sm text-ink-muted">{{ activityKindLabel[a.kind] }} · {{ a.author_name }} · {{ formatDateTime(a.occurred_at) }}</p>
        <p class="mt-1 whitespace-pre-line break-words text-ink">{{ a.body }}</p>
      </li>
    </ol>
  </div>
</template>
