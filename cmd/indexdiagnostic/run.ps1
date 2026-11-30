param(
    [Parameter(Mandatory=$true)][string]$Root,
    [Parameter(Mandatory=$true)][string]$OutputRoot,
    [switch]$Profile
)

$ErrorActionPreference = 'Stop'
# Get-BuildManifest fingerprints local modules, including untracked candidate sources.
function Get-BuildManifest([string]$moduleRoot) {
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
$moduleRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$sourceRoot = (Resolve-Path -LiteralPath $Root).Path
$destination = [IO.Path]::GetFullPath($OutputRoot)
if (Test-Path -LiteralPath $destination) { throw "Output already exists: $destination" }
if ($destination.StartsWith($sourceRoot.TrimEnd('\') + '\', [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Output must be outside the source tree'
}
New-Item -ItemType Directory -Path $destination | Out-Null
[ordered]@{ Status='pending' } | ConvertTo-Json | Set-Content -LiteralPath "$destination/acceptance.json" -Encoding UTF8
$environmentNames = @('PATH','GOWORK','GOFLAGS','GOCACHE','GOMODCACHE','CGO_ENABLED','CODEINDEX_INDEX_WORKER_PROCESS','CODEINDEX_INDEX_HARD_CPU_PERCENT','CODEINDEX_INDEX_HARD_MEMORY_COMMIT_BYTES','CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE','CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR')
$saved = @{}
foreach ($name in $environmentNames) { $saved[$name] = [Environment]::GetEnvironmentVariable($name) }
Push-Location $moduleRoot
try {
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
    & rtk proxy go build -o $executable ./cmd/indexdiagnostic
    if ($LASTEXITCODE -ne 0) { throw 'Diagnostic build failed' }
    $files = @(Get-ChildItem -LiteralPath $sourceRoot -File -Recurse | Sort-Object FullName | ForEach-Object {
        [ordered]@{ path=$_.FullName.Substring($sourceRoot.Length).TrimStart('\'); bytes=$_.Length; sha256=(Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash }
    })
    $files | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath "$destination/source-manifest.json" -Encoding UTF8
    [ordered]@{
        CapturedUTC=[DateTime]::UtcNow.ToString('o'); Source=$sourceRoot; Profile=[bool]$Profile
        BuildInfo=@(& rtk proxy go version -m $executable); SourceStatus=@(& rtk proxy git status --short)
        SourceRevision=(& rtk proxy git rev-parse HEAD); BinarySHA256=(Get-FileHash $executable -Algorithm SHA256).Hash
        ParserRevision=(& rtk proxy git -C ../parser rev-parse HEAD); ParserStatus=@(& rtk proxy git -C ../parser status --short)
        SemanticRevision=(& rtk proxy git -C ../semantic rev-parse HEAD); SemanticStatus=@(& rtk proxy git -C ../semantic status --short)
        AvailableMemoryBytes=(Get-CimInstance Win32_OperatingSystem).FreePhysicalMemory * 1KB
        CPUPercent=75; MemoryCommitLimitBytes=12884901888; BuildWorkspace='off'
    } | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath "$destination/environment.json" -Encoding UTF8
    $env:CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE = $null
    $env:CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR = $null
    if ($Profile) {
        $env:CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE = "$destination/worker-cpu.pprof"
        $env:CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR = "$destination/worker-memory"
    }
    & "$PSScriptRoot/measure.ps1" -Root $sourceRoot -Baseline $executable -Candidate $executable -OutputRoot "$destination/results" -Trials O1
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
