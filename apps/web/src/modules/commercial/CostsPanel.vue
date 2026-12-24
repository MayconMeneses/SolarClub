<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from './errors'
import { formatCents, formatDate, parseMoney } from './format'

// Custos do projeto (ADR 0018): a origem fica gravada; o estado só avança (estimado → comprometido → pago).
type Cost = components['schemas']['ProjectCost']
type Category = components['schemas']['CostCategory']
type Origin = components['schemas']['CostOrigin']
type Status = components['schemas']['CostStatus']
const props = defineProps<{ projectId: string }>()
const { can } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const path = computed(() => ({ projectId: props.projectId }))
const canWrite = computed(() => can('project.cost.write', 'tenant'))

const categories: { value: Category; label: string }[] = [
  { value: 'equipment', label: 'Equipamento' },
  { value: 'labor', label: 'Mão de obra' },
  { value: 'service', label: 'Serviço' },
  { value: 'logistics', label: 'Frete e logística' },
  { value: 'fee', label: 'Taxa' },
  { value: 'other', label: 'Outro' },
]
const origins: { value: Origin; label: string }[] = [
  { value: 'manual', label: 'Lançamento manual' },
  { value: 'supplier_quote', label: 'Orçamento do fornecedor' },
  { value: 'invoice', label: 'Nota fiscal' },
  { value: 'receipt', label: 'Recibo' },
  { value: 'contract', label: 'Contrato' },
]
const statusLabels: Record<Status, string> = { estimated: 'Estimado', committed: 'Comprometido', paid: 'Pago', cancelled: 'Cancelado' }
const categoryLabel = (c: Category) => categories.find((x) => x.value === c)?.label ?? c
const originLabel = (o: Origin) => origins.find((x) => x.value === o)?.label ?? o

const costs = useQuery({
  queryKey: ['project-costs', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/costs', { params: { path: path.value } })),
})
const refresh = () => queryClient.invalidateQueries({ queryKey: ['project-costs'] })

const form = reactive<{ description: string; category: Category; origin: Origin; ref: string; amount: string }>({
  description: '',
  category: 'equipment',
  origin: 'invoice',
  ref: '',
  amount: '',
})
const errors = reactive({ description: '', ref: '', amount: '' })
const create = useMutation({
  mutationFn: (amount: number) =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/costs', {
        params: { path: path.value, header: store.csrfHeader() },
        body: {
          description: form.description.trim(),
          category: form.category,
          origin: form.origin,
          amount_cents: amount,
          ...(form.ref.trim() ? { origin_ref: form.ref.trim() } : {}),
        },
      }),
    ),
  onSuccess: async () => {
    Object.assign(form, { description: '', ref: '', amount: '' })
    await refresh()
  },
})
function submit() {
  const amount = parseMoney(form.amount)
  errors.description = form.description.trim() ? '' : 'Descreva o custo.'
  errors.ref = form.origin !== 'manual' && !form.ref.trim() ? 'Informe o número do documento de origem.' : ''
  errors.amount = typeof amount === 'number' && amount > 0 ? '' : 'Informe um valor maior que zero (ex.: 1.234,56).'
  if (!errors.description && !errors.ref && !errors.amount && typeof amount === 'number') create.mutate(amount)
}

// Avançar o estado (o resto do custo vai igual).
const paidOn = reactive<Record<string, string>>({})
const advanceError = ref<Record<string, string>>({})
const advance = useMutation({
  mutationFn: ({ c, status }: { c: Cost; status: Status }) =>
    call(() =>
      api.PATCH('/api/v1/projects/{projectId}/costs/{costId}', {
        params: { path: { ...path.value, costId: c.id }, header: store.csrfHeader() },
        body: {
          version: c.version,
          description: c.description,
          category: c.category,
          amount_cents: c.amount_cents,
          status,
          paid_on: status === 'paid' ? (paidOn[c.id] ?? null) : null,
        },
      }),
    ),
  onSuccess: async () => {
    cancelTarget.value = null
    await refresh()
  },
})
function pay(c: Cost) {
  advanceError.value = { ...advanceError.value, [c.id]: paidOn[c.id] ? '' : 'Informe a data do pagamento.' }
  if (paidOn[c.id]) advance.mutate({ c, status: 'paid' })
}
const cancelTarget = ref<Cost | null>(null)
const cancelOpen = computed({
  get: () => cancelTarget.value !== null,
  set: (v: boolean) => {
    if (!v) cancelTarget.value = null
  },
})
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Custos</h2>
    <p class="text-sm text-ink-muted">A origem fica gravada. O custo só avança: estimado, comprometido, pago.</p>
    <p v-if="costs.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando custos…</p>
    <UiAlert v-else-if="costs.isError.value" tone="danger" class="mt-2">{{ commercialError(costs.error.value, 'Não foi possível carregar os custos.') }}</UiAlert>
    <template v-else-if="costs.data.value">
      <dl class="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4" data-testid="cost-totals">
        <div class="rounded-lg border border-border bg-surface px-3 py-2">
          <dt class="text-sm text-ink-muted">Vendido</dt>
          <dd class="font-semibold tabular-nums text-ink">{{ formatCents(costs.data.value.totals.sold_cents) }}</dd>
        </div>
        <div class="rounded-lg border border-border bg-surface px-3 py-2">
          <dt class="text-sm text-ink-muted">Estimado</dt>
          <dd class="font-semibold tabular-nums text-ink">{{ formatCents(costs.data.value.totals.estimated_cents) }}</dd>
        </div>
        <div class="rounded-lg border border-border bg-surface px-3 py-2">
          <dt class="text-sm text-ink-muted">Comprometido</dt>
          <dd class="font-semibold tabular-nums text-ink">{{ formatCents(costs.data.value.totals.committed_cents) }}</dd>
        </div>
        <div class="rounded-lg border border-border bg-surface px-3 py-2">
          <dt class="text-sm text-ink-muted">Pago</dt>
          <dd class="font-semibold tabular-nums text-ink" data-testid="cost-paid-total">{{ formatCents(costs.data.value.totals.paid_cents) }}</dd>
        </div>
      </dl>
      <p class="mt-1 text-sm text-ink-muted">Cada estado é somado à parte; cancelados ficam fora.</p>
      <p v-if="costs.data.value.items.length === 0" class="mt-3 text-ink-muted">Nenhum custo registrado.</p>
      <ul v-else class="mt-3 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="costs-list">
        <li v-for="c in costs.data.value.items" :key="c.id" class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-start sm:gap-4">
          <span class="min-w-0 flex-1">
            <span class="block break-words text-ink" :class="c.status === 'cancelled' ? 'text-ink-muted line-through' : ''">
              {{ c.description }} · <span class="tabular-nums">{{ formatCents(c.amount_cents) }}</span>
            </span>
            <span class="block break-words text-sm text-ink-muted">
              {{ statusLabels[c.status] }}<template v-if="c.paid_on"> em {{ formatDate(c.paid_on) }}</template> · {{ categoryLabel(c.category) }} ·
              {{ c.origin_ref ? `${originLabel(c.origin)} ${c.origin_ref}` : originLabel(c.origin) }}
            </span>
          </span>
          <div v-if="canWrite && (c.status === 'estimated' || c.status === 'committed')" class="flex flex-wrap items-end gap-2">
            <UiButton
              v-if="c.status === 'estimated'"
              size="sm"
              variant="secondary"
              :aria-label="`Comprometer custo: ${c.description}`"
              :loading="advance.isPending.value && advance.variables.value?.c.id === c.id"
              @click="advance.mutate({ c, status: 'committed' })"
            >
              Comprometer
            </UiButton>
            <template v-else>
              <UiTextField :model-value="paidOn[c.id] ?? ''" :label="`Pago em (${c.description})`" type="date" class="w-40" :error="advanceError[c.id] ?? ''" @update:model-value="(v: string) => (paidOn[c.id] = v)" />
              <UiButton size="sm" :aria-label="`Marcar como pago: ${c.description}`" :loading="advance.isPending.value && advance.variables.value?.c.id === c.id" @click="pay(c)">
                Marcar como pago
              </UiButton>
            </template>
            <UiButton size="sm" variant="secondary" :aria-label="`Cancelar custo: ${c.description}`" @click="cancelTarget = c">Cancelar</UiButton>
          </div>
        </li>
      </ul>
      <UiAlert v-if="advance.isError.value" tone="danger" class="mt-2">{{ commercialError(advance.error.value) }}</UiAlert>
    </template>

    <UiReveal v-if="canWrite" class="mt-4" label="Adicionar custo">
      <form class="grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate data-testid="cost-form" @submit.prevent="submit">
        <UiTextField v-model="form.description" label="Novo custo" maxlength="200" autocomplete="off" :error="errors.description" />
        <div class="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <UiSelect v-model="form.category" label="Categoria" :options="categories" />
          <UiTextField v-model="form.amount" label="Valor (R$)" inputmode="decimal" autocomplete="off" :error="errors.amount" />
          <UiSelect v-model="form.origin" label="Origem" :options="origins" />
          <UiTextField v-model="form.ref" label="Número do documento de origem" maxlength="100" autocomplete="off" :error="errors.ref" />
        </div>
        <UiAlert v-if="create.isError.value" tone="danger">{{ commercialError(create.error.value) }}</UiAlert>
        <UiButton type="submit" variant="secondary" class="w-fit" :loading="create.isPending.value">Registrar custo</UiButton>
      </form>
    </UiReveal>

    <UiConfirmDialog
      v-model:open="cancelOpen"
      title="Cancelar este custo?"
      :description="`${cancelTarget?.description ?? ''}: o cancelamento é definitivo e o custo sai dos totais.`"
      confirm-label="Cancelar custo"
      :pending="advance.isPending.value"
      @confirm="cancelTarget && advance.mutate({ c: cancelTarget, status: 'cancelled' })"
    />
  </div>
</template>
