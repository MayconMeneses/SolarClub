<#
.SYNOPSIS
  Compara o banco e os arquivos de origem com o restaurado. Código de saída 0 só se todos os gates passarem.

.DESCRIPTION
  Gates (cada um PASS ou FAIL):
    tabelas      mesmas tabelas em public e river, mesma contagem e mesmo hash do conteúdo de cada uma;
                 tabelas centrais com linhas (um dump vazio não passa)
    migrations   mesma versão do goose
    rls          mesma RLS e RLS forçada por tabela (as tabelas de identidade sem RLS forçada são de propósito)
    politicas    mesmas políticas (comando, papéis, condições)
    gatilhos     mesmos gatilhos, ligados
    grants       mesmos GRANTs de tabela, sequência e função para app_runtime e solar_app
    arquivos     cada documento enviado, em quarentena ou verificado que tem arquivo na origem tem o arquivo no
                 destino, com o SHA-256 gravado no banco; pelo menos um arquivo conferido; todo arquivo da origem
                 existe no destino igual
  Documento sem arquivo já na ORIGEM é relatado à parte (problema anterior ao backup, não do restore).

  Ferramenta do exercício: compara com a origem viva, então só vale com a origem sem mudança desde o backup.
  Num desastre real, ver a seção 4 de docs/runbooks/backup-e-restore.md.
#>
param(
  [string]$SourceDb = 'solar_dev',
  [Parameter(Mandatory)][string]$TargetDb,
  [string]$SourceStorage = (Join-Path $env:USERPROFILE '.solar-dev\demo-storage'),
  [Parameter(Mandatory)][string]$TargetStorage
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'backup-common.ps1')
$script:fails = 0
function Write-Gate([string]$Name, [bool]$Pass, [string]$Detail) {
  if (-not $Pass) { $script:fails++ }
  Write-Output ("{0,-5} {1,-11} {2}" -f ($(if ($Pass) { 'PASS' } else { 'FAIL' }), $Name, $Detail))
}
# Diferença entre duas listas de linhas; funciona com lista vazia (Compare-Object não aceita).
function Get-Diff([object[]]$A, [object[]]$B) {
  @($A | Where-Object { $B -cnotcontains $_ } | ForEach-Object { "<= $_" }) + @($B | Where-Object { $A -cnotcontains $_ } | ForEach-Object { "=> $_" })
}
# Consulta que falha no destino (tabela ou catálogo ausente) reprova o gate em vez de interromper o resto.
function Compare-Query([string]$Name, [string]$Sql) {
  $a = @(Invoke-Sql $SourceDb $Sql)
  try { $b = @(Invoke-Sql $TargetDb $Sql) } catch { Write-Gate $Name $false 'consulta falhou no destino'; return }
  $diff = @(Get-Diff $a $b)
  Write-Gate $Name ($diff.Count -eq 0 -and $a.Count -gt 0 -and $a.Count -eq $b.Count) "$($a.Count) itens na origem, $($b.Count) no destino, $($diff.Count) diferenças"
  $diff | Select-Object -First 5 | ForEach-Object { Write-Output "      $_" }
}

Use-Superuser
try {
  # Tabelas: contagem e hash do conteúdo, na mesma ordem nos dois lados.
  # Cada lado com a própria lista de tabelas: tabela que falta no destino aparece como diferença, não como erro.
  $listSql = "SELECT schemaname || '.' || tablename FROM pg_tables WHERE schemaname IN ('public','river') ORDER BY 1"
  function Get-TableDigest([string]$Db) {
    $list = @(Invoke-Sql $Db $listSql)
    if ($list.Count -eq 0) { return @() }
    @(Invoke-Sql $Db (($list | ForEach-Object {
      "SELECT '$_', count(*), md5(coalesce(string_agg(t::text, E'\n' ORDER BY t::text), '')) FROM $_ t" }) -join ' UNION ALL '))
  }
  $tables = @(Invoke-Sql $SourceDb $listSql)
  $src = @(Get-TableDigest $SourceDb); $dst = @(Get-TableDigest $TargetDb)
  $diff = @(Get-Diff $src $dst)
  Write-Gate 'tabelas' ($diff.Count -eq 0 -and $src.Count -eq $dst.Count -and $src.Count -gt 0) "$($tables.Count) tabelas na origem, $($dst.Count) no destino, $($diff.Count) linhas de diferença"
  $diff | Select-Object -First 6 | ForEach-Object { Write-Output "      $_" }
  $core = 'public.tenants', 'public.users', 'public.tenant_memberships', 'public.customers', 'public.opportunities',
    'public.documents', 'public.audit_events'
  $counts = @{}; foreach ($l in $dst) { $p = $l -split '\|'; $counts[$p[0]] = [int]$p[1] }
  $empty = @($core | Where-Object { -not $counts[$_] })
  Write-Gate 'centrais' ($empty.Count -eq 0) "tabelas centrais vazias ou ausentes no destino: $($empty.Count) de $($core.Count)"

  Compare-Query 'migrations' 'SELECT max(version_id) FROM goose_db_version'
  Compare-Query 'rls' "SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'public' AND c.relkind = 'r' ORDER BY 1"
  Compare-Query 'politicas' 'SELECT schemaname, tablename, policyname, permissive, roles::text, cmd, qual, with_check FROM pg_policies ORDER BY 1, 2, 3'
  Compare-Query 'gatilhos' "SELECT c.relname, t.tgname, t.tgenabled FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
    WHERE NOT t.tgisinternal ORDER BY 1, 2"
  Compare-Query 'grants' "SELECT 'tabela', table_schema, table_name, grantee, privilege_type FROM information_schema.role_table_grants
      WHERE grantee IN ('app_runtime', 'solar_app')
    UNION ALL SELECT 'rotina', routine_schema, routine_name, grantee, privilege_type FROM information_schema.role_routine_grants
      WHERE grantee IN ('app_runtime', 'solar_app')
    UNION ALL SELECT 'schema', n.nspname, '', r, 'USAGE' FROM pg_namespace n, unnest(ARRAY['app_runtime', 'solar_app']) r
      WHERE n.nspname IN ('public', 'river') AND has_schema_privilege(r, n.oid, 'USAGE')
    ORDER BY 1, 2, 3, 4, 5"

  # Arquivos dos documentos.
  $docs = @()
  try {
    $docs = @(Invoke-Sql $TargetDb "SELECT storage_key, encode(sha256, 'hex') FROM documents
      WHERE status IN ('uploaded', 'quarantined', 'verified') ORDER BY 1")
  } catch { Write-Output '      documents não existe no destino' }
  $checked = 0; $orphans = 0; $bad = @()
  foreach ($d in $docs) {
    $key, $sum = $d -split '\|'
    $rel = $key -replace '/', '\'
    if (-not (Test-Path (Join-Path $SourceStorage $rel))) { $orphans++; continue }
    $t = Join-Path $TargetStorage $rel
    if (-not (Test-Path $t) -or (Get-FileHash $t -Algorithm SHA256).Hash.ToLower() -ne $sum) { $bad += $key; continue }
    $checked++
  }
  Write-Gate 'arquivos' ($bad.Count -eq 0 -and $checked -gt 0) "$checked conferidos pelo SHA-256 do banco, $($bad.Count) ausentes ou diferentes"
  $bad | Select-Object -First 5 | ForEach-Object { Write-Output "      $_" }
  $srcFiles = @(Get-ChildItem $SourceStorage -Recurse -File)
  $missing = @($srcFiles | Where-Object {
    $t = Join-Path $TargetStorage $_.FullName.Substring($SourceStorage.TrimEnd('\').Length + 1)
    -not (Test-Path $t) -or (Get-FileHash $t).Hash -ne (Get-FileHash $_.FullName).Hash })
  Write-Gate 'pasta' ($missing.Count -eq 0) "$($srcFiles.Count) arquivos na origem, $($missing.Count) ausentes ou diferentes no destino"
  Write-Output "INFO  documentos sem arquivo já na origem (anteriores ao backup): $orphans"
} finally { Clear-Superuser }

if ($script:fails) { Write-Output "restore-check FAIL: $script:fails gate(s)"; exit 1 }
Write-Output 'restore-check PASS'
