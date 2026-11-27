<script setup lang="ts">
import { computed } from 'vue'
import { useSession } from '@/shared/session/session'
import { permissionLabel } from '@/shared/session/permissions'

const { session } = useSession()
const permissions = computed(() => (session.value?.permissions ?? []).map((p) => ({ ...p, label: permissionLabel(p.code) })))
</script>

<template>
  <section>
    <h1 class="text-2xl font-semibold tracking-tight text-ink">{{ session?.active_tenant?.name }}</h1>
    <p class="mt-1 text-[15px] text-ink-muted">Você entrou como {{ session?.user.display_name }}.</p>

    <div class="mt-8 grid gap-6 lg:grid-cols-[2fr_1fr]">
      <section class="rounded-lg border border-border bg-surface p-5" aria-labelledby="next-title">
        <h2 id="next-title" class="text-base font-semibold text-ink">O que já está disponível</h2>
        <ul class="mt-3 flex flex-col gap-2 text-[15px] text-ink-muted">
          <li>Entrada segura e troca entre empresas.</li>
          <li>Gestão dos membros da empresa, para quem tem permissão.</li>
        </ul>
        <p class="mt-4 text-[15px] text-ink-muted">
          Clientes, propostas, projetos e campo entram nas próximas versões. Nenhum dado de exemplo é mostrado aqui.
        </p>
      </section>

      <section class="rounded-lg border border-border bg-surface p-5" aria-labelledby="access-title">
        <h2 id="access-title" class="text-base font-semibold text-ink">Seu acesso nesta empresa</h2>
        <p v-if="permissions.length === 0" class="mt-3 text-[15px] text-ink-muted">Nenhuma permissão atribuída.</p>
        <ul v-else class="mt-3 flex flex-col divide-y divide-border text-[15px]" data-testid="my-permissions">
          <li v-for="p in permissions" :key="p.code" class="flex items-baseline justify-between gap-3 py-2">
            <span class="text-ink">{{ p.label }}</span>
            <span class="shrink-0 text-sm text-ink-muted">{{ p.scope === 'tenant' ? 'toda a empresa' : p.scope === 'self' ? 'só os seus' : 'por projeto' }}</span>
          </li>
        </ul>
      </section>
    </div>
  </section>
</template>
