<#
.SYNOPSIS
  Sobe o sistema completo no próprio computador para ver funcionando (dados fictícios).

.DESCRIPTION
  start  liga o banco local, prepara o banco próprio solar_demo, compila, inicia o worker, a API (127.0.0.1:18080) e a
         interface (http://localhost:4180) e, na primeira vez, cria a empresa "Solar Demonstração" com a história
         completa: funil, projetos, instalação, chamados e portal do cliente.
  reset  apaga só o banco solar_demo e começa a demonstração de novo, do jeito original.
  stop   para worker, API e interface (o banco continua ligado; use dev-db.ps1 stop para parar).

  A senha dos usuários de demonstração é gerada na primeira vez e fica só em %USERPROFILE%\.solar-dev\demo.txt,
  fora do repositório. Documentos ficam em %USERPROFILE%\.solar-dev\demo-storage.
#>
param([Parameter(Mandatory)][ValidateSet('start', 'stop', 'reset')][string]$Command)

$ErrorActionPreference = 'Stop'
$Root = Join-Path $env:USERPROFILE '.solar-dev'
$Info = Join-Path $Root 'demo.txt'
$Secrets = Join-Path $Root 'demo-secrets.env'
$Pids = Join-Path $Root 'demo.pids'
$Logs = Join-Path $Root 'demo-logs'
$Repo = Split-Path $PSScriptRoot -Parent
$Api = Join-Path $Repo 'apps\api'
$Web = Join-Path $Repo 'apps\web'
$ApiPort = 18080 # própria: a 8080 é comum em outros projetos

function Stop-Demo {
  if (Test-Path $Pids) {
    foreach ($id in Get-Content $Pids) {
      try { Stop-Process -Id ([int]$id) -Force -ErrorAction Stop } catch {}
    }
    Remove-Item $Pids -Force
  }
  # vite preview roda via node, fora de $Pids. Só encerra o que for desta demonstração: a porta pode ser de outro programa.
  Get-NetTCPConnection -LocalPort 4180, $ApiPort -State Listen -ErrorAction SilentlyContinue |
    Select-Object -ExpandProperty OwningProcess -Unique | ForEach-Object {
      $cmd = [string](Get-CimInstance Win32_Process -Filter "ProcessId=$_").CommandLine
      if ($cmd.Contains($Web) -or $cmd.Contains((Join-Path $Api 'bin\demo-'))) {
        try { Stop-Process -Id $_ -Force -ErrorAction Stop } catch {}
      }
    }
}

if ($Command -eq 'stop') { Stop-Demo; Write-Output 'Demonstração parada.'; return }

Stop-Demo
foreach ($port in 4180, $ApiPort) {
  if (Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue) {
    throw "A porta $port está em uso por outro programa. Feche-o e tente de novo."
  }
}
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

# Banco próprio da demonstração, com os mesmos papéis do solar_dev. Nome fixo de propósito: o reset só apaga este.
$Db = 'solar_demo'
$OwnerUrl = $dev['DATABASE_OWNER_URL'].Replace('/solar_dev?', "/$Db`?")
$AppUrl = $dev['DATABASE_URL'].Replace('/solar_dev?', "/$Db`?")
if ($OwnerUrl -eq $dev['DATABASE_OWNER_URL'] -or $AppUrl -eq $dev['DATABASE_URL']) { throw 'dev.env fora do formato esperado' }
$Psql = Join-Path $Root 'pgsql\bin\psql.exe'
$PgPort = ([uri]$dev['DATABASE_URL']).Port
function Invoke-Super([string]$Sql, [string]$Database = 'postgres') {
  $env:PGPASSWORD = $dev['PG_SUPERUSER_PASSWORD']
  try {
    & $Psql -h 127.0.0.1 -p $PgPort -U postgres -d $Database -v ON_ERROR_STOP=1 -qtA -c $Sql
    if ($LASTEXITCODE -ne 0) { throw "psql falhou ($LASTEXITCODE)" }
  } finally { Remove-Item Env:PGPASSWORD }
}
if ($Command -eq 'reset') { Invoke-Super "DROP DATABASE IF EXISTS $Db WITH (FORCE);" }
if ((Invoke-Super "SELECT 1 FROM pg_database WHERE datname = '$Db'") -ne '1') {
  Invoke-Super "CREATE DATABASE $Db OWNER solar_owner;"
  Invoke-Super "REVOKE ALL ON DATABASE $Db FROM PUBLIC; GRANT CONNECT ON DATABASE $Db TO solar_app;"
  Invoke-Super 'REVOKE CREATE ON SCHEMA public FROM PUBLIC;' $Db
}

function Assert-Step([string]$What) { if ($LASTEXITCODE -ne 0) { throw "$What falhou ($LASTEXITCODE)" } }

Push-Location $Api
try {
  $env:CGO_ENABLED = '0'
  $env:DATABASE_OWNER_URL = $OwnerUrl
  Write-Output 'Aplicando migrations…'
  go run ./cmd/migrate up | Out-Null; Assert-Step 'migrate up'
  go run ./cmd/migrate river-up | Out-Null; Assert-Step 'migrate river-up'
  $env:DATABASE_URL = $AppUrl
  $env:SEED_PASSWORD = $sec['SEED_PASSWORD']
  go run ./cmd/seed-demo; Assert-Step 'seed-demo'
  Remove-Item Env:SEED_PASSWORD
  Write-Output 'Compilando a API e o worker…'
  go build -o bin/demo-api.exe ./cmd/api; Assert-Step 'compilar a API'
  go build -o bin/demo-worker.exe ./cmd/worker; Assert-Step 'compilar o worker'
} finally { Pop-Location }

Push-Location $Web
try { Write-Output 'Gerando a interface…'; npm run build | Out-Null; Assert-Step 'gerar a interface' } finally { Pop-Location }

$env:DATABASE_URL = $AppUrl
$env:HTTP_ADDR = "127.0.0.1:$ApiPort"
$env:PUBLIC_ORIGIN = 'http://localhost:4180'
$env:CSRF_SECRET = $sec['CSRF_SECRET']
$env:APP_ENV = 'development'
$env:STORAGE_DRIVER = 'local'
$env:STORAGE_LOCAL_DIR = Join-Path $Root 'demo-storage'
$env:STORAGE_SIGNING_KEY = $sec['STORAGE_SIGNING_KEY']
$env:DOCUMENT_SCANNER = 'dev'
$env:API_TARGET = "http://127.0.0.1:$ApiPort"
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
    $r1 = Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 "http://127.0.0.1:$ApiPort/health/ready"
    $r2 = Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 'http://localhost:4180/'
    if ($r1.StatusCode -eq 200 -and $r2.StatusCode -eq 200) { $ok = $true; break }
  } catch {}
  Start-Sleep -Seconds 1
}
if (-not $ok) { throw "A demonstração não respondeu. Veja os registros em $Logs" }

Write-Output 'Preenchendo os dados fictícios (só na primeira vez)…'
$env:SEED_PASSWORD = $sec['SEED_PASSWORD']
try { node (Join-Path $PSScriptRoot 'demo-data.mjs'); Assert-Step 'preencher os dados (rode: demo.ps1 reset)' } finally { Remove-Item Env:SEED_PASSWORD }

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
  '  posvenda@demo.test      - Paula Pós-venda (chamados)'
  '  tecnico@demo.test       - Tiago Técnico (projetos em que for vinculado)'
  '  cliente@demo.test       - Carla, cliente da padaria (portal do cliente)'
  "Senha: $($sec['SEED_PASSWORD'])"
  ''
  'Para parar: .\scripts\demo.ps1 stop'
  'Para recomeçar do zero: .\scripts\demo.ps1 reset'
) | Set-Content -Encoding utf8 $Info
Get-Content $Info
