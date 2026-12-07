<script setup lang="ts">
import { computed } from 'vue'
import { useSession } from '@/shared/session/session'

// Exportação (ADR 0028): o arquivo vem direto da API para o computador da pessoa. Link comum, sem o atributo
// "download": o servidor manda Content-Disposition: attachment e a página não sai do lugar (o WebKit de teste no
// Windows ignora o clique em link com "download"). data-download marca o link para a varredura de links do E2E.
// Nada fica guardado no navegador nem em armazenamento; cada pedido é auditado. O servidor decide a permissão, a tela só esconde o que não cabe.
const { can } = useSession()
const canData = computed(() => can('tenant.data.export', 'tenant'))
const canAudit = computed(() => can('tenant.audit.read', 'tenant'))
</script>

<template>
  <section class="max-w-3xl">
    <h1 class="text-2xl font-semibold tracking-tight text-ink">Exportação de dados</h1>
    <p class="text-[15px] text-ink-muted">
      Baixe um arquivo ZIP com uma planilha (CSV) por assunto. Cada exportação fica registrada na auditoria da empresa.
    </p>
    <ul class="mt-6 grid gap-4">
      <li v-if="canData" class="grid gap-2 rounded-lg border border-border bg-surface p-4">
        <h2 class="text-lg font-semibold text-ink">Dados essenciais</h2>
        <p class="text-[15px] text-ink">
          Clientes e contatos, oportunidades, propostas, projetos, vistorias, checklists, instalações, equipamentos, chamados,
          ordens de serviço, membros, a lista de documentos e o acesso ao portal do cliente (contas, convites e documentos
          publicados).
        </p>
        <p class="text-sm text-ink-muted">Os arquivos dos documentos não vão no ZIP. Esta exportação não substitui a cópia de segurança.</p>
        <div>
          <a
            href="/api/v1/exports/data"
            data-download
            class="inline-flex h-11 items-center rounded-md bg-primary px-4 text-[15px] font-medium text-on-primary hover:bg-primary-hover"
          >Baixar dados essenciais</a>
        </div>
      </li>
      <li v-if="canAudit" class="grid gap-2 rounded-lg border border-border bg-surface p-4">
        <h2 class="text-lg font-semibold text-ink">Auditoria</h2>
        <p class="text-[15px] text-ink">Quem fez o quê e quando, incluindo tentativas negadas.</p>
        <div>
          <a
            href="/api/v1/exports/audit"
            data-download
            class="inline-flex h-11 items-center rounded-md border border-border-strong bg-surface px-4 text-[15px] font-medium text-ink hover:bg-surface-muted"
          >Baixar auditoria</a>
        </div>
      </li>
      <li v-if="!canData && !canAudit" class="text-[15px] text-ink-muted">Você não tem permissão para exportar dados desta empresa.</li>
    </ul>
  </section>
</template>
