<script setup lang="ts">
import type { ProposalVersion } from '@/shared/api/client'
import { formatCents, formatDate, formatDateTime, formatQuantity, versionStatusLabel } from './format'

defineProps<{ version: ProposalVersion }>()
</script>

<template>
  <div class="mt-6">
    <p class="text-[15px] text-ink-muted">
      Versão {{ version.number }} · <span data-testid="version-status">{{ versionStatusLabel[version.status] }}</span>
      <template v-if="version.sent_at"> em {{ formatDateTime(version.sent_at) }}</template>
      · Válida até {{ formatDate(version.valid_until) }}
    </p>
    <div class="relative mt-3 overflow-x-auto rounded-lg border border-border bg-surface" tabindex="0" role="region" :aria-label="`Itens da versão ${version.number}`">
      <table class="w-full min-w-[36rem] text-left text-[15px]">
        <caption class="sr-only">Itens da versão {{ version.number }}</caption>
        <thead class="border-b border-border text-sm text-ink-muted">
          <tr>
            <th scope="col" class="px-4 py-2 font-medium">Item</th>
            <th scope="col" class="px-4 py-2 text-right font-medium">Qtd.</th>
            <th scope="col" class="px-4 py-2 font-medium">Un.</th>
            <th scope="col" class="px-4 py-2 text-right font-medium">Preço unit.</th>
            <th scope="col" class="px-4 py-2 text-right font-medium">Total</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          <tr v-for="l in version.lines" :key="l.position">
            <td class="px-4 py-2 text-ink">{{ l.description }}</td>
            <td class="px-4 py-2 text-right tabular-nums">{{ formatQuantity(l.quantity) }}</td>
            <td class="px-4 py-2">{{ l.unit }}</td>
            <td class="px-4 py-2 text-right tabular-nums">{{ formatCents(l.unit_price_cents) }}</td>
            <td class="px-4 py-2 text-right tabular-nums">{{ formatCents(l.total_cents) }}</td>
          </tr>
        </tbody>
        <tfoot class="border-t border-border">
          <tr>
            <th scope="row" colspan="4" class="px-4 py-2 text-right font-medium">Total</th>
            <td class="px-4 py-2 text-right font-semibold tabular-nums" data-testid="version-total">{{ formatCents(version.total_cents) }}</td>
          </tr>
        </tfoot>
      </table>
    </div>
    <p v-if="version.notes" class="mt-3 whitespace-pre-line text-ink">{{ version.notes }}</p>
  </div>
</template>
