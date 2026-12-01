param(
    [Parameter(Mandatory=$true)][string]$Root,
    [Parameter(Mandatory=$true)][string]$Baseline,
    [Parameter(Mandatory=$true)][string]$Candidate,
    [Parameter(Mandatory=$true)][string]$OutputRoot,
    [string[]]$Trials = @('B1', 'O1', 'B2', 'O2', 'B3', 'O3')
)

$ErrorActionPreference = 'Stop'
# Normalize separators and relative paths before matching Windows process paths.
$Baseline = [IO.Path]::GetFullPath((Resolve-Path -LiteralPath $Baseline).ProviderPath)
$Candidate = [IO.Path]::GetFullPath((Resolve-Path -LiteralPath $Candidate).ProviderPath)
$savedLimits = @{}
foreach ($name in @('CODEINDEX_INDEX_WORKER_PROCESS','CODEINDEX_INDEX_HARD_CPU_PERCENT','CODEINDEX_INDEX_HARD_MEMORY_COMMIT_BYTES')) {
    $savedLimits[$name] = [Environment]::GetEnvironmentVariable($name)
}
try {
$env:CODEINDEX_INDEX_WORKER_PROCESS = '1'
$env:CODEINDEX_INDEX_HARD_CPU_PERCENT = '75'
$env:CODEINDEX_INDEX_HARD_MEMORY_COMMIT_BYTES = '12884901888'
New-Item -ItemType Directory -Path $OutputRoot -Force | Out-Null

foreach ($trial in $Trials) {
    $executable = if ($trial.StartsWith('B')) { $Baseline } else { $Candidate }
    $trialPath = Join-Path $OutputRoot $trial
    if (Test-Path -LiteralPath $trialPath) { throw "Trial already exists: $trialPath" }
    New-Item -ItemType Directory -Path $trialPath | Out-Null
    $arguments = @(
        $Root, "$trialPath\codeindex.sqlite", "$trialPath\parent-cpu.pprof",
        "$trialPath\parent-heap.pprof", "$trialPath\events.jsonl", "$trialPath\summary.json"
    ) | ForEach-Object { '"' + $_ + '"' }
    $process = Start-Process -FilePath $executable -ArgumentList $arguments -WindowStyle Hidden -PassThru -RedirectStandardOutput "$trialPath\stdout.log" -RedirectStandardError "$trialPath\stderr.log"
    $null = $process.Handle
    $processName = [IO.Path]::GetFileName($executable)
    $observed = @{}
    $peakWorkingSet = 0L
    $peakPrivateBytes = 0L
    $started = [DateTime]::UtcNow
    $lastReport = $started
    while (-not $process.HasExited) {
        $workers = @(Get-CimInstance Win32_Process -Filter "Name = '$processName'" | Where-Object { $_.ExecutablePath -eq $executable })
        $workingSet = 0L
        $privateBytes = 0L
        foreach ($worker in $workers) {
            $observed[$worker.ProcessId] = [pscustomobject]@{
                CPU = ([double]$worker.KernelModeTime + [double]$worker.UserModeTime) / 10000000
                ReadBytes = [long]$worker.ReadTransferCount
                WriteBytes = [long]$worker.WriteTransferCount
            }
            $workingSet += [long]$worker.WorkingSetSize
            $privateBytes += [long]$worker.PrivatePageCount
        }
        $peakWorkingSet = [Math]::Max($peakWorkingSet, $workingSet)
        $peakPrivateBytes = [Math]::Max($peakPrivateBytes, $privateBytes)
        $memory = Get-CimInstance Win32_PerfFormattedData_PerfOS_Memory
        $disk = Get-CimInstance Win32_PerfFormattedData_PerfDisk_PhysicalDisk -Filter "Name = '_Total'"
        [pscustomobject]@{
            At = [DateTime]::UtcNow.ToString('o')
            WorkingSetBytes = $workingSet
            PrivateBytes = $privateBytes
            AvailableBytes = $memory.AvailableBytes
            PagesInputPerSec = $memory.PagesInputPersec
            SystemDiskWriteBytesPerSec = $disk.DiskWriteBytesPersec
        } | Export-Csv -LiteralPath "$trialPath\resources.csv" -NoTypeInformation -Append
        if (([DateTime]::UtcNow - $lastReport).TotalSeconds -ge 30) {
            Write-Output "$trial running $([int]([DateTime]::UtcNow - $started).TotalSeconds)s"
            $lastReport = [DateTime]::UtcNow
        }
        Start-Sleep -Seconds 2
        $process.Refresh()
    }
    $process.WaitForExit()
    $samples = @($observed.Values)
    $resources = [ordered]@{
        Trial = $trial
        Executable = $executable
        ExecutableSHA256 = (Get-FileHash -LiteralPath $executable -Algorithm SHA256).Hash
        ExitCode = $process.ExitCode
        SampledProcessCount = $observed.Count
        PeakSampledWorkingSetBytes = $peakWorkingSet
        PeakSampledPrivateBytes = $peakPrivateBytes
        SampledCPUSeconds = ($samples | Measure-Object CPU -Sum).Sum
        SampledReadTransferBytes = ($samples | Measure-Object ReadBytes -Sum).Sum
        SampledWriteTransferBytes = ($samples | Measure-Object WriteBytes -Sum).Sum
        SamplingIntervalSeconds = 2
        SamplingScope = 'exact executable path; short-lived descendants may be missed'
        IOScope = 'process transfer counters include cached IO; disk rate covers the system'
    }
    $resources | ConvertTo-Json | Set-Content -LiteralPath "$trialPath\resources.json" -Encoding UTF8
    if ($process.ExitCode -ne 0) { throw "Trial $trial exited with code $($process.ExitCode)" }
    $summary = Get-Content -Raw -LiteralPath "$trialPath\summary.json" | ConvertFrom-Json
    if ($summary.Error) { throw "Trial $trial failed: $($summary.Error)" }
    Write-Output "$trial completed $($summary.ElapsedMS)ms peak_commit=$($summary.Worker.peak_job_commit_bytes)"
}
} finally {
    foreach ($name in $savedLimits.Keys) { [Environment]::SetEnvironmentVariable($name, $savedLimits[$name]) }
}
