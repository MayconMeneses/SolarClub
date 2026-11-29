<script setup lang="ts">
import { useInfiniteQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { api, ApiError, call } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import { formatCents } from './format'

const { can } = useSession()
// Empresa, vendedor (pela venda) e escopo de projeto (vínculo) listam projetos; o servidor filtra (ADR 0016).
const allowed = computed(() => can('project.record.read', 'self'))
const list = useInfiniteQuery({
  queryKey: ['projects'],
  enabled: allowed,
  initialPageParam: undefined as string | undefined,
  queryFn: ({ pageParam }) => call(() => api.GET('/api/v1/projects', { params: { query: { limit: 50, ...(pageParam ? { cursor: pageParam } : {}) } } })),
  getNextPageParam: (last) => last.next_cursor ?? undefined,
})
const rows = computed(() => list.data.value?.pages.flatMap((p) => p.items) ?? [])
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
      <p v-if="list.isPending.value" class="mt-6 text-ink-muted" role="status">Carregando projetos…</p>
      <UiAlert v-else-if="list.isError.value" tone="danger" class="mt-6">
        Não foi possível carregar os projetos.
        <button type="button" class="ml-1 font-medium underline" @click="list.refetch()">Tentar de novo</button>
      </UiAlert>
      <p v-else-if="rows.length === 0" class="mt-6 text-ink-muted">Nenhum projeto ainda.</p>
      <ul v-else class="mt-6 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="projects-list">
        <li v-for="p in rows" :key="p.id">
          <RouterLink :to="{ name: 'project', params: { id: p.id } }" class="flex flex-col gap-1 px-4 py-3 hover:bg-surface-muted sm:flex-row sm:items-center sm:gap-4">
            <span class="min-w-0 flex-1">
              <span class="block truncate font-medium text-ink">{{ p.code }} · {{ p.name }}</span>
              <span class="block truncate text-sm text-ink-muted">{{ p.customer_name }} · {{ p.proposal_code }} v{{ p.proposal_version_number }}</span>
            </span>
            <span class="text-sm tabular-nums text-ink">{{ formatCents(p.total_cents) }}</span>
          </RouterLink>
        </li>
      </ul>
      <UiButton v-if="list.hasNextPage.value" variant="secondary" class="mt-4" :loading="list.isFetchingNextPage.value" @click="list.fetchNextPage()">
        Carregar mais
      </UiButton>
    </template>
  </section>
</template>
