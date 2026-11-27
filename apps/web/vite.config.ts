import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import type { Plugin } from 'vite'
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

// Arquivos públicos (public/) que o service worker guarda além dos assets com hash do build.
const swPublicFiles = [
  '/offline.html',
  '/offline.css',
  '/icons/favicon-32.png',
  '/manifest.webmanifest',
  '/icons/icon-192.png',
  '/icons/icon-512.png',
  '/icons/maskable-512.png',
  '/icons/apple-touch-icon.png',
]

// Gera dist/sw.js a partir de src/pwa/sw.js com a lista exata do build (ADR 0010). A versão muda quando qualquer
// arquivo guardado ou o próprio worker muda, o que troca o nome do cache e apaga o anterior.
function serviceWorker(): Plugin {
  const read = (path: string) => readFileSync(fileURLToPath(new URL(path, import.meta.url)))
  return {
    name: 'solar-service-worker',
    apply: 'build',
    generateBundle(_options, bundle) {
      const source = read('./src/pwa/sw.js').toString('utf8')
      const hash = createHash('sha256').update(source)
      for (const file of swPublicFiles) hash.update(file).update(read(`./public${file}`))
      // Fontes só dos alfabetos latinos (pt-BR); os outros subconjuntos (~85 KB) só baixam se alguma tela precisar.
      const assets = Object.keys(bundle)
        .filter((f) => f.startsWith('assets/') && !(f.endsWith('.woff2') && !f.includes('-latin-')))
        .map((f) => `/${f}`)
      for (const file of assets.sort()) hash.update(file)
      const precache = [...swPublicFiles, ...assets]
      const header = `const PRECACHE = ${JSON.stringify(precache)}
const VERSION = '${hash.digest('hex').slice(0, 16)}'
`
      this.emitFile({ type: 'asset', fileName: 'sw.js', source: header + source })
    },
  }
}

// Cabeçalhos de segurança do build servido (preview/E2E). Produção repete estes valores no servidor de arquivos
// quando a hospedagem for definida. Sem 'unsafe-inline': o E2E falha em qualquer violação de CSP.
const securityHeaders = {
  'Content-Security-Policy': [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self'",
    "img-src 'self' data:",
    "font-src 'self'",
    "connect-src 'self'",
    "worker-src 'self'",
    "manifest-src 'self'",
    "object-src 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join('; '),
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'same-origin',
}

export default defineConfig({
  plugins: [vue(), tailwindcss(), serviceWorker()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: { port: 5173, strictPort: true, proxy },
  // HTTPS opcional no preview (E2E): o WebKit para Windows não guarda cookie Secure em http://localhost.
  preview: {
    port: Number(process.env.WEB_PORT ?? 4173),
    strictPort: true,
    proxy,
    headers: securityHeaders,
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
