<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from './errors'
import { formatDate } from './format'

// Site/unidade consumidora e vistoria (ADR 0019). O que não foi informado aparece como "não informado", nunca zero.
type Site = components['schemas']['ProjectSite']
type Survey = components['schemas']['SiteSurvey']
type Tariff = components['schemas']['TariffClass']
type Conn = components['schemas']['ConnectionType']
type Roof = components['schemas']['RoofType']
const props = defineProps<{ projectId: string }>()
const { can } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const path = computed(() => ({ projectId: props.projectId }))
const canSite = computed(() => can('project.site.write', 'project'))
const canSurvey = computed(() => can('project.survey.write', 'project'))

const tariffs: { value: Tariff | ''; label: string }[] = [
  { value: '', label: 'Não informada' },
  { value: 'residential', label: 'Residencial' },
  { value: 'commercial', label: 'Comercial' },
  { value: 'industrial', label: 'Industrial' },
  { value: 'rural', label: 'Rural' },
  { value: 'public', label: 'Poder público' },
  { value: 'other', label: 'Outra' },
]
const conns: { value: Conn | ''; label: string }[] = [
  { value: '', label: 'Não informada' },
  { value: 'single_phase', label: 'Monofásica' },
  { value: 'two_phase', label: 'Bifásica' },
  { value: 'three_phase', label: 'Trifásica' },
]
const roofs: { value: Roof | ''; label: string }[] = [
  { value: '', label: 'Escolha' },
  { value: 'ceramic_tile', label: 'Telha cerâmica' },
  { value: 'metal_sheet', label: 'Telha metálica' },
  { value: 'fiber_cement', label: 'Fibrocimento' },
  { value: 'concrete_slab', label: 'Laje' },
  { value: 'ground', label: 'Solo' },
  { value: 'other', label: 'Outro' },
]
const label = (list: { value: string; label: string }[], v: string | null | undefined) => (v ? (list.find((x) => x.value === v)?.label ?? v) : 'não informado')
const orNone = (v: string | number | null | undefined) => (v === null || v === undefined || v === '' ? 'não informado' : String(v))

const site = useQuery({
  queryKey: ['project-site', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/site', { params: { path: path.value } })),
})
const surveys = useQuery({
  queryKey: ['project-surveys', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/surveys', { params: { path: path.value } })),
})

// Site
const editingSite = ref(false)
const sf = reactive<{ label: string; address: string; utility: string; uc: string; tariff: Tariff | ''; conn: Conn | ''; kwh: string }>({
  label: '',
  address: '',
  utility: '',
  uc: '',
  tariff: '',
  conn: '',
  kwh: '',
})
const siteError = ref('')
function startSite(s: Site | null | undefined) {
  Object.assign(sf, {
    label: s?.label ?? '',
    address: s?.address ?? '',
    utility: s?.utility_name ?? '',
    uc: s?.uc_number ?? '',
    tariff: s?.tariff_class ?? '',
    conn: s?.connection_type ?? '',
    kwh: s?.avg_monthly_kwh ? String(s.avg_monthly_kwh) : '',
  })
  siteError.value = ''
  editingSite.value = true
}
const saveSite = useMutation({
  mutationFn: (kwh: number | null) =>
    call(() =>
      api.PUT('/api/v1/projects/{projectId}/site', {
        params: { path: path.value, header: store.csrfHeader() },
        body: {
          version: site.data.value?.site?.version ?? null,
          label: sf.label.trim(),
          address: sf.address.trim() || null,
          utility_name: sf.utility.trim() || null,
          uc_number: sf.uc.trim() || null,
          tariff_class: sf.tariff || null,
          connection_type: sf.conn || null,
          avg_monthly_kwh: kwh,
        },
      }),
    ),
  onSuccess: async () => {
    // Fecha só depois da releitura: antes disso a lista ainda mostra o registro antigo, com os botões ativos.
    await queryClient.invalidateQueries({ queryKey: ['project-site'] })
    editingSite.value = false
  },
})
function submitSite() {
  const kwh = sf.kwh.trim() === '' ? null : Number(sf.kwh)
  siteError.value = !sf.label.trim()
    ? 'Dê um nome ao local (ex.: Casa do cliente).'
    : kwh !== null && (!Number.isInteger(kwh) || kwh < 1)
      ? 'Consumo médio: um número inteiro de kWh, maior que zero, ou deixe em branco.'
      : ''
  if (!siteError.value) saveSite.mutate(kwh)
}

// Vistoria
const scheduleDate = ref('')
const scheduleError = ref('')
const schedule = useMutation({
  mutationFn: () =>
    call(() => api.POST('/api/v1/projects/{projectId}/surveys', { params: { path: path.value, header: store.csrfHeader() }, body: { scheduled_for: scheduleDate.value } })),
  onSuccess: async () => {
    scheduleDate.value = ''
    await Promise.all(['project-surveys', 'agenda'].map((k) => queryClient.invalidateQueries({ queryKey: [k] })))
  },
})
function submitSchedule() {
  scheduleError.value = scheduleDate.value ? '' : 'Escolha a data da vistoria.'
  if (!scheduleError.value) schedule.mutate()
}
const recording = ref<string | null>(null)
const rec = reactive<{ mode: 'done' | 'cancelled'; performed: string; roof: Roof | ''; area: string; shading: string; findings: string; reason: string }>({
  mode: 'done',
  performed: '',
  roof: '',
  area: '',
  shading: '',
  findings: '',
  reason: '',
})
const recError = ref('')
function startRecord(v: Survey) {
  recording.value = v.id
  recError.value = ''
  Object.assign(rec, { mode: 'done', performed: '', roof: '', area: '', shading: '', findings: '', reason: '' })
}
const record = useMutation({
  mutationFn: ({ v, area }: { v: Survey; area: number | null }) =>
    call(() =>
      api.PATCH('/api/v1/projects/{projectId}/surveys/{surveyId}', {
        params: { path: { ...path.value, surveyId: v.id }, header: store.csrfHeader() },
        body: {
          version: v.version,
          status: rec.mode,
          scheduled_for: v.scheduled_for,
          assignee_membership_id: v.assignee_membership_id,
          performed_on: rec.mode === 'done' ? rec.performed || null : null,
          roof_type: rec.mode === 'done' ? rec.roof || null : null,
          usable_area_m2: rec.mode === 'done' ? area : null,
          shading_notes: rec.mode === 'done' ? rec.shading.trim() || null : null,
          findings: rec.mode === 'done' ? rec.findings.trim() || null : null,
          cancel_reason: rec.mode === 'cancelled' ? rec.reason.trim() || null : null,
        },
      }),
    ),
  onSuccess: async () => {
    await Promise.all(['project-surveys', 'agenda'].map((k) => queryClient.invalidateQueries({ queryKey: [k] })))
    recording.value = null
  },
})
function submitRecord(v: Survey) {
  const area = rec.area.trim() === '' ? null : Number(rec.area.replace(',', '.'))
  if (rec.mode === 'cancelled') {
    recError.value = rec.reason.trim() ? '' : 'Informe o motivo do cancelamento.'
  } else {
    recError.value =
      !rec.performed || !rec.roof || !rec.findings.trim()
        ? 'Para registrar a vistoria: data, tipo de telhado e o que foi encontrado.'
        : area !== null && (!Number.isFinite(area) || area <= 0)
          ? 'Área útil: um número maior que zero (ex.: 42,5), ou deixe em branco.'
          : ''
  }
  if (!recError.value) record.mutate({ v, area })
}
const statusLabel: Record<Survey['status'], string> = { scheduled: 'Agendada', done: 'Realizada', cancelled: 'Cancelada' }
</script>

<template>
  <div class="grid grid-cols-[minmax(0,1fr)] gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
    <section aria-labelledby="site-title">
      <h2 id="site-title" class="text-lg font-semibold text-ink">Local e unidade consumidora</h2>
      <p v-if="site.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando…</p>
      <UiAlert v-else-if="site.isError.value" tone="danger" class="mt-2">{{ commercialError(site.error.value, 'Não foi possível carregar o local.') }}</UiAlert>
      <template v-else-if="!editingSite">
        <p v-if="!site.data.value?.site" class="mt-2 text-ink-muted">Local ainda não cadastrado.</p>
        <dl v-else class="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-[15px]" data-testid="site-data">
          <dt class="text-ink-muted">Local</dt>
          <dd class="break-words text-ink">{{ site.data.value.site.label }}</dd>
          <dt class="text-ink-muted">Endereço</dt>
          <dd class="break-words text-ink">
            <a
              v-if="site.data.value.site.address"
              :href="`https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(site.data.value.site.address)}`"
              target="_blank"
              rel="noopener noreferrer"
              class="py-3 underline"
            >{{ site.data.value.site.address }}<span class="sr-only"> (abre o mapa em outra aba)</span></a>
            <template v-else>{{ orNone(null) }}</template>
          </dd>
          <dt class="text-ink-muted">Distribuidora</dt>
          <dd class="break-words text-ink">{{ orNone(site.data.value.site.utility_name) }}</dd>
          <dt class="text-ink-muted">Nº da UC</dt>
          <dd class="break-words text-ink">{{ orNone(site.data.value.site.uc_number) }}</dd>
          <dt class="text-ink-muted">Classe</dt>
          <dd class="text-ink">{{ label(tariffs, site.data.value.site.tariff_class) }}</dd>
          <dt class="text-ink-muted">Ligação</dt>
          <dd class="text-ink">{{ label(conns, site.data.value.site.connection_type) }}</dd>
          <dt class="text-ink-muted">Consumo médio</dt>
          <dd class="text-ink">{{ site.data.value.site.avg_monthly_kwh ? `${site.data.value.site.avg_monthly_kwh} kWh/mês` : 'não informado' }}</dd>
        </dl>
        <UiButton v-if="canSite" size="sm" variant="secondary" class="mt-3" @click="startSite(site.data.value?.site)">
          {{ site.data.value?.site ? 'Editar local' : 'Cadastrar local' }}
        </UiButton>
      </template>
      <form v-else class="mt-2 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate data-testid="site-form" @submit.prevent="submitSite">
        <UiTextField v-model="sf.label" label="Nome do local" maxlength="120" autocomplete="off" />
        <UiTextField v-model="sf.address" label="Endereço da instalação (opcional)" maxlength="300" autocomplete="off" />
        <div class="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <UiTextField v-model="sf.utility" label="Distribuidora (opcional)" maxlength="120" autocomplete="off" />
          <UiTextField v-model="sf.uc" label="Nº da unidade consumidora (opcional)" maxlength="40" autocomplete="off" />
          <UiSelect v-model="sf.tariff" label="Classe" :options="tariffs" />
          <UiSelect v-model="sf.conn" label="Ligação" :options="conns" />
          <UiTextField v-model="sf.kwh" label="Consumo médio em kWh/mês (opcional)" inputmode="numeric" autocomplete="off" />
        </div>
        <UiAlert v-if="siteError" tone="danger">{{ siteError }}</UiAlert>
        <UiAlert v-else-if="saveSite.isError.value" tone="danger">{{ commercialError(saveSite.error.value) }}</UiAlert>
        <div class="flex flex-wrap gap-2">
          <UiButton type="submit" size="sm" :loading="saveSite.isPending.value">Salvar local</UiButton>
          <UiButton type="button" size="sm" variant="secondary" @click="editingSite = false">Cancelar</UiButton>
        </div>
      </form>
    </section>

    <section id="vistoria" class="scroll-mt-4" aria-labelledby="survey-title">
      <h2 id="survey-title" class="text-lg font-semibold text-ink">Vistoria</h2>
      <p v-if="surveys.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando…</p>
      <UiAlert v-else-if="surveys.isError.value" tone="danger" class="mt-2">{{ commercialError(surveys.error.value, 'Não foi possível carregar as vistorias.') }}</UiAlert>
      <p v-else-if="surveys.data.value?.items.length === 0" class="mt-2 text-ink-muted">Nenhuma vistoria.</p>
      <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="surveys-list">
        <li v-for="v in surveys.data.value?.items" :key="v.id" class="px-4 py-3">
          <div class="flex flex-col gap-2 sm:flex-row sm:items-start sm:gap-4">
            <span class="min-w-0 flex-1">
              <span class="block text-ink">{{ statusLabel[v.status] }} · {{ formatDate(v.performed_on ?? v.scheduled_for) }}</span>
              <span class="block text-sm text-ink-muted">{{ v.assignee_name }}<template v-if="v.roof_type"> · {{ label(roofs, v.roof_type) }}</template><template v-if="v.usable_area_m2"> · {{ String(v.usable_area_m2).replace('.', ',') }} m² úteis</template></span>
              <span v-if="v.findings" class="block break-words text-sm text-ink">{{ v.findings }}</span>
              <span v-if="v.shading_notes" class="block break-words text-sm text-ink-muted">Sombreamento: {{ v.shading_notes }}</span>
              <span v-if="v.cancel_reason" class="block break-words text-sm text-ink-muted">Motivo: {{ v.cancel_reason }}</span>
            </span>
            <UiButton v-if="canSurvey && v.status === 'scheduled' && recording !== v.id" size="sm" variant="secondary" class="w-fit" :aria-label="`Registrar vistoria de ${formatDate(v.scheduled_for)}`" @click="startRecord(v)">
              Registrar
            </UiButton>
          </div>
          <form v-if="recording === v.id" class="mt-3 grid gap-3" novalidate data-testid="survey-form" @submit.prevent="submitRecord(v)">
            <UiSelect v-model="rec.mode" label="Resultado" :options="[{ value: 'done', label: 'Realizada' }, { value: 'cancelled', label: 'Cancelada' }]" />
            <template v-if="rec.mode === 'done'">
              <div class="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                <UiTextField v-model="rec.performed" label="Data da vistoria" type="date" />
                <UiSelect v-model="rec.roof" label="Tipo de telhado" :options="roofs" />
                <UiTextField v-model="rec.area" label="Área útil em m² (opcional)" inputmode="decimal" autocomplete="off" />
                <UiTextField v-model="rec.shading" label="Sombreamento (opcional)" maxlength="1000" autocomplete="off" />
              </div>
              <UiTextArea v-model="rec.findings" label="O que foi encontrado" maxlength="2000" />
            </template>
            <UiTextField v-else v-model="rec.reason" label="Motivo do cancelamento" maxlength="300" autocomplete="off" />
            <UiAlert v-if="recError" tone="danger">{{ recError }}</UiAlert>
            <UiAlert v-else-if="record.isError.value" tone="danger">{{ commercialError(record.error.value) }}</UiAlert>
            <div class="flex flex-wrap gap-2">
              <UiButton type="submit" size="sm" :loading="record.isPending.value">Salvar vistoria</UiButton>
              <UiButton type="button" size="sm" variant="secondary" @click="recording = null">Cancelar</UiButton>
            </div>
          </form>
        </li>
      </ul>
      <form v-if="canSurvey" class="mt-3 flex flex-wrap items-end gap-3" novalidate data-testid="survey-schedule" @submit.prevent="submitSchedule">
        <UiTextField v-model="scheduleDate" label="Agendar vistoria para" type="date" class="w-48" :error="scheduleError" />
        <UiButton type="submit" size="sm" variant="secondary" :loading="schedule.isPending.value">Agendar</UiButton>
      </form>
      <UiAlert v-if="schedule.isError.value" tone="danger" class="mt-2">{{ commercialError(schedule.error.value) }}</UiAlert>
    </section>
  </div>
</template>
