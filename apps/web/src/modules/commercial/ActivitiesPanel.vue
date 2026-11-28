<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { api, call, type Activity } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import { commercialError } from './errors'
import { activityKindLabel, formatDateTime, stageLabel } from './format'

// Histórico da oportunidade (ADR 0014): eventos automáticos + atividades registradas à mão, mais recentes primeiro.
type Item = components['schemas']['TimelineItem']
const props = defineProps<{ opportunityId: string }>()
const { canWork } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const params = computed(() => ({ path: { opportunityId: props.opportunityId } }))
const timeline = useQuery({
  queryKey: ['timeline', () => props.opportunityId],
  queryFn: () => call(() => api.GET('/api/v1/opportunities/{opportunityId}/timeline', { params: params.value })),
})

const stage = (v: string | null) => (v && v in stageLabel ? stageLabel[v as keyof typeof stageLabel] : (v ?? ''))
const rejectReason: Record<string, string> = {
  checksum_mismatch: 'o arquivo chegou diferente do enviado',
  type_mismatch: 'o tipo real não confere',
  size_mismatch: 'tamanho diferente do informado',
  hash_mismatch: 'conteúdo alterado',
  malware_test_signature: 'possível vírus',
}
function describe(it: Item): string {
  const ref = it.ref_label ?? ''
  switch (it.kind) {
    case 'created':
      return 'Lead cadastrado'
    case 'stage_changed':
      return `Etapa: ${stage(it.from_value)} → ${stage(it.to_value)}`
    case 'owner_changed':
      return `Responsável agora: ${it.to_value ?? ''}`
    case 'proposal_created':
      return `Proposta ${ref} criada`
    case 'proposal_sent':
      return `Proposta ${ref} enviada`
    case 'proposal_accepted':
      return `Aceite registrado: ${ref}`
    case 'project_created':
      return `Projeto ${ref} criado`
    case 'document_added':
      return `Documento enviado: ${ref}`
    case 'document_verified':
      return `Documento disponível: ${ref}`
    case 'document_rejected':
      return `Documento recusado: ${ref}${it.to_value ? ` (${rejectReason[it.to_value] ?? it.to_value})` : ''}`
    case 'task_created':
      return `Tarefa criada: ${ref}`
    case 'task_completed':
      return `Tarefa concluída: ${ref}`
  }
  return it.kind
}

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
  // A atividade confirmada pelo servidor entra no histórico na hora; a nova busca só confirma em segundo plano.
  onSuccess: async (a) => {
    body.value = ''
    const item: Item = { id: a.id, source: 'activity', kind: a.kind, occurred_at: a.occurred_at, actor_name: a.author_name, body: a.body,
      from_value: null, to_value: null, ref_id: null, ref_label: null }
    queryClient.setQueryData<{ items: Item[] }>(['timeline', props.opportunityId], (old) => ({ items: [item, ...(old?.items ?? [])] }))
    await queryClient.invalidateQueries({ queryKey: ['timeline'] })
  },
})
function submit() {
  bodyError.value = body.value.trim() ? '' : 'Descreva o que aconteceu.'
  if (!bodyError.value) add.mutate()
}
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Histórico</h2>
    <form v-if="canWork('opportunity.record.write')" class="mt-2 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate @submit.prevent="submit">
      <UiSelect v-model="kind" label="Tipo" :options="kindOptions" />
      <UiTextArea v-model="body" label="O que aconteceu" maxlength="4000" :error="bodyError" />
      <UiAlert v-if="add.isError.value" tone="danger">{{ commercialError(add.error.value) }}</UiAlert>
      <UiButton type="submit" variant="secondary" class="w-fit" :loading="add.isPending.value">Registrar atividade</UiButton>
    </form>
    <p v-if="timeline.isPending.value" class="mt-4 text-ink-muted" role="status">Carregando histórico…</p>
    <ol v-else class="mt-4 space-y-3" data-testid="activities-list">
      <li
        v-for="it in timeline.data.value?.items"
        :key="it.id"
        class="rounded-lg border px-4 py-3"
        :class="it.source === 'activity' ? 'border-border bg-surface' : 'border-transparent bg-surface-muted'"
        :data-kind="it.kind"
      >
        <p class="text-sm text-ink-muted">
          <template v-if="it.source === 'activity'">{{ activityKindLabel[it.kind as Activity['kind']] ?? it.kind }} · </template>
          {{ it.actor_name ?? 'Sistema' }} · {{ formatDateTime(it.occurred_at) }}
        </p>
        <p v-if="it.source === 'activity'" class="mt-1 whitespace-pre-line break-words text-ink">{{ it.body }}</p>
        <p v-else class="mt-1 break-words text-ink">{{ describe(it) }}</p>
      </li>
    </ol>
  </div>
</template>
