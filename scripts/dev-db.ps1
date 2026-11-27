<#
.SYNOPSIS
  Banco PostgreSQL local de desenvolvimento (dados sintéticos apenas).

.DESCRIPTION
  Pré-requisito: binários oficiais do PostgreSQL 18.x (zip da EDB) extraídos em %USERPROFILE%\.solar-dev\pgsql.

  init   cria o cluster em %USERPROFILE%\.solar-dev\data (fora do OneDrive), os papéis e os bancos.
  start  inicia o servidor em 127.0.0.1:55432.
  stop   para o servidor.
  env    mostra o caminho do arquivo com as URLs de conexão.

  Senhas são geradas aleatoriamente e gravadas só em %USERPROFILE%\.solar-dev\dev.env,
  nunca no repositório. Papéis (ver docs/adr/0003):
    solar_owner  LOGIN, dono do schema; roda migrations. Não é superuser.
    app_runtime  NOLOGIN, grupo que recebe os GRANTs das migrations.
    solar_app    LOGIN NOSUPERUSER NOBYPASSRLS, membro de app_runtime; usado pela aplicação e pelos testes de isolamento.
#>
param([Parameter(Mandatory)][ValidateSet('init','start','stop','env')][string]$Command)

$ErrorActionPreference = 'Stop'
$Root   = Join-Path $env:USERPROFILE '.solar-dev'
$Bin    = Join-Path $Root 'pgsql\bin'
$Data   = Join-Path $Root 'data'
$Log    = Join-Path $Root 'postgres.log'
$EnvFile = Join-Path $Root 'dev.env'
$Port   = 55432

# Inicia sem esperar (pg_ctl -W) num processo separado e consulta pg_isready: "pg_ctl -w" chamado do PowerShell
# pode ficar preso segurando o pipe, mesmo com o servidor pronto. Se já estiver rodando, não faz nada.
function Start-DevServer {
  & "$Bin\pg_isready.exe" -h 127.0.0.1 -p $Port -q
  if ($LASTEXITCODE -eq 0) { return }
  Start-Process -FilePath "$Bin\pg_ctl.exe" -WindowStyle Hidden `
    -ArgumentList @('-D', "`"$Data`"", '-l', "`"$Log`"", '-o', "`"-p $Port -c listen_addresses=127.0.0.1`"", '-W', 'start') | Out-Null
  for ($i = 0; $i -lt 60; $i++) {
    Start-Sleep -Milliseconds 500
    & "$Bin\pg_isready.exe" -h 127.0.0.1 -p $Port -q
    if ($LASTEXITCODE -eq 0) { return }
  }
  throw "PostgreSQL não respondeu em 30 s; veja $Log"
}

function New-Secret { -join ((48..57 + 65..90 + 97..122) | Get-Random -Count 32 | ForEach-Object { [char]$_ }) }

function Invoke-Psql([string]$Sql, [string]$Db = 'postgres') {
  & "$Bin\psql.exe" -h 127.0.0.1 -p $Port -U postgres -d $Db -v ON_ERROR_STOP=1 -q -c $Sql
  if ($LASTEXITCODE -ne 0) { throw "psql falhou: $Sql" }
}

switch ($Command) {
  'init' {
    if (Test-Path $Data) { throw "Cluster já existe em $Data. Apague a pasta manualmente se quiser recriar." }
    if (-not (Test-Path "$Bin\initdb.exe")) { throw "Binários não encontrados em $Bin." }
    $superPw = New-Secret; $ownerPw = New-Secret; $appPw = New-Secret
    $pwFile = Join-Path $Root 'superuser.pw'
    Set-Content -Path $pwFile -Value $superPw -NoNewline
    & "$Bin\initdb.exe" -D $Data -U postgres --pwfile=$pwFile -A scram-sha-256 -E UTF8 --locale=C | Out-Null
    Remove-Item $pwFile
    Set-Content -Path $EnvFile -Value "PG_SUPERUSER_PASSWORD=$superPw"
    Start-DevServer
    $env:PGPASSWORD = $superPw
    Invoke-Psql "CREATE ROLE solar_owner LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD '$ownerPw';"
    Invoke-Psql "CREATE ROLE app_runtime NOLOGIN NOSUPERUSER NOBYPASSRLS;"
    Invoke-Psql "CREATE ROLE solar_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS INHERIT PASSWORD '$appPw';"
    Invoke-Psql "GRANT app_runtime TO solar_app;"
    foreach ($db in 'solar_dev','solar_test') {
      Invoke-Psql "CREATE DATABASE $db OWNER solar_owner;"
      Invoke-Psql "REVOKE ALL ON DATABASE $db FROM PUBLIC; GRANT CONNECT ON DATABASE $db TO solar_app;"
      Invoke-Psql "REVOKE CREATE ON SCHEMA public FROM PUBLIC;" $db
    }
    Remove-Item Env:PGPASSWORD
    @(
      "# Gerado por scripts/dev-db.ps1 - somente desenvolvimento local, dados sintéticos."
      "PG_SUPERUSER_PASSWORD=$superPw"
      "DATABASE_OWNER_URL=postgres://solar_owner:$ownerPw@127.0.0.1:$Port/solar_dev?sslmode=disable"
      "DATABASE_URL=postgres://solar_app:$appPw@127.0.0.1:$Port/solar_dev?sslmode=disable"
      "TEST_DATABASE_OWNER_URL=postgres://solar_owner:$ownerPw@127.0.0.1:$Port/solar_test?sslmode=disable"
      "TEST_DATABASE_APP_URL=postgres://solar_app:$appPw@127.0.0.1:$Port/solar_test?sslmode=disable"
    ) | Set-Content -Path $EnvFile
    Write-Host "Cluster criado e iniciado na porta $Port. URLs em $EnvFile"
  }
  'start' { Start-DevServer; Write-Host "Servidor iniciado na porta $Port" }
  'stop'  { & "$Bin\pg_ctl.exe" -D $Data -w stop }
  'env'   { Write-Host $EnvFile }
}
