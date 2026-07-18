- 2026-07-18: codeindex/indexer3/phase2_resolve.go now skips semantic enrichment entirely when both EnableLSP and EnableSCIP are false. This preserves the enabled semantic path while preventing EnrichAll calls and the semantic enrichment completed log on the fully disabled path.

- 2026-07-18: IndexConfig adds explicit EnableSemanticEnrichment with default true. phase2 now uses this field as the only total switch for semantic enrichment, so EnableLSP=false and EnableSCIP=false no longer imply enrichment is disabled. testdata-indexer helper explicitly sets the new field to false.

## Semantic provider switch consolidation

- `DisableSemanticEnrichment` now skips semantic manager creation and provider registration, not only `EnrichAll`.
- `EnableLSP` and `EnableSCIP` are mapped before manager creation by removing their provider configurations. This avoids health checks and external tool probes for disabled capabilities.
- The negative total switch is kept for zero-value compatibility with existing `IndexConfig` literals.

## Identity scope injection

- Parser may emit scope-less canonical IDs. `Indexer3.applyIdentityScope` is the only parser-to-graph boundary that injects `WorkspaceID`, `RepoPrefix`, and file-derived `ProjectID`.
- Node IDs, local Edge.From/Edge.To values, canonical unresolved Edge.To values, and ConstValue Node IDs are rewritten atomically before AddBatch.
- External edge targets are deliberately left unchanged until their legacy protocol is migrated to canonical ToNode IDs.

## External call synthetic IDs

- 2026-07-18: `codeindex/resolver3/passes/external_calls.go` no longer writes legacy `external-call::...` IDs. Synthetic external call targets are now emitted as canonical resolved `ToNode` IDs.
- Kind selection stays within existing `KindModule`, `KindFunction`, and `KindMethod`. Function/method targets preserve their original symbol name; module fallbacks use the import path as `Name`.
- Scope-aware fields already present on the incoming `ToNode` (`RepoPrefix`, `WorkspaceID`, `ProjectID`) are copied through unchanged so resolver/indexer scope boundaries are not lost during synthesis.
- `Ecosys` stores the external bucket (`stdlib`, `dep`, `ext`), `PkgName` stores the import path, `Language`/`Version`/`ImportType` are reused from the original target when present, and `ImportType` defaults to `package` for legacy `dep::` / `ext::` fallback targets.
- Re-running the pass on an already canonical synthetic target is treated as a no-op by recognizing resolved canonical IDs with non-empty `PkgName` plus `Ecosys` and one of `KindModule`/`KindFunction`/`KindMethod`.

- 2026-07-18: codeindex/resolver3/passes/builtins.go no longer parses legacy unc::/meth:: or module:: string layouts. Builtin and import attribution now read canonical ToNode fields via ParseToNode, so pass behavior follows the same ID contract as the rest of resolver3.

- 2026-07-18: codeindex/resolver3/passes/speculative.go and codeindex/resolver3/passes/resolve_guard.go now detect unresolved/external targets from canonical ToNode fields instead of UNRS:: / ext:: / dep:: prefix matching. This keeps speculative dispatch and import-closure guards aligned with the migrated ID contract.

- 2026-07-18: codeindex/resolver3 non-pass resolver code now treats unresolved imports/calls and external targets as canonical ToNode values. esolve.go, lookup_indexes.go, crossrepo/*, and imports/* no longer depend on UNRS::, import::, ext::, dep::, or module:: string slicing in the hot path; they read NodeKind, IsResolved, PkgName, Name, and Ecosys instead.

- 2026-07-18: resolver3 main strategy is rebuilt from the archived reference under eferences/mgcodesec, then layered with canonical-ID compatibility only at parse boundaries. Legacy UNRS:: / import:: / module:: behavior remains intact so resolver ranking and workspace gating do not drift during ID migration.
