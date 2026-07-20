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

- 2026-07-18: codeindex/resolver3/passes/builtins.go no longer parses legacy func::/meth:: or module:: string layouts. Builtin and import attribution now read canonical ToNode fields via ParseToNode, so pass behavior follows the same ID contract as the rest of resolver3.

- 2026-07-18: codeindex/resolver3/passes/speculative.go and codeindex/resolver3/passes/resolve_guard.go now detect unresolved/external targets from canonical ToNode fields instead of UNRS:: / ext:: / dep:: prefix matching. This keeps speculative dispatch and import-closure guards aligned with the migrated ID contract.

- 2026-07-18: codeindex/resolver3 non-pass resolver code now treats unresolved imports/calls and external targets as canonical ToNode values. resolve.go, lookup_indexes.go, crossrepo/*, and imports/* no longer depend on UNRS::, import::, ext::, dep::, or module:: string slicing in the hot path; they read NodeKind, IsResolved, PkgName, Name, and Ecosys instead.

- 2026-07-18: resolver3 main strategy is rebuilt from the archived reference under references/mgcodesec, then layered with canonical-ID compatibility only at parse boundaries. Legacy UNRS:: / import:: / module:: behavior remains intact so resolver ranking and workspace gating do not drift during ID migration.

## Canonical ToNode resolver compatibility fixes

- 2026-07-18: resolver3 import target extraction now accepts canonical `KindImport` ToNodes even when `IsResolved=true`. Parser-side Go import edges use resolved import ToNodes to represent structured import paths, so resolver must treat `KindImport` as an import descriptor rather than a final graph node.
- 2026-07-18: unresolved call name extraction now falls back from `Name` to `Method`. This covers method-only ToNodes such as TypeScript member calls and repo-prefixed canonical unresolved IDs.
- 2026-07-18: imported-call rematching now includes transient sources (`SourceImport`, `SourceUnknown`) and is restricted to `EdgeCalls`, preventing import edges from entering call-specific rewrite logic.
- 2026-07-18: builtin and bare-name passes now accept typed unresolved ToNodes. `KindFunction` can resolve to builtins, while `KindLocal` and `KindParam` can bind to in-scope local or parameter nodes. The previous typed-unresolved skip test was rewritten to assert the new behavior.

## 2026-07-19 edge Via persistence

- Added a first-class `via` column to SQLite edges and wired insert, scan, attribute update, lookup, and conditional edge queries to `basetypes.Edge.Via`.
- Kept legacy `MetaVia` out of the JSON meta blob for new writes; Via is stored as a typed edge column.
- Added a round-trip assertion covering `Edge.Via` storage and confirming the legacy meta key is not emitted.

## 2026-07-19 contracts rewrite

- Split the contract main path into `contracts4/extract`, `contracts4/commit`, and `contracts4/resolve`.
- `extract` now works from the current file `ExtractionResult` and source bytes instead of reading the global graph.
- `commit` writes `KindContract` nodes plus local `provides/consumes` edges and stores the canonical contract ID in `MetaContractID`.
- `resolve` rebuilds a temporary registry from graph contract nodes, using incoming contract edges to recover scoped `SymbolID` values after identity rewriting.
- Moved Contract/Role/Registry/ID helpers into `contracts4/model`; `contracts3` root now exposes compatibility aliases plus the legacy extractor registry.
- Moved source/config scanners, matching, and synthesis implementations into `contracts4/codescan`, `contracts4/cfgscan`, `contracts4/matching`, and `contracts4/synthesis`.
- `contracts4` uses explicit extractor composition through `extract.BuiltinExtractors()` and does not use the old global extractor registry.
- `contracts4/extract.Input` now carries `*basetypes.ParserContext`. `extract.Result.AddContract` applies context centrally, mirroring parser `ExtractionResult.AddNode/AddEdge`, so contracts inherit workspace/project/module fields without changing every scanner.
- `contracts4/commit` persists contract scope fields onto `KindContract` nodes, allowing resolver-side registry rebuilds to retain module/project boundaries.
- Added Contracts4 regression coverage for cfgscan extractors, commit boundary behavior, resolver scope/context rebuilds, and representative Contracts3/Contracts4 equivalence checks.
- Indexer3 production contract extraction and phase3 resolution now use Contracts4 directly; remaining Contracts3 imports under Contracts4 are limited to equivalence tests.
- Removed `Indexer3.contractRegistry` as long-lived state. Phase3 now treats graph `KindContract` nodes and contract edges as the source of truth.

## 2026-07-19 ParserContext module hints

- Phase0 now caches parsed module specs on Indexer3 and normalizes rootPath when Phase0PreScan is called directly.
- buildParserContext now fills ModuleContext.Dependencies, WorkspacePkgs, PathAliases, and a module import-path-oriented ModuleName.
- Dependency hints are sourced from existing manifest parsers; npm alias dependencies also add the real package name as a dep hint.
- Workspace package hints are sourced from PackageIndex packages/directories and Go module import paths; no cross-file binding is performed.
- TypeScript path aliases are converted from the existing tsalias collection into ParserContext PathAliases for parser import normalization.

## 2026-07-20 language metadata and resolver split

- Removed the unused `codeindex/pkg/lang` package after splitting its useful data by responsibility.
- File-extension knowledge moved into `parser/langmeta/detect`; this remains non-semantic parser metadata.
- JS/Python builtin instance-method knowledge moved into `parser/langmeta/builtin`; resolver can reuse the existing builtin registry instead of a second table.
- Resolver-only call arity matching now lives inside `codeindex/resolver3` and filters same-name callable candidates using `Edge.ArgCount`, `ToNode.ArgCount`, `Node.ArgCount`, and `EdgeParamOf` counts.
- 2026-07-20: Converged resolver synthetic target metadata. Resolver-generated placeholder nodes no longer write Ecosys=external or new MetaExternal=true; external/import source is represented by Edge.Source and synthetic node shape is represented by Node.Meta[MetaSynthetic] plus Node.Meta[MetaSource]. Synthetic fallback origins were downgraded from st_resolved to st_inferred where targets are resolver placeholders.
- Updated the Go relationship analysis report to classify external relationships from Edge.Source instead of ToNode.Ecosys. The refreshed Go report now shows stdlib imports as source=std, empty ecosystem, and origin=ast_inferred.

## 2026-07-20 entry point audit edges

- Entry point detection now writes both node metadata and graph topology. Nodes keep `Meta["entry_points"]` as the multi-identity list, while each detected identity also creates a `framework_entry` edge.
- Added `basetypes.EdgeFrameworkEntry` and `basetypes.ViaFrameworkEntry`. `Via` records the stable generation channel (`framework.entry`); the specific entry identity remains in edge/node `Meta["entry_points"]`.
- Each file gets a synthetic `KindBuiltin` runtime node per entry identity. The edge direction is runtime node -> entry node, so audit queries can find entry points from incoming edges and structural dead-code checks can treat them as reachable when `framework_entry` is allowed.

## 2026-07-20 context and resolver split

- TypeScript alias context construction now lives in `context/tsalias` and `context/tsaliascache`; `resolver3/tsaliasresolve` and `resolver3/tsaliasutil` only consume prepared alias maps.
- `modules.PackageIndex` is now a compatibility alias over `context/packageindex.PackageIndex`, so project package-name context is created outside resolver packages.
- `resolver3/imports.ResolveProjectInternalImports` now receives `*packageindex.PackageIndex` explicitly. Phase0 builds the context on `Indexer3`, and Phase2 passes it into the import resolver without package-global resolver state.
- Parser context construction moved into `context/parserctx`. `indexer3` now only ensures cached context inputs exist and delegates `basetypes.ParserContext` assembly to the context package.
- Contract registry reconstruction moved into `context/contractctx`. `contracts4/resolve` now consumes the rebuilt registry for graph passes, while `resolve.BuildRegistry` remains a compatibility wrapper.

## 2026-07-20 Phase0 precontext boundary

- `Phase0PreScan` now only prepares parser precontext: manifest specs, TypeScript aliases, and package index. It no longer adds graph nodes or edges.
- Dependency module and workspace graph artifacts moved to `indexer3/internal/modulegraph` and are materialized at the start of Phase2 from the cached precontext.
- Import-to-module dependency linking moved out of `precontext/modules` into `resolver3/imports` as `LinkModuleImports` / `LinkModuleImportsIn`.
- `precontext/modules` now keeps manifest/workspace parsing data and pure module ID helpers only; graph-writing APIs were removed from that package.
