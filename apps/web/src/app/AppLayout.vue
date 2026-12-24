<script setup lang="ts">
import { ArrowLeftRight, Briefcase, CalendarDays, ChevronDown, Download, FolderKanban, House, LifeBuoy, ListChecks, LogOut, Target, Users } from '@lucide/vue'
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuSeparator, DropdownMenuTrigger } from 'reka-ui'
import { useQueryClient } from '@tanstack/vue-query'
import { computed, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useLogout, useMyTenants } from '@/modules/auth/useTenants'
import { ApiError } from '@/shared/api/client'
import { useRealtime } from '@/shared/session/realtime'
import { sessionKey, useSession } from '@/shared/session/session'
import AppMark from '@/shared/ui/AppMark.vue'

const router = useRouter()
const queryClient = useQueryClient()
const { session, query, can, canWork } = useSession()
const tenants = useMyTenants()
const logout = useLogout()

// Navegação mostra só o que a pessoa pode usar; o backend continua decidindo cada operação.
const nav = computed(() => [
  { to: { name: 'home' }, label: 'Início', icon: House, show: true },
  { to: { name: 'customers' }, label: 'Clientes', icon: Briefcase, show: canWork('customer.record.read') },
  { to: { name: 'opportunities' }, label: 'Oportunidades', icon: Target, show: canWork('opportunity.record.read') },
  { to: { name: 'projects' }, label: 'Projetos', icon: FolderKanban, show: can('project.record.read', 'self') },
  { to: { name: 'agenda' }, label: 'Agenda', icon: CalendarDays, show: can('project.record.read', 'self') },
  { to: { name: 'tickets' }, label: 'Chamados', icon: LifeBuoy, show: can('ticket.record.read', 'project') },
  { to: { name: 'checklist-templates' }, label: 'Checklists', icon: ListChecks, show: can('checklist.template.manage', 'tenant') },
  { to: { name: 'members' }, label: 'Membros', icon: Users, show: can('tenant.member.read') },
  { to: { name: 'exports' }, label: 'Exportação', icon: Download, show: can('tenant.data.export', 'tenant') || can('tenant.audit.read', 'tenant') },
].filter((i) => i.show))

// Se a sessão cair enquanto a tela está aberta (expirou, foi revogada), volta para a entrada.
watch(query.error, (err) => {
  if (err instanceof ApiError && err.status === 401) void router.replace({ name: 'login', query: { motivo: 'sessao' } })
})
// Se a empresa sair da sessão (acesso revogado ou suspenso), nada dela continua na tela nem no cache:
// tudo é descartado, menos a própria sessão, e a lista de empresas é buscada de novo.
watch(session, (s) => {
  if (s && !s.active_tenant) {
    queryClient.removeQueries({ predicate: (q) => q.queryKey[0] !== sessionKey[0] })
    void router.replace({ name: 'select-tenant' })
  }
})

// Tempo real só com empresa ativa; ao sair do layout (logout, troca de empresa) o stream fecha.
useRealtime(computed(() => !!session.value?.active_tenant))
</script>

<template>
  <div class="min-h-dvh">
    <header class="border-b border-border bg-surface print:hidden">
      <div class="mx-auto flex h-16 max-w-6xl items-center gap-3 px-4">
        <RouterLink :to="{ name: 'home' }" class="shrink-0 rounded-sm"><AppMark /></RouterLink>
        <span class="hidden h-6 w-px bg-border sm:block" aria-hidden="true" />
        <p class="hidden min-w-0 truncate text-[15px] text-ink-muted sm:block" data-testid="active-tenant">
          {{ session?.active_tenant?.name }}
        </p>
        <div class="ml-auto">
          <!-- Não modal (padrão WAI-ARIA de botão de menu): o modal escondia o resto da tela com aria-hidden. -->
          <DropdownMenuRoot :modal="false">
            <DropdownMenuTrigger
              class="inline-flex h-11 max-w-[11rem] items-center gap-2 rounded-md px-3 text-[15px] text-ink hover:bg-surface-muted sm:max-w-[14rem]"
            >
              <!-- Nome acessível começa pelo texto visível (WCAG 2.5.3): "Ana Proprietária, menu da conta". -->
              <span class="truncate">{{ session?.user.display_name }}</span>
              <span class="sr-only">, menu da conta</span>
              <ChevronDown class="size-4 shrink-0" aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuPortal>
              <DropdownMenuContent align="end" :side-offset="6" class="z-50 min-w-56 rounded-md border border-border bg-surface p-1 text-[15px]">
                <p class="px-3 py-2 text-sm text-ink-muted sm:hidden">{{ session?.active_tenant?.name }}</p>
                <DropdownMenuItem
                  v-if="(tenants.data.value?.length ?? 0) > 1"
                  class="flex h-11 cursor-pointer items-center gap-2 rounded-sm px-3 text-ink outline-none data-[highlighted]:bg-surface-muted"
                  @select="router.push({ name: 'select-tenant' })"
                >
                  <ArrowLeftRight class="size-4" aria-hidden="true" /> Trocar de empresa
                </DropdownMenuItem>
                <DropdownMenuSeparator class="my-1 h-px bg-border" />
                <DropdownMenuItem
                  class="flex h-11 cursor-pointer items-center gap-2 rounded-sm px-3 text-ink outline-none data-[highlighted]:bg-surface-muted"
                  @select="logout.mutate()"
                >
                  <LogOut class="size-4" aria-hidden="true" /> Sair
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenuPortal>
          </DropdownMenuRoot>
        </div>
      </div>
      <nav aria-label="Principal" class="mx-auto flex max-w-6xl gap-1 overflow-x-auto px-2 sm:px-4">
        <RouterLink
          v-for="item in nav"
          :key="item.label"
          :to="item.to"
          class="inline-flex h-11 shrink-0 items-center gap-2 border-b-2 border-transparent px-3 text-[15px] text-ink-muted hover:text-ink"
          active-class="!border-accent !text-ink font-medium"
          exact-active-class="!border-accent !text-ink font-medium"
        >
          <component :is="item.icon" class="size-4" aria-hidden="true" />
          {{ item.label }}
        </RouterLink>
      </nav>
    </header>
    <main class="mx-auto max-w-6xl px-4 py-6 sm:py-8">
      <RouterView />
    </main>
  </div>
</template>
