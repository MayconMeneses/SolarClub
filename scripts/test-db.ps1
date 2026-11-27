<#
.SYNOPSIS
  Roda os testes Go da API contra o banco local de teste, exigindo banco (REQUIRE_DB=1).
#>
$ErrorActionPreference = 'Stop'
$EnvFile = Join-Path $env:USERPROFILE '.solar-dev\dev.env'
if (-not (Test-Path $EnvFile)) { throw "Rode .\scripts\dev-db.ps1 init primeiro ($EnvFile não existe)." }
foreach ($line in Get-Content $EnvFile) {
  if ($line -match '^(TEST_DATABASE_[A-Z_]+)=(.+)$') { Set-Item -Path "Env:$($Matches[1])" -Value $Matches[2] }
}
$env:REQUIRE_DB = '1'
Push-Location (Join-Path $PSScriptRoot '..\apps\api')
try {
  go test -race -count=1 ./...
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally { Pop-Location }
