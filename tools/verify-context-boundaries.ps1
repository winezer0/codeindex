param(
    [string]$Root = (Resolve-Path (Join-Path $PSScriptRoot ".."))
)

$violations = @()
$sourceFiles = Get-ChildItem -LiteralPath $Root -Recurse -File -Filter "*.go" |
    Where-Object { $_.FullName -notmatch "\\_references\\" -and $_.Name -notlike "*_test.go" }

$forbidden = @(
    "memstore\.Store",
    "NewContextAdapter",
    "read_compat",
    "\bNodeQueryReader\b",
    "\bEdgeQueryReader\b",
    "tools/contract",
    "\bGraphMutationPort\b",
    "(?:graph_store|memstore)\.Read(?![A-Za-z0-9_]*(?:Strict|OrZero)\b)",
    "contract_aliases\.go"
)

foreach ($file in $sourceFiles) {
    $text = Get-Content -LiteralPath $file.FullName -Raw
    foreach ($pattern in $forbidden) {
        if ($text -match $pattern) {
            $violations += "${file.FullName}: forbidden pattern '$pattern'"
        }
    }
}

if ($violations.Count -gt 0) {
    $violations | Sort-Object | Write-Error
    exit 1
}

Write-Output "context boundary check passed ($($sourceFiles.Count) production Go files scanned)"
