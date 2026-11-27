<script setup lang="ts">
import { CircleAlert, CircleCheck, Info, TriangleAlert } from '@lucide/vue'
import { computed } from 'vue'

const props = withDefaults(defineProps<{ tone?: 'info' | 'success' | 'warning' | 'danger' }>(), { tone: 'info' })
const style = computed(
  () =>
    ({
      info: { cls: 'border-border bg-surface-muted text-ink', icon: Info },
      success: { cls: 'border-success/30 bg-success-bg text-success', icon: CircleCheck },
      warning: { cls: 'border-warning/30 bg-warning-bg text-warning', icon: TriangleAlert },
      danger: { cls: 'border-danger/30 bg-danger-bg text-danger', icon: CircleAlert },
    })[props.tone],
)
</script>

<template>
  <div
    :role="tone === 'danger' || tone === 'warning' ? 'alert' : 'status'"
    class="flex items-start gap-3 rounded-md border px-3.5 py-3 text-sm"
    :class="style.cls"
  >
    <component :is="style.icon" class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
    <div class="min-w-0 flex-1"><slot /></div>
  </div>
</template>
