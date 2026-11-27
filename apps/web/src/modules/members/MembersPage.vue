<script setup lang="ts">
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { api, ApiError, call, type Member } from '@/shared/api/client'
import { useSession } from '@/shared/session/session'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'

const { session, can } = useSession()
const store = useSessionStore()
const queryClient = useQueryClient()
const allowed = computed(() => can('tenant.member.read'))
const canManage = computed(() => can('tenant.member.manage'))

const members = useInfiniteQuery({
  queryKey: ['members'],
  enabled: allowed,
  initialPageParam: undefined as string | undefined,
  queryFn: ({ pageParam }) =>
    call(() => api.GET('/api/v1/members', { params: { query: { limit: 50, ...(pageParam ? { cursor: pageParam } : {}) } } })),
  getNextPageParam: (last) => last.next_cursor ?? undefined,
})
const rows = computed(() => members.data.value?.pages.flatMap((p) => p.items) ?? [])
const forbidden = computed(() => !allowed.value || (members.error.value instanceof ApiError && members.error.value.status === 403))

const statusLabel: Record<Member['status'], string> = { active: 'Ativo', invited: 'Convidado', suspended: 'Suspenso', revoked: 'Revogado' }

const target = ref<Member | null>(null)
const dialogOpen = computed({ get: () => target.value !== null, set: (v) => { if (!v) target.value = null } })
const revoke = useMutation({
  mutationFn: (m: Member) =>
    call(() => api.POST('/api/v1/members/{membershipId}/revoke', { params: { path: { membershipId: m.membership_id }, header: store.csrfHeader() } })),
  // Sucesso só depois da confirmação do servidor; a lista é recarregada, não alterada no escuro.
  onSuccess: async () => {
    target.value = null
    await queryClient.invalidateQueries({ queryKey: ['members'] })
  },
})
const revokeError = computed(() => {
  const e = revoke.error.value
  if (!(e instanceof ApiError)) return e ? 'Não foi possível revogar agora. Tente de novo.' : ''
  if (e.code === 'cannot_revoke_owner') return 'O proprietário não pode ser revogado.'
  if (e.code === 'cannot_revoke_self') return 'Você não pode revogar o próprio acesso.'
  if (e.status === 403) return 'Você não tem permissão para revogar membros.'
  return 'Não foi possível revogar agora. Tente de novo.'
})
const isSelf = (m: Member) => m.user_id === session.value?.user.id
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">Membros</h1>

    <UiAlert v-if="forbidden" tone="info" class="mt-6" data-testid="no-permission">
      Você não tem permissão para ver os membros desta empresa. Se precisar, fale com um administrador.
    </UiAlert>

    <template v-else>
      <p class="mt-1 text-[15px] text-ink-muted">Pessoas com acesso a {{ session?.active_tenant?.name }}.</p>
      <p v-if="members.isPending.value" class="mt-6 text-ink-muted" role="status">Carregando membros…</p>
      <UiAlert v-else-if="members.isError.value" tone="danger" class="mt-6">
        Não foi possível carregar os membros.
        <button type="button" class="ml-1 font-medium underline" @click="members.refetch()">Tentar de novo</button>
      </UiAlert>
      <template v-else>
        <UiAlert v-if="revoke.isError.value" tone="danger" class="mt-6">{{ revokeError }}</UiAlert>
        <ul class="mt-6 divide-y divide-border rounded-lg border border-border bg-surface" data-testid="members-list">
          <li v-for="m in rows" :key="m.membership_id" class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:gap-4">
            <div class="min-w-0 flex-1">
              <p class="truncate font-medium text-ink">{{ m.display_name }}<span v-if="isSelf(m)" class="font-normal text-ink-muted"> (você)</span></p>
              <p class="truncate text-sm text-ink-muted">{{ m.email }}</p>
            </div>
            <span
              class="w-fit rounded-sm px-2 py-0.5 text-sm"
              :class="m.status === 'active' ? 'bg-success-bg text-success' : 'bg-surface-muted text-ink-muted'"
            >
              {{ statusLabel[m.status] }}
            </span>
            <UiButton
              v-if="canManage && m.status !== 'revoked' && !isSelf(m)"
              size="sm"
              variant="secondary"
              class="w-fit"
              @click="target = m"
            >
              Revogar acesso
            </UiButton>
          </li>
        </ul>
        <UiButton
          v-if="members.hasNextPage.value"
          variant="secondary"
          class="mt-4"
          :loading="members.isFetchingNextPage.value"
          @click="members.fetchNextPage()"
        >
          Carregar mais
        </UiButton>
      </template>
    </template>

    <UiConfirmDialog
      v-model:open="dialogOpen"
      title="Revogar acesso?"
      :description="`${target?.display_name ?? ''} deixa de acessar esta empresa imediatamente. A ação fica registrada na auditoria.`"
      confirm-label="Revogar acesso"
      :pending="revoke.isPending.value"
      @confirm="target && revoke.mutate(target)"
    />
  </section>
</template>
