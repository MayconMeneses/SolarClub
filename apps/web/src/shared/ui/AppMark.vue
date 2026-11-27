<template>
  <!-- Marca provisória: o nome comercial ainda não foi definido (Especificação Técnica §0.2). -->
  <span class="inline-flex items-center gap-2 font-semibold tracking-tight text-ink">
    <svg viewBox="0 0 32 32" class="size-7" aria-hidden="true">
      <rect width="32" height="32" rx="7" class="fill-primary" />
      <circle cx="16" cy="16" r="6" class="fill-energy-solar" />
      <path
        d="M16 4v4M16 24v4M4 16h4M24 16h4M7.5 7.5l2.8 2.8M21.7 21.7l2.8 2.8M7.5 24.5l2.8-2.8M21.7 10.3l2.8-2.8"
        class="stroke-energy-solar"
        stroke-width="2"
        stroke-linecap="round"
      />
    </svg>
    <!-- Abaixo de 360 px o nome some (o ícone continua com rótulo acessível no link). -->
    <span class="max-[359px]:sr-only">Operação solar</span>
  </span>
</template>
