# Testing

Use the repository PowerShell entry point so local and CI runs use the same boundaries:

```powershell
.\scripts\test.cmd -Mode unit
.\scripts\test.cmd -Mode coverage
.\scripts\test.cmd -Mode race
```

The command wrapper applies `ExecutionPolicy Bypass` only to its child PowerShell process,
so it works on machines that disable direct `.ps1` execution without changing machine or
user policy. `unit` randomizes test order. `coverage` quotes the complete `-coverprofile` argument for
PowerShell and writes `coverage.out`. `race` runs high-risk package groups serially with a
Go-internal five-minute timeout per group, so a blocked test emits goroutine stacks instead
of being silently terminated by one repository-wide outer timeout.

The integration-heavy `indexer` and `testdata-indexer` packages are isolated because their
parser fixtures dominate runtime. Do not run race groups concurrently on the same machine;
CPU, linker, and temporary SQLite contention can make healthy suites appear stalled.
