<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { api, call, type ChecklistItemInput, type ChecklistItemKind, type ChecklistVersion } from '@/shared/api/client'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import { checklistError, kindOptions } from './labels'

const props = defineProps<{ templateId: string; version: ChecklistVersion }>()
const emit = defineEmits<{ changed: [] }>()
const store = useSessionStore()

type Row = { label: string; kind: ChecklistItemKind; required: boolean; help: string }
const readRows = (): Row[] => props.version.items.map((i) => ({ label: i.label, kind: i.kind, required: i.required, help: i.help_text ?? '' }))
const rows = ref(readRows())
const source = ref(props.version.requirements_source ?? '')
const problem = ref('')
const inputCls = 'h-11 w-full rounded-md border border-border-strong bg-surface px-3 text-[15px] text-ink'

// A revisão vem da resposta de cada gravação, sem esperar a releitura: salvar e publicar em seguida não pode virar 409,
// e a releitura da própria gravação não mexe no que já foi digitado depois. Revisão que não é nossa: vale a do servidor.
const revision = ref(props.version.revision)
watch(
  () => props.version.revision,
  (r) => {
    if (r <= revision.value) return
    revision.value = r
    rows.value = readRows()
    source.value = props.version.requirements_source ?? ''
  },
)

function addRow() {
  rows.value.push({ label: '', kind: 'check', required: true, help: '' })
}
function move(i: number, by: -1 | 1) {
  const j = i + by
  const list = rows.value
  if (j < 0 || j >= list.length) return
  const a = list[i]
  const b = list[j]
  if (!a || !b) return
  list.splice(i, 1, b)
  list.splice(j, 1, a)
}

/** Converte as linhas para o contrato; a primeira inválida vira mensagem e nada é enviado. */
function toItems(): ChecklistItemInput[] | undefined {
  const out: ChecklistItemInput[] = []
  for (const [i, r] of rows.value.entries()) {
    if (!r.label.trim()) {
      problem.value = `Escreva o texto do item ${i + 1}.`
      return undefined
    }
    out.push({ label: r.label.trim(), kind: r.kind, required: r.required, help_text: r.help.trim() || null })
  }
  problem.value = ''
  return out
}

const path = computed(() => ({ templateId: props.templateId, number: props.version.number }))
function body(items: ChecklistItemInput[]) {
  return { revision: revision.value, requirements_source: source.value.trim() || null, items }
}
async function put(items: ChecklistItemInput[]) {
  const saved = await call(() =>
    api.PUT('/api/v1/checklist-templates/{templateId}/versions/{number}', { params: { path: path.value, header: store.csrfHeader() }, body: body(items) }),
  )
  revision.value = saved.revision
}
const save = useMutation({
  mutationFn: put,
  onSuccess: () => emit('changed'),
})
const confirmPublish = ref(false)
const publish = useMutation({
  mutationFn: async (items: ChecklistItemInput[]) => {
    await put(items)
    return call(() =>
      api.POST('/api/v1/checklist-templates/{templateId}/versions/{number}/publish', {
        params: { path: path.value, header: store.csrfHeader() },
        body: { revision: revision.value },
      }),
    )
  },
  onSuccess: () => {
    confirmPublish.value = false
    emit('changed')
  },
  onError: () => {
    confirmPublish.value = false
    emit('changed') // o rascunho pode ter sido salvo antes da falha: recarrega a revisão
  },
})
function onSave() {
  const items = toItems()
  if (items) save.mutate(items)
}
// Antes de abrir a confirmação: sem itens ou sem origem o servidor recusaria.
function askPublish() {
  if (rows.value.length === 0) {
    problem.value = 'Inclua pelo menos um item antes de publicar.'
    return
  }
  if (!source.value.trim()) {
    problem.value = 'Informe a origem dos requisitos antes de publicar.'
    return
  }
  if (toItems()) confirmPublish.value = true
}
function onPublish() {
  const items = toItems()
  if (items) publish.mutate(items)
}
</script>

<template>
  <form class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-4" novalidate @submit.prevent="onSave">
    <p class="text-[15px] text-ink-muted">Versão {{ version.number }} · Rascunho (só esta versão pode ser editada)</p>
    <p v-if="rows.length === 0" class="text-[15px] text-ink-muted">Nenhum item ainda.</p>
    <ol v-else class="grid gap-3" aria-label="Itens do rascunho">
      <li v-for="(r, i) in rows" :key="i" class="grid gap-3 rounded-lg border border-border bg-surface p-3 sm:grid-cols-[minmax(0,1fr)_14rem]">
        <div class="grid gap-1.5">
          <label :for="`item-label-${i}`" class="text-sm font-medium text-ink">Item {{ i + 1 }}</label>
          <input :id="`item-label-${i}`" v-model="r.label" :class="inputCls" maxlength="200" />
        </div>
        <div class="grid gap-1.5">
          <label :for="`item-kind-${i}`" class="text-sm font-medium text-ink">Tipo de resposta do item {{ i + 1 }}</label>
          <select :id="`item-kind-${i}`" v-model="r.kind" :class="inputCls">
            <option v-for="o in kindOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
          </select>
        </div>
        <div class="grid gap-1.5 sm:col-span-2">
          <label :for="`item-help-${i}`" class="text-sm font-medium text-ink">Orientação do item {{ i + 1 }} (opcional)</label>
          <input :id="`item-help-${i}`" v-model="r.help" :class="inputCls" maxlength="500" />
        </div>
        <div class="flex flex-wrap items-center gap-2 sm:col-span-2">
          <label class="inline-flex min-h-11 items-center gap-2 text-[15px] text-ink">
            <input v-model="r.required" type="checkbox" class="size-5" />
            Obrigatório
          </label>
          <span class="flex-1" />
          <UiButton size="sm" variant="secondary" :disabled="i === 0" :aria-label="`Subir item ${i + 1}`" @click="move(i, -1)">Subir</UiButton>
          <UiButton size="sm" variant="secondary" :disabled="i === rows.length - 1" :aria-label="`Descer item ${i + 1}`" @click="move(i, 1)">Descer</UiButton>
          <UiButton size="sm" variant="secondary" :aria-label="`Remover item ${i + 1}`" @click="rows.splice(i, 1)">Remover</UiButton>
        </div>
      </li>
    </ol>
    <div>
      <UiButton variant="secondary" size="sm" :disabled="rows.length >= 100" @click="addRow">Adicionar item</UiButton>
    </div>
    <UiTextArea
      v-model="source"
      label="Origem dos requisitos (obrigatória para publicar)"
      maxlength="1000"
      placeholder="Ex.: procedimento interno, versão, e quem aprovou"
    />
    <UiAlert v-if="problem" tone="danger">{{ problem }}</UiAlert>
    <UiAlert v-else-if="save.isError.value || publish.isError.value" tone="danger">{{ checklistError(save.error.value ?? publish.error.value) }}</UiAlert>
    <div class="flex flex-wrap gap-3">
      <UiButton type="submit" variant="secondary" :disabled="publish.isPending.value" :loading="save.isPending.value">Salvar rascunho</UiButton>
      <UiButton :disabled="save.isPending.value" :loading="publish.isPending.value" @click="askPublish">Publicar versão</UiButton>
    </div>
    <UiConfirmDialog
      v-model:open="confirmPublish"
      title="Publicar esta versão?"
      description="Depois de publicada, a versão e os itens não podem mais ser alterados. Para mudar, crie uma versão nova."
      confirm-label="Publicar versão"
      :pending="publish.isPending.value"
      @confirm="onPublish"
    />
  </form>
</template>
