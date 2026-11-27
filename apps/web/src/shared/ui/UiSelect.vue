<script setup lang="ts" generic="T extends string">
import { useId } from 'vue'

defineOptions({ inheritAttrs: false })
defineProps<{ label: string; options: readonly { value: T; label: string }[]; error?: string }>()
const model = defineModel<T>({ required: true })
const id = useId()
</script>

<template>
  <div class="flex flex-col gap-1.5">
    <label :for="id" class="text-sm font-medium text-ink">{{ label }}</label>
    <select
      :id="id"
      v-model="model"
      v-bind="$attrs"
      :aria-invalid="error ? 'true' : undefined"
      :aria-describedby="error ? `${id}-error` : undefined"
      class="h-11 w-full rounded-md border bg-surface px-3 text-[15px] text-ink"
      :class="error ? 'border-danger' : 'border-border-strong'"
    >
      <option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</option>
    </select>
    <p v-if="error" :id="`${id}-error`" class="text-sm text-danger">{{ error }}</p>
  </div>
</template>
