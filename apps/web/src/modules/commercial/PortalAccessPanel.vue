<script setup lang="ts">
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { ref } from 'vue'
import { api, call } from '@/shared/api/client'
import type { components } from '@/shared/api/schema'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import { commercialError } from './errors'
import { formatDateTime } from './format'

// Acesso do cliente ao portal (ADR 0031). O link de convite aparece uma única vez, só na memória desta tela:
// não vai para o cache de consultas, para a URL nem para o armazenamento do navegador.
type Invite = components['schemas']['PortalInvite']
type Account = components['schemas']['PortalAccount']
const props = defineProps<{ customerId: string }>()
const store = useSessionStore()
const queryClient = useQueryClient()

const inviteStatus: Record<Invite['status'], string> = { pending: 'Aguardando uso', redeemed: 'Usado', revoked: 'Cancelado', expired: 'Vencido' }
const accountStatus: Record<Account['status'], string> = { invited: 'Convidado', active: 'Ativo', suspended: 'Suspenso', revoked: 'Revogado' }

const access = useQuery({
  queryKey: ['portal-access', () => props.customerId],
  // Quem tem acesso é informação de segurança: ao abrir a tela, busca de novo em vez de mostrar o cache.
  staleTime: 0,
  queryFn: () => call(() => api.GET('/api/v1/customers/{customerId}/portal-access', { params: { path: { customerId: props.customerId } } })),
})

const link = ref<{ url: string; expiresAt: string } | null>(null)
const copied = ref(false)
const create = useMutation({
  mutationFn: () =>
    call(() => api.POST('/api/v1/customers/{customerId}/portal-invites', { params: { path: { customerId: props.customerId }, header: store.csrfHeader() } })),
  onSuccess: async (created) => {
    link.value = { url: window.location.origin + created.url, expiresAt: created.expires_at }
    copied.value = false
    // O link não fica guardado no estado da mutação.
    create.reset()
    await queryClient.invalidateQueries({ queryKey: ['portal-access'] })
  },
})
async function copy() {
  if (!link.value) return
  try {
    await navigator.clipboard.writeText(link.value.url)
    copied.value = true
  } catch {
    copied.value = false
  }
}

const target = ref<Invite | null>(null)
const dialogOpen = ref(false)
const revoke = useMutation({
  mutationFn: (i: Invite) => call(() => api.POST('/api/v1/portal-invites/{inviteId}/revoke', { params: { path: { inviteId: i.id }, header: store.csrfHeader() } })),
  onSettled: async () => {
    dialogOpen.value = false
    await queryClient.invalidateQueries({ queryKey: ['portal-access'] })
  },
})
function askRevoke(i: Invite) {
  target.value = i
  dialogOpen.value = true
}
</script>

<template>
  <div>
    <h2 class="text-lg font-semibold text-ink">Portal do cliente</h2>
    <p class="text-sm text-ink-muted">O cliente acompanha a instalação e baixa os documentos que você publicar. Ele não vê valores nem a equipe.</p>

    <div v-if="link" class="mt-3 grid gap-3 rounded-lg border border-border bg-surface p-4" data-testid="portal-invite-link">
      <p class="text-[15px] text-ink">
        Envie este link ao cliente. Ele vale até {{ formatDateTime(link.expiresAt) }}, serve uma vez só e não aparece de novo depois que você
        sair desta tela.
      </p>
      <label for="portal-invite-url" class="sr-only">Link de convite</label>
      <input id="portal-invite-url" :value="link.url" readonly class="h-11 w-full min-w-0 rounded-md border border-border-strong bg-surface-muted px-3 font-mono text-sm text-ink" @focus="($event.target as HTMLInputElement).select()" />
      <div class="flex flex-wrap gap-2">
        <UiButton variant="secondary" size="sm" @click="copy">{{ copied ? 'Copiado' : 'Copiar link' }}</UiButton>
        <UiButton variant="ghost" size="sm" @click="link = null">Fechar</UiButton>
      </div>
      <p class="sr-only" role="status">{{ copied ? 'Link copiado.' : '' }}</p>
    </div>
    <UiButton v-else class="mt-3 w-fit" variant="secondary" :loading="create.isPending.value" @click="create.mutate()">Gerar link de convite</UiButton>
    <UiAlert v-if="create.isError.value" tone="danger" class="mt-2">{{ commercialError(create.error.value, 'Não foi possível gerar o link agora.') }}</UiAlert>

    <p v-if="access.isPending.value" class="mt-3 text-ink-muted" role="status">Carregando acessos…</p>
    <UiAlert v-else-if="access.isError.value" tone="danger" class="mt-3">{{ commercialError(access.error.value, 'Não foi possível carregar os acessos.') }}</UiAlert>
    <template v-else-if="access.data.value">
      <h3 class="mt-4 text-[15px] font-medium text-ink">Contas</h3>
      <p v-if="access.data.value.accounts.length === 0" class="mt-1 text-sm text-ink-muted">Nenhuma conta criada ainda.</p>
      <ul v-else class="mt-1 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="portal-accounts">
        <li v-for="a in access.data.value.accounts" :key="a.membership_id" class="px-4 py-3">
          <p class="font-medium text-ink">{{ a.display_name }}</p>
          <p class="text-sm break-all text-ink-muted">{{ a.email }} · {{ accountStatus[a.status] }} · desde {{ formatDateTime(a.created_at) }}</p>
        </li>
      </ul>
      <p v-if="access.data.value.accounts.length" class="mt-1 text-sm text-ink-muted">Para tirar o acesso de uma conta, revogue o membro em Membros.</p>

      <h3 class="mt-4 text-[15px] font-medium text-ink">Convites</h3>
      <p v-if="access.data.value.invites.length === 0" class="mt-1 text-sm text-ink-muted">Nenhum convite gerado.</p>
      <ul v-else class="mt-1 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="portal-invites">
        <li v-for="i in access.data.value.invites" :key="i.id" class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:gap-4">
          <span class="min-w-0 flex-1 text-sm text-ink-muted">
            <span :data-testid="`portal-invite-${i.status}`" class="font-medium text-ink">{{ inviteStatus[i.status] }}</span>
            · gerado por {{ i.created_by_name }} em {{ formatDateTime(i.created_at) }} · vence {{ formatDateTime(i.expires_at) }}
          </span>
          <UiButton v-if="i.status === 'pending'" size="sm" variant="secondary" class="w-fit" @click="askRevoke(i)">Cancelar convite</UiButton>
        </li>
      </ul>
      <UiAlert v-if="revoke.isError.value" tone="danger" class="mt-2">{{ commercialError(revoke.error.value, 'Não foi possível cancelar o convite.') }}</UiAlert>
    </template>

    <UiConfirmDialog
      v-model:open="dialogOpen"
      title="Cancelar convite?"
      description="O link deixa de funcionar na hora. Se o cliente ainda precisar de acesso, gere um link novo."
      confirm-label="Cancelar convite"
      :pending="revoke.isPending.value"
      @confirm="target && revoke.mutate(target)"
    />
  </div>
</template>
