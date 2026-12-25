<script setup lang="ts">
import { LogOut } from '@lucide/vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useLogout } from '@/modules/auth/useTenants'
import { formatDateTime } from '@/modules/commercial/format'
import { statusLabel as installationLabel } from '@/modules/installations/labels'
import { api, ApiError, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { portalChannel, useRealtime } from '@/shared/session/realtime'
import { isPortalSession, sessionKey, useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import { downloadFile } from '@/shared/download'
import AppMark from '@/shared/ui/AppMark.vue'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import { portalErrorMessage } from './portalErrors'
import PortalTickets from './PortalTickets.vue'

// Portal do cliente (ADR 0031): só os projetos do próprio cliente e os documentos que a empresa publicou.
// Sem valores, equipe ou histórico interno; o servidor já devolve só isso.
type PortalDocument = components['schemas']['PortalDocument']
const kindLabel: Record<PortalDocument['kind'], string> = { energy_bill: 'Conta de luz', site_photo: 'Foto do local', contract: 'Contrato', other: 'Documento' }

const router = useRouter()
const store = useSessionStore()
const { session, query } = useSession()
const logout = useLogout()
const queryClient = useQueryClient()

const overview = useQuery({ queryKey: ['portal', 'overview'], queryFn: () => call(() => api.GET('/api/v1/portal/overview')) })
const documents = useQuery({ queryKey: ['portal', 'documents'], queryFn: () => call(() => api.GET('/api/v1/portal/documents')) })

const download = useMutation({
  // O link vale 1 minuto; a página não sai do lugar.
  mutationFn: async (d: PortalDocument) => {
    const link = await call(() => api.POST('/api/v1/portal/documents/{documentId}/download-url', { params: { path: { documentId: d.id }, header: store.csrfHeader() } }))
    await downloadFile(link.url)
  },
})

// Sessão que cai com a tela aberta (expirou, acesso revogado) volta para a entrada.
watch(query.error, (err) => {
  if (err instanceof ApiError && err.status === 401) void router.replace({ name: 'login', query: { motivo: 'sessao' } })
})
// Acesso retirado com a sessão ainda válida: nada da empresa continua na tela nem no cache.
watch(session, (s) => {
  if (s && !s.active_tenant) {
    queryClient.removeQueries({ predicate: (q) => q.queryKey[0] !== sessionKey[0] })
    void router.replace({ name: 'select-tenant' })
  }
})

// A tela se atualiza sozinha (ADR 0053). Se uma atualização falhar, o que já está na tela fica, com o aviso ao lado:
// trocar a página pelo erro apagaria a mensagem que o cliente está escrevendo.
useRealtime(computed(() => !!session.value?.active_tenant && isPortalSession(session.value)), portalChannel)

function sizeLabel(bytes: number): string {
  return bytes >= 1024 * 1024 ? `${(bytes / (1024 * 1024)).toFixed(1).replace('.', ',')} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`
}
</script>

<template>
  <div class="min-h-dvh">
    <header class="border-b border-border bg-surface">
      <div class="mx-auto flex h-16 max-w-4xl items-center gap-3 px-4">
        <AppMark class="shrink-0" />
        <span class="hidden h-6 w-px bg-border sm:block" aria-hidden="true" />
        <p class="hidden min-w-0 truncate text-[15px] text-ink-muted sm:block" data-testid="portal-tenant">{{ overview.data.value?.tenant_name }}</p>
        <UiButton variant="ghost" class="ml-auto" :loading="logout.isPending.value" @click="logout.mutate()">
          <LogOut class="size-4" aria-hidden="true" /> Sair
        </UiButton>
      </div>
    </header>
    <main class="mx-auto max-w-4xl px-4 py-6 sm:py-8">
      <p v-if="overview.isPending.value" class="text-ink-muted" role="status">Carregando…</p>
      <UiAlert v-if="overview.isError.value" tone="danger">{{ portalErrorMessage(overview.error.value) }}</UiAlert>
      <template v-if="overview.data.value">
        <h1 class="text-2xl font-semibold tracking-tight text-ink" data-testid="portal-customer">{{ overview.data.value.customer_name }}</h1>
        <p class="text-[15px] text-ink-muted">
          Olá, {{ session?.user.display_name }}. Aqui você acompanha seus projetos com {{ overview.data.value.tenant_name }}.
        </p>

        <section class="mt-8" aria-labelledby="portal-projects">
          <h2 id="portal-projects" class="text-lg font-semibold text-ink">Projetos</h2>
          <p v-if="overview.data.value.projects.length === 0" class="mt-2 text-ink-muted">Nenhum projeto ainda.</p>
          <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="portal-projects">
            <li v-for="p in overview.data.value.projects" :key="p.id" class="flex flex-col gap-1 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
              <span class="min-w-0">
                <span class="block break-words font-medium text-ink">{{ p.name }}</span>
                <span class="block text-sm text-ink-muted">{{ p.code }}</span>
              </span>
              <span class="shrink-0 text-sm text-ink-muted">
                <template v-if="p.installation_status === 'completed' && p.installation_completed_at">
                  Instalação concluída em {{ formatDateTime(p.installation_completed_at) }}
                </template>
                <template v-else-if="p.installation_status">Instalação: {{ installationLabel[p.installation_status] }}</template>
                <template v-else>Instalação ainda não agendada</template>
              </span>
            </li>
          </ul>
        </section>

        <PortalTickets :projects="overview.data.value.projects" />
      </template>

      <section class="mt-8" aria-labelledby="portal-documents">
        <h2 id="portal-documents" class="text-lg font-semibold text-ink">Documentos</h2>
        <p v-if="documents.isPending.value" class="mt-2 text-ink-muted" role="status">Carregando documentos…</p>
        <UiAlert v-if="documents.isError.value" tone="danger" class="mt-2">{{ portalErrorMessage(documents.error.value) }}</UiAlert>
        <p v-if="documents.data.value?.items.length === 0" class="mt-2 text-ink-muted">A empresa ainda não compartilhou documentos com você.</p>
        <ul v-else-if="documents.data.value" class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="portal-documents">
          <li v-for="d in documents.data.value.items" :key="d.id" class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:gap-4">
            <span class="min-w-0 flex-1">
              <span class="block break-all text-ink">{{ d.original_name }}</span>
              <span class="block text-sm text-ink-muted">
                {{ kindLabel[d.kind] }}<template v-if="d.project_name"> · {{ d.project_name }}</template> · {{ sizeLabel(d.size) }} · compartilhado em
                {{ formatDateTime(d.published_at) }}
              </span>
            </span>
            <UiButton
              size="sm"
              variant="secondary"
              class="w-fit"
              :aria-label="`Baixar ${d.original_name}`"
              :loading="download.isPending.value && download.variables.value?.id === d.id"
              @click="download.mutate(d)"
            >
              Baixar
            </UiButton>
          </li>
        </ul>
        <UiAlert v-if="download.isError.value" tone="danger" class="mt-2">{{ portalErrorMessage(download.error.value, 'Não foi possível baixar agora.') }}</UiAlert>
      </section>
    </main>
  </div>
</template>
