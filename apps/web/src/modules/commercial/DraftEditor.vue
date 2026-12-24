<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { api, call, type ProposalLineInput, type ProposalVersion } from '@/shared/api/client'
import { useSessionStore } from '@/shared/session/store'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import UiConfirmDialog from '@/shared/ui/UiConfirmDialog.vue'
import UiTextArea from '@/shared/ui/UiTextArea.vue'
import UiTextField from '@/shared/ui/UiTextField.vue'
import { commercialError } from './errors'
import { centsToInput, formatCents, formatQuantity, parseMoney, parseQuantity } from './format'

const props = defineProps<{ proposalId: string; version: ProposalVersion }>()
const emit = defineEmits<{ changed: [] }>()
const store = useSessionStore()

type Row = { description: string; quantity: string; unit: string; price: string }
const rows = ref<Row[]>(
  props.version.lines.map((l) => ({ description: l.description, quantity: formatQuantity(l.quantity), unit: l.unit, price: centsToInput(l.unit_price_cents) })),
)
const validUntil = ref(props.version.valid_until ?? '')
const notes = ref(props.version.notes ?? '')
const problem = ref('')
const inputCls = 'h-11 w-full rounded-md border border-border-strong bg-surface px-3 text-[15px] text-ink'

function addRow() {
  rows.value.push({ description: '', quantity: '1', unit: 'un', price: '' })
}

/** Converte as linhas para o contrato; a primeira inválida vira mensagem e nada é enviado. */
function toLines(): ProposalLineInput[] | undefined {
  const out: ProposalLineInput[] = []
  for (const [i, r] of rows.value.entries()) {
    const quantity = parseQuantity(r.quantity)
    const price = parseMoney(r.price)
    if (!r.description.trim() || !r.unit.trim() || quantity === undefined || price == null) {
      problem.value = `Confira o item ${i + 1}: descrição, quantidade maior que zero (até 3 casas), unidade e preço.`
      return undefined
    }
    out.push({ description: r.description.trim(), quantity, unit: r.unit.trim(), unit_price_cents: price })
  }
  problem.value = ''
  return out
}
// Prévia do total na tela; o valor que vale é o calculado pelo servidor (ADR 0011 H9).
const preview = computed(() =>
  rows.value.reduce((sum, r) => {
    const q = Number(parseQuantity(r.quantity) ?? 0)
    const p = parseMoney(r.price) ?? 0
    return sum + Math.round(q * p)
  }, 0),
)

// A revisão vem da resposta de cada gravação, sem esperar a releitura: salvar e enviar em seguida não pode virar 409.
const revision = ref(props.version.revision)
watch(() => props.version.revision, (r) => (revision.value = Math.max(revision.value, r)))
function body(lines: ProposalLineInput[]) {
  return { revision: revision.value, valid_until: validUntil.value || null, notes: notes.value.trim() || null, lines }
}
const path = computed(() => ({ proposalId: props.proposalId, number: props.version.number }))
async function put(lines: ProposalLineInput[]) {
  const saved = await call(() =>
    api.PUT('/api/v1/proposals/{proposalId}/versions/{number}', { params: { path: path.value, header: store.csrfHeader() }, body: body(lines) }),
  )
  revision.value = saved.revision
}
const save = useMutation({
  mutationFn: put,
  onSuccess: () => emit('changed'),
})
const confirmSend = ref(false)
const send = useMutation({
  mutationFn: async (lines: ProposalLineInput[]) => {
    await put(lines)
    return call(() => api.POST('/api/v1/proposals/{proposalId}/versions/{number}/send', { params: { path: path.value, header: store.csrfHeader() } }))
  },
  onSuccess: () => {
    confirmSend.value = false
    emit('changed')
  },
  onError: () => {
    confirmSend.value = false
    emit('changed') // o rascunho pode ter sido salvo antes da falha: recarrega a revisão (o editor continua montado)
  },
})
function onSave() {
  const lines = toLines()
  if (lines) save.mutate(lines)
}
// Antes de abrir a confirmação: sem itens ou sem validade o servidor recusaria o envio (ADR 0011 H11).
function askSend() {
  if (rows.value.length === 0) {
    problem.value = 'Inclua pelo menos um item antes de enviar.'
    return
  }
  if (!validUntil.value) {
    problem.value = 'Informe até quando a proposta vale antes de enviar.'
    return
  }
  if (toLines()) confirmSend.value = true
}
function onSend() {
  const lines = toLines()
  if (lines) send.mutate(lines)
}
</script>

<template>
  <form class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-4" novalidate @submit.prevent="onSave">
    <p class="text-[15px] text-ink-muted">Versão {{ version.number }} · Rascunho (só esta versão pode ser editada)</p>
    <div class="relative overflow-x-auto rounded-lg border border-border bg-surface">
      <table class="w-full min-w-[44rem] text-left text-[15px]">
        <caption class="sr-only">Itens do rascunho</caption>
        <thead class="border-b border-border text-sm text-ink-muted">
          <tr>
            <th scope="col" class="px-3 py-2 font-medium">Item</th>
            <th scope="col" class="w-28 px-3 py-2 font-medium">Qtd.</th>
            <th scope="col" class="w-24 px-3 py-2 font-medium">Un.</th>
            <th scope="col" class="w-40 px-3 py-2 font-medium">Preço unit. (R$)</th>
            <th scope="col" class="w-24 px-3 py-2"><span class="sr-only">Ações</span></th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          <tr v-for="(r, i) in rows" :key="i">
            <td class="px-3 py-2"><input v-model="r.description" :class="inputCls" maxlength="300" :aria-label="`Descrição do item ${i + 1}`" /></td>
            <td class="px-3 py-2"><input v-model="r.quantity" :class="inputCls" inputmode="decimal" :aria-label="`Quantidade do item ${i + 1}`" /></td>
            <td class="px-3 py-2"><input v-model="r.unit" :class="inputCls" maxlength="20" :aria-label="`Unidade do item ${i + 1}`" /></td>
            <td class="px-3 py-2"><input v-model="r.price" :class="inputCls" inputmode="decimal" :aria-label="`Preço unitário do item ${i + 1}`" /></td>
            <td class="px-3 py-2"><UiButton size="sm" variant="secondary" :aria-label="`Remover item ${i + 1}`" @click="rows.splice(i, 1)">Remover</UiButton></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <UiButton variant="secondary" size="sm" @click="addRow">Adicionar item</UiButton>
      <p class="text-[15px] text-ink">Total previsto: <strong class="tabular-nums" data-testid="draft-total">{{ formatCents(preview) }}</strong></p>
    </div>
    <div class="grid gap-3 sm:grid-cols-[12rem_1fr]">
      <UiTextField v-model="validUntil" label="Válida até" type="date" />
      <UiTextArea v-model="notes" label="Observações (opcional)" maxlength="4000" />
    </div>
    <UiAlert v-if="problem" tone="danger">{{ problem }}</UiAlert>
    <UiAlert v-else-if="save.isError.value || send.isError.value" tone="danger">{{ commercialError(save.error.value ?? send.error.value) }}</UiAlert>
    <div class="flex flex-wrap gap-3">
      <UiButton type="submit" variant="secondary" :disabled="send.isPending.value" :loading="save.isPending.value">Salvar rascunho</UiButton>
      <UiButton :disabled="save.isPending.value" :loading="send.isPending.value" @click="askSend">Enviar versão</UiButton>
    </div>
    <UiConfirmDialog
      v-model:open="confirmSend"
      title="Enviar esta versão?"
      description="Depois de enviada, a versão e os itens não podem mais ser alterados. Para mudar, crie uma versão nova."
      confirm-label="Enviar versão"
      :pending="send.isPending.value"
      @confirm="onSend"
    />
  </form>
</template>
