<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import { ref } from 'vue'
import type { components } from '@/shared/api/schema'
import { downloadFile } from '@/shared/download'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'

// Fotos do chamado (ADR 0033), iguais para o cliente e para a equipe; muda só quem pede o link e como se diz quem
// enviou (ADR 0043).
type Photo = components['schemas']['TicketPhoto']
const props = defineProps<{ title: string; photos: Photo[]; link: (id: string) => Promise<{ url: string }>; viewer: 'customer' | 'staff' }>()
const origin = (p: Photo) =>
  props.viewer === 'customer' ? (p.from_customer ? 'Sua foto' : 'Foto da empresa') : p.from_customer ? 'Enviada pelo cliente' : 'Enviada pela equipe'

const statusLabel: Record<Photo['status'], string> = { processing: 'Em verificação', available: 'Disponível', rejected: 'Recusada' }
const download = useMutation({
  // O link vale 1 minuto; a página não sai do lugar.
  mutationFn: async (p: Photo) => downloadFile((await props.link(p.id)).url),
})

// Uma foto aberta por vez. O link curto fica só na memória da página e some ao ocultar.
const open = ref<{ id: string; url: string } | null>(null)
const view = useMutation({
  mutationFn: async (p: Photo) => ({ id: p.id, url: (await props.link(p.id)).url }),
  onSuccess: (x) => (open.value = x),
})
const broken = ref(false)
function toggle(p: Photo) {
  const wasOpen = open.value?.id === p.id
  open.value = null
  broken.value = false
  if (!wasOpen) view.mutate(p)
}
function onBroken() {
  open.value = null
  broken.value = true
}
</script>

<template>
  <div v-if="photos.length > 0" class="grid gap-2">
    <ul class="grid gap-2" :aria-label="`Fotos: ${title}`">
      <li v-for="p in photos" :key="p.id" class="grid gap-2 rounded-md bg-surface-muted px-3 py-2">
        <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
          <span class="min-w-0">
            <span class="block break-all text-[15px] text-ink">{{ p.original_name }}</span>
            <span class="block text-xs text-ink-muted"><span data-testid="photo-origin">{{ origin(p) }}</span> · <span :data-testid="`photo-${p.status}`">{{ statusLabel[p.status] }}</span></span>
          </span>
          <span v-if="p.status === 'available'" class="flex flex-wrap gap-2">
            <UiButton
              size="sm"
              variant="secondary"
              :aria-label="`${open?.id === p.id ? 'Ocultar' : 'Ver'} foto ${p.original_name}`"
              :loading="view.isPending.value && view.variables.value?.id === p.id"
              @click="toggle(p)"
            >
              {{ open?.id === p.id ? 'Ocultar' : 'Ver' }}
            </UiButton>
            <UiButton
              size="sm"
              variant="secondary"
              :aria-label="`Baixar foto ${p.original_name}`"
              :loading="download.isPending.value && download.variables.value?.id === p.id"
              @click="download.mutate(p)"
            >
              Baixar
            </UiButton>
          </span>
        </div>
        <img
          v-if="open?.id === p.id"
          :src="open.url"
          :alt="`${origin(p)} no chamado: ${p.original_name}`"
          class="max-h-[70vh] max-w-full justify-self-start rounded-md object-contain"
          @error="onBroken"
        />
      </li>
    </ul>
    <UiAlert v-if="view.isError.value || broken" tone="danger">Não foi possível mostrar a foto. Tente de novo ou baixe o arquivo.</UiAlert>
    <UiAlert v-if="download.isError.value" tone="danger">Não foi possível baixar a foto agora. Tente de novo.</UiAlert>
  </div>
</template>
