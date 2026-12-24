<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { api, call, type Ticket, type TicketChannel, type TicketPriority, type TicketStatus } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import { useHashTarget } from '@/shared/hashTarget'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { formatDate, formatDateTime } from '@/modules/commercial/format'
import { channelLabel, eventText, isClosed, nextStatuses, priorityLabel, statusLabel, ticketError } from './labels'
import TicketConversation from './TicketConversation.vue'
import WorkOrders from './WorkOrders.vue'

// Chamados de pós-venda do projeto (ADR 0026): próxima ação com data enquanto ativo, responsável do "atribuído" em
// diante, resolução ao resolver, fechado definitivo. A trilha de cada chamado só cresce.
const props = defineProps<{ projectId: string }>()
const { can, session } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const canWrite = computed(() => can('ticket.record.write', 'project'))
const canAssign = computed(() => can('ticket.record.assign', 'project'))
const path = computed(() => ({ projectId: props.projectId }))

const tickets = useQuery({
  queryKey: ['project-tickets', () => props.projectId],
  // O cliente abre chamado pelo portal a qualquer hora: ao voltar ao projeto, a lista nunca pode abrir velha.
  refetchOnMount: 'always',
  // Foto em verificação (do cliente ou da equipe, ADR 0043): confere de novo até o worker decidir, como no portal.
  refetchInterval: (q) => (q.state.data?.items.some((t) => t.photos.some((p) => p.status === 'processing')) ? 2000 : false),
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/tickets', { params: { path: path.value } })),
})
const assets = useQuery({
  queryKey: ['project-assets', () => props.projectId],
  enabled: canWrite,
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/assets', { params: { path: path.value } })),
})
const members = useQuery({
  queryKey: ['project-members', () => props.projectId],
  enabled: canAssign,
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/members', { params: { path: path.value } })),
})
const assetOptions = computed(() => [
  { value: '', label: 'Nenhum' },
  ...(assets.data.value?.items ?? []).filter((a) => a.status === 'installed').map((a) => ({ value: a.id, label: `${a.manufacturer} · ${a.serial}` })),
])
// Responsável: vinculados ao projeto e, para quem tem chamados na empresa toda, a própria pessoa.
const assigneeOptions = computed(() => {
  const out = (members.data.value?.items ?? []).map((m) => ({ value: m.membership_id, label: m.display_name }))
  const me = session.value?.active_tenant?.membership_id
  if (me && can('ticket.record.write', 'tenant') && !out.some((o) => o.value === me)) out.unshift({ value: me, label: 'Eu' })
  return out
})
const channelOptions = Object.entries(channelLabel)
  // Chamado "portal" só nasce da conta do cliente (ADR 0032).
  .filter(([value]) => value !== 'portal')
  .map(([value, label]) => ({ value: value as TicketChannel, label }))
const priorityOptions = Object.entries(priorityLabel).map(([value, label]) => ({ value: value as TicketPriority, label }))

useHashTarget(() => tickets.data.value)

const failure = ref('')
async function refresh() {
  failure.value = ''
  await queryClient.invalidateQueries({ queryKey: ['project-tickets'] })
  await queryClient.invalidateQueries({ queryKey: ['tickets-active'] })
  await queryClient.invalidateQueries({ queryKey: ['agenda'] })
}

type OpenForm = { title: string; description: string; channel: TicketChannel; priority: TicketPriority; asset: string; next: string; due: string }
const form = reactive<OpenForm>({ title: '', description: '', channel: 'phone', priority: 'normal', asset: '', next: '', due: '' })
const open = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/tickets', {
        params: { path: path.value, header: store.csrfHeader() },
        body: {
          title: form.title.trim(),
          description: form.description.trim(),
          opened_via: form.channel,
          priority: form.priority,
          asset_id: form.asset || null,
          next_action: form.next.trim(),
          next_action_due: form.due,
        },
      }),
    ),
  onSuccess: async () => {
    Object.assign(form, { title: '', description: '', asset: '', next: '', due: '' })
    await refresh()
  },
  onError: (err) => (failure.value = ticketError(err)),
})
function submitOpen() {
  if (!form.title.trim() || !form.description.trim() || !form.next.trim() || !form.due) {
    failure.value = 'Informe título, descrição, próxima ação e a data dela.'
    return
  }
  open.mutate()
}

// Atualização: um formulário por vez, com o estado completo do chamado. A lista se atualiza sozinha (ADR 0050), então
// a gravação leva a versão que a pessoa abriu: se outro mudou o chamado nesse meio tempo, o servidor recusa.
const editing = ref<Ticket | null>(null)
type EditForm = { status: TicketStatus; priority: TicketPriority; next: string; due: string; resolution: string; note: string; assignee: string }
const edit = reactive<EditForm>({ status: 'open', priority: 'normal', next: '', due: '', resolution: '', note: '', assignee: '' })
function startEdit(t: Ticket) {
  editing.value = t
  Object.assign(edit, {
    status: t.status,
    priority: t.priority,
    next: t.next_action ?? '',
    due: t.next_action_due ?? '',
    resolution: t.resolution ?? '',
    note: '',
    assignee: t.assignee_membership_id ?? '',
  })
}
const changedMeanwhile = (t: Ticket) =>
  editing.value?.id === t.id && editing.value.version !== t.version && !update.isPending.value && !assign.isPending.value
function failed(err: unknown) {
  failure.value = ticketError(err)
  void queryClient.invalidateQueries({ queryKey: ['project-tickets'] })
}
const statusOptions = computed(() =>
  editing.value ? [editing.value.status, ...nextStatuses[editing.value.status]].map((s) => ({ value: s, label: statusLabel[s] })) : [],
)
const update = useMutation({
  mutationFn: (t: Ticket) =>
    call(() =>
      api.PATCH('/api/v1/projects/{projectId}/tickets/{ticketId}', {
        params: { path: { projectId: props.projectId, ticketId: t.id }, header: store.csrfHeader() },
        body: {
          version: t.version,
          title: t.title,
          description: t.description,
          priority: edit.priority,
          status: edit.status,
          next_action: isClosed(edit.status) ? null : edit.next.trim() || null,
          next_action_due: isClosed(edit.status) ? null : edit.due || null,
          resolution: isClosed(edit.status) ? edit.resolution.trim() || null : null,
          note: edit.note.trim() || null,
        },
      }),
    ),
  onSuccess: async (_, t) => {
    // Fecha só depois da releitura: antes disso a lista ainda mostra o registro antigo, com os botões ativos.
    await refresh()
    if (editing.value?.id === t.id) editing.value = null
  },
  onError: failed,
})
const assign = useMutation({
  mutationFn: (t: Ticket) =>
    call(() =>
      api.PUT('/api/v1/projects/{projectId}/tickets/{ticketId}/assignee', {
        params: { path: { projectId: props.projectId, ticketId: t.id }, header: store.csrfHeader() },
        body: { version: t.version, membership_id: edit.assignee },
      }),
    ),
  onSuccess: async (t) => {
    await refresh()
    if (t) startEdit(t)
  },
  onError: failed,
})
</script>

<template>
  <section aria-labelledby="tickets-title">
    <h2 id="tickets-title" class="text-lg font-semibold text-ink">Chamados de pós-venda</h2>
    <p class="text-sm text-ink-muted">Cada chamado tem próxima ação com data até ser resolvido. O histórico de cada um não pode ser apagado.</p>
    <p v-if="tickets.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando chamados…</p>
    <UiAlert v-else-if="tickets.isError.value" tone="danger" class="mt-2">{{ ticketError(tickets.error.value, 'Não foi possível carregar os chamados.') }}</UiAlert>
    <template v-else>
      <p v-if="tickets.data.value?.items.length === 0" class="mt-2 text-[15px] text-ink-muted">Nenhum chamado neste projeto.</p>
      <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="tickets">
        <li v-for="t in tickets.data.value?.items" :id="`chamado-${t.id}`" :key="t.id" class="grid scroll-mt-4 gap-2 px-4 py-3">
          <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
            <p class="min-w-0 text-[15px] font-medium text-ink">{{ t.title }}</p>
            <p class="text-sm text-ink-muted">
              <span data-testid="ticket-status">{{ statusLabel[t.status] }}</span> · prioridade {{ priorityLabel[t.priority] }}
            </p>
          </div>
          <p class="text-[15px] text-ink">{{ t.description }}</p>
          <p class="text-sm text-ink-muted">
            {{ channelLabel[t.opened_via] }}
            <template v-if="t.asset"> · equipamento <span class="font-mono">{{ t.asset.serial }}</span></template>
            · responsável: {{ t.assignee_name ?? 'ninguém ainda' }}
          </p>
          <p v-if="t.next_action" class="text-sm text-ink">
            Próxima ação: {{ t.next_action }} até {{ formatDate(t.next_action_due ?? '') }}
            <span v-if="t.overdue" class="ml-1 rounded bg-danger/10 px-1.5 py-0.5 text-xs font-medium text-danger">Atrasada</span>
          </p>
          <p v-if="t.resolution" class="text-sm text-ink">Resolução: {{ t.resolution }}</p>
          <p v-if="t.customer_rating" class="break-words text-sm text-ink" data-testid="ticket-rating">
            Avaliação do cliente: {{ t.customer_rating.score }} de 5<template v-if="t.customer_rating.comment"> · “{{ t.customer_rating.comment }}”</template>
            <span class="text-ink-muted"> (atendimento resolvido em {{ formatDateTime(t.customer_rating.resolved_at) }})</span>
          </p>

          <div v-if="(canWrite || canAssign) && t.status !== 'closed' && editing?.id !== t.id">
            <UiButton size="sm" variant="secondary" :aria-label="`Atualizar chamado ${t.title}`" @click="startEdit(t)">Atualizar</UiButton>
          </div>
          <div v-if="editing?.id === t.id" class="grid gap-3 rounded-md border border-border p-3" :data-testid="`ticket-edit-${t.title}`">
            <p v-if="changedMeanwhile(t)" class="text-sm text-danger" role="status" data-testid="ticket-stale">
              Este chamado mudou enquanto você editava. Para não apagar a mudança, desista e abra de novo.
            </p>
            <form v-if="canAssign" class="flex flex-wrap items-end gap-2" novalidate @submit.prevent="editing && edit.assignee && assign.mutate(editing)">
              <UiSelect v-model="edit.assignee" label="Responsável" :options="[{ value: '', label: 'Escolha' }, ...assigneeOptions]" class="min-w-56" />
              <UiButton type="submit" size="sm" variant="secondary" :disabled="update.isPending.value" :loading="assign.isPending.value">Definir responsável</UiButton>
            </form>
            <form v-if="canWrite" class="grid gap-3 sm:grid-cols-2" novalidate @submit.prevent="editing && update.mutate(editing)">
              <UiSelect v-model="edit.status" label="Estado" :options="statusOptions" />
              <UiSelect v-model="edit.priority" label="Prioridade" :options="priorityOptions" />
              <template v-if="!isClosed(edit.status)">
                <UiTextField v-model="edit.next" label="Próxima ação" maxlength="300" />
                <UiTextField v-model="edit.due" label="Data da próxima ação" type="date" />
              </template>
              <UiTextArea v-else v-model="edit.resolution" label="Resolução" maxlength="1000" class="sm:col-span-2" />
              <UiTextArea v-model="edit.note" label="Observação (vai para o histórico)" maxlength="1000" class="sm:col-span-2" />
              <div class="flex flex-wrap gap-2 sm:col-span-2">
                <UiButton type="submit" size="sm" :disabled="assign.isPending.value" :loading="update.isPending.value">Salvar</UiButton>
                <UiButton size="sm" variant="secondary" @click="editing = null">Desistir</UiButton>
              </div>
            </form>
          </div>

          <TicketConversation v-if="t.opened_via === 'portal'" :project-id="projectId" :ticket="t" :can-write="canWrite" @changed="refresh" />

          <WorkOrders
            :project-id="projectId"
            :ticket="t"
            :can-write="canWrite"
            :can-assign="canAssign"
            :technicians="assigneeOptions"
            @changed="refresh"
            @failed="(m) => (failure = m)"
          />

          <details class="text-sm">
            <summary class="cursor-pointer text-ink-muted">Histórico ({{ t.events.length }})</summary>
            <ul class="mt-1 text-xs text-ink-muted">
              <li v-for="(e, i) in t.events" :key="i">
                {{ eventText(e) }} por {{ e.actor_name }} em {{ formatDateTime(e.occurred_at) }}<template v-if="e.note"> · {{ e.note }}</template>
              </li>
            </ul>
          </details>
        </li>
      </ul>

      <UiReveal v-if="canWrite" class="mt-4" label="Novo chamado">
        <form class="grid gap-3 rounded-lg border border-border bg-surface p-4 sm:grid-cols-2" novalidate data-testid="ticket-form" @submit.prevent="submitOpen">
          <h3 class="text-[15px] font-semibold text-ink sm:col-span-2">Abrir chamado</h3>
          <UiTextField v-model="form.title" label="Título" maxlength="200" class="sm:col-span-2" />
          <UiTextArea v-model="form.description" label="Descrição do problema" maxlength="2000" class="sm:col-span-2" />
          <UiSelect v-model="form.channel" label="Recebido por" :options="channelOptions" />
          <UiSelect v-model="form.priority" label="Prioridade" :options="priorityOptions" />
          <UiSelect v-model="form.asset" label="Equipamento" :options="assetOptions" class="sm:col-span-2" />
          <UiTextField v-model="form.next" label="Próxima ação" maxlength="300" />
          <UiTextField v-model="form.due" label="Data da próxima ação" type="date" />
          <div class="sm:col-span-2">
            <UiButton type="submit" :loading="open.isPending.value">Abrir chamado</UiButton>
          </div>
        </form>
      </UiReveal>
      <UiAlert v-if="failure" tone="danger" class="mt-3">{{ failure }}</UiAlert>
    </template>
  </section>
</template>
