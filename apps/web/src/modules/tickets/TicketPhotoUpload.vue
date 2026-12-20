<script setup lang="ts">
import { useMutation } from '@tanstack/vue-query'
import { ref, useId } from 'vue'
import { withoutMetadata } from '@/shared/imageMetadata'
import UiAlert from '@/shared/ui/UiAlert.vue'
import UiButton from '@/shared/ui/UiButton.vue'
import { putFile, sha256Hex } from '@/shared/upload'

// Envio de foto no chamado, igual para o cliente (ADR 0033) e para a equipe (ADR 0043): remove os metadados na tela,
// pede o link, envia, confere o SHA-256. Quem usa diz para onde vai e como explicar o erro.
type ContentType = 'image/jpeg' | 'image/png'
const props = defineProps<{
  title: string
  label: string
  intent: (body: { original_name: string; content_type: ContentType; size: number }) => Promise<{ id: string; upload_url: string }>
  complete: (photoId: string, sha256: string) => Promise<unknown>
  errorText: (err: unknown) => string
}>()
const emit = defineEmits<{ changed: [] }>()
const maxBytes = 10 * 1024 * 1024
const inputId = useId()
const input = ref<HTMLInputElement | null>(null)
const failure = ref('')

const upload = useMutation({
  mutationFn: async (original: File) => {
    const f = await withoutMetadata(original)
    const contentType = f.type as ContentType
    const sha256 = await sha256Hex(f)
    const intent = await props.intent({ original_name: f.name, content_type: contentType, size: f.size })
    await putFile(intent.upload_url, f, contentType)
    await props.complete(intent.id, sha256)
  },
  onError: (err) => (failure.value = props.errorText(err)),
  onSettled: () => {
    if (input.value) input.value.value = ''
    emit('changed')
  },
})
function submit() {
  const f = input.value?.files?.[0]
  failure.value = ''
  if (!f) failure.value = 'Escolha uma foto.'
  else if (f.type !== 'image/jpeg' && f.type !== 'image/png') failure.value = 'Envie a foto em JPG ou PNG.'
  else if (f.size === 0 || f.size > maxBytes) failure.value = 'A foto precisa ter até 10 MB.'
  else upload.mutate(f)
}
</script>

<template>
  <form class="grid min-w-0 gap-2" novalidate @submit.prevent="submit">
    <label :for="inputId" class="text-sm font-medium text-ink">{{ label }} (JPG ou PNG, até 10 MB)</label>
    <div class="flex min-w-0 flex-wrap items-center gap-2">
      <input :id="inputId" ref="input" type="file" accept="image/jpeg,image/png" class="min-h-11 w-full min-w-0 text-[15px] text-ink sm:w-auto" :disabled="upload.isPending.value" />
      <UiButton type="submit" size="sm" variant="secondary" :aria-label="`Enviar foto em ${title}`" :loading="upload.isPending.value">Enviar foto</UiButton>
    </div>
    <p class="text-xs text-ink-muted">A localização gravada na foto é removida antes do envio.</p>
    <UiAlert v-if="failure" tone="danger">{{ failure }}</UiAlert>
  </form>
</template>
