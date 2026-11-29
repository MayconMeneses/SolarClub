<#
.SYNOPSIS
  Sobe o sistema completo no próprio computador para ver funcionando (dados fictícios).

.DESCRIPTION
  start  liga o banco local, aplica as migrations, cria a empresa "Solar Demonstração" (na primeira vez), compila
         e inicia o worker, a API (127.0.0.1:8080) e a interface (http://localhost:4180).
  stop   para worker, API e interface (o banco continua ligado; use dev-db.ps1 stop para parar).

  A senha dos usuários de demonstração é gerada na primeira vez e fica só em %USERPROFILE%\.solar-dev\demo.txt,
  fora do repositório. Documentos ficam em %USERPROFILE%\.solar-dev\demo-storage.
#>
param([Parameter(Mandatory)][ValidateSet('start', 'stop')][string]$Command)

$ErrorActionPreference = 'Stop'
$Root = Join-Path $env:USERPROFILE '.solar-dev'
$Info = Join-Path $Root 'demo.txt'
$Secrets = Join-Path $Root 'demo-secrets.env'
$Pids = Join-Path $Root 'demo.pids'
$Logs = Join-Path $Root 'demo-logs'
$Repo = Split-Path $PSScriptRoot -Parent
$Api = Join-Path $Repo 'apps\api'
$Web = Join-Path $Repo 'apps\web'

function Stop-Demo {
  if (Test-Path $Pids) {
    foreach ($id in Get-Content $Pids) {
      try { Stop-Process -Id ([int]$id) -Force -ErrorAction Stop } catch {}
    }
    Remove-Item $Pids -Force
  }
  # vite preview roda via node: encerra o que estiver escutando na porta da interface.
  Get-NetTCPConnection -LocalPort 4180, 8080 -State Listen -ErrorAction SilentlyContinue |
    ForEach-Object { try { Stop-Process -Id $_.OwningProcess -Force -ErrorAction Stop } catch {} }
}

if ($Command -eq 'stop') { Stop-Demo; Write-Output 'Demonstração parada.'; return }

Stop-Demo
& (Join-Path $PSScriptRoot 'dev-db.ps1') start | Out-Null
$dev = @{}
foreach ($line in Get-Content (Join-Path $Root 'dev.env')) { if ($line -match '^([A-Z_]+)=(.+)$') { $dev[$Matches[1]] = $Matches[2] } }

New-Item -ItemType Directory -Force $Logs, (Join-Path $Root 'demo-storage') | Out-Null
if (-not (Test-Path $Secrets)) {
  $rand = { param($n) $b = New-Object byte[] $n; [Security.Cryptography.RandomNumberGenerator]::Fill($b); $b }
  $pass = 'demo ' + (-join ((& $rand 9) | ForEach-Object { $_.ToString('x2') }))
  @(
    "SEED_PASSWORD=$pass"
    "CSRF_SECRET=$([Convert]::ToBase64String((& $rand 32)))"
    "STORAGE_SIGNING_KEY=$([Convert]::ToBase64String((& $rand 32)))"
  ) | Set-Content -Encoding utf8 $Secrets
}
$sec = @{}
foreach ($line in Get-Content $Secrets) { if ($line -match '^([A-Z_]+)=(.+)$') { $sec[$Matches[1]] = $Matches[2] } }

Push-Location $Api
try {
  $env:CGO_ENABLED = '0'
  $env:DATABASE_OWNER_URL = $dev['DATABASE_OWNER_URL']
  Write-Output 'Aplicando migrations…'
  go run ./cmd/migrate up | Out-Null
  go run ./cmd/migrate river-up | Out-Null
  $env:DATABASE_URL = $dev['DATABASE_URL']
  $env:SEED_PASSWORD = $sec['SEED_PASSWORD']
  go run ./cmd/seed-demo
  Remove-Item Env:SEED_PASSWORD
  Write-Output 'Compilando a API e o worker…'
  go build -o bin/demo-api.exe ./cmd/api
  go build -o bin/demo-worker.exe ./cmd/worker
} finally { Pop-Location }

Push-Location $Web
try { Write-Output 'Gerando a interface…'; npm run build | Out-Null } finally { Pop-Location }

$env:DATABASE_URL = $dev['DATABASE_URL']
$env:HTTP_ADDR = '127.0.0.1:8080'
$env:PUBLIC_ORIGIN = 'http://localhost:4180'
$env:CSRF_SECRET = $sec['CSRF_SECRET']
$env:APP_ENV = 'development'
$env:STORAGE_DRIVER = 'local'
$env:STORAGE_LOCAL_DIR = Join-Path $Root 'demo-storage'
$env:STORAGE_SIGNING_KEY = $sec['STORAGE_SIGNING_KEY']
$env:DOCUMENT_SCANNER = 'dev'
$env:API_TARGET = 'http://127.0.0.1:8080'
$env:WEB_PORT = '4180'
Remove-Item Env:E2E_TLS_CERT -ErrorAction SilentlyContinue

$w = Start-Process (Join-Path $Api 'bin\demo-worker.exe') -WindowStyle Hidden -PassThru `
  -RedirectStandardOutput (Join-Path $Logs 'worker.log') -RedirectStandardError (Join-Path $Logs 'worker.err.log')
$a = Start-Process (Join-Path $Api 'bin\demo-api.exe') -WindowStyle Hidden -PassThru `
  -RedirectStandardOutput (Join-Path $Logs 'api.log') -RedirectStandardError (Join-Path $Logs 'api.err.log')
$v = Start-Process 'npx.cmd' -ArgumentList 'vite', 'preview', '--host', 'localhost', '--port', '4180', '--strictPort' `
  -WorkingDirectory $Web -WindowStyle Hidden -PassThru `
  -RedirectStandardOutput (Join-Path $Logs 'web.log') -RedirectStandardError (Join-Path $Logs 'web.err.log')
@($w.Id, $a.Id, $v.Id) | Set-Content $Pids

$ok = $false
for ($i = 0; $i -lt 30; $i++) {
  try {
    $r1 = Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 'http://127.0.0.1:8080/health/ready'
    $r2 = Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 'http://localhost:4180/'
    if ($r1.StatusCode -eq 200 -and $r2.StatusCode -eq 200) { $ok = $true; break }
  } catch {}
  Start-Sleep -Seconds 1
}
if (-not $ok) { throw "A demonstração não respondeu. Veja os registros em $Logs" }

@(
  'Sistema de demonstração (dados fictícios)'
  'Endereço: http://localhost:4180'
  'Empresa: Solar Demonstração'
  ''
  'Usuários (mesma senha para todos):'
  '  proprietaria@demo.test  - Ana Proprietária (vê tudo, inclusive custos)'
  '  vendedor@demo.test      - Vitor Vendedor (clientes, oportunidades e propostas dele)'
  '  engenharia@demo.test    - Eva Engenharia (só projetos em que for vinculada, sem valores)'
  '  financeiro@demo.test    - Fábio Financeiro (projetos e custos)'
  "Senha: $($sec['SEED_PASSWORD'])"
  ''
  'Para parar: .\scripts\demo.ps1 stop'
) | Set-Content -Encoding utf8 $Info
Get-Content $Info
