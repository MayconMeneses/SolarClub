<#
.SYNOPSIS
  Cópia de segurança criptografada do banco, dos arquivos dos documentos e das chaves (ambiente local).

.DESCRIPTION
  Gera em OutRoot\<data UTC> (padrão %USERPROFILE%\.solar-dev\backups, fora do OneDrive e do repositório):
    db.dump.gpg      pg_dump -Fc do banco inteiro (todas as empresas, schemas public e river), AES-256
    storage.tar.gpg  pasta de armazenamento dos documentos, AES-256
    keys.env.gpg     arquivo de chaves da aplicação, AES-256 com OUTRA frase-senha
    manifest.json    data, versões, quantidade de arquivos e SHA-256 de cada .gpg (sem dados pessoais)

  Frases-senha: %USERPROFILE%\.solar-dev\backup-data.pass e backup-keys.pass, criadas na primeira vez. Guarde as
  duas fora deste computador e separadas dos backups: sem elas não há restore.

  O dump roda como superusuário do cluster local (a RLS forçada esconde as linhas de solar_owner e solar_app; um
  dump feito por eles sai vazio). Ordem: primeiro o banco, depois os arquivos. Com a aplicação parada a cópia é
  coerente; com ela ligada, arquivo novo pode entrar sem linha no banco (inofensivo), nunca o contrário.
  Ver docs/runbooks/backup-e-restore.md e docs/adr/0029-backup-e-restore.md.
#>
param(
  [string]$Database = 'solar_dev',
  [string]$StorageDir = (Join-Path $env:USERPROFILE '.solar-dev\demo-storage'),
  [string]$KeysFile = (Join-Path $env:USERPROFILE '.solar-dev\demo-secrets.env'),
  [string]$OutRoot = (Join-Path $env:USERPROFILE '.solar-dev\backups')
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'backup-common.ps1')

if ($OutRoot -match 'OneDrive' -or $OutRoot.StartsWith((Split-Path $PSScriptRoot -Parent))) {
  throw "OutRoot dentro do OneDrive ou do repositório: $OutRoot"
}
foreach ($p in $StorageDir, $KeysFile) { if (-not (Test-Path $p)) { throw "Não encontrado: $p" } }

$dataPass = Get-Passphrase 'backup-data.pass'
$keysPass = Get-Passphrase 'backup-keys.pass'
$stamp = (Get-Date).ToUniversalTime().ToString('yyyyMMddTHHmmssZ')
$dest = Join-Path $OutRoot $stamp
$work = Join-Path $OutRoot ".work-$stamp"
New-Item -ItemType Directory -Force $dest, $work | Out-Null
$sw = [Diagnostics.Stopwatch]::StartNew()
try {
  Use-Superuser
  $goose = Invoke-Sql $Database 'SELECT max(version_id) FROM goose_db_version'
  & "$PgBin\pg_dump.exe" -h 127.0.0.1 -p $PgPort -U postgres -w -Fc -d $Database -f (Join-Path $work 'db.dump')
  if ($LASTEXITCODE -ne 0) { throw 'pg_dump falhou' }
  $files = @(Get-ChildItem $StorageDir -Recurse -File).Count
  & $Tar -cf (Join-Path $work 'storage.tar') -C $StorageDir .
  if ($LASTEXITCODE -ne 0) { throw 'tar falhou' }
  Copy-Item $KeysFile (Join-Path $work 'keys.env')

  Protect-File (Join-Path $work 'db.dump') (Join-Path $dest 'db.dump.gpg') $dataPass
  Protect-File (Join-Path $work 'storage.tar') (Join-Path $dest 'storage.tar.gpg') $dataPass
  Protect-File (Join-Path $work 'keys.env') (Join-Path $dest 'keys.env.gpg') $keysPass

  $manifest = [ordered]@{
    created_at     = (Get-Date).ToUniversalTime().ToString('o')
    database       = $Database
    goose_version  = [int]$goose
    pg_dump        = (& "$PgBin\pg_dump.exe" --version)
    storage_files  = $files
    files          = @(Get-ChildItem $dest -Filter *.gpg | Sort-Object Name | ForEach-Object {
      [ordered]@{ name = $_.Name; size = $_.Length; sha256 = (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower() } })
  }
  $manifest | ConvertTo-Json -Depth 4 | Set-Content -Encoding utf8 (Join-Path $dest 'manifest.json')
} catch {
  Remove-Item -Recurse -Force $dest -ErrorAction SilentlyContinue
  throw
} finally {
  # O texto claro nunca fica no disco depois do backup.
  Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
  Clear-Superuser
}
Write-Output "Backup em $dest ($files arquivos de documentos, migration $goose, $([int]$sw.Elapsed.TotalSeconds) s)"
