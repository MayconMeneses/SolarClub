<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from './errors'
import { formatDate } from './format'

// Pendências e protocolos do projeto (ADR 0017): sempre com responsável, fonte, estado e próxima ação com data.
type Pending = components['schemas']['ProjectPending']
type Source = components['schemas']['PendingSource']
type Status = components['schemas']['PendingStatus']
type NewStatus = 'open' | 'waiting_external'
const props = defineProps<{ projectId: string }>()
const { can } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const path = computed(() => ({ projectId: props.projectId }))
const canWrite = computed(() => can('project.pending.write', 'project'))
const canRecord = computed(() => can('project.fact.record', 'project'))

const sources: { value: Source; label: string }[] = [
  { value: 'utility', label: 'Distribuidora' },
  { value: 'customer', label: 'Cliente' },
  { value: 'internal', label: 'Equipe interna' },
  { value: 'supplier', label: 'Fornecedor' },
  { value: 'other', label: 'Outra' },
]
const statuses: { value: Status; label: string }[] = [
  { value: 'open', label: 'Aberta' },
  { value: 'waiting_external', label: 'Aguardando terceiro' },
  { value: 'resolved', label: 'Resolvida' },
  { value: 'cancelled', label: 'Cancelada' },
]
const newStatuses: { value: NewStatus; label: string }[] = [
  { value: 'open', label: 'Aberta' },
  { value: 'waiting_external', label: 'Aguardando terceiro' },
]
const sourceLabel = (s: Source) => sources.find((x) => x.value === s)?.label ?? s
const statusLabel = (s: Status) => statuses.find((x) => x.value === s)?.label ?? s
const closed = (p: Pending) => p.status === 'resolved' || p.status === 'cancelled'

const pendings = useQuery({
  queryKey: ['project-pendings', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/pendings', { params: { path: path.value } })),
})
const facts = useQuery({
  queryKey: ['project-facts', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/facts', { params: { path: path.value } })),
})
const approval = computed(() => facts.data.value?.items.find((f) => f.kind === 'utility_approved'))
async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['project-pendings'] })
  await queryClient.invalidateQueries({ queryKey: ['overdue-pendings'] })
}

// Criar
const form = reactive<{ title: string; source: Source; status: NewStatus; next: string; due: string; protocol: string }>({
  title: '',
  source: 'utility',
  status: 'open',
  next: '',
  due: '',
  protocol: '',
})
const errors = reactive({ title: '', next: '', due: '', protocol: '' })
const create = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/pendings', {
        params: { path: path.value, header: store.csrfHeader() },
        body: {
          title: form.title.trim(),
          source: form.source,
          status: form.status,
          next_action: form.next.trim(),
          next_action_due: form.due,
          ...(form.protocol.trim() ? { protocol_number: form.protocol.trim() } : {}),
        },
      }),
    ),
  onSuccess: async () => {
    Object.assign(form, { title: '', next: '', due: '', protocol: '' })
    await refresh()
  },
})
function submit() {
  errors.title = form.title.trim() ? '' : 'Descreva a pendência.'
  errors.next = form.next.trim() ? '' : 'Diga qual é a próxima ação.'
  errors.due = form.due ? '' : 'Informe a data da próxima ação.'
  errors.protocol = form.status === 'waiting_external' && form.source === 'utility' && !form.protocol.trim() ? 'Informe o número do protocolo.' : ''
  if (!errors.title && !errors.next && !errors.due && !errors.protocol) create.mutate()
}

// Atualizar (estado completo, com versão)
const editing = ref<string | null>(null)
const edit = reactive<{ status: Status; next: string; due: string; protocol: string; note: string }>({ status: 'open', next: '', due: '', protocol: '', note: '' })
const editError = ref('')
function startEdit(p: Pending) {
  editing.value = p.id
  editError.value = ''
  Object.assign(edit, { status: p.status, next: p.next_action ?? '', due: p.next_action_due ?? '', protocol: p.protocol_number ?? '', note: p.resolution_note ?? '' })
}
const update = useMutation({
  mutationFn: (p: Pending) =>
    call(() =>
      api.PATCH('/api/v1/projects/{projectId}/pendings/{pendingId}', {
        params: { path: { ...path.value, pendingId: p.id }, header: store.csrfHeader() },
        body: {
          version: p.version,
          title: p.title,
          source: p.source,
          status: edit.status,
          responsible_membership_id: p.responsible_membership_id,
          next_action: edit.next.trim() || null,
          next_action_due: edit.due || null,
          protocol_number: edit.protocol.trim() || null,
          resolution_note: edit.note.trim() || null,
        },
      }),
    ),
  onSuccess: async (_, p) => {
    // Fecha só depois da releitura: antes disso a lista ainda mostra o registro antigo, com os botões ativos.
    await refresh()
    if (editing.value === p.id) editing.value = null
  },
})
function save(p: Pending) {
  const open = edit.status === 'open' || edit.status === 'waiting_external'
  editError.value =
    open && (!edit.next.trim() || !edit.due)
      ? 'Pendência aberta precisa de próxima ação e data.'
      : edit.status === 'waiting_external' && p.source === 'utility' && !edit.protocol.trim()
        ? 'Aguardando a distribuidora: informe o número do protocolo.'
        : ''
  if (!editError.value) update.mutate(p)
}

// Fato externo: aprovação da distribuidora, com fonte e protocolo.
const fact = reactive({ date: '', source: '', protocol: '' })
const factError = ref('')
const record = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/facts', {
        params: { path: path.value, header: store.csrfHeader() },
        body: { kind: 'utility_approved', occurred_on: fact.date, evidence_source: fact.source.trim(), protocol_number: fact.protocol.trim() },
      }),
    ),
  onSuccess: async () => {
    await queryClient.invalidateQueries({ queryKey: ['project-facts'] })
  },
})
function submitFact() {
  factError.value = !fact.date || !fact.source.trim() || !fact.protocol.trim() ? 'Informe a data, a fonte e o número do protocolo.' : ''
  if (!factError.value) record.mutate()
}
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Pendências e protocolos</h2>
    <p class="text-sm text-ink-muted">O sistema não envia nada aos portais: aqui fica o acompanhamento.</p>
    <p v-if="pendings.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando pendências…</p>
    <UiAlert v-else-if="pendings.isError.value" tone="danger" class="mt-2">{{ commercialError(pendings.error.value, 'Não foi possível carregar as pendências.') }}</UiAlert>
    <p v-else-if="pendings.data.value?.items.length === 0" class="mt-2 text-ink-muted">Nenhuma pendência.</p>
    <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="pendings-list">
      <li v-for="p in pendings.data.value?.items" :key="p.id" class="px-4 py-3">
        <div class="flex flex-col gap-2 sm:flex-row sm:items-start sm:gap-4">
          <span class="min-w-0 flex-1">
            <span class="block break-words text-ink" :class="closed(p) ? 'text-ink-muted' : ''">
              {{ p.title }}
              <span v-if="p.overdue" class="ml-1 rounded bg-danger/10 px-1.5 py-0.5 text-xs font-medium text-danger" data-testid="pending-overdue">Atrasada</span>
            </span>
            <span class="block text-sm text-ink-muted">
              {{ statusLabel(p.status) }} · {{ sourceLabel(p.source) }} · {{ p.responsible_name }}
              <template v-if="p.protocol_number"> · protocolo {{ p.protocol_number }}</template>
            </span>
            <span v-if="!closed(p) && p.next_action" class="block break-words text-sm text-ink">
              Próxima ação: {{ p.next_action }}<template v-if="p.next_action_due"> até {{ formatDate(p.next_action_due) }}</template>
            </span>
            <span v-if="p.resolution_note" class="block break-words text-sm text-ink-muted">{{ p.resolution_note }}</span>
          </span>
          <UiButton v-if="canWrite && !closed(p) && editing !== p.id" size="sm" variant="secondary" class="w-fit" :aria-label="`Atualizar pendência: ${p.title}`" @click="startEdit(p)">
            Atualizar
          </UiButton>
        </div>
        <form v-if="editing === p.id" class="mt-3 grid gap-3" novalidate @submit.prevent="save(p)">
          <div class="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
            <UiSelect v-model="edit.status" label="Estado" :options="statuses" />
            <UiTextField v-model="edit.protocol" label="Número do protocolo" maxlength="100" autocomplete="off" />
            <UiTextField v-model="edit.next" label="Próxima ação" maxlength="300" autocomplete="off" />
            <UiTextField v-model="edit.due" label="Data da próxima ação" type="date" />
          </div>
          <UiTextField v-model="edit.note" label="Observação de fechamento (opcional)" maxlength="1000" autocomplete="off" />
          <UiAlert v-if="editError" tone="danger">{{ editError }}</UiAlert>
          <UiAlert v-else-if="update.isError.value" tone="danger">{{ commercialError(update.error.value) }}</UiAlert>
          <div class="flex flex-wrap gap-2">
            <UiButton type="submit" size="sm" :loading="update.isPending.value">Salvar</UiButton>
            <UiButton type="button" size="sm" variant="secondary" @click="editing = null">Cancelar</UiButton>
          </div>
        </form>
      </li>
    </ul>

    <UiReveal v-if="canWrite" class="mt-4" label="Adicionar pendência">
      <form class="grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate data-testid="pending-form" @submit.prevent="submit">
        <UiTextField v-model="form.title" label="Nova pendência" maxlength="200" autocomplete="off" :error="errors.title" />
        <div class="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <UiSelect v-model="form.source" label="Fonte" :options="sources" />
          <UiSelect v-model="form.status" label="Estado" :options="newStatuses" />
          <UiTextField v-model="form.next" label="Próxima ação" maxlength="300" autocomplete="off" :error="errors.next" />
          <UiTextField v-model="form.due" label="Data da próxima ação" type="date" :error="errors.due" />
        </div>
        <UiTextField v-model="form.protocol" label="Número do protocolo (se houver)" maxlength="100" autocomplete="off" :error="errors.protocol" />
        <UiAlert v-if="create.isError.value" tone="danger">{{ commercialError(create.error.value) }}</UiAlert>
        <UiButton type="submit" variant="secondary" class="w-fit" :loading="create.isPending.value">Criar pendência</UiButton>
      </form>
    </UiReveal>

    <h3 class="mt-6 text-base font-semibold text-ink">Aprovação da distribuidora</h3>
    <p class="text-sm text-ink-muted">Aprovado, conectado, comissionado e entregue são fatos diferentes; cada um com a sua evidência.</p>
    <p v-if="approval" class="mt-2 text-[15px] text-ink" data-testid="fact-approved">
      Aprovado em {{ formatDate(approval.occurred_on) }} · {{ approval.evidence_source }} · protocolo {{ approval.protocol_number }}
      <span class="block text-sm text-ink-muted">Registrado por {{ approval.recorded_by_name }}</span>
    </p>
    <p v-else-if="!canRecord" class="mt-2 text-ink-muted">Ainda não registrada.</p>
    <UiReveal v-else class="mt-2" label="Informar aprovação">
      <form class="grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate data-testid="fact-form" @submit.prevent="submitFact">
        <div class="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <UiTextField v-model="fact.date" label="Data da aprovação" type="date" />
          <UiTextField v-model="fact.protocol" label="Número do protocolo" maxlength="100" autocomplete="off" />
        </div>
        <UiTextField v-model="fact.source" label="Fonte da evidência (ex.: portal, e-mail da distribuidora)" maxlength="200" autocomplete="off" />
        <UiAlert v-if="factError" tone="danger">{{ factError }}</UiAlert>
        <UiAlert v-else-if="record.isError.value" tone="danger">{{ commercialError(record.error.value) }}</UiAlert>
        <UiButton type="submit" variant="secondary" class="w-fit" :loading="record.isPending.value">Registrar aprovação</UiButton>
      </form>
    </UiReveal>
  </div>
</template>
