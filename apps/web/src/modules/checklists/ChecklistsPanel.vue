<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { api, ApiError, call, type ProjectChecklist, type ProjectChecklistItem } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import { useHashTarget } from '@/shared/hashTarget'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import { formatDate, formatDateTime } from '@/modules/commercial/format'
import { checklistError } from './labels'

// Checklists do projeto (ADR 0022): versão fixada ao aplicar; respostas com autor e data; concluído é definitivo.
const props = defineProps<{ projectId: string }>()
const { can } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const canWrite = computed(() => can('project.checklist.write', 'project'))
const path = computed(() => ({ projectId: props.projectId }))

const checklists = useQuery({
  queryKey: ['project-checklists', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/checklists', { params: { path: path.value } })),
})
const { go } = useHashTarget(() => checklists.data.value)
const options = useQuery({
  queryKey: ['project-checklist-options', () => props.projectId],
  enabled: canWrite,
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/checklist-templates', { params: { path: path.value } })),
})
const surveys = useQuery({
  queryKey: ['project-surveys', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/surveys', { params: { path: path.value } })),
})
// Mesma chave do painel de documentos: só fotos do local já verificadas valem como evidência.
const docs = useQuery({
  queryKey: ['documents', () => props.projectId],
  enabled: computed(() => canWrite.value && (can('document.file.read', 'self') || can('project.site_photo.write', 'project'))),
  retry: false,
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/documents', { params: { path: path.value } })),
})
const photos = computed(() => (docs.data.value?.items ?? []).filter((d) => d.kind === 'site_photo' && d.status === 'verified'))
const installations = useQuery({
  queryKey: ['installations', () => props.projectId],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}/installations', { params: { path: path.value } })),
})
const activeInstallation = computed(() => installations.data.value?.items.find((i) => i.status !== 'completed' && i.status !== 'cancelled'))
const scheduled = computed(() => (surveys.data.value?.items ?? []).filter((s) => s.status === 'scheduled'))
const surveyLabel = (id: string | null) => {
  const s = surveys.data.value?.items.find((x) => x.id === id)
  return s ? `vistoria de ${formatDate(s.scheduled_for)}` : ''
}
const statusLabel: Record<ProjectChecklist['status'], string> = { open: 'Aberto', completed: 'Concluído', cancelled: 'Cancelado' }

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['project-checklists'] })
}

const templateId = ref('')
const surveyId = ref('')
const installationId = ref('')
const apply = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/checklists', {
        params: { path: path.value, header: store.csrfHeader() },
        body: { template_id: templateId.value, survey_id: surveyId.value || null, installation_id: installationId.value || null },
      }),
    ),
  onSuccess: async () => {
    templateId.value = ''
    surveyId.value = ''
    installationId.value = ''
    await refresh()
    await queryClient.invalidateQueries({ queryKey: ['installations'] })
  },
})

// Rascunho local do texto por item; o resto salva na hora.
const texts = reactive<Record<string, string>>({})
const failed = ref<{ id: string; message: string } | null>(null)
type Answer = { checked: boolean | null; text_value: string | null; document_id: string | null }
const answer = useMutation({
  mutationFn: (v: { c: ProjectChecklist; item: ProjectChecklistItem; a: Answer }) =>
    call(() =>
      api.PUT('/api/v1/projects/{projectId}/checklists/{checklistId}/items/{itemId}', {
        params: { path: { projectId: props.projectId, checklistId: v.c.id, itemId: v.item.item_id }, header: store.csrfHeader() },
        body: { version: v.c.version, ...v.a },
      }),
    ),
  onSuccess: async (_, v) => {
    failed.value = null
    delete texts[v.item.item_id]
    await refresh()
  },
  onError: async (err, v) => {
    failed.value = { id: v.c.id, message: checklistError(err) }
    await refresh()
  },
})
const none: Answer = { checked: null, text_value: null, document_id: null }
function saveText(c: ProjectChecklist, item: ProjectChecklistItem) {
  const t = (texts[item.item_id] ?? item.text_value ?? '').trim()
  answer.mutate({ c, item, a: { ...none, text_value: t || null } })
}

const completing = ref<ProjectChecklist | null>(null)
const complete = useMutation({
  mutationFn: (c: ProjectChecklist) =>
    call(() =>
      api.POST('/api/v1/projects/{projectId}/checklists/{checklistId}/complete', {
        params: { path: { projectId: props.projectId, checklistId: c.id }, header: store.csrfHeader() },
        body: { version: c.version },
      }),
    ),
  onSuccess: async () => {
    completing.value = null
    failed.value = null
    await refresh()
    await queryClient.invalidateQueries({ queryKey: ['project-surveys'] })
  },
  onError: (err, c) => {
    completing.value = null
    failed.value = { id: c.id, message: checklistError(err) }
  },
})
const optionsForbidden = computed(() => options.error.value instanceof ApiError && options.error.value.status === 403)
const inputCls = 'h-11 w-full rounded-md border border-border-strong bg-surface px-3 text-[15px] text-ink'
</script>

<template>
  <section aria-labelledby="checklists-title">
    <h2 id="checklists-title" class="text-lg font-semibold text-ink">Checklists</h2>
    <p class="text-sm text-ink-muted">Modelos escritos e aprovados pela empresa. A versão fica fixada quando o checklist é aplicado.</p>
    <p v-if="checklists.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando checklists…</p>
    <UiAlert v-else-if="checklists.isError.value" tone="danger" class="mt-2">{{ checklistError(checklists.error.value, 'Não foi possível carregar os checklists.') }}</UiAlert>
    <p v-else-if="(checklists.data.value?.items.length ?? 0) === 0" class="mt-2 text-[15px] text-ink-muted">Nenhum checklist neste projeto.</p>
    <ul v-else class="mt-2 grid gap-4" data-testid="checklists-list">
      <li v-for="c in checklists.data.value?.items" :key="c.id" class="rounded-lg border border-border bg-surface p-4" :data-testid="`checklist-${c.status}`">
        <p class="font-medium text-ink">{{ c.template_name }} · versão {{ c.version_number }} · {{ statusLabel[c.status] }}</p>
        <p class="text-sm text-ink-muted">
          <template v-if="c.survey_id">Ligado à {{ surveyLabel(c.survey_id) }}. </template>
          <template v-if="c.installation_id">Ligado à instalação. </template>
          <template v-if="c.closed_at">{{ c.status === 'completed' ? 'Concluído' : 'Cancelado' }} em {{ formatDateTime(c.closed_at) }}<template v-if="c.closed_by_name"> por {{ c.closed_by_name }}</template>.</template>
        </p>
        <ol class="mt-3 divide-y divide-border">
          <li v-for="it in c.items" :key="it.item_id" class="grid gap-2 py-3">
            <p class="text-[15px] text-ink">
              {{ it.position }}. {{ it.label }}
              <span class="text-sm text-ink-muted">{{ it.required ? '(obrigatório)' : '(opcional)' }}</span>
            </p>
            <p v-if="it.help_text" class="text-sm text-ink-muted">{{ it.help_text }}</p>
            <template v-if="c.status === 'open' && canWrite">
              <label v-if="it.kind === 'check'" class="inline-flex min-h-11 items-center gap-2 text-[15px] text-ink">
                <input
                  type="checkbox"
                  class="size-5"
                  :checked="it.checked === true"
                  :disabled="answer.isPending.value"
                  @change="answer.mutate({ c, item: it, a: { ...none, checked: ($event.target as HTMLInputElement).checked } })"
                />
                Feito: {{ it.label }}
              </label>
              <div v-else-if="it.kind === 'text'" class="flex flex-wrap items-end gap-2">
                <div class="grid min-w-0 flex-1 gap-1.5">
                  <label :for="`ck-text-${it.item_id}`" class="text-sm font-medium text-ink">Resposta: {{ it.label }}</label>
                  <textarea
                    :id="`ck-text-${it.item_id}`"
                    :value="texts[it.item_id] ?? it.text_value ?? ''"
                    rows="2"
                    maxlength="2000"
                    class="w-full rounded-md border border-border-strong bg-surface px-3 py-2 text-[15px] text-ink"
                    @input="texts[it.item_id] = ($event.target as HTMLTextAreaElement).value"
                  />
                </div>
                <UiButton size="sm" variant="secondary" :loading="answer.isPending.value" @click="saveText(c, it)">Salvar resposta</UiButton>
              </div>
              <div v-else class="grid gap-1.5">
                <label :for="`ck-photo-${it.item_id}`" class="text-sm font-medium text-ink">Foto verificada: {{ it.label }}</label>
                <select
                  :id="`ck-photo-${it.item_id}`"
                  :class="inputCls"
                  :value="it.document_id ?? ''"
                  :disabled="answer.isPending.value"
                  @change="answer.mutate({ c, item: it, a: { ...none, document_id: ($event.target as HTMLSelectElement).value || null } })"
                >
                  <option value="">Sem foto</option>
                  <option v-for="d in photos" :key="d.id" :value="d.id">{{ d.original_name }}</option>
                </select>
                <p v-if="photos.length === 0" class="text-sm text-ink-muted">Nenhuma foto do local verificada ainda. Envie a foto em <RouterLink :to="{ hash: '#documentos' }" class="underline" @click="go('documentos')">Documentos</RouterLink>.</p>
              </div>
            </template>
            <p v-else class="text-sm text-ink">
              <template v-if="it.kind === 'check'">{{ it.checked === true ? 'Feito' : it.checked === false ? 'Não feito' : 'Sem resposta' }}</template>
              <template v-else-if="it.kind === 'text'">{{ it.text_value ?? 'Sem resposta' }}</template>
              <template v-else>{{ it.document_name ?? 'Sem foto' }}</template>
            </p>
            <p v-if="it.answered_at" class="text-xs text-ink-muted">Respondido por {{ it.answered_by_name }} em {{ formatDateTime(it.answered_at) }}</p>
          </li>
        </ol>
        <UiAlert v-if="failed?.id === c.id" tone="danger" class="mt-2">{{ failed.message }}</UiAlert>
        <UiButton v-if="c.status === 'open' && canWrite" class="mt-3" :disabled="answer.isPending.value" :loading="complete.isPending.value" @click="completing = c">Concluir checklist</UiButton>
      </li>
    </ul>

    <UiReveal v-if="canWrite && !optionsForbidden" class="mt-4" label="Novo checklist">
      <form
        class="grid gap-3 rounded-lg border border-border bg-surface p-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-end"
        novalidate
        data-testid="checklist-apply"
        @submit.prevent="templateId && apply.mutate()"
      >
        <div class="grid gap-1.5">
          <label for="ck-template" class="text-sm font-medium text-ink">Modelo de checklist</label>
          <select id="ck-template" v-model="templateId" :class="inputCls">
            <option value="">Escolha um modelo</option>
            <option v-for="o in options.data.value?.items ?? []" :key="o.template_id" :value="o.template_id">{{ o.name }} (versão {{ o.version_number }})</option>
          </select>
        </div>
        <div class="grid gap-1.5">
          <label for="ck-survey" class="text-sm font-medium text-ink">Ligar à vistoria (opcional)</label>
          <select id="ck-survey" v-model="surveyId" :class="inputCls">
            <option value="">Sem vistoria</option>
            <option v-for="s in scheduled" :key="s.id" :value="s.id">Vistoria de {{ formatDate(s.scheduled_for) }}</option>
          </select>
        </div>
        <div class="grid gap-1.5">
          <label for="ck-installation" class="text-sm font-medium text-ink">Ligar à instalação (opcional)</label>
          <select id="ck-installation" v-model="installationId" :class="inputCls">
            <option value="">Sem instalação</option>
            <option v-if="activeInstallation" :value="activeInstallation.id">Instalação em andamento</option>
          </select>
        </div>
        <UiButton type="submit" :disabled="!templateId" :loading="apply.isPending.value">Aplicar checklist</UiButton>
        <p v-if="options.data.value && options.data.value.items.length === 0" class="text-sm text-ink-muted sm:col-span-4">
          Nenhum modelo publicado. A administração da empresa publica modelos em Checklists.
        </p>
        <UiAlert v-if="apply.isError.value" tone="danger" class="sm:col-span-4">{{ checklistError(apply.error.value) }}</UiAlert>
      </form>
    </UiReveal>

    <UiConfirmDialog
      :open="completing !== null"
      title="Concluir este checklist?"
      description="Depois de concluído, as respostas não podem mais ser alteradas."
      confirm-label="Concluir checklist"
      :pending="complete.isPending.value"
      @update:open="(v: boolean) => { if (!v) completing = null }"
      @confirm="completing && complete.mutate(completing)"
    />
  </section>
</template>
