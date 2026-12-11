<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import { computed, ref, useId } from 'vue'
import TicketPhotoList from '@/modules/tickets/TicketPhotoList.vue'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { withoutMetadata } from '@/shared/imageMetadata'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import { putFile, sha256Hex } from '@/shared/upload'
import { photoErrorMessage } from './portalErrors'

// O cliente manda a foto do problema (ADR 0033): até 5 por chamado, conferidas antes de ficarem disponíveis.
type Ticket = components['schemas']['PortalTicket']
const props = defineProps<{ ticket: Ticket }>()
const emit = defineEmits<{ changed: [] }>()
const store = useSessionStore()
const maxPhotos = 5
const maxBytes = 10 * 1024 * 1024
const inputId = useId()
const input = ref<HTMLInputElement | null>(null)
const failure = ref('')
const used = computed(() => props.ticket.photos.filter((p) => p.status !== 'rejected').length)
const path = computed(() => ({ ticketId: props.ticket.id }))

const upload = useMutation({
  mutationFn: async (original: File) => {
    const f = await withoutMetadata(original)
    const contentType = f.type as 'image/jpeg' | 'image/png'
    const sha256 = await sha256Hex(f)
    const intent = await call(() =>
      api.POST('/api/v1/portal/tickets/{ticketId}/photos', {
        params: { path: path.value, header: store.csrfHeader() },
        body: { original_name: f.name, content_type: contentType, size: f.size },
      }),
    )
    await putFile(intent.upload_url, f, contentType)
    await call(() =>
      api.POST('/api/v1/portal/tickets/{ticketId}/photos/{photoId}/complete', {
        params: { path: { ...path.value, photoId: intent.id }, header: store.csrfHeader() },
        body: { sha256 },
      }),
    )
  },
  onError: (err) => (failure.value = photoErrorMessage(err)),
  onSettled: () => {
    if (input.value) input.value.value = ''
    emit('changed')
  },
})
function submit() {
  const f = input.value?.files?.[0]
  failure.value = ''
  if (!f) failure.value = 'Escolha uma foto.'
  else if (f.type !== 'image/jpeg' && f.type !== 'image/png') failure.value = 'Envie a foto em JPG ou PNG.'
  else if (f.size === 0 || f.size > maxBytes) failure.value = 'A foto precisa ter até 10 MB.'
  else upload.mutate(f)
}
const link = (photoId: string) =>
  call(() =>
    api.POST('/api/v1/portal/tickets/{ticketId}/photos/{photoId}/download-url', {
      params: { path: { ...path.value, photoId }, header: store.csrfHeader() },
    }),
  )
</script>

<template>
  <div class="grid gap-2">
    <TicketPhotoList :title="ticket.title" :photos="ticket.photos" :link="link" />
    <form v-if="ticket.status !== 'resolved' && used < maxPhotos" class="grid gap-2" novalidate @submit.prevent="submit">
      <label :for="inputId" class="text-sm font-medium text-ink">Foto do problema (JPG ou PNG, até 10 MB)</label>
      <div class="flex flex-wrap items-center gap-2">
        <input :id="inputId" ref="input" type="file" accept="image/jpeg,image/png" class="min-h-11 min-w-0 max-w-full text-[15px] text-ink" :disabled="upload.isPending.value" />
        <UiButton type="submit" size="sm" variant="secondary" :aria-label="`Enviar foto em ${ticket.title}`" :loading="upload.isPending.value">Enviar foto</UiButton>
      </div>
      <p class="text-xs text-ink-muted">A localização gravada na foto é removida antes do envio.</p>
    </form>
    <UiAlert v-if="failure" tone="danger">{{ failure }}</UiAlert>
  </div>
</template>
