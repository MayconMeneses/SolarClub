<script setup lang="ts">
import {
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogOverlay,
  AlertDialogPortal,
  AlertDialogRoot,
  AlertDialogTitle,
} from 'reka-ui'
import UiButton from './UiButton.vue'

// Reka cuida do foco preso, Esc e retorno do foco ao botão de origem.
defineProps<{ title: string; description: string; confirmLabel: string; pending?: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ confirm: [] }>()
</script>

<template>
  <AlertDialogRoot v-model:open="open">
    <AlertDialogPortal>
      <AlertDialogOverlay class="fixed inset-0 bg-black/40" />
      <AlertDialogContent
        class="fixed left-1/2 top-1/2 w-[calc(100vw-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 rounded-lg border border-border bg-surface p-5"
      >
        <AlertDialogTitle class="text-lg font-semibold text-ink">{{ title }}</AlertDialogTitle>
        <AlertDialogDescription class="mt-2 text-[15px] text-ink-muted">{{ description }}</AlertDialogDescription>
        <div class="mt-5 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <AlertDialogCancel as-child>
            <UiButton variant="secondary" :disabled="pending">Cancelar</UiButton>
          </AlertDialogCancel>
          <!-- Botão próprio (não AlertDialogAction): o Action fecha o diálogo no clique, antes da confirmação do
               servidor. Aqui o diálogo fica aberto como "pendente" e quem chama fecha só no sucesso. -->
          <UiButton variant="danger" :loading="pending" @click="emit('confirm')">{{ confirmLabel }}</UiButton>
        </div>
      </AlertDialogContent>
    </AlertDialogPortal>
  </AlertDialogRoot>
</template>
