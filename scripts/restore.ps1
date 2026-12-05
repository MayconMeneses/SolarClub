<#
.SYNOPSIS
  Restaura um backup de backup.ps1 num banco NOVO e numa pasta NOVA (ambiente local). Nunca sobrescreve.

.DESCRIPTION
  1. confere o SHA-256 de cada .gpg contra o manifest.json (arquivo trocado ou corrompido para aqui);
  2. decifra numa pasta de trabalho que é apagada no fim;
  3. cria TargetDb (nome solar_restore_*), dono solar_owner, CONNECT só para solar_app, como o dev-db.ps1 init;
  4. pg_restore completo (schema, dados, RLS, políticas, gatilhos e GRANTs) como superusuário: o dono da tabela
     não consegue gravar com a RLS forçada;
  5. extrai os arquivos dos documentos em StorageDir;
  6. com -KeysOut, decifra as chaves da aplicação (precisa da segunda frase-senha).

  Os papéis (solar_owner, app_runtime, solar_app) são do cluster, não do dump: num cluster novo, rode antes o
  dev-db.ps1 init (ou crie os papéis) e só depois o restore. Ver docs/runbooks/backup-e-restore.md.
#>
param(
  [Parameter(Mandatory)][string]$Backup,
  [Parameter(Mandatory)][string]$TargetDb,
  [Parameter(Mandatory)][string]$StorageDir,
  [string]$KeysOut
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'backup-common.ps1')

if ($TargetDb -notmatch '^solar_restore_[a-z0-9_]+$') { throw 'TargetDb precisa começar com solar_restore_ (o restore nunca sobrescreve)' }
if ((Test-Path $StorageDir) -and @(Get-ChildItem $StorageDir -Force).Count -gt 0) { throw "StorageDir não está vazia: $StorageDir" }
if ($KeysOut -and (Test-Path $KeysOut)) { throw "KeysOut já existe: $KeysOut" }
$manifest = Get-Content -Raw (Join-Path $Backup 'manifest.json') | ConvertFrom-Json
foreach ($f in $manifest.files) {
  $got = (Get-FileHash (Join-Path $Backup $f.name) -Algorithm SHA256).Hash.ToLower()
  if ($got -ne $f.sha256) { throw "SHA-256 diferente do manifest em $($f.name): backup corrompido ou trocado" }
}

$dataPass = Join-Path $SolarRoot 'backup-data.pass'
$keysPass = Join-Path $SolarRoot 'backup-keys.pass'
$work = Join-Path $SolarRoot (".restore-work-" + [guid]::NewGuid())
New-Item -ItemType Directory -Force $work | Out-Null
$sw = [Diagnostics.Stopwatch]::StartNew()
try {
  Use-Superuser
  if (Invoke-Sql 'postgres' "SELECT 1 FROM pg_database WHERE datname = '$TargetDb'") { throw "Banco $TargetDb já existe" }
  Unprotect-File (Join-Path $Backup 'db.dump.gpg') (Join-Path $work 'db.dump') $dataPass
  Unprotect-File (Join-Path $Backup 'storage.tar.gpg') (Join-Path $work 'storage.tar') $dataPass

  Invoke-Sql 'postgres' "CREATE DATABASE $TargetDb OWNER solar_owner" | Out-Null
  Invoke-Sql 'postgres' "REVOKE ALL ON DATABASE $TargetDb FROM PUBLIC; GRANT CONNECT ON DATABASE $TargetDb TO solar_app" | Out-Null
  & "$PgBin\pg_restore.exe" -h 127.0.0.1 -p $PgPort -U postgres -w --exit-on-error -d $TargetDb (Join-Path $work 'db.dump')
  if ($LASTEXITCODE -ne 0) { throw 'pg_restore falhou' }

  New-Item -ItemType Directory -Force $StorageDir | Out-Null
  & $Tar -xf (Join-Path $work 'storage.tar') -C $StorageDir
  if ($LASTEXITCODE -ne 0) { throw 'tar falhou' }
  if ($KeysOut) { Unprotect-File (Join-Path $Backup 'keys.env.gpg') $KeysOut $keysPass }
} finally {
  Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
  Clear-Superuser
}
$files = @(Get-ChildItem $StorageDir -Recurse -File).Count
if ($files -ne $manifest.storage_files) { throw "Arquivos extraídos ($files) diferentes do manifest ($($manifest.storage_files))" }
Write-Output "Restaurado em $TargetDb e $StorageDir ($files arquivos, $([int]$sw.Elapsed.TotalSeconds) s)"
