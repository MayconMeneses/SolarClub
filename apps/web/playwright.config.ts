import { defineConfig, devices } from '@playwright/test'

// Rode por `npm run e2e` (e2e/run.mjs prepara API, banco e build). A origem do navegador, o PUBLIC_ORIGIN da API
// e o baseURL precisam ser idênticos (localhost + porta), senão a checagem de Origin recusa as mutações.
const webPort = process.env.WEB_PORT ?? '4173'
// 127.0.0.1 (não localhost): no Windows localhost pode ir para ::1 enquanto o servidor escuta em IPv4.
const baseURL = `https://127.0.0.1:${webPort}`
const chromiumTrustLocalCert = { args: ['--ignore-certificate-errors'] }

export default defineConfig({
  testDir: './e2e',
  timeout: 30_000,
  // Com 4 projetos em 3 workers, o login (Argon2id) medido na API chegou a p90 1,7 s e máx. 2,7 s, e o WebKit para
  // Windows é lento: 5 s por asserção deram falsos negativos ("Entrando…" na tela). Só a espera aumenta; nenhuma
  // asserção muda.
  expect: { timeout: 10_000 },
  fullyParallel: true,
  // Navegadores e Argon2id disputam CPU: com 8 workers numa máquina de 8 núcleos o login passou de 5 s (medido).
  workers: process.env.CI ? 2 : 3,
  forbidOnly: !!process.env.CI,
  retries: 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  // Certificado autoassinado gerado por execução (e2e/run.mjs), válido só para localhost.
  use: { baseURL, trace: 'retain-on-failure', locale: 'pt-BR', ignoreHTTPSErrors: true },
  webServer: [
    {
      command: `"${process.env.E2E_API_BIN}"`,
      url: `${process.env.API_TARGET}/health/ready`,
      reuseExistingServer: false,
      timeout: 30_000,
      stdout: process.env.E2E_API_LOG ? 'pipe' : 'ignore',
    },
    {
      command: `npx vite preview --host 127.0.0.1 --port ${webPort} --strictPort`,
      url: baseURL,
      ignoreHTTPSErrors: true,
      reuseExistingServer: false,
      timeout: 30_000,
    },
  ],
  // O Chromium recusa registrar service worker quando o certificado é autoassinado, mesmo com ignoreHTTPSErrors;
  // a flag faz o navegador de teste confiar no certificado local (o app e os cookies não mudam).
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'], launchOptions: chromiumTrustLocalCert } },
    { name: 'firefox', use: { ...devices['Desktop Firefox'] } },
    // WebKit para Windows é o mais lento (mesmo teste: ~3x o Chromium); prazo por teste maior só nele.
    { name: 'webkit', timeout: 60_000, use: { ...devices['Desktop Safari'] } },
    { name: 'mobile', use: { ...devices['Pixel 7'], viewport: { width: 360, height: 780 }, launchOptions: chromiumTrustLocalCert } },
  ],
})
