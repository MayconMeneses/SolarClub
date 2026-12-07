// Orquestra o E2E sobre o build de produção (vite preview) e a API Go compilada, no banco próprio solar_e2e
// (recriado a cada execução, com dados sintéticos). Nunca usa solar_dev (demonstração) nem solar_test (testes Go).
//
//   npm run e2e            todos os navegadores (WebKit numa passada separada)
//   npm run e2e -- --project=chromium
import { execFileSync, spawn, spawnSync } from 'node:child_process'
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

const exe = process.platform === 'win32' ? '.exe' : ''

// Banco próprio do E2E (revisão de segurança F5, ADR 0030): solar_e2e, recriado do zero a cada execução, com os
// mesmos papéis de solar_dev. Assim o E2E não mistura dados com a demonstração (solar_dev) nem com os testes Go
// (solar_test). O nome é fixo aqui de propósito: o DROP nunca pode apontar para outro banco.
const E2E_DB = 'solar_e2e'
const toE2E = (url) => {
  const out = url.replace('/solar_dev?', `/${E2E_DB}?`)
  if (out === url) throw new Error('[e2e] URL de solar_dev fora do formato esperado em dev.env')
  return out
}
const e2eOwnerUrl = toE2E(devEnv.DATABASE_OWNER_URL)
const e2eAppUrl = toE2E(devEnv.DATABASE_URL)
const psql = join(homedir(), '.solar-dev', 'pgsql', 'bin', `psql${exe}`)
const port = new URL(devEnv.DATABASE_URL).port
const asSuperuser = (sql, db = 'postgres') =>
  run(psql, ['-h', '127.0.0.1', '-p', port, '-U', 'postgres', '-d', db, '-v', 'ON_ERROR_STOP=1', '-q', '-c', sql], {
    env: { ...process.env, PGPASSWORD: devEnv.PG_SUPERUSER_PASSWORD },
  })
console.log(`[e2e] recriando o banco ${E2E_DB}…`)
asSuperuser(`DROP DATABASE IF EXISTS ${E2E_DB} WITH (FORCE);`)
asSuperuser(`CREATE DATABASE ${E2E_DB} OWNER solar_owner;`)
asSuperuser(`REVOKE ALL ON DATABASE ${E2E_DB} FROM PUBLIC; GRANT CONNECT ON DATABASE ${E2E_DB} TO solar_app;`)
asSuperuser('REVOKE CREATE ON SCHEMA public FROM PUBLIC;', E2E_DB)

const apiBin = join(api, 'bin', `api${exe}`)
const workerBin = join(api, 'bin', `worker${exe}`)
console.log('[e2e] compilando a API e o worker…')
run('go', ['build', '-o', apiBin, './cmd/api'], { cwd: api })
run('go', ['build', '-o', workerBin, './cmd/worker'], { cwd: api })
console.log(`[e2e] migrations em ${E2E_DB} (schema e River)…`)
run('go', ['run', './cmd/migrate', 'up'], { cwd: api, env: { ...process.env, DATABASE_OWNER_URL: e2eOwnerUrl } })
run('go', ['run', './cmd/migrate', 'river-up'], { cwd: api, env: { ...process.env, DATABASE_OWNER_URL: e2eOwnerUrl } })

// Senha sintética gerada por execução; vai só para o ambiente dos processos de teste.
const password = `frase e2e ${randomBytes(12).toString('hex')}`
console.log('[e2e] criando cenário sintético…')
const seed = run('go', ['run', './cmd/seed-e2e'], { cwd: api, env: { ...process.env, DATABASE_URL: e2eAppUrl, SEED_PASSWORD: password } })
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
  DATABASE_URL: e2eAppUrl,
  HTTP_ADDR: apiAddr,
  PUBLIC_ORIGIN: `https://127.0.0.1:${webPort}`,
  E2E_TLS_CERT: join(tlsDir, 'cert.pem'),
  E2E_TLS_KEY: join(tlsDir, 'key.pem'),
  CSRF_SECRET: randomBytes(32).toString('base64'),
  LOGIN_LIMIT_PER_IP: '1000',
  LOGIN_LIMIT_PER_EMAIL: '200',
  LOG_LEVEL: process.env.E2E_API_LOG ? 'info' : 'warn',
  // Documentos (ADR 0013): armazenamento local numa pasta temporária por execução, chave de assinatura aleatória e
  // varredura de desenvolvimento (a configuração recusa as duas em produção).
  APP_ENV: 'test',
  STORAGE_DRIVER: 'local',
  STORAGE_LOCAL_DIR: mkdtempSync(join(tmpdir(), 'solar-e2e-storage-')),
  STORAGE_SIGNING_KEY: randomBytes(32).toString('base64'),
  DOCUMENT_SCANNER: 'dev',
}
// Worker do River (verificação de documentos) durante toda a execução.
console.log('[e2e] iniciando o worker…')
const worker = spawn(workerBin, [], { env, stdio: process.env.E2E_API_LOG ? 'inherit' : 'ignore' })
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
worker.kill()
rmSync(tlsDir, { recursive: true, force: true })
rmSync(env.STORAGE_LOCAL_DIR, { recursive: true, force: true })
process.exit(status)
