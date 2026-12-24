<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import { useId } from 'vue'
import UiButton from './UiButton.vue'

// Formulário que só aparece quando a pessoa pede. v-show, e não v-if: fechar não apaga o que já foi digitado.
withDefaults(defineProps<{ label: string; context?: string; alwaysOpen?: boolean }>(), { context: undefined, alwaysOpen: false })
const open = defineModel<boolean>('open', { default: false })
const id = useId()
</script>

<template>
  <div>
    <UiButton
      v-if="!alwaysOpen"
      variant="secondary"
      :aria-expanded="open"
      :aria-controls="id"
      :aria-label="context ? `${label}: ${context}` : undefined"
      @click="open = !open"
    >
      {{ label }}
      <ChevronDown class="size-4 transition-transform duration-150" :class="open && 'rotate-180'" aria-hidden="true" />
    </UiButton>
    <div v-show="open || alwaysOpen" :id="id" :class="!alwaysOpen && 'mt-3'"><slot /></div>
  </div>
</template>
