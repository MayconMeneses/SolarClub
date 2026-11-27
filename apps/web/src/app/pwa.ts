// Registra o service worker só no build de produção (nunca no vite dev nem no Vitest). Falha de registro não
// afeta o app: o worker só acelera arquivos públicos e mostra a página offline (ADR 0010).
export function registerServiceWorker(): void {
  if (!import.meta.env.PROD || !('serviceWorker' in navigator)) return
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => undefined)
  })
}
