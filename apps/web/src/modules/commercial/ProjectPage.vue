<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { api, call } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import UiAlert from '@/shared/ui/UiAlert.vue'
import ChecklistsPanel from '@/modules/checklists/ChecklistsPanel.vue'
import InstallationPanel from '@/modules/installations/InstallationPanel.vue'
import AssetsPanel from '@/modules/installations/AssetsPanel.vue'
import TicketsPanel from '@/modules/tickets/TicketsPanel.vue'
import CostsPanel from './CostsPanel.vue'
import DocumentsPanel from './DocumentsPanel.vue'
import PendingsPanel from './PendingsPanel.vue'
import SitePanel from './SitePanel.vue'
import ProjectMembersPanel from './ProjectMembersPanel.vue'
import { commercialError } from './errors'
import { formatCents, formatDateTime, formatQuantity } from './format'

const props = defineProps<{ id: string }>()
const { can, canWork } = useSession()
// Escopo de projeto (engenharia, campo) recebe o projeto sem valores (ADR 0016 H25).
const hasValues = computed(() => project.data.value?.total_cents != null)
const project = useQuery({
  queryKey: ['project', () => props.id],
  queryFn: () => call(() => api.GET('/api/v1/projects/{projectId}', { params: { path: { projectId: props.id } } })),
})
</script>

<template>
  <section>
    <RouterLink :to="{ name: 'projects' }" class="text-sm text-ink-muted underline">← Projetos</RouterLink>
    <p v-if="project.isPending.value" class="mt-4 text-ink-muted" role="status">Carregando…</p>
    <UiAlert v-else-if="project.isError.value" tone="danger" class="mt-4">{{ commercialError(project.error.value, 'Não foi possível carregar o projeto.') }}</UiAlert>
    <template v-else-if="project.data.value">
      <h1 class="mt-2 text-2xl font-semibold tracking-tight text-ink" data-testid="project-title">{{ project.data.value.code }} · {{ project.data.value.name }}</h1>
      <p class="text-[15px] text-ink-muted">
        {{ project.data.value.customer_name }} · criado em {{ formatDateTime(project.data.value.created_at) }} a partir de
        <RouterLink v-if="canWork('proposal.record.read')" :to="{ name: 'proposal', params: { id: project.data.value.proposal_id } }" class="underline">
          {{ project.data.value.proposal_code }} versão {{ project.data.value.proposal_version_number }}
        </RouterLink>
        <template v-else>{{ project.data.value.proposal_code }} versão {{ project.data.value.proposal_version_number }}</template>
      </p>
      <h2 class="mt-6 text-lg font-semibold text-ink">Itens vendidos</h2>
      <p class="text-sm text-ink-muted">Cópia fiel da versão aceita: não muda se a proposta for consultada depois.</p>
      <div class="relative mt-3 overflow-x-auto rounded-lg border border-border bg-surface" tabindex="0" role="region" aria-label="Itens do projeto">
        <table class="w-full min-w-[36rem] text-left text-[15px]">
          <caption class="sr-only">Itens do projeto</caption>
          <thead class="border-b border-border text-sm text-ink-muted">
            <tr>
              <th scope="col" class="px-4 py-2 font-medium">Item</th>
              <th scope="col" class="px-4 py-2 text-right font-medium">Qtd.</th>
              <th scope="col" class="px-4 py-2 font-medium">Un.</th>
              <th v-if="hasValues" scope="col" class="px-4 py-2 text-right font-medium">Preço unit.</th>
              <th v-if="hasValues" scope="col" class="px-4 py-2 text-right font-medium">Total</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border" data-testid="project-items">
            <tr v-for="it in project.data.value.items" :key="it.position">
              <td class="px-4 py-2 text-ink">{{ it.description }}</td>
              <td class="px-4 py-2 text-right tabular-nums">{{ formatQuantity(it.quantity) }}</td>
              <td class="px-4 py-2">{{ it.unit }}</td>
              <td v-if="hasValues" class="px-4 py-2 text-right tabular-nums">{{ formatCents(it.unit_price_cents) }}</td>
              <td v-if="hasValues" class="px-4 py-2 text-right tabular-nums">{{ formatCents(it.total_cents) }}</td>
            </tr>
          </tbody>
          <tfoot v-if="hasValues" class="border-t border-border">
            <tr>
              <th scope="row" colspan="4" class="px-4 py-2 text-right font-medium">Total</th>
              <td class="px-4 py-2 text-right font-semibold tabular-nums" data-testid="project-total">{{ formatCents(project.data.value.total_cents) }}</td>
            </tr>
          </tfoot>
        </table>
      </div>
      <p v-if="!hasValues" class="mt-2 text-sm text-ink-muted" data-testid="no-values">Valores visíveis só para o comercial e o financeiro.</p>
      <SitePanel class="mt-8" :project-id="id" />
      <InstallationPanel class="mt-8" :project-id="id" />
      <AssetsPanel class="mt-8" :project-id="id" />
      <TicketsPanel v-if="can('ticket.record.read', 'project')" class="mt-8" :project-id="id" />
      <ChecklistsPanel class="mt-8" :project-id="id" />
      <PendingsPanel v-if="can('project.pending.read', 'self')" class="mt-8" :project-id="id" />
      <CostsPanel v-if="can('project.cost.read', 'tenant')" class="mt-8" :project-id="id" />
      <div class="mt-8 grid grid-cols-[minmax(0,1fr)] gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <ProjectMembersPanel :project-id="id" />
        <DocumentsPanel v-if="can('document.file.read', 'self')" :project-id="id" />
      </div>
    </template>
  </section>
</template>
