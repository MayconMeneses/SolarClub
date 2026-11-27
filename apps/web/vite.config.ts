import { readFileSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

// Mesma origem (Especificação Técnica §2.3): a SPA chama /api e /health no próprio host; o Vite repassa para a API Go.
// Alvo explícito em 127.0.0.1: no Windows "localhost" pode resolver para ::1 enquanto a API escuta em IPv4.
const apiTarget = process.env.API_TARGET ?? 'http://127.0.0.1:8080'
const proxy = {
  '/api': { target: apiTarget, changeOrigin: false },
  '/health': { target: apiTarget, changeOrigin: false },
}

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: { port: 5173, strictPort: true, proxy },
  // HTTPS opcional no preview (E2E): o WebKit para Windows não guarda cookie Secure em http://localhost.
  preview: {
    port: Number(process.env.WEB_PORT ?? 4173),
    strictPort: true,
    proxy,
    https: process.env.E2E_TLS_CERT
      ? { cert: readFileSync(process.env.E2E_TLS_CERT), key: readFileSync(process.env.E2E_TLS_KEY ?? '') }
      : undefined,
  },
  build: { sourcemap: false, target: 'es2022' },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.ts'],
    restoreMocks: true,
    // O 1º teste de cada arquivo compila as páginas carregadas sob demanda; a frio isso passou de 5 s (medido).
    testTimeout: 20_000,
  },
})
