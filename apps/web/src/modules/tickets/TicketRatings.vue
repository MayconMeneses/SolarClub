<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { api, call } from '@/shared/api/client'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import { formatDateTime } from '@/modules/commercial/format'
import { ticketError } from './labels'
import { formatAverage } from './ratings'

// Avaliações do atendimento no período (ADR 0041), com o mesmo alcance da lista de chamados.
const periodOptions = [
  { value: '30', label: 'Últimos 30 dias' },
  { value: '90', label: 'Últimos 90 dias' },
  { value: '365', label: 'Últimos 12 meses' },
] as const
const period = ref<'30' | '90' | '365'>('30')
const summary = useQuery({
  queryKey: computed(() => ['ticket-ratings', period.value]),
  refetchOnMount: 'always',
  queryFn: () =>
    call(() => api.GET('/api/v1/tickets/ratings', { params: { query: { days: Number(period.value) as 30 | 90 | 365 } } })),
})
const data = computed(() => summary.data.value)
</script>

<template>
  <section aria-labelledby="ratings-title" class="mt-10" data-testid="ticket-ratings">
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h2 id="ratings-title" class="text-lg font-semibold text-ink">Avaliação do atendimento</h2>
        <p class="text-sm text-ink-muted">Notas de 1 a 5 que os clientes deram pelo portal nos chamados resolvidos.</p>
      </div>
      <UiSelect v-model="period" label="Período" :options="periodOptions" class="w-48" />
    </div>
    <p v-if="summary.isPending.value" class="mt-4 text-ink-muted" role="status">Carregando avaliações…</p>
    <UiAlert v-else-if="summary.isError.value" tone="danger" class="mt-4">{{ ticketError(summary.error.value, 'Não foi possível carregar as avaliações.') }}</UiAlert>
    <p v-else-if="!data || data.count === 0" class="mt-4 text-ink-muted" data-testid="ticket-ratings-empty">Nenhuma avaliação no período.</p>
    <div v-else class="mt-4 grid gap-6">
      <p class="text-[15px] text-ink" data-testid="ticket-ratings-average">
        Média <strong class="text-2xl font-semibold">{{ formatAverage(data.average) }}</strong> de 5 ·
        {{ data.count }} {{ data.count === 1 ? 'avaliação' : 'avaliações' }}
      </p>
      <div class="grid gap-6 md:grid-cols-2">
        <div>
          <h3 class="mb-2 text-sm font-medium text-ink">Quantas de cada nota</h3>
          <ul class="grid gap-1.5" data-testid="ticket-ratings-scores">
            <li v-for="s in data.scores" :key="s.score" class="grid grid-cols-[4.5rem_1fr_2.5rem] items-center gap-2 text-sm text-ink">
              <span>Nota {{ s.score }}</span>
              <span class="h-2.5 rounded-full bg-surface-muted" aria-hidden="true">
                <span class="block h-full rounded-full bg-primary" :style="{ width: `${(s.count / data.count) * 100}%` }"></span>
              </span>
              <span class="text-right tabular-nums">{{ s.count }}</span>
            </li>
          </ul>
        </div>
        <div>
          <h3 class="mb-2 text-sm font-medium text-ink">Por responsável do chamado</h3>
          <ul class="grid gap-1 text-sm text-ink" data-testid="ticket-ratings-assignees">
            <li v-for="a in data.by_assignee" :key="a.assignee_name ?? ''" class="flex justify-between gap-3">
              <span class="min-w-0 break-words">{{ a.assignee_name ?? 'Sem responsável' }}</span>
              <span class="whitespace-nowrap tabular-nums">{{ formatAverage(a.average) }} · {{ a.count }} {{ a.count === 1 ? 'avaliação' : 'avaliações' }}</span>
            </li>
          </ul>
        </div>
      </div>
      <div>
        <h3 class="mb-2 text-sm font-medium text-ink">Mais recentes</h3>
        <ul class="divide-y divide-border rounded-lg border border-border bg-surface" data-testid="ticket-ratings-items">
          <li v-for="i in data.items" :key="i.ticket_id">
            <RouterLink :to="{ name: 'project', params: { id: i.project_id }, hash: `#chamado-${i.ticket_id}` }" class="grid gap-1 px-4 py-3 hover:bg-surface-muted">
              <span class="flex flex-wrap items-baseline justify-between gap-x-4">
                <span class="min-w-0 break-words font-medium text-ink">{{ i.title }}</span>
                <span class="text-sm text-ink">Nota {{ i.score }} de 5</span>
              </span>
              <span v-if="i.comment" class="break-words text-sm text-ink">“{{ i.comment }}”</span>
              <span class="text-sm text-ink-muted">
                {{ i.project_code }} · {{ i.project_name }} · responsável: {{ i.assignee_name ?? 'ninguém' }} · avaliado em {{ formatDateTime(i.created_at) }}
              </span>
            </RouterLink>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>
