<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, call, type Contact } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from './errors'
import { formatCents, parseMoney, stageLabel } from './format'
import PortalAccessPanel from './PortalAccessPanel.vue'

const props = defineProps<{ id: string }>()
const { can, canWork } = useSession()
const store = useSessionStore()
const router = useRouter()
const queryClient = useQueryClient()
const path = computed(() => ({ path: { customerId: props.id } }))

const customer = useQuery({ queryKey: ['customer', () => props.id], queryFn: () => call(() => api.GET('/api/v1/customers/{customerId}', { params: path.value })) })
const contacts = useQuery({ queryKey: ['contacts', () => props.id], queryFn: () => call(() => api.GET('/api/v1/customers/{customerId}/contacts', { params: path.value })) })
const opportunities = useQuery({
  queryKey: ['opportunities', 'customer', () => props.id],
  enabled: computed(() => canWork('opportunity.record.read')),
  queryFn: () => call(() => api.GET('/api/v1/opportunities', { params: { query: { customer_id: props.id, limit: 100 } } })),
})

const contact = ref({ name: '', email: '', phone: '' })
const contactError = ref('')
const addContact = useMutation({
  mutationFn: () =>
    call(() =>
      api.POST('/api/v1/customers/{customerId}/contacts', {
        params: { ...path.value, header: store.csrfHeader() },
        body: { name: contact.value.name.trim(), ...(contact.value.email.trim() ? { email: contact.value.email.trim() } : {}), ...(contact.value.phone.trim() ? { phone: contact.value.phone.trim() } : {}) },
      }),
    ),
  // O contato confirmado entra na lista na hora; a nova busca só confirma em segundo plano.
  onSuccess: async (created) => {
    contact.value = { name: '', email: '', phone: '' }
    queryClient.setQueryData<{ items: Contact[] }>(['contacts', props.id], (old) => ({ items: [...(old?.items ?? []), created] }))
    await queryClient.invalidateQueries({ queryKey: ['contacts'] })
  },
})
function submitContact() {
  contactError.value = contact.value.name.trim() ? '' : 'Informe o nome do contato.'
  if (!contactError.value) addContact.mutate()
}

const opp = ref({ title: '', value: '', nextAction: '', due: '' })
const oppErrors = ref<{ title?: string; value?: string }>({})
const createOpp = useMutation({
  mutationFn: (estimated: number | null) =>
    call(() =>
      api.POST('/api/v1/opportunities', {
        params: { header: store.csrfHeader() },
        body: {
          customer_id: props.id,
          title: opp.value.title.trim(),
          ...(estimated != null ? { estimated_value_cents: estimated } : {}),
          ...(opp.value.nextAction.trim() ? { next_action: opp.value.nextAction.trim() } : {}),
          ...(opp.value.due ? { next_action_due: opp.value.due } : {}),
        },
      }),
    ),
  onSuccess: (o) => router.push({ name: 'opportunity', params: { id: o.id } }),
})
function submitOpp() {
  const value = parseMoney(opp.value.value)
  oppErrors.value = {
    title: opp.value.title.trim() ? undefined : 'Informe um título.',
    value: value === undefined ? 'Valor inválido. Use, por exemplo, 35.000,00.' : undefined,
  }
  if (!oppErrors.value.title && value !== undefined) createOpp.mutate(value)
}
</script>

<template>
  <section>
    <RouterLink :to="{ name: 'customers' }" class="text-sm text-ink-muted underline">← Clientes</RouterLink>
    <p v-if="customer.isPending.value" class="mt-4 text-ink-muted" role="status">Carregando…</p>
    <UiAlert v-else-if="customer.isError.value" tone="danger" class="mt-4">{{ commercialError(customer.error.value, 'Não foi possível carregar o cliente.') }}</UiAlert>
    <template v-else-if="customer.data.value">
      <h1 class="mt-2 text-2xl font-semibold tracking-tight text-ink">{{ customer.data.value.display_name }}</h1>
      <p class="text-[15px] text-ink-muted">{{ customer.data.value.kind === 'company' ? 'Empresa' : 'Pessoa' }}</p>

      <div class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-2">
        <div>
          <h2 class="text-lg font-semibold text-ink">Contatos</h2>
          <p v-if="contacts.data.value?.items.length === 0" class="mt-2 text-ink-muted">Nenhum contato ainda.</p>
          <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="contacts-list">
            <li v-for="c in contacts.data.value?.items" :key="c.id" class="px-4 py-3">
              <p class="font-medium text-ink">{{ c.name }}</p>
              <p class="flex flex-wrap gap-x-4 text-sm break-all text-ink-muted">
                <a v-if="c.phone" :href="`tel:${c.phone.replace(/[^\d+]/g, '')}`" class="inline-flex min-h-11 items-center underline">{{ c.phone }}</a>
                <a v-if="c.email" :href="`mailto:${c.email}`" class="inline-flex min-h-11 items-center underline">{{ c.email }}</a>
                <template v-if="!c.phone && !c.email">Sem e-mail ou telefone</template>
              </p>
            </li>
          </ul>
          <form v-if="canWork('customer.record.write')" class="mt-4 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate @submit.prevent="submitContact">
            <UiTextField v-model="contact.name" label="Nome do contato" maxlength="200" autocomplete="off" :error="contactError" />
            <div class="grid gap-3 sm:grid-cols-2">
              <UiTextField v-model="contact.email" label="E-mail (opcional)" type="email" maxlength="320" autocomplete="off" />
              <UiTextField v-model="contact.phone" label="Telefone (opcional)" type="tel" maxlength="30" autocomplete="off" />
            </div>
            <UiAlert v-if="addContact.isError.value" tone="danger">{{ commercialError(addContact.error.value) }}</UiAlert>
            <UiButton type="submit" variant="secondary" class="w-fit" :loading="addContact.isPending.value">Adicionar contato</UiButton>
          </form>
        </div>

        <div v-if="canWork('opportunity.record.read')">
          <h2 class="text-lg font-semibold text-ink">Oportunidades</h2>
          <p v-if="opportunities.data.value?.items.length === 0" class="mt-2 text-ink-muted">Nenhuma oportunidade para este cliente.</p>
          <ul v-else class="mt-2 divide-y divide-border rounded-lg border border-border bg-surface">
            <li v-for="o in opportunities.data.value?.items" :key="o.id">
              <RouterLink :to="{ name: 'opportunity', params: { id: o.id } }" class="flex flex-wrap items-center justify-between gap-x-4 px-4 py-3 hover:bg-surface-muted sm:flex-nowrap">
                <span class="min-w-0 truncate font-medium text-ink">{{ o.title }}</span>
                <span class="shrink-0 text-sm text-ink-muted">{{ stageLabel[o.stage] }} · {{ formatCents(o.estimated_value_cents) }}</span>
              </RouterLink>
            </li>
          </ul>
          <form v-if="canWork('opportunity.record.write')" class="mt-4 grid gap-3 rounded-lg border border-border bg-surface p-4" novalidate @submit.prevent="submitOpp">
            <UiTextField v-model="opp.title" label="Título do lead" maxlength="200" autocomplete="off" :error="oppErrors.title" />
            <div class="grid gap-3 sm:grid-cols-2">
              <UiTextField v-model="opp.value" label="Valor estimado (R$, opcional)" inputmode="decimal" autocomplete="off" :error="oppErrors.value" />
              <UiTextField v-model="opp.due" label="Data da próxima ação" type="date" />
            </div>
            <UiTextField v-model="opp.nextAction" label="Próxima ação (opcional)" maxlength="300" autocomplete="off" />
            <UiAlert v-if="createOpp.isError.value" tone="danger">{{ commercialError(createOpp.error.value) }}</UiAlert>
            <UiButton type="submit" class="w-fit" :loading="createOpp.isPending.value">Cadastrar lead</UiButton>
          </form>
        </div>
      </div>
      <PortalAccessPanel v-if="can('customer.portal.invite', 'tenant')" :customer-id="id" class="mt-8" />
    </template>
  </section>
</template>
