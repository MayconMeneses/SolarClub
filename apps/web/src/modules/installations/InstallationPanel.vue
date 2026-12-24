<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { api, call, type Installation, type VisitPeriod } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { formatDate, formatDateTime } from '@/modules/commercial/format'
import { installationError, nextStep, periodLabel, statusLabel } from './labels'

// Instalação do projeto (ADR 0023): estados da §11.3, equipe, agenda e conclusão com checklist ou exceção.
const props = defineProps<{ projectId: string }>()
const { can } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const canWrite = computed(() => can('project.installation.write', 'project'))
const canException = computed(() => can('project.installation.exception', 'tenant'))
const path = computed(() => ({ projectId: props.projectId }))

const list = useQuery({
  queryKey: ['installations', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/installations', { params: { path: path.value } })),
})
const members = useQuery({
  queryKey: ['project-members', () => props.projectId],
  enabled: canWrite,
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/members', { params: { path: path.value } })),
})
const active = computed(() => list.data.value?.items.find((i) => i.status !== 'completed' && i.status !== 'cancelled'))
const history = computed(() => list.data.value?.items.filter((i) => i !== active.value) ?? [])
const candidates = computed(() => {
  const inTeam = new Set(active.value?.team.map((m) => m.membership_id))
  return (members.data.value?.items ?? []).filter((m) => !inTeam.has(m.membership_id))
})

const failure = ref('')
async function refresh() {
  failure.value = ''
  await queryClient.invalidateQueries({ queryKey: ['installations'] })
  await queryClient.invalidateQueries({ queryKey: ['project-checklists'] })
  await queryClient.invalidateQueries({ queryKey: ['agenda'] })
}
function onError(err: unknown) {
  failure.value = installationError(err)
}
const iPath = (i: Installation) => ({ projectId: props.projectId, installationId: i.id })

const plan = useMutation({
  mutationFn: () => call(() => api.POST('/api/v1/projects/{projectId}/installations', { params: { path: path.value, header: store.csrfHeader() } })),
  onSuccess: refresh,
  onError,
})
type Move = { i: Installation; status: Installation['status']; blocked?: string; cancel?: string }
const move = useMutation({
  mutationFn: (m: Move) =>
    call(() =>
      api.PATCH('/api/v1/projects/{projectId}/installations/{installationId}', {
        params: { path: iPath(m.i), header: store.csrfHeader() },
        body: { version: m.i.version, status: m.status, blocked_reason: m.blocked?.trim() || null, cancel_reason: m.cancel?.trim() || null },
      }),
    ),
  onSuccess: async () => {
    blockReason.value = ''
    cancelReason.value = ''
    confirmCancel.value = false
    await refresh()
  },
  onError: (err) => {
    confirmCancel.value = false
    onError(err)
  },
})
const chosen = ref('')
const team = useMutation({
  mutationFn: (v: { i: Installation; member: string; add: boolean }) => {
    const opts = { params: { path: { ...iPath(v.i), membershipId: v.member }, header: store.csrfHeader() } }
    return v.add
      ? call(() => api.PUT('/api/v1/projects/{projectId}/installations/{installationId}/team/{membershipId}', opts))
      : call(() => api.DELETE('/api/v1/projects/{projectId}/installations/{installationId}/team/{membershipId}', opts))
  },
  onSuccess: async () => {
    chosen.value = ''
    await refresh()
  },
  onError,
})
const visitDate = ref('')
const visitPeriod = ref<VisitPeriod>('morning')
const visitNotes = ref('')
const visit = useMutation({
  mutationFn: (i: Installation) =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/installations/{installationId}/visits', {
        params: { path: iPath(i), header: store.csrfHeader() },
        body: { visit_date: visitDate.value, period: visitPeriod.value, notes: visitNotes.value.trim() || null },
      }),
    ),
  onSuccess: async () => {
    visitDate.value = ''
    visitNotes.value = ''
    await refresh()
  },
  onError,
})
const unvisit = useMutation({
  mutationFn: (v: { i: Installation; id: string }) =>
    call(() =>
      api.DELETE('/api/v1/projects/{projectId}/installations/{installationId}/visits/{visitId}', {
        params: { path: { ...iPath(v.i), visitId: v.id }, header: store.csrfHeader() },
      }),
    ),
  onSuccess: refresh,
  onError,
})
const exceptionReason = ref('')
const confirmException = ref(false)
const exception = useMutation({
  mutationFn: (i: Installation) =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/installations/{installationId}/exception', {
        params: { path: iPath(i), header: store.csrfHeader() },
        body: { version: i.version, reason: exceptionReason.value.trim() },
      }),
    ),
  onSuccess: async () => {
    confirmException.value = false
    exceptionReason.value = ''
    await refresh()
  },
  onError: (err) => {
    confirmException.value = false
    onError(err)
  },
})
function askException() {
  if (exceptionReason.value.trim().length < 10) {
    failure.value = 'Explique o motivo da exceção (pelo menos 10 caracteres).'
    return
  }
  confirmException.value = true
}
const blockReason = ref('')
const cancelReason = ref('')
const confirmCancel = ref(false)
function askCancel() {
  if (!cancelReason.value.trim()) {
    failure.value = 'Informe o motivo do cancelamento.'
    return
  }
  confirmCancel.value = true
}
const inputCls = 'h-11 w-full rounded-md border border-border-strong bg-surface px-3 text-[15px] text-ink'
const busy = computed(() => move.isPending.value || team.isPending.value || visit.isPending.value || unvisit.isPending.value)
</script>

<template>
  <section aria-labelledby="installation-title">
    <h2 id="installation-title" class="text-lg font-semibold text-ink">Instalação</h2>
    <p v-if="list.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando instalação…</p>
    <UiAlert v-else-if="list.isError.value" tone="danger" class="mt-2">{{ installationError(list.error.value, 'Não foi possível carregar a instalação.') }}</UiAlert>
    <template v-else>
      <div v-if="!active" class="mt-2 flex flex-wrap items-center gap-3">
        <p class="text-[15px] text-ink-muted">Nenhuma instalação em andamento.</p>
        <UiButton v-if="canWrite" size="sm" :loading="plan.isPending.value" @click="plan.mutate()">Planejar instalação</UiButton>
      </div>
      <div v-else class="mt-2 grid gap-4 rounded-lg border border-border bg-surface p-4" data-testid="installation-active">
        <p class="font-medium text-ink">
          Estado: <span data-testid="installation-status">{{ statusLabel[active.status] }}</span>
          <span class="text-sm font-normal text-ink-muted"> · checklists ligados: {{ active.checklists_completed }} concluído(s), {{ active.checklists_open }} aberto(s)</span>
        </p>
        <p v-if="active.blocked_reason" class="text-[15px] text-ink">Motivo do bloqueio: {{ active.blocked_reason }}</p>
        <p v-if="active.materials_checked_at" class="text-sm text-ink-muted">
          Material conferido em {{ formatDateTime(active.materials_checked_at) }} por {{ active.materials_checked_by_name }}
        </p>

        <div>
          <h3 class="text-sm font-medium text-ink">Equipe</h3>
          <p v-if="active.team.length === 0" class="text-[15px] text-ink-muted">Ninguém na equipe ainda.</p>
          <ul v-else class="mt-1 grid gap-1" data-testid="installation-team">
            <li v-for="m in active.team" :key="m.membership_id" class="flex flex-wrap items-center gap-2 text-[15px] text-ink">
              {{ m.display_name }}
              <UiButton v-if="canWrite" size="sm" variant="secondary" :disabled="busy" :aria-label="`Tirar ${m.display_name} da equipe`" @click="team.mutate({ i: active, member: m.membership_id, add: false })">
                Tirar
              </UiButton>
            </li>
          </ul>
          <UiReveal v-if="canWrite" class="mt-2" label="Adicionar pessoa à equipe">
            <div class="flex flex-wrap items-end gap-2">
              <div class="grid min-w-[14rem] gap-1.5">
                <label for="team-member" class="text-sm font-medium text-ink">Incluir na equipe (pessoas vinculadas ao projeto)</label>
                <select id="team-member" v-model="chosen" :class="inputCls">
                  <option value="">Escolha</option>
                  <option v-for="m in candidates" :key="m.membership_id" :value="m.membership_id">{{ m.display_name }}</option>
                </select>
              </div>
              <UiButton size="sm" variant="secondary" :disabled="!chosen || busy" @click="team.mutate({ i: active, member: chosen, add: true })">Incluir</UiButton>
            </div>
          </UiReveal>
        </div>

        <div>
          <h3 class="text-sm font-medium text-ink">Agenda de campo</h3>
          <p v-if="active.visits.length === 0" class="text-[15px] text-ink-muted">Nenhum dia agendado.</p>
          <ul v-else class="mt-1 grid gap-1" data-testid="installation-visits">
            <li v-for="v in active.visits" :key="v.id" class="flex flex-wrap items-center gap-2 text-[15px] text-ink">
              {{ formatDate(v.visit_date) }} · {{ periodLabel[v.period] }}<template v-if="v.notes"> · {{ v.notes }}</template>
              <UiButton v-if="canWrite" size="sm" variant="secondary" :disabled="busy" :aria-label="`Tirar ${formatDate(v.visit_date)} ${periodLabel[v.period]} da agenda`" @click="unvisit.mutate({ i: active, id: v.id })">
                Tirar
              </UiButton>
            </li>
          </ul>
          <UiReveal v-if="canWrite" class="mt-2" label="Adicionar dia de campo">
            <form class="grid gap-2 sm:grid-cols-[10rem_10rem_minmax(0,1fr)_auto] sm:items-end" novalidate @submit.prevent="visitDate && visit.mutate(active)">
              <UiTextField v-model="visitDate" label="Dia de campo" type="date" />
              <div class="grid gap-1.5">
                <label for="visit-period" class="text-sm font-medium text-ink">Período</label>
                <select id="visit-period" v-model="visitPeriod" :class="inputCls">
                  <option v-for="(label, key) in periodLabel" :key="key" :value="key">{{ label }}</option>
                </select>
              </div>
              <UiTextField v-model="visitNotes" label="Observação (opcional)" maxlength="500" />
              <UiButton type="submit" size="sm" variant="secondary" :disabled="!visitDate" :loading="visit.isPending.value">Agendar dia</UiButton>
            </form>
          </UiReveal>
        </div>

        <div v-if="canWrite" class="grid gap-3">
          <div class="flex flex-wrap gap-2">
            <UiButton v-if="nextStep[active.status]" :disabled="busy" :loading="move.isPending.value" @click="move.mutate({ i: active, status: nextStep[active.status]!.to })">
              {{ nextStep[active.status]!.label }}
            </UiButton>
            <UiButton v-if="active.status === 'in_field' || active.status === 'blocked'" :disabled="busy" :loading="move.isPending.value" @click="move.mutate({ i: active, status: 'completed' })">
              Concluir instalação
            </UiButton>
          </div>
          <form v-if="active.status === 'in_field'" class="flex flex-wrap items-end gap-2" novalidate @submit.prevent="move.mutate({ i: active, status: 'blocked', blocked: blockReason })">
            <div class="min-w-[16rem] flex-1"><UiTextField v-model="blockReason" label="Motivo do bloqueio" maxlength="500" /></div>
            <UiButton type="submit" variant="secondary" size="sm" :disabled="busy">Bloquear</UiButton>
          </form>
          <UiReveal label="Cancelar esta instalação">
            <form class="flex flex-wrap items-end gap-2" novalidate @submit.prevent="askCancel">
              <div class="min-w-[16rem] flex-1"><UiTextField v-model="cancelReason" label="Motivo do cancelamento" maxlength="500" /></div>
              <UiButton type="submit" variant="secondary" size="sm" :disabled="busy">Cancelar instalação</UiButton>
            </form>
          </UiReveal>
        </div>
        <form v-if="canException && (active.status === 'in_field' || active.status === 'blocked')" class="grid gap-2 rounded-md border border-border p-3" novalidate data-testid="installation-exception" @submit.prevent="askException">
          <p class="text-sm text-ink-muted">Exceção autorizada: conclui sem checklist concluído. Fica registrada com o seu nome e o motivo.</p>
          <UiTextArea v-model="exceptionReason" label="Motivo da exceção" maxlength="1000" />
          <div><UiButton type="submit" variant="secondary" size="sm" :disabled="busy">Concluir por exceção</UiButton></div>
        </form>
        <UiAlert v-if="failure" tone="danger">{{ failure }}</UiAlert>
      </div>

      <ul v-if="history.length" class="mt-3 grid gap-2" data-testid="installation-history">
        <li v-for="i in history" :key="i.id" class="rounded-lg border border-border bg-surface px-4 py-3 text-[15px] text-ink">
          {{ statusLabel[i.status] }}
          <template v-if="i.completed_at"> em {{ formatDateTime(i.completed_at) }} por {{ i.completed_by_name }}</template>
          <p v-if="i.exception_reason" class="text-sm text-ink" data-testid="installation-exception-reason">Concluída por exceção: {{ i.exception_reason }}</p>
          <p v-if="i.cancel_reason" class="text-sm text-ink-muted">Motivo: {{ i.cancel_reason }}</p>
        </li>
      </ul>
    </template>

    <UiConfirmDialog
      v-model:open="confirmException"
      title="Concluir a instalação por exceção?"
      description="A instalação fica concluída sem checklist concluído, com o seu nome e o motivo na auditoria. Checklists abertos ligados a ela são cancelados. Isso não pode ser desfeito."
      confirm-label="Concluir por exceção"
      :pending="exception.isPending.value"
      @confirm="active && exception.mutate(active)"
    />
    <UiConfirmDialog
      v-model:open="confirmCancel"
      title="Cancelar esta instalação?"
      description="A instalação e os checklists abertos ligados a ela são cancelados. Isso não pode ser desfeito."
      confirm-label="Cancelar instalação"
      :pending="move.isPending.value"
      @confirm="active && move.mutate({ i: active, status: 'cancelled', cancel: cancelReason })"
    />
  </section>
</template>
