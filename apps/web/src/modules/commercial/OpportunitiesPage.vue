<script setup lang="ts">
import { keepPreviousData, useInfiniteQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { api, ApiError, call, type OpportunityStage } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiSearch from '@/shared/ui/UiSearch.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import { formatCents, formatDate, stageLabel } from './format'

const { canWork } = useSession()
const allowed = computed(() => canWork('opportunity.record.read'))
const stage = ref<OpportunityStage | 'all'>('all')
const stageOptions = [{ value: 'all', label: 'Todas as etapas' }, ...Object.entries(stageLabel).map(([value, label]) => ({ value, label }))] as {
  value: OpportunityStage | 'all'
  label: string
}[]

const search = ref('')
const list = useInfiniteQuery({
  queryKey: ['opportunities', 'list', stage, search],
  enabled: allowed,
  initialPageParam: undefined as string | undefined,
  queryFn: ({ pageParam }) =>
    call(() =>
      api.GET('/api/v1/opportunities', {
        params: { query: { limit: 50, ...(pageParam ? { cursor: pageParam } : {}), ...(search.value ? { search: search.value } : {}), ...(stage.value !== 'all' ? { stage: stage.value } : {}) } },
      }),
    ),
  getNextPageParam: (last) => last.next_cursor ?? undefined,
  placeholderData: keepPreviousData, // a lista não some enquanto a busca responde
})
const rows = computed(() => list.data.value?.pages.flatMap((p) => p.items) ?? [])
const forbidden = computed(() => !allowed.value || (list.error.value instanceof ApiError && list.error.value.status === 403))
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">Oportunidades</h1>
    <UiAlert v-if="forbidden" tone="info" class="mt-6" data-testid="no-permission">
      Você não tem acesso às oportunidades. Se precisar, fale com um administrador.
    </UiAlert>
    <template v-else>
      <p class="mt-1 text-[15px] text-ink-muted">Para cadastrar um lead, abra o cliente em <RouterLink :to="{ name: 'customers' }" class="underline">Clientes</RouterLink>.</p>
      <div class="mt-4 grid gap-4 sm:grid-cols-[minmax(0,28rem)_minmax(0,20rem)]">
        <UiSearch v-model="search" label="Buscar por oportunidade ou cliente" />
        <UiSelect v-model="stage" label="Etapa" :options="stageOptions" />
      </div>
      <p v-if="list.isPending.value || (list.isPlaceholderData.value && !rows.length)" class="mt-6 text-ink-muted" role="status">Carregando oportunidades…</p>
      <UiAlert v-else-if="list.isError.value" tone="danger" class="mt-6">
        Não foi possível carregar as oportunidades.
        <button type="button" class="ml-1 font-medium underline" @click="list.refetch()">Tentar de novo</button>
      </UiAlert>
      <p v-else-if="rows.length === 0 && search" class="mt-6 text-ink-muted" role="status">Nenhuma oportunidade encontrada para “{{ search }}”.</p>
      <p v-else-if="rows.length === 0" class="mt-6 text-ink-muted">Nenhuma oportunidade nesta etapa.</p>
      <ul v-else class="mt-6 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="opportunities-list">
        <li v-for="o in rows" :key="o.id">
          <RouterLink :to="{ name: 'opportunity', params: { id: o.id } }" class="flex flex-col gap-1 px-4 py-3 hover:bg-surface-muted sm:flex-row sm:items-center sm:gap-4">
            <span class="min-w-0 flex-1">
              <span class="block truncate font-medium text-ink">{{ o.title }}</span>
              <span class="block truncate text-sm text-ink-muted">{{ o.customer_name }} · {{ o.owner_name }}</span>
            </span>
            <span class="text-sm text-ink-muted">
              {{ stageLabel[o.stage] }} · {{ formatCents(o.estimated_value_cents) }}
              <template v-if="o.next_action"> · {{ o.next_action }} ({{ formatDate(o.next_action_due) }})</template>
              <span v-if="o.next_action_overdue" class="ml-1 rounded bg-danger/10 px-1.5 py-0.5 text-xs font-medium text-danger" data-testid="opportunity-overdue">Atrasada</span>
            </span>
          </RouterLink>
        </li>
      </ul>
      <UiButton v-if="list.hasNextPage.value" variant="secondary" class="mt-4" :loading="list.isFetchingNextPage.value" @click="list.fetchNextPage()">
        Carregar mais
      </UiButton>
    </template>
  </section>
</template>
