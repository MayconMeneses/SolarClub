<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import type { components } from '@/shared/api/schema'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'

// Fotos do chamado (ADR 0033), iguais para o cliente e para a equipe; muda só quem pede o link.
type Photo = components['schemas']['TicketPhoto']
const props = defineProps<{ title: string; photos: Photo[]; link: (id: string) => Promise<{ url: string }> }>()
const statusLabel: Record<Photo['status'], string> = { processing: 'Em verificação', available: 'Disponível', rejected: 'Recusada' }
const download = useMutation({
  mutationFn: (p: Photo) => props.link(p.id),
  // O link vale 1 minuto e baixa como anexo; a página não sai do lugar.
  onSuccess: (x) => window.location.assign(x.url),
})
</script>

<template>
  <div v-if="photos.length > 0" class="grid gap-2">
    <ul class="grid gap-2" :aria-label="`Fotos: ${title}`">
      <li v-for="p in photos" :key="p.id" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 rounded-md bg-surface-muted px-3 py-2">
        <span class="min-w-0">
          <span class="block break-all text-[15px] text-ink">{{ p.original_name }}</span>
          <span class="block text-xs text-ink-muted" :data-testid="`photo-${p.status}`">{{ statusLabel[p.status] }}</span>
        </span>
        <UiButton
          v-if="p.status === 'available'"
          size="sm"
          variant="secondary"
          :aria-label="`Baixar foto ${p.original_name}`"
          :loading="download.isPending.value && download.variables.value?.id === p.id"
          @click="download.mutate(p)"
        >
          Baixar
        </UiButton>
      </li>
    </ul>
    <UiAlert v-if="download.isError.value" tone="danger">Não foi possível baixar a foto agora. Tente de novo.</UiAlert>
  </div>
</template>
