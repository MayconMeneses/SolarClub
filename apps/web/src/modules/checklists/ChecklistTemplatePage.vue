<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { api, call } from '@/shared/api/client'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { formatDateTime } from '@/modules/commercial/format'
import ChecklistDraftEditor from './ChecklistDraftEditor.vue'
import ContentNotice from './ContentNotice.vue'
import { checklistError, kindLabel } from './labels'

const props = defineProps<{ id: string }>()
const store = useSessionStore()
const queryClient = useQueryClient()
const template = useQuery({
  queryKey: ['checklist-template', () => props.id],
  queryFn: () => call(() => api.GET('/api/v1/checklist-templates/{templateId}', { params: { path: { templateId: props.id } } })),
})
const versions = computed(() => template.data.value?.versions ?? [])
const picked = ref<number | null>(null)
const number = computed(() => picked.value ?? versions.value[0]?.number ?? 1)
const hasDraft = computed(() => versions.value.some((v) => v.status === 'draft'))
const version = useQuery({
  queryKey: ['checklist-version', () => props.id, number],
  enabled: computed(() => versions.value.length > 0),
  queryFn: () =>
    call(() => api.GET('/api/v1/checklist-templates/{templateId}/versions/{number}', { params: { path: { templateId: props.id, number: number.value } } })),
})

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['checklist-template'] })
  await queryClient.invalidateQueries({ queryKey: ['checklist-version'] })
  await queryClient.invalidateQueries({ queryKey: ['checklist-templates'] })
}
const newVersion = useMutation({
  mutationFn: () =>
    call(() => api.POST('/api/v1/checklist-templates/{templateId}/versions', { params: { path: { templateId: props.id }, header: store.csrfHeader() } })),
  onSuccess: async (v) => {
    picked.value = v.number
    await refresh()
  },
})

const name = ref('')
watch(() => template.data.value?.name, (n) => (name.value = n ?? ''), { immediate: true })
const confirmArchive = ref(false)
const update = useMutation({
  mutationFn: (archived: boolean) => {
    const t = template.data.value
    if (!t) throw new Error('modelo não carregado')
    return call(() =>
      api.PATCH('/api/v1/checklist-templates/{templateId}', {
        params: { path: { templateId: props.id }, header: store.csrfHeader() },
        body: { version: t.version, name: name.value.trim(), archived },
      }),
    )
  },
  onSuccess: async () => {
    confirmArchive.value = false
    await refresh()
  },
  onError: () => (confirmArchive.value = false),
})
const nameError = ref('')
function rename() {
  nameError.value = name.value.trim() ? '' : 'Informe o nome do modelo.'
  if (!nameError.value) update.mutate(template.data.value?.archived ?? false)
}
</script>

<template>
  <section>
    <RouterLink :to="{ name: 'checklist-templates' }" class="text-sm text-ink-muted underline">← Modelos de checklist</RouterLink>
    <p v-if="template.isPending.value" class="mt-4 text-ink-muted" role="status">Carregando…</p>
    <UiAlert v-else-if="template.isError.value" tone="danger" class="mt-4">{{ checklistError(template.error.value, 'Não foi possível carregar o modelo.') }}</UiAlert>
    <template v-else-if="template.data.value">
      <h1 class="mt-2 text-2xl font-semibold tracking-tight text-ink">{{ template.data.value.name }}</h1>
      <p v-if="template.data.value.archived" class="text-[15px] text-ink-muted" data-testid="template-archived">Arquivado: não pode ser usado em projetos novos.</p>
      <ContentNotice class="mt-4" />

      <form class="mt-6 grid gap-3 sm:grid-cols-[minmax(0,1fr)_auto_auto] sm:items-end" novalidate @submit.prevent="rename">
        <UiTextField v-model="name" label="Nome do modelo" maxlength="120" autocomplete="off" :error="nameError" />
        <UiButton type="submit" variant="secondary" :loading="update.isPending.value && !confirmArchive">Salvar nome</UiButton>
        <UiButton v-if="template.data.value.archived" variant="secondary" :loading="update.isPending.value" @click="update.mutate(false)">Reativar modelo</UiButton>
        <UiButton v-else variant="secondary" @click="confirmArchive = true">Arquivar modelo</UiButton>
      </form>
      <UiAlert v-if="update.isError.value" tone="danger" class="mt-3">{{ checklistError(update.error.value) }}</UiAlert>

      <div class="mt-6 flex flex-wrap items-center gap-2" role="group" aria-label="Versões">
        <UiButton
          v-for="v in versions"
          :key="v.number"
          size="sm"
          :variant="v.number === number ? 'primary' : 'secondary'"
          :aria-pressed="v.number === number"
          @click="picked = v.number"
        >
          Versão {{ v.number }} · {{ v.status === 'draft' ? 'Rascunho' : 'Publicada' }} · {{ v.item_count }} {{ v.item_count === 1 ? 'item' : 'itens' }}
        </UiButton>
        <UiButton v-if="!hasDraft && !template.data.value.archived" size="sm" variant="secondary" :loading="newVersion.isPending.value" @click="newVersion.mutate()">
          Criar versão nova
        </UiButton>
      </div>
      <UiAlert v-if="newVersion.isError.value" tone="danger" class="mt-4">{{ checklistError(newVersion.error.value) }}</UiAlert>

      <p v-if="version.isPending.value" class="mt-6 text-ink-muted" role="status">Carregando versão…</p>
      <template v-else-if="version.data.value">
        <ChecklistDraftEditor v-if="version.data.value.status === 'draft'" :key="`${number}-${version.data.value.revision}`" :template-id="id" :version="version.data.value" @changed="refresh" />
        <div v-else class="mt-6 grid gap-4" data-testid="published-version">
          <p class="text-[15px] text-ink-muted">
            Versão {{ version.data.value.number }} · Publicada
            <template v-if="version.data.value.published_at"> em {{ formatDateTime(version.data.value.published_at) }}</template>
            <template v-if="version.data.value.published_by_name"> por {{ version.data.value.published_by_name }}</template>
            (não muda mais)
          </p>
          <ol class="divide-y divide-border rounded-lg border border-border bg-surface">
            <li v-for="it in version.data.value.items" :key="it.id" class="px-4 py-3">
              <p class="font-medium text-ink">{{ it.position }}. {{ it.label }}</p>
              <p class="text-sm text-ink-muted">{{ kindLabel[it.kind] }} · {{ it.required ? 'Obrigatório' : 'Opcional' }}</p>
              <p v-if="it.help_text" class="mt-1 text-sm text-ink">{{ it.help_text }}</p>
            </li>
          </ol>
          <div>
            <h2 class="text-sm font-medium text-ink">Origem dos requisitos</h2>
            <p class="mt-1 whitespace-pre-line text-[15px] text-ink">{{ version.data.value.requirements_source }}</p>
          </div>
        </div>
      </template>
    </template>

    <UiConfirmDialog
      v-model:open="confirmArchive"
      title="Arquivar este modelo?"
      description="O modelo deixa de ser usado em projetos novos. As versões publicadas continuam guardadas, e você pode reativar depois."
      confirm-label="Arquivar modelo"
      :pending="update.isPending.value"
      @confirm="update.mutate(true)"
    />
  </section>
</template>
