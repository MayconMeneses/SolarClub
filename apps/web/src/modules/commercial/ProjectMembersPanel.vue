<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { api, call } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import { commercialError } from './errors'

// Pessoas vinculadas ao projeto (ADR 0016): é o vínculo que dá acesso a engenharia e campo.
const props = defineProps<{ projectId: string }>()
const { can } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const canManage = computed(() => can('project.member.manage'))
const path = computed(() => ({ projectId: props.projectId }))
const members = useQuery({
  queryKey: ['project-members', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/members', { params: { path: path.value } })),
})
const people = useQuery({
  queryKey: ['commercial-owners'],
  enabled: canManage,
  queryFn: () => call(() => api.GET('/api/v1/commercial/owners')),
})
const candidates = computed(() => {
  const linked = new Set(members.data.value?.items.map((m) => m.membership_id))
  return (people.data.value?.items ?? []).filter((p) => !linked.has(p.membership_id)).map((p) => ({ value: p.membership_id, label: p.display_name }))
})
const chosen = ref('')

const add = useMutation({
  mutationFn: (membershipId: string) =>
    call(() => api.POST('/api/v1/projects/{projectId}/members', { params: { path: path.value, header: store.csrfHeader() }, body: { membership_id: membershipId } })),
  onSuccess: (list) => {
    chosen.value = ''
    queryClient.setQueryData(['project-members', props.projectId], list)
  },
})
const remove = useMutation({
  mutationFn: (membershipId: string) =>
    call(() =>
      api.DELETE('/api/v1/projects/{projectId}/members/{membershipId}', {
        params: { path: { ...path.value, membershipId }, header: store.csrfHeader() },
      }),
    ),
  onSuccess: () => queryClient.invalidateQueries({ queryKey: ['project-members'] }),
})
function submit() {
  const id = chosen.value || candidates.value[0]?.value
  if (id) add.mutate(id)
}
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Equipe do projeto</h2>
    <p class="text-sm text-ink-muted">Engenharia e campo só enxergam os projetos em que estão vinculados.</p>
    <p v-if="members.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando equipe…</p>
    <p v-else-if="members.data.value?.items.length === 0" class="mt-2 text-ink-muted">Ninguém vinculado ainda.</p>
    <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="project-members">
      <li v-for="m in members.data.value?.items" :key="m.membership_id" class="flex items-center justify-between gap-4 px-4 py-3">
        <span class="min-w-0 truncate text-ink">{{ m.display_name }}</span>
        <UiButton
          v-if="canManage"
          size="sm"
          variant="secondary"
          :aria-label="`Desvincular ${m.display_name}`"
          :loading="remove.isPending.value && remove.variables.value === m.membership_id"
          @click="remove.mutate(m.membership_id)"
        >
          Desvincular
        </UiButton>
      </li>
    </ul>
    <UiReveal v-if="canManage && candidates.length" class="mt-4" label="Vincular alguém">
      <form class="grid gap-3 rounded-lg border border-border bg-surface p-4 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end" novalidate @submit.prevent="submit">
        <UiSelect v-model="chosen" label="Vincular pessoa" :options="[{ value: '', label: 'Escolha…' }, ...candidates]" />
        <UiButton type="submit" variant="secondary" :loading="add.isPending.value" :disabled="!chosen">Vincular</UiButton>
      </form>
    </UiReveal>
    <UiAlert v-if="add.isError.value || remove.isError.value" tone="danger" class="mt-2">{{ commercialError(add.error.value ?? remove.error.value) }}</UiAlert>
  </div>
</template>
