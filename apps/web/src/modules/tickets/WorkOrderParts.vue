<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import { computed, reactive } from 'vue'
import { api, call, type WorkOrder } from '@/shared/api/client'
import { useSessionStore } from '@/shared/session/store'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { formatQuantity, parseQuantity } from '@/modules/commercial/format'
import { ticketError } from './labels'

// Peças usadas na visita (ADR 0052): só mudam com a ordem em execução. Retirada por engano fica no histórico do chamado.
const props = defineProps<{
  projectId: string
  ticketId: string
  order: WorkOrder
  canWrite: boolean
  /** Vem de `@changed`; é prop, e não evento, para esperar a releitura terminar. */
  onChanged: () => Promise<void>
}>()
const emit = defineEmits<{ failed: [message: string] }>()
const store = useSessionStore()
const open = computed(() => props.canWrite && props.order.status === 'in_progress')
const path = computed(() => ({ projectId: props.projectId, ticketId: props.ticketId, workOrderId: props.order.id }))
const form = reactive({ description: '', quantity: '1', unit: 'un' })
const onError = (err: unknown) => emit('failed', ticketError(err))

const add = useMutation({
  mutationFn: (quantity: string) =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/tickets/{ticketId}/work-orders/{workOrderId}/parts', {
        params: { path: path.value, header: store.csrfHeader() },
        body: { description: form.description.trim(), quantity, unit: form.unit.trim() },
      }),
    ),
  onSuccess: async () => {
    Object.assign(form, { description: '', quantity: '1', unit: 'un' })
    await props.onChanged()
  },
  onError,
})
const remove = useMutation({
  mutationFn: (partId: string) =>
    call(() =>
      api.DELETE('/api/v1/projects/{projectId}/tickets/{ticketId}/work-orders/{workOrderId}/parts/{partId}', {
        params: { path: { ...path.value, partId }, header: store.csrfHeader() },
      }),
    ),
  onSuccess: () => props.onChanged(),
  onError,
})
const busy = computed(() => add.isPending.value || remove.isPending.value)
function submit() {
  if (busy.value) return
  const quantity = parseQuantity(form.quantity)
  if (!form.description.trim() || !form.unit.trim() || quantity === undefined) {
    emit('failed', 'Informe a peça, a unidade e uma quantidade maior que zero.')
    return
  }
  add.mutate(quantity)
}
</script>

<template>
  <div v-if="open || order.parts.length" class="grid gap-1" :data-testid="`parts-${order.description}`">
    <h5 class="text-sm font-semibold text-ink">Peças usadas</h5>
    <p v-if="order.parts.length === 0" class="text-sm text-ink-muted">Nenhuma peça registrada.</p>
    <ul v-else class="grid gap-1">
      <li v-for="p in order.parts" :key="p.id" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 text-sm text-ink">
        <span class="min-w-0 break-words">{{ formatQuantity(p.quantity) }} {{ p.unit }} · {{ p.description }}</span>
        <UiButton v-if="open" size="sm" variant="secondary" :disabled="busy" :aria-label="`Tirar peça ${p.description}`" @click="remove.mutate(p.id)">Tirar</UiButton>
      </li>
    </ul>
    <UiReveal v-if="open" label="Registrar peça" :context="order.description">
      <form class="grid gap-3 sm:grid-cols-2" novalidate @submit.prevent="submit">
        <UiTextField v-model="form.description" label="Peça" maxlength="300" class="sm:col-span-2" />
        <UiTextField v-model="form.quantity" label="Quantidade" inputmode="decimal" />
        <UiTextField v-model="form.unit" label="Unidade" maxlength="20" />
        <div class="sm:col-span-2">
          <UiButton type="submit" size="sm" variant="secondary" :loading="add.isPending.value" :disabled="busy">Adicionar peça</UiButton>
        </div>
      </form>
    </UiReveal>
  </div>
</template>
