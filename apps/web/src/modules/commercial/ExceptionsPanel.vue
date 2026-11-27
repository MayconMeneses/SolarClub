<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import UiAlert from '@/shared/ui/UiAlert.vue'
import { formatDate } from './format'

type Kind = components['schemas']['CommercialException']['kind']
// Painel de pendências (ADR 0012 H18): o que precisa de atenção, das mais antigas para as mais novas.
const kindLabel: Record<Kind, string> = {
  next_action_overdue: 'Próxima ação atrasada',
  next_action_missing: 'Sem próxima ação',
  task_overdue: 'Tarefa atrasada',
  proposal_expiring: 'Proposta vencendo',
  proposal_expired: 'Proposta vencida',
}
const list = useQuery({ queryKey: ['commercial-exceptions'], queryFn: () => call(() => api.GET('/api/v1/commercial/exceptions')) })
const items = computed(() => list.data.value?.items ?? [])
</script>

<template>
  <section class="rounded-lg border border-border bg-surface p-5" aria-labelledby="exceptions-title">
    <h2 id="exceptions-title" class="text-base font-semibold text-ink">Pendências comerciais</h2>
    <p v-if="list.isPending.value" class="mt-3 text-[15px] text-ink-muted" role="status">Carregando pendências…</p>
    <UiAlert v-else-if="list.isError.value" tone="danger" class="mt-3">
      Não foi possível carregar as pendências.
      <button type="button" class="ml-1 font-medium underline" @click="list.refetch()">Tentar de novo</button>
    </UiAlert>
    <p v-else-if="items.length === 0" class="mt-3 text-[15px] text-ink-muted">Nada pendente. Tudo em dia.</p>
    <ul v-else class="mt-3 flex flex-col divide-y divide-border" data-testid="exceptions-list">
      <li v-for="(x, i) in items" :key="`${x.kind}-${x.opportunity_id}-${x.ref_id ?? i}`" class="py-2">
        <RouterLink :to="{ name: 'opportunity', params: { id: x.opportunity_id } }" class="block rounded-sm hover:bg-surface-muted">
          <span class="block text-sm font-medium text-ink">
            {{ kindLabel[x.kind] }}<template v-if="x.due"> · {{ formatDate(x.due) }}</template>
          </span>
          <span class="block truncate text-[15px] text-ink">{{ x.opportunity_title }}<template v-if="x.ref_label"> — {{ x.ref_label }}</template></span>
          <span class="block truncate text-sm text-ink-muted">{{ x.customer_name }} · {{ x.owner_name }}</span>
        </RouterLink>
      </li>
    </ul>
  </section>
</template>
