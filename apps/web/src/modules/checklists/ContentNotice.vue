<script setup lang="ts">
import UiAlert from '@/shared/ui/UiAlert.vue'
</script>

<template>
  <!-- Especificação §12: o sistema não fornece conteúdo de segurança; quem escreve e aprova é a empresa. -->
  <UiAlert tone="info" data-testid="checklist-notice">
    O conteúdo dos checklists é escrito e aprovado pela sua empresa. O sistema não fornece regras técnicas ou de segurança
    (por exemplo, NR-10 ou NR-35) e não substitui o profissional habilitado. Ao publicar, informe de onde vêm os requisitos.
  </UiAlert>
</template>
