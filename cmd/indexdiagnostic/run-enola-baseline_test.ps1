$ErrorActionPreference = 'Stop'
$sandbox = Join-Path ([IO.Path]::GetTempPath()) ('enola-runner-check-' + [guid]::NewGuid().ToString('N'))
$workspace = Join-Path $sandbox 'workspace'
$command = Join-Path $workspace 'codeindex/cmd/indexdiagnostic'
$cache = Join-Path $sandbox 'cache'
$revision = '3095dbdfefbf61c5a91e33d865c6ecbf237f60ba'
$checkout = Join-Path $cache "enola-$revision-lf"
$baseline = Join-Path $sandbox 'baseline'
New-Item -ItemType Directory -Path $command,$checkout,$baseline -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'run-enola-baseline.ps1') -Destination $command
Set-Content -LiteralPath "$checkout/LICENSE" -Value 'license' -Encoding UTF8
Set-Content -LiteralPath "$checkout/go.mod" -Value 'go 1.25.13' -Encoding UTF8
$stub = @'
param($Root,$ModuleRoot,$BuildModFile,$OutputRoot,$Trial,$Profile,$NoSemantic)
New-Item -ItemType Directory -Path $OutputRoot -Force | Out-Null
if ([bool]$NoSemantic -ne ($global:enolaMode -eq 'no-semantic')) { throw 'Wrong no-semantic forwarding' }
if ($global:enolaMode -eq 'run-failure' -and $Trial -eq 'B1') { throw 'controlled baseline failure' }
if ($global:enolaMode -eq 'source-change') { Add-Content -LiteralPath "$Root/go.mod" -Value '// changed' }
'@
Set-Content -LiteralPath "$command/run.ps1" -Value $stub -Encoding UTF8
# python isolates post-measurement verification from this runner contract test.
function python { $global:LASTEXITCODE = 0 }
# git returns a controlled identity and rejects unexpected network access.
function git {
    $global:LASTEXITCODE = 0
    $arguments = @($args)
    if ($arguments -contains 'fetch' -or $arguments -contains 'clone') { throw 'Cached runs must not contact GitHub' }
    if ($arguments -contains 'get-url') {
        if ($global:enolaMode -eq 'wrong-origin') { return 'https://example.invalid/other.git' }
        return 'https://github.com/enola-labs/enola.git'
    }
    if ($arguments -contains 'status') {
        if ($global:enolaMode -eq 'dirty-source' -and $arguments[1] -eq $checkout) { return ' M go.mod' }
        return
    }
    if ($arguments -contains 'ls-files') { return 'i/lf w/lf attr/ go.mod' }
    if ($arguments -contains 'rev-parse') {
        if ($arguments[1] -eq $baseline) { return '92cb7846981c4ec1652cb302ce7d940ed65bd667' }
        if ($arguments[-1] -like '*^{tree}') { return 'test-tree' }
        return $revision
    }
    throw 'Unexpected Git command'
}
foreach ($mode in @('normal','no-semantic','run-failure','source-change','wrong-origin','dirty-source','workspace-output','existing-output')) {
    $global:enolaMode = $mode
    Set-Content -LiteralPath "$checkout/go.mod" -Value 'go 1.25.13' -Encoding UTF8
    $output = Join-Path $sandbox $mode
    if ($mode -eq 'workspace-output') { $output = Join-Path $workspace 'output' }
    if ($mode -eq 'existing-output') { New-Item -ItemType Directory -Path $output | Out-Null }
    $failed = $false
    try { & "$command/run-enola-baseline.ps1" -CacheRoot $cache -OutputRoot $output -BaselineModuleRoot $baseline -NoSemantic:($mode -eq 'no-semantic') } catch { $failed = $true }
    if ($failed -ne ($mode -notin @('normal','no-semantic'))) { throw "Unexpected outcome for $mode" }
    if ($mode -notin @('workspace-output','existing-output')) {
        $report = Get-Content -Raw -LiteralPath "$output/baseline.json" | ConvertFrom-Json
        $expected = if ($failed) { 'rejected' } else { 'accepted' }
        if ($report.Status -cne $expected) { throw "Wrong report status for $mode" }
        if ($mode -eq 'normal' -and ($report.Runs.Count -ne 2 -or $report.Source.Files -ne 2)) { throw 'Missing snapshot or pair evidence' }
        if ([bool]$report.NoSemantic -ne ($mode -eq 'no-semantic')) { throw 'Wrong analysis mode in report' }
        if ($mode -eq 'run-failure' -and $report.Runs[1].Status -cne 'accepted') { throw 'Candidate evidence lost after baseline failure' }
    }
    Write-Output "PASS $mode"
}
