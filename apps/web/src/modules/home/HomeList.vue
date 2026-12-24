<script setup lang="ts">
import { computed, useId } from 'vue'
import UiAlert from '@/shared/ui/UiAlert.vue'

export interface HomeRow {
  key: string
  projectId: string
  title: string
  detail: string
  badge?: string
  hash?: string
}

// Lista curta do Início: mostra os primeiros itens e leva à tela completa quando há mais.
const LIMIT = 5
const props = defineProps<{ title: string; empty: string; rows: HomeRow[]; pending: boolean; failed: boolean; moreTo: string }>()
defineEmits<{ retry: [] }>()
const titleId = useId()
const shown = computed(() => props.rows.slice(0, LIMIT))
</script>

<template>
  <section class="min-w-0 rounded-lg border border-border bg-surface p-5" :aria-labelledby="titleId">
    <h2 :id="titleId" class="text-base font-semibold text-ink">{{ title }}</h2>
    <p v-if="pending" class="mt-3 text-[15px] text-ink-muted" role="status">Carregando…</p>
    <UiAlert v-else-if="failed" tone="danger" class="mt-3">
      Não foi possível carregar esta lista.
      <button type="button" class="ml-1 font-medium underline" @click="$emit('retry')">Tentar de novo</button>
    </UiAlert>
    <p v-else-if="rows.length === 0" class="mt-3 text-[15px] text-ink-muted">{{ empty }}</p>
    <ul v-else class="mt-3 flex flex-col divide-y divide-border">
      <li v-for="r in shown" :key="r.key" class="py-2">
        <RouterLink :to="{ name: 'project', params: { id: r.projectId }, hash: r.hash }" class="block rounded-sm hover:bg-surface-muted">
          <span v-if="r.badge" class="block text-sm font-medium text-ink">{{ r.badge }}</span>
          <span class="block break-words text-[15px] text-ink">{{ r.title }}</span>
          <span class="block break-words text-sm text-ink-muted">{{ r.detail }}</span>
        </RouterLink>
      </li>
    </ul>
    <RouterLink v-if="!pending && !failed && rows.length > LIMIT" :to="{ name: moreTo }" :aria-describedby="titleId" class="mt-3 inline-flex min-h-11 items-center text-[15px] font-medium text-ink underline">
      Ver todos ({{ rows.length }})
    </RouterLink>
  </section>
</template>
