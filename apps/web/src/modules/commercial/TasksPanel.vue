<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from './errors'
import { formatDate } from './format'

type Task = components['schemas']['Task']
const props = defineProps<{ opportunityId: string; closed: boolean }>()
const { canWork } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const path = computed(() => ({ opportunityId: props.opportunityId }))
const tasks = useQuery({
  queryKey: ['tasks', () => props.opportunityId],
  queryFn: () => call(() => api.GET('/api/v1/opportunities/{opportunityId}/tasks', { params: { path: path.value } })),
})
const canEdit = computed(() => canWork('opportunity.record.write') && !props.closed)

function replaceTask(t: Task) {
  queryClient.setQueryData<{ items: Task[] }>(['tasks', props.opportunityId], (old) => {
    const rest = (old?.items ?? []).filter((x) => x.id !== t.id)
    return { items: t.status === 'open' ? [t, ...rest] : [...rest, t] }
  })
}
async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['tasks'] })
  await queryClient.invalidateQueries({ queryKey: ['commercial-exceptions'] })
  await queryClient.invalidateQueries({ queryKey: ['timeline'] })
}

const title = ref('')
const due = ref('')
const titleError = ref('')
const create = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/opportunities/{opportunityId}/tasks', {
        params: { path: path.value, header: store.csrfHeader() },
        body: { title: title.value.trim(), ...(due.value ? { due_date: due.value } : {}) },
      }),
    ),
  onSuccess: async (t) => {
    title.value = ''
    due.value = ''
    replaceTask(t)
    await refresh()
  },
})
function submit() {
  titleError.value = title.value.trim() ? '' : 'Descreva a tarefa.'
  if (!titleError.value) create.mutate()
}
const complete = useMutation({
  mutationFn: (t: Task) =>
    call(() =>
      api.POST('/api/v1/opportunities/{opportunityId}/tasks/{taskId}/complete', {
        params: { path: { ...path.value, taskId: t.id }, header: store.csrfHeader() },
      }),
    ),
  onSuccess: async (t) => {
    replaceTask(t)
    await refresh()
  },
})
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Tarefas</h2>
    <p v-if="tasks.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando tarefas…</p>
    <p v-else-if="tasks.data.value?.items.length === 0" class="mt-2 text-ink-muted">Nenhuma tarefa.</p>
    <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="tasks-list">
      <li v-for="t in tasks.data.value?.items" :key="t.id" class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:gap-4">
        <span class="min-w-0 flex-1">
          <span class="block break-words text-ink" :class="t.status === 'done' ? 'text-ink-muted line-through' : ''">{{ t.title }}</span>
          <span class="block text-sm text-ink-muted">
            {{ t.assignee_name }}<template v-if="t.due_date"> · até {{ formatDate(t.due_date) }}</template>
            <template v-if="t.status === 'done'"> · concluída</template>
          </span>
        </span>
        <UiButton
          v-if="canEdit && t.status === 'open'"
          size="sm"
          variant="secondary"
          class="w-fit"
          :loading="complete.isPending.value && complete.variables.value?.id === t.id"
          :aria-label="`Concluir tarefa: ${t.title}`"
          @click="complete.mutate(t)"
        >
          Concluir
        </UiButton>
      </li>
    </ul>
    <UiAlert v-if="complete.isError.value" tone="danger" class="mt-2">{{ commercialError(complete.error.value) }}</UiAlert>
    <form v-if="canEdit" class="mt-4 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate @submit.prevent="submit">
      <div class="grid gap-3 sm:grid-cols-[1fr_12rem]">
        <UiTextField v-model="title" label="Nova tarefa" maxlength="200" autocomplete="off" :error="titleError" />
        <UiTextField v-model="due" label="Prazo (opcional)" type="date" />
      </div>
      <UiAlert v-if="create.isError.value" tone="danger">{{ commercialError(create.error.value) }}</UiAlert>
      <UiButton type="submit" variant="secondary" class="w-fit" :loading="create.isPending.value">Criar tarefa</UiButton>
    </form>
  </div>
</template>
