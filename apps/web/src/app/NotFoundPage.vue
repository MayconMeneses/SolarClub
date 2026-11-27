<template>
  <main class="flex min-h-dvh items-center justify-center px-4">
    <div class="max-w-sm text-center">
      <p class="text-sm font-medium text-accent">Erro 404</p>
      <h1 class="mt-2 text-2xl font-semibold tracking-tight text-ink">Página não encontrada</h1>
      <p class="mt-2 text-[15px] text-ink-muted">O endereço pode ter mudado ou estar incompleto.</p>
      <RouterLink :to="{ name: 'home' }" class="mt-6 inline-flex h-11 items-center rounded-md bg-primary px-4 font-medium text-on-primary">
        Ir para o início
      </RouterLink>
    </div>
  </main>
</template>
