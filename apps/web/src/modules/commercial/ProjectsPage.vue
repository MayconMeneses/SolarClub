<script setup lang="ts">
import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { statusLabel } from '@/modules/installations/labels'
import { api, ApiError, call } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiSearch from '@/shared/ui/UiSearch.vue'
import { formatCents, formatDate } from './format'

const { can } = useSession()
// Empresa, vendedor (pela venda) e escopo de projeto (vínculo) listam projetos; o servidor filtra (ADR 0016).
const allowed = computed(() => can('project.record.read', 'self'))
const search = ref('')
const list = useInfiniteQuery({
  queryKey: ['projects', 'list', search],
  enabled: allowed,
  initialPageParam: undefined as string | undefined,
  queryFn: ({ pageParam }) => call(() => api.GET('/api/v1/projects', { params: { query: { limit: 50, ...(pageParam ? { cursor: pageParam } : {}), ...(search.value ? { search: search.value } : {}) } } })),
  getNextPageParam: (last) => last.next_cursor ?? undefined,
  placeholderData: keepPreviousData, // a lista não some enquanto a busca responde
})
const rows = computed(() => list.data.value?.pages.flatMap((p) => p.items) ?? [])
// Pendências atrasadas no alcance de quem vê (ADR 0017): a engenharia não entra no painel comercial.
const canPendings = computed(() => can('project.pending.read', 'self'))
const overdue = useQuery({
  queryKey: ['overdue-pendings'],
  refetchOnMount: 'always', // o Início usa o mesmo cache; aqui a lista nunca pode abrir velha
  enabled: canPendings,
  queryFn: () => call(() => api.GET('/api/v1/project-pendings/overdue')),
})
const forbidden = computed(() => !allowed.value || (list.error.value instanceof ApiError && list.error.value.status === 403))
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">Projetos</h1>
    <UiAlert v-if="forbidden" tone="info" class="mt-6" data-testid="no-permission">
      Você não tem acesso aos projetos. Se precisar, fale com um administrador.
    </UiAlert>
    <template v-else>
      <p class="mt-1 text-[15px] text-ink-muted">Projetos nascem do aceite de uma proposta.</p>
      <section v-if="overdue.data.value?.items.length" class="mt-6" aria-labelledby="overdue-title" data-testid="overdue-pendings">
        <h2 id="overdue-title" class="text-lg font-semibold text-ink">Pendências atrasadas</h2>
        <ul class="mt-2 divide-y divide-border rounded-lg border border-danger/40 bg-surface">
          <li v-for="x in overdue.data.value.items" :key="x.id">
            <RouterLink :to="{ name: 'project', params: { id: x.project_id }, hash: '#pendencias' }" class="block px-4 py-3 hover:bg-surface-muted">
              <span class="block break-words font-medium text-ink">{{ x.title }}</span>
              <span class="block break-words text-sm text-ink-muted">
                {{ x.project_code }} · {{ x.project_name }} · {{ x.responsible_name }} · desde {{ formatDate(x.next_action_due) }}
                <template v-if="x.protocol_number"> · protocolo {{ x.protocol_number }}</template>
              </span>
            </RouterLink>
          </li>
        </ul>
      </section>
      <UiSearch v-model="search" label="Buscar por código, projeto ou cliente" class="mt-6 max-w-md" />
      <p v-if="list.isPending.value || (list.isPlaceholderData.value && !rows.length)" class="mt-6 text-ink-muted" role="status">Carregando projetos…</p>
      <UiAlert v-else-if="list.isError.value" tone="danger" class="mt-6">
        Não foi possível carregar os projetos.
        <button type="button" class="ml-1 font-medium underline" @click="list.refetch()">Tentar de novo</button>
      </UiAlert>
      <p v-else-if="rows.length === 0 && search" class="mt-6 text-ink-muted" role="status">Nenhum projeto encontrado para “{{ search }}”.</p>
      <p v-else-if="rows.length === 0" class="mt-6 text-ink-muted">Nenhum projeto ainda.</p>
      <ul v-else class="mt-6 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="projects-list">
        <li v-for="p in rows" :key="p.id">
          <RouterLink :to="{ name: 'project', params: { id: p.id } }" class="flex flex-col gap-1 px-4 py-3 hover:bg-surface-muted sm:flex-row sm:items-center sm:gap-4">
            <span class="min-w-0 flex-1">
              <span class="block truncate font-medium text-ink">{{ p.code }} · {{ p.name }}</span>
              <span class="block truncate text-sm text-ink-muted">{{ p.customer_name }} · {{ p.proposal_code }} v{{ p.proposal_version_number }}</span>
            </span>
            <span class="text-sm text-ink-muted" data-testid="project-stage">{{ p.installation_status ? `Instalação: ${statusLabel[p.installation_status].toLowerCase()}` : 'Sem instalação' }}</span>
            <span v-if="p.total_cents !== null" class="text-sm tabular-nums text-ink">{{ formatCents(p.total_cents) }}</span>
          </RouterLink>
        </li>
      </ul>
      <UiButton v-if="list.hasNextPage.value" variant="secondary" class="mt-4" :loading="list.isFetchingNextPage.value" @click="list.fetchNextPage()">
        Carregar mais
      </UiButton>
    </template>
  </section>
</template>
