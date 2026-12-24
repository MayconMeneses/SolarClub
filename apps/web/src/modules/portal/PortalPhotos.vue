<script setup lang="ts">
import { computed } from 'vue'
import TicketPhotoList from '@/modules/tickets/TicketPhotoList.vue'
import TicketPhotoUpload from '@/modules/tickets/TicketPhotoUpload.vue'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { useSessionStore } from '@/shared/session/store'
import UiReveal from '@/shared/ui/UiReveal.vue'
import { photoErrorMessage } from './portalErrors'

// O cliente manda a foto do problema (ADR 0033): até 5 por chamado, conferidas antes de ficarem disponíveis. As fotos
// da equipe (ADR 0043) aparecem na mesma lista e não ocupam as vagas do cliente. O conteúdo do slot (a mensagem) divide com a foto o mesmo botão Responder.
type Ticket = components['schemas']['PortalTicket']
const props = defineProps<{ ticket: Ticket }>()
const emit = defineEmits<{ changed: [] }>()
const store = useSessionStore()
const maxPhotos = 5
const used = computed(() => props.ticket.photos.filter((p) => p.from_customer && p.status !== 'rejected').length)
const path = computed(() => ({ ticketId: props.ticket.id }))
const intent = (body: { original_name: string; content_type: 'image/jpeg' | 'image/png'; size: number }) =>
  call(() => api.POST('/api/v1/portal/tickets/{ticketId}/photos', { params: { path: path.value, header: store.csrfHeader() }, body }))
const complete = (photoId: string, sha256: string) =>
  call(() =>
    api.POST('/api/v1/portal/tickets/{ticketId}/photos/{photoId}/complete', {
      params: { path: { ...path.value, photoId }, header: store.csrfHeader() },
      body: { sha256 },
    }),
  )
const link = (photoId: string) =>
  call(() =>
    api.POST('/api/v1/portal/tickets/{ticketId}/photos/{photoId}/download-url', {
      params: { path: { ...path.value, photoId }, header: store.csrfHeader() },
    }),
  )
</script>

<template>
  <div class="grid gap-2">
    <TicketPhotoList :title="ticket.title" :photos="ticket.photos" :link="link" viewer="customer" />
    <UiReveal v-if="ticket.status !== 'resolved'" label="Responder" :context="ticket.title">
      <div class="grid gap-4">
        <slot />
        <TicketPhotoUpload
          v-if="used < maxPhotos"
          :title="ticket.title"
          label="Foto do problema"
          :intent="intent"
          :complete="complete"
          :error-text="photoErrorMessage"
          @changed="emit('changed')"
        />
      </div>
    </UiReveal>
  </div>
</template>
