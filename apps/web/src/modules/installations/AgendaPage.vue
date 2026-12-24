<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { api, call } from '@/shared/api/client'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import { formatDate } from '@/modules/commercial/format'
import { agendaPeople, agendaRows, rowPeriod, type AgendaRow } from './agenda'
import { installationError } from './labels'

// Agenda de campo (ADRs 0023, 0045 e 0051): próximos 30 dias de instalação, vistoria e visita de pós-venda. O servidor decide o
// alcance de cada lista (empresa, próprias vendas ou vinculados).
const agenda = useQuery({
  queryKey: ['agenda'],
  refetchOnMount: 'always', // o Início usa o mesmo cache; aqui a lista nunca pode abrir velha
  queryFn: () => call(() => api.GET('/api/v1/agenda')),
})
const rows = computed(() => agendaRows(agenda.data.value))
const people = computed(() => agendaPeople(rows.value))
const chosen = ref('')
// Quem saiu da agenda depois de uma atualização deixa de filtrar: a lista não fica vazia sem explicação.
const person = computed({
  get: () => (people.value.some((p) => p.value === chosen.value) ? chosen.value : ''),
  set: (v: string) => (chosen.value = v),
})
const days = computed(() => {
  const out = new Map<string, AgendaRow[]>()
  for (const r of rows.value) {
    if (person.value && !r.people.some((p) => p.membership_id === person.value)) continue
    out.set(r.date, [...(out.get(r.date) ?? []), r])
  }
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
    <template v-else>
      <div v-if="people.length > 1" class="mt-6 max-w-xs">
        <UiSelect v-model="person" label="Pessoa" :options="[{ value: '', label: 'Todas' }, ...people]" />
      </div>
      <ol class="mt-6 grid gap-4" data-testid="agenda">
        <li v-for="[day, entries] in days" :key="day">
          <h2 class="text-lg font-semibold text-ink">{{ formatDate(day) }}</h2>
          <ul class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface">
            <li v-for="r in entries" :key="r.key">
              <RouterLink :to="{ name: 'project', params: { id: r.projectId }, hash: r.hash }" class="grid gap-0.5 px-4 py-3 hover:bg-surface-muted">
                <span class="break-words font-medium text-ink">{{ rowPeriod(r.period) }} · {{ r.projectCode }} · {{ r.projectName }}</span>
                <span class="break-words text-sm text-ink-muted">{{ r.kind }} · {{ r.status }}<template v-if="r.detail"> · {{ r.detail }}</template></span>
                <span class="break-words text-sm text-ink-muted">{{ r.people.length ? r.people.map((p) => p.name).join(', ') : 'Sem equipe definida' }}</span>
                <span v-if="r.clashes.length" class="break-words text-sm font-medium text-danger">Mesmo horário em outro projeto: {{ r.clashes.join(', ') }}</span>
                <span v-if="r.sameDay.length" class="break-words text-sm text-ink">Mesmo dia em outro projeto, confirme o horário: {{ r.sameDay.join(', ') }}</span>
              </RouterLink>
            </li>
          </ul>
        </li>
      </ol>
    </template>
  </section>
</template>
