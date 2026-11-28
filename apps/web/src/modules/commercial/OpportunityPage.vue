<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { api, call, type Opportunity, type OpportunityStage } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import ActivitiesPanel from './ActivitiesPanel.vue'
import ProposalsPanel from './ProposalsPanel.vue'
import TasksPanel from './TasksPanel.vue'
import DocumentsPanel from './DocumentsPanel.vue'
import { commercialError } from './errors'
import { centsToInput, formatCents, formatDateTime, parseMoney, stageLabel } from './format'

const props = defineProps<{ id: string }>()
const { can, canWork } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const params = computed(() => ({ path: { opportunityId: props.id } }))
const opp = useQuery({ queryKey: ['opportunity', () => props.id], queryFn: () => call(() => api.GET('/api/v1/opportunities/{opportunityId}', { params: params.value })) })
const closed = computed(() => opp.data.value?.stage === 'won' || opp.data.value?.stage === 'lost')
const editable = computed(() => canWork('opportunity.record.write') && !closed.value)

// "Ganha" não aparece: só o aceite de uma proposta fecha como ganha (ADR 0011 H4).
const stageOptions = (Object.keys(stageLabel) as OpportunityStage[]).filter((s) => s !== 'won').map((value) => ({ value, label: stageLabel[value] }))
type Form = { title: string; stage: OpportunityStage; owner: string; value: string; nextAction: string; due: string; lostReason: string }
const form = ref<Form>({ title: '', stage: 'lead', owner: '', value: '', nextAction: '', due: '', lostReason: '' })
// Escolher responsável é só para quem tem escopo de empresa (ADR 0011 H7); o vendedor não vê o seletor.
const canAssign = computed(() => can('opportunity.record.write', 'tenant'))
const owners = useQuery({
  queryKey: ['commercial-owners'],
  enabled: canAssign,
  queryFn: () => call(() => api.GET('/api/v1/commercial/owners')),
})
const ownerOptions = computed(() => (owners.data.value?.items ?? []).map((o) => ({ value: o.membership_id, label: o.display_name })))
const errors = ref<{ title?: string; value?: string; lostReason?: string }>({})
function load(o: Opportunity) {
  form.value = { title: o.title, stage: o.stage, owner: o.owner_membership_id, value: centsToInput(o.estimated_value_cents), nextAction: o.next_action ?? '', due: o.next_action_due ?? '', lostReason: o.lost_reason ?? '' }
}
watch(() => opp.data.value, (o) => o && load(o), { immediate: true })

const save = useMutation({
  mutationFn: ({ o, value }: { o: Opportunity; value: number | null }) =>
    call(() =>
      api.PATCH('/api/v1/opportunities/{opportunityId}', {
        params: { ...params.value, header: store.csrfHeader() },
        body: {
          version: o.version,
          title: form.value.title.trim(),
          stage: form.value.stage,
          owner_membership_id: canAssign.value && form.value.owner ? form.value.owner : o.owner_membership_id,
          estimated_value_cents: value,
          next_action: form.value.nextAction.trim() || null,
          next_action_due: form.value.due || null,
          lost_reason: form.value.stage === 'lost' ? form.value.lostReason.trim() || null : null,
        },
      }),
    ),
  onSuccess: (o) => {
    queryClient.setQueryData(['opportunity', props.id], o)
    void queryClient.invalidateQueries({ queryKey: ['opportunities'] })
    void queryClient.invalidateQueries({ queryKey: ['timeline'] })
  },
})
function submit() {
  const o = opp.data.value
  if (!o) return
  const value = parseMoney(form.value.value)
  errors.value = {
    title: form.value.title.trim() ? undefined : 'Informe um título.',
    value: value === undefined ? 'Valor inválido. Use, por exemplo, 35.000,00.' : undefined,
    lostReason: form.value.stage === 'lost' && !form.value.lostReason.trim() ? 'Informe o motivo da perda.' : undefined,
  }
  if (!errors.value.title && !errors.value.lostReason && value !== undefined) save.mutate({ o, value })
}
</script>

<template>
  <section>
    <RouterLink :to="{ name: 'opportunities' }" class="text-sm text-ink-muted underline">← Oportunidades</RouterLink>
    <p v-if="opp.isPending.value" class="mt-4 text-ink-muted" role="status">Carregando…</p>
    <UiAlert v-else-if="opp.isError.value" tone="danger" class="mt-4">{{ commercialError(opp.error.value, 'Não foi possível carregar a oportunidade.') }}</UiAlert>
    <template v-else-if="opp.data.value">
      <h1 class="mt-2 text-2xl font-semibold tracking-tight text-ink">{{ opp.data.value.title }}</h1>
      <p class="text-[15px] text-ink-muted">
        <RouterLink :to="{ name: 'customer', params: { id: opp.data.value.customer_id } }" class="underline">{{ opp.data.value.customer_name }}</RouterLink>
        · Responsável: {{ opp.data.value.owner_name }} · <span data-testid="opportunity-stage">{{ stageLabel[opp.data.value.stage] }}</span>
      </p>
      <UiAlert v-if="closed" tone="info" class="mt-4">
        Fechada como {{ stageLabel[opp.data.value.stage].toLowerCase() }}<template v-if="opp.data.value.closed_at"> em {{ formatDateTime(opp.data.value.closed_at) }}</template>.
        <template v-if="opp.data.value.lost_reason"> Motivo: {{ opp.data.value.lost_reason }}</template>
        <template v-else> Valor estimado: {{ formatCents(opp.data.value.estimated_value_cents) }}.</template>
      </UiAlert>

      <form v-if="editable" class="mt-6 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate @submit.prevent="submit">
        <div class="grid gap-3 sm:grid-cols-2">
          <UiTextField v-model="form.title" label="Título" maxlength="200" autocomplete="off" :error="errors.title" />
          <UiSelect v-model="form.stage" label="Etapa" :options="stageOptions" />
        </div>
        <UiSelect v-if="canAssign && ownerOptions.length" v-model="form.owner" label="Responsável" :options="ownerOptions" />
        <UiTextField v-if="form.stage === 'lost'" v-model="form.lostReason" label="Motivo da perda" maxlength="500" autocomplete="off" :error="errors.lostReason" />
        <div class="grid gap-3 sm:grid-cols-3">
          <UiTextField v-model="form.value" label="Valor estimado (R$)" inputmode="decimal" autocomplete="off" :error="errors.value" />
          <UiTextField v-model="form.nextAction" label="Próxima ação" maxlength="300" autocomplete="off" />
          <UiTextField v-model="form.due" label="Data da próxima ação" type="date" />
        </div>
        <UiAlert v-if="save.isError.value" tone="danger">{{ commercialError(save.error.value) }}</UiAlert>
        <p v-if="save.isSuccess.value && !save.isPending.value" class="text-sm text-success" role="status">Alterações salvas.</p>
        <UiButton type="submit" class="w-fit" :loading="save.isPending.value">Salvar alterações</UiButton>
      </form>

      <div class="mt-8 grid grid-cols-[minmax(0,1fr)] gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <ProposalsPanel v-if="canWork('proposal.record.read')" :opportunity-id="id" :closed="closed" />
        <TasksPanel :opportunity-id="id" :closed="closed" />
        <DocumentsPanel v-if="canWork('document.file.read')" :opportunity-id="id" />
        <ActivitiesPanel :opportunity-id="id" />
      </div>
    </template>
  </section>
</template>
