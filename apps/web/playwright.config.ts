import { defineConfig, devices } from '@playwright/test'

// Rode por `npm run e2e` (e2e/run.mjs prepara API, banco e build). A origem do navegador, o PUBLIC_ORIGIN da API
// e o baseURL precisam ser idênticos (localhost + porta), senão a checagem de Origin recusa as mutações.
const webPort = process.env.WEB_PORT ?? '4173'
// 127.0.0.1 (não localhost): no Windows localhost pode ir para ::1 enquanto o servidor escuta em IPv4.
const baseURL = `https://127.0.0.1:${webPort}`

export default defineConfig({
  testDir: './e2e',
  timeout: 30_000,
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
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
    { name: 'firefox', use: { ...devices['Desktop Firefox'] } },
    { name: 'webkit', use: { ...devices['Desktop Safari'] } },
    { name: 'mobile', use: { ...devices['Pixel 7'], viewport: { width: 360, height: 780 } } },
  ],
})
