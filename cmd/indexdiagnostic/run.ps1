param(
    [Parameter(Mandatory=$true)][string]$Root,
    [Parameter(Mandatory=$true)][string]$OutputRoot,
    [string]$ModuleRoot = ([IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))),
    [string]$BuildModFile,
    [ValidatePattern('^[BO][0-9]+$')][string]$Trial = 'O1',
    [switch]$Profile,
    [switch]$NoSemantic
)

$ErrorActionPreference = 'Stop'
if (-not (Get-Command rtk -ErrorAction SilentlyContinue)) {
    # rtk forwards raw commands when the optional output filter is unavailable.
    function rtk {
        if ($args.Count -lt 2 -or $args[0] -ne 'proxy') { throw 'Only proxy commands are supported without rtk' }
        $tool = $args[1]
        $toolArgs = @()
        if ($args.Count -gt 2) { $toolArgs = $args[2..($args.Count - 1)] }
        & $tool @toolArgs
    }
}
# Get-BuildManifest fingerprints local modules, including untracked candidate sources.
function Get-BuildManifest([string]$moduleRoot) {
    if ($BuildModFile) {
        foreach ($path in @($BuildModFile, [IO.Path]::ChangeExtension($BuildModFile, '.sum'))) {
            [ordered]@{ path=$path; sha256=(Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash }
        }
    }
    foreach ($module in @($moduleRoot, (Join-Path $moduleRoot '../parser'), (Join-Path $moduleRoot '../semantic'))) {
        $modulePath = [IO.Path]::GetFullPath($module)
        $paths = @(& rtk proxy git -c core.quotepath=false -C $modulePath ls-files --cached --others --exclude-standard)
        if ($LASTEXITCODE -ne 0) { throw "Cannot enumerate module: $modulePath" }
        foreach ($relative in ($paths | Sort-Object -Unique)) {
            if ($relative -notmatch '\.(go|json|yaml|yml|toml)$|(^|/)(go.mod|go.sum)$') { continue }
            $path = Join-Path $modulePath $relative
            if (Test-Path -LiteralPath $path -PathType Leaf) {
                [ordered]@{ path=$path; sha256=(Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash }
            }
        }
    }
}
$moduleRoot = (Resolve-Path -LiteralPath $ModuleRoot).Path
$sourceRoot = (Resolve-Path -LiteralPath $Root).Path
$destination = [IO.Path]::GetFullPath($OutputRoot)
if (Test-Path -LiteralPath $destination) { throw "Output already exists: $destination" }
if ($destination -eq $sourceRoot -or $destination.StartsWith($sourceRoot.TrimEnd('\') + '\', [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Output must be outside the source tree'
}
New-Item -ItemType Directory -Path $destination | Out-Null
[ordered]@{ Status='pending' } | ConvertTo-Json | Set-Content -LiteralPath "$destination/acceptance.json" -Encoding UTF8
$environmentNames = @('PATH','GOWORK','GOFLAGS','GOCACHE','GOMODCACHE','GOTMPDIR','CGO_ENABLED','CODEINDEX_INDEX_WORKER_PROCESS','CODEINDEX_INDEX_HARD_CPU_PERCENT','CODEINDEX_INDEX_HARD_MEMORY_COMMIT_BYTES','CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE','CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR','CODEINDEX_DIAGNOSTIC_NO_SEMANTIC')
$saved = @{}
foreach ($name in $environmentNames) { $saved[$name] = [Environment]::GetEnvironmentVariable($name) }
Push-Location $moduleRoot
try {
    $workspaceRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../../..'))
    $initializer = Join-Path $workspaceRoot 'script/go-workspace-environment.ps1'
    if (Test-Path -LiteralPath $initializer) {
        . $initializer
        Initialize-WorkspaceGoEnvironment -WorkspaceRoot $workspaceRoot
    }
    $env:GOWORK = 'off'
    $env:GOFLAGS = ''
    $env:GOCACHE = 'C:\ISEC\Deving\mgcodesec\gobuild'
    $env:GOMODCACHE = 'C:\ISEC\Deving\mgcodesec\gomod'
    $env:CGO_ENABLED = '1'
    $env:PATH = 'C:\mingw64\bin;' + $env:PATH
    $executable = Join-Path $destination 'indexdiagnostic.exe'
    $buildManifest = @(Get-BuildManifest $moduleRoot)
    $buildManifestJSON = $buildManifest | ConvertTo-Json -Depth 4 -Compress
    $buildManifestJSON | Set-Content -LiteralPath "$destination/build-manifest.json" -Encoding UTF8
    & rtk proxy go env GOCACHE GOMODCACHE
    if ($LASTEXITCODE -ne 0) { throw 'Go environment check failed' }
    $buildArguments = @('build', '-mod=readonly')
    if ($BuildModFile) { $buildArguments += "-modfile=$BuildModFile" }
    & rtk proxy go @buildArguments -o $executable ./cmd/indexdiagnostic
    if ($LASTEXITCODE -ne 0) { throw 'Diagnostic build failed' }
    $files = @(Get-ChildItem -LiteralPath $sourceRoot -File -Recurse | Sort-Object FullName | ForEach-Object {
        [ordered]@{ path=$_.FullName.Substring($sourceRoot.Length).TrimStart('\'); bytes=$_.Length; sha256=(Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash }
    })
    $files | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath "$destination/source-manifest.json" -Encoding UTF8
    [ordered]@{
        CapturedUTC=[DateTime]::UtcNow.ToString('o'); Source=$sourceRoot; Profile=[bool]$Profile; NoSemantic=[bool]$NoSemantic
        BuildInfo=@(& rtk proxy go version -m $executable); SourceStatus=@(& rtk proxy git status --short)
        SourceRevision=(& rtk proxy git rev-parse HEAD); BinarySHA256=(Get-FileHash $executable -Algorithm SHA256).Hash
        ParserRevision=(& rtk proxy git -C ../parser rev-parse HEAD); ParserStatus=@(& rtk proxy git -C ../parser status --short)
        SemanticRevision=(& rtk proxy git -C ../semantic rev-parse HEAD); SemanticStatus=@(& rtk proxy git -C ../semantic status --short)
        AvailableMemoryBytes=(Get-CimInstance Win32_OperatingSystem).FreePhysicalMemory * 1KB
        CPUPercent=75; MemoryCommitLimitBytes=12884901888; BuildWorkspace='off'
    } | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath "$destination/environment.json" -Encoding UTF8
    $env:CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE = $null
    $env:CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR = $null
    $env:CODEINDEX_DIAGNOSTIC_NO_SEMANTIC = ([bool]$NoSemantic).ToString().ToLowerInvariant()
    if ($Profile) {
        $env:CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE = "$destination/worker-cpu.pprof"
        $env:CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR = "$destination/worker-memory"
    }
    & "$PSScriptRoot/measure.ps1" -Root $sourceRoot -Baseline $executable -Candidate $executable -OutputRoot "$destination/results" -Trials $Trial
    if ($NoSemantic) {
        $summary = Get-Content -Raw -LiteralPath "$destination/results/$Trial/summary.json" | ConvertFrom-Json
        $actualConfig = $summary.AnalysisConfig
        if ($null -eq $actualConfig -or $actualConfig.Mode -cne 'no_semantic' -or
            $actualConfig.EnableSemanticPhase -ne $false -or $actualConfig.EnableGoAnalysis -ne $false -or
            $actualConfig.EnableLSP -ne $false -or $actualConfig.EnableSCIP -ne $false) {
            throw 'Diagnostic binary did not confirm no-semantic configuration'
        }
    }
    $afterBuildJSON = @(Get-BuildManifest $moduleRoot) | ConvertTo-Json -Depth 4 -Compress
    if ($afterBuildJSON -cne $buildManifestJSON) {
        throw 'Build inputs changed during measurement; evidence is not a stable-source acceptance'
    }
    if (@(Get-ChildItem -LiteralPath $sourceRoot -File -Recurse).Count -ne $files.Count) {
        throw 'Source file count changed during measurement'
    }
    foreach ($file in $files) {
        $current = Get-Item -LiteralPath (Join-Path $sourceRoot $file.path)
        if ($current.Length -ne $file.bytes -or (Get-FileHash -LiteralPath $current.FullName -Algorithm SHA256).Hash -ne $file.sha256) {
            throw "Source changed during measurement: $($file.path)"
        }
    }
    [ordered]@{ Status='accepted'; CompletedUTC=[DateTime]::UtcNow.ToString('o') } | ConvertTo-Json | Set-Content -LiteralPath "$destination/acceptance.json" -Encoding UTF8
} catch {
    [ordered]@{ Status='rejected'; Error=$_.Exception.Message } | ConvertTo-Json | Set-Content -LiteralPath "$destination/acceptance.json" -Encoding UTF8
    throw
} finally {
    Pop-Location
    foreach ($name in $environmentNames) { [Environment]::SetEnvironmentVariable($name, $saved[$name]) }
}
