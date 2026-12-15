<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { formatDateTime } from '@/modules/commercial/format'
import { assetKindLabel } from '@/modules/installations/assetKinds'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { portalErrorMessage, ticketErrorMessage } from './portalErrors'
import PortalPhotos from './PortalPhotos.vue'

// Chamados do cliente (ADR 0032): abrir, acompanhar e conversar com a empresa.
type Schemas = components['schemas']
type Ticket = Schemas['PortalTicket']
const props = defineProps<{ projects: Schemas['PortalProject'][] }>()
const statusLabel: Record<Ticket['status'], string> = {
  received: 'Recebido',
  in_progress: 'Em atendimento',
  waiting_customer: 'Aguardando você',
  resolved: 'Resolvido',
}

const store = useSessionStore()
const queryClient = useQueryClient()
const tickets = useQuery({
  queryKey: ['portal', 'tickets'],
  queryFn: () => call(() => api.GET('/api/v1/portal/tickets')),
  // Enquanto alguma foto está em verificação, a lista é conferida de novo a cada 2 s.
  refetchInterval: (q) => (q.state.data?.items.some((t) => t.photos.some((p) => p.status === 'processing')) ? 2000 : false),
})
const refresh = () => queryClient.invalidateQueries({ queryKey: ['portal', 'tickets'] })

const opening = ref(false)
const form = reactive({ project: '', asset: '', title: '', description: '' })
const openFailure = ref('')
const projectOptions = computed(() => props.projects.map((p) => ({ value: p.id, label: p.name })))
// Escolher o equipamento é opcional (ADR 0035): quem não sabe, não precisa adivinhar.
const assetText = (a: Schemas['TicketAsset']) => `${assetKindLabel[a.kind]} ${a.manufacturer} · ${a.serial}`
const assetOptions = computed(() => (props.projects.find((p) => p.id === form.project)?.assets ?? []).map((a) => ({ value: a.id, label: assetText(a) })))
watch(
  () => form.project,
  () => (form.asset = ''),
)
function startOpen() {
  form.asset = ''
  form.project = props.projects[0]?.id ?? ''
  openFailure.value = ''
  opening.value = true
}
const open = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/portal/tickets', {
        params: { header: store.csrfHeader() },
        body: { project_id: form.project, asset_id: form.asset || null, title: form.title.trim(), description: form.description.trim() },
      }),
    ),
  onSuccess: async () => {
    Object.assign(form, { title: '', description: '' })
    opening.value = false
    await refresh()
  },
  onError: (err) => (openFailure.value = ticketErrorMessage(err)),
})
function submitOpen() {
  if (!form.title.trim() || !form.description.trim()) {
    openFailure.value = 'Preencha o assunto e conte o que está acontecendo.'
    return
  }
  open.mutate()
}

// Um texto por chamado: escrever em um não mistura com o outro.
const replies = reactive<Record<string, string>>({})
const replyFailure = reactive<Record<string, string>>({})
const reply = useMutation({
  mutationFn: (t: Ticket) =>
    call(() =>
      api.POST('/api/v1/portal/tickets/{ticketId}/messages', {
        params: { path: { ticketId: t.id }, header: store.csrfHeader() },
        body: { body: (replies[t.id] ?? '').trim() },
      }),
    ),
  onSuccess: async (_, t) => {
    replies[t.id] = ''
    replyFailure[t.id] = ''
    await refresh()
  },
  onError: (err, t) => {
    replyFailure[t.id] = ticketErrorMessage(err)
    void refresh()
  },
})
// Resposta nova (ADR 0039): o aviso só some quando o cliente marca como lida ou responde, nunca porque a lista
// foi buscada de novo. A marca vai até a última mensagem que a tela mostrou: resposta que chegar depois continua nova.
const unreadCount = computed(() => tickets.data.value?.items.filter((t) => t.unread).length ?? 0)
const markRead = useMutation({
  mutationFn: (t: Ticket) =>
    call(() =>
      api.POST('/api/v1/portal/tickets/{ticketId}/read', {
        params: { path: { ticketId: t.id }, header: store.csrfHeader() },
        body: { read_up_to: t.messages[t.messages.length - 1]?.created_at ?? t.created_at },
      }),
    ),
  onSettled: () => refresh(),
})

function submitReply(t: Ticket) {
  if (!replies[t.id]?.trim()) {
    replyFailure[t.id] = 'Escreva a mensagem.'
    return
  }
  reply.mutate(t)
}
</script>

<template>
  <section class="mt-8" aria-labelledby="portal-tickets">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 id="portal-tickets" class="text-lg font-semibold text-ink">
        Chamados
        <span v-if="unreadCount > 0" class="ml-1 whitespace-nowrap rounded bg-surface-muted px-1.5 py-0.5 text-sm font-medium text-ink" data-testid="portal-unread-count">
          {{ unreadCount === 1 ? '1 com resposta nova' : `${unreadCount} com resposta nova` }}
        </span>
      </h2>
      <UiButton v-if="projects.length > 0 && !opening" size="sm" @click="startOpen">Abrir chamado</UiButton>
    </div>
    <p class="text-sm text-ink-muted">Algo não está funcionando? Conte aqui e acompanhe a resposta.</p>

    <form v-if="opening" class="mt-3 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate data-testid="portal-ticket-form" @submit.prevent="submitOpen">
      <UiSelect v-if="projects.length > 1" v-model="form.project" label="Projeto" :options="projectOptions" />
      <UiSelect
        v-if="assetOptions.length > 0"
        v-model="form.asset"
        label="Equipamento com problema (opcional)"
        :options="[{ value: '', label: 'Não sei ou não se aplica' }, ...assetOptions]"
      />
      <UiTextField v-model="form.title" label="Assunto" maxlength="200" />
      <UiTextArea v-model="form.description" label="O que está acontecendo?" maxlength="2000" />
      <UiAlert v-if="openFailure" tone="danger">{{ openFailure }}</UiAlert>
      <div class="flex flex-wrap gap-2">
        <UiButton type="submit" :loading="open.isPending.value">Enviar chamado</UiButton>
        <UiButton variant="secondary" @click="opening = false">Desistir</UiButton>
      </div>
    </form>

    <p v-if="tickets.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando chamados…</p>
    <UiAlert v-else-if="tickets.isError.value" tone="danger" class="mt-2">{{ portalErrorMessage(tickets.error.value) }}</UiAlert>
    <p v-else-if="tickets.data.value?.items.length === 0" class="mt-2 text-ink-muted">Você ainda não abriu nenhum chamado.</p>
    <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="portal-ticket-list">
      <li v-for="t in tickets.data.value?.items" :key="t.id" class="grid gap-2 px-4 py-3">
        <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <h3 class="min-w-0 break-words font-medium text-ink">{{ t.title }}</h3>
          <p class="text-sm text-ink-muted" data-testid="portal-ticket-status">{{ statusLabel[t.status] }}</p>
        </div>
        <div v-if="t.unread" class="flex flex-wrap items-center gap-2">
          <span class="whitespace-nowrap rounded bg-surface-muted px-1.5 py-0.5 text-xs font-medium text-ink" data-testid="portal-ticket-unread">Resposta nova da empresa</span>
          <UiButton size="sm" variant="secondary" :aria-label="`Marcar como lida a resposta em ${t.title}`" :loading="markRead.isPending.value && markRead.variables.value?.id === t.id" @click="markRead.mutate(t)">
            Marcar como lida
          </UiButton>
        </div>
        <p class="text-sm text-ink-muted">{{ t.project_name }} · aberto em {{ formatDateTime(t.created_at) }}</p>
        <p v-if="t.asset" class="break-words text-sm text-ink-muted" data-testid="portal-ticket-asset">Equipamento: {{ assetText(t.asset) }}</p>
        <p class="whitespace-pre-line break-words text-[15px] text-ink">{{ t.description }}</p>
        <ul v-if="t.messages.length > 0" class="grid gap-2" :aria-label="`Conversa: ${t.title}`">
          <li v-for="(m, i) in t.messages" :key="i" class="rounded-md bg-surface-muted px-3 py-2">
            <p class="text-xs text-ink-muted">{{ m.from_customer ? 'Você' : 'Empresa' }} · {{ formatDateTime(m.created_at) }}</p>
            <p class="whitespace-pre-line break-words text-[15px] text-ink">{{ m.body }}</p>
          </li>
        </ul>
        <PortalPhotos :ticket="t" @changed="refresh" />
        <form v-if="t.status !== 'resolved'" class="grid gap-2" novalidate @submit.prevent="submitReply(t)">
          <UiTextArea :model-value="replies[t.id] ?? ''" label="Escrever mensagem" maxlength="2000" @update:model-value="(v) => (replies[t.id] = v ?? '')" />
          <UiAlert v-if="replyFailure[t.id]" tone="danger">{{ replyFailure[t.id] }}</UiAlert>
          <div>
            <UiButton type="submit" size="sm" variant="secondary" :aria-label="`Enviar mensagem em ${t.title}`" :loading="reply.isPending.value && reply.variables.value?.id === t.id">Enviar mensagem</UiButton>
          </div>
        </form>
        <p v-else class="text-sm text-ink-muted">Chamado resolvido. Se o problema voltar, abra um novo.</p>
      </li>
    </ul>
  </section>
</template>
