/* global PRECACHE, VERSION */
// Service worker online-first (ADR 0010). PRECACHE e VERSION são injetados no build (plugin em vite.config.ts).
//
// Regras:
// - Guarda só arquivos públicos do build (assets com hash, ícones, manifesto e a página offline). Nada é gravado
//   em tempo de execução: o conteúdo do cache é exatamente a lista do build.
// - /api e /health nunca passam pelo worker (sem respondWith): dados da empresa, sessão e o stream SSE vão direto
//   para a rede, como se o worker não existisse.
// - Navegação vai sempre para a rede; sem rede, mostra offline.html (estática). Nunca serve uma tela da aplicação
//   guardada.
// - Versão nova espera as abas antigas fecharem (sem skipWaiting): uma aba aberta não perde os chunks que usa.
const CACHE = `solar-public-${VERSION}`
const PREFIX = 'solar-public-'
const precached = new Set(PRECACHE)

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(CACHE).then((cache) => cache.addAll(PRECACHE)))
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith(PREFIX) && k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return
  const url = new URL(req.url)
  if (url.origin !== self.location.origin) return
  if (url.pathname.startsWith('/api/') || url.pathname === '/health') return

  if (req.mode === 'navigate') {
    // cache: 'no-store': sem isso o fetch do worker pode responder com o index.html do cache HTTP estando offline
    // (achado no E2E: app abria sem dados em vez da página offline). Navegação vai sempre para a rede.
    event.respondWith(fetch(req, { cache: 'no-store' }).catch(() => caches.match('/offline.html', { cacheName: CACHE })))
    return
  }
  if (precached.has(url.pathname)) {
    event.respondWith(caches.match(url.pathname, { cacheName: CACHE }).then((hit) => hit ?? fetch(req)))
  }
})
