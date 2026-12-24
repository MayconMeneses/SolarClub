<script setup lang="ts">
import { onScopeDispose, ref, watch } from 'vue'
import UiTextField from './UiTextField.vue'

// Busca das listas (ADR 0047): espera a pessoa parar de digitar antes de consultar o servidor; Enter busca na hora.
defineProps<{ label: string }>()
const model = defineModel<string>({ required: true })
const text = ref(model.value)
let timer: ReturnType<typeof setTimeout> | undefined
function apply() {
  clearTimeout(timer)
  model.value = text.value.trim()
}
watch(text, () => {
  clearTimeout(timer)
  timer = setTimeout(apply, 300)
})
onScopeDispose(() => clearTimeout(timer))
</script>

<template>
  <form role="search" @submit.prevent="apply">
    <UiTextField v-model="text" :label="label" type="search" maxlength="100" autocomplete="off" />
  </form>
</template>
