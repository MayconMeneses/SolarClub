<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import ExceptionsPanel from '@/modules/commercial/ExceptionsPanel.vue'
import { formatDate } from '@/modules/commercial/format'
import { agendaRows } from '@/modules/installations/agenda'
import { periodLabel } from '@/modules/installations/labels'
import { priorityLabel, statusLabel } from '@/modules/tickets/labels'
import { api, call } from '@/shared/api/client'
import { permissionLabel } from '@/shared/session/permissions'
import { useSession } from '@/shared/session/session'
import HomeList, { type HomeRow } from './HomeList.vue'

// Início: o que pede atenção hoje, só com o que a pessoa pode ver (o servidor decide o alcance de cada lista).
const { session, can, canWork } = useSession()
const permissions = computed(() => (session.value?.permissions ?? []).map((p) => ({ ...p, label: permissionLabel(p.code) })))

const canSales = computed(() => canWork('opportunity.record.read'))
const canTickets = computed(() => can('ticket.record.read', 'project'))
const canPendings = computed(() => can('project.pending.read', 'self'))
const canAgenda = computed(() => can('project.record.read', 'self'))
const nothing = computed(() => !canSales.value && !canTickets.value && !canPendings.value && !canAgenda.value)

// Mesmas chaves das telas completas; as duas pontas buscam de novo ao abrir (refetchOnMount), para não mostrar lista velha.
const tickets = useQuery({ queryKey: ['tickets-active'], refetchOnMount: 'always', enabled: canTickets, queryFn: () => call(() => api.GET('/api/v1/tickets')) })
const pendings = useQuery({ queryKey: ['overdue-pendings'], refetchOnMount: 'always', enabled: canPendings, queryFn: () => call(() => api.GET('/api/v1/project-pendings/overdue')) })
const agenda = useQuery({ queryKey: ['agenda'], refetchOnMount: 'always', enabled: canAgenda, queryFn: () => call(() => api.GET('/api/v1/agenda')) })

// Quem espera resposta vem primeiro; o resto mantém a ordem do servidor.
const ticketRows = computed<HomeRow[]>(() =>
  [...(tickets.data.value?.items ?? [])]
    .sort((a, b) => Number(b.awaiting_reply) - Number(a.awaiting_reply))
    .map((t) => ({
      key: t.id,
      projectId: t.project_id,
      hash: `#chamado-${t.id}`,
      title: t.title,
      detail: `${t.project_code} · ${statusLabel[t.status]} · ${priorityLabel[t.priority]}`,
      badge: t.awaiting_reply ? 'Cliente aguarda resposta' : t.overdue ? 'Próxima ação atrasada' : undefined,
    })),
)
const pendingRows = computed<HomeRow[]>(() =>
  (pendings.data.value?.items ?? []).map((x) => ({
    key: x.id,
    projectId: x.project_id,
    hash: '#pendencias',
    title: x.title,
    detail: `${x.project_code} · ${x.responsible_name} · desde ${formatDate(x.next_action_due)}`,
  })),
)
const fieldRows = computed<HomeRow[]>(() =>
  agendaRows(agenda.data.value).map((r) => ({
    key: r.key,
    projectId: r.projectId,
    hash: r.hash,
    title: r.projectName,
    detail: [r.projectCode, r.kind, r.detail].filter(Boolean).join(' · '),
    badge: `${formatDate(r.date)} · ${periodLabel[r.period]}`,
  })),
)
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">{{ session?.active_tenant?.name }}</h1>
    <p class="mt-1 text-[15px] text-ink-muted">Olá, {{ session?.user.display_name }}. Veja o que precisa da sua atenção.</p>

    <p v-if="nothing" class="mt-8 text-[15px] text-ink-muted">Use o menu para abrir as telas do seu acesso.</p>
    <div v-else class="mt-8 grid grid-cols-[minmax(0,1fr)] items-start gap-6 lg:grid-cols-2">
      <ExceptionsPanel v-if="canSales" />
      <HomeList
        v-if="canTickets" title="Atendimento pós-venda" empty="Nenhum chamado em aberto." :rows="ticketRows" more-to="tickets"
        :pending="tickets.isPending.value" :failed="tickets.isError.value" data-testid="home-tickets" @retry="tickets.refetch()"
      />
      <HomeList
        v-if="canPendings" title="Pendências atrasadas dos projetos" empty="Nenhuma pendência atrasada." :rows="pendingRows" more-to="projects"
        :pending="pendings.isPending.value" :failed="pendings.isError.value" data-testid="home-pendings" @retry="pendings.refetch()"
      />
      <HomeList
        v-if="canAgenda" title="Próximos dias de campo" empty="Nenhum dia de campo nos próximos 30 dias." :rows="fieldRows" more-to="agenda"
        :pending="agenda.isPending.value" :failed="agenda.isError.value" data-testid="home-agenda" @retry="agenda.refetch()"
      />
    </div>

    <details class="mt-8 text-[15px]">
      <summary class="inline-flex min-h-11 cursor-pointer items-center text-ink-muted underline">O que posso fazer nesta empresa</summary>
      <p v-if="permissions.length === 0" class="mt-2 text-ink-muted">Nenhuma permissão atribuída.</p>
      <ul v-else class="mt-2 max-w-2xl divide-y divide-border rounded-lg border border-border bg-surface px-5" data-testid="my-permissions">
        <li v-for="p in permissions" :key="p.code" class="flex items-baseline justify-between gap-3 py-2">
          <span class="min-w-0 text-ink">{{ p.label }}</span>
          <span class="shrink-0 text-sm text-ink-muted">{{ p.scope === 'tenant' ? 'toda a empresa' : p.scope === 'self' ? 'só os seus' : 'por projeto' }}</span>
        </li>
      </ul>
    </details>
  </section>
</template>
