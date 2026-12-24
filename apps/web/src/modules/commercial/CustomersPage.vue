<script setup lang="ts">
import { keepPreviousData, useInfiniteQuery, useMutation } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError, call, type Customer } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiSearch from '@/shared/ui/UiSearch.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from './errors'

const { canWork } = useSession()
const store = useSessionStore()
const router = useRouter()
const allowed = computed(() => canWork('customer.record.read'))
const canWrite = computed(() => canWork('customer.record.write'))

const search = ref('')
const customers = useInfiniteQuery({
  queryKey: ['customers', 'list', search],
  enabled: allowed,
  initialPageParam: undefined as string | undefined,
  queryFn: ({ pageParam }) =>
    call(() => api.GET('/api/v1/customers', { params: { query: { limit: 50, ...(pageParam ? { cursor: pageParam } : {}), ...(search.value ? { search: search.value } : {}) } } })),
  getNextPageParam: (last) => last.next_cursor ?? undefined,
  placeholderData: keepPreviousData, // a lista não some enquanto a busca responde
})
const rows = computed(() => customers.data.value?.pages.flatMap((p) => p.items) ?? [])
const forbidden = computed(() => !allowed.value || (customers.error.value instanceof ApiError && customers.error.value.status === 403))

const kindOptions = [
  { value: 'person', label: 'Pessoa' },
  { value: 'company', label: 'Empresa' },
] as const
const kindLabel: Record<Customer['kind'], string> = { person: 'Pessoa', company: 'Empresa' }
const kind = ref<Customer['kind']>('person')
const name = ref('')
const nameError = ref('')
const create = useMutation({
  mutationFn: () =>
    call(() => api.POST('/api/v1/customers', { params: { header: store.csrfHeader() }, body: { kind: kind.value, display_name: name.value.trim() } })),
  onSuccess: (c) => router.push({ name: 'customer', params: { id: c.id } }),
})
function submit() {
  nameError.value = name.value.trim() ? '' : 'Informe o nome do cliente.'
  if (!nameError.value) create.mutate()
}
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">Clientes</h1>
    <UiAlert v-if="forbidden" tone="info" class="mt-6" data-testid="no-permission">
      Você não tem acesso aos clientes. Se precisar, fale com um administrador.
    </UiAlert>
    <template v-else>
      <form v-if="canWrite" class="mt-6 grid gap-4 rounded-lg border border-border bg-surface p-4 sm:grid-cols-[10rem_1fr_auto] sm:items-end" novalidate @submit.prevent="submit">
        <UiSelect v-model="kind" label="Tipo" :options="kindOptions" />
        <UiTextField v-model="name" label="Nome do cliente" maxlength="200" autocomplete="off" :error="nameError" />
        <UiButton type="submit" :loading="create.isPending.value">Cadastrar cliente</UiButton>
        <UiAlert v-if="create.isError.value" tone="danger" class="sm:col-span-3">{{ commercialError(create.error.value) }}</UiAlert>
      </form>

      <UiSearch v-model="search" label="Buscar por cliente ou contato" class="mt-6 max-w-md" />
      <p v-if="customers.isPending.value || (customers.isPlaceholderData.value && !rows.length)" class="mt-6 text-ink-muted" role="status">Carregando clientes…</p>
      <UiAlert v-else-if="customers.isError.value" tone="danger" class="mt-6">
        Não foi possível carregar os clientes.
        <button type="button" class="ml-1 font-medium underline" @click="customers.refetch()">Tentar de novo</button>
      </UiAlert>
      <p v-else-if="rows.length === 0 && search" class="mt-6 text-ink-muted" role="status">Nenhum cliente encontrado para “{{ search }}”.</p>
      <p v-else-if="rows.length === 0" class="mt-6 text-ink-muted">Nenhum cliente ainda. Cadastre o primeiro acima.</p>
      <ul v-else class="mt-6 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="customers-list">
        <li v-for="c in rows" :key="c.id">
          <RouterLink :to="{ name: 'customer', params: { id: c.id } }" class="flex items-center justify-between gap-4 px-4 py-3 hover:bg-surface-muted">
            <span class="min-w-0 truncate font-medium text-ink">{{ c.display_name }}</span>
            <span class="shrink-0 text-sm text-ink-muted">{{ kindLabel[c.kind] }}</span>
          </RouterLink>
        </li>
      </ul>
      <UiButton v-if="customers.hasNextPage.value" variant="secondary" class="mt-4" :loading="customers.isFetchingNextPage.value" @click="customers.fetchNextPage()">
        Carregar mais
      </UiButton>
    </template>
  </section>
</template>
