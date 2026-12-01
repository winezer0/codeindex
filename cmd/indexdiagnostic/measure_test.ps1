$ErrorActionPreference = 'Stop'
$runner = Join-Path $PSScriptRoot 'measure.ps1'
$sandbox = Join-Path ([IO.Path]::GetTempPath()) ('codeindex-measure-check-' + [guid]::NewGuid().ToString('N'))
$inputDirectory = Join-Path $sandbox 'input with spaces'
New-Item -ItemType Directory -Path $inputDirectory -Force | Out-Null
$binary = Join-Path $inputDirectory 'indexdiagnostic.exe'
Set-Content -LiteralPath $binary -Value 'test binary' -Encoding UTF8

# Start-Process simulates one sampled iteration without starting an executable.
function Start-Process {
    param($FilePath, $ArgumentList, $WindowStyle, [switch]$PassThru, $RedirectStandardOutput, $RedirectStandardError)
    $global:measureExecutable = $FilePath
    if ($WindowStyle -ne 'Hidden') { throw 'Process window was not hidden' }
    $summary = [ordered]@{ ElapsedMS=1; Worker=@{ peak_job_commit_bytes=1000 }; Error='' }
    $summary | ConvertTo-Json | Set-Content -LiteralPath $ArgumentList[5].Trim('"') -Encoding UTF8
    $process = [pscustomobject]@{ Handle=1; HasExited=$false; ExitCode=0 }
    if ($global:measureMode -eq 'process-failure') { $process.ExitCode=7 }
    $process | Add-Member ScriptMethod Refresh { $this.HasExited=$true }
    $process | Add-Member ScriptMethod WaitForExit {}
    return $process
}

# Get-CimInstance includes an unrelated same-name process to verify isolation.
function Get-CimInstance {
    param($ClassName, $Filter)
    switch ($ClassName) {
        'Win32_Process' {
            [pscustomobject]@{
                ExecutablePath=[IO.Path]::GetFullPath($global:measureExecutable).ToUpperInvariant(); ProcessId=11
                KernelModeTime=10000000; UserModeTime=20000000
                ReadTransferCount=200; WriteTransferCount=300
                WorkingSetSize=800; PrivatePageCount=1000
            }
            [pscustomobject]@{
                ExecutablePath='C:\unrelated\indexdiagnostic.exe'; ProcessId=99
                KernelModeTime=90000000; UserModeTime=90000000
                ReadTransferCount=900; WriteTransferCount=900
                WorkingSetSize=9000; PrivatePageCount=9000
            }
        }
        'Win32_PerfFormattedData_PerfOS_Memory' { [pscustomobject]@{ AvailableBytes=10000; PagesInputPersec=0 } }
        'Win32_PerfFormattedData_PerfDisk_PhysicalDisk' { [pscustomobject]@{ DiskWriteBytesPersec=0 } }
        default { throw "Unexpected CIM class: $ClassName" }
    }
}

# Start-Sleep removes the sampling delay from this isolated harness.
function Start-Sleep { param($Seconds) }

$names = @('CODEINDEX_INDEX_WORKER_PROCESS','CODEINDEX_INDEX_HARD_CPU_PERCENT','CODEINDEX_INDEX_HARD_MEMORY_COMMIT_BYTES')
$saved = @{}
foreach ($name in $names) { $saved[$name]=[Environment]::GetEnvironmentVariable($name) }
Push-Location $sandbox
try {
    foreach ($mode in @('native','forward-slashes','relative','process-failure')) {
        $global:measureMode=$mode
        $executable = switch ($mode) {
            'forward-slashes' { $binary.Replace('\','/') }
            'relative' { './input with spaces/indexdiagnostic.exe' }
            default { $binary }
        }
        foreach ($name in $names) { [Environment]::SetEnvironmentVariable($name, 'sentinel') }
        $output = Join-Path $sandbox $mode
        $failure=''
        try {
            & $runner -Root $inputDirectory -Baseline $executable -Candidate $executable -OutputRoot $output -Trials @('B1','O1')
        } catch { $failure=$_.Exception.Message }
        if ($mode -eq 'process-failure') {
            if ($failure -cne 'Trial B1 exited with code 7') { throw "Wrong failure: $failure" }
        } elseif ($failure) { throw $failure }
        $trials = if ($mode -eq 'process-failure') { @('B1') } else { @('B1','O1') }
        foreach ($trial in $trials) {
            $resources=Get-Content -Raw -LiteralPath "$output/$trial/resources.json" | ConvertFrom-Json
            if ($resources.Executable -cne $binary) { throw "Executable was not normalized: $mode" }
            if ($resources.SampledProcessCount -ne 1 -or $resources.SampledCPUSeconds -ne 3 -or
                $resources.PeakSampledPrivateBytes -ne 1000 -or $resources.PeakSampledWorkingSetBytes -ne 800 -or
                $resources.SampledReadTransferBytes -ne 200 -or $resources.SampledWriteTransferBytes -ne 300) {
                throw "Target process sampling failed: $mode $trial"
            }
            $samples=@(Import-Csv -LiteralPath "$output/$trial/resources.csv")
            if ($samples.Count -ne 1 -or $samples[0].PrivateBytes -ne '1000') { throw "Wrong samples: $mode $trial" }
        }
        foreach ($name in $names) {
            if ([Environment]::GetEnvironmentVariable($name) -cne 'sentinel') { throw "Environment leaked: $mode $name" }
        }
        Write-Output "PASS $mode"
    }
} finally {
    Pop-Location
    foreach ($name in $names) { [Environment]::SetEnvironmentVariable($name, $saved[$name]) }
}
