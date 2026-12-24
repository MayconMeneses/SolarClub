<script setup lang="ts">
import type { ProposalVersion } from '@/shared/api/client'
import { formatCents, formatDate, formatDay, formatQuantity } from './format'

// Folha da proposta: só aparece na impressão (ou no "Salvar como PDF" do navegador). Traz exatamente o que a versão
// registrou, sem nenhuma condição que não esteja nela (ADR 0048).
defineProps<{ company: string; code: string; title: string; customer: string; version: ProposalVersion }>()
</script>

<template>
  <article class="hidden text-[11pt] leading-normal text-ink print:block" data-testid="proposal-print">
    <header class="flex items-start justify-between gap-8 border-b-2 border-ink pb-4">
      <p class="text-xl font-semibold">{{ company }}</p>
      <div class="text-right">
        <p class="font-semibold">Proposta {{ code }}</p>
        <p>Versão {{ version.number }}<template v-if="version.sent_at"> · {{ formatDay(version.sent_at) }}</template></p>
      </div>
    </header>
    <h1 class="mt-6 break-words text-2xl font-semibold">{{ title }}</h1>
    <dl class="mt-3 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
      <dt class="text-ink-muted">Cliente</dt>
      <dd class="break-words">{{ customer }}</dd>
      <dt class="text-ink-muted">Válida até</dt>
      <dd>{{ formatDate(version.valid_until) }}</dd>
    </dl>
    <table class="mt-6 w-full text-left">
      <caption class="sr-only">Itens da proposta</caption>
      <thead>
        <tr class="border-b border-ink">
          <th scope="col" class="py-2 pr-3 font-semibold">Item</th>
          <th scope="col" class="px-3 py-2 text-right font-semibold">Qtd.</th>
          <th scope="col" class="px-3 py-2 font-semibold">Un.</th>
          <th scope="col" class="px-3 py-2 text-right font-semibold">Preço unit.</th>
          <th scope="col" class="py-2 pl-3 text-right font-semibold">Total</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="l in version.lines" :key="l.position" class="break-inside-avoid border-b border-border align-top">
          <td class="py-2 pr-3 break-words">{{ l.description }}</td>
          <td class="px-3 py-2 text-right tabular-nums">{{ formatQuantity(l.quantity) }}</td>
          <td class="px-3 py-2">{{ l.unit }}</td>
          <td class="px-3 py-2 text-right whitespace-nowrap tabular-nums">{{ formatCents(l.unit_price_cents) }}</td>
          <td class="py-2 pl-3 text-right whitespace-nowrap tabular-nums">{{ formatCents(l.total_cents) }}</td>
        </tr>
      </tbody>
    </table>
    <p class="mt-4 flex break-inside-avoid justify-end gap-6 text-lg font-semibold">
      <span>Total</span><span class="tabular-nums">{{ formatCents(version.total_cents) }}</span>
    </p>
    <section v-if="version.notes" class="mt-6">
      <h2 class="font-semibold">Condições e observações</h2>
      <p class="mt-1 break-words whitespace-pre-line">{{ version.notes }}</p>
    </section>
  </article>
</template>
