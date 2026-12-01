$ErrorActionPreference = 'Stop'
$runner = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'run.ps1')
$sandbox = Join-Path ([IO.Path]::GetTempPath()) ('codeindex-runner-check-' + [guid]::NewGuid().ToString('N'))
$module = Join-Path $sandbox 'codeindex'
$command = Join-Path $module 'cmd/indexdiagnostic'
New-Item -ItemType Directory -Path $command -Force | Out-Null
foreach ($name in @('parser','semantic','source')) { New-Item -ItemType Directory -Path (Join-Path $sandbox $name) | Out-Null }
Set-Content -LiteralPath "$command/run.ps1" -Value $runner -Encoding UTF8
Set-Content -LiteralPath "$module/main.go" -Value 'package main' -Encoding UTF8
Set-Content -LiteralPath "$sandbox/source/input.go" -Value 'package example' -Encoding UTF8
$measure = @'
param($Root,$Baseline,$Candidate,$OutputRoot,$Trials)
[ordered]@{ CPU=$env:CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE; Memory=$env:CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR; NoSemantic=$env:CODEINDEX_DIAGNOSTIC_NO_SEMANTIC } | ConvertTo-Json | Set-Content "$global:checkOutput/observed.json"
New-Item -ItemType Directory -Path "$OutputRoot/$Trials" -Force | Out-Null
$actualMode = if ($global:checkMode -eq 'mode-mismatch') { 'semantic_default' } else { 'no_semantic' }
[ordered]@{ AnalysisConfig=@{ Mode=$actualMode; EnableSemanticPhase=$false; EnableGoAnalysis=$false; EnableLSP=$false; EnableSCIP=$false } } | ConvertTo-Json | Set-Content "$OutputRoot/$Trials/summary.json"
$env:CODEINDEX_INDEX_WORKER_PROCESS='changed'
switch ($global:checkMode) {
    'source-change' { Add-Content -LiteralPath "$Root/input.go" -Value '// changed' }
    'source-add' { Set-Content -LiteralPath "$Root/added.go" -Value 'package example' }
    'build-change' { Add-Content -LiteralPath "$global:checkModule/main.go" -Value '// changed' }
    'modfile-change' { Add-Content -LiteralPath $global:checkModFile -Value '// changed' }
}
'@
Set-Content -LiteralPath "$command/measure.ps1" -Value $measure -Encoding UTF8

# rtk replaces tool execution only inside this disposable runner harness.
function rtk {
    $global:LASTEXITCODE = 0
    $arguments = @($args)
    if ($arguments[1] -eq 'git') {
        if ($arguments -contains 'ls-files') { 'main.go' }
        elseif ($arguments -contains 'rev-parse') { 'test-revision' }
        return
    }
    if ($arguments -contains 'build') {
        if ($global:checkMode -eq 'build-failure') { $global:LASTEXITCODE = 1; return }
        $outputIndex = [Array]::IndexOf($arguments, '-o') + 1
        Set-Content -LiteralPath $arguments[$outputIndex] -Value 'test binary'
    }
}

# Get-CimInstance avoids querying unrelated machine state in the runner harness.
function Get-CimInstance { [pscustomobject]@{ FreePhysicalMemory=1048576 } }

$names = @('PATH','GOWORK','GOFLAGS','GOCACHE','GOMODCACHE','GOTMPDIR','CGO_ENABLED','CODEINDEX_INDEX_WORKER_PROCESS','CODEINDEX_INDEX_HARD_CPU_PERCENT','CODEINDEX_INDEX_HARD_MEMORY_COMMIT_BYTES','CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE','CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR','CODEINDEX_DIAGNOSTIC_NO_SEMANTIC')
$original = @{}
foreach ($name in $names) { $original[$name]=[Environment]::GetEnvironmentVariable($name) }
$locationBefore = (Get-Location).Path
try {
    foreach ($mode in @('normal','profile','no-semantic','mode-mismatch','source-change','source-add','build-change','modfile-change','build-failure','existing-output','nested-output')) {
        $global:checkMode=$mode
        $global:checkModule=$module
        $global:checkOutput=Join-Path $sandbox $mode
        $global:checkModFile=Join-Path $sandbox 'baseline.mod'
        Set-Content -LiteralPath $global:checkModFile -Value 'module example' -Encoding UTF8
        Set-Content -LiteralPath (Join-Path $sandbox 'baseline.sum') -Value 'checksum' -Encoding UTF8
        foreach ($name in $names) {
            if ($name -ne 'PATH') { [Environment]::SetEnvironmentVariable($name, 'sentinel') }
        }
        Set-Content -LiteralPath "$sandbox/source/input.go" -Value 'package example' -Encoding UTF8
        if (Test-Path "$sandbox/source/added.go") { Remove-Item -LiteralPath "$sandbox/source/added.go" }
        Set-Content -LiteralPath "$module/main.go" -Value 'package main' -Encoding UTF8
        if ($mode -eq 'existing-output') { New-Item -ItemType Directory -Path $global:checkOutput | Out-Null }
        if ($mode -eq 'nested-output') { $global:checkOutput="$sandbox/source/output" }
        $failed=$false
        $failureMessage=''
        try { & "$command/run.ps1" -Root "$sandbox/source" -OutputRoot $global:checkOutput -BuildModFile $global:checkModFile -Profile:($mode -eq 'profile') -NoSemantic:($mode -in @('no-semantic','mode-mismatch')) } catch { $failed=$true; $failureMessage=$_.Exception.Message }
        $shouldFail=$mode -notin @('normal','profile','no-semantic')
        if ($failed -ne $shouldFail) { throw "Unexpected outcome: $mode failed=$failed" }
        $expectedFailure=@{
            'mode-mismatch'='Diagnostic binary did not confirm no-semantic configuration'
            'source-change'='Source changed during measurement'
            'source-add'='Source file count changed during measurement'
            'build-change'='Build inputs changed during measurement'
            'modfile-change'='Build inputs changed during measurement'
            'build-failure'='Diagnostic build failed'
            'existing-output'='Output already exists'
            'nested-output'='Output must be outside the source tree'
        }
        if ($shouldFail -and -not $failureMessage.StartsWith($expectedFailure[$mode])) { throw "Wrong failure: $mode $failureMessage" }
        if ($mode -notin @('existing-output','nested-output')) {
            $acceptance=Get-Content -Raw "$global:checkOutput/acceptance.json" | ConvertFrom-Json
            $expectedStatus=if ($shouldFail) { 'rejected' } else { 'accepted' }
            if ($acceptance.Status -cne $expectedStatus) { throw "Wrong acceptance marker: $mode" }
        }
        foreach ($name in $names) {
            $expected=if ($name -eq 'PATH') { $original[$name] } else { 'sentinel' }
            if ([Environment]::GetEnvironmentVariable($name) -cne $expected) { throw "Environment leaked: $mode $name" }
        }
        if ((Get-Location).Path -ne $locationBefore) { throw "Location leaked: $mode" }
        if (-not $shouldFail) {
            $observed=Get-Content -Raw "$global:checkOutput/observed.json" | ConvertFrom-Json
            if ($mode -eq 'normal' -and ($observed.CPU -or $observed.Memory)) { throw 'Normal run retained observers' }
            if ($mode -eq 'profile' -and (-not $observed.CPU -or -not $observed.Memory)) { throw 'Profile observers missing' }
            $expectedMode = if ($mode -eq 'no-semantic') { 'true' } else { 'false' }
            if ($observed.NoSemantic -cne $expectedMode) { throw "Wrong analysis mode: $mode" }
        }
        Write-Output "PASS $mode"
    }
} finally {
    foreach ($name in $names) { [Environment]::SetEnvironmentVariable($name, $original[$name]) }
}
