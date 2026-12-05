# Funções comuns de backup.ps1, restore.ps1 e restore-check.ps1 (ambiente local de desenvolvimento).
$SolarRoot = Join-Path $env:USERPROFILE '.solar-dev'
$PgBin = Join-Path $SolarRoot 'pgsql\bin'
$PgPort = 55432
$Tar = Join-Path $env:SystemRoot 'System32\tar.exe'
$Gpg = (Get-Command gpg -ErrorAction SilentlyContinue).Source
if (-not $Gpg) { $Gpg = Join-Path $env:ProgramFiles 'Git\usr\bin\gpg.exe' }
if (-not (Test-Path $Gpg)) { throw 'gpg não encontrado (vem com o Git para Windows).' }

# Senha do superusuário só na variável de ambiente deste processo, nunca na linha de comando.
function Use-Superuser {
  foreach ($line in Get-Content (Join-Path $SolarRoot 'dev.env')) {
    if ($line -match '^PG_SUPERUSER_PASSWORD=(.+)$') { $env:PGPASSWORD = $Matches[1] }
  }
  if (-not $env:PGPASSWORD) { throw 'PG_SUPERUSER_PASSWORD ausente em dev.env' }
}
function Clear-Superuser { Remove-Item Env:PGPASSWORD -ErrorAction SilentlyContinue }

function Invoke-Sql([string]$Db, [string]$Sql) {
  $out = & "$PgBin\psql.exe" -h 127.0.0.1 -p $PgPort -U postgres -w -d $Db -v ON_ERROR_STOP=1 -X -q -At -F '|' -c $Sql
  if ($LASTEXITCODE -ne 0) { throw "psql falhou em $Db" }
  $out
}

# Frase-senha aleatória (32 bytes) criada na primeira vez; devolve o caminho do arquivo.
function Get-Passphrase([string]$Name) {
  $path = Join-Path $SolarRoot $Name
  if (-not (Test-Path $path)) {
    $b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Fill($b)
    Set-Content -NoNewline -Encoding ascii $path ([Convert]::ToBase64String($b))
  }
  $path
}

# O gpg do Git é um programa MSYS: só entende caminho absoluto no formato /c/pasta.
function ConvertTo-MsysPath([string]$Path) {
  $full = [IO.Path]::GetFullPath($Path) -replace '\\', '/'
  if ($full -match '^([A-Za-z]):/(.*)$') { "/$($Matches[1].ToLower())/$($Matches[2])" } else { $full }
}

# gpg simétrico com chaveiro temporário: não toca no chaveiro da pessoa.
function Invoke-Gpg([string[]]$GpgArgs) {
  $home_ = Join-Path ([IO.Path]::GetTempPath()) ("gpg-" + [guid]::NewGuid())
  New-Item -ItemType Directory $home_ | Out-Null
  try {
    & $Gpg --homedir (ConvertTo-MsysPath $home_) --batch --yes --quiet --pinentry-mode loopback @GpgArgs 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "gpg falhou ($LASTEXITCODE)" }
  } finally { Remove-Item -Recurse -Force $home_ -ErrorAction SilentlyContinue }
}
function Protect-File([string]$In, [string]$Out, [string]$PassFile) {
  Invoke-Gpg @('--passphrase-file', (ConvertTo-MsysPath $PassFile), '--symmetric', '--cipher-algo', 'AES256',
    '--s2k-digest-algo', 'SHA512', '--output', (ConvertTo-MsysPath $Out), (ConvertTo-MsysPath $In))
}
function Unprotect-File([string]$In, [string]$Out, [string]$PassFile) {
  Invoke-Gpg @('--passphrase-file', (ConvertTo-MsysPath $PassFile), '--decrypt', '--output', (ConvertTo-MsysPath $Out),
    (ConvertTo-MsysPath $In))
}
