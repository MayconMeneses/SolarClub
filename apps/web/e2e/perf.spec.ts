import { expect, test } from '@playwright/test'

// Desempenho medido no navegador (APIs PerformanceObserver), build de produção local, sem limitação de rede/CPU.
// Não é dado de campo nem Lighthouse: é um piso para pegar regressão grosseira (peso e layout instável).
test('entrada: LCP, CLS e peso transferido dentro do orçamento (Chromium)', async ({ page, browserName }, testInfo) => {
  test.skip(browserName !== 'chromium' || testInfo.project.name !== 'chromium', 'métricas só no Chromium desktop')
  const client = await page.context().newCDPSession(page)
  await client.send('Network.enable')
  await client.send('Network.setCacheDisabled', { cacheDisabled: true })
  let bytes = 0
  client.on('Network.loadingFinished', (e: { encodedDataLength: number }) => {
    bytes += e.encodedDataLength
  })
  await page.addInitScript(() => {
    const w = window as unknown as { __lcp: number; __cls: number }
    w.__lcp = 0
    w.__cls = 0
    new PerformanceObserver((list) => {
      for (const e of list.getEntries()) w.__lcp = e.startTime
    }).observe({ type: 'largest-contentful-paint', buffered: true })
    new PerformanceObserver((list) => {
      for (const e of list.getEntries() as (PerformanceEntry & { value: number; hadRecentInput: boolean })[]) {
        if (!e.hadRecentInput) w.__cls += e.value
      }
    }).observe({ type: 'layout-shift', buffered: true })
  })
  await page.goto('/entrar', { waitUntil: 'networkidle' })
  await expect(page.getByRole('heading', { name: 'Entrar' })).toBeVisible()
  const m = await page.evaluate(() => {
    const w = window as unknown as { __lcp: number; __cls: number }
    return { lcp: w.__lcp, cls: w.__cls }
  })
  testInfo.annotations.push({ type: 'medida', description: `LCP ${Math.round(m.lcp)} ms, CLS ${m.cls.toFixed(3)}, ${Math.round(bytes / 1024)} KB` })
  console.log(`[perf] entrada: LCP ${Math.round(m.lcp)} ms, CLS ${m.cls.toFixed(3)}, transferido ${Math.round(bytes / 1024)} KB`)
  expect(m.lcp).toBeLessThan(2500)
  expect(m.cls).toBeLessThan(0.1)
  // Orçamento de peso da tela de entrada, sem cache, contando só a página (downloads do service worker ficam fora): 400 KB.
  expect(bytes).toBeLessThan(400 * 1024)
})
