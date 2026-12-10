<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { api, call, type AgendaEntry } from '@/shared/api/client'
import UiAlert from '@/shared/ui/UiAlert.vue'
import { formatDate } from '@/modules/commercial/format'
import { installationError, periodLabel, statusLabel } from './labels'

// Agenda de campo (ADR 0023): próximos 30 dias, no alcance de quem vê (empresa, próprias vendas ou vinculados).
const agenda = useQuery({
  queryKey: ['agenda'],
  refetchOnMount: 'always', // o Início usa o mesmo cache; aqui a lista nunca pode abrir velha
  queryFn: () => call(() => api.GET('/api/v1/agenda')),
})
const days = computed(() => {
  const out = new Map<string, AgendaEntry[]>()
  for (const e of agenda.data.value?.items ?? []) out.set(e.visit_date, [...(out.get(e.visit_date) ?? []), e])
  return [...out.entries()]
})
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">Agenda de campo</h1>
    <p v-if="agenda.data.value" class="text-[15px] text-ink-muted">De {{ formatDate(agenda.data.value.from) }} a {{ formatDate(agenda.data.value.to) }}</p>
    <p v-if="agenda.isPending.value" class="mt-6 text-ink-muted" role="status">Carregando agenda…</p>
    <UiAlert v-else-if="agenda.isError.value" tone="danger" class="mt-6">{{ installationError(agenda.error.value, 'Não foi possível carregar a agenda.') }}</UiAlert>
    <p v-else-if="days.length === 0" class="mt-6 text-ink-muted">Nenhum dia de campo agendado neste período.</p>
    <ol v-else class="mt-6 grid gap-4" data-testid="agenda">
      <li v-for="[day, entries] in days" :key="day">
        <h2 class="text-lg font-semibold text-ink">{{ formatDate(day) }}</h2>
        <ul class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface">
          <li v-for="e in entries" :key="e.visit_id">
            <RouterLink :to="{ name: 'project', params: { id: e.project_id } }" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-4 py-3 hover:bg-surface-muted">
              <span class="min-w-0 font-medium text-ink">{{ periodLabel[e.period] }} · {{ e.project_code }} · {{ e.project_name }}</span>
              <span class="text-sm text-ink-muted">{{ statusLabel[e.installation_status] }}<template v-if="e.notes"> · {{ e.notes }}</template></span>
            </RouterLink>
          </li>
        </ul>
      </li>
    </ol>
  </section>
</template>
