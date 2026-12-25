<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { api, ApiError, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { withoutMetadata } from '@/shared/imageMetadata'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import { downloadFile } from '@/shared/download'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiReveal from '@/shared/ui/UiReveal.vue'
import UiSelect from '@/shared/ui/UiSelect.vue'
import { putFile, sha256Hex } from '@/shared/upload'
import { commercialError } from './errors'
import { formatDateTime } from './format'

// Documentos (ADR 0013). O arquivo só existe na memória da página até o servidor confirmar; nada vai para o
// armazenamento do navegador nem para o cache do service worker (Especificação §7.4).
type Doc = components['schemas']['Document']
type Kind = components['schemas']['DocumentKind']
type ContentType = components['schemas']['DocumentContentType']
const props = defineProps<{ opportunityId?: string; projectId?: string }>()
const { can, canWork } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()

const kindLabel: Record<Kind, string> = { energy_bill: 'Conta de luz', site_photo: 'Foto do local', contract: 'Contrato', other: 'Outro' }
const statusLabel: Record<Doc['status'], string> = {
  pending: 'Aguardando envio',
  uploaded: 'Recebido',
  quarantined: 'Em verificação',
  verified: 'Disponível',
  rejected: 'Recusado',
}
const allowed: Record<string, ContentType> = { 'application/pdf': 'application/pdf', 'image/jpeg': 'image/jpeg', 'image/png': 'image/png' }
const maxBytes = 20 * 1024 * 1024

const key = computed(() => ['documents', props.opportunityId ?? props.projectId])
const docs = useQuery({
  queryKey: key,
  queryFn: () =>
    props.projectId
      ? call(() => api.GET('/api/v1/projects/{projectId}/documents', { params: { path: { projectId: props.projectId! } } }))
      : call(() => api.GET('/api/v1/opportunities/{opportunityId}/documents', { params: { path: { opportunityId: props.opportunityId! } } })),
  // Enquanto algum documento está em verificação no worker, a lista é conferida de novo a cada 2 s.
  refetchInterval: (q) => (q.state.data?.items.some((d) => d.status === 'uploaded' || d.status === 'quarantined') ? 2000 : false),
})
// Quando o worker muda o estado de um documento, o histórico da oportunidade também mudou.
watch(
  () => docs.data.value?.items.map((d) => d.status).join(','),
  (now, before) => {
    if (before !== undefined && now !== before) void queryClient.invalidateQueries({ queryKey: ['timeline'] })
  },
)
const unavailable = computed(() => docs.error.value instanceof ApiError && docs.error.value.status === 503)
// Envio: na oportunidade, só o comercial; no projeto, também a engenharia vinculada, que manda só foto do local
// em imagem (ADR 0020; a API confere de novo).
// A equipe de campo (técnico interno, coordenador de instalação) lê, envia e baixa só foto do local (ADR 0046).
const fieldPhotos = computed(() => !!props.projectId && can('project.site_photo.write', 'project'))
const canUpload = computed(() => (props.opportunityId ? canWork('document.file.upload') : fieldPhotos.value || (!!props.projectId && can('document.file.upload', 'project'))))
const photoOnly = computed(() => !!props.projectId && !can('document.file.upload', 'tenant'))
// No projeto, a engenharia vinculada também baixa (só os tipos técnicos chegam a ela; ADR 0019 H33).
// Publicar no portal do cliente (ADR 0031): só documento verificado; retirar corta o download na hora.
const canPublish = computed(() => can('document.customer.publish', 'tenant'))
const publish = useMutation({
  mutationFn: (d: Doc) => {
    const opts = { params: { path: { documentId: d.id }, header: store.csrfHeader() } }
    return call(() => (d.customer_published_at ? api.DELETE('/api/v1/documents/{documentId}/customer-publication', opts) : api.PUT('/api/v1/documents/{documentId}/customer-publication', opts)))
  },
  onSuccess: async () => {
    await queryClient.invalidateQueries({ queryKey: ['documents'] })
    await queryClient.invalidateQueries({ queryKey: ['timeline'] })
  },
})
const canDownload = computed(() => canWork('document.file.download') || fieldPhotos.value || (!!props.projectId && can('document.file.download', 'project')))

const photosOnlyView = computed(() => fieldPhotos.value && !can('document.file.read', 'self'))

const kindOptions = (Object.keys(kindLabel) as Kind[]).map((value) => ({ value, label: kindLabel[value] }))
const kind = ref<Kind>(photoOnly.value ? 'site_photo' : 'energy_bill')
const rejectLabel = (reason: string | null) => (reason === 'image_metadata' ? 'a foto veio com dados de localização' : reason)
const file = ref<File | null>(null)
const input = ref<HTMLInputElement | null>(null)
const problem = ref('')

const upload = useMutation({
  mutationFn: async (f: File) => {
    const contentType = allowed[f.type]!
    const body = { kind: photoOnly.value ? ('site_photo' as const) : kind.value, original_name: f.name, content_type: contentType, size: f.size }
    const intent = await call(() =>
      props.projectId
        ? api.POST('/api/v1/projects/{projectId}/documents/upload-intents', { params: { path: { projectId: props.projectId }, header: store.csrfHeader() }, body })
        : api.POST('/api/v1/opportunities/{opportunityId}/documents/upload-intents', {
            params: { path: { opportunityId: props.opportunityId! }, header: store.csrfHeader() },
            body,
          }),
    )
    await putFile(intent.upload_url, f, contentType)
    return call(() =>
      api.POST('/api/v1/documents/{documentId}/complete', {
        params: { path: { documentId: intent.document.id }, header: store.csrfHeader() },
        body: { sha256: hashes.get(f) ?? '' },
      }),
    )
  },
  onSuccess: async () => {
    file.value = null
    if (input.value) input.value.value = ''
    await queryClient.invalidateQueries({ queryKey: ['documents'] })
    await queryClient.invalidateQueries({ queryKey: ['timeline'] })
  },
})
const hashes = new WeakMap<File, string>()
async function submit() {
  let f = file.value
  problem.value = ''
  if (!f) {
    problem.value = 'Escolha um arquivo.'
    return
  }
  if (!allowed[f.type] || (photoOnly.value && f.type === 'application/pdf')) {
    problem.value = photoOnly.value ? 'Envie a foto em JPG ou PNG.' : 'Use PDF, JPG ou PNG.'
    return
  }
  if (f.size === 0 || f.size > maxBytes) {
    problem.value = 'O arquivo precisa ter até 20 MB.'
    return
  }
  // Toda foto vai sem a localização de onde foi tirada (ADR 0034 e 0036; a API confere de novo).
  if (f.type !== 'application/pdf') {
    try {
      f = await withoutMetadata(f)
    } catch {
      problem.value = 'Não foi possível ler esta foto. Envie outra, em JPG ou PNG.'
      return
    }
  }
  hashes.set(f, await sha256Hex(f))
  upload.mutate(f)
}

const download = useMutation({
  // O link vale 1 minuto; a página não sai do lugar.
  mutationFn: async (d: Doc) => {
    const link = await call(() => api.POST('/api/v1/documents/{documentId}/download-url', { params: { path: { documentId: d.id }, header: store.csrfHeader() } }))
    await downloadFile(link.url)
  },
})
const uploadError = computed(() => {
  const e = upload.error.value
  if (e instanceof ApiError && e.code === 'checksum_mismatch') return 'O arquivo chegou diferente do enviado. Envie de novo.'
  if (e instanceof ApiError && e.status === 415) return 'O tipo do arquivo não confere com a extensão.'
  return commercialError(e, 'Não foi possível enviar agora. Tente de novo.')
})
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Documentos</h2>
    <p v-if="projectId" class="text-sm text-ink-muted">{{ photosOnlyView ? 'Fotos do local deste projeto. Os outros documentos ficam com o comercial.' : 'Os mesmos da oportunidade que originou o projeto.' }}</p>
    <UiAlert v-if="unavailable" tone="info" class="mt-2">Documentos ainda não estão disponíveis neste ambiente.</UiAlert>
    <template v-else>
      <p v-if="docs.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando documentos…</p>
      <p v-else-if="docs.data.value?.items.length === 0" class="mt-2 text-ink-muted">Nenhum documento.</p>
      <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="documents-list">
        <li v-for="d in docs.data.value?.items" :key="d.id" class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:gap-4">
          <span class="min-w-0 flex-1">
            <span class="block break-all text-ink">{{ d.original_name }}</span>
            <span class="block text-sm text-ink-muted">
              {{ kindLabel[d.kind] }} · {{ d.uploaded_by_name }} · {{ formatDateTime(d.created_at) }} ·
              <span :data-testid="`document-status-${d.status}`">{{ statusLabel[d.status] }}</span>
              <template v-if="d.status === 'rejected'"> (motivo: {{ rejectLabel(d.reject_reason) }})</template>
              <template v-if="d.customer_published_at"> · <span data-testid="document-published">No portal do cliente</span></template>
            </span>
          </span>
          <UiButton
            v-if="d.status === 'verified' && canDownload"
            size="sm"
            variant="secondary"
            class="w-fit"
            :aria-label="`Baixar ${d.original_name}`"
            :loading="download.isPending.value && download.variables.value?.id === d.id"
            @click="download.mutate(d)"
          >
            Baixar
          </UiButton>
          <UiButton
            v-if="d.status === 'verified' && canPublish"
            size="sm"
            variant="ghost"
            class="w-fit"
            :aria-label="`${d.customer_published_at ? 'Tirar do portal' : 'Publicar no portal'}: ${d.original_name}`"
            :loading="publish.isPending.value && publish.variables.value?.id === d.id"
            @click="publish.mutate(d)"
          >
            {{ d.customer_published_at ? 'Tirar do portal' : 'Publicar no portal' }}
          </UiButton>
        </li>
      </ul>
      <UiAlert v-if="publish.isError.value" tone="danger" class="mt-2">{{ commercialError(publish.error.value, 'Não foi possível mudar a publicação agora.') }}</UiAlert>
      <UiAlert v-if="download.isError.value" tone="danger" class="mt-2">{{ commercialError(download.error.value, 'Não foi possível baixar agora.') }}</UiAlert>
      <UiReveal v-if="canUpload" class="mt-4" :label="photoOnly ? 'Adicionar foto do local' : 'Adicionar documento'" :always-open="!projectId">
        <form class="grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate @submit.prevent="submit">
          <div class="grid gap-3" :class="photoOnly ? '' : 'sm:grid-cols-[12rem_minmax(0,1fr)]'">
            <UiSelect v-if="!photoOnly" v-model="kind" label="Tipo de documento" :options="kindOptions" />
            <div class="flex flex-col gap-1.5">
              <label for="document-file" class="text-sm font-medium text-ink">{{ photoOnly ? 'Foto da vistoria (JPG ou PNG, até 20 MB)' : 'Arquivo (PDF, JPG ou PNG, até 20 MB)' }}</label>
              <input
                id="document-file"
                ref="input"
                type="file"
                :accept="photoOnly ? 'image/jpeg,image/png' : 'application/pdf,image/jpeg,image/png'"
                class="w-full min-w-0 text-[15px] text-ink file:mr-3 file:rounded-md file:border file:border-border-strong file:bg-surface file:px-3 file:py-2"
                @change="file = ($event.target as HTMLInputElement).files?.[0] ?? null"
              />
            </div>
          </div>
          <p class="text-xs text-ink-muted">Em foto (JPG ou PNG), a localização gravada é removida antes do envio.</p>
          <UiAlert v-if="problem" tone="danger">{{ problem }}</UiAlert>
          <UiAlert v-else-if="upload.isError.value" tone="danger">{{ uploadError }}</UiAlert>
          <UiButton type="submit" variant="secondary" class="w-fit" :loading="upload.isPending.value">{{ photoOnly ? 'Enviar foto' : 'Enviar documento' }}</UiButton>
        </form>
      </UiReveal>
    </template>
  </div>
</template>
