<script setup lang="ts">
import { Label } from 'reka-ui'
import { useId } from 'vue'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ label: string; error?: string; hint?: string }>()
const model = defineModel<string>({ required: true })
const id = useId()
const describedBy = [props.hint ? `${id}-hint` : '', props.error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined
</script>

<template>
  <div class="flex flex-col gap-1.5">
    <Label :for="id" class="text-sm font-medium text-ink">{{ label }}</Label>
    <div class="relative flex items-center">
      <input
        :id="id"
        v-model="model"
        v-bind="$attrs"
        :aria-invalid="error ? 'true' : undefined"
        :aria-describedby="describedBy"
        class="h-11 w-full rounded-md border bg-surface px-3 text-[15px] text-ink placeholder:text-ink-muted"
        :class="error ? 'border-danger' : 'border-border-strong'"
      />
      <slot name="trailing" />
    </div>
    <p v-if="hint && !error" :id="`${id}-hint`" class="text-sm text-ink-muted">{{ hint }}</p>
    <p v-if="error" :id="`${id}-error`" class="text-sm text-danger">{{ error }}</p>
  </div>
</template>
