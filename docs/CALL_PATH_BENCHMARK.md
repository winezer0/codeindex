# Call-path benchmark procedure

The call-path benchmarks measure both correctness-bound scan counts and runtime.
Scan-count regressions are enforced by `TestCallPathScanBaselines` and
`TestTraceCallPathBackendScanBaselines`; wall-clock values are diagnostic because
they depend on the host and SQLite setup.

Run a repeatable sample from the `codeindex` module:

```powershell
go test ./graph/graphquery ./tools/queryserv -run '^$' -bench 'TraceCallPath' -benchmem -count=10 > call-path.current.txt
benchstat call-path.baseline.txt call-path.current.txt
```

Use the same machine, Go version, benchmark filter, and graph sizes for both
files. Compare `scanned_nodes/op` and `scanned_edges/op` first; investigate
runtime changes only after scan counts remain stable. The important scenarios
are long chains, high-fanout reachable and unreachable targets, unbalanced
frontiers, and both Memory and SQLite backends.

## Acceptance record

Before accepting a change, record the Go version, operating system, backend,
graph size, benchmark command, and `benchstat` output. The acceptance criteria
are:

- the call-path scan-baseline tests pass;
- `scanned_nodes/op` and `scanned_edges/op` do not regress against the checked-in baselines;
- wall-clock changes are reported as diagnostic evidence, without treating a
  host-dependent value as a fixed correctness threshold.
