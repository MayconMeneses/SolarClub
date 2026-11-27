// Orquestra o E2E sobre o build de produção (vite preview) e a API Go compilada, no banco solar_dev
// com dados sintéticos novos a cada execução. Nunca usa solar_test (os testes Go recriam aquele schema).
//
//   npm run e2e            todos os navegadores (WebKit numa passada separada)
//   npm run e2e -- --project=chromium
import { execFileSync, spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { homedir, tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const web = resolve(here, '..')
const api = resolve(web, '../api')
const envFile = join(homedir(), '.solar-dev', 'dev.env')

const devEnv = Object.fromEntries(
  readFileSync(envFile, 'utf8')
    .split(/\r?\n/)
    .filter((l) => /^[A-Z_]+=/.test(l))
    .map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]),
)
const run = (cmd, args, opts = {}) => execFileSync(cmd, args, { stdio: ['ignore', 'pipe', 'inherit'], encoding: 'utf8', ...opts })

const apiBin = join(api, 'bin', process.platform === 'win32' ? 'api.exe' : 'api')
console.log('[e2e] compilando a API…')
run('go', ['build', '-o', apiBin, './cmd/api'], { cwd: api })
console.log('[e2e] migrations em solar_dev…')
run('go', ['run', './cmd/migrate', 'up'], { cwd: api, env: { ...process.env, DATABASE_OWNER_URL: devEnv.DATABASE_OWNER_URL } })

// Senha sintética gerada por execução; vai só para o ambiente dos processos de teste.
const password = `frase e2e ${randomBytes(12).toString('hex')}`
console.log('[e2e] criando cenário sintético…')
const seed = run('go', ['run', './cmd/seed-e2e'], { cwd: api, env: { ...process.env, DATABASE_URL: devEnv.DATABASE_URL, SEED_PASSWORD: password } })
writeFileSync(join(here, '.seed.json'), seed)

console.log('[e2e] build de produção do frontend…')
run(process.platform === 'win32' ? 'npm.cmd' : 'npm', ['run', 'build'], { cwd: web, shell: process.platform === 'win32' })

// Certificado autoassinado para https://localhost (script oficial do Go, só biblioteca padrão), fora do repositório.
const tlsDir = mkdtempSync(join(tmpdir(), 'solar-e2e-tls-'))
const goroot = run('go', ['env', 'GOROOT']).trim()
run('go', ['run', join(goroot, 'src', 'crypto', 'tls', 'generate_cert.go'), '--host', 'localhost,127.0.0.1', '--duration', '24h'], { cwd: tlsDir })

const webPort = '4173'
const apiAddr = '127.0.0.1:18081'
const env = {
  ...process.env,
  E2E_PASSWORD: password,
  E2E_API_BIN: apiBin,
  WEB_PORT: webPort,
  API_TARGET: `http://${apiAddr}`,
  // Configuração da API do E2E (processo separado, porta própria).
  DATABASE_URL: devEnv.DATABASE_URL,
  HTTP_ADDR: apiAddr,
  PUBLIC_ORIGIN: `https://127.0.0.1:${webPort}`,
  E2E_TLS_CERT: join(tlsDir, 'cert.pem'),
  E2E_TLS_KEY: join(tlsDir, 'key.pem'),
  CSRF_SECRET: randomBytes(32).toString('base64'),
  LOGIN_LIMIT_PER_IP: '1000',
  LOGIN_LIMIT_PER_EMAIL: '200',
  LOG_LEVEL: process.env.E2E_API_LOG ? 'info' : 'warn',
}
// Sem --project: duas passadas. O WebKit para Windows fecha sozinho sob carga junto com os outros navegadores
// ("Page closed" no meio do teste); isolado passou 11/11. Com --project, uma passada só, como pedido.
const args = process.argv.slice(2)
const passes = args.some((a) => a.startsWith('--project'))
  ? [args]
  : [
      ['--project=chromium', '--project=firefox', '--project=mobile', '--output=test-results/principal', ...args],
      ['--project=webkit', '--output=test-results/webkit', ...args],
    ]
let status = 0
for (const pass of passes) {
  console.log(`[e2e] playwright ${pass.join(' ')}`)
  const res = spawnSync(process.platform === 'win32' ? 'npx.cmd' : 'npx', ['playwright', 'test', ...pass], {
    cwd: web,
    env,
    stdio: 'inherit',
    shell: process.platform === 'win32',
  })
  if ((res.status ?? 1) !== 0) status = res.status ?? 1
}
rmSync(tlsDir, { recursive: true, force: true })
process.exit(status)
