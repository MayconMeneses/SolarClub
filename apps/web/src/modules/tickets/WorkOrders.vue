<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { api, call, type Ticket, type VisitPeriod, type WorkOrder, type WorkOrderStatus } from '@/shared/api/client'
import { useSessionStore } from '@/shared/session/store'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { formatDate } from '@/modules/commercial/format'
import { periodLabel } from '@/modules/installations/labels'
import WorkOrderParts from './WorkOrderParts.vue'
import { isClosed, isFinalWorkOrder, ticketError, workOrderNext, workOrderStatusLabel } from './labels'

// Ordens de serviço do chamado (ADR 0027). Agendar e trocar o técnico: ticket.record.assign. Mudar estado, remarcar
// e registrar o resultado: ticket.record.write. Concluída e cancelada são finais e pedem o resultado ou o motivo.
const props = defineProps<{
  projectId: string
  ticket: Ticket
  canWrite: boolean
  canAssign: boolean
  technicians: { value: string; label: string }[]
  /** Vem de `@changed`; é prop, e não evento, para esperar a releitura terminar. */
  onChanged: () => Promise<void>
}>()
const emit = defineEmits<{ failed: [message: string] }>()
const store = useSessionStore()
const active = computed(() => !isClosed(props.ticket.status))
const periodOptions = Object.entries(periodLabel).map(([value, label]) => ({ value: value as VisitPeriod, label }))
const path = computed(() => ({ projectId: props.projectId, ticketId: props.ticket.id }))
const fail = (err: unknown) => emit('failed', ticketError(err))

type NewForm = { technician: string; date: string; period: VisitPeriod; description: string }
const form = reactive<NewForm>({ technician: '', date: '', period: 'morning', description: '' })
const create = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/tickets/{ticketId}/work-orders', {
        params: { path: path.value, header: store.csrfHeader() },
        body: { technician_membership_id: form.technician, scheduled_date: form.date, period: form.period, description: form.description.trim() },
      }),
    ),
  onSuccess: async () => {
    Object.assign(form, { technician: '', date: '', description: '' })
    await props.onChanged()
  },
  onError: fail,
})
function submitCreate() {
  if (!form.technician || !form.date || !form.description.trim()) {
    emit('failed', 'Informe técnico, data e o serviço a fazer.')
    return
  }
  create.mutate()
}

const editing = ref<WorkOrder | null>(null)
type EditForm = { status: WorkOrderStatus; technician: string; date: string; period: VisitPeriod; outcome: string }
const edit = reactive<EditForm>({ status: 'scheduled', technician: '', date: '', period: 'morning', outcome: '' })
function startEdit(o: WorkOrder) {
  editing.value = o
  Object.assign(edit, { status: o.status, technician: o.technician_membership_id, date: o.scheduled_date, period: o.period, outcome: '' })
}
const statusOptions = computed(() =>
  editing.value ? [editing.value.status, ...workOrderNext[editing.value.status]].map((s) => ({ value: s, label: workOrderStatusLabel[s] })) : [],
)
// O técnico atual sempre aparece, mesmo que não esteja mais na lista de escolha.
const technicianOptions = computed(() => {
  const o = editing.value
  if (!o || props.technicians.some((t) => t.value === o.technician_membership_id)) return props.technicians
  return [{ value: o.technician_membership_id, label: o.technician_name }, ...props.technicians]
})
const changedMeanwhile = (o: WorkOrder) => editing.value?.id === o.id && editing.value.version !== o.version && !update.isPending.value
const update = useMutation({
  // Recebe a ordem como estava ao abrir o formulário: a lista se atualiza sozinha (ADR 0050).
  mutationFn: (o: WorkOrder) =>
    call(() =>
      api.PATCH('/api/v1/projects/{projectId}/tickets/{ticketId}/work-orders/{workOrderId}', {
        params: { path: { ...path.value, workOrderId: o.id }, header: store.csrfHeader() },
        body: {
          version: o.version,
          technician_membership_id: edit.technician,
          scheduled_date: edit.date,
          period: edit.period,
          description: o.description,
          status: edit.status,
          outcome: isFinalWorkOrder(edit.status) ? edit.outcome.trim() || null : null,
        },
      }),
    ),
  onSuccess: async (_, o) => {
    // Fecha só depois da releitura: antes disso a lista ainda mostra o registro antigo, com os botões ativos.
    await props.onChanged()
    if (editing.value?.id === o.id) editing.value = null
  },
  onError: fail,
})
</script>

<template>
  <div class="grid gap-2" :data-testid="`work-orders-${ticket.title}`">
    <h4 class="text-sm font-semibold text-ink">Ordens de serviço</h4>
    <p v-if="ticket.work_orders.length === 0" class="text-sm text-ink-muted">Nenhuma ordem de serviço.</p>
    <ul v-else class="grid gap-2">
      <li v-for="o in ticket.work_orders" :key="o.id" class="grid gap-1 rounded-md border border-border px-3 py-2">
        <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <p class="min-w-0 text-[15px] text-ink">{{ o.description }}</p>
          <p class="text-sm text-ink-muted"><span data-testid="work-order-status">{{ workOrderStatusLabel[o.status] }}</span></p>
        </div>
        <p class="text-sm text-ink-muted">{{ formatDate(o.scheduled_date) }} · {{ periodLabel[o.period] }} · técnico: {{ o.technician_name }}</p>
        <p v-if="o.outcome" class="text-sm text-ink">{{ o.status === 'cancelled' ? 'Motivo' : 'Resultado' }}: {{ o.outcome }}</p>
        <WorkOrderParts
          :project-id="projectId"
          :ticket-id="ticket.id"
          :order="o"
          :can-write="canWrite && active"
          @changed="onChanged"
          @failed="(m) => emit('failed', m)"
        />
        <div v-if="canWrite && active && !isFinalWorkOrder(o.status) && editing?.id !== o.id">
          <UiButton size="sm" variant="secondary" :aria-label="`Atualizar ordem de serviço ${o.description}`" @click="startEdit(o)">Atualizar ordem</UiButton>
        </div>
        <form v-if="editing?.id === o.id" class="grid gap-3 sm:grid-cols-2" novalidate @submit.prevent="editing && update.mutate(editing)">
          <p v-if="changedMeanwhile(o)" class="text-sm text-danger sm:col-span-2" role="status">
            Esta ordem mudou enquanto você editava. Para não apagar a mudança, desista e abra de novo.
          </p>
          <UiSelect v-model="edit.status" label="Estado da ordem" :options="statusOptions" />
          <UiSelect v-if="canAssign" v-model="edit.technician" label="Técnico" :options="technicianOptions" />
          <UiTextField v-model="edit.date" label="Data da visita" type="date" />
          <UiSelect v-model="edit.period" label="Período" :options="periodOptions" />
          <UiTextArea
            v-if="isFinalWorkOrder(edit.status)"
            v-model="edit.outcome"
            :label="edit.status === 'cancelled' ? 'Motivo do cancelamento' : 'Resultado do serviço'"
            maxlength="1000"
            class="sm:col-span-2"
          />
          <div class="flex flex-wrap gap-2 sm:col-span-2">
            <UiButton type="submit" size="sm" :loading="update.isPending.value">Salvar ordem</UiButton>
            <UiButton size="sm" variant="secondary" @click="editing = null">Desistir</UiButton>
          </div>
        </form>
      </li>
    </ul>
    <UiReveal v-if="canAssign && active" label="Nova ordem de serviço" :context="ticket.title">
      <form class="grid gap-3 sm:grid-cols-2" novalidate :data-testid="`work-order-form-${ticket.title}`" @submit.prevent="submitCreate">
        <UiSelect v-model="form.technician" label="Técnico da visita" :options="[{ value: '', label: 'Escolha' }, ...technicians]" />
        <UiTextField v-model="form.date" label="Data da visita" type="date" />
        <UiSelect v-model="form.period" label="Período" :options="periodOptions" />
        <UiTextArea v-model="form.description" label="Serviço a fazer" maxlength="1000" class="sm:col-span-2" />
        <div class="sm:col-span-2">
          <UiButton type="submit" size="sm" variant="secondary" :loading="create.isPending.value">Agendar ordem de serviço</UiButton>
        </div>
      </form>
    </UiReveal>
  </div>
</template>
