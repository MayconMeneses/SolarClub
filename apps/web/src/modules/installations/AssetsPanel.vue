<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { api, ApiError, call, type Asset, type AssetKind } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from '@/modules/commercial/errors'
import { formatDateTime } from '@/modules/commercial/format'
import { assetKindLabel as kindLabel } from './assetKinds'

// Equipamentos com número de série (ADR 0024): o serial não muda; trocar guarda o anterior; anular exige motivo.
const props = defineProps<{ projectId: string }>()
const { can } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const canWrite = computed(() => can('project.asset.write', 'project'))
const path = computed(() => ({ projectId: props.projectId }))

const statusLabel: Record<Asset['status'], string> = { installed: 'Instalado', replaced: 'Substituído', voided: 'Anulado' }
const eventLabel: Record<Asset['events'][number]['kind'], string> = {
  registered: 'Registrado',
  replaced: 'Substituído',
  replacement: 'Entrou no lugar de outro',
  voided: 'Anulado',
}

const assets = useQuery({
  queryKey: ['project-assets', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/assets', { params: { path: path.value } })),
})
const installed = computed(() => assets.data.value?.items.filter((a) => a.status === 'installed') ?? [])
const history = computed(() => assets.data.value?.items.filter((a) => a.status !== 'installed') ?? [])
const serialOf = (id: string | null) => assets.data.value?.items.find((a) => a.id === id)?.serial ?? ''

function assetError(err: unknown): string {
  if (err instanceof ApiError && err.code === 'serial_in_use') return 'Este número de série já está registrado como instalado. Confira o número.'
  if (err instanceof ApiError && err.code === 'asset_closed') return 'Este equipamento já foi substituído ou anulado.'
  if (err instanceof ApiError && err.status === 422 && err.field === 'reason') return 'Informe o motivo.'
  return commercialError(err)
}
const failure = ref('')
async function refresh() {
  failure.value = ''
  await queryClient.invalidateQueries({ queryKey: ['project-assets'] })
}

const form = reactive<{ kind: AssetKind; manufacturer: string; model: string; serial: string }>({ kind: 'inverter', manufacturer: '', model: '', serial: '' })
const register = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/assets', {
        params: { path: path.value, header: store.csrfHeader() },
        body: { kind: form.kind, manufacturer: form.manufacturer.trim(), model: form.model.trim(), serial: form.serial.trim(), installation_id: null },
      }),
    ),
  onSuccess: async () => {
    form.serial = ''
    await refresh()
  },
  onError: (err) => (failure.value = assetError(err)),
})
function submit() {
  if (!form.manufacturer.trim() || !form.model.trim() || !form.serial.trim()) {
    failure.value = 'Informe fabricante, modelo e número de série.'
    return
  }
  register.mutate()
}

// Troca: abre o formulário no equipamento escolhido.
const replacing = ref<Asset | null>(null)
const rep = reactive({ reason: '', manufacturer: '', model: '', serial: '' })
function startReplace(a: Asset) {
  replacing.value = a
  Object.assign(rep, { reason: '', manufacturer: a.manufacturer, model: a.model, serial: '' })
}
const replace = useMutation({
  mutationFn: (a: Asset) =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/assets/{assetId}/replace', {
        params: { path: { projectId: props.projectId, assetId: a.id }, header: store.csrfHeader() },
        body: { version: a.version, reason: rep.reason.trim(), manufacturer: rep.manufacturer.trim(), model: rep.model.trim(), serial: rep.serial.trim() },
      }),
    ),
  onSuccess: async (_, a) => {
    // Fecha só depois da releitura: antes disso a lista ainda mostra o registro antigo, com os botões ativos.
    await refresh()
    if (replacing.value?.id === a.id) replacing.value = null
  },
  onError: (err) => (failure.value = assetError(err)),
})
function submitReplace() {
  if (!replacing.value) return
  if (!rep.reason.trim() || !rep.manufacturer.trim() || !rep.model.trim() || !rep.serial.trim()) {
    failure.value = 'Informe o motivo da troca e os dados do equipamento novo.'
    return
  }
  replace.mutate(replacing.value)
}

const voiding = ref<Asset | null>(null)
const voidReason = ref('')
const voidAsset = useMutation({
  mutationFn: (a: Asset) =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/assets/{assetId}/void', {
        params: { path: { projectId: props.projectId, assetId: a.id }, header: store.csrfHeader() },
        body: { version: a.version, reason: voidReason.value.trim() },
      }),
    ),
  onSuccess: async () => {
    await refresh()
    voiding.value = null
    voidReason.value = ''
  },
  onError: (err) => {
    voiding.value = null
    failure.value = assetError(err)
  },
})
function askVoid(a: Asset) {
  if (!voidReason.value.trim()) {
    failure.value = 'Escreva o motivo da anulação no campo "Motivo para anular".'
    return
  }
  voiding.value = a
}
const inputCls = 'h-11 w-full rounded-md border border-border-strong bg-surface px-3 text-[15px] text-ink'
</script>

<template>
  <section aria-labelledby="assets-title">
    <h2 id="assets-title" class="text-lg font-semibold text-ink">Equipamentos</h2>
    <p class="text-sm text-ink-muted">O número de série registrado não muda. Trocar um equipamento guarda o anterior no histórico.</p>
    <p v-if="assets.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando equipamentos…</p>
    <UiAlert v-else-if="assets.isError.value" tone="danger" class="mt-2">{{ commercialError(assets.error.value, 'Não foi possível carregar os equipamentos.') }}</UiAlert>
    <template v-else>
      <p v-if="installed.length === 0" class="mt-2 text-[15px] text-ink-muted">Nenhum equipamento registrado.</p>
      <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="assets-installed">
        <li v-for="a in installed" :key="a.id" class="grid gap-2 px-4 py-3">
          <p class="text-[15px] text-ink">
            <span class="font-medium">{{ kindLabel[a.kind] }}</span> · {{ a.manufacturer }} {{ a.model }} · nº de série
            <span class="font-mono">{{ a.serial }}</span>
            <span v-if="a.replaces_asset_id" class="text-sm text-ink-muted"> (no lugar de {{ serialOf(a.replaces_asset_id) }})</span>
          </p>
          <div v-if="canWrite && replacing?.id !== a.id" class="flex flex-wrap gap-2">
            <UiButton size="sm" variant="secondary" :aria-label="`Substituir ${a.serial}`" @click="startReplace(a)">Substituir</UiButton>
            <UiButton size="sm" variant="secondary" :aria-label="`Anular registro ${a.serial}`" @click="askVoid(a)">Anular registro</UiButton>
          </div>
          <form v-if="replacing?.id === a.id" class="grid gap-2 sm:grid-cols-2" novalidate :data-testid="`replace-${a.serial}`" @submit.prevent="submitReplace">
            <UiTextField v-model="rep.reason" label="Motivo da troca" maxlength="500" />
            <UiTextField v-model="rep.serial" label="Nº de série do novo" maxlength="80" autocomplete="off" />
            <UiTextField v-model="rep.manufacturer" label="Fabricante do novo" maxlength="120" />
            <UiTextField v-model="rep.model" label="Modelo do novo" maxlength="120" />
            <div class="flex flex-wrap gap-2 sm:col-span-2">
              <UiButton type="submit" size="sm" :loading="replace.isPending.value">Registrar troca</UiButton>
              <UiButton size="sm" variant="secondary" @click="replacing = null">Desistir</UiButton>
            </div>
          </form>
        </li>
      </ul>
      <div v-if="canWrite && installed.length" class="mt-2 max-w-md">
        <UiTextField v-model="voidReason" label="Motivo para anular" maxlength="500" hint="Use para registro feito por engano. O registro continua guardado." />
      </div>

      <UiReveal v-if="canWrite" class="mt-4" label="Adicionar equipamento">
        <form class="grid gap-3 rounded-lg border border-border bg-surface p-4 sm:grid-cols-[10rem_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-end" novalidate data-testid="asset-form" @submit.prevent="submit">
          <div class="grid gap-1.5">
            <label for="asset-kind" class="text-sm font-medium text-ink">Tipo</label>
            <select id="asset-kind" v-model="form.kind" :class="inputCls">
              <option v-for="(label, key) in kindLabel" :key="key" :value="key">{{ label }}</option>
            </select>
          </div>
          <UiTextField v-model="form.manufacturer" label="Fabricante" maxlength="120" />
          <UiTextField v-model="form.model" label="Modelo" maxlength="120" />
          <UiTextField v-model="form.serial" label="Nº de série" maxlength="80" autocomplete="off" />
          <UiButton type="submit" :loading="register.isPending.value">Registrar</UiButton>
        </form>
      </UiReveal>
      <UiAlert v-if="failure" tone="danger" class="mt-3">{{ failure }}</UiAlert>

      <details v-if="history.length" class="mt-4" data-testid="assets-history">
        <summary class="cursor-pointer text-[15px] font-medium text-ink">Histórico ({{ history.length }})</summary>
        <ul class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface">
          <li v-for="a in history" :key="a.id" class="px-4 py-3 text-[15px] text-ink">
            {{ kindLabel[a.kind] }} · {{ a.manufacturer }} {{ a.model }} · <span class="font-mono">{{ a.serial }}</span> · {{ statusLabel[a.status] }}
            <template v-if="a.replaced_by_asset_id"> por <span class="font-mono">{{ serialOf(a.replaced_by_asset_id) }}</span></template>
            <p v-if="a.closed_reason" class="text-sm text-ink-muted">Motivo: {{ a.closed_reason }}</p>
            <ul class="mt-1 text-xs text-ink-muted">
              <li v-for="(e, i) in a.events" :key="i">{{ eventLabel[e.kind] }} por {{ e.actor_name }} em {{ formatDateTime(e.occurred_at) }}</li>
            </ul>
          </li>
        </ul>
      </details>
    </template>

    <UiConfirmDialog
      :open="voiding !== null"
      title="Anular este registro?"
      :description="`O registro ${voiding?.serial ?? ''} fica guardado como anulado, com o motivo. Isso não pode ser desfeito.`"
      confirm-label="Anular registro"
      :pending="voidAsset.isPending.value"
      @update:open="(v: boolean) => { if (!v) voiding = null }"
      @confirm="voiding && voidAsset.mutate(voiding)"
    />
  </section>
</template>
