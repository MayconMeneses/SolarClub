<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, call } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import DraftEditor from './DraftEditor.vue'
import ProposalPrint from './ProposalPrint.vue'
import VersionView from './VersionView.vue'
import { commercialError } from './errors'
import { formatCents, versionStatusLabel } from './format'

const props = defineProps<{ id: string }>()
const { canWork, session } = useSession()
const store = useSessionStore()
const router = useRouter()
const queryClient = useQueryClient()
const proposal = useQuery({
  queryKey: ['proposal', () => props.id],
  queryFn: () => call(() => api.GET('/api/v1/proposals/{proposalId}', { params: { path: { proposalId: props.id } } })),
})
const versions = computed(() => proposal.data.value?.versions ?? [])
const picked = ref<number | null>(null)
const number = computed(() => picked.value ?? versions.value.at(-1)?.number ?? 1)
const accepted = computed(() => versions.value.some((v) => v.status === 'accepted'))
const hasDraft = computed(() => versions.value.some((v) => v.status === 'draft'))

const version = useQuery({
  queryKey: ['proposal-version', () => props.id, number],
  enabled: computed(() => versions.value.length > 0),
  queryFn: () =>
    call(() => api.GET('/api/v1/proposals/{proposalId}/versions/{number}', { params: { path: { proposalId: props.id, number: number.value } } })),
})

async function refresh() {
  await queryClient.invalidateQueries({ queryKey: ['proposal'] })
  await queryClient.invalidateQueries({ queryKey: ['proposal-version'] })
  await queryClient.invalidateQueries({ queryKey: ['proposals'] })
}
const newVersion = useMutation({
  mutationFn: () =>
    call(() => api.POST('/api/v1/proposals/{proposalId}/versions', { params: { path: { proposalId: props.id }, header: store.csrfHeader() } })),
  onSuccess: async (v) => {
    picked.value = v.number
    await refresh()
  },
})
// Rascunho não é proposta entregue: só versão enviada ou aceita vai para o papel (ADR 0048).
const printable = computed(() => (version.data.value && version.data.value.status !== 'draft' ? version.data.value : null))
function print() {
  // O navegador sugere o título da página como nome do arquivo PDF.
  const title = document.title
  document.title = `Proposta ${proposal.data.value?.code} v${number.value}`
  addEventListener('afterprint', () => (document.title = title), { once: true })
  window.print()
}
const confirmAccept = ref(false)
const accept = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/proposals/{proposalId}/versions/{number}/accept', {
        params: { path: { proposalId: props.id, number: number.value }, header: store.csrfHeader() },
      }),
    ),
  onSuccess: async (project) => {
    confirmAccept.value = false
    await queryClient.invalidateQueries()
    await router.push({ name: 'project', params: { id: project.id } })
  },
})
</script>

<template>
  <ProposalPrint
    v-if="proposal.data.value && printable"
    :company="session?.active_tenant?.name ?? ''"
    :code="proposal.data.value.code"
    :title="proposal.data.value.title"
    :customer="proposal.data.value.customer_name"
    :version="printable"
  />
  <section :class="printable && 'print:hidden'">
    <RouterLink v-if="proposal.data.value" :to="{ name: 'opportunity', params: { id: proposal.data.value.opportunity_id } }" class="text-sm text-ink-muted underline">
      ← {{ proposal.data.value.opportunity_title }}
    </RouterLink>
    <p v-if="proposal.isPending.value" class="mt-4 text-ink-muted" role="status">Carregando…</p>
    <UiAlert v-else-if="proposal.isError.value" tone="danger" class="mt-4">{{ commercialError(proposal.error.value, 'Não foi possível carregar a proposta.') }}</UiAlert>
    <template v-else-if="proposal.data.value">
      <h1 class="mt-2 text-2xl font-semibold tracking-tight text-ink">{{ proposal.data.value.code }} · {{ proposal.data.value.title }}</h1>
      <p class="text-[15px] text-ink-muted">{{ proposal.data.value.customer_name }}</p>

      <div class="mt-6 flex flex-wrap items-center gap-2" role="group" aria-label="Versões">
        <UiButton
          v-for="v in versions"
          :key="v.number"
          size="sm"
          :variant="v.number === number ? 'primary' : 'secondary'"
          :aria-pressed="v.number === number"
          @click="picked = v.number"
        >
          Versão {{ v.number }} · {{ versionStatusLabel[v.status] }} · {{ formatCents(v.total_cents) }}
        </UiButton>
        <UiButton
          v-if="canWork('proposal.record.write') && !hasDraft && !accepted"
          size="sm"
          variant="secondary"
          :loading="newVersion.isPending.value"
          @click="newVersion.mutate()"
        >
          Criar versão nova
        </UiButton>
      </div>
      <UiAlert v-if="newVersion.isError.value" tone="danger" class="mt-4">{{ commercialError(newVersion.error.value) }}</UiAlert>

      <p v-if="version.isPending.value" class="mt-6 text-ink-muted" role="status">Carregando versão…</p>
      <template v-else-if="version.data.value">
        <DraftEditor
          v-if="version.data.value.status === 'draft' && canWork('proposal.record.write')"
          :key="number"
          :proposal-id="id"
          :version="version.data.value"
          @changed="refresh"
        />
        <template v-else>
          <VersionView :version="version.data.value" />
          <div v-if="printable" class="mt-4"><UiButton variant="secondary" @click="print">Imprimir ou salvar em PDF</UiButton></div>
          <div v-if="version.data.value.status === 'sent' && !accepted && canWork('proposal.acceptance.record')" class="mt-4">
            <UiAlert v-if="accept.isError.value" tone="danger" class="mb-3">{{ commercialError(accept.error.value) }}</UiAlert>
            <UiButton @click="confirmAccept = true">Registrar aceite do cliente</UiButton>
          </div>
        </template>
      </template>
    </template>

    <UiConfirmDialog
      v-model:open="confirmAccept"
      title="Registrar o aceite desta versão?"
      :description="`A versão ${number} vira projeto com os mesmos itens e valores, e a oportunidade fica como ganha. Isso não pode ser desfeito.`"
      confirm-label="Registrar aceite"
      :pending="accept.isPending.value"
      @confirm="accept.mutate()"
    />
  </section>
</template>
