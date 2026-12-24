<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { formatDateTime } from '@/modules/commercial/format'
import { api, ApiError, call, type Ticket } from '@/shared/api/client'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import { isClosed, ticketError } from './labels'
import TicketPhotoList from './TicketPhotoList.vue'
import TicketPhotoUpload from './TicketPhotoUpload.vue'
import { photoErrorMessage } from '@/modules/portal/portalErrors'

// Conversa com o cliente em chamado aberto pelo portal (ADR 0032). O cliente lê tudo o que for escrito aqui; nota
// interna e resolução continuam só da equipe, e a tela diz isso.
const props = defineProps<{ projectId: string; ticket: Ticket; canWrite: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const store = useSessionStore()
const text = ref('')
const failure = ref('')
const send = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/tickets/{ticketId}/messages', {
        params: { path: { projectId: props.projectId, ticketId: props.ticket.id }, header: store.csrfHeader() },
        body: { body: text.value.trim() },
      }),
    ),
  onSuccess: () => {
    text.value = ''
    failure.value = ''
    emit('changed')
  },
  onError: (err) => (failure.value = ticketError(err, 'Não foi possível enviar a mensagem.')),
})
const photoLink = (photoId: string) =>
  call(() =>
    api.POST('/api/v1/projects/{projectId}/tickets/{ticketId}/photos/{photoId}/download-url', {
      params: { path: { projectId: props.projectId, ticketId: props.ticket.id, photoId }, header: store.csrfHeader() },
    }),
  )
// A equipe também manda foto (ADR 0043), por exemplo do serviço feito: até 5, sem tirar vaga do cliente.
const staffPhotos = computed(() => props.ticket.photos.filter((p) => !p.from_customer && p.status !== 'rejected').length)
const photoBase = computed(() => ({ projectId: props.projectId, ticketId: props.ticket.id }))
const photoIntent = (body: { original_name: string; content_type: 'image/jpeg' | 'image/png'; size: number }) =>
  call(() => api.POST('/api/v1/projects/{projectId}/tickets/{ticketId}/photos', { params: { path: photoBase.value, header: store.csrfHeader() }, body }))
const photoComplete = (photoId: string, sha256: string) =>
  call(() =>
    api.POST('/api/v1/projects/{projectId}/tickets/{ticketId}/photos/{photoId}/complete', {
      params: { path: { ...photoBase.value, photoId }, header: store.csrfHeader() },
      body: { sha256 },
    }),
  )
const staffPhotoError = (err: unknown) =>
  err instanceof ApiError && err.code === 'ticket_not_active' ? 'Chamado resolvido não recebe foto.' : photoErrorMessage(err)
function submit() {
  if (!text.value.trim()) {
    failure.value = 'Escreva a mensagem.'
    return
  }
  send.mutate()
}
</script>

<template>
  <section class="grid gap-2 rounded-md border border-border p-3" :aria-label="`Conversa com o cliente: ${ticket.title}`" data-testid="ticket-conversation">
    <h3 class="text-sm font-semibold text-ink">Conversa com o cliente</h3>
    <p v-if="ticket.messages.length === 0" class="text-sm text-ink-muted">Nenhuma mensagem ainda. O cliente aguarda a primeira resposta.</p>
    <ul v-else class="grid gap-2">
      <li v-for="m in ticket.messages" :key="m.id" class="rounded-md bg-surface-muted px-3 py-2">
        <p class="text-xs text-ink-muted">{{ m.from_customer ? 'Cliente' : 'Equipe' }} · {{ m.author_name }} · {{ formatDateTime(m.created_at) }}</p>
        <p class="whitespace-pre-line break-words text-[15px] text-ink">{{ m.body }}</p>
      </li>
    </ul>
    <TicketPhotoList :title="ticket.title" :photos="ticket.photos" :link="photoLink" viewer="staff" />
    <UiReveal v-if="canWrite && !isClosed(ticket.status)" label="Responder ao cliente" :context="ticket.title">
      <div class="grid gap-4">
        <form class="grid gap-2" novalidate @submit.prevent="submit">
          <UiTextArea v-model="text" label="Resposta ao cliente" maxlength="2000" />
          <p class="text-xs text-ink-muted">O cliente lê esta resposta no portal. Observações e resolução continuam só da equipe: conte o desfecho aqui antes de resolver.</p>
          <div><UiButton type="submit" size="sm" :loading="send.isPending.value">Enviar ao cliente</UiButton></div>
        </form>
        <TicketPhotoUpload
          v-if="staffPhotos < 5"
          :title="ticket.title"
          label="Foto para o cliente"
          :intent="photoIntent"
          :complete="photoComplete"
          :error-text="staffPhotoError"
          @changed="emit('changed')"
        />
      </div>
    </UiReveal>
    <UiAlert v-if="failure" tone="danger">{{ failure }}</UiAlert>
  </section>
</template>
