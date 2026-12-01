param(
    [string]$CacheRoot = (Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'mgcodesec\benchmark-sources'),
    [string]$OutputRoot,
    [string]$BaselineModuleRoot,
    [string]$BaselineModFile,
    [switch]$Profile,
    [switch]$NoSemantic
)
$ErrorActionPreference = 'Stop'
$repository = 'https://github.com/enola-labs/enola.git'
$revision = '3095dbdfefbf61c5a91e33d865c6ecbf237f60ba'
$baselineRevision = '92cb7846981c4ec1652cb302ce7d940ed65bd667'
$workspaceRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../../..'))
$CacheRoot = [IO.Path]::GetFullPath($CacheRoot)
$checkout = Join-Path $CacheRoot "enola-$revision-lf"
if (-not $OutputRoot) {
    $timestamp = [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ')
    $OutputRoot = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) "mgcodesec\benchmark-results\enola-$timestamp"
}
$OutputRoot = [IO.Path]::GetFullPath($OutputRoot)

# Assert-ExternalDirectory keeps downloaded sources and evidence outside the workspace.
function Assert-ExternalDirectory([string]$Path) {
    if ($Path -eq $workspaceRoot -or $Path.StartsWith($workspaceRoot + '\', [StringComparison]::OrdinalIgnoreCase)) {
        throw "Benchmark directories must be outside the workspace: $Path"
    }
}
# Invoke-BenchmarkGit checks every native Git exit code.
function Invoke-BenchmarkGit([string[]]$Arguments) {
    $result = @(& git @Arguments)
    if ($LASTEXITCODE -ne 0) { throw "Git failed with exit code $LASTEXITCODE" }
    return ,$result
}
# Get-EnolaSnapshot hashes exact bytes in ordinal relative-path order, excluding Git metadata.
function Get-EnolaSnapshot {
    $paths = [string[]]@(Get-ChildItem -LiteralPath $checkout -File -Recurse -Force | Where-Object {
        -not $_.FullName.StartsWith($checkout + '\.git\', [StringComparison]::OrdinalIgnoreCase)
    } | ForEach-Object { $_.FullName.Substring($checkout.Length + 1).Replace('\', '/') })
    [Array]::Sort($paths, [StringComparer]::Ordinal)
    $records = [Text.StringBuilder]::new()
    $bytes = 0L; $goFiles = 0; $productionGoFiles = 0
    foreach ($relative in $paths) {
        $path = Join-Path $checkout $relative
        $bytes += (Get-Item -LiteralPath $path).Length
        $digest = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash.ToLowerInvariant()
        [void]$records.Append($relative).Append([char]0).Append($digest).Append([char]10)
        if ($relative.EndsWith('.go', [StringComparison]::Ordinal)) {
            $goFiles++
            if (-not $relative.EndsWith('_test.go', [StringComparison]::Ordinal)) { $productionGoFiles++ }
        }
    }
    $sha256 = [Security.Cryptography.SHA256]::Create()
    try { $hash = $sha256.ComputeHash([Text.Encoding]::UTF8.GetBytes($records.ToString())) } finally { $sha256.Dispose() }
    [ordered]@{
        SHA256 = -join ($hash | ForEach-Object { $_.ToString('x2') })
        Files = $paths.Count; Bytes = $bytes; GoFiles = $goFiles; ProductionGoFiles = $productionGoFiles
        HashContract = 'Ordinal relative slash path + NUL + lowercase SHA256(file bytes) + LF; Git metadata excluded; core.autocrlf=false'
    }
}
Assert-ExternalDirectory $CacheRoot
Assert-ExternalDirectory $OutputRoot
if (Test-Path -LiteralPath $OutputRoot) { throw "Output already exists: $OutputRoot" }
if ($OutputRoot -eq $checkout -or $OutputRoot.StartsWith($checkout + '\', [StringComparison]::OrdinalIgnoreCase)) { throw 'Output must be outside the source tree' }
if ($BaselineModuleRoot) {
    if ($Profile) { throw 'Profile mode is not a normal baseline comparison' }
    $BaselineModuleRoot = (Resolve-Path -LiteralPath $BaselineModuleRoot).Path
    $actual = Invoke-BenchmarkGit @('-C', $BaselineModuleRoot, 'rev-parse', 'HEAD')
    if ($actual[0] -cne $baselineRevision) { throw "Baseline must be CodeIndex $baselineRevision" }
    $dirty = Invoke-BenchmarkGit @('-C', $BaselineModuleRoot, 'status', '--porcelain')
    if ($dirty.Count -ne 0) { throw 'Baseline CodeIndex worktree must be clean' }
}
New-Item -ItemType Directory -Path $OutputRoot -Force | Out-Null
$report = [ordered]@{ Status = 'pending'; Repository = $repository; Revision = $revision; Profile = [bool]$Profile; NoSemantic = [bool]$NoSemantic; Runs = @() }
try {
    New-Item -ItemType Directory -Path $CacheRoot -Force | Out-Null
    $fresh = -not (Test-Path -LiteralPath $checkout)
    if (-not (Test-Path -LiteralPath $checkout)) {
        $null = Invoke-BenchmarkGit @('clone', '-c', 'core.autocrlf=false', '--filter=blob:none', '--no-checkout', '--depth', '1', $repository, $checkout)
    }
    $origin = Invoke-BenchmarkGit @('-C', $checkout, 'remote', 'get-url', 'origin')
    if ($origin[0] -cne $repository) { throw 'Unexpected benchmark cache origin' }
    $dirty = Invoke-BenchmarkGit @('-C', $checkout, 'status', '--porcelain', '--untracked-files=all', '--ignored=matching')
    if (-not $fresh -and $dirty.Count -ne 0) { throw 'Benchmark checkout has local or ignored changes' }
    $head = Invoke-BenchmarkGit @('-C', $checkout, 'rev-parse', '--verify', 'HEAD')
    if ($fresh -or $head[0] -cne $revision) {
        $null = Invoke-BenchmarkGit @('-C', $checkout, 'fetch', '--depth', '1', 'origin', $revision)
        $null = Invoke-BenchmarkGit @('-C', $checkout, '-c', 'core.autocrlf=false', 'checkout', '--detach', $revision)
    }
    $actual = Invoke-BenchmarkGit @('-C', $checkout, 'rev-parse', 'HEAD')
    if ($actual[0] -cne $revision) { throw 'Pinned Enola revision mismatch' }
    $eol = Invoke-BenchmarkGit @('-C', $checkout, 'ls-files', '--eol')
    if (@($eol | Where-Object { $_ -match 'w/crlf|w/mixed' }).Count -ne 0) { throw 'Benchmark checkout has noncanonical line endings' }
    if (-not (Test-Path -LiteralPath (Join-Path $checkout 'LICENSE') -PathType Leaf)) { throw 'Missing Enola license' }
    $tree = Invoke-BenchmarkGit @('-C', $checkout, 'rev-parse', "$revision^{tree}")
    $snapshot = Get-EnolaSnapshot
    $report.Tree = $tree[0]; $report.Source = $snapshot; $report.License = 'Apache-2.0'; $report.SourceRoot = $checkout
    $report.GoDirective = (Select-String -Path (Join-Path $checkout 'go.mod') -Pattern '^go ' | Select-Object -First 1).Line
    $report | ConvertTo-Json -Depth 15 | Set-Content -LiteralPath "$OutputRoot/baseline.json" -Encoding UTF8
    $specs = @()
    if ($BaselineModuleRoot) { $specs += @{ Name = 'B1'; Module = $BaselineModuleRoot; ModFile = $BaselineModFile } }
    $specs += @{ Name = 'O1'; Module = (Join-Path $workspaceRoot 'codeindex'); ModFile = '' }
    foreach ($spec in $specs) {
        $runPath = Join-Path $OutputRoot $spec.Name
        $run = [ordered]@{ Trial = $spec.Name; ModuleRoot = $spec.Module; Status = 'pending' }
        try {
            & "$PSScriptRoot/run.ps1" -Root $checkout -ModuleRoot $spec.Module -BuildModFile $spec.ModFile -OutputRoot $runPath -Trial $spec.Name -Profile:$Profile -NoSemantic:$NoSemantic
            $run.Status = 'accepted'
        } catch {
            $run.Status = 'rejected'; $run.Error = $_.Exception.Message
        }
        $report.Runs += $run
        $report | ConvertTo-Json -Depth 15 | Set-Content -LiteralPath "$OutputRoot/baseline.json" -Encoding UTF8
    }
    $after = Get-EnolaSnapshot
    if ($after.SHA256 -cne $snapshot.SHA256) { throw 'Enola source changed during measurement' }
    if (@($report.Runs | Where-Object { $_.Status -cne 'accepted' }).Count -ne 0) { throw 'One or more Enola measurements failed; see individual run evidence' }
    if ($BaselineModuleRoot) {
        $comparisonPath = Join-Path $OutputRoot 'comparison.json'
        & python "$PSScriptRoot/compare.py" "$OutputRoot/B1/results/B1/codeindex.sqlite" "$OutputRoot/O1/results/O1/codeindex.sqlite" --output $comparisonPath
        if ($LASTEXITCODE -ne 0) { throw 'Enola graph comparison failed' }
        $report.Comparison = $comparisonPath
    }
    $report.Status = 'accepted'
} catch {
    $report.Status = 'rejected'; $report.Error = $_.Exception.Message
    throw
} finally {
    $report.CompletedUTC = [DateTime]::UtcNow.ToString('o')
    $report | ConvertTo-Json -Depth 15 | Set-Content -LiteralPath "$OutputRoot/baseline.json" -Encoding UTF8
    Write-Output "ENOLA_BASELINE=$OutputRoot"
}
