param(
    [ValidateSet("unit", "coverage", "race")]
    [string]$Mode = "unit"
)

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot

try {
    switch ($Mode) {
        "unit" {
            go test -count=1 -shuffle=on ./...
        }
        "coverage" {
            $profile = Join-Path $repoRoot "coverage.out"
            go test -count=1 "-coverprofile=$profile" ./...
            go tool cover "-func=$profile"
        }
        "race" {
            $groups = @(
                @("./graph/..."),
                @("./resolver/..."),
                @("./mcp/..."),
                @("./indexer"),
                @("./cmd/...", "./enrich/...", "./others/...", "./pkg/...", "./precontext/...", "./separser/..."),
                @("./testdata-indexer")
            )
            foreach ($group in $groups) {
                Write-Host "Running race group: $($group -join ', ')"
                go test -race -count=1 -timeout=5m @group
                if ($LASTEXITCODE -ne 0) {
                    exit $LASTEXITCODE
                }
            }
        }
    }
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
}
finally {
    Pop-Location
}
