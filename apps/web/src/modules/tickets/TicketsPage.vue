<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { api, call } from '@/shared/api/client'
import UiAlert from '@/shared/ui/UiAlert.vue'
import { formatDate } from '@/modules/commercial/format'
import { priorityLabel, statusLabel, ticketError } from './labels'
import TicketRatings from './TicketRatings.vue'

// Chamados ativos (ADR 0026), no alcance de quem vê: empresa inteira ou só os projetos vinculados.
const tickets = useQuery({
  queryKey: ['tickets-active'],
  refetchOnMount: 'always', // o Início usa o mesmo cache; aqui a lista nunca pode abrir velha
  queryFn: () => call(() => api.GET('/api/v1/tickets')),
})
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">Chamados de pós-venda</h1>
    <p class="text-[15px] text-ink-muted">Chamados ainda não resolvidos, por prioridade e data da próxima ação. Para abrir um novo, entre no projeto.</p>
    <p v-if="tickets.isPending.value" class="mt-6 text-ink-muted" role="status">Carregando chamados…</p>
    <UiAlert v-else-if="tickets.isError.value" tone="danger" class="mt-6">{{ ticketError(tickets.error.value, 'Não foi possível carregar os chamados.') }}</UiAlert>
    <p v-else-if="tickets.data.value?.items.length === 0" class="mt-6 text-ink-muted">Nenhum chamado ativo.</p>
    <ul v-else class="mt-6 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="tickets-active">
      <li v-for="t in tickets.data.value?.items" :key="t.id">
        <RouterLink :to="{ name: 'project', params: { id: t.project_id }, hash: `#chamado-${t.id}` }" class="grid gap-1 px-4 py-3 hover:bg-surface-muted">
          <span class="flex flex-wrap items-baseline justify-between gap-x-4">
            <span class="min-w-0 break-words font-medium text-ink">
              {{ t.title }}
              <span v-if="t.awaiting_reply" class="ml-1 whitespace-nowrap rounded bg-surface-muted px-1.5 py-0.5 text-xs font-medium text-ink" data-testid="ticket-awaiting">Cliente aguarda resposta</span>
            </span>
            <span class="text-sm text-ink-muted">{{ statusLabel[t.status] }} · {{ priorityLabel[t.priority] }}</span>
          </span>
          <span class="text-sm text-ink-muted">
            {{ t.project_code }} · {{ t.project_name }} · responsável: {{ t.assignee_name ?? 'ninguém ainda' }}
          </span>
          <span v-if="t.next_action" class="text-sm text-ink">
            {{ t.next_action }} até {{ formatDate(t.next_action_due ?? '') }}
            <span v-if="t.overdue" class="ml-1 rounded bg-danger/10 px-1.5 py-0.5 text-xs font-medium text-danger">Atrasada</span>
          </span>
        </RouterLink>
      </li>
    </ul>
    <TicketRatings />
  </section>
</template>
