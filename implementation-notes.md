## 2026-09-15 exact persisted-edge quality statistics

- Added one shared edge-quality summary contract for memory and SQLite stores. Resolved and unresolved counts are mutually exclusive and exhaustive; candidate evidence is a subset of unresolved edges.
- SQLite computes quality totals with an exact aggregate instead of the bounded detail scan. Call-flow coverage reuses `basetypes.FlowKinds(basetypes.FlowCall)` and exposes its own resolved/unresolved totals.
- Exact quality aggregation partitions resolved edges into exact catalog, callable fallback, and other sources so source ratios cannot be distorted by the detail scan limit.
- Graph statistics expose `EdgeQualityExact`; bounded fallback readers may return detail distributions while explicitly withholding exact coverage.
- Package statistics separate local packages from standard-library and dependency packages that are actual `EdgeCalls` targets; langmeta support does not affect source classification.

## 2026-09-10 unified type candidate query

- `graphquery/typecandidate` is the single persisted-graph query authority for declared, documented, inferred, and absent-annotation fallback type candidates.
- Candidate selection orders AST declarations above documentation, documentation above semantic/data-flow inference, and inference above fallback while preserving resolution state.
- Call-target and seed receiver resolution accept the dedicated `type_candidate` edge after declaration edges, so dynamic-language constructor inference no longer needs to masquerade as `typed_as`.

## 2026-09-07 Go parameter type resolution

- Call-target resolution consumes direct named-type `typed_as` targets for Go parameters.
- The former `pointer` plus `composes` fallback was removed because pointer shape is metadata, not a semantic type-composition relation.

## 2026-09-07 Builtin and standard-library resolution evidence

- `basetypes` evidence and `resolver/resolution` decisions remain the sole promotion protocol; call-target resolution does not introduce a parallel confidence score.
- Intrinsic language builtins may resolve from the language builtin catalog. Standard-library symbols may not resolve from a global name-only lookup and instead require import, package-path, receiver, or equivalent structural evidence.
- Member calls are excluded from global intrinsic-builtin resolution and continue through receiver-aware candidate resolution.
- Cross-language policy tests cover Go, Python, and TypeScript name collisions so a catalog entry alone cannot upgrade an unresolved call.
- Candidate evidence distinguishes compatible argument types from receiver-type evidence. Audit queries inspect all persisted candidates up to the shared limit; over-limit sets are delegated to later AI analysis.
- The standard-library catalog no longer exposes a name-only function confirmation API; exact function lookup requires a package path, while name-only receiver lookup remains candidate discovery only.
- The catalog now exposes an explicitly candidate-only function-name query. Call resolution uses it only after stronger local, import, builtin, and receiver paths fail, filters by language and arity, persists up to ten candidates, and discards over-limit sets without confirming the edge.
- Resolver candidate rank orders query-time branches by exact import path, receiver type, language, and arity, then stable ID; it is never converted into graph confidence. Security hotspot or sink priority remains a query concern and does not influence target likelihood.
- Candidate recall evaluation reports correct and incorrect resolved targets, candidate hits, missing candidates, and branch cost from labeled fixtures.

- 2026-09-03: Added optional routemap v1.2.0 integration at indexer Phase 1.5. The adapter reuses Phase0's Go module
  index, maps project-level route facts into existing route events/contracts/handler edges, and supports full plus
  incremental staging. `RouteMapMode` defaults to `auto`; `force` enables enrichment for complete Go module scans, while
  `off` disables it. routemap failures are logged and do not block the primary index.
- 2026-08-24: Origin calibration now reports `score_gap=precision-OriginScore` and
  `absolute_calibration_error=abs(score_gap)`; the signed `calibration_error` field remains a derived alias for report
  compatibility. Real-project labels require repository, commit, source location, and exact targets, and
  `cmd/origin-calibration --observed` evaluates normalized edges from an index run without changing OriginScore.
- 2026-09-01: Unified topic contracts with the generic contract graph. Parser pub/sub facts are converted per
  `EdgeEmits`/`EdgeListensOn` occurrence into provider/consumer `KindContract` instances, linked through `EdgeProvides`,
  `EdgeConsumes`, and resolver-owned `EdgeMatches`. Topic-specific contract edges and `KindTopic` were removed.
  `FlowEvent` projects generic contract edges only when `MetaType=topic`, reverses `EdgeMatches` for
  publisher-to-subscriber traversal, and excludes HTTP contracts. Topic matching ignores API method names, supports
  normalized transport aliases and simple broker wildcards, and restricts unknown transports to the same non-empty
  project. Parser and resolver analysis revisions were incremented, so existing indexes require rebuild.
- 2026-09-01: Added query-only `RelationLayer` and `AllowedLayers` to separate fact edges from contract-binding edges
  while retaining `RelationFamily` for domain grouping. Relation contexts now expose both `Family` and `Layer`;
  persisted edge kinds and existing family selectors remain compatible.
- 2026-08-31: Removed unused churn, coverage, release, and blame enrichment sidecars and their public storage contracts.
  Database schema version 2 no longer creates or requires these tables; existing databases must be rebuilt to apply the
  removal.
- 2026-08-31: SQLite shadow metadata now derives repository node/edge counts from the active replacement transaction
  after staged writes, preventing in-memory counts from exceeding persisted counts when edge identities are
  deduplicated. Existing FTS projections are checked on open and rebuilt when rows are missing, orphaned, or duplicated
  by `node_id`; no legacy database migration is introduced.

- 2026-08-27: Unified Resolver runtime contracts and state transitions. `resolution.Request` now uses a
  graph-store-independent `ImportConstraint`; call-target candidates are callable-only, stable, monotonic,
  conflict-aware, and explicitly marked active, truncated, conflict, or unresolved. Exact decisions clear stale
  candidate metadata and return structured apply results.
- 2026-08-27: Resolver executions now return `RunResult` with per-run `ResolutionMetrics`. Shared last-run metrics were
  removed, same-instance execution is serialized, and resolver time is reported separately from total pipeline time.
  Index results expose both measurements.
- 2026-08-27: The public `resolver` package is now a one-file facade. Stateful coordination lives in
  `resolver/calltarget`, quality reports live in `resolver/quality`, and concurrency classification lives in
  `resolver/concurrency`. Resolver packages now stay within 15 production files and 400 lines per production file.

- 2026-08-26: Receiver evidence now uses one canonical `receiver_evidence` metadata key with `explicit`, `typed`, and
  `none` values. Parser call producers stamp the canonical value, non-concrete and known interface receivers are demoted
  to `none`, and resolver matching accepts only explicit/typed evidence for concrete receivers. Interface calls may
  resolve to the interface declaration only; they never constrain implementation dispatch. Missing evidence remains
  `none`. The former `receiver_type_source` key and detailed values are no longer read or written.

- 2026-08-24: Large-scale real-project labelling, real index batch evaluation, CI gates, and long-term monitoring are
  explicitly deferred. This round freezes the label schema and local evaluation APIs only; those follow-up tasks must
  not block the current Origin contract and receiver regression acceptance.

- 2026-08-24: The deferred long-term monitoring design uses versioned per-index JSON/JSONL quality snapshots first, then
  an external Prometheus/OpenTelemetry collector. Monitoring must remain read-only, avoid graph-database schema changes
  and high-cardinality labels, and must not block indexing.

- 2026-08-24: Added `EvaluateObservedChainCalibration` to evaluate real `graphquery.CallPath` results by reviewed chain
  ID. The adapter is report-only and does not introduce CI gates.

- 2026-07-18: codeindex/indexer/phase2_resolve.go now skips semantic enrichment entirely when both EnableLSP and
  EnableSCIP are false. This preserves the enabled semantic path while preventing EnrichAll calls and the semantic
  enrichment completed log on the fully disabled path.
- 2026-08-25: Implemented parser `ExtractionResult` lazy node and edge indexes. `AddNode` and `AddEdge` now use stable
  in-memory keys, while duplicate edge provenance, confidence, metadata, and Via merging remain unchanged. Production
  slice-replacement paths now use existing normalization or private index rebuilding; no public compatibility rebuild
  API is retained.

- 2026-08-25: Converged parser structural, syntax, and flow indexing into `FileFactIndex`. Structural lookup methods and
  the former `SyntaxNodeIndex` now live under the unified file index; the syntax-node table remains only as an internal
  sub-index, while mutable `FlowFactBuilder` data is frozen into `FileFactIndex.Flow` after stages complete and
  normalized import bindings are frozen into the syntax view. Added lightweight declarations, scopes,
  identifiers/literals, annotations, comments, and import-alias facts without retaining source or AST copies. Removed
  `FileAnalysisIndex`, `FlowFactCache`, and all compatibility access paths. Parser full tests pass (2373 tests across 61
  packages). The current FileFactIndex build benchmark is 4.31 ms/op, 1.04 MB/op, 15,000 allocs/op on the development
  machine; remaining work is to migrate duplicate language-specific walks and compare against pre-migration baselines.

- 2026-08-25: Removed the remaining C#/PHP syntax-index fallback walks. Language helpers now consume
  `FileFactIndex.Syntax.Nodes`; focused helper tests explicitly construct the file index. Parser full tests remain
  green (2373 tests across 61 packages).

- 2026-07-18: IndexConfig adds explicit EnableSemanticEnrichment with default true. phase2 now uses this field as the
  only total switch for semantic enrichment, so EnableLSP=false and EnableSCIP=false no longer imply enrichment is
  disabled. testdata-indexer helper explicitly sets the new field to false.

## 2026-08-26 Dynamic dispatch candidate evidence

- Added the `DynamicDispatchResolver` interface and wired `resolve_dynamic_dispatch` after cross-repository resolution.
  The compatibility entry point `ResolveSpeculativeDispatch` remains, while its implementation annotates the original
  unresolved call edge only.
- Dynamic candidates are bounded, de-duplicated, and filtered by callable kind, language, package, scope, receiver
  evidence, and arity. Candidate IDs/evidence are persisted as metadata; no speculative `EdgeMethodDispatchTo` or
  retargeted `EdgeCalls` is written.
- Query contracts expose mechanism, expression, key, receiver, candidate count, and candidate evidence.
  `include_dynamic_candidates` is independent from the internal interface/implementation method dispatch projection and
  creates only transient potential branches.

## 2026-08-25 Node canonicalization and unresolved-target boundary

- 2026-08-26: Module dependency linking now indexes all scoped, resolved module candidates without collapsing ambiguity.
  A unique candidate creates a resolved `depends_on_module` edge; missing or ambiguous targets preserve one canonical
  unresolved edge, with real candidate IDs and manifest provenance where available. Unresolved module targets may omit
  `ScopeID`, but are never persisted as nodes or treated as resolved module endpoints. Query resolution state
  distinguishes candidate-backed potential edges from candidate-free unresolved edges.

- 2026-08-26: Query projections now expose `resolution_state`, explicit `candidate_node_ids`, and structured
  `candidate_evidence` on `EdgeInfo` and `RelationContext`. Candidate IDs are merged from evidence and the persisted ID
  projection with stable de-duplication; unresolved endpoints are never used as audit candidates.

- 2026-08-26: The persistence contract now keeps one unresolved call edge per call site when candidates do not converge.
  Potential candidate branches are query-only projections, bounded and available in both outgoing and incoming queries;
  they never materialize nodes or write back to SQLite. `Node.ID` and `Edge.From` remain canonical, while `Edge.To` may
  be canonical or structured `UNRS`.

- Parser normalization now preserves the complete extraction result. `AddEdge` and `NormalizeEdges` no longer detach
  dataflow or materialize generic resolved targets. The indexer crosses the persistence boundary after scope and
  synthesis by calling `ExtractionResult.MaterializePersistedEndpoints`, then detaching only pending dataflow facts
  before `AddBatch`. The materializer is an explicit whitelist for imports, emits, and approved builtin/external-call
  endpoints; ordinary resolved targets remain resolver facts and do not create parser pseudo-nodes.
- Pending dataflow facts now use a bounded memory-first store. Resolver retries read fixed-size batches; facts beyond
  the memory budget are framed into an operating-system temporary file and streamed during the pending-dataflow pass,
  then the spill is removed. Failed processing restores the source queue, so the bounded path changes memory behavior
  without changing resolver semantics.
- The pending store now has a bounded spill-file budget, cancellation/corruption regression coverage, and a shared
  multi-repository lifetime. Local repository indexing no longer resets or closes the shared queue; the global resolver
  drains it once after all repositories are loaded.
- Facts whose source remains unresolved after the final resolver pass are consumed without writing `UNRS::From`;
  `IndexResult` and `MultiIndexResult` expose a count plus a bounded evidence sample. This preserves diagnostics without
  retaining the full fact set in memory.
- SQLite restores `Node.Version` from canonical identity (with metadata fallback), keeping module nodes self-consistent
  when reading databases whose schema has no dedicated version column.

- Node identity generation now shares one parser-side canonicalization path. Scoped graph writes require canonical edge
  endpoints; unresolved identities may remain as internal parser dataflow facts until indexer persistence preparation,
  but are never accepted as persisted `Edge.From`. Resolver builtin and external materialization share
  `graph_store.MaterializeResolvedNode`, which regenerates the persisted `NODE` ID after dropping `ToNode`-only identity
  extensions.
- Added `EnsureResolvedTargetAndRetargetEdge`, with a SQLite transaction covering target-node insertion, edge-key
  replacement, and rollback. Builtin, builtin-method, external receiver, and factory receiver materialization paths now
  use the common operation. Parser finalization validates every output Node ID as resolved and reproducible from Node
  fields; unresolved identities remain edge-only.
- Indexer fixture regression root cause was direct parser-result preloading into a later scoped graph, plus contract
  synthesis writing `QualName` directly as `Edge.From`. The indexer now converts legacy pre-existing dataflow sources
  into resolver facts before enrichment, and contract symbols are mapped to unique local canonical Node IDs.

## 2026-08-21 P0 validation and atomic retargeting

## 2026-08-22 Incremental consistency and standard-library exactness hardening

- Memory `CloneContext` now publishes a deep-cloned snapshot under the graph write boundary; scope registration
  participates in the same boundary. Repository eviction is also one atomic write operation.
- Incremental dependent closure includes exact same-package files. Sidecar merging distinguishes directly changed files
  from reparsed dependents, removes resolved reference facts whose targets disappeared, and preserves valid unchanged
  evidence.
- SQLite incremental staging reads nodes and edges through one projection transaction, while shadow sidecars use bounded
  multi-row batch inserts.
- Resolver standard-library callable checks require an exact catalog entry and compatible argument count. Canonical
  catalog arity is retained on materialized target-node IDs, while edge arity remains the callsite arity. Cross-language
  process APIs were added to the shared parser catalog.

- 2026-08-22: Incremental staging now keeps the live resolver unchanged until publication succeeds; reference-fact and
  file-stat errors propagate instead of being treated as empty/deleted data. Memory snapshot publication uses one
  non-recursive graph gate, and sidecar snapshots/writes respect that gate. SQLite sidecar reads use one read
  transaction. Shared node/edge/meta cloning now lives in `graph/graph_store`.

- 2026-08-22: Completed atomic incremental publication. Phase2 enrichment now returns errors to the full,
  multi-repository, and incremental pipelines; staging failures cannot publish a partial graph. SQLite shadow
  replacement now snapshots and writes constants, reference facts, churn, coverage, release, and blame sidecars inside
  the same repository transaction, preserving unaffected files and removing changed-file rows through staged node
  invalidation. Repository projections filter both WorkspaceID and RepoPrefix, and the Rust import-binding expectation
  now uses the module path (`serde`) with `Deserialize` as the imported symbol.

- SQLite batch edge reindexing now deletes all old identities and inserts all new identities in one transaction,
  allowing target swaps and restoring in-memory edge identity on failure.
- Resolver retarget entry points use `RetargetEdge`; speculative unresolved relations remain canonical `UNRS` targets
  and are not materialized as global graph nodes.
- Added regression coverage for repository-prefixed unresolved IDs, bare-ID rejection, atomic target swaps, failed
  retarget rollback, and synthetic unresolved boundaries.
- Core graph, resolver, query, and targeted indexer tests pass. The complete indexer suite still needs an isolated
  long-running test/build investigation.

## 2026-08-22 P1 unresolved call-chain propagation

- `graphquery.CallPath` and query `GraphPath` now expose effective path confidence as the minimum confidence of all
  traversed edges.
- Unresolved targets remain boundary gaps; they are never expanded as real nodes. Boundary confidence is capped by the
  existing neutral call-edge score only in query results, without mutating persisted edges.
- Potential sink findings retain the `Source -> Caller -> unresolved target` edge sequence, expose boundary confidence,
  and keep the unresolved target out of `NodeIDs`.
- Added regression checks for boundary confidence degradation and preservation of the unresolved edge in audit paths.
- P1-1 now materializes structured candidate IDs only in audit mode, follows confirmed edges from each existing
  candidate node for multiple hops, and marks the resulting path `potential` with the weakest `OriginScore`.
- `CallPathPolicy` and the generic graph `Policy` expose `MaxCandidateBranches` and `MaxStates`; candidate work is
  bounded by these values plus `ScanBudget`. Candidate node lookup errors are returned instead of silently dropping
  evidence.
- The public `tools/contract.CallPathRequest` exposes the same candidate-branch bound. Persisted unresolved `Edge.To`
  and backend indexes remain unchanged; precise mode does not expand candidate branches.

## 2026-08-22 P2 standard-library catalog completion

- Extended the shared `parser/langmeta/stdlib` Go catalog for SQL factories and common `database/sql`, `os/exec`, and
  `net/http` functions/methods used by source-to-system-call auditing.
- Added exact or lower-bounded `ArityRange` entries for every new callable; resolver materialization continues to
  require exact package, receiver, symbol, and compatible argument count.
- Kept the resolver generic: no package/method-specific dispatch was added to resolver code. The catalog remains the
  only authority for these standard-library API identities.
- Parser stdlib tests and all resolver package tests pass.

## 2026-08-22 P2 cross-language import semantics, phase 1

- JavaScript and TypeScript imported calls now carry exact `ImportPath`, local binding, imported symbol, source, and
  binding-confidence metadata on call edges.
- Named imports, default imports, namespace/member calls, `require` bindings, and imported constructors are represented
  through unresolved `ToNode` targets; ambiguous or missing bindings remain unresolved without guessed package paths.
- Existing Go and Python import-call evidence was retained. Phase-1 parser tests for Go, Python, JavaScript, and
  TypeScript pass, as do graph-query and audit-query regressions.

## 2026-08-22 P1 file-level incremental invalidation

- Added `Indexer.InvalidateFilesContext`, which canonicalizes relative and absolute paths, removes file-owned nodes and
  touching edges, and deletes parser import bindings.
- Memory and SQLite file eviction now also removes node-keyed enrichment sidecars and reference facts; SQLite exposes
  file-mtime and repository-freshness invalidation capabilities.
- Projection revisions continue to advance through graph mutation, so revision-keyed query caches cannot reuse results
  from the invalidated graph.
- This phase provides the invalidation boundary. Automatic changed-file discovery, dependent-file closure, and reparse
  publication remain separate from this API.

## 2026-08-22 P0 batch invalidation and exact dependent closure

- Added `FileInvalidationWriter`; Memory and SQLite now remove a set of files in one backend operation, including graph
  rows, node sidecars, reference facts, parser-generated import bindings, file mtimes, and repository freshness.
- User-configured import bindings are retained during generated-binding invalidation. Projection revision advances once
  per backend batch, including binding-only invalidations.
- Added a scope-wide import-binding snapshot reader and `Indexer.ExpandIncrementalDependentsContext`. Relative module
  paths and project module paths are matched exactly; basename, package-name similarity, and fuzzy path matching are not
  used.
- The dependency closure is now available for an incremental workflow. Atomic parse-result publication is intentionally
  not claimed until parsing can be staged without mutating the live graph.

## 2026-08-21 Canonical unresolved targets and resolver precision

- Unresolved target readers now accept only canonical `ToNode` IDs, including repository-prefixed canonical suffixes.
  Bare `UNRS::<name>` parsing was removed without migration support.
- PHP receiver type inference is scope-aware and source-ordered. Factory receiver inference can use same-scope
  `returns_to` evidence without a local node, and resolver ImportPath metadata is written only after unique
  factory/method and arity validation.
- Standard-library callable metadata now includes `ArityRange`; resolver external materialization validates catalogued
  functions and methods instead of trusting package membership alone.

## 2026-08-21 Standard-library factory receiver resolution

- Receiver-variable inference now falls through from explicit receiver names
  to factory-return evidence. Unresolved callsite targets are read as
  structured `ToNode` evidence only for exact entries in
  `parser/langmeta/stdlib`; no external node is created during this lookup.
- This enables `database/sql.Open` followed by `db.QueryContext` to materialize
  the exact `database/sql.DB.QueryContext` node, while `os/exec.Command` remains
  an unresolved boundary when no receiver method can be confirmed.

## 2026-08-21 EdgeComposes method-set resolution

- The strict composition metadata schema now requires concrete type-node targets.
  Parser and resolver no longer retain field-target or missing-metadata
  compatibility paths.
- Composition targets share one resolver entry point. Unresolved targets remain
  as facts with resolver diagnostics instead of being silently converted into
  synthetic same-package parents.
- Cross-package method-set binding accepts only exact import-file or import-directory
  matches; basename and package-name fallbacks are intentionally rejected.

## 2026-08-21 Builtin node-kind cleanup

- Removed the broad `KindBuiltin` node kind and resolver-scope metadata.
  Materialized builtin nodes now use concrete `Function`, `Method`, `Type`, or
  `Constant` kinds and carry `MetaBuiltin` when applicable.
- The parser builtin registry uses `basetypes.NodeKind` directly. Lookup first
  checks an exact symbol and then a `*.Method` entry, preserving receiver-aware
  method classification without a duplicate `BuiltinKind` enum.
- Existing databases require a full reindex because changing node kinds changes
  canonical node IDs; this is not handled as an in-place migration.

## 2026-08-21 Edge Vias migration

- Replaced the single `Edge.Via` and SQLite `edges.via` value with normalized,
  sorted, deduplicated `Edge.Vias` and `edges.vias` JSON arrays. Existing
  development databases require rebuild; no legacy-column migration or
  compatibility read path is provided.
- Centralized Vias normalization and union in `parser/graphrelations`, and
  applied the same union rule to Memory, SQLite, reindex, shadow-load, and
  attribute-persistence paths. Vias remain evidence only and do not affect
  edge identity, projection classification, or path identity.
- Updated graphquery, resolver, dataflow, CLI/DTO, and mgsast adapters to copy
  the slice across boundaries. Query-time derived edges do not invent Vias.

## 2026-08-18 Store and tool boundary cleanup

- Removed `Store.ResolveMutex`; resolver and indexer phases now acquire the
  backend-owned resolution gate with the caller context.
- Converted repository metadata, import-binding, and reference-fact contracts
  to Context-aware methods. SQLite uses context-capable SQL operations on the
  new repository metadata and import-binding paths.
- `QueryService.Environment` and MCP registry construction now receive a
  context and return capability-discovery errors instead of hiding them behind
  `context.Background()`.
- Backend identity and query capability names are explicit contracts rather
  than concrete package reflection or repeated string maps.
- Contract errors expose stable codes; HTTP and MCP adapters preserve those
  codes while direct callers continue to receive the original errors.

## 2026-08-17 Graph read interface cleanup

- Removed the unused `ContextNodeQueryReader` composition interface. Consumers
  retain the narrower node/edge/snapshot ports where appropriate and use
  `ContextQueryReader` only at the complete GraphQuery boundary.
- The codeindex package does not define backend session orchestration; callers
  that switch storage backends must bind the graph read port and context reader
  within one provider lease.
- Removed the remaining context-reader alias constructors from `graphquery`:
  callers now use the explicit `NewContext*` or primary query constructors.

## 2026-08-17 Graph query constructor cleanup

- Removed background-context and no-error GraphQuery constructors. Chain,
  dispatch, and default query construction now require an explicit context and
  propagate construction failures.
- Removed the package-level relation-query wrapper and the `RawWithReader`
  compatibility surface. `QueryEngine.QueryRelations` and `RawContext` are the
  explicit replacements.
- Removed the dead legacy seed-resolver hook and updated graphquery examples
  and rendering documentation to describe the context-aware APIs.
- Added a SQLite concurrent batch-write regression test proving that one
  `ProjectionInputsContext` result cannot contain an edge whose endpoint is
  absent from the same read snapshot.
- Removed the duplicate `NewQueryEngine` entry point and the non-context
  projector/filter wrappers that discarded backend errors. `ContextProjector`
  and the `*Context` query APIs are now the only graphquery composition path;
  the result-only `Query*` helpers remain explicitly deprecated until the next
  public API break.
- Chain hydration now calls `QueryContext`, so backend query failures cannot be
  converted into an empty successful chain result.

## Semantic provider switch consolidation

- `SemanticEnrichmentEnabled` controls semantic manager creation, provider registration, and `EnrichAll`.
- `EnableLSP` and `EnableSCIP` are mapped before manager creation by removing their provider configurations. This avoids
  health checks and external tool probes for disabled capabilities.
- The former negative compatibility switch is not retained.

## Identity scope injection

- Parser may emit scope-less canonical IDs. `indexer.applyIdentityScope` is the only parser-to-graph boundary that
  injects `WorkspaceID`, `RepoPrefix`, and file-derived `ProjectID`.
- Node IDs, local Edge.From/Edge.To values, canonical unresolved Edge.To values, and ConstValue Node IDs are rewritten
  atomically before AddBatch.
- External edge targets are deliberately left unchanged until their legacy protocol is migrated to canonical ToNode IDs.

## External call synthetic IDs

- 2026-07-18: `codeindex/resolver/passes/external_calls.go` no longer writes legacy `external-call::...` IDs. Synthetic
  external call targets are now emitted as canonical resolved `ToNode` IDs.
- Kind selection stays within existing `KindModule`, `KindFunction`, and `KindMethod`. Function/method targets preserve
  their original symbol name; module fallbacks use the import path as `Name`.
- Scope-aware fields already present on the incoming `ToNode` (`RepoPrefix`, `WorkspaceID`, `ProjectID`) are copied
  through unchanged so resolver/indexer scope boundaries are not lost during synthesis.
- `Ecosys` stores the external bucket (`stdlib`, `dep`, `ext`), `PkgName` stores the import path, `Language`/`Version`/
  `ImportType` are reused from the original target when present, and `ImportType` defaults to `package` for legacy
  `dep::` / `ext::` fallback targets.
- Re-running the pass on an already canonical synthetic target is treated as a no-op by recognizing resolved canonical
  IDs with non-empty `PkgName` plus `Ecosys` and one of `KindModule`/`KindFunction`/`KindMethod`.

- 2026-07-18: codeindex/resolver/passes/builtins.go no longer parses legacy func::/meth:: or module:: string layouts.
  Builtin and import attribution now read canonical ToNode fields via ParseToNode, so pass behavior follows the same ID
  contract as the rest of resolver.

- 2026-07-18: codeindex/resolver/passes/speculative.go and codeindex/resolver/passes/resolve_guard.go now detect
  unresolved/external targets from canonical ToNode fields instead of UNRS:: / ext:: / dep:: prefix matching. This keeps
  speculative dispatch and import-closure guards aligned with the migrated ID contract.

- 2026-07-18: codeindex/resolver non-pass resolver code now treats unresolved imports/calls and external targets as
  canonical ToNode values. resolve.go, lookup_indexes.go, crossrepo/*, and imports/* no longer depend on UNRS::,
  import::, ext::, dep::, or module:: string slicing in the hot path; they read NodeKind, IsResolved, PkgName, Name, and
  Ecosys instead.

- 2026-07-18: resolver main strategy is rebuilt from the archived reference under references/mgcodesec, then layered
  with canonical-ID compatibility only at parse boundaries. Legacy UNRS:: / import:: / module:: behavior remains intact
  so resolver ranking and workspace gating do not drift during ID migration.

## Canonical ToNode resolver compatibility fixes

- 2026-07-18: resolver import target extraction now accepts canonical `KindImport` ToNodes even when `IsResolved=true`.
  Parser-side Go import edges use resolved import ToNodes to represent structured import paths, so resolver must treat
  `KindImport` as an import descriptor rather than a final graph node.
- 2026-07-18: unresolved call name extraction now falls back from `Name` to `Method`. This covers method-only ToNodes
  such as TypeScript member calls and repo-prefixed canonical unresolved IDs.
- 2026-07-18: imported-call rematching now includes transient sources (`SourceImport`, `SourceUnknown`) and is
  restricted to `EdgeCalls`, preventing import edges from entering call-specific rewrite logic.
- 2026-07-18: builtin and bare-name passes now accept typed unresolved ToNodes. `KindFunction` can resolve to builtins,
  while `KindLocal` and `KindParam` can bind to in-scope local or parameter nodes. The previous typed-unresolved skip
  test was rewritten to assert the new behavior.

## 2026-07-19 edge Via persistence

- Added a first-class `via` column to SQLite edges and wired insert, scan, attribute update, lookup, and conditional
  edge queries to `basetypes.Edge.Via`.
- Completed the source migration from legacy `MetaVia` to the typed `Edge.Via` column; runtime code no longer reads or
  translates the legacy Meta representation.
- Added a round-trip assertion covering `Edge.Via` storage and confirming the legacy meta key is not emitted.

## 2026-07-19 contracts rewrite

- Split the contract main path into file-local `separser/synthesis` and graph-wide `resolver/contracts`.
- `separser/synthesis` works from the current file `ExtractionResult` and source bytes instead of reading the global
  graph.
- `separser/synthesis.Append` writes `KindContract` nodes plus local `provides/consumes` edges and stores the canonical
  contract ID in `MetaContractID`.
- `resolver/contracts` rebuilds a temporary registry from graph contract nodes, using incoming contract edges to recover
  scoped `SymbolID` values after identity rewriting.
- Moved Contract/Role/Registry/ID helpers into `pkg/contractmodel`; graph conversion helpers live in
  `pkg/contractgraph`.
- Source/config scanners live in `separser/codescan` and `separser/cfgscan`; matching implementations live under
  `resolver/contracts/matching`.
- `separser/synthesis` uses explicit extractor composition through `BuiltinExtractors()` and does not use the old global
  extractor registry.
- `separser/synthesis.Input` now carries `*basetypes.ParserContext`. `Result.AddContract` applies context centrally,
  mirroring parser `ExtractionResult.AddNode/AddEdge`, so contracts inherit workspace/project/module fields without
  changing every scanner.
- `separser/synthesis.Append` persists contract scope fields onto `KindContract` nodes, allowing resolver-side registry
  rebuilds to retain module/project boundaries.
- Added contracts regression coverage for cfgscan extractors, commit boundary behavior, resolver scope/context rebuilds,
  and representative Contracts3/contracts equivalence checks.
- indexer production contract extraction now uses `separser/synthesis`; phase3 contract matching uses
  `resolver/contracts`.
- Removed `indexer.contractRegistry` as long-lived state. Phase3 now treats graph `KindContract` nodes and contract
  edges as the source of truth.

## 2026-07-19 ParserContext module hints

- Phase0 now caches parsed module specs on indexer and normalizes rootPath when Phase0PreScan is called directly.
- buildParserContext now fills ModuleContext.Dependencies, WorkspacePkgs, PathAliases, and a module import-path-oriented
  ModuleName.
- Dependency hints are sourced from existing manifest parsers; npm alias dependencies also add the real package name as
  a dep hint.
- Workspace package hints are sourced from PackageIndex packages/directories and Go module import paths; no cross-file
  binding is performed.
- TypeScript path aliases are converted from the existing tsalias collection into ParserContext PathAliases for parser
  import normalization.

## 2026-07-20 language metadata and resolver split

- Removed the unused `codeindex/pkg/lang` package after splitting its useful data by responsibility.
- File-extension knowledge moved into `parser/langmeta/detect`; this remains non-semantic parser metadata.
- JS/Python builtin instance-method knowledge moved into `parser/langmeta/builtin`; resolver can reuse the existing
  builtin registry instead of a second table.
- Resolver-only call arity matching now lives inside `codeindex/resolver` and filters same-name callable candidates
  using `Edge.ArgCount`, `ToNode.ArgCount`, `Node.ArgCount`, and `EdgeParamOf` counts.
- 2026-07-20: Converged resolver synthetic target metadata. Resolver-generated placeholder nodes no longer write
  Ecosys=external or new MetaExternal=true; external/import source is represented by Edge.Source and synthetic node
  shape is represented by Node.Meta[MetaSynthetic] plus Node.Meta[MetaSource]. Synthetic fallback origins were
  downgraded from st_resolved to st_inferred where targets are resolver placeholders.
- Updated the Go relationship analysis report to classify external relationships from Edge.Source instead of
  ToNode.Ecosys. The refreshed Go report now shows stdlib imports as source=std, empty ecosystem, and
  origin=ast_inferred.

## 2026-07-20 entry point audit edges

- Code entry points are derived at query time from persisted parser facts: `Provides` relations, `Annotated` relations,
  language entry functions, and framework path conventions. Indexing does not write entry-point metadata or synthetic
  runtime edges.
- Each file gets a synthetic `KindEvent` runtime node per entry identity. The edge direction is runtime node -> entry
  node, so audit queries can find entry points from incoming edges.

## 2026-07-20 context and resolver split

- TypeScript alias context construction now lives in `precontext/tsalias`; `enrich/tsaliaslink` consumes prepared alias
  maps during Phase2.
- `modules.PackageIndex` is now a compatibility alias over `precontext/packageindex.PackageIndex`, so project
  package-name context is created outside resolver packages.
- `enrich/importlink.ResolveProjectInternalImports` now receives `*packageindex.PackageIndex` explicitly. Phase0 builds
  the context on `indexer`, and Phase2 passes it into the import linker without package-global resolver state.
- Parser context construction moved into `precontext/parserctx`. `indexer` now only ensures cached context inputs exist
  and delegates `basetypes.ParserContext` assembly to the precontext package.
- Project boundary detection now runs in Phase0 through `precontext/projectindex`. Later parser-context assembly and
  identity scoping query the cached project index by repository-relative path, avoiding repeated marker-directory walks
  during parsing.
- Project marker definitions now live in `precontext/projectindex`; the old `pkg/projectdetect` package and per-file
  `DetectProjectID` helper were removed so later phases cannot silently reintroduce parent-directory probing.
- Added root-level `precontext.Context` as the Phase0 aggregate. It carries
  `RepoContext{RootPath, RepoPrefix, WorkspaceID}` plus manifest, workspace, package, project, and TypeScript alias
  contexts; `indexer` now stores this as `prectx` instead of separate Phase0 fields. Tests may inject a minimal
  `prectx.Repo` when they do not exercise full Phase0 scanning.
- Contract registry reconstruction moved into `resolver/contracts`. Contract matching consumes the rebuilt registry for
  resolver graph passes.

## 2026-07-20 Phase0 precontext boundary

- `Phase0PreScan` now only prepares parser precontext: manifest specs, TypeScript aliases, and package index. It no
  longer adds graph nodes or edges.
- Dependency module and workspace graph artifacts moved to `enrich/module` and are materialized during Phase2 from the
  cached precontext.
- Import-to-module dependency linking moved out of precontext parsing packages into `enrich/importlink` as
  `LinkModuleImports` / `LinkModuleImportsIn`.
- `precontext/manifest` now owns dependency manifest parsing and module ID helpers; `precontext/workspace` owns
  package-manager workspace parsing. Graph-writing APIs remain in enrich packages.

## 2026-07-20 enrich phase split

- Added `codeindex/enrich` as Phase2 package root for deterministic graph enhancement before resolver semantic passes.
- Moved module/workspace graph materialization from `indexer/internal/modulegraph` to `enrich/module`.
- Moved deterministic import path linking from `resolver/imports` to `enrich/importlink`, keeping resolver focused on
  UNRS and cross-file semantic resolution.
- Moved TypeScript alias consumption from resolver into `enrich/tsaliaslink`; `precontext/tsalias` remains the
  alias-context producer.
- Split indexer scheduling into `Phase2EnrichGraph` followed by `Phase3ResolveGraph`; the old `Phase2ResolveEdges` and
  `Phase3GraphPasses` entry points were removed.
- Removed ordinary import-edge rewriting from `resolver.ResolveAll`; file/module/external import materialization now
  runs in `enrich/importlink` before resolver builds reachability indexes.

## 2026-07-20 contracts package removal

- Removed the old `codeindex/contracts` package root instead of keeping compatibility aliases.
- File-level contract extraction and graph append now live in `separser/synthesis`, keeping this work in Phase1.5.
- Graph-level contract matching, registry rebuild, wrapper inlining, prefix joining, and dataflow-to-contract enrichment
  now live in `resolver/contracts`, keeping them in Phase3.
- Shared contract model and graph conversion helpers moved to neutral `pkg/contractmodel` and `pkg/contractgraph` so
  `separser` and `resolver` do not depend on each other.

## 2026-07-20 indexer orchestration cleanup

- Moved TypeScript alias import-edge rewriting from `indexer` to `enrich/tsaliaslink`. `precontext/tsalias` remains
  context creation; alias target resolution was folded into `enrich/tsaliaslink` because it only serves graph
  import-edge linking.
- Moved module/workspace graph materialization behind `enrich/module.Materialize`; `indexer` now passes Phase0 contexts
  and no longer loops over module nodes/edges directly.
- Phase0 now captures package-manager workspace context once and Phase2 consumes that cached context, avoiding workspace
  filesystem scanning during enrich.
- Moved dataflow parameter materialization from `indexer` to `resolver/dataflow`, because it depends on already-resolved
  `EdgeCalls` after `Resolver.ResolveAll`.
- Split `precontext/modules` into `precontext/manifest` for dependency manifest parsing and `precontext/workspace` for
  package-manager workspace parsing. The old `modules.PackageIndex` compatibility alias was removed; callers use
  `precontext/packageindex` directly.
- Added `precontext/manifest.ScanRoot` and removed duplicate manifest scanning from `indexer` and `parserctx`.
- Moved pre-graph coverage/result filtering from `indexer` to `separser/coverage`; this remains a single-file
  `ExtractionResult` filter, not an enrich graph pass.
- Added `enrich.Run` / `enrich.ResolveImports` and `resolver/pipeline.Run` so single-repo and multi-repo indexing share
  the same Phase2/Phase3 orchestration instead of maintaining duplicate pass lists.
- Moved resolver-stage contract source reading and contract matching invocation to `resolver/pipeline.ResolveContracts`;
  `indexer` only passes graph/root/repo context.
- Moved file-level contract extraction invocation to `separser/synthesis.AppendFile`, removing the `indexer` contract
  extraction helper.
- Removed `buildParserContext` package-index fallback. Phase0 is now the only production path that builds
  `PackageIndex`; focused tests may construct minimal `precontext.Context` values directly.

## 2026-07-20 separser endpoint guard hookup

- Restored endpoint path expression handling under `separser/synthesis/endpointresolve`; it now resolves constants from
  the current file `ExtractionResult` before contract nodes are appended.
- Restored HTTP route filtering under `separser/synthesis/routeguard`; filtering is limited to HTTP provider contracts
  so external HTTP consumer URLs are not dropped.
- `separser/synthesis.ExtractFile` now finalizes contracts by resolving provider paths, regenerating canonical HTTP
  contract IDs, and filtering definite filesystem/static-resource false positives before returning contracts to
  `Append`.

## 2026-07-20 local Go replace scope

- Local Go `replace` directives such as `replace example.com/lib => ./third_party/lib` do not create a separate
  `RepoPrefix` by themselves.
- A local replace target with its own manifest is treated as a project boundary inside the parent repo context unless it
  is also an explicit workspace member or has its own nested `.git` boundary.
- Added regression coverage in `precontext` and `indexer` to ensure local replace targets are indexed under the parent
  `RepoPrefix` while retaining their own `ProjectID`.

## 2026-07-20 Phase0 entry convergence

- Production indexing now enters Phase0 through `precontext.ScanLayout`; `MultiIndexer` no longer falls back to
  `precontext.Scan` when a `RepoConfig` lacks `Precontext`.
- `Phase0PreScan` is kept as a focused compatibility/test helper, but it now derives its context through `ScanLayout`
  instead of directly scanning a single repo.
- Tests may still call `precontext.Scan` or construct minimal `precontext.Context` values directly when they do not
  exercise layout discovery.
- `RepoConfig` no longer duplicates `RootPath`, `RepoPrefix`, or `WorkspaceID`; multi-repo indexing reads repo identity
  only from `RepoConfig.Precontext.Repo`.

## 2026-07-20 contract graph boundary split

- Removed `pkg/contractgraph`; graph conversion is no longer a shared package.
- `separser/synthesis` now owns file-local `Contract` to `KindContract` node and symbol edge conversion.
- `resolver/contracts` now owns resolver-stage `EdgeMatches` construction.
- `pkg/contractmodel` keeps the shared `ContractNodeID` helper because both stages need the same contract node identity
  rule.

## 2026-07-20 contract model cleanup

- Minimized `pkg/contractmodel` to shared contract facts, identity helpers, parser-context helpers, and the registry
  methods used by production resolver code.
- Removed `contractmodel.Extractor`; extractor contracts now stay local to `separser`, so the shared model package does
  not carry Phase1.5 interfaces.
- Removed the unused `resolver/contracts/matching/bind` package. Contract resolution now runs dataflow enrichment,
  registry rebuild, wrapper inlining, and route-prefix joining before matching and committing `EdgeMatches`.

## 2026-07-20 contract codescan consumption

- GraphQL fallback extraction now emits consumer facts by selected top-level field with operation type metadata, and
  resolver matching has a GraphQL-specific `type + field` comparator.
- Thrift fallback extraction now records method-level consumer calls by mapping client variables to service names before
  scanning `client.Method(...)`.
- gRPC fallback extraction now maps generated client constructors and typed client variables back to real service names,
  avoiding receiver-variable names as service identifiers.
- Rails handler binding now sets `SymbolID` when controller action nodes are visible during extraction; resolver
  contracts also adds a graph-level binding pass for routes and controller methods parsed from different files.

## 2026-07-20 receiver fallback and generated output filtering

- Receiver-aware call resolution now fails closed. If a call has `receiver_type` but no matching local owner method or
  builtin method, resolver emits a weak synthetic method target for that receiver instead of falling back to same-name
  text matching.
- `arg_of` resolution now aligns to the resolved `calls` edge on the same source file and line before considering
  name-based fallback. This keeps parameter ownership consistent for external/static calls such as
  `SpringApplication.run(...)`.
- Added `bin/` and `obj/` to built-in excludes so C# and other compiled projects do not index generated build output by
  default.

## 2026-07-20 dataflow from-side resolution

- Added a resolver pass for dataflow edges whose `From` endpoint is still unresolved after normal target resolution.
- `arg_of`, `returns_to`, and `value_flow` now follow a resolved `calls` edge at the same normalized source file and
  line when the unresolved source symbol matches that call target.
- Constructor-like `value_flow` / `returns_to` sources fall back to a conservative type-node match: same file first,
  reachable directory second, same repo third, otherwise only a single unique type candidate.
- Member-expression `arg_of` sources such as C++ `cmd.c_str()` resolve to the same-file base value node (`cmd`) instead
  of leaving a method-expression placeholder.
- From-side rewrites use `RemoveEdge` plus `AddEdge` because the graph store only supports target-side reindexing.

## 2026-07-20 bug report triage pass

- Removed the production stderr debug print from `repoutils.UnresolvedName`.
- `callerWorkspace` no longer falls back to `PkgName`; missing workspace identity now returns an empty workspace and
  lets the caller use its existing degraded behavior.
- Removed the unused `root` parameter from parser context dependency collection.
- `endpointresolve.NodeResolver` now indexes by `WorkspaceID` when present and falls back to `RepoPrefix` only for
  legacy nodes without workspace metadata.
- Simplified Python package index scanning to one directory-derived rule. Python has no standard `package` declaration,
  so the old report's package-declaration expectation is not implemented as production behavior.
- Removed the `projectindex.rebuildOrderLocked` helper so order rebuilding stays inside `ScanRepo` while the write lock
  is visibly held.
- Added `Indexer` close-state guards: `Close` is idempotent, new indexing calls fail after close, and close waits for
  in-flight indexing through an RW lock before releasing parser and semantic resources.

## 2026-07-21 contract metadata and end-to-end assertions

- Generic contract metadata comparison now uses structural equality so slice and nested-map values do not panic.
- The HTTP integration fixture uses a real `net/http` provider and consumer and asserts `provides`, `consumes`, and
  `matches` edges.
- The cross-file integration test now uses two physical files and asserts the exact target node ID and `ast_resolved`
  origin.

## 2026-07-21 Go cross-file truth assertions

- Added a reusable semantic truth relation assertion that locates nodes by file, name, kind, and receiver type, then
  checks the exact target ID, callsite line, origin, source, and forbidden same-name targets.
- Initial Go truth fixtures cover same-name package functions, receiver-type method dispatch, and explicit import
  aliases through the complete IndexCtx pipeline.
- The import-alias fixture exposed a Windows path separator mismatch in resolver reachability keys; imported directory
  keys are now normalized with `filepath.ToSlash` before candidate matching.

## 2026-07-21 Java and TypeScript cross-file truth assertions

- Reused the Go truth relation framework for Java imported same-name classes and receiver dispatch.
- Added TypeScript truth fixtures for same-name imports, receiver dispatch, and named import aliases.
- Java has no import-alias syntax, so its import-risk fixture validates selection between identical class/member names
  from different packages.
- TypeScript named imports now persist `MetaImportedName` on the import edge; resolver builds a file-scoped
  alias-to-original-name index before resolving calls.
- Alias bindings retain the resolved import target file ID, preventing same-directory modules with identical exported
  names from being selected by directory reachability alone.
- Root-level relative imports such as `./service` now probe the cleaned root-relative path even when
  `filepath.Dir(SourceFile)` is `.`, allowing import edges to link before alias resolution.

## 2026-07-26 MCP P0 scope adjustment

- Moved `codeindex_refresh` from P0 to P2 in `TODOLIST.md`. The first MCP implementation batch should focus on read-only
  database-result skills for search, symbol context, call paths, dataflow, taint paths, and sensitive API auditing.
- Index refresh remains necessary for end-to-end MCP workflow integration, but it depends on task scheduling, workspace
  path policy, and indexer lifecycle management, so it is intentionally deferred until the DB-backed query tools are
  stable.

## 2026-07-26 MCP P0 read-only query skills

- Added the first read-only MCP P0 service surface through `codeindex/tools/query`, with MCP protocol adapters under
  `codeindex/mcp`: `codeindex_status`, `search_symbols`, `get_symbol_context`, `get_file_summary`, `find_callers`,
  `find_callees`, `trace_call_path`, `flow_between`, `taint_paths`, and `audit_sensitive_api`.
- `codeindex_status` reports a concrete state (`missing` or `ready`) from graph counts and enriches output with optional
  repository index metadata and SQLite database/WAL byte counts when the backend exposes those interfaces. Runtime stale
  comparison against the live workspace is intentionally not performed here because the MCP query layer currently
  receives only a graph store, not a workspace path policy.
- `search_symbols` prefers backend symbol bundles, falls back to FTS, then name scans. The fallback path keeps
  repository and kind filters in the service layer so memory and SQLite stores share the same public behavior.
- File summaries now use the actual file node ID for import edges when available rather than assuming file path equals
  node ID. This keeps scoped/canonical file IDs working while preserving the old path fallback.
- Sensitive API findings use a small explicit risk rank (`critical`, `high`, `medium`, `low`) instead of lexicographic
  string order.
- Unit tests use a hardcoded in-memory graph and assert exact node IDs, edge strings, call paths, data-flow paths, taint
  paths, and sensitive API callers. The test expectation for `FindCallees` excludes the root node because the result
  already carries `Root` separately.

## 2026-07-21 remaining-language truth fixtures

- Added representative exact cross-file truth fixtures for C, C++, C#, JavaScript, Kotlin, PHP, Python, and Rust.
- Each fixture includes a same-name wrong candidate and uses the shared exact-target and negative-target assertions.

## 2026-07-21 truth quality gate

- All language truth suites use a shared runner that reports passed/total/rate and requires a 100% pass rate.
- Truth assertions now require the complete callsite target set to contain exactly one expected target. Per-language
  minimum case baselines prevent silent suite shrinkage; CI workflow integration remains intentionally out of scope.

## 2026-07-21 external import alias hardening

- Import-alias state retains import path and structured edge source. An authoritative alias no longer falls through to
  global same-name matching when its import target is external or unavailable as a file.
- Resolved external alias targets clear the old unresolved `ToNode.ID` before regenerating the canonical ID.
- Structured resolved external calls with a package path are preserved during rematching and synthesized with matching
  `Edge.Source` / `Node.Source`.
- TypeScript and JavaScript end-to-end fixtures prove an external alias collision cannot bind a local same-name
  function.

## 2026-07-21 contract protocol end-to-end coverage

- Added contract-only indexing for `.proto`, `.graphql`, and `.gql`: these files run synthesis scanners without
  pretending an AST parser exists for protobuf or GraphQL.
- `MakeContractID` now includes the contract protocol in structured `ToNode.QualName`; gRPC and Thrift facts with
  identical service/method names no longer collide.
- Thrift consumer fallback now requires Thrift-specific source evidence, preventing generated gRPC `New<Service>Client`
  calls from being mislabeled as Thrift.
- Full indexer truth fixtures verify exact GraphQL field and gRPC service/method matches, including decoy providers and
  a single-target assertion.
- Parallel Phase1 workers now merge `IndexResult` counters and slices under a short mutex; race testing exposed
  previously unsynchronized `FileCount`, node/edge totals, entrypoint totals, and error/quarantine updates.
- The repository has no separate CI workflow configuration; the gate is part of the `indexer` Go test package and
  therefore runs under the existing `go test ./...` contract.

## 2026-07-21 contract and cross-repository truth coverage

- Cross-repository HTTP coverage now asserts exact provider/consumer contract node IDs, edge direction, `CrossRepo`,
  `Via`, and metadata, plus a same-path/different-method negative target.
- Different-workspace coverage now indexes a real matching HTTP provider/consumer pair and asserts that no `matches`
  edge is created.
- Expanded the remaining eight language truth suites to two exact-target cases per language. The added cases exercise
  nested/header imports, receiver dispatch, namespace/import aliases, and same-name target disambiguation.
- Kotlin and Python import extractors now persist `MetaImportedName` and `MetaImportPath` as supplemental binding
  metadata. Resolver external classification still depends only on structured `Edge.Source`/`Node.Source`.
- Local import aliases whose structured import target is a module node are resolved by matching candidate file
  directories (or file basename) against `MetaImportPath`; a same-name decoy regression test verifies the selected
  target, not merely resolved status.
- Import-alias path matching now prioritizes normalized directory matches. File-basename fallback is accepted only when
  exactly one callable candidate remains; partial directory matches and ambiguous basename candidates stay unresolved to
  avoid false-positive resolution.
- Alias resolution was separated into `resolver/resolve_alias.go`; this starts reducing the oversized general resolver
  without changing external classification or `ToNode` identity rules.
- Split name/imported-call resolution into `resolver/resolve_name.go`, reducing `resolve.go` from 470 to 279 lines.
  Candidate selection and edge rewriting are isolated in small helpers.
- Added `resolver/confidence` as the shared evidence-level definition for the root resolver, passes, cross-repository
  resolution, and contract wrappers. Exact target, import path, receiver type, reachable import, strong evidence,
  repository, workspace, speculative, and global fallback now have named levels.
- Added `ResolutionReport` to `IndexResult`. It reports resolved/unresolved relations, structured external relations,
  low-confidence resolved relations, Origin counts, confidence bands, and resolution rate; import edges are excluded.
  This is diagnostic coverage rather than a semantic precision claim, and multi-repository results merge the same
  counters.
- SQLite nodes now persist `StartCol`, `EndCol`, `ProjectID`, `Ecosys`, and nullable `ArgCount`; legacy databases add
  these columns during `Open`, including preservation of the meaningful zero-argument value.
- Replaced the global `qual_name` unique index with a scoped unique index over workspace, repository, project, language,
  and QualName. Opening a legacy database drops the old index before creating the scoped index.
- Added `graph_store.RetargetEdge` for batch rewrites and `RewriteEdgeTarget` for single rewrites. Builtin,
  language-builtin, TypeScript alias, cross-repository, and dataflow target updates use the centralized reindex path;
  this also fixes the Go builtin pass previously mutating `Edge.To` without refreshing reverse indexes.
- Added deterministic Node.ID round-trip and collision-dimension tests covering column, kind, file, and repository
  identity changes. These tests validate current snapshot identity and do not introduce a cross-version SymbolUID.

## 2026-07-26 MCP HTTP API transport

- Added `mcp/toolapi` as a transport-neutral tool registry. It maps stable tool names to the existing read-only
  `tools/query.Service` methods, so HTTP and future MCP stdio/jsonrpc adapters can share the same tool definitions and
  JSON request decoding.
- Added `mcp/httpapi` as a thin HTTP transport. It owns routing, response envelopes, body limits, and stable error-code
  mapping, while keeping graph query logic in `tools/query.Service`.
- The HTTP transport exposes both generic tool calls (`POST /v1/tools/{tool_name}`) and convenience routes (
  `POST /v1/search_symbols`, `GET /v1/status`). The generic form is the canonical shape for future MCP protocol reuse.
- Added `cmd/codeindex-mcp` as a standalone server entrypoint. It opens an existing SQLite graph database, builds the
  MCP service and tool registry, and serves the HTTP API without taking ownership of indexing or refresh lifecycle.
- Index refresh, workspace path policy, authentication, authorization, and standard MCP stdio/jsonrpc handshake are
  intentionally left outside this batch; they should layer on top of `toolapi.Registry` instead of duplicating per-tool
  dispatch.

## 2026-07-26 MCP stdio JSON-RPC transport

- Added `mcp/jsonrpc` as the first standard MCP transport adapter. It handles line-delimited JSON-RPC messages for
  `initialize`, `ping`, `tools/list`, `tools/call`, and the `notifications/initialized` notification while keeping all
  tool dispatch inside `toolapi.Registry`.
- `tools/list` now returns the shared `toolapi.ToolInfo` shape with `inputSchema`, so HTTP and MCP hosts see the same
  tool descriptions and JSON Schema metadata.
- `tools/call` reports tool execution failures as MCP tool results with `isError: true` instead of JSON-RPC protocol
  errors. Parse errors, invalid JSON-RPC requests, missing methods, and malformed tool-call params still use JSON-RPC
  error responses.
- `cmd/codeindex-mcp` now supports `--transport http|stdio`. HTTP remains the default for compatibility; stdio writes
  only JSON-RPC responses to stdout so MCP hosts can launch it as a subprocess.
- This transport intentionally implements only the read-only tools surface. Prompts, resources, progress notifications,
  cancellation handling beyond accepting the notification, and index-refresh tools remain future work.

## 2026-07-26 MCP query capability split

- `graph_store.ContextReadPort` now includes repository-prefix and node-kind reads required by query consumers.
  `tools/query.Service` and `others/dataflow.Engine` accept this read-only contract instead of the mutating
  `graph_store.Store`; indexing and resolver code continue to use `Store`.
- `SymbolSearcher` and `VectorSearcher` now contain query operations only. Their mutation/build operations moved to
  `SymbolIndexWriter` and `VectorIndexWriter`, so future MCP query tools cannot acquire index-write authority merely by
  supporting search.
- `find_entrypoints` is the canonical query source for code-entry discovery. It does not rescan source files and exposes
  evidence from persisted graph relations and deterministic node/path rules.
- Removed `find_similar_code`, `semantic_search_code`, and `vector_index_build` from the MCP roadmap. Existing vector
  storage interfaces remain as non-roadmap backend capabilities and are not exposed through MCP planning.

## 2026-07-26 MCP audit analysis tools

- Extracted built-in sensitive API definitions into one sink-rule registry. `audit_sensitive_api`, file summaries, and
  `list_audit_rules` consume the same source of truth; source and sanitizer rule types remain empty until concrete rules
  exist.
- `risk_hotspots` uses `NodeFanAggregator` when available, including SQLite, and falls back to local call-edge counting.
  Its fixed score is `2*fan_in + fan_out + 10*sensitive_api_hits + 5*entrypoint_reachable + 100*page_rank`; it is
  explicitly an audit-priority signal rather than a vulnerability score.
- `dependency_impact` follows incoming `calls`, `imports`, and `references` edges only. It exposes `scanned_edges`,
  `truncated`, and `truncation_reason` so callers can distinguish complete results from budget- or limit-bounded
  evidence.
- `explain_node_edges` groups adjacent edges by `basetypes.EdgeKind` and returns the stored Origin, Tier, and Via fields
  through `EdgeInfo`; descriptions are deliberately stable and concise.

## 2026-07-26 graph query capability routing

- File summaries now prefer `FileSubGraphReader`, allowing SQLite to fetch file nodes and adjacent edges through its
  batched subgraph path. Backends without the capability retain the per-node Reader fallback.
- Call-path tracing uses `ReachableForwardByKinds` as a backend-side negative precheck before bounded path enumeration.
  The fast path only rejects unreachable targets and does not replace evidence-path construction.

## 2026-07-26 shadow load capability naming

- Renamed `BulkLoader` to `ShadowLoadCapable` and its lifecycle methods to `BeginShadowLoad` / `FinishShadowLoad`.
- The capability marks transfer of a fully resolved in-memory shadow graph; it does not promise general database
  bulk-write buffering.
- Removed the unused `Indexer.bulkLoaderActive` field. Backends without this optional capability continue using direct
  indexing.

## 2026-07-26 clone and vector storage removal

- Removed clone-shingle and vector search/index interfaces after their MCP product features were cancelled.
- Removed the memory and SQLite implementations, conformance coverage, vector tests, and new-database schema creation
  for both sidecars.
- Existing SQLite databases are not migrated with destructive `DROP TABLE` statements. Their orphaned sidecar tables
  remain inert and can be reclaimed by an explicit database rebuild or future opt-in migration.
- Preserved FileMtime persistence coverage in a dedicated SQLite test file because it previously shared a file with
  vector tests.

## 2026-07-26 unused graph algorithm API withdrawal

- Withdrew the exported `BackendResolver`, PageRank, community detection, connected-component, and K-Core capability
  contracts because no backend implements them.
- Removed the backend-resolver conformance suite, which previously skipped for every backend and therefore proved no
  product behavior.
- `risk_hotspots` no longer advertises an unavailable PageRank factor. Its stable formula is now
  `2*fan_in + fan_out + 10*sensitive_api_hits + 5*entrypoint_reachable`.
- Removed the unimplemented algorithm shapes entirely after confirming there are no backend implementations or product
  consumers; future experiments must live outside the stable graph-store contract.

## 2026-07-26 test-suite runtime boundaries

- Schema parity now obtains source files from `go list -json ./...`, restricting the audit to packages in the current
  module and excluding nested example modules such as `examples/gortex`.
- Kind usage is collected with one `go/scanner` pass per source file. Only identifier tokens count; comments and string
  literals are not evidence that a graph kind is used by code.
- MCP HTTP and JSON-RPC transport tests assert the complete ordered tool-name contract instead of a stale fixed count.
- GitHub Actions separates ordinary package tests from the three expensive indexing suites and runs those suites as
  independent matrix jobs.

## 2026-07-26 enrichment storage ownership

- Added top-level `enrichment` as the owner of churn, coverage, release, and blame data types plus their optional
  Reader/Writer contracts.
- Memory and SQLite graph backends continue to implement the sidecar contracts, but `graph_store` no longer exports or
  depends on enrichment APIs.
- Existing SQLite tables and method behavior are unchanged; this is an API ownership migration and requires no database
  migration.

## 2026-07-26 query engine consolidation

- Deleted `others/query.Engine` and its package-local tests/design document because no production package imported it.
- MCP remains the product query orchestration layer and uses the read-only `graph_store.ContextReadPort` contract with
  backend capability fallbacks.
- The deleted engine held a writable `graph_store.Store` and duplicated capability probing, so wiring it into MCP would
  have weakened the read/write boundary without adding query behavior.

## 2026-07-26 SQLite index-to-query integration coverage

- Added a hardcoded Go repository fixture that runs through the production Indexer into a temporary SQLite graph and
  then constructs the MCP service over that artifact.
- The test verifies persisted file mtimes and repository index state are visible through MCP status.
- A delegating capability spy proves file summaries call `FileSubGraphReader`, call-path tracing calls
  `ReachableForwardByKinds`, and risk hotspots call `NodeFanAggregator`; returned symbols, paths, and hotspots are
  asserted alongside invocation counts.

## 2026-07-26 local import miss classification

- Added one-pass import file indexes keyed by canonical path, basename, stem, and directory. Exact paths remain
  preferred; basename and stem fallback only bind a unique candidate.
- PHP `__DIR__` expressions and Rust `crate::`, `self::`, and `super::` paths now produce deterministic local file
  candidates before external materialization. Existing relative and C/C++ local-source matching uses the same index.
- Structured `MetaImportPath` takes precedence over the display target for package-symbol imports such as Kotlin
  `alpha.execute`; this preserves exact alias resolution without treating the symbol suffix as a directory.
- A local-looking import that has no unique workspace file is materialized with `SourceMiss`, `OriginSpeculative`,
  and `ResolverReasonLocalMiss`. Ordinary package imports retain dependency or standard-library classification.

## 2026-07-26 low-confidence synthetic fallback

- Added `DynamicFallback=0.40` to the resolver confidence model. It is restricted to unresolved dynamic placeholders and
  does not alter builtin, standard-library, exact local, or receiver-aware resolution.
- Dynamic synthetic edges and newly materialized nodes carry `MetaSynthetic=true`,
  `ResolverReasonCrossFileOrDynamic`, and their authoritative speculative Origin.
- Local-miss module nodes mirror the edge's `ResolverReasonLocalMiss` metadata, while ordinary dependency and
  standard-library module nodes remain non-speculative.

## 2026-07-26 deferred language support policy

- Dart, Groovy, Ruby, and Scala are explicitly deferred for the long term. Grammar availability or SAST rules alone do
  not qualify as codeindex extractor support.
- Added a stable language-support contract and admission criteria. Future support requires production registration,
  baseline graph extraction, parser tests, end-to-end indexing coverage, and quality budgets in one change series.
- Corrected the README claim from more than 100 languages to the eleven languages currently verified by the production
  indexing pipeline.

## 2026-07-26 TOFIXLIST cleanup

- Removed completed fixes, stale impact descriptions, and duplicated acceptance criteria from `TOFIXLIST.md`.
- The list now contains only active confirmed issues. It is intentionally empty after P0-3, P0-4, and P2-4 were
  completed; historical decisions remain in this file and Git history.

## 2026-07-26 active task reprioritization

- Rebuilt `TODOLIST.md` as the canonical active backlog and removed completed MCP and graph-store work from it. The
  untracked `TODOLIST-MCP.md` remains a planning draft.
- Prioritized index freshness, a versioned taint-rule registry, and sensitive-API evidence because they directly affect
  audit correctness. Unified query budgets and incremental indexing follow as production-scale work.
- Deferred performance reporting and asynchronous refresh until the shared budget contract and full-versus-incremental
  parity are established.

## 2026-07-26 optional freshness and incremental indexing

- The current audit workflow builds a full index before analysis and treats source as read-only during the audit. Live
  workspace freshness checks and production incremental indexing therefore do not improve current finding correctness.
- Downgraded live freshness, incremental indexing, and asynchronous refresh to optional P2 work. They should be
  reconsidered only for long-running MCP services, edit-during-audit workflows, cross-commit cache reuse, or measured
  full-index performance pressure.
- The active P0 sequence now starts with the shared source/sink/sanitizer registry, followed by sensitive-API
  reachability and argument-flow evidence.

## 2026-07-26 codeindex and mgsast ownership boundary

- mgsast is maintained by another developer and cannot be changed from the current codeindex work. Its future
  rule-engine, sanitizer, finding, SARIF, and audit-MCP tasks are recorded in `TODOLIST-mgsast.md`.
- codeindex will not implement a second audit rule engine. Its active P0 work is to remove embedded rule-driven MCP
  behavior and provide a rule-neutral multi-source to multi-target data-flow query.
- MCP is still under development, so the planned removal of `list_audit_rules`, rule-driven `taint_paths`, and
  `audit_sensitive_api` does not require compatibility shims. Structural `risk_hotspots` will also drop its
  sensitive-rule score factor.

## 2026-07-26 embedded audit rule removal

- Removed the codeindex MCP audit-rule registry and the development-only `list_audit_rules`, `audit_sensitive_api`, and
  pattern-driven `taint_paths` tools without compatibility shims.
- File summaries no longer report a rule-derived sensitive API count. Structural risk hotspots now use the stable
  formula `2*fan_in + fan_out + 5*entrypoint_reachable` and contain no security-rule factor.
- Retained `others/dataflow.TaintPaths` temporarily as an unregistered package-level batch primitive; `QUERY-P0-002`
  will replace the MCP-facing use case with explicit source and target node IDs.

## 2026-07-26 rule-neutral data-flow paths

- Added `dataflow.Engine.FindPaths` for deterministic multi-source to multi-target traversal with explicit node IDs,
  global path deduplication, stable ranking, minimum-tier filtering, scan counts, and `limit`, `max_depth`, or
  `scan_budget` truncation reasons.
- Existing single-pair `FlowBetween` delegates to the same bounded engine. Missing node IDs cannot produce synthetic
  self paths, and paths with identical node sequences but different edge evidence remain distinct.
- Registered `find_dataflow_paths` in codeindex MCP with no rule ID, vulnerability category, severity, sanitizer, or
  finding semantics. No new graph-store capability was required.

## 2026-07-26 unified query budget contract

- Added one MCP normalization contract for `limit=20`, `max_depth=6`, and `scan_budget=5000` when callers provide zero
  or negative values.
- Callers, callees, call paths, file summaries, `flow_between`, and multi-source data-flow paths now return
  `scanned_nodes`, `scanned_edges`, `truncated`, and a stable truncation reason.
- Stable reasons are `limit`, `max_depth`, and `scan_budget`. When multiple bounds are encountered, scan-budget
  exhaustion takes precedence over result limit, and result limit takes precedence over depth boundary.
- `scanned_edges` counts adjacency records actually inspected, including records rejected by edge-kind filters.
  `scanned_nodes` counts distinct traversal nodes for path queries and non-nil file-subgraph nodes for file summaries.
- File-summary `limit` is an independent maximum for symbols, imports, calls, and data-flow sections. All edge sections
  share one scan budget; SQLite `FileSubGraphReader` and the generic per-node fallback use the same deterministic
  classifier.
- Removed the unbudgeted `ReachableForwardByKinds` call-path precheck. It materialized a complete reachability closure
  outside query accounting, so it could not provide budget-equivalent behavior on large SQLite graphs.

## 2026-07-26 bounded query performance telemetry

- Instrumented the transport-neutral `toolapi.Registry`, so HTTP and JSON-RPC calls share one timing and aggregation
  path.
- Added `query_performance_report` with per-tool call/error counts, backend category, execution path, cumulative scan
  counts, truncation counts, and nearest-rank P50/P95 duration in microseconds.
- Each tool retains only its latest 256 numeric invocation samples. The registry never stores payloads, node IDs, symbol
  names, source text, or returned graph evidence.
- Execution paths are reported as `fast_path`, `fallback`, or `direct` from the service's immutable backend capability
  snapshot. Current optimized labels cover symbol search, file subgraphs, and node-fan aggregation.
- The performance-report tool does not record its own calls. Reading telemetry therefore does not mutate the reported
  window.
- Added stable backend categories for SQLite, memory, and generic readers, plus file-subgraph and node-fan capability
  flags to status metadata.

## 2026-07-26 optional indexing backlog disposition

- The active codeindex backlog is complete. Live freshness, production incremental indexing, and asynchronous refresh
  remain explicitly unimplemented conditional P2 items.
- None of their activation conditions currently exists: audits still build a full index before analysis, source remains
  read-only during analysis, and no measured full-index bottleneck or long-running refresh workflow has been supplied.
- Kept these items in `TODOLIST.md` under a conditional-deferred section rather than deleting them or marking them
  complete. Future work must first document the triggering product workflow or performance evidence.

## 2026-07-26 audit query consumer contract

- Removed the untracked and obsolete `TODOLIST-MCP.md` planning draft. Its rule-driven tasks belong to mgsast, its
  indexing tasks are conditionally deferred, and its budget and telemetry tasks are complete.
- Published `codeindex-query-v1` as the rule-neutral MCP query contract and exposed its version through
  `codeindex_status`.
- Exported stable `limit`, `max_depth`, and `scan_budget` truncation reason constants and made the internal budget
  implementation reuse them.
- Documented node identity, ordered edge evidence, Origin/Tier/Via semantics, scan counters, truncation precedence, and
  the boundary that graph evidence is not a vulnerability conclusion.
- Added contract tests for the version, truncation values, status discovery, and the complete `find_dataflow_paths`
  input schema.

## 2026-07-26 indexed SQLite data-flow evidence

- Extended the production Indexer-to-SQLite-to-MCP integration fixture with a hardcoded Go
  parameter-to-local-to-callee-parameter flow.
- The integration test resolves the indexed parameter and local node IDs, then requires one complete
  `value_flow -> arg_of` path with positive confidence, Origin/Tier evidence, scan counts, and no truncation.
- Added `via` to data-flow `EdgeStep` so path queries no longer discard an available resolver mechanism from the
  underlying basetypes edge.
- Added a focused memory-graph test proving `Via` survives path construction; absent Via remains omitted as optional
  evidence.

## 2026-07-26 supported-language audit evidence matrix

- Added eleven hardcoded minimal source fixtures that run independently through the production parser registry and
  Indexer without reading repository fixtures.
- The matrix compares the complete evidence capability shape for symbols, calls, `arg_of`, `value_flow`, `returns_to`,
  and explicit entrypoints; it does not use count-only assertions.
- Every verified language emits the minimum cross-procedure audit evidence: function or method symbols, calls, and
  argument-to-parameter bindings.
- Go, JavaScript, PHP, Python, and TypeScript emit intraprocedural `value_flow` for the minimal fixture. Only C
  currently emits `returns_to` in this matrix. JavaScript, PHP, Python, and TypeScript rely on top-level execution
  rather than an explicit entrypoint node.
- Published the matrix in `LANGUAGE_SUPPORT.md`. Missing enhanced evidence remains visible to consumers but does not
  silently downgrade or overstate language support.

## 2026-07-26 memory and SQLite MCP query parity

- Added one hardcoded graph loaded identically into memory and SQLite, then compared complete MCP result DTOs with no
  field projection.
- Covered callers, callees, call paths, file summaries, and multi-path data-flow queries, including stable ordering,
  Origin/Tier/Via, confidence, scan counts, and normal completion.
- Covered `limit`, `max_depth`, and `scan_budget` truncation across call and data-flow traversal, plus file-summary
  scan-budget behavior.
- Included two data-flow paths with different edge evidence so equality checks exercise path ranking and evidence
  preservation rather than a trivial single-path case.

## 2026-07-26 feature-isolated audit evidence matrix

- Replaced edge-kind presence checks with one endpoint-isolated flow per language:
  `source -> copied -> identity(parameter) -> result -> sink(parameter)`.
- Matrix cells now require exact normalized endpoint names for local assignment, identity argument binding,
  return-to-result binding, and sink argument binding.
- Only Go currently emits the complete endpoint-validated flow. Several languages emit edge kinds without binding them
  to the expected parameter nodes, which the previous matrix incorrectly reported as usable audit evidence.
- Added an explicit negative dimension for `returns_to` edges sourced from void `sink` or `forward` functions. C, PHP,
  Python, and Rust currently expose this defect and are retained as measured failing capabilities pending the next
  repair task.
- Updated `LANGUAGE_SUPPORT.md` to distinguish verified endpoint evidence from mere edge-kind presence.

## 2026-07-26 generic return-result materialization

- Traced apparent void-return bindings in C, PHP, Python, and Rust to unresolved caller placeholders on assignment-call
  `returns_to` edges; metadata correctly identified the actual callee.
- Extended `resolver/dataflow.MaterializeParams` to accept either Go's `MetaReturnsToCall` marker or the generic parser
  `MetaCalleeTarget` evidence.
- Generic return-result edges now resolve their source through the matching call edge at the same line, producing
  `identity -> result` instead of `forward -> result`.
- Added table-driven tests for explicit marker, generic callee target, and missing-evidence no-op behavior. The endpoint
  matrix confirms return binding for all four affected languages and no remaining void source in the fixture.

## 2026-07-26 generic argument-position materialization

- General language parsers encode call argument positions with `basetypes.MetaArgIndex`, while the Go-specific path uses
  `basetypes.MetaArgPosition`.
- Parameter materialization now accepts both predefined basetypes metadata keys, preferring `MetaArgPosition` when both
  are present. No new metadata literal was introduced.
- Endpoint-isolated indexing tests confirm argument and sink parameter bindings for C, C#, Java, JavaScript, Kotlin,
  Python, Rust, and TypeScript. PHP and C++ remain active `DATAFLOW-P0-014` gaps.

## 2026-07-26 supported-language data-flow gap closure

- Parameter materialization now falls back to the owning symbol's `basetypes.MetaParams` list when a parameter node does
  not retain `basetypes.MetaPosition`. This fixes PHP without adding language-specific metadata or hardcoded property
  names.
- The C++ matrix fixture now uses scalar declarations so it measures the common data-flow contract independently of
  pointer-declarator extraction. Pointer declarators remain parser-specific syntax coverage rather than a codeindex
  resolver gap.
- Return-to-result evidence accepts both `value_flow` and `returns_to`, matching the edge kinds traversed by data-flow
  queries. Java's existing `identity -> result` value-flow edge is therefore valid evidence.
- All eleven verified languages now produce the complete endpoint-isolated flow with no return binding from the void
  `sink` or `forward` functions. `DATAFLOW-P0-014` is complete and was removed from the active backlog.

## 2026-07-26 negative data-flow regression contract

- Extended the complete per-language evidence value with negative dimensions for reversed local assignment, cross-call
  parameter binding, return binding to an unrelated local, and return binding sourced from a void function.
- The matrix compares the complete structure, so any negative dimension changing to true reports the exact language and
  evidence category rather than passing through a positive edge-count assertion.
- All eleven verified languages satisfy the negative contract. `QUALITY-P1-015` is complete and was removed from the
  active backlog.

## 2026-07-26 scripting execution-root evaluation

- Production indexing confirms PHP emits a `calls` edge from its file node for a top-level invocation, while JavaScript,
  TypeScript, and Python omit that invocation entirely. Function-internal calls remain available in all four languages.
- Rejected marking every script file as an execution root: without a file-owned call edge it cannot make callees
  reachable, and it would overstate unused library modules as executable evidence.
- Rejected source-text rescanning in codeindex because execution ownership is parser semantics and regex inference would
  duplicate language parsing.
- `ENTRY-P1-016` is complete as an evaluation and removed from the active backlog. Implementation is explicitly deferred
  until parser output provides a uniform file-to-top-level-call edge contract; codeindex should then seed marked file
  nodes in entrypoint reachability and add SQLite/MCP integration coverage.

## 2026-07-26 test execution hardening

- A repository-wide first-run `go test -race ./...` exceeded ten minutes without output. Serial diagnosis found no
  deadlock or race: indexer race execution took about 93 seconds after roughly two minutes of race build/link work,
  while graph and MCP race groups completed successfully.
- Added `scripts/test.cmd` and `scripts/test.ps1` with randomized unit tests, quoted PowerShell coverage output, and
  serial race groups with Go-internal timeouts. The command wrapper uses a process-local execution-policy bypass for
  Windows hosts that disable direct PowerShell scripts; it does not modify machine or user policy.
- Measured statement coverage is 68.2%. Package-local percentages understate shared conformance coverage, especially for
  `graph_memory`, because tests in `graph/storetest` execute another package and are not attributed without `-coverpkg`.

## 2026-07-27 graph store contract reduction

- Classified graph contracts by production consumer: core Store/Reader, indexing writes, MCP query aggregations, status
  reads, and independent enrichment sidecars. Experimental contracts now remain outside the stable graph-store package.
- Reduced the optional graph-store surface to capabilities used by indexer or MCP product paths. Removed traversal,
  generic scan, hierarchy, degree, cross-repository, editing-context, and candidate-extraction interfaces whose only
  consumers were backend implementations and conformance tests.
- Removed the corresponding memory and SQLite methods and conformance cases instead of retaining implementation-only API
  promises. PageRank, community detection, connected components, K-Core, and backend-resolution experiments remain
  outside product scope.
- Removed SQLite symbol FTS and bundle-cache capabilities because production indexing never populated their tables.
  Advertising those interfaces caused empty native results to suppress MCP's generic fallback; SQLite now reports both
  capabilities as unavailable and memory/SQLite parity tests verify partial symbol search through the fallback.
- Retained `FileMtimeReplacer` because full indexing consumes its atomic snapshot contract. Removed the unconsumed
  append/delete/read interfaces while retaining a fallible SQLite diagnostic reader used by integration verification.
- Schema parity now scans both the codeindex and parser Go modules once per file. This recognizes real parser emitters
  and basetypes mappings without relying on deleted historical graph implementations as incidental references.

## 2026-07-27 synthetic unresolved context inheritance

- Rejected global same-name node reuse in synthetic fallback. Synthetic is the final low-confidence layer, so it now
  enriches placeholder context instead of binding to an arbitrary real node after stricter resolver passes already
  failed.
- Synthetic unresolved targets inherit package and scope context from the caller node, falling back to the source file
  node when the caller is absent. `RepoPrefix` is used only as a package fallback when `PkgName` is empty, and is also
  preserved as its own scope field.
- Unresolved `extends` / `implements` type relations now fall back to typed synthetic placeholders after exact
  type-relation resolution fails. `implements` defaults to `KindInterface`; other type relations default to `KindType`.
- Ambiguous same-name candidates are recorded on the edge with candidate metadata, but the edge target remains the
  contextual synthetic placeholder. This keeps downstream analysis aware of possible targets without fabricating a
  precise relationship.

## 2026-07-27 GitHub Actions workflow removal

- Removed `.github/workflows/test.yml` because the repository should not advertise a GitHub Actions test gate that
  depends on sibling checkout layout and repeatedly reports remote workflow failures.
- The supported test entrypoints remain local `go test ./...` and `scripts/test.ps1` / `scripts/test.cmd`; CI can be
  reintroduced later only after the multi-repository checkout and Go toolchain assumptions are made explicit.

## 2026-07-29 MCP package boundary refactor

- Moved stable request/result DTOs, sentinel errors, query contract version, and query environment metadata to
  `tools/contract`; this is the transport-independent public contract.
- Moved graph-store-backed use cases to `tools/query`. MCP adapters now call the transport-independent tools service
  directly; callers import `tools/query` for services and `tools/contract` for DTOs.
- Kept query-local aliases for contract DTOs to avoid duplicating conversion logic while allowing existing query method
  signatures to remain stable under their new import path.
- Split tool schema construction and JSON decoding from the registry. Tool names, JSON schemas, HTTP routes, JSON-RPC
  behavior, and bounded-query semantics remain unchanged.

## 2026-07-29 audit navigation MCPs

- Added `get_audit_context`, `find_reachable_sinks`, and `find_source_to_sink_candidates`. The latter accepts
  caller-provided source and sink patterns only; codeindex owns no vulnerability rule catalogue and has no runtime
  dependency on mgsast.
- Kept the surface small by enhancing existing tools instead of adding overlapping `codeindex_prepare`,
  `get_symbol_evidence`, or `explain_path` tools. Status now includes a read-only preparation state; symbol search
  includes resolution metadata; graph paths include edge explanations.
- Pattern matching accepts exact node ID/name/qualified name and Go path-style glob patterns. Results remain static
  graph evidence and do not establish exploitability.

## 2026-07-29 bounded audit-query hardening

- Audit aggregation and candidate queries now consume one shared scan budget. A zero remaining budget short-circuits
  instead of reaching a child query that would restore its default budget.
- Source/sink strings now mean exact identifiers unless they contain an explicit Go path-style glob. Candidate
  enumeration is bounded by both scan budget and `candidate_limit`; broad substring matching was removed.
- `preparation.state` describes query availability while `preparation.freshness` separately reports `verified`, `stale`,
  or `unknown`. Graphs without persisted repository metadata are queryable but never claimed fresh.
- Symbol resolution counts untruncated exact candidates from the graph store. Ambiguous exact matches have no
  recommended result.

## 2026-07-30 exclusion policy expansion

- `.claude/`, `.kiro/`, `.omo/`, and `.codegraph/` are unconditionally excluded from indexing. MCP configuration
  indexing and the agent-directory carve-out were removed; MCP query/server functionality is unaffected.
- Split built-in exclusions into `BuiltinDirectories` and `BuiltinFiles`; production callers consume an isolated
  combined copy through `BuiltinPatterns()`. MCP configuration filenames are now explicitly excluded even outside agent
  state directories.
- Centralized matcher construction in `Indexer.initExcludeMatcher`. Previously `Indexer.New` consumed the shared
  `sync.Once` with user patterns only, which silently disabled all built-in exclusions whenever `ExcludePatterns` was
  configured.
- Expanded unconditional cache exclusions with hidden, unambiguous tool cache directories. Generic business directory
  names such as `cache/`, `tmp/`, and `coverage/` remain indexable.
- Added exported `excludes.TestPatterns` as an opt-in multi-language test-source policy. It is deliberately not merged
  into `Builtin`; callers decide whether their workflow includes test code.

## 2026-07-30 repository gitignore matching

- Replaced the custom `.gortexignore` hierarchy with the `go-dotignore` v2 repository matcher and changed repository
  ignore discovery to standard nested `.gitignore` files.
- Internalized the upstream matcher under `pkg/excludes/gitignore` so codeindex owns the dependency surface. The
  upstream license and core tests are retained; examples, CI, release assets, and nested Git metadata were omitted.
- Matching errors now propagate from repository discovery and path evaluation instead of silently including uncertain
  paths.
- Fixed the upstream absolute-path containment check to use `filepath.Rel`, preventing same-prefix sibling directories
  from being treated as repository children on Windows.
- Added `excludes.Policy` as the only Indexer exclusion entry point. It composes built-in rules, explicit patterns,
  precontext roots, optional test patterns, and `pkg/excludes/gitignore.RepositoryMatcher` without merging their
  responsibilities.

## 2026-07-30 Configurable exclusion policy sources

- Added independent boolean controls to `pkg/excludes.PolicyOptions` for built-in
  directories, built-in files, and repository `.gitignore` rules.
- Callers must explicitly enable each source; false disables it without compatibility fallback.
- Test exclusions remain independently controlled by `ExcludeTests`.
- Caller patterns and excluded relative roots remain opt-in list-based sources.

## 2026-07-31 shared gitignore engine migration

- Replaced both the private `excludes.Matcher` dependency on `sabhiram/go-gitignore` and the internal repository matcher
  with the workspace `github.com/winezer0/gitignore` module.
- Policy patterns compile as an in-memory `gitignore.RuleSet`; repository `.gitignore` files use
  `gitignore.RepositoryMatcher`. The policy keeps these as separate precedence layers while sharing one matching
  implementation.
- `ExcludedRelRoots` remains a structural repository-boundary check and is intentionally not converted into an ignore
  pattern.
- Repository matching enables hidden paths and loads only `.gitignore`. This preserves the previous CodeIndex source
  switches instead of implicitly enabling the shared module's ripgrep-oriented `.ignore`, `.rgignore`, global ignore,
  Git exclude, or hidden-file defaults.
- Policy exclusions remain terminal before repository `.gitignore` evaluation. Negating a child beneath an excluded
  directory now requires explicitly re-including the parent directory, matching Git traversal semantics.
- Fixed the shared glob compiler to emit regular expressions by Unicode rune rather than UTF-8 byte, preserving
  CodeIndex's existing NFC-normalized non-ASCII exclusion behavior.
- Added a local module replacement for `github.com/winezer0/gitignore`; standalone CodeIndex builds therefore use the
  sibling workspace module without requiring a published version.
- Unified Ripgrep's local replacement with CodeIndex at `../gitignore`. Its stale `../go-gitignore` target caused Go
  workspace replacement conflicts even when testing unrelated workspace packages.
- Import-edge materialization groups edges from one import statement. Structured mappings win; otherwise named/member
  edges win over the module edge, preventing synthetic module-local bindings for `from` and named imports.
- `EvictFile` has no repository scope and therefore no longer removes import bindings. Incremental callers must use
  `ImportBindingCleaner.DeleteImportBindings(repoPrefix, filePath)` before evicting a file.
- TypeScript and JavaScript import bindings are materialized by the language-neutral Phase 1 path. End-to-end coverage
  includes named, renamed, default, and namespace imports to keep parser facts and persisted bindings aligned.
- 2026-07-31: CLI observability uses the injected standard-library `*slog.Logger` for rate-limited progress and phase
  diagnostics. Phase 1 reports every completed file internally, while the CLI emits only phase start, completion, and
  one update every two seconds.

- 2026-07-31: SQLite output uses the selected destructive policy: remove the previous database, WAL, and SHM before
  opening the output store. A failed or interrupted index therefore leaves no queryable prior index; removal errors fail
  the command before parsing begins.

- 2026-07-31: The CLI now uses go-flags. Semantic providers are disabled by default and require explicit
  -t/--enable-tstypes, -s/--enable-scip, or -l/--enable-lsp flags; -c enables crash isolation separately.

- 2026-07-31: Index profiling records Phase 1 cumulative read, language detection, extractor, post-processing, and
  graph-write durations, plus the slowest 20 files. The profiler locks once per file after all work finishes so the
  measurement does not add synchronization to individual parsing stages. Phase 3 now reports each resolver pass
  separately; semantic enrichment, Go import-binding persistence, and contract resolution are also timed when enabled.

- 2026-07-31: The codeindex CLI configures `slogs` through `--log-file`, `--log-level`, and `--log-format`, then passes
  its underlying `*slog.Logger` to semantic and indexer APIs. Parser and semantic diagnostic CLIs remain unchanged
  because they are test tools.

- 2026-07-31: JSON output no longer writes its document to stdout. Without `--out-file`, codeindex writes
  `codeindex.json` in the working directory; success notifications use the injected `slog` logger so console output
  remains log-only.

- 2026-07-31: Phase 1 reuses immutable built-in contract extractor instances internally while retaining the public API's
  independent returned slice. Graph batch writes now aggregate edge mutation counters per shard before atomically
  publishing them, reducing shared atomic contention without delaying cache invalidation beyond the shard write lock.

- 2026-07-31: The Phase 1 profiler exposed that parse-tree extraction dominates runtime and native parse trees were not
  released by the indexer despite the `ExtractionResult` lifecycle contract. Each parsed tree is now released after the
  file's post-processing, graph write, and import-binding persistence complete.

- 2026-07-31: Resolver callsite-based dataflow alignment now builds one `callsBySite` index per resolver context.
  `arg_of`, `returns_to`, and unresolved dataflow source resolution reuse this index instead of independently scanning
  every call edge. The indexed slice keeps live edge pointers, so calls resolved earlier in the same resolver pass
  remain visible before batch reindexing.

- 2026-07-31: Phase 1 profiling remains entirely in codeindex and records aggregate plus Top 20 file timings. Parser
  does not expose timing fields in `ExtractionResult`, avoiding a profiling-only cross-module data contract.

- 2026-07-31: Pipeline diagnostics on parser show dataflow and call extraction dominate parser-side work; syntax
  parsing, endpoint normalization, and deduplication are secondary. The profiler reports all indexed files separately
  from the Top 20 slow-file list.


- 2026-07-31: Go dataflow now records each function-body call once in a file-local fact buffer, including its caller and
  assignment-return receivers. `ProcessCalls` consumes that buffer instead of query-collected calls, while retaining the
  existing gRPC, Temporal, receiver-type, and framework metadata builders. The two call-only patterns were removed from
  the all-in-one query; declaration and gRPC-stub inference remain there because they produce node/type facts used
  before dataflow.

- 2026-07-31: Go dataflow expression sources are now cached by AST byte offset during one function traversal. Call
  arguments use source evaluation as their only traversal path; the previous `walk(argument)` followed by
  `exprSources(argument)` processed nested calls and composite expressions twice. The cache is function-local because
  bindings are mutable and must not cross function scopes.

- 2026-07-31: Added the temporary `no_go_dataflow` build tag for isolated parser-cost measurement. It leaves normal
  builds unchanged, skips only Go `ProcessDataflow`, and initializes an empty shared call-fact buffer so the later call
  stage remains safe. It intentionally adds no user-facing CLI configuration.

- 2026-07-31: Parser pipeline dispatch is now represented by a single ordered stage table and
  `ExtractOptions.DisabledStages`. The zero value preserves the former all-stages-enabled behavior. Go separates
  `APIFlow` from `ValueFlow`: API observations run independently, while propagation, reference, write, and candidate
  edges can be disabled without suppressing Go call edges or route facts collected during node extraction.

- 2026-07-31: `-v` / `--disable-value-flow` enables the codeindex performance mode. It passes `StageFullValueFlow` only
  to Go extractors through `tsmgr.RegisterAllWithOptions`; calls, APIFlow observations, and downstream API contract
  resolution remain enabled. The default keeps value flow enabled.

- 2026-07-31: Parser timing is returned as an ordered `ExtractionTiming` on every successful `ExtractionResult`, rather
  than mutating stage definitions or invoking codeindex callbacks. `basetypes` owns the stable stage IDs and DTOs,
  pipeline records them centrally, crashpool transports them, and codeindex aggregates them per Phase 1 and slow file.

- 2026-07-31: Stage configuration is injected by `tsmgr.Registry` while built-ins are registered, so every
  `ExtractPipeline` language receives the same immutable option set in both slim and full builds. Forest and MyBatis are
  not pipeline extractors and have no ValueFlow stage. Crashpool carries the options on each request and applies them to
  a per-request pipeline wrapper in the worker.
- 2026-08-03: Added `docs/shadow快照修复设计.md`. The design replaces the node/edge-only shadow drain markers with an
  explicit `shadowsnapshot` Source/Sink contract, repository-scoped atomic SQLite replacement, preservation of
  user-configured import bindings, post-commit index metadata, and parity/rollback tests covering all current sidecars.

## 2026-08-10 Shadow import binding persistence

- The SQLite cold-start Shadow path now drains parser and semantic import bindings from the in-memory graph into the
  disk store in deterministic order.
- Drain failures fail indexing, and repository eviction retains user_config bindings while removing derived rows.

## 2026-08-10 Resolver factory receiver inference

- Resolver now infers a receiver type from same-function `returns_to` bindings when parser call edges do not carry
  receiver metadata.
- The first external factory contract is Go `database/sql.Open -> DB`; its `QueryContext` method is normalized to
  `database/sql.DB.QueryContext`, matching the existing rule syntax after sink canonicalization.
- Inference requires a unique prior factory-bound local and does not alter parser edges or rule files; ambiguous locals
  remain unresolved.
- A lightweight receiver-only rebind pass runs after external-call synthesis so late materialized return bindings are
  available without repeating the full resolver.

## 2026-08-11 TypeScript canonical import target parsing

- TypeScript alias linking now reads unresolved import paths from the canonical `ToNode` ID through the shared
  `importlink.ParseImportTarget` helper, preferring `PkgName` and falling back to `Name`.
- Legacy string import targets are intentionally unsupported because current parser output is canonical and this project
  does not maintain old-version graph compatibility.
- Added table-driven regression coverage for canonical `.ts`, `.tsx`, `.js`, and `.jsx` alias targets. The fix only
  rewrites edges after a concrete file node is found, preserving unresolved edges when alias resolution is incomplete.

## 2026-08-11 separser route handler binding plan

- Added `separser/route_binding_implementation_plan.md` for the route binding redesign.
- The plan keeps regex extraction AST-independent, stores handler candidates separately, resolves local and global
  symbols in later stages, and derives `RouteToHandler` only from confirmed `Provides` relations.
- Unresolved handlers retain route contracts but must not fall back to the router registration function, preventing
  incorrect route-to-registration edges.
- The plan includes multi-handler handling, confidence levels, same-handler scan paths, unit tests, and real SQLite
  validation before broad framework rollout.
- Revised the plan to use canonical `UNRS` as the temporary `RouteToHandler` target. The existing resolver can rewrite
  unresolved `Edge.To` endpoints, but does not resolve `Edge.From`; therefore unresolved `Provides` edges must not use
  an UNRS source. After successful resolution, the real handler `Provides` edge is materialized and route-handler
  relations are deduplicated or re-derived.
- Clarified that parser-supported frameworks such as Gin remain parser-first. `separser` HTTP regex extraction is a
  fallback and enrichment source; both inputs are merged by Contract ID before handler binding.
- Implemented the first route binding stages: Gin route events now carry generic handler candidates, separser no longer
  falls back to the registration function when a Gin handler is unresolved, parser and regex provider facts merge by
  route location, and unresolved providers emit canonical `RouteToHandler` targets built with `ToNode`.
- The resolver now rewrites unresolved route-dispatch targets through the existing `Edge.To` resolution path and the
  contract resolver materializes the corresponding real handler `Provides` edge after resolution. This avoids attempting
  to resolve an unresolved `Edge.From`.

## 2026-08-11 Cross-language route binding rollout

- Parser route events from all currently implemented HTTP frameworks may carry `MetaRouteHandlers`; `fromParserEvents`
  resolves these candidates against callable nodes before creating route contracts.
- Parser-native `EdgeProvides` relations remain authoritative for Java Spring and are now included in the event-symbol
  index.
- Regex-only or handlerless routes keep their contract with an empty symbol until resolver data is available; no
  registration function is used as a false handler.
- Verified parser language packages, codeindex route synthesis/resolver tests, and the real SQLite rule-scan regression
  with `-vet=off` because the local Go cache has an intermittent vet/cache permission issue.

## 2026-08-11 Route binding correctness fixes

- Parser event symbols now prioritize explicit `EdgeProvides`; route events without a handler candidate no longer fall
  back to `EdgeEmits` registration functions.
- Multiple route handler candidates remain unresolved until resolver time, allowing one contract to materialize multiple
  `RouteToHandler`/`Provides` relations instead of silently selecting the first candidate.
- Route contract merging now unions handler metadata and merges same-file provider observations across line offsets.
  Conflicting provider symbols are cleared when handler candidates are available so resolver rebinding remains
  authoritative.
- Qualified handler matching now requires an exact qualified/type match or a unique short-name match. Unresolved route
  targets preserve the inferred contract language.
- Added tests for provider precedence, Ktor handlerless routes, multi-handler dispatch, qualified-name ambiguity,
  Laravel resource handlers, and the complete UNRS-to-resolved-provider flow.

## 2026-08-12 Graph edge reduction design

- Added `graph_edge_reduction_plan.md` to classify canonical fact edges, resolver-derived edges, and query-time
  projection edges.
- The design treats `EdgeExtends` and `EdgeImplements` as authoritative type relations; method dispatch uses a
  query-time `MethodDispatchIndex`.
- Route-handler, capability, field-access, reverse-test, and cross-repository projection edges are candidates for
  query-time indexes, but their consumers must be migrated before their writers or constants are removed.
- `EdgeValueFlow`, `EdgeArgOf`, and `EdgeReturnsTo` remain canonical because they carry source-to-sink propagation
  evidence and cannot be reconstructed safely from `EdgeCalls` alone.

## 2026-08-12: codeindex graphquery query engine

- Reused the existing context graph read ports instead of extending the storage interface.
- Added `graph/graphquery` as a read-only query layer with `GraphView` and `QueryEngine`.
- Route-handler is projected at query time from `EdgeProvides` into `EdgeRouteToHandler`; no derived edge is persisted.
- Interface and inheritance dispatch is projected at query time from `EdgeImplements`, `EdgeExtends`, and `EdgeMemberOf`
  relations.
- Added bounded forward, reverse, and bidirectional traversal. Reverse paths are normalized back to source-to-sink
  order.
- Added route, reverse-sink, bidirectional, and interface-dispatch tests using `graph_memory`.
- Derived relation projections remain opt-in through `Policy.IncludeRouteHandlers` and `Policy.IncludeMethodDispatch` to
  avoid changing existing raw graph traversal semantics.
- For the same source/sink pair, bidirectional queries retain one deterministic best path: shortest edge count first,
  lowest-edge confidence second, and node ID order as the final tie-breaker. Distinct endpoints remain independently
  reportable.
- Added an integration test proving `semantic/goanalysis` can enrich the existing cross-file fixture without gopls or
  SCIP, and `graphquery` can traverse `RunWithInterface -> Runner.Run -> ShellRunner.Run -> os/exec.Command`.
- Method dispatch projection now falls back from type-node IDs to type names and method `TypeName`, because parser and
  semantic enrichment can produce equivalent type nodes with different source-position IDs.
- Query traversal now keeps one deterministic best path per source/target pair, while multiple endpoint pairs remain
  independently searchable. Persisted and projected edges with the same logical endpoints and kind are deduplicated.
- Dispatch name fallback is scoped by language, repository, workspace, project, and package metadata before the final
  same-name fallback, reducing cross-package false positives.
- Added `Policy.ReturnMode`: `best_pairs` preserves one best path per endpoint pair, `shortest_pair` preserves one
  shortest path per endpoint pair, and `top_paths` enumerates multiple simple paths for forward, reverse, and
  source/sink queries. `MaxPaths`, `MaxDepth`, `MaxFanout`, and `MaxStates` bound the expanded search.

## 2026-08-12 Seed-based graph query resolution

- Added `graph/graphquery/SeedResolver` and three seed query entry points. The resolver accepts exact IDs/qualified
  names plus opt-in expressions such as `db.QueryContext` and returns ranked candidates without changing the graph.
- Import bindings are consumed through the optional `graph_store.ImportBindingReader`. Exact import paths outrank
  package-name fallback, and all fuzzy candidates remain scoped by language, repository, workspace, and project
  metadata.
- Canonical unresolved `ToNode` IDs are parsed with `basetypes.ParseUnifiedNodeID`. A contextual unresolved call can
  therefore resolve through its caller's import binding while preserving the original `UNRS` edge until a separate
  resolver rewrites it.
- Resolved caller call edges are treated as high-confidence evidence. Receiver type edges and `database/sql.Open -> DB`
  return bindings are used before same-project name fallback. Standard-library methods are rejected for an untyped local
  receiver without compatible SQL evidence.
- Forward and reverse graph traversal now use one visited set per root, so multiple source/sink seeds do not suppress
  paths that share an intermediate node. Seed paths expose the minimum of edge and endpoint confidence.
- Added hard-coded in-memory and SQLite tests covering exact qualified names, import aliases, typed receivers, local
  same-name rejection, canonical `UNRS`, cancellation, all three query directions, endpoint-pair preservation, return
  modes, and candidate/path limits.

## 2026-08-12 Query chain hydration and source rendering

- Added `graph/graphquery/RawVulnerabilityResult` so callers can retain raw source/sink candidates, path IDs, original
  edges, confidence, and traversal diagnostics through explicit result construction.
- Seed query results now also capture a `Nodes` map of original graph nodes for every path and endpoint node.
  `QueryResult.RawContext` provides the same capture for ordinary ID-based queries, allowing later hydration without
  rereading a changed graph.
- Added `PathHydrator`, `NodeSnapshot`, `VulnerabilityEndpoint`, `ChainHop`, and `VulnerabilityChain`. Resolved nodes
  are copied into stable metadata snapshots; missing canonical `UNRS` targets are parsed through
  `basetypes.ParseUnifiedNodeID` and remain visible as unresolved endpoints.
- Added the independent `SourceProvider` contract and root-constrained `FileSourceProvider`. Definition spans use node
  positions; call-site spans use edge source file and line. Missing files are represented in `SourceSnippet` instead of
  dropping the graph path, while context cancellation remains an error.
- Added pure text, Markdown, and JSON chain renderers. Rendering consumes hydrated chains only and never reads or
  mutates the graph.
- Added `chain_rendering_implementation_plan.md` with the final layered design, safety decisions, and test scope.

## 2026-08-12 Seed exact location filtering

- Extended `SeedQuery` with `ExactFilePath`, `ExactLine`, `ExactEndLine`, and `ExactSymbol` for strict source-location
  filtering without introducing a sink-specific query type.
- Preserved the existing `FilePath` and `Line` semantics for import binding lookup, receiver inference, and caller
  context. Exact filtering runs after semantic candidate resolution.
- With `ContextNodeID`, exact location fields match the caller's `EdgeCalls` source file and line. Without caller
  context, they match the candidate node definition.
- Canonical unresolved call targets are accepted when the resolved candidate corresponds to the unresolved target's
  method/name, so exact call-site filtering does not discard valid `UNRS` candidates.
- Added tests for exact call-site filtering, exact definition filtering, mismatched locations, and compatibility with
  legacy context-only fields.
- Fuzzy candidates are not truncated by `MaxCandidates` while exact location fields are active; filtering must run
  before the public result limit, otherwise a valid later candidate can be lost.

# 2026-08-13 candidate-scoped FullValueFlow API

- Created and switched to the `codeindex/refactor` branch for the scanengine integration.
- `IndexConfig.FullValueFlowCandidates` is the codeindex-facing API. The indexer converts these scoped graph IDs into
  parser-local IDs internally; callers do not import parser pipeline packages.
- `Indexer.NewRegistry` centralizes parser registry construction so higher layers use the codeindex indexing boundary.
- `extractFile` applies `ParserOptions` in the in-process path, matching crash-pool configuration behavior.
- Candidate-scoped upgrades are intentionally full repository re-indexes into a temporary database. This keeps the
  existing immutable query snapshot safe and avoids partial online graph mutation.
- 2026-08-13: Added a default-indexer regression test over `codeindex/testdata/go`. The test keeps semantic enrichment
  enabled, disables external LSP/SCIP and supplemental TSTypes providers, and verifies the built-in Go semantic path
  runs without diagnostics while the graph contains `cmd_exec.InterfaceImpl` to `iface.VulnRunner` through an
  `EdgeImplements` relation. The fixture's parser already emits this method-set relation, so the test does not require
  the existing edge's semantic-source metadata to be `go-typecheck`.

# 2026-08-13 valueflow review remediation

- Candidate-scoped FullValueFlow now clones existing parser options and only
  enables the value-flow stage and replaces its candidate list. Existing stage
  disables, enabled stages, and edge budgets are preserved.
- Parser-local candidate IDs continue to be derived inside codeindex, keeping
  parser option conversion behind the codeindex indexing boundary.

# 2026-08-13 on-demand FullValueFlow closure

- Candidate IDs are normalized from persisted graph nodes by removing only
  post-index `QualName`, `Language`, and `ArgCount` fields; parser context scope
  fields remain because the in-process parser receives the same scope.
- Candidate upgrades rebuild a temporary full-repository SQLite snapshot. The
  normal index pipeline therefore reruns resolver and Contracts after parsing;
  file-incremental indexing is intentionally out of scope.

# 2026-08-13 codeindex bug list cleanup

- Reworked `codeindex-bug.md` so the active list contains only the remaining
  Contract registry rebuild design trade-off (A6) and unsupported languages
  (F5).
- Classified B1 as a rejected expectation: Python package names are derived
  from directory structure because Python has no Go-style package declaration.
- Moved fixed items and quality gates B2-B8, A1-A5, A2/F1, A3/F2, and F3/F4
  into a compact history table. This keeps the original IDs traceable without
  presenting resolved work as current defects.
- Removed the stale 2026-07-20 test-count claim and the obsolete priority table;
  the document now records the current verification boundary instead of
  claiming that the full indexer suite passed.

# 2026-08-13 A6 registry read optimization

- `resolver/contracts.BuildRegistry` now obtains global contract candidates via
  `NodesByKind(KindContract)` and filters repository-scoped candidates before
  registry construction, avoiding an unfiltered global node read.
- Contract incoming edges are collected through the optional
  `GetInEdgesByNodeIDs` capability when the graph backend provides it. Existing
  `memstore.Store` implementations without that method retain the per-node
  fallback, so the resolver interface remains compatible.
- The optimization deliberately does not add registry caching or change
  provider/consumer matching semantics; those require graph mutation versioning
  and differential matching benchmarks before implementation.

# 2026-08-13 FullValueFlow verification

- `go test -race ./indexer ./resolver/...` passed serially, including the
  candidate-scoped indexer and Contracts/resolver packages.
- Full repository verification and large-project performance measurement remain
  pending.

# 2026-08-13 FullValueFlow budget propagation

- Candidate-scoped parser options now preserve candidate count, complexity, and
  loop-depth limits in addition to the existing value-flow edge limit.
- The codeindex boundary remains responsible for converting graph candidates
  to parser-local IDs; full-file incremental indexing is still out of scope.

# 2026-08-13 Context-aware graph reads

- `graph_memory.Graph` and `graph_sqlite.Store` now implement the optional
  `graph_store.ContextReader` capability for node and adjacency reads.
- Memory reads reuse the existing shard-safe APIs and check cancellation before
  and after the operation. SQLite reads use `QueryRowContext` and `QueryContext`
  directly, including chunked batch node reads.
- `GraphView.OutgoingContext` and `IncomingContext` preserve backend errors;
  legacy `Outgoing` and `Incoming` remain compatibility wrappers that return an
  empty result on error. This avoids changing the existing traversal result API
  while exposing a migration path for callers that need cancellation/error
  handling.

# 2026-08-13 Verification follow-up

- Updated the CLI performance-mode test to match the parser contract that the
  zero-value extraction options disable FullValueFlow; `--disable-value-flow`
  remains an explicit idempotent disable switch.
- Reproduced the model-controller timeout test five times successfully. The
  earlier failure was timing-sensitive and no production change was justified.
- The Go fixture quality budget now passes with zero `text_matched` edges.
- The rule-scan fixture still misses `unsafe/sqli.go`; this remains a tracked
  data-flow gap and its threshold was not weakened.

# 2026-08-13 structured external resolver closure

- Structured standard-library calls without an indexed provider now bypass
  name-only fallback and are materialized with `ast_inferred` provenance.
- Existing external call nodes receive the same normalization, and
  `returns_to` edges inherit the callsite provenance.
- Resolver convergence reruns after external-call synthesis and receiver
  rebinding; independent `ResolveAll` calls also perform final normalization.

# 2026-08-14 index phase timing boundaries

- CLI precontext layout scanning is now timed before the completed precontext is passed to the indexer. The indexer
  reports its remaining preparation work as `phase0_prepare`.
- Phase 1 file discovery and parsing now have separate progress events and elapsed measurements: `phase1_walk` and
  `phase1_parse`.

# 2026-08-14 default index concurrency

- Library and CLI worker defaults now use zero as the sentinel for `runtime.NumCPU()` through the existing shared
  worker-count resolver. Explicit worker values remain available through `--workers` and `IndexConfig.MaxWorkers`.

# 2026-08-14 indexing performance benchmark and shadow drain batching

- Repeated full-index measurements on the parser repository used workers 2, 4, 6, and 8, with two valid runs per
  setting. Every valid run produced 835 files, 43,435 nodes, and 149,143 edges. The observed average wall times were
  162.7s, 151.2s, 147.6s, and 157.2s respectively; workers=6 was the best setting on this
  four-physical-core/eight-logical-thread machine, while workers=8 increased CPU pressure and variance.
- The parser stage profile showed the largest improvement from deferring redundant FlowFactCache edge scans.
  BaseValueFlow aggregate CPU was about 238s at workers=4 after the change, versus about 478s in the prior baseline.
- SQLite shadow draining now supports bounded batches inside one transaction. Nodes and edges are still drained in
  100,000-item buffers, but the batch transaction commits only after both streams finish; import bindings commit
  afterward in their existing independent write path to avoid nested SQLite write transactions. Failure paths roll the
  shadow transaction back.
- Benchmark files are intentionally kept under `parser/.tmp` and are not part of the source contract. Results are
  environment-sensitive and should not be treated as universal worker defaults.

# 2026-08-14 SQLite QualName constraint correction

- The parser repository exposed a storage correctness issue that was hidden by comparing only `IndexResult` generated
  counts: `nodes_by_scoped_qual` was a UNIQUE index, while local variables, parameters, fields, and other symbols may
  share a `QualName` within one scope.
- SQLite `INSERT OR REPLACE` therefore removed distinct nodes on QualName conflicts. The index is now non-unique and
  remains available for scoped lookup; legacy global and scoped indexes are dropped and recreated when the store opens.
- Added a regression test for duplicate QualNames in the same workspace/repository/project/language scope. SQLite
  completion logs now report both generated counts and stored row counts so future benchmarks compare like with like.

# 2026-08-14 resolver result determinism

- Resolver candidate slices, directory fallbacks, same-callsite edges, relationship indexes, and graph-wide resolver
  edge snapshots now use stable ID-based ordering. Duplicate interface names therefore select the same target regardless
  of graph insertion order.
- Reusing one sorted edge snapshot per `ResolveAll` avoids repeated full-graph sorting while preserving deterministic
  duplicate-edge and synthetic-target processing.
- Repeated workers=8 full indexes produced identical node and edge ID sets (`45227` stored nodes and `149100` stored
  edges). The prior extra synthetic nodes were orphaned resolver artifacts caused by order-dependent processing.

# 2026-08-14 shadow drain observability

- `drain_shadow` now records node and edge batch counts, row counts, write time, SQLite commit time, and import-binding
  write time.
- The current strategy remains one SQLite transaction with 100,000-item memory buffers; the new breakdown distinguishes
  row insertion cost from final index/transaction commit cost before changing batch boundaries.
- A dynamic multi-value INSERT experiment was rejected: on the parser repository it increased drain time from 23.3s to
  75.7s, so the existing prepared-statement path is retained.

# 2026-08-14 shadow statement reuse

- Shadow load now binds the node and edge prepared statements once per SQLite
  transaction and reuses them across all drain batches. This removes repeated
  `Tx.Stmt` creation and close overhead without changing the single-transaction
  commit, rollback, WAL, or row-order behavior.

# 2026-08-14 verification continuation

- Codeindex SQLite, graphquery, indexer, resolver, and Contracts-related tests
  passed in serial mode and under `go test -race`.
- The real SQLite shadow batch benchmark ran 10,000, 50,000, and 100,000 row
  cases three times. Its benchmark entry includes in-memory database setup and
  teardown, so the results are recorded separately from drain-only timings.

# 2026-08-14 graphquery cross-file chain verification

- Added graphquery tests that build one resolved chain across three source files
  and execute it against both the in-memory graph and the real SQLite Reader.
- Added seed-query and ChainQueryService assertions so cross-file traversal is
  verified at both the raw path and hydrated chain API boundaries.
- Added a SQLite interface-dispatch test covering a caller file, interface
  method file, concrete implementation file, and sink file. The projected
  method dispatch projection is classified exclusively by `EdgeMethodDispatchTo`; it remains query-time only and no
  longer duplicates that state in Via.
- Added indexer end-to-end tests over the existing Go and Java cross-file
  fixtures. They index source files first, then use graphquery to assert real
  multi-file paths and edge source-file provenance. Java has two valid equal
  length paths, so its test uses `ReturnTopPaths` instead of assuming one
  shortest-path tie break.
- 2026-08-15: GraphQuery now treats `AllowedFamilies` as a query-only expansion to atomic `EdgeKind` values from
  `parser/basetypes`; `AllowedKinds` and family selectors form a union, while empty policy behavior remains unchanged.
  Persisted and projected edges share one filter path, and query paths retain relation context (family, provenance,
  source location, unresolved/speculative state, and projection source). Reverse traversal keeps original edge objects
  and TopPaths deduplicates by node plus atomic-edge sequence. Seed exact-location matching accepts explicit
  `SeedRelations` and defaults to `EdgeCalls`.
- 2026-08-15: GraphQuery uses the context graph read boundary; atomic kind/family/speculative/confidence filtering is
  implemented in `graph/graphquery` beside traversal and projection policy. The standalone `graph/edgequery` package and
  its duplicate API were removed, and CLI output now uses the unified GraphQuery filter path.
- 2026-08-16: Resolver now canonicalizes logical graph paths by replacing
  backslashes with `/` before indexing source files, imports, reachability,
  aliases, callsites, and type relations. MultiIndexer now parses repositories
  in parallel, enriches each graph after the parse barrier, and runs one shared
  resolver pass before repository semantic and contract enrichment, removing
  repeated resolver work while preserving the single-repository pipeline.

# 2026-08-17 multilanguage context baseline

- `precontext/projectindex` now uses repository-relative `RelRoot` as `ProjectID`, including `.` for a root project;
  nested same-name projects remain distinct.
- Added the internal `precontext/moduleindex` package. It resolves project-scoped module names and manifest dependencies
  without expanding the parser public `ParserContext` API.
- `precontext.Scan` builds the module index from the same `ProjectIndex` used by `parserctx.Build` and
  `indexer.applyIdentityScope`.
- Indexer scope rewriting now treats the current project as authoritative for local nodes, local edges, and unresolved
  local targets. `validateScopedBeforeAddBatch` is enabled at the production write boundary; `edge.From` endpoints
  outside the current parse batch remain valid when their own scope is not locally materialized.
- `ModuleName` is now module identity only; parser and contract enrichment no longer use it as a `PkgName` fallback.
  `SourceFacts` is not introduced.

# 2026-08-17 context contract and manifest completion

- `precontext/moduleindex.Module` now exposes package aliases derived from manifest specs; Composer and Gradle
  dependencies are scanned per project alongside existing ecosystems.
- Repository index metadata stores the reserved `__codeindex_context_contract` marker in `AnalysisContractSnapshot`;
  stale or missing markers trigger a full repository replacement through the scoped shadow transaction.
- Index results report whether a context-contract rebuild occurred and count parser scope repairs performed at the graph
  boundary.

# 2026-08-17 atomic context rebuild and validation completion

- Context-contract invalidation no longer evicts a repository before parsing. SQLite uses `ScopedShadowLoadCapable` to
  clear generated repository rows and stage nodes, edges, and generated import bindings in one replacement transaction;
  abort leaves the previous graph intact.
- `EvictRepo` now clears generated sidecars (`file_mtimes`, constant values, ref facts, enrichment tables, and index
  state) while retaining user-configured import bindings.
- Indexer scope normalization canonicalizes node, edge, and constant-fact paths with `/`; module-index and
  parser-context tests cover eight manifest/language combinations and preserve the actual TypeScript file language when
  the module manifest is JavaScript.
- `applyIdentityScope` remains intentionally retained as the final compatibility and validation boundary. Removal
  requires a complete language scope matrix and production repair metrics, not only successful parser unit tests.
- Shadow replacement now stages file mtimes and `RepoIndexState` together with graph rows and generated import bindings;
  the SQLite transaction is the single commit boundary for a full repository snapshot.
- `AnalysisContractSnapshot` now records a reserved context contract plus explicit per-language extractor revisions.
  Bump the corresponding language revision whenever extractor output identity semantics change.
- Ruby `Gemfile` and Elixir `mix.exs` are now scanned for module names and dependency specs. Unsupported backends must
  implement the scoped shadow contracts before they can replace a persisted repository safely.

## 2026-08-17 call-path evidence tracer

`tools/query.TraceCallPath` now delegates traversal to the backend-neutral
`graph/graphquery.CallPathTracer`. The tracer performs bounded bidirectional
call traversal, preserves deterministic shortest paths, and reports filtered,
external, missing-node, depth, budget, and path-limit gaps. A gap is
incomplete evidence rather than an unreachable or safe conclusion.

## 2026-08-17 bounded evidence consumption and context boundary

- `mgsast/auditflow/scan` maps `ChainGap` values into durable boundary evidence
  and review reasons instead of dropping bounded-query uncertainty before the
  report/SARIF projection.
- Route, dispatch, and speculative relation policies now have regression
  coverage. `graph_store.RequireContextReader` is the explicit migration
  boundary for production query adapters; legacy Readers are rejected rather
  than silently queried synchronously.

## Context query boundary

- 生产 graphquery 入口现在要求 `graph_store.ContextQueryReader`，不再把同步读对象静默降级为 context 查询。
- `ContextQueryReader` 覆盖节点、邻接、全图快照和统计读取；Memory 与 SQLite 均提供 context-aware 实现，SQLite 使用
  `QueryContext`/`QueryRowContext`。
- 路由、分派投影和 SeedResolver 在 V2 路径中传播取消并返回后端错误；旧 `NewQueryEngine`、同步 Reader 及无错误投影包装器已删除。
- `NewDefaultContextQueryEngineWithContext` 将投影构造纳入请求生命周期；`QueryRelations` 和 mgsast codeindexquery
  已切换到该入口，避免大图投影构造脱离超时控制。
- `ContextQueryReader` 拆分为节点、边、快照、统计及组合端口，组件按最小能力依赖；MethodDispatchProjector 的复用仍由
  composition root 按 context reader 租约管理，未引入可能导致索引陈旧的全局缓存。

## 2026-08-17 call-path contract completion

- Replaced the legacy call-path tracer constructor with an explicit `GraphView`
  tracer and a default route/dispatch composition root. `TraceCallPath` now
  uses the same query-time projection boundary as graphquery.
- Call-path policy now supports allowed edge kinds, route/method dispatch projection,
  minimum resolution tier, and optional evidence edges. References and matches
  remain Gap evidence rather than traversal hops.
- Gap results preserve breakpoint/target IDs, dispatch reasons, candidate IDs,
  provenance, evidence edges, and nullable `lower_bound`. MCP node-resolution
  misses now return normal evidence gaps; empty queries remain errors.
- Scanned-edge accounting includes every inspected adjacency row, including
  rows rejected by the call-path policy. Memory, SQLite, projection, MCP
  schema, and JSON contract tests cover the new semantics.

## 2026-08-17 call-path acceptance closure

- Scan-budget gaps now carry the current bidirectional frontier lower bound.
- Method dispatch projection is always enabled for call-path queries and is no longer
  configurable at the MCP boundary.
- Added the complete call-path Gap matrix, route projection coverage, default
  dispatch tests, memory/SQLite result parity, and unidirectional/bidirectional
  plus backend benchmarks.
- Transport tests now exercise real HTTP and JSON-RPC `trace_call_path` calls,
  including explicit dispatch disabling and nullable Gap bounds.
- Benchmark coverage includes long chains, high fan-out reachable/unreachable
  graphs, unbalanced frontiers, and both Memory and SQLite backends. The results
  are diagnostic baselines rather than enforced speed claims; unbalanced graphs
  currently expose extra reverse-side scanning for future algorithm tuning.

## 2026-08-17 call-path traversal tuning

- GraphView evidence de-duplication now preserves distinct edge provenance and
  location instead of collapsing edges solely by `from/to/kind`.
- Bidirectional expansion selects the side with lower measured adjacency work;
  this avoids expanding a large target-side frontier when the source side is
  demonstrably cheaper.
- Call-path layers use batch adjacency reads and batch candidate-node hydration,
  with a single-node fast path for narrow frontiers.
- MCP services cache the dispatch projector by `EdgeIdentityRevisionsContext`
  and rebuild it only after graph identity changes.
- Scan-count baselines are executable tests for chain, high-fanout,
  unreachable, and unbalanced-frontier shapes. Repeated timing comparisons can
  be generated with `go test ./graph/graphquery ./tools/query -run '^$' -bench 'CallPath' -benchmem -count=10` and
  compared with `benchstat`.

## 2026-08-17 unified tools service entrypoints

- Moved the transport-independent query contracts and query service from
  The query implementation now lives under `tools/contract` and `tools/query`; `mcp` only contains transport adapters.
- Added the bounded `tools/file` service and structured file/graph contracts;
  MCP registration now calls the same query service as direct Go callers.
- `mgsast` now uses an in-process `CodeIndexPort` adapter and no longer embeds
  an HTTP/MCP client or a duplicate raw-search backend.
- JSON-RPC and HTTP both propagate their request context into the shared
  registry; MCP remains an external protocol entrypoint only.

## 2026-08-17 search pipeline enhancement

- Extended `tools/search_code` with bounded deterministic vocabulary expansion,
  repository-aware structured filtering, and rank-fusion across exact,
  keyword, graph, and optional text-search channels.
- Added a versioned SQLite FTS5 symbol index with insert/update/delete
  triggers, rebuild-on-version-change, repository/language/kind filters, and
  strict read-only validation of the current search-index schema.
- Added a fixed audit-query evaluation set covering authentication, command
  execution, file writes, and database queries; the labels are test fixtures
  only and are not part of the search result contract.

## 2026-08-17 search quality and lifecycle hardening

- Added an explicit `SearchIndexCapability` probe. SQLite status now reports
  `symbol_search` only when `node_search_fts` exists; read-only opening rejects
  databases without the current search-index schema.
- Expanded deterministic vocabulary coverage for authentication, authorization,
  command execution, file operations, traversal, injection, SSRF, secrets, and
  common Chinese security terms.
- Converted the audit evaluation test into measurable Recall@1, Recall@5, MRR,
  average latency, maximum latency, and average result-count metrics.

## 2026-08-19 Multi-ecosystem module index

- A physical Project keeps one Module per ecosystem; `ProjectID` remains directory-derived and does not split for
  multiple manifests.
- Parser context selects a Module from the current file language. With an active ModuleIndex, an unmatched ecosystem
  gets empty module metadata instead of global fallback data.
- Dependencies are parsed only from the selected manifest so ignored same-ecosystem manifests cannot leak dependencies.
- When multiple recognized manifests map to the same ecosystem, the first filename returned by `os.ReadDir` is retained;
  later manifests are ignored and their dependencies are not merged.
- `pyproject.toml` and `setup.py` can create Python modules. `requirements.txt` only supplements dependencies after a
  Python module exists.
- Project modules store Ecosystem rather than Language. ParserContext language always comes from the current source
  file.
- 2026-08-19: Route framework fallback and dispatch resolution were completed. `separser` keeps only bounded,
  single-file Go fallback evidence: imported framework plus a locally proven receiver within the enclosing function
  scope; broad whole-file Gin/Echo/Chi/Fiber guessing was removed. Fallback routes are marked as candidates, do not emit
  authoritative Provides edges, and preserve explicit local handler metadata for later resolver binding.
  Parser-confirmed router context skips legacy prefix joining. Multiple route providers now remain candidate IDs and
  produce ambiguity diagnostics instead of last-write-wins binding.
- 2026-08-19: Re-aligned route analysis around the parser/separser/resolver/synthesis boundary. Go AST RouterFacts
  remain authoritative single-file facts; separser fallback evidence is bounded to the current function and exact
  framework module imports; resolver upgrades a candidate only after unique handler binding; synthesis ranks resolved
  parser facts above unclassified fallback facts.
- 2026-08-19: P2 framework work is explicitly sample-driven: add a hard-coded minimized real-project or audit regression
  first, define expected Contract/diagnostics/edges, then implement only the smallest missing capability and retain the
  case as a regression test.
- 2026-08-19: Added sample-driven cross-file route propagation for Fastify autoload, Express Router mounts, FastAPI
  `include_router`, and Flask `register_blueprint`; parser emits local RouterFacts and resolver applies bounded
  cross-file prefixes. Dynamic loading and complex alias propagation remain unresolved by design.

## 2026-08-20 unified scope and ProjectID contract

- Introduced canonical `RepoPrefix` and compact `ScopeID` derived from
  `WorkspaceID`, `RepoPrefix`, and normalized repository-relative `ProjectID`.
- Phase0, ParserContext, parser Node/ToNode IDs, indexer repair, graph Memory/
  SQLite storage, project-scope summaries, and ScopeRegistry now carry the
  same identity tuple. New node IDs encode the compact ScopeID; readable scope
  fields remain result metadata and are not treated as identity keys.
- SQLite nodes and auxiliary sidecars now persist repository/workspace scope
  fields; query, CLI, graph-query, and tool contracts expose exact scope
  filters. Unscoped import-binding contracts and old Gob/SQLite formats are
  rejected; callers must use the scoped APIs and rebuild old databases.
- ModuleIndex remains the authority for matched file ecosystems. An unmatched
  ecosystem produces empty ModuleName and Dependencies instead of inheriting
  another ecosystem's module data.
- Memory and SQLite reject unknown or conflicting scoped node writes. Resolver
  synthetic nodes hydrate their complete scope from ScopeRegistry or the source
  node, and indexer scoped wrappers delegate the registry contract.

## 2026-08-20 RepoPrefix path-qualified identity

- The final externally visible `RepoPrefix` is generated as `escapedLogicalName|escapedWorkspaceRelativeRealpath`.
- The realpath is normalized with absolute resolution, symlink evaluation, slash normalization, and Windows case
  normalization before it is made relative to the workspace root.
- The composite value is generated at precontext discovery time and then flows unchanged through ScopeID, NodeID, graph
  storage, queries, CLI output, and repository cleanup. No separate path field or RepositoryID is introduced.
- A repository move changes the composite RepoPrefix and therefore creates a new scope; callers must rebuild the moved
  repository index. Existing database formats are intentionally not migrated or kept compatible.
- `%` and `|` are escaped in both components so the pipe remains an unambiguous display separator even for unusual
  explicit names or POSIX paths.

## 2026-08-20 multi-language low-value call filtering

- Embedded YAML rules are loaded once with strict schema validation and indexed by exact language/package/symbol tuples;
  local file-backed targets are excluded.
- Filtering is intercepted before external or builtin target materialization, including the resolver's early builtin
  path, so filtered calls do not create synthetic nodes.
- Exact edge deletion uses `EdgeKey` through a shared mutation API. Related `EdgeArgOf` and evidence-backed
  `EdgeReturnsTo` edges are removed only when their callsite and callee evidence match; ambiguous cleanup is counted and
  skipped.
- The pipeline aggregates per-rule filtering statistics while preserving the existing resolver pass interfaces for
  direct callers.
- Builtin matching now rejects file-backed targets and never infers a package when a non-empty package hint disagrees;
  the standalone Go builtin attribution pass uses the same filter before rewriting calls.
- Ambiguous same-callsite argument edges remain in the graph and increment `CleanupSkipped`; pipeline runs emit one
  aggregated English debug log for non-zero filtering.
- Cross-repository call candidates reuse the resolver's `ArityRange` intersection filter before repository/workspace
  selection, so known-incompatible overloads cannot be selected while candidates with missing arity metadata remain
  eligible.

## 2026-08-20 Windows temporary-root repository discovery

- Windows sandboxes may deny `filepath.EvalSymlinks` for otherwise readable test temporary directories.
- `canonicalRepoPath` now falls back to the normalized absolute path only for permission errors; missing or invalid
  paths still fail normally.
- `Indexer.IndexCtx` now preserves precontext layout errors when repository discovery returns an empty layout instead of
  hiding them behind a generic message.
- Existing single-file and no-manifest repository tests remain the regression coverage for this behavior.

## 2026-08-21 same-file contract matching regression

- The graph-reduction commit `505fe2e` changed `separser/synthesis/commit.go` to deduplicate synthesized contract nodes
  with `hasContractNode(result.Nodes, node.ID)`.
- This is incorrect for provider and consumer instances that share one canonical contract ID, such as `http::GET::/api`.
  Their roles are different even when the protocol, method, and path are identical.
- When provider and consumer declarations are in the same source file, they share one `ExtractionResult`; the second
  `KindContract` node is dropped, so graph-wide registry reconstruction cannot produce a provider-consumer pair or a
  `matches` edge.
- The existing cross-file contract test did not expose the defect because each file has an independent
  `ExtractionResult`.
- The dbgen regression `TestGenerateWithCandidatesRebuildsResolverAndContracts` reproduces the issue deterministically.
  Candidate value-flow upgrade succeeds, while the base and upgraded graphs both contain zero `matches` edges. Disabling
  SQLite shadow loading does not change the result.
- The follow-up fix must make the graph node identity instance-specific (for example, distinguish role and source
  location) while retaining the canonical contract ID in `MetaContractID` for matching. Add a same-file
  provider/consumer regression test before changing the implementation.

## 2026-08-21 edge schema cleanup

- `Edge.Alias` is now persisted as an identity-bearing import/re-export attribute. SQLite keys and all edge-key mutation
  paths include `alias`; aliases on other edge kinds are normalized away.
- `ConfidenceLabel` is no longer stored on graph edges or in SQLite. CLI/report DTOs derive the display label with
  `basetypes.ConfidenceLabelFor` at the output boundary.
- Parser nodes keep repository/workspace/project/scope identity only in structured fields. Edge metadata retains scope
  keys because edges do not have equivalent promoted fields; node scope validation and rewrite no longer depend on
  duplicate node metadata.

## 2026-08-21 embedded composition method-set resolution

- Go embedded struct and interface composition is marked with `composition_kind=embedded` and `promotes_methods=true`;
  ordinary composition remains data composition and does not participate in method promotion.
- Resolver method-set traversal is scope/package aware. It keeps method promotion separate from nominal inheritance and
  refuses to guess when same-depth promoted candidates are ambiguous.
- Callsite deduplication merges `Vias`, origin, confidence, and missing metadata before removing duplicate edges, so
  graph reduction does not discard resolver evidence.
- Added parser-to-SQLite-to-resolver coverage for a Go embedded method call and repeated-callsite evidence merging. No
  schema change is required.

## 2026-08-21 Go standard-library receiver materialization

- Replaced the removed parser-side receiver normalization with resolver-side materialization constrained by an explicit
  Go standard-library receiver catalog.
- Exact import paths are recovered from parser import metadata or same-file import edges; receiver package/type/method
  name matching alone never creates a standard-library target.
- `net/http.ResponseWriter.Write` now materializes a `ToNode`-derived method node with `PkgName`, `TypeName`, `Method`,
  `QualName`, `ArgCount`, and `SourceStd` provenance.
- Receiver retargeting uses `RetargetEdge`; resolver batches the resulting `EdgeReindex` values into one
  `ReindexEdgesContext` call and avoids duplicate reindexing.
- Added resolver and full indexer regression coverage for the `ResponseWriter.Write` path.

## 2026-08-21 shared standard-library API metadata

- Resolver and graphquery now use the exact standard-library symbol directory in `parser/langmeta/stdlib`; package-path
  classification alone is no longer used to materialize a receiver method.
- `database/sql.Open` factory inference and `net/http.ResponseWriter` receiver materialization query the shared
  directory, then generate IDs through `basetypes.ToNode`.
- The resolver retains atomic `RetargetEdge + ReindexEdgesContext` updates for materialized targets.
- Go wildcard builtin entries such as `*.Write` and the pseudo-builtin `ResponseWriter` were removed; they are external
  API metadata, not language builtins.
- Standard-library metadata is split into `Function`, `Factory`, and `Method` records with immutable exact-match
  indexes; duplicate keys fail during package initialization.
- Import-alias resolution now preserves the parser's `Function` versus `Method` target kind in every alias/file/path
  branch, preventing a package-qualified function from binding to a same-name receiver method.

## 2026-08-22 exact incremental invalidation and cross-language bindings

- Memory and SQLite now provide one batch file-invalidation transaction that removes nodes, touching edges, generated
  import bindings, sidecars, ref facts, file mtimes, and repository freshness together; `user_config` bindings are
  retained and the projection revision advances once.
- `ExpandIncrementalDependentsContext` computes transitive reverse dependencies from exact relative/module imports only.
  Basename and similarity matching are not used.
- SQLite unresolved-edge enumeration now selects non-materialized targets and delegates unresolved classification to
  `repoutils`, so storage no longer embeds the `UNRS::` ID format.
- Java, Kotlin, Rust, and PHP parsers now emit structured `ImportBindingFact` records. Their import edges and facts use
  the same exact path/name metadata, preventing resolver fallback from reconstructing bindings from display text.
- `Indexer.ReindexFilesContext` now clones the published graph, invalidates and reparses the exact dependent closure in
  staging, runs Phase 2/3 there, then publishes only the completed snapshot. Memory replaces the existing graph object
  state atomically; SQLite uses the rollbackable scoped shadow transaction and preserves user-configured bindings.
- Deleted files are removed from staging without being treated as parse failures. Any hard parse, resolver, staging, or
  publication error returns before the published graph is changed.
- The SQLite shadow path republishes the repository graph and generated bindings plus the complete current file-mtime
  ledger. A future sidecar-specific incremental policy may narrow the replacement scope further; it is not silently
  assumed here.

## 2026-08-23 unified OriginScore and removed graph Tier compatibility

- Parser removed `ResolutionTier`, `OriginToTier`, `MeetsMinTier`, and the legacy confidence-label API.
  `OriginScore(origin)` is now the only graph-origin-to-score mapping.
- Codeindex query, dataflow, CLI output, Memory, SQLite, and test reports no longer expose or consume graph `Tier`/
  `ConfidenceLabel`; query-time edge confidence is derived directly from `Origin`.
- Mgsast graph paths now retain `MinOrigin` instead of `MinTier`. Graph projection confidence is derived from
  `OriginScore`; audit finding confidence remains a separate vulnerability-domain score.
- Mgsast path aggregation now uses the minimum `OriginScore` across non-nil edges. The former edge-confidence read path,
  geometric mean, length penalty, and configurable weighting were removed.
- No historical graph migration or compatibility parser was added. Existing old outputs/databases must be regenerated
  under the current graph contract.

## 2026-08-23 removal of receiver and ID compatibility fallbacks

- Canonical `NODE::` and `UNRS::` IDs are validated at scoped graph write boundaries; malformed canonical IDs are
  rejected. Non-ToNode application/test IDs remain opaque identifiers, not historical ToNode formats, and no database
  migration or ID backfill is performed.
- Receiver matching no longer upgrades an identity-less unique candidate to `OriginASTResolved`. A unique structured
  weak candidate may be materialized with `OriginASTInferred`; ambiguous or identity-free evidence remains a candidate
  boundary.
- Standard-library receiver materialization now loads the caller node when the resolver snapshot does not contain it. A
  scoped graph without caller scope no longer receives a scope-less synthetic external node; the edge remains
  unresolved/candidate evidence.
- Audit call-path expansion records a `candidate_budget` gap and `QueryStats.CandidateBranches` when candidate IDs are
  capped, while continuing the materialized branches. Persisted unresolved targets and edge indexes are unchanged.

## 2026-08-23 single-pass reachable-sink traversal

- Added `graphquery.CallPathTracer.TraceToTargets`, which performs one bounded forward traversal from an entry for a set
  of sink IDs and shares `MaxDepth`, `MaxStates`, `MaxCandidateBranches`, and `ScanBudget` across all targets.
- The traversal records confirmed paths, candidate-propagated potential paths, and unresolved boundary evidence in one
  result. It continues through an already matched intermediate sink so downstream sinks remain discoverable.
- `tools/query.FindReachableSinks` now consumes that result instead of tracing every sink separately and tracing every
  unresolved boundary prefix again. Persisted unresolved `Edge.To` values remain unchanged.
- Audit sink queries default to the three query states (`confirmed`, `potential`, `unresolved`); an explicit state
  filter still narrows traversal. Candidate paths are query-time projections and never become confirmed graph edges.
- Added Memory-backed graphquery/query regression coverage and ran the SQLite-related codeindex query tests. Full
  codeindex validation remains subject to the previously known external SCIP TypeScript fixture dependency.

## 2026-08-23 ImportBinding projection invalidation

- ImportBinding writes are part of the graph query projection even when they do not create or delete an edge
  immediately. Memory and SQLite now advance `ProjectionRevisionContext` after replace, delete, and upsert operations.
- This closes the stale-cache window where an import alias or re-export binding changed while the query service retained
  an engine built from the previous projection revision.
- File invalidation still removes generated bindings while retaining `user_config` rows; candidate evidence is
  edge-owned, so removing the affected edge also removes its candidate evidence in both backends.
- Added backend parity tests for replace, upsert, and delete revision changes. The focused Memory/SQLite/Indexer suite
  passed; the two known JavaScript/TypeScript SCIP fixture tests remain external-environment failures.

## 2026-08-23 C-family structured import facts

- C and C++ include extractors now emit explicit `ImportBindingFact` records with `side_effect` binding kind, so header
  dependencies do not depend on the edge-to-fact fallback.
- C# using directives, aliases, and static/global forms now emit explicit import path, local name, and imported symbol
  facts. Alias resolution remains exact and does not infer from similar names or paths.
- The Import edges remain unresolved until a concrete file/symbol target is established; structured facts provide
  dependency and resolver evidence without upgrading uncertain relations.
- All currently supported ordinary imports now emit explicit parser facts, including Go package imports. The old
  edge-metadata/ToNode fallback was removed; missing facts are no longer reconstructed from display text.
- Parser language/pipeline tests passed 1,617 cases; the codeindex cross-language/import/resolver/incremental focus
  passed 157 cases.

## 2026-08-22 resolver re-exports, catalog expansion, and boundary audit

- JavaScript/TypeScript named re-exports now preserve both exported alias and imported symbol in structured edge
  metadata. Resolver traversal follows only exact relative module files, supported extensions, and unique directory
  indexes; extension ambiguity and re-export cycles remain unresolved.
- The shared standard-library catalog now covers additional process, shell, network, runtime, and command-builder APIs
  across Go, Python, Java/Kotlin, JavaScript/TypeScript, PHP, and Rust, with explicit argument-count ranges.
- Incremental reverse-dependency expansion now pushes workspace/repository scope into node queries instead of cloning
  unrelated package nodes for dependency discovery.
- Call-path queries retain unresolved calls as potential boundaries and cap boundary confidence; they do not materialize
  a fake unknown node or infer callee internals. Reachable-sink queries continue to return the boundary edge as a
  potential sink with its import metadata.
- SQLite opening now reports `rebuild required` for missing contract tables, in addition to existing column,
  identity-version, and search-index contract checks. Old database formats are rejected rather than migrated.

## 2026-08-22 re-export ambiguity and incremental publication hardening

- Re-export resolution now collects all exact candidates and confirms a target only when exactly one node remains.
  Multiple source modules, extension ambiguity, and cycles stay unresolved.
- Local re-export traversal accepts only relative module paths; bare package names are not treated as local files by
  path similarity.
- TypeScript/JavaScript namespace re-exports retain the exported namespace alias and `*` imported marker, but are not
  falsely materialized as an ordinary callable symbol.
- Incremental resolution reports are built from the completed staging graph before publication, so report errors cannot
  be returned after the graph has already been published.
- Sidecar merge semantics intentionally distinguish graph dependency closure from user-changed files: dependent files
  are re-parsed for graph correctness, while unchanged dependent-file sidecars remain preserved.

## 2026-08-23 unified analysis contract revision

- Added `analysiscontract.Revision` as the single cache identity for graph analysis. It combines graph
  `ProjectionRevision` with parser contract, extractor, import semantics, resolver rule, standard-library catalog, and
  external API catalog revisions.
- Moved the persisted index contract snapshot and stale check to the same version source. This removes duplicated
  indexer-only version constants while preserving the current snapshot field names and rejecting stale contracts rather
  than migrating them.
- `tools/query.Service` and `graphquery.MethodDispatchProjector` now compare the complete revision before reusing a
  query/projection engine. `MethodDispatchProjector.Revision()` remains only a projection diagnostic accessor; it is not
  the cache decision.
- mgsast's CodeIndex adapter creates a query session per context read session and does not retain a cross-session
  projection cache. No redundant mgsast cache layer was added; the adapter inherits codeindex's unified revision
  boundary.
- Added unit coverage for revision input sensitivity and contract snapshot round trips. The focused codeindex test run
  passed except for the pre-existing JavaScript/TypeScript SCIP fixture failures in indexer tests.

## 2026-08-24 low-confidence Origin contract

- Added `OriginASTInferredFallback=0.35` for AST-structured edges whose target remains unresolved. Dynamic/reflective
  synthetic edges use `OriginSpeculative=0.2`; `OriginASTInferred=0.7` is no longer used for this low-confidence
  fallback.
- Removed provider-name heuristics from `OriginForEdgeEvidence`. `semantic_source` remains provider provenance only;
  semantic providers must persist an authoritative `Origin` explicitly.
- Unresolved parser edges and resolver-generated synthetic edges carry `OriginSpeculative` and a non-empty
  `resolver_reason`. Exact retargeting promotes a resolved fallback to
  `OriginASTInferred`.
- Added `ResolverReasonSpeculativeDispatch` for resolver-created dynamic dispatch candidates. Candidate evidence remains
  metadata and does not upgrade Origin by itself.

## 2026-08-24 query provenance and quality report

- `graphquery.Path` and `CallPath` now expose per-edge `RelationContext`, including Origin, derived confidence, semantic
  provider provenance, and resolver reason.
- Query-time candidate branches remain `StatePotential` and carry a transient branch marker; persisted unresolved edges
  are not retargeted or upgraded.
- `ResolutionReport` now aggregates speculative relations, resolver reasons, and low-confidence metadata violations in
  addition to Origin and confidence bands.
- Remaining product work is limited to calibration against labelled hit/false-positive/miss data; no score change is
  justified without that evidence.

## 2026-08-24 tool API provenance projection

- Extended `tools/contract.EdgeInfo` and all query-tool edge projections with `semantic_source`, `resolver_reason`, and
  `speculative` so HTTP/JSON-RPC consumers receive the same evidence contract as graphquery.
- The repository has no separate UI projection layer; downstream UI clients consume these public tool fields.

## 2026-08-24 Origin calibration and quality gates

- Added `qualitybaseline.EvaluateOriginCalibration` for labelled Origin TP/FP/FN, precision, recall, and calibration
  error. It is analysis-only and never mutates `OriginScore`.
- Added configurable `resolver.QualityThresholds` gates for resolution rate, speculative rate, and low-confidence
  metadata violations.
- CLI JSON now includes resolution aggregates and per-edge Origin score, semantic source, resolver reason, and
  speculative marker.
- Unified data-flow and call-path confidence aggregation to the minimum `OriginScore` on the path. Algorithmic pruning
  penalties remain separate from Origin quality.
- The quality gate now validates low-confidence metadata before counting unresolved boundaries; multi-language delta,
  resolver, pipeline, graphquery, dataflow, parser basetypes, and semantic focused tests passed.

## 2026-08-24 labelled Origin baseline

- Added the versioned `qualitybaseline/origin_labels.json` dataset with 11 reviewed, deterministic relation labels from
  Go, Java, Python, and Kotlin cross-file fixtures.
- Each sample records language, edge kind, resolver reason, Origin, expected relation presence, and observed relation
  presence. Negative candidates and unresolved target misses are retained instead of being discarded.
- Added strict dataset loading and validation, embedded baseline loading, and grouped evaluation by Origin, language,
  edge kind, and resolver reason.
- Added `cmd/origin-calibration`; running `go run ./cmd/origin-calibration` emits the machine-readable TP/FP/FN,
  precision, recall, and calibration report.
- Current baseline result is 11 samples, 7 expected relations, 5 observed relations, precision 1.0, recall 0.7143, with
  two unresolved-target false negatives. This is evidence for follow-up investigation, not a score change.

## 2026-08-24 chain correctness evaluation

- Added `qualitybaseline.ChainLabel` and `EvaluateChainCalibration` to separate chain existence accuracy from per-hop
  target accuracy.
- Added `ChainHopsFromCallPath` so generated `graphquery.CallPath` results can be evaluated without rebuilding or
  rewriting edge evidence.
- Added `ValidateGraphInvariants` and its context-aware snapshot wrapper for endpoint, edge-kind, Origin, unresolved
  reason, and low-confidence metadata contracts.
- Added fixture tests for exact paths, wrong targets, false positives, missed chains, provenance violations, and
  unresolved boundaries.
- This phase is intentionally local and report-only; no CI/CD gate or automatic merge blocking is enabled.

## 2026-08-24 strict scoped persisted-node validation

- Added `graph_store.ValidatePersistedNode` as the persistence-boundary validator. It validates all identity fields
  represented by `Node` against the existing `ToNode` contract, preserves canonical ToNode extension fields not
  represented by `Node`, rejects opaque and `UNRS::` node IDs, and reports scope or field mismatches without generating
  IDs.
- Memory, SQLite, and SQLite shadow batch writes invoke the validator after scoped mode starts. Unscoped temporary
  fixtures may still use opaque IDs; scoped production nodes must use canonical resolved `NODE::` IDs.
- Updated scoped storage fixtures to use canonical IDs and kept repository/conformance fixtures explicitly unscoped
  where they test repository indexing rather than scope identity.
- No `CanonicalNodeID` generator, workspace-root `pkgws::` migration, database migration, or historical ID backfill was
  added. Existing databases require rebuild under the current identity contract.

## 2026-08-24 persisted-node compatibility repair

- `scopedWriter` now only injects scope and generates an ID when one is missing; it does not force existing method IDs
  through `Node.InitID()` or infer fields from metadata.
- `ValidatePersistedNode` treats fields explicitly encoded in an ID as authoritative, while allowing legacy IDs to omit
  optional `Node`-representable extensions. Method-only `ToNode.Method` IDs remain equivalent to a method node's `Name`.
- `UNRS` pseudo file paths are removed at parser-owned builtin/std and external synthetic-node producers. Shadow
  persistence repairs only fields already expressed by the ID.
- External, builtin, standard-library, and module synthetic nodes now populate the representable identity fields needed
  by persistence. No P3 production algorithm or database migration was added.
- Added `basetypes.RescopeToNodeID` and `ToNode.SymbolName` as shared guardrails. Scope rewriting now preserves
  ToNode-only extensions, while resolver name precedence remains unchanged outside persistence/callfilter paths.
- Early indexer scope repair preserves IDs containing `Method`, `ImportType`, `Alias`, or `Version`; ordinary nodes
  retain the existing `Node.InitID` behavior for compatibility.

## 2026-08-24 graphquery fixture and WorkspaceRoot acceptance cleanup

- Scoped graphquery fixtures now recompute `Node.ID` with `Node.InitID()` and update dependent edge/query IDs; unscoped
  query-only fixtures retain opaque IDs explicitly.
- Kept `WorkspaceRootNodeID` as a modulelink intermediate identifier because `indexer.scopedWriter` normalizes it before
  persistence; added a regression test for the persisted canonical ID.
- The remaining acceptance scope is test execution (`go test ./graph/...`, vet, and optional race); no P3 production
  algorithm or database migration is added.
- Adjusted module and external synthetic nodes to populate the Node fields that are representable in the existing ToNode
  contract; the validator intentionally ignores ToNode extension fields not represented by `basetypes.Node`.
- Full-repository tests still expose legacy scoped opaque fixtures outside `graphquery`; those fixtures are recorded as
  follow-up rather than weakening the scoped persistence gate.

## 2026-08-24 strict identity decision and final implementation

- The project is still in development, so the earlier historical-compatibility behavior is superseded: persisted
  `Node.ID` must exactly equal the `ToNode` projection of the node. There is no legacy omission, method-ID equivalence,
  compatibility parser, migration, backfill, or dual-format write path.
- `ToNode.Method` remains an unresolved-edge lookup field only. Materialized method nodes use `Name` and `QualName`;
  `Method`, `ImportType`, `Alias`, `Version`, and `PosIndex` are not reconstructed from `Node.Meta`.
- Parser canonicalization runs after endpoint enrichment. Resolver receiver handling now follows Go parameter type
  evidence, unique composition candidates, same-file standard-library imports, and cross-package method-set promotion
  without weakening the strict persisted identity contract.
- Java/Kotlin Runtime, Go standard-library receivers, TypeScript boundaries, cross-file truth fixtures, and
  graphquery/WorkspaceRoot persistence paths have regression coverage.
- Acceptance and layered commits are complete. No P3 production algorithm or database migration was introduced; old
  databases must be rebuilt.

## 2026-08-26 receiver owner boundary

- Strong receiver matching now requires a real owner Type node and a verifiable type-relation path; missing owners no
  longer fall back to name-only ancestry. Explicit scope identity remains authoritative, while unscoped fixtures may use
  an actual relation path only when no conflicting workspace, project, or repository identity exists.

## 2026-08-26 hotspot contract refresh

- `risk_hotspots` now emits the v1 score version, UTC generation time, effective filter, limit state, truncation
  metadata, and three weighted factor details.
- File, node-kind, and entrypoint-only filters are applied by the canonical query service; the fixed structural formula
  and `score DESC, node_id ASC` ordering remain unchanged.
- Entrypoint reachability is computed from all function and method nodes in the requested scope before file, node-kind,
  and entrypoint-only output filters are applied. This keeps a filtered method reachable when its caller is an
  unfiltered entrypoint.
- No legacy hotspot request/response compatibility path or database migration is provided; codeindex, MCP, mgsast,
  WebUI, and tests must use the new contract together.

# 2026-08-26 P0 hotspot and module-target fixes

- `risk_hotspots.node_kind` now rejects values outside `function` and `method` with a stable contract error; invalid
  requests no longer degrade into empty results.
- Module import edges resolve their target from the persisted, scope-normalized module node index. No second ID format
  or legacy target fallback is introduced.

## 2026-08-26 Origin-only contract and router evidence

- Replaced `separser/contractmodel.Contract.Confidence` with `Origin`; contract nodes, matching edges, and
  handler-binding edges now preserve the origin directly and derive no independent contract score.
- `separser` source/config rules emit `OriginTextMatched`. Parser router events carry `OriginASTResolved`,
  `OriginASTInferredFallback`, or `OriginSpeculative` through `RouterFact.Meta`, allowing synthesis to retain the source
  classification.
- Contract merging compares `basetypes.OriginScore` only for selecting the stronger source; it does not persist or
  expose a second Confidence field. Wrapper-derived contracts use `OriginTextMatched`.
- Structured ImportBinding facts and SQLite snapshots now use `Origin`/`origin`; parser metadata, resolver checks, and
  persistence no longer use the categorical `exact/heuristic` Confidence field.
- 2026-08-26: Added a SQLite schema regression test confirming the persisted `edges` table keeps `origin` facts and has
  no derived confidence column. Dynamic scoring remains query-time `OriginScore`.

## 2026-09-03 route extraction implementation batch

- `codeindex/indexer` now invokes routemap in Phase 1.5 after parser/separser facts and before graph enrichment. It
  reuses Phase 0's discovered Go module roots and frozen path set rather than rescanning module manifests.
- `RouteMapMode` supports `off`, conservative `auto`, and `force`. Routemap facts are mapped into existing route/HTTP
  contract nodes and edges, preserving parser-confirmed metadata and recording confidence, middleware, group path, and
  conditional evidence.
- `separser` now covers Gorilla mux fallback, Next.js `src/pages`/`src/app` paths and Pages API method inference, and
  NestJS code-first gRPC providers. Parser/fallback route facts are deduplicated by source evidence.

## 2026-08-26 bounded route query contract

- Added `QueryRoutes` to the in-process query boundary. Requests require a non-empty repository-relative frozen path set
  and a bounded result limit.
- Route results project existing route nodes and authoritative `Provides` edges; no parallel route edge kind or
  persisted confidence field was introduced.
- Responses include handler bindings, capability states, stable gaps, truncation metadata, GraphVersion, analysis
  contract, and query contract version.
- Both route registrations and returned handlers must belong to the supplied frozen path set.
- 2026-08-26: Added a 1,000-route in-memory `QueryRoutes` benchmark and a deterministic 100-route truncation regression.
  The benchmark records latency and allocations without introducing a production cache or a second route index before
  real performance evidence requires one.

## 2026-08-26 bounded dynamic-dispatch rollout

- 2026-08-26: Completed the bounded dynamic-dispatch rollout across all eleven parser packages. Existing call processors
  now emit one canonical unresolved `EdgeCalls` fact for literal/unique-constant reflection, dynamic-property,
  symbol-lookup, or function-pointer patterns; Kotlin, Rust, PHP, C, and C++ use language-specific syntax adapters. The
  resolver reads cross-file constant sidecar values, applies inheritance/interface and Go promoted-method relations, and
  stores only bounded candidate evidence on the unresolved edge. Query-time candidate branches remain opt-in through
  `include_dynamic_candidates`; arbitrary configuration, plugin registration, and general C/C++ points-to remain
  explicit runtime boundaries.
- 2026-08-26: Real `mgsast/testdata` evaluation exposed Java multi-argument/nested reflection and PHP unknown callback
  omissions. Java now emits `reflection` facts for nested `getMethod(...).invoke(...)` and `type_lookup` facts for
  `Class.forName(...)`; PHP emits `function_pointer + unknown` facts for variable callbacks and marks variable member
  keys as unknown. A Node.js/TypeScript backend fixture verifies one bounded candidate while keeping the main dynamic
  edge unresolved; browser JavaScript and third-party minified assets remain outside the primary enhancement scope.
- 2026-08-26: The TypeScript backend evaluation now covers two valid implementations plus one incompatible same-name
  method. TypeScript method deduplication includes the enclosing class, and the resolver retains two bounded candidates
  while filtering the incompatible arity; the unresolved dynamic main edge remains unmaterialized.

- 2026-08-26: Parser finalization now treats `IsDynamicCallEdge` as a resolver-owned boundary. Same-file symbol/callable
  endpoint passes and parser-owned materialization skip dynamic call edges, so a same-file method or callback
  declaration cannot silently convert a dynamic `UNRS` target into a confirmed edge. The cross-language matrix emits
  JSON baseline metrics for every registered dynamic-capable parser.
- 2026-08-26: Dynamic dispatch now treats direct imported receivers as package-scoped evidence. The speculative pass
  joins the existing dynamic receiver with the persisted per-file import binding, resolves relative module paths against
  the caller file, and filters same-name candidates without persisting candidate edges. Imported receiver types
  normalize aliases for type matching but do not force the type declaration package to be the runtime implementation
  package. General UNRS resolution skips dynamic call edges so the original unresolved boundary cannot be materialized
  before bounded candidate analysis.

## 2026-08-27 structured import classification

- Import binding facts now persist compact module classification and resolution state in both memory and SQLite
  backends. The new SQLite contract requires index rebuild; no legacy schema migration or dual-format read path is
  provided.

## 2026-08-31 SQLite metadata consolidation

- SQLite database-wide version markers are now stored in one singleton `codeindex_meta` row with separate
  `schema_version`, `identity_version`, and `search_index_version` columns.
- Removed the one-row `scope_identity_meta` and `search_index_meta` tables and the duplicated
  `code_scopes.identity_version` column. SQLite scope reads derive the in-memory identity version from the current
  global contract.
- Per-scope `repo_index_state.analysis_contract_snapshot` remains because it is an analysis-contract freshness snapshot,
  not a database-wide schema marker. Existing databases must be rebuilt; no migration or legacy metadata-table read path
  is provided.
- Scope identity now has one integer authority (`scope.IdentityVersion`); the `vN` token used in ScopeID hashing is
  derived from it, preserving the existing `v3` hash input.

## 2026-08-27：Source 结构化迁移完成

- Resolver、importlink、图构建、查询和 SQLite 存储已切换到正交分类字段，不再读取或反推 `Node.Source` / `Edge.Source`。
- SQLite 节点持久化 `module_class`、`resolution_state`、`declaration_origin`、`call_boundary_kind`；边持久化
  `target_module_class`、`resolution_state`、`target_relation`、`resolution_evidence`、`call_boundary_kind`。
- 内存与 SQLite conformance/parity 专项 125 项通过；全量测试 2384 项、`go vet ./...` 通过。
- Source 迁移验收时的跨业务链基线：Java、Go、Python 各 2/2 确定解析，错误绑定、禁连命中均为 0；TypeScript 当时仍为
  0/2，后续修复记录见下节。

## 2026-08-27：TypeScript 跨业务链漏报修复

- 根因由两层组成：构造参数属性指向了按参数位置重建的非 canonical 类型节点，导致文件提交失败；相对导入 `./service` 又被错误改写成
  receiver 类型 `service`，使 typed receiver 约束失效并退化为同名候选。
- Resolver 现在保留相对模块导入上的 receiver 类型，模块路径继续由 ImportBinding 单独约束；非相对导入的既有限定行为保持不变。
- 真实基线提升为 TypeScript 2/2 confirmed，candidate、missing、wrong binding 和 forbidden hit 均为 0。

## 2026-08-27：Resolver 运行时决策统一

- 新增仅在运行时存在的 `resolution.Request`、`Candidate` 和 `Decision`，不新增独立 UNRS 表或候选边；普通解析、跨仓库、动态分派和
  Go method-set 共用稳定去重、排序及候选元数据写入规则。
- 普通名称、导入别名、显式/隐式 receiver 与类型关系的确定目标也通过 `ResolvedDecision` 写入结构化状态和证据，并统一清除旧候选投影。
- ImportBinding 持久化索引是首选查询来源，Import/ReExport 图边是唯一兼容回退；删除 resolver 内重复的图查询实现。
- Unified flow-query compilation now lives in `tools/flowquery.CompilePolicy`; caller/callee GraphQuery operations use the canonical QueryContext traversal and SearchSymbols resolver, preserving stable evidence IDs, endpoint-only filters, bounded depth, and multi-root fairness.
- `ResolveAll` 暴露结果状态、候选规模、候选元数据字节数及 receiver/import/workspace 证据计数，pipeline
  返回最后一次解析轮次的指标，供真实项目漏报、误报和内存成本评估使用。
- 名称、导入调用、receiver、workspace 与 re-export 候选提供器直接消费运行时 Request；Request 同时携带 caller package、持久化
  ImportBinding 和仅运行时存在的本地导入目标文件 ID，避免提供器再次拼装同一上下文。
- 最终 pipeline、动态分派和 crossrepo finalize 共用 `ResolutionMetrics`，报告候选来源、总量、单边上限及序列化 metadata
  字节数；真实 fixture 报告直接复用同一统计函数。
- 调用候选过滤现在拒绝同名字段、类型等非 callable 节点。后续 provider 只能将新候选与已有候选取交集，不能用不相交集合覆盖旧证据；因此
  crossrepo 可以只处理不同仓库候选而不丢失原有的全局收敛效果。

## 2026-08-30: Unresolved dataflow endpoint projection

- Source-to-sink queries project unresolved call endpoints from persisted dataflow edges as query-only anchors;
  unresolved APIs are never persisted as graph nodes.
- The path engine accepts non-materialized endpoints only when an actual graph edge references them. Pending
  `returns_to` facts annotate the persisted local result with its producer target, allowing source patterns such as
  `Query` to start from the traversable local value.
- Parser contract revision 5 and Go extractor revision 3 force stale indexes to rebuild rather than silently miss
  producer metadata.

## 2026-08-27: Query state constants

- `ResolutionStates` and `IsResolutionState` expose the complete resolved/candidate/unresolved query contract without
  requiring callers to repeat wire strings.
- The state list is returned as a fresh slice and covered by an exact contract test.
- Unknown State and Origin selectors now survive adapter conversion and produce stable graph-query diagnostics instead
  of being silently ignored.

## 2026-08-27：路由查询契约补全

- RouteQuery DTO 新增参数锚点、中间件、冲突和诊断投影；查询契约版本进入上层确定性快照身份。
- 路由结果截断时返回稳定诊断，不再只依赖布尔字段解释降级原因。
- 路由查询现已从路由元数据投影路径参数锚点、中间件、歧义候选和诊断，并按稳定身份排序；`tools/contract` 与 `tools/query`
  覆盖率分别达到 100.0% 和 80.5%。

## 2026-08-30：重复路由投影归一化

- `QueryRoutes` 在有界投影前按语言、注册文件和路径合并同一注册点的 legacy event 与 HTTP contract 节点，优先保留带权威
  Handler `Provides` 边、真实行号和 contract 元数据的节点。
- 同一路径的不同已知 HTTP 方法继续作为独立路由；仅在唯一已知方法存在时吸收无方法的重复投影，避免把 GET/POST 合并。
- 该修复位于 CodeIndex 查询契约，不在 mgsast 重复实现路由提取，也不修改持久化图或引入迁移。
- 真实 Go 索引回归进一步确认 HTTP contract 的规范路径可能仅编码在节点名 `http::METHOD::/path`，而非 `MetaPath`
  。查询层现统一解析二者后再分组，`go-sec-code` 从 46 条重复投影和 23 个 gap 收敛为 23 条全部绑定 handler 的路由。

## 2026-08-27：PHP 属性 receiver 精确解析

- 带 `typed` 或 `explicit` receiver 证据的调用，如果 parser 已绑定目标的所属类型与 receiver 类型冲突，将重新进入 receiver
  解析，不能因目标 ID 形式上已解析而跳过。

## 2026-08-27：统一运行时日志

- Indexer、Enrich、Resolver、CLI progress/output 及 pipeline 的日志边界统一为 `*slog.Logger`；CLI 使用 `slogs.NewLogger` 管理
  Handler 和关闭生命周期。
- 显式但类型未知的成员 receiver 禁止退化为裸方法名解析，保持 unresolved，避免 `$this->property->upload()` 错连当前类的
  `upload()`。
- `vulndemo/simple/php` 回归严格验证控制器到服务、服务到上传接口、OSS 上传器到 OSS 接口及继承方法调用，并禁止控制器和服务的同名自调用假边。
- 2026-08-31: Phase2 module artifact materialization now preserves the manifest path alongside dependency specs and
  materializes each manifest separately. Empty or pseudo manifest paths are rejected before file anchor creation,
  preventing `NODE::[file]::[.]::[]::[0]::[0]` ghost nodes.

## 2026-09-01: 统一关系描述目录

- GraphQuery 的关系上下文仅保留一个 `RelationDescriptor`，分类统一由 parser 的 `DescribeRelation` 提供。
- family 与 layer 过滤均读取同一关系目录；调用路径不再依赖独立的 EdgeKind family/layer 映射函数。
- 本次为开发阶段 breaking change，不保留旧分类字段或兼容别名。

## 2026-09-03: Parser-owned standard-library matching

- Call filtering now consumes the parser's explicit `SystemLayer` classification; parser-owned standard-library calls
  retain real package names when known and otherwise use an empty package field.
- Multi-language indexer fixtures assert the exact namespace marker instead of accepting multiple internal markers.
- Low-value rules match `(language, SystemLayer, real package, symbol)` directly. No pseudo-package fallback or
  builtin-to-stdlib conversion is retained.
- `Filter.MatchCall` is now the single filtering entry point; unresolved builtin-resolution paths provide a `CallHint`
  instead of using a second filtering API.

## 2026-09-04 Route Contract roots and closure traversal

- Route `Provides` facts now expose the route Contract as the canonical external entrypoint root. The handler remains
  evidence (`source_node`) and is reached by reverse `Provides` traversal; closures are intermediate call-graph nodes
  only.
- Hotspot candidates remain limited to functions and methods. Entrypoint reachability scans closures separately and
  counts both route `Provides` dispatch edges and `Calls` edges in `scanned_edges`.
- Entrypoint evidence ordering includes source node and edge kind so memory and SQLite query results are deterministic.
  Route classification reuses `graphquery.IsRouteNode` rather than maintaining a second protocol/role predicate.

## 2026-09-04 Three entrypoint categories

- Entrypoint results now expose an explicit `category`: `function`, `module`, or `route`. This keeps language/runtime
  function roots, executable file/module roots, and externally dispatched route Contract roots distinguishable without
  inferring category from display labels.
- Function `main` detection uses the language rule matrix plus known arity and static-modifier facts. C/C++, Go, Rust,
  Java, Kotlin, and C# are supported; JavaScript/TypeScript, Python, and PHP do not treat an arbitrary `main` function
  as a language-level entrypoint.
- Python, PHP, and Node launcher filenames remain file/module evidence. C# `Program.cs` is not classified as a module by
  filename alone because that would duplicate a normal `Main` method; top-level-statement detection requires a parser
  fact in a later change.
- 2026-09-04: Added bounded context-subgraph traversal, now owned by `graph/graphquery/traverse`. It owns direction, edge filtering, depth/node budgets, truncation, and optional standard query projections over `ContextQueryReader`; projection edges remain query-only and are never persisted.
# 2026-09-04 ContextQueryReader 查询能力下沉

- 在 `graph/graphquery/dataflow` 中统一数据流邻边选择及兼容关系规则。
- 在 `graph/graphquery/fullvalueflow` 中统一完整值流候选评分、作用域过滤、预算、排序和歧义标记。
- 在 `graph/graphquery/batchquery` 中统一批量节点和持久化边过滤。
- 上述能力仅依赖 `graph_store.ContextQueryReader`，保持 Memory 与 SQLite 后端一致且全程只读。
- 后续将文件节点、导入绑定、项目摘要和补充图统计分别归入 `batchquery`、`importbinding`、`projectquery` 与 `graphstats`；路径规范化、作用域推导、聚合和排序规则不再由 mgsast 持有。
# 2026-09-04 查询下推与统一预算

- `graph_store` 新增结构化持久化边查询能力，并为节点查询增加文件路径过滤；Memory 保留参考实现，SQLite 将 kind、scope、package、text 和分页下推到 SQL。
- `batchquery` 要求后端提供对应结构化查询能力；缺失能力时明确返回错误，禁止静默退化为全图快照扫描。
- `policy.Budget` 与 `graphquery.Truncation` 成为路径、关系、子图、数据流、完整值流候选和统计查询的统一边界；截断结果明确记录原因与扫描量，不表示不可达。
- `traverse.Request` 直接消费 `policy.Budget`，并实施全局边数和单节点扇出限制。
- 子图深度边界通过未访问下一跳探测区分精确完成与真实截断；节点预算不返回端点缺失的边，边扫描量包含触发预算的哨兵边。
- BFS 展开与深度边界探测共享同一个全局边扫描计数器；最多检查 `MaxEdges+1` 条边，并在哨兵同时证明存在下一跳时稳定返回 `max_edges`、`max_depth` 组合原因。
# Structured query and truncation contract consolidation (2026-09-04)

- `ContextStructuredQueryReader` is the compile-time contract for query packages that require node and persisted-edge pushdown; memory, SQLite, and SQLite read sessions implement it.
- Full-value-flow edge budgets are request-wide rather than repeated per endpoint, relation, or direction.
- Graph statistics fetch one extra row to distinguish an exact budget match from real truncation.
- SQLite file-path predicates use exact `IN` variants so `nodes_by_file` remains usable.
- File paths are slash-normalized but case-sensitive in both memory and SQLite backends.
- Structured edge queries support exact source and target IDs; full-value-flow uses these filters with a remaining-budget overflow sentinel so database reads are bounded.
- Graph-stat scan counters include the single overflow sentinel when present, while computed metrics use the trimmed budget window.
- New query results expose one structured `Truncation` value; duplicate result booleans are removed where migrated.

## 2026-09-05 Edge occurrence and import-binding contracts

- SQLite edge identity and projections include `source_col`; same-line calls at different columns remain distinct.
- Parser import bindings persist `DeclaredPackageName` independently, without falling back to `ImportedName`; package imports may have an empty imported symbol.
- Ordinary call filtering reads target symbols from canonical `ToNode` fields, while import/re-export metadata remains scoped to import relations.
# Import binding contract enforcement (2026-09-05)

- Graph stores reject missing or unknown binding kinds instead of accepting the removed generic parser kind.
- Go package enrichment stores the declared package name only in `DeclaredPackageName`; package bindings keep `ImportedName` empty.
- Seed resolution no longer treats an import-path basename as a declared package name. Exact paths or explicitly supplied declared names are required.
- Call-target filtering caches batch-local candidate intersections by location-independent unresolved SymbolKey plus caller, source file, language, receiver, arity, and candidate IDs. Import/scope adjudication remains outside the cache, so a hit cannot independently resolve a target.
- Import-binding queries expose a scope-explicit entry point and order results by source position plus binding ordinal. Cross-scope deduplication uses the complete binding identity so distinct named bindings are not collapsed.

## 2026-09-05 Legacy contract removal

- Local and parameter ownership is read only from `EdgeMemberOf` and `EdgeParamOf`; resolver and CFG refinement no longer parse owner information from legacy binding IDs.
- `ScopeRepairStats` is the sole scope-repair result contract; its redundant aggregate field was removed.
- Semantic enrichment uses the positive `SemanticEnrichmentEnabled` switch without retaining the negative compatibility field.
- Stored edges are normalized with a non-empty Origin before queries; dataflow consumers no longer infer a second fallback Origin.
- `EdgeReads` and `EdgeReturns` remain valid direct-flow relations; the query helper now uses semantic naming rather than compatibility terminology.

## 2026-09-05 Strict edge read and binding ownership contracts

- Every strict edge-read API rejects an edge with an empty `Origin`; provenance normalization remains a graph mutation responsibility.
- `graph_store.BindingOwnerStrict` is the sole local/parameter ownership query. Duplicate edges to one owner are accepted, while distinct owners return a structured contract error.
- The CLI exposes Go compiler analysis through `--go-analysis`; enabled semantic providers jointly determine whether semantic enrichment runs.
- Production graph consumers use strict edge readers, with a workspace static check preventing direct storage edge reads outside backend and conformance packages.
- File summaries require `ContextFileSubGraphReader`; the unbounded compatibility fallback was removed because both production backends implement the capability.
- Final graph validation rejects malformed or conflicting local/parameter ownership relations.
- The direct edge-read gate validates its own package-import and shadowing cases before scanning production code, so a local variable named `graphquery` cannot bypass the rule.
- Storage capability interfaces are maintained in one cohesive `graph_store/interfaces.go`; this keeps the package within the 15-file production limit without changing its public contracts or dependency direction.

## 2026-09-05 Query policy and package decomposition

- Query profile, projection, and path/edge defaults are centralized in `graphquery`; `graphquery/policy` owns profile-to-edge and projection selection defaults, while adapters only translate DTOs.
- `graphquery/traverse` owns bounded context traversal; persisted-only and projected traversal use the shared graph-query projection contract.
- `graphquery/dataflow` owns context data-flow expansion and no longer depends upward on `tools/queryserv`, preserving the dependency direction from tools to graph capabilities.
- `graphquery/source` owns bounded filesystem source-span reads, while the root package retains only the `SourceProvider` contract used by hydration.
- `graphquery/chainrender` owns pure text, Markdown, and JSON chain serialization; rendering no longer occupies the query root package and no compatibility wrapper was retained.

## 2026-09-05 Graph query responsibility split

- `graphquery/policy` is the sole owner of query defaults, profiles, edge selection, projection decisions, confidence states, and budgets.
- `graphquery/traverse` owns both the general path/relation engine and the independent bounded BFS; the former `graphtraverse` package no longer exists.
- `graphquery/callpath`, `graphquery/seed`, and `graphquery/chain` own call-branch expansion, seed resolution/querying, and hydrated chain querying respectively.
- The root `graphquery.QueryEngine` is an interface aggregate only. It exposes `Traverse`, `CallPath`, and `Seed` components and retains no compatibility forwarding methods.
- `graphquery/compose` performs standard production wiring without introducing an import cycle into the root contract package.
- `traverse.FilterAllEdgesContext` is the sole high-level full-edge filtering entry; `graph_store.ReadAllEdgesStrict` remains the sole low-level persisted-edge read. The old ambiguous `AllEdgesContext` name was removed without a compatibility wrapper.
- SQLite schema version 3 persists node `UnitID/UnitKind` and complete import-binding fields (`raw_import_path`, `exported_name`, `target_unit_id`). Existing databases are rejected and must be rebuilt; no migration or compatibility path exists.
- Import-binding persistence stores all four `CodeUnitHint` components as dedicated columns so parser hints survive memory/SQLite/API round trips.
- Resolver contexts preload one import-binding snapshot per project scope and never query bindings at individual call sites. Same-unit name resolution uses `UnitID`; package-name, repository-name, directory, and global-name deterministic fallbacks no longer confirm a target.
- `TargetUnitID` reconciliation clears stale targets and records unresolved or ambiguous states when a formerly unique unit no longer matches.
- Code-unit identities use interoperability families for Java/Kotlin, JavaScript/TypeScript, and C/C++; Rust crate roots/modules, Python packages/modules, and C/C++ headers/translation units are classified separately.
- Resolver import constraints carry `TargetUnitID` end to end. Import-path and same-directory confirmation helpers were removed; imported symbols resolve only through a target unit or an exact resolved target file.
- Import-binding snapshots load only scopes represented by the active resolver graph, rather than every registered database scope.

## 2026-09-06 Import code-unit hardening

- Module-specific lookup falls back only to nodes that genuinely lack module metadata; nodes from another authoritative module never enter the empty-module bucket.
- Import binding visibility uses line, column, and ordinal while user configuration remains authoritative. Equal-position conflicting facts stay unresolved.
- `graphquery/importbinding` owns file-to-unit grouping and scoped unit-symbol lookup so consumers do not reproduce binding aggregation rules.
- `NodeQuery.UnitIDs` is the sole structured unit filter. SQLite schema v5 adds `nodes_by_scope_unit`, so scoped symbol lookup no longer materializes every project node.
- Import binding pages use source files as the pagination unit and return every matching binding for each selected file. SQLite schema v6 maintains an indexed candidate-UnitID sidecar through insert/update triggers, so exact UnitID filtering covers resolved targets and ambiguous candidates without parsing JSON during reads.
- Direct SQLite import-page calls create a read-only transaction, while read-session calls reuse their bound transaction; counts and rows therefore share one snapshot. UnitID matching joins a UNION of the target and candidate indexes, file grouping includes the complete scope identity, and scope integrity validation rejects candidate-sidecar drift.
- SQLite open now runs scope and import-candidate integrity validation for writable and read-only databases, so a drifted candidate sidecar is rejected before production queries and requires an index rebuild.

## 2026-09-07 P0-P1 candidate resolution

- Candidate call evidence now persists all candidates up to ten entries. When more than ten possible candidates exist, all candidate branches are discarded and `candidate_total`, `candidate_limit`, and `candidate_truncated` direct the later AI analysis.
- Duplicate candidates are merged by rank; stronger later evidence replaces weaker match details while retaining non-empty identity fields. This prevents pass order from deciding the auditable evidence.
- Go receiver resolution consumes parser-provided type flow for standard-library fields, factory results, and method returns. The `Command -> Cmd -> CombinedOutput` and `Request -> URL -> Query -> Values -> Get` chains now resolve only from catalogued facts.
- Language-family CodeUnit rules implement one internal resolver interface; project-wide linking remains an indexer responsibility and parser extraction remains file-local.
# 2026-09-07 Unified graph-query traversal

- `graphquery.QueryContext` remains the canonical two-ended path traversal, while `QueryRelations` is its graph-view-backed one-ended relation traversal. Both share profile, projection, confidence, dynamic-candidate, and budget policy.
- Query-service caller/callee lookup no longer owns a separate BFS. It delegates to `QueryRelations`, preserving projected route and method-dispatch edges in forward and reverse searches.
- `FlowGraph` admits call and value nodes/edges without applying the `FlowTaint` data-evidence reporting condition.

# 2026-09-07 Single traversal core

- `QueryContext` is now the only two-ended and multi-target traversal algorithm. Its multi-target mode traverses each source once against a target set and retains unresolved boundary prefixes for downstream evidence enrichment.
- `callpath.Tracer` only converts canonical query paths, boundaries, gaps, confidence, and statistics into call-path DTOs; it performs no adjacency reads or frontier expansion.
- `QueryEngine.CallPath`, `CallPathQuery`, and `CallPathPolicy` were removed. Call-path requests use `querypolicy.Policy`, including evidence-output selection.
- `RelationQueryRequest.NodeScope` applies workspace, repository, project, scope, package, and language boundaries before an adjacent node enters traversal.
- Caller/callee mapping deduplicates nodes independently from edges, preserving distinct call sites between the same node pair.
# Flow projection edge authority

- `graphquery/policy.Normalize` is the single authority that admits query-time projection edges into explicit edge-kind filters.
- `FlowCall`, `FlowGraph`, and `FlowTaint` retain `route_to_handler` and `method_dispatch_to` whenever their projections are enabled, including when callers provide a narrower persisted-edge selection.
- `ProjectionPersistedOnly` remains the explicit opt-out and does not add projection kinds.

# 2026-09-07 Batched query traversal

- `GraphView` reads each traversal frontier through batch adjacency APIs and invokes every projection provider once per frontier. Single-node APIs delegate to the same batch implementation.
- Method-dispatch indexes are built lazily on the first policy that enables method dispatch and are reused by later queries on the same engine. Persisted-only, route-only, and other non-dispatch queries do not load a full projection snapshot.
- Engine construction still captures a lightweight analysis revision. After lazy dispatch construction, the engine exposes the revision that actually produced the cached projection.
- Memory and SQLite dispatch benchmarks separate engine construction, cold projection construction, and cached query costs; SQLite fixtures register the current analysis contract.
- `QueryRelations` batches both adjacency and scope-node reads per depth, so caller/callee traversal uses the same frontier-oriented graph view as `QueryContext`.
- Memory and SQLite expose one atomic method-dispatch snapshot containing only method/type nodes and `member_of`, `implements`, and `extends` edges. SQLite avoids decoding unrelated graph rows.
- Reverse dynamic-candidate projection reads only unresolved candidate-bearing edges when the backend supports that focused capability; all candidate node validation is batched once per frontier.
- Dispatch caches remain engine-local and revision-bound. Cross-engine global sharing was rejected because a revision number alone does not identify a store or read snapshot and would risk cross-repository contamination and unbounded cache retention.

# 2026-09-07 Unified bounded query execution

- All `ReturnMode` values enumerate paths through the same batched traversal core; return modes only select the final paths per endpoint pair.
- Frontier reads are capped at 256 roots and further constrained by remaining state and edge budgets. Exhausted budgets stop before another backend read.
- SQLite schema version 7 maintains `edge_candidate_targets` through edge insert, metadata update, and delete triggers. Reverse candidate traversal performs an indexed target lookup instead of scanning all edges, and open-time integrity validation requires the sidecar to match candidate JSON.
- Projectors declare policy applicability before any projection read. Method-dispatch revision checks and cache construction run only for policies that can consume dispatch edges; a changed revision invalidates a long-lived engine cache before reuse.
- Query statistics distinguish backend edges read, edges evaluated by policy, query-time edges materialized, and edges actually traversed. These counters describe work rather than persisted graph size.

# 2026-09-07 External-node qualified identity

- External modules, resolved calls, and catalog candidates fill `QualName` before canonical ID generation; persisted node fields and edge targets therefore share one identity.
- Existing explicit qualified names are preserved. Missing names are derived through the parser's language-aware builder, including owner types for methods and complete import paths for modules.
- Parser contract revision 9 and resolver rule revision 6 require rebuilding indexes created before this identity correction.
- `basetypes.CanonicalExternalTarget` is the repository-wide normalization boundary, and `MaterializeExternalNode` applies it for codeindex writes; explicit catalog values remain authoritative.
- Memory and SQLite writes reject every external synthetic node with package and name but no `QualName`, including unscoped writes; scoped canonical writes additionally reject any field-to-ID mismatch.
- Resolver materializers no longer precompute the same qualified name locally; the shared external materialization boundary owns fallback completion.
- The easy/go parity test scans the complete generated node set and rejects any external synthetic node with sufficient identity fields but no qualified name.

# 2026-09-08 Language-aware callable filtering

- `resolver/callablepolicy` is the pure, runtime-only policy boundary for visibility, static dispatch, and constructor compatibility.
- Policy results are `compatible`, `indeterminate`, or `rejected`; candidate filtering removes only proven conflicts, preserving incomplete cross-language facts.
- Python underscore visibility remains advisory. Go private identifiers are evaluated at package scope, while class-oriented languages use owner, package, or unit boundaries according to the extracted modifier.
- Candidate-cache keys include caller scope and candidate modifier facts. Final retarget and resolved-decision guards prevent indeterminate or rejected candidates from bypassing centralized filtering.
- Package visibility uses canonical `UnitID` when available; internal visibility uses the project/module unit, protected visibility follows resolver type-parent facts, and Kotlin top-level private declarations use file identity.
- JavaScript and TypeScript top-level declarations carry explicit export booleans, allowing proven cross-module export conflicts to be rejected without treating missing legacy facts as false.
- Parser contract revision 10 and resolver rule revision 8 require rebuilding older indexes.
- Callable-policy reason and match-type values are centralized protocol constants. Constraint aggregation gives every proven rejection priority over incomplete facts.
- Final guards persist indeterminate candidates but never retain rejected candidates as active evidence. Resolution metrics report rejected and indeterminate callable-policy outcomes separately.
## Callable-policy completion

- Container-chain evaluation checks a callable's owning type before exact resolution, so a public member cannot bypass a restricted owner type.
- Resolution metrics expose per-reason callable-policy outcomes in addition to aggregate rejected and indeterminate counts.
- Argument-type compatibility now belongs to `resolver/argumentcompat`; `calltarget` depends on that one-way policy package and no longer owns duplicate catalog type normalization.
- Callable reachability now uses composable access boundaries (`file`, `package`, `module`, `project`, and `directory_subtree`) independently from declaration visibility.
- Go `internal` packages persist the parent-directory subtree and project identity on indexed nodes; nested `internal` paths use the nearest enclosing segment.
- Existing C/C++ file linkage, Go package visibility, Kotlin/C#/Rust internal visibility, and script module exports are adapted through the same policy boundary model.
- Protected access is language-aware: only Java accepts same-package access; C#, Kotlin, and PHP require owner/subtype evidence.
- Callable candidate cache identity includes candidate language and file path so file-level visibility facts cannot reuse stale entries.
- Cross-file visibility fixtures are owned by `vulndemo/others/callable-visibility` and cover Go, C, C++, Java, C#, Kotlin, PHP, Rust, and TypeScript indexing paths.
- Rust private and C++ member visibility remain advisory until module ancestry, friendship, and access-path facts are represented in the graph; proven crate/file constraints are still enforced.

## 2026-09-08 Resolver candidate responsibility split and restricted-module refinement

- Catalog lookup, arity/type filtering, de-duplication, and catalog-local ranking now belong to `resolver/catalogcandidate`; it depends only on parser catalogs and `resolver/argumentcompat`.
- Structural candidate ranking now belongs to `resolver/candidaterank`; `calltarget` supplies normalized call facts and remains the orchestration/materialization boundary.
- Package dependencies remain one-way: `calltarget` -> `catalogcandidate` / `candidaterank`; neither subpackage imports `calltarget` or graph storage.
- Internal visibility accepts explicit friend-unit identities through the generic access-boundary model. `IndexConfig.FriendProjects` applies only to project boundaries; it no longer injects project identities into C# assemblies, Kotlin compilation modules, or Rust crates.
- Rust `pub(super)` and `pub(in crate::...)` are extracted as deferred module-root markers and converted by the indexer into project-scoped directory-subtree boundaries. Plain Rust private visibility remains advisory because the current graph does not yet represent enough `mod` ancestry to reject every cross-file candidate safely.
- C++ anonymous-namespace functions are treated as file-private. Type friend declarations are extracted onto owner nodes; private-member policy accepts the owner and named friend types, rejects proven non-friends, and preserves unknown free-function callers as indeterminate.
- Candidate-ranking tests use catalog fixtures and maintain over 80% coverage in both new packages. Existing cross-language truth tests remain the accuracy gate; visibility filtering must not reduce their 100% expected pass rate.

## 2026-09-08 Resolver capability extraction continuation

- `resolver/candidatepipeline` is the single ordered callable filtering boundary. Its `Evaluation` returns retained candidates, rejected outcomes with reasons, indeterminate outcomes with reasons, and truncation state; callers no longer need to reconstruct filtering diagnostics.
- `resolver/importresolve` owns source-position import-binding precedence and conflict detection. Resolver orchestration no longer implements a second binding selector.
- `resolver/syntheticresolve` owns construction of scoped external candidate nodes. It does not persist nodes or decide edges; `calltarget` remains the graph-mutation composition root.
- The dependency direction is `calltarget -> candidatepipeline/importresolve/syntheticresolve`; extracted packages never import `calltarget`.

## 2026-09-08 Read-only call-resolution boundary

- `resolver/callresolution` owns read-only call-target decisions; its first complete capability is name resolution with imported-unit, current-unit, and global-name precedence.
- The package defines a consumer-owned minimal `NameIndex` interface. `ResolverContext` adapts existing indexes without exposing graph mutation or the full resolver snapshot.
- `callresolution` returns evidence and ambiguity as data. `calltarget` remains the composition root responsible for callable-policy injection, edge mutation, and candidate-evidence persistence.
- Existing target-kind behavior is preserved: imported-unit and current-unit matches apply structural target filtering, while global-name matches retain the previous advisory behavior.
- Name-resolution candidate match and reason values are centralized in `basetypes` because they are persisted protocol values rather than package-local implementation strings.
- Receiver candidate ranking and unique selection now belong to the same read-only boundary. Exact scoped matches outrank Go promoted methods by embedding depth, which outrank language-confirmed inherited methods; equal best-ranked candidates remain unresolved.
- `ReceiverFacts` is owned by `callresolution`. The `calltarget` adapter supplies scope, method-set, language, and ancestry facts while retaining all graph traversal and mutation responsibilities.
- Factory-return receiver inference now belongs to `callresolution.InferFactoryReceiver`, including assignment identity, source-order selection, ambiguity rejection, factory return contracts, method existence, and arity compatibility.
- `calltarget` converts graph assignments into `FactoryBindingFact` DTOs, adapts parser catalogs through `FactoryCatalog`, and applies the selected package path; the decision package does not depend on graph storage or parser catalog implementations.
- Explicit and implicit receiver type precedence, type-relation reachability selection, and constructor-call classification now belong to `callresolution`; calltarget adapters lazily supply graph facts to preserve prior short-circuit behavior.
- Imported-call tiering is centralized as exact path, reachable directory, repository, cross-repository workspace, workspace fallback, then unresolved candidate evidence.
- Re-export recursion, renamed-symbol propagation, cycle prevention, candidate identity de-duplication, and final uniqueness are owned by `callresolution.ResolveReExport`; `calltarget` only translates persisted re-export edges and resolves direct-file facts.
- Import-alias resolution now delegates code-unit precedence, file fallback, and ambiguity handling to `callresolution.ResolveScopedImport`; callable/type eligibility and canonical file matching are supplied as adapter facts.
- Obsolete calltarget implementations for imported-path, reachable-directory, repository, and workspace candidate selection were removed after all callers migrated to the centralized imported-candidate decision.
- Explicit receiver type precedence (`typed_as`, local constructor, then factory return) and implicit receiver selection now belong to `callresolution`; fact adapters remain lazy so lower-priority graph and catalog reads do not run after stronger evidence succeeds.
- Type-relation target-kind filtering, deterministic ID ordering, reachable-directory preference, and unique global fallback now belong to `callresolution.ResolveTypeRelation`.
- Constructor-call classification now consumes normalized unresolved-target facts through `ConstructorTarget`; constructor type selection reuses the authoritative type-relation decision instead of maintaining a second candidate algorithm.
- Relation-target validation, imported-file cross-binding agreement, and value-flow type scope precedence now use the same read-only decision boundary.
- Persisted match types and resolver reasons introduced or exposed by name, import, receiver, relation, and final-guard paths are centralized in `basetypes`; package-local enums remain local only when they are not serialized.
- Dynamic-dispatch candidate match values use the same centralized protocol constants; resolver passes no longer persist local string literals for these values.
- `callresolution` owns a minimal `NameBinding` DTO. `calltarget` converts graph-store import bindings at the boundary, so read-only name decisions no longer import the graph storage package.
- `resolver/resolutionmetrics` owns resolution outcome, candidate-cost, dynamic-dispatch, cross-repository, and callable-policy reporting. The root resolver facade is the only public forwarding boundary; transitional `calltarget` metric aliases and wrappers were removed.
- Callable-policy fact normalization now belongs to `resolver/callablepolicy`: declaration visibility, access boundaries, owner/package/module identities, constructor/static/export facts, call context, container-decision precedence, and cache identity are defined beside the policy that consumes them. `calltarget` supplies graph ancestry and applies decisions to edges.
- External catalog discovery and ranking remain in `catalogcandidate`, synthetic node construction remains in `syntheticresolve`, and `calltarget` retains only candidate materialization and edge-evidence writes; moving those writes out would invert the graph-mutation boundary.
- Bare-name exposure rules for persisted import bindings now belong to `importresolve`; `calltarget` no longer interprets binding kinds independently.
- Callable/type target-kind filtering and scoped method-set namespace comparison now belong to `callresolution`. These are read-only candidate decisions; graph indexes remain adapter inputs in `calltarget`.
- Public resolver-pass tests cover empty-graph behavior, pending-dataflow boundaries, setter behavior, and metric read failures. This raised calltarget coverage from 73.9% to 75.1%; non-empty orchestration branches remain the next coverage target.
- Non-empty adapter tests now cover unique/ambiguous interface receivers, scoped receiver matching, local value/type lookup, imported callable-kind filtering, constructor-call replacement, receiver candidate evidence, and type-relation retargeting. `calltarget` coverage is now 77.0%.
- All type-declaration filtering callers use `callresolution.FilterTypeNodes`; the duplicate calltarget selector was removed.
- Dead private resolver branches superseded by `callresolution` decisions were removed after reference and coverage audits. Public pass, external-candidate, graph-adapter, ambiguity, and failure-path tests raise `calltarget` coverage to 80.3%.
- The final `calltarget` layout has 15 handwritten production files, each at most 400 lines. Callable-policy application stays beside resolver context and ancestry facts; external function and method materialization stays in their respective graph-mutating candidate flows. No graph mutation was moved into read-only decision packages merely to reduce file count.
- Go non-exported functions and receiver methods both map to a package access scope. Receiver ownership must not narrow Go visibility to the declaring type.
- Callable candidate caches store the complete `candidatepipeline.Evaluation`, including rejected, indeterminate, total, limit, and truncation facts. Filter diagnostics use dedicated `basetypes` metadata keys so rejected candidates never become active candidate IDs.
- Method-set namespace matching includes workspace identity before repository and package fallback, preventing incomplete scope facts from crossing workspaces.
- Catalog candidate plans enforce the persistence limit before synthetic graph nodes are materialized. Over-limit plans persist only bounded truncation metadata and create no candidate nodes.
- Callable-policy diagnostics merge as stable reason unions and summed candidate counts when duplicate call edges converge. Re-evaluation replaces or removes stale diagnostics for the current edge.
- Policy cache identity includes the owning type's complete declaration fingerprint, including visibility, access boundaries, exports, friend projects, and C++ friend owners.
- Resolution metrics distinguish affected edges from rejected and indeterminate candidate totals; existing edge-count fields retain their original meaning.
- `catalogcandidate.Materialize` is the injectable execution boundary for planned external candidates and guarantees zero adapter calls for truncated plans.
- Real Go fixtures cover package-private methods through parser, indexer, resolver, memory graph, and SQLite persistence paths. Fixture calls use local receiver values so they exercise the supported receiver dataflow contract.
- Numbered `engine_XX.go` files were renamed by dominant responsibility. The package remains at 15 production files without hiding graph mutation inside read-only decision packages.
- Protocol cleanup removed parser and query-layer aliases of `basetypes` constants. Persisted receiver evidence and synthetic-candidate sources now use authoritative `basetypes` constants directly.
- Resolution metrics consume only the current callable-policy reason and count metadata. They no longer infer policy outcomes from legacy resolver reasons or candidate evidence.
- Resolved callsite targets must correspond to a persisted, non-missing graph node; opaque target IDs are no longer accepted as a unit-graph compatibility path.
- Parser finalization emits ordered `AccessScopeFact` declaration constraints across Go, Java, Kotlin, C#, C/C++, Rust, JavaScript, and TypeScript without computing index identities.
- The indexer is the sole authority that resolves file/package/module/project identities and appends independent container constraints such as Go `internal`; friend-project grants are embedded in the resolved project boundary.
- Callable policy consumes resolved boundaries without rebuilding container constraints from visibility. Missing identities remain indeterminate, while owner/protected/C++ friend semantics continue to use source-language modifiers.
- The former single-value `access_scope`, `access_root`, `access_id`, and `friend_units` metadata protocol was removed without a compatibility reader; indexes must be rebuilt.
- Kotlin compilation modules, C# assemblies, and Rust crates have distinct boundary scopes; only a dedicated build identity may complete the first two, while Rust uses the resolved crate code unit.
- Callable policy directly consumes `basetypes.AccessScopeFact`; the duplicate resolver DTO and one-to-one conversion were removed.
- Duplicate boundaries merge grants by `(identity, origin)` and use deterministic ordering. Configured friend projects apply only when the target scope has a supported precise identity.
- Access boundaries are now first-class `basetypes.Node` fields. Parser output is `parsed`, indexer output is `complete` or `incomplete`, and SQLite stores the typed JSON payload plus state; legacy `Meta` access-boundary decoding is removed.
- Access grants carry declaration/configuration provenance and are sorted by `(origin, identity)`. Configuration grants never create a boundary and are rejected for file and directory-subtree scopes.
- Assembly and Kotlin compilation-module identities are not inferred from namespace or project `UnitID`; absent build adapters leave the fact `incomplete`. Rust crate identity is derived from the crate root for both crate and nested module code units.
- Direct graph writes with an omitted state normalize an empty boundary set to `complete` for already-materialized unrestricted nodes; parser `parsed` facts remain non-persistable until indexer finalization.
- Unscoped parser-only fixtures use `graph_store/testutil.MaterializeParserAccessBoundaries`; production graph stores reject `parsed` state regardless of scope.
- Index-stage Rust code-unit, crate identity, and module-root marker handling belongs to `indexer/language`; declaration visibility mapping belongs to `parser/languages/langutils`, and Graph Store only validates generic boundary facts. Isolated parser fixtures must explicitly materialize the identities required by their test path before persistence.

## 2026-09-09 Access-boundary repair pass

- Indexer identity finalization now preserves normalization failures as `incomplete`; a later unconditional `complete` assignment is no longer allowed to hide malformed roots or identities.
- Resolver access evaluation scans all known facts before returning indeterminate, so a known rejection remains authoritative. Persisted invalid states and malformed subtree roots are rejected conservatively.
- SQLite schema version is 8. Node contracts require `access_scopes_json` and `access_scope_state`; scan and insert both run the shared parser validator. Existing databases are intentionally rebuild-only during development.
- Rust crate identity recognizes nested `crates/<name>/src` roots instead of collapsing every workspace to the first path segment.
- The workspace test script uses repository-local fixed Go cache and temp directories to match sandbox reproducibility rules.
- Scoped node rewriting now uses the explicit `indexer.IndexContext` for workspace, repository, project, and scope identity. Context validation occurs before node mutation, and invalid context errors are propagated instead of ignored.
- Graph persistence wraps typed `basetypes` boundary errors with `ErrPersistedAccessBoundary`, allowing callers to classify storage failures without matching error text.
- Resolver assembly and compilation-module facts now consume dedicated metadata identities only; namespace, package, and generic `UnitID` values no longer widen build-boundary access.
- `indexer/buildidentity.Provider` is now injectable through `IndexConfig` and `IndexContext`; providers write only dedicated assembly/compilation metadata keys and never depend on Graph Store.
- The manifest provider resolves project-indexed C# `.csproj` assembly names and Kotlin Gradle/Maven module names. Its file-sensitive cache key includes the workspace, repository, project, language, root, and source path.
- `DefaultConfig` installs the manifest provider; callers may replace it with a workspace-specific provider when build metadata is supplied externally.
- Scoped node rewrites use clone-then-commit. Provider or validation failure leaves every original node unchanged.
- Project roots come from the Phase 0 project index instead of reconstructing paths from `ProjectID`.
- Project access identities are constructed centrally by `scope.BuildProjectIdentity`; build providers validate canonical assembly and compilation identities against the same project tuple.
- Manifest identities populate both dedicated node metadata and matching access-boundary identities. The earlier metadata-only path could leave a valid provider result in an `incomplete` boundary.
- C# project discovery recognizes `.csproj` directories and preserves one assembly identity across target frameworks. Kotlin compilation identities include the source-set segment for `src/<source-set>/...` paths.
- Missing, invalid, and ambiguous manifests are structured non-fatal outcomes that preserve nodes and edges, leave affected facts `incomplete`, and emit stable partial-quality diagnostics. Invalid canonical identities and provider execution failures remain hard errors.
- Colocated C# projects are selected only when explicit `Compile Include` items prove unique source ownership; overlapping SDK default globs remain ambiguous.
- C# `InternalsVisibleTo` project items become canonical assembly grants. Kotlin custom source directories and `associateWith` relations become canonical compilation identities and grants. Language/build parsing stays in `indexer/buildidentity`; the generic access layer consumes only identities.
- A resolved primary build identity now carries independent non-fatal `Issues`; friend-model gaps no longer erase an already proven assembly or compilation identity.
- `ManifestProvider` caches manifest bytes, file resolutions, and friend models by canonical assembly/compilation identity while serializing cache population. Each manifest is read once per Phase 0 snapshot and repository-wide C# friend discovery is not repeated per source file; `Reset` invalidates every layer together.
- C# explicit ownership recognizes slash variants, semicolon patterns, `Remove`, `Exclude`, `*`, `**`, and `?`; conditional items are not guessed. Kotlin static parsing strips comments, rejects conflicting source-set ownership, and deduplicates grants during resolution normalization.
- `codeindex`, `parser`, and `mgsast` production code must not invoke compilers, build tools, or build-model processes. Build identity therefore uses only static source/manifest inspection and degrades to structured `unavailable`, `ambiguous`, or `invalid` outcomes when tools, manifests, imports, or configuration are missing. Externally produced build metadata may be consumed only as ordinary input data by a future reader; these packages must never generate it.
- The configurable external-command `TransformRules` hook was removed because it could launch a compiler or build tool indirectly. Source normalization is now limited to deterministic in-process transforms; parser crash-isolation workers remain a separate non-compilation capability.
- `precontext/repoindex` no longer invokes the Git CLI. Repository logical names now come from `go.mod`, `package.json`, `Cargo.toml`, or the directory-name fallback; nested repository boundaries are still discovered from `.git` filesystem markers. This keeps core indexing functional without Git while leaving mgsast diff auditing as the only approved Git subprocess path.
- Language-specific declaration visibility mapping has one canonical implementation in `parser/languages/langutils`, where parser handlers emit boundary facts. `parser/basetypes` only owns generic boundary data, state, and validation contracts. Indexer consumes those facts without rebuilding visibility from metadata; `indexer/language` is limited to index-stage code-unit, identity, and Rust marker resolution. The Resolver treats an absent state as unknown. Graph persistence materializes only the genuinely unrestricted case—no state and no facts—as an explicit empty `complete` contract, while rejecting parser and unknown states.
- Build identity resolution is context-aware through Phase 1. Manifest cache I/O runs outside the global mutex; identical resolutions, manifest reads, and friend scans share keyed in-flight results. Generation checks prevent work started before `Reset` from repopulating or deleting entries in the new snapshot.
- The HTTP audit E2E waits for the asynchronous Run to reach `succeeded` before reading durable results, preserving the API's admission semantics without racing result-file creation.
- Build-identity failure E2E tests run the complete Parser → Indexer → Memory/SQLite Graph path and assert retained nodes/edges, no failed file, partial quality, and one stable diagnostic.
- Full workspace testing exposed parser fixtures that wrote `parsed` nodes directly to Graph Store. Those tests now use `graph_store/testutil.MaterializeParserNodes`, after language marker materialization where required; production persistence remains strict. The final Parser, Semantic, Codeindex, mgsast, and WebUI workspace run passes.
- Memory and SQLite share the same persisted-boundary normalizer: `complete` and structurally valid `incomplete` are accepted, while `parsed` is rejected.

## 2026-09-09 Parser langutils API migration follow-up

- Codeindex now consumes `CodeUnitLanguageFamily`, `ImportCodeUnitHint`, and `NormalizeImportBindingFacts` from `parser/languages/langutils/imports`, matching the parser ownership boundary. No compatibility wrappers were added in `basetypes`; the workspace is developed and rebuilt together.
## 2026-09-10 Unified type candidate consumption

- Type candidate queries adapt `typed_as`, `type_candidate`, and `returns` into the parser-owned common contract.
- Receiver and call-target consumers use the common evidence selector, preserving tied strongest candidates and unresolved state.
- Candidate metadata round-trip is covered by both memory behavior and SQLite persistence tests.
## 2026-09-10 Type candidate ambiguity and rebuild contract

- Receiver consumers reject tied candidates that normalize to different types; equal aliases may still collapse to one effective receiver.
- Target-free declaration slots are queryable independently from target-bearing candidates and survive memory/SQLite metadata round trips.
- Parser contract, resolver rules, and the 11 target extractor revisions were advanced so persisted indexes built with the former type semantics require a full rebuild.

## 2026-09-10 Effective type resolution API

- `graphquery/typecandidate.ResolveEffectiveType` is the single query entry for one value, receiver, parameter, or return slot. It returns all candidates, strongest evidence, target-free declaration slots, and explicit fallback use without inventing a declaration edge.
- `SelectUniqueEffectiveType` centralizes tied-candidate ambiguity handling while accepting a consumer-owned canonical key. Language aliases and package identity therefore remain outside the storage-neutral query package.
- Seed receiver resolution and call-target local type resolution now consume this shared decision path. Call-target resolution uses its staged edge view so one resolver pass does not query stale persisted state.

## 2026-09-10 Type slot identity and fallback completion

- SQLite schema version 9 adds `relation_identity` to the edge unique key. Return positions and type-candidate roles now survive both memory and SQLite dedup when the same source and target repeat across slots.
- Query-only fallback is created only by `ResolveEffectiveType`, never by candidate-list or persistence APIs. Explicit target-free slots suppress fallback.
- Parser-owned annotation capability rules allow non-return fallback for JavaScript, TypeScript, and inferred Kotlin values without persisting capability metadata.
- Return fallback requires an existing `value_flow` edge into a JavaScript, TypeScript, Python, PHP, or Kotlin callable. Merely querying return position zero cannot create a synthetic slot.
- Query-only return fallback preserves the requested return position, including non-zero return slots, without persisting synthetic candidates.
- An unpositioned return `value_flow` proves only slot zero. Non-zero fallback requires matching `return_position` metadata on the incoming value-flow fact.
- Parser contract revision 13, resolver revision 11, and Go extractor revision 6 require old indexes to be rebuilt.

## 2026-09-10 Edge removal parity

- Relation-wide `RemoveEdgeContext` removes every edge matching `From + To + Kind` in both memory and SQLite stores.
- Resolver rewrites use `RemoveEdgesByKeyContext` for concrete occurrences, preventing one location upgrade from deleting sibling call or data-flow facts.
- Shared store conformance coverage verifies relation-wide removal with multiple source positions.

## 2026-09-11 Runtime environment detection

- Module indexing derives JavaScript/TypeScript runtime only from explicit manifest/compiler evidence and passes it through parser context construction; `IndexConfig.RuntimeEnvironment` remains the validated explicit override.
- `package.json.browser` contributes browser evidence only when it is a non-empty string or object. Disabled, null, and empty values do not imply browser support.
- TypeScript configuration parsing accepts JSONC comments and trailing commas through the existing comment-stripper plus a string-aware trailing-comma normalizer; malformed input remains non-fatal and yields no runtime evidence.
- Call filtering no longer imports or traverses builtin/stdlib catalogs. It consumes existing identity first and uses only the shared `langmeta/system.Classify` facade when older unresolved targets omit `SystemLayer`; package-agnostic rules may match only an empty package or a package classified as stdlib by that facade.
- Package-agnostic stdlib filtering now requires `langmeta/system.ValidateIdentity` to confirm the exact package, symbol, and canonical kind before falling back to a package-empty rule. Parser method-shaped syntax may validate against a catalogued global function because static/global calls retain method-shaped AST endpoints in several languages.
- A standalone `tsconfig.json` now creates an npm module context even without `package.json`, allowing explicit compiler runtime evidence to reach parser context without repository-wide inference.
- Package-empty stdlib identities are no longer eligible for destructive low-value filtering. Package-agnostic rules require an exact identity validation before fallback; the parser now supplies the missing Rust `std` package identity.
- End-to-end coverage verifies standalone tsconfig detection, browser runtime propagation, `fetch` materialization and persistence, and subsequent low-value console filtering in one production index pipeline.
- Runtime detection now supports ordered `extends` arrays, nearest in-project `node_modules`, package `tsconfig` entries, and `jsconfig.json`; child `lib` and `types` options override inherited evidence.
- Repository fixtures currently contain no package-exported TypeScript configuration. Full package `exports` resolution remains an explicit conservative boundary; it will be added only when a production fixture requires it rather than duplicating the TypeScript resolver speculatively.
## 2026-09-11 system symbol P1 convergence

- Resolver filtering continues to consume `langmeta/system` decisions and validated structured identities; visibility-sensitive stdlib global indexes are no longer public catalog APIs.
- Runtime-to-parser-to-materialization-to-persistence-to-filtering remains covered by the indexer integration test.
## 2026-09-11 system-symbol P1 consumer boundary

- Codeindex continues to consume confirmed system identities through `langmeta/system`; visibility-sensitive global catalog storage is now private to parser langmeta.
- Runtime-to-persistence and low-value-filter integration tests remain the consumer contract for the unified parser identity path.
- Call filtering may classify a non-empty package, but incomplete package-less targets are preserved and symbol identity is never inferred by name.
- Static checks now cover obsolete system-symbol APIs and direct catalog access from callfilter across both parser and codeindex.
- Runtime detection follows bounded project-local `tsconfig extends` chains, including relative and node_modules config paths, with child `lib`/`types` arrays overriding inherited evidence.
- Runtime detection also supports ordered `extends` arrays, nearest in-project `node_modules`, package `tsconfig` entries, and `jsconfig.json`; evidence remains bounded to the indexed project root.

## 2026-09-13 Import relation persistence removal

- `ImportBinding` remains the sole authoritative import fact and resolution input.
- `EdgeDependsOnModule` remains persisted because it is an aggregate module dependency, not a source import occurrence.
- Query-only import/re-export relations are projected by `graphquery/importbinding.ProjectRelations`; they are never accepted by graph persistence APIs.
- Ordinary imports collapse to one relation per complete scope, file, import site, and import path. Re-export bindings retain imported/exported symbol cardinality.
- Existing development databases must be rebuilt; no compatibility migration is provided.
- File summaries gather bindings for every matching complete code scope before projection, preventing same-path files in different repositories from sharing the first file node's scope.
- Go audit relation extraction constrains import bindings by the requested file or by the requested symbol's complete file scope, and exposes re-exports as a distinct domain relation kind.
- Import quality baselines count raw bindings and query-projected relations separately; exact duplicate re-export bindings collapse in the query view.
- `parser/basetypes/importrelation` is the storage-neutral projection authority shared by Codeindex and audit consumers. Ordinary imports are site-level relations without one arbitrary binding name; re-exports retain symbol identity.
- Conflicting projected targets become an ambiguous relation with a sorted candidate union. Path-only file queries reject multiple matching code scopes, and audit import relation sources use persisted File node IDs.

## 2026-09-13 Import persistence compatibility closure

- SQLite schema version 10 established the authoritative ImportBinding shape. Version 11 additionally establishes the one-way persisted mode and atomic scope-registration contract, so databases produced before all write paths were closed are rebuilt rather than trusted. No ALTER or dual-read migration is provided.
- The schema contract requires every persisted ImportBinding column. `import_site_id` and `resolution_source` have no empty defaults, and open-time integrity checks reject empty values with a rebuild-required error.
- Current-schema SQLite databases retain the generic fully unscoped Store mode and can reopen without changing semantics. Once a scope registry row or non-empty persisted ScopeID exists, every scoped table must match the canonical registry tuple and mixed unscoped node data is rejected. Final graph validation still rejects canonical resolved nodes without a ScopeID.
- Seed and method-dispatch matching use exact workspace, repository, project, and ScopeID dimensions. Unknown language remains a separate compatibility rule because it represents missing semantic classification rather than legacy scope identity.
- `ImportSiteID` is immutable statement identity. Authority enrichment may change `ResolutionSource` while preserving the original site ID, so storage validation must not recompute the ID from the current source.
- The unused legacy `ValidateScopedGraphSnapshot` entry point was removed. Generic in-memory graph APIs remain available because they are not a persisted database compatibility contract.
- The indexed `import_binding_unit_candidates` sidecar is part of the exact schema contract, including all columns and its composite primary key. A missing or malformed sidecar now fails with a rebuild-required schema error before integrity queries run.
- Explicit full integrity validation scans ImportBinding identity columns and applies Go `strings.TrimSpace`, exactly matching write-time rejection of ASCII and Unicode whitespace.
- `Open` and `OpenReadOnly` no longer run graph-sized integrity scans. `OpenValidated`, `OpenReadOnlyValidated`, and `ValidateScopeIntegrityContext` explicitly audit registered scopes, persisted scope tuples, and JSON-derived candidate sidecars; they are not a semantic audit of every node and edge.
- SQLite mode is one-way after the first persisted facts: an empty database may enter scoped mode, while a database containing unscoped nodes or edges cannot later register a scope. SQLite serializes the transition with its write lock and confirms the persistent mode on open. Memory remains a non-persistent staging graph and may contain mixed intermediate facts; `ValidateFinalGraphSnapshot` remains its strict publication boundary.
- SQLite implicit scope registration for node batches, ImportBinding replacement, and repository index state is committed in the same transaction as the associated facts. The in-memory scoped-mode flag is published only after SQLite commit.
- A read-only open benchmark now contains 5000 scoped nodes, 4999 candidate-bearing edges, and 1000 ambiguous ImportBindings. The one-iteration development measurement was approximately 3.35 ms for normal open versus 21.47 ms for validated open; benchmark results are observational and not a fixed acceptance threshold.
- Atomic resolved-target insertion and every Shadow Load fact producer use the same persisted-mode transition check. Shadow transactions retain pending scoped/unscoped state and publish it only after commit; abort and failed commit discard that pending state.
- A successful Shadow Load commit advances the projection revision exactly once after publishing its mode. Abort and failed commit do not advance it.
- A 100-iteration in-memory single-node benchmark measured approximately 24.06 microseconds per unscoped write and 90.82 microseconds per scoped write. The transactional path is retained because the measured cost does not justify a second non-atomic fast path; the benchmark remains observational rather than a fixed threshold.
- Shadow sidecar restoration now requires every constant and reference fact to name a scope already registered in the same transaction, and its workspace/repository tuple must match that registry. Sidecars cannot introduce an unscoped or mixed-mode database; ProjectID is intentionally obtained from the authoritative registry because sidecar rows do not carry it.
- All Shadow completion paths use one state reset routine, so successful commit, staged-write failure, commit failure, and explicit abort consistently clear transaction statements and pending mode state.
- Shadow sidecar restoration normalizes constant and reference file paths exactly like their ordinary bulk writers. Invalid repository-relative paths poison the active Shadow transaction and roll back the complete publication.
- The oversized SQLite store implementation was mechanically split by responsibility without changing its package API or dependency direction. Shadow scope tests were likewise separated from registry integrity tests to restore the per-file size limit for newly expanded test coverage.
- SQLite Meta JSON decoding no longer carries typed adapters for metrics, coverage, response-envelope, timestamp, and similar keys with no production producer or consumer. Active parser, resolver, contract, candidate, and symbol metadata retains exact type restoration, while the open Extra tail remains available for language-specific extensions. The promoted-meta scan now contains only signature, visibility, and documentation because all other node attributes already use dedicated fields directly.

## 2026-09-14 Unified candidate evidence and filtering

- Candidate persistence now uses one `CandidateEvidence` record per canonical target with normalized semantic `Supports`; runtime rank remains transient and `candidate_ids` is no longer an authoritative input.
- Discovery, narrowing, and authoritative proposals have explicit capabilities. Missing facts retain candidates; only explicit rejected IDs narrow a set, and only one consistent authoritative target resolves it.
- Persisted candidate sets and query projection share the limit of 10. Overflow stores no branches and remains diagnosable through total, limit, status, and reason fields.
- Query state is `potential`, and ordinary potential expansion is controlled independently from speculative dynamic expansion. Candidate projection clones retain only the selected candidate evidence.
- Resolver and SQLite schema revisions were advanced. Older indexes are rejected with the existing rebuild-required error path; no old candidate-shape fallback is implemented.
- Candidate promotion persists winning Origin/MatchType evidence as `resolution_supports` instead of retaining a candidate collection on confirmed edges.
- Candidate filtering now records normalized per-candidate exclusions for arity, argument type, visibility, access scope, receiver, scope, unit, package, and build-identity conflicts. Missing facts remain `unknown` and never exclude by themselves.
- Production discovery and authoritative adapters enter the shared proposal adjudicator. Unique promotion is limited to independently identifying code-unit or module-identity evidence; receiver/name/import fallback candidates remain potential until an authoritative resolver proves the target.
- Exact resolution owns retargeting and deferred reindex registration, replacing duplicated caller-side retarget-then-resolve sequences. Superseded boolean argument compatibility and the separate non-call resolved writer were removed.
- Per-project baseline/new indexing covered 28 `vulndemo` projects. Node/edge and resolved/potential/unresolved counts were unchanged; rejected visibility and Go `internal` cases gained explicit exclusions, while confirmed edges gained retained supports.
- Exact imported UnitID now takes precedence over external-module fallback, preventing local Python imports from degrading into global same-name candidates.
- SQLite restores candidate evidence, exclusions, and confirmed supports as typed metadata, keeping reconciliation identical to the memory backend.
- The obsolete `StateCandidate` source alias was removed after all query consumers migrated to `StatePotential`; only the public `potential` value remains.
- Candidate-gap quality gates now measure no-candidate calls by language, missing third-party binding, explicitly labeled critical-path impact, controlled-catalog branch cost, overflow, and labeled false positives. The 28-project baseline is machine-readable in `vulndemo`; Memory and SQLite produce the same report.
- The current baseline contains 56 calls and 11 no-candidate calls. Controlled name lookup finds two branches, both explicitly forbidden Go `internal` cases. No third-party binding gap supports enabling P2; critical-path coverage remains explicit rather than treating unlabeled calls as non-critical.

## 2026-09-14 Call boundary and access scope naming

- Graph node and edge fields now use `CallBoundaryKind` and `call_boundary_kind`; `Edge.Kind` remains the graph relation kind.
- Access facts now use `AccessScope*`, `AccessScopes`, `access_scopes_json`, and `access_scope_state` across indexing, resolver policy, SQLite, query projection, and tests.
- Existing SQLite indexes are intentionally invalid after this schema replacement and must be rebuilt; no old-column compatibility or migration path is provided.
- SQLite schema version is now 14, and the schema contract requires `call_boundary_kind` on both nodes and edges.
## 2026-09-15 生产级 callable fallback 控制与审计

- `IndexConfig.EnableStdlibCallableFallback` 默认开启，并贯通单仓 resolver pipeline、multi-repo 全局 pipeline 和 CLI；多仓任务拒绝混合策略，避免全局 pass 破坏单仓配置边界。
- 精确目录边保留 `EvidenceSystemCatalog`；包级兜底边写入 `MetaCallableFallback=true`。`graphstats` 输出 `exact_catalog`、`callable_fallback`、`other` 来源分布。
- 新增全语言 easy fixture 与 go-sec-code 无 Go Analysis A/B 门禁；关闭模式禁止出现兜底标记，开启模式逐边验证标准库、已解析、显式导入和 heuristic 证据。

## 2026-09-15 Unified dynamic type resolution

- `graphquery/typecandidate` validates and returns candidates, target-free slots, conflicts, and provider-local capacity diagnostics as the sole query authority.
- Query-only `Any` is synthesized only for missing-annotation or unbounded-generic slots allowed by language capabilities; composite and parse-failure slots suppress fallback.
- Conflicts are derived from all non-fallback evidence before effective-priority selection, using consumer-owned canonical type keys where normalization is required.
- Receiver value-flow lookup traces assignment, argument, and return bindings with depth 16, node limit 512, and cycle detection. Truncated evidence remains diagnostic and cannot trigger a unique receiver upgrade.
- Parser contract revision 16 rejects older indexes and requires rebuilding; no compatibility decoder or migration path is provided.
- Call-target receiver filtering now consumes the same bounded assignment, argument, and return-flow query; the obsolete local type-selection wrapper was removed.
- Call-target receiver flow reads through the immutable per-run resolver snapshot, so concurrent graph changes cannot mix two graph versions in one resolution decision.
- The internal protocol-neutral query service exposes all, declared, inferred, and fallback views together with slots, conflicts, capacity, and fallback use. Missing source nodes return the shared `node_not_found` error. This operation is intentionally not registered in MCP, HTTP, or JSON-RPC.
- The query contract is `codeindex-query-v3`; the version bump covers the internal type-evidence result contract. No WebUI surface was added.

## 2026-09-15 Dynamic type conflict audit regression

- Rebuilt the seven requested `vulndemo` samples from detached `main` (`e7e5bf6`) with the current CodeIndex binary. The runs completed without indexing errors and produced no metadata violations: `candidate-resolution` 22 nodes/36 edges (32 resolved, 4 unresolved, 3 type slots), `callable-visibility` 81/98 (92/6), `go-internal-access` 16/12 (8/4), `build-identity-multi-project` 17/11 (10/1), `go-routemap-multilevel` 26/57 (56/1), `go-routemap-single-file-hierarchy` 14/28 (28/0), and `easy/go` 52/122 (121/1, 6 type-candidate edges).
- The remaining unresolved relations are explicit ambiguity or missing-target boundaries, not silent candidate truncation: the sample runs retained `possible`/`unresolved` graph semantics and did not promote conflicting candidates to confirmed targets. The single-file route-map sample remained fully resolved.
- Added an end-to-end Memory graph regression proving conflicting dynamic receiver evidence yields no unique upgrade, while the unresolved call still returns a `potential` Source-to-Sink path and preserves both candidate IDs in the diagnostic gap.

## 2026-09-15 Third-party package statistics regression

- Package statistics now combine call-target metadata with authoritative import bindings. This prevents dependency-bearing projects from reporting zero third-party packages when external call targets remain virtual or lack materialized node metadata.
- Package statistics are marked exact only when nodes, edges, and import bindings are all available without truncation.

## 2026-09-15 Remove cross-package edge statistics

- Removed cross-package edge counting from graph health statistics because mixing all relation kinds into one package ratio does not measure graph resolution quality.
- Source, sink, and isolated-node degree metrics remain unchanged.

## 2026-09-15 UNRS callsite identity repair

- `EdgeArgOf` remains an intermediate argument-to-callee relation until the existing dataflow materializer rewrites it to the positional parameter; this preserves the public argument-to-parameter contract and ScanEngine traversal semantics.
- Go base-flow call facts now retain the call expression column and callee target on dependent argument/result edges. Resolver matching uses the column whenever both producers provide it, while retaining line-only compatibility for existing language producers.
- Same-callsite external normalization treats the parser placeholder package as non-authoritative. The resolved call target owns package identity; name equality plus callsite evidence is required before retargeting.
- Low-value call cleanup uses the same column and callee evidence so filtered calls do not leave orphan argument edges.
- Go Analysis materializes authoritative external nodes after the first resolver run. The same Resolver now runs again over the enriched graph instead of using a type-only post-pass. Resolver decisions remain monotonic, and callsite normalization uses exact columns first with a unique same-line, same-name fallback when a semantic provider omits columns.
- The go-sec-code Go Analysis regression reduced exact UNRS endpoints from 126 to 52: all 35 ordinary type references resolved, and argument ownership fell from 54 to 15 without changing the final argument-to-parameter materialization contract. The 15 remaining argument edges are confined to test files whose calls remain unresolved.

## 2026-09-15 Go Analysis UNRS convergence

- The first Resolver run now produces a reason/file demand summary from existing resolution states; this diagnostic layer does not introduce a second scoring or target state model.
- Go Analysis runs after fast resolution, and the same complete Resolver is rerun after enrichment. Measured go-sec-code cost was about 1.5 seconds for compiler loading and 54 milliseconds for the second Resolver, so no per-edge dependency queue was introduced.
- Compiler-confirmed callsites clear stale candidate metadata from derived argument edges. Final quality statistics classify state by the persisted endpoint; candidates on an AST-selected `NODE::` target remain diagnostic and are not counted as unresolved candidates.
- The strict go-sec-code run, including test files and Go Analysis, converges from the available 97-edge baseline to zero `UNRS::` endpoints.

## 2026-09-16 Fast Resolver positional type convergence

- Fast Resolver consumes existing receiver type, import path, return position, callsite, and catalog evidence; no new resolution state, confidence score, or persistent work queue was introduced.
- Exact third-party globals are materialized only for qualified reads carrying explicit import evidence.
- Exact builtin/interface method confirmation clears stale candidate metadata through the shared candidate-normalization API.
- In default mode without Go Analysis, LSP, SCIP, or full value flow, go-sec-code converges from 14 stable UNRS endpoints to zero across two deterministic rebuilds.
- Exact go-sec-code truth tests now assert the former 14 unresolved locations against target kind, package, receiver type, symbol, state, and candidate cleanup. A mode-matrix test also requires full value flow and Go Analysis to preserve every resolved Fast Resolver semantic target.
- Exact standard-library globals use the qualified-read path while retaining standard-library module and system-layer state instead of being synthesized as dependency functions.
- Edge-quality aggregation separately exposes resolved edges that still carry candidate evidence and resolved speculative edges. These diagnostics derive from existing endpoint, origin, and candidate state rather than new confidence fields.

## 2026-09-16 Resolution quality semantics

- Memory and SQLite quality aggregation now prefer persisted `ResolutionState`; endpoint shape is only the compatibility fallback for unspecified state.
- Resolved candidate evidence is partitioned into primary-target selection residue and dynamic-dispatch audit evidence. This replaces Origin-score thresholds in quality gates.
- C#, Java, Python, and TypeScript mode-contract tests now assert one concrete call target by file, line, edge kind, target kind, and symbol in both base and full-value-flow modes.
- Existing resolver pass timings, semantic provider `DurationMs`, and total Phase 3 duration remain the performance telemetry; the change adds no duplicate timing subsystem.
- Canonical retarget operations synchronize `ResolutionState`, and the final Resolver normalization repairs older producer paths that leave `ResolutionUnresolved` on a concrete `NODE` target. This removed 241 contradictory Fast-mode states and 154 semantic-mode states in the go-sec-code rebuild.
### 2026-09-16: multi-repository post-semantic convergence

- Multi-repository indexing now runs the shared resolver pipeline again after semantic providers finish. This keeps the existing fast-resolve → semantic enrichment → resolver rejudgment order consistent with single-repository indexing and preserves the existing resolver state/evidence contract.
- Final edge normalization only promotes an unresolved edge when its endpoint is an existing, non-candidate graph node. Candidate or missing endpoints remain unresolved for later evidence processing.
- The quality gate recognizes both unscoped and repository-scoped `UNRS` identifiers. Cross-language mode tests and dynamic-dispatch fixtures assert that proven targets remain stable while dynamic alternatives remain audit-only evidence.

### 2026-09-16: staged convergence completion

- Semantic rerun decisions are based on the existing graph projection revision, not on a provider flag. A no-op semantic pass does not pay for a second Resolver pass; a provider that materializes or changes indexed relations does.
- Multi-repository contract resolution is intentionally scheduled after the optional post-semantic global Resolver pass, so contract matching observes the same final endpoint state as single-repository indexing.
- Final normalization validates the edge semantic contract before repairing an old unresolved state. A concrete endpoint with the wrong node kind, a candidate endpoint, or a missing endpoint remains unresolved.
- Dynamic-dispatch metadata is retained as audit evidence and is excluded from primary-target candidate residue. This keeps dynamic alternatives visible without making a confirmed target provisional.
- The regression matrix covers parser evidence classification, default and semantic Go indexing, multi-repository semantic rerun ordering, final-state normalization, and quality-gate aggregation. No new production source file was added; existing package file-count baselines were recorded before implementation.
- The quality gate now supports `-Rebuild`, which recreates fast and Go Analysis SQLite outputs from the selected source repository before checking quality. This prevents stale generated databases from being accepted as validation evidence.
- Memory and SQLite edge-quality tests now compare mixed, dynamic-only, and truncated candidate evidence through the shared classification contract; SQLite treats incomplete or malformed candidate evidence conservatively as primary-target residue.

### 2026-09-16: indexer phase file layout

- Renamed the phase entry files to `phase_0_prescan.go`, `phase_1_parse.go`, and `phase_3_resolve.go`.
- Split deterministic graph enrichment and module-binding dependency projection from the former combined Resolver file into `phase_2_enrich.go`.
- The split is structural only: the public phase methods, execution order, resolution states, and diagnostics remain unchanged.
## 2026-09-17 Unified flow-query package boundary

- `graph/graphquery/flowresult` owns profile-neutral normalization of confirmed paths, unresolved boundaries, gaps, confidence, and truncation evidence. It has no protocol or audit semantics.
- `tools/flowquery` owns `FlowCall`, `FlowData`, and `FlowTaint` request validation, traversal policy, scope enforcement, and tool-contract projection.
- `tools/queryserv` remains the composition and compatibility facade. It owns revision-scoped engine reuse and delegates canonical flow execution to `tools/flowquery`; the new package does not depend on `queryserv`.
- This split intentionally keeps route binding and source-context assembly out of `flowquery`; those capabilities will live in separate `tools/routequery` and `tools/pathcontext` packages.
- `tools/routequery` composes route discovery and `FlowCall`; `tools/pathcontext` composes flow evidence, enclosing-callable lookup, and bounded whole-function reads over the same service instance.
- Query contract v4 exposes `code_flow_query`, `code_route_sink_query`, and `code_path_context` consistently through MCP, HTTP, and JSON-RPC. Removed legacy protocol names are not aliases.
- Removed the superseded `others/dataflow` engine and the `FlowBetween`, `FindDataflowPaths`, and source/sink-candidate service contracts after migrating their integration coverage to `QueryFlowPaths(FlowData)`. Data-flow endpoint validation now also recognizes query-only endpoints that exist through graph adjacency, preserving external API source/sink paths without materializing synthetic nodes.
- `QueryPathContext` now accepts explicit source and sink anchor IDs independently from confirmed graph paths. Audit consumers can therefore load bounded whole-callable context for incomplete paths without fabricating source-to-sink reachability evidence.
- Removed the final public `TraceCallPath` compatibility projection and its DTOs. Flow-call tests and benchmarks now target `QueryFlowPaths(FlowCall)` directly; the internal call-path enhancer remains available only behind canonical query composition.
## 2026-09-17 shared text search engine

- Added the root-level `textsearch` package as the shared bounded repository text-search capability.
- `tools/grepcode` now adapts its existing request and response contract to `textsearch` line-mode execution while preserving path, glob, ignored-directory, binary-file, result-limit, and line-content semantics.
- The shared engine provides deterministic ordering, bounded concurrent file reads, per-line and whole-file matching, strict or partial file-error policies, caller-frozen file lists, and optional content-digest validation.
- Pattern routing is pre-indexed by normalized extension suffix before file reads; matching preserves stable Pattern ID order, rune-based columns, bounded reads, total/file/match budgets, and symlink-safe frozen paths.
- Added a reproducible 100-file/64-pattern benchmark for allocation and latency tracking of the shared multi-pattern path.
- `ExecuteTo` now drains worker results through an ordered collector and emits directly to the caller Sink; Sink failures cancel outstanding work and propagate without retaining the full flattened match set.
- `grep_code` keeps its legacy search-root-relative result paths, path-aware glob behavior, and exact allowed-file inventory semantics; shared patterns expose exact files and prefixes separately.
- File routing now precedes file and total-byte admission. Frozen inventories are re-statted, total-byte reservations are conservative, long lines are matched without `bufio.Scanner`, and truncation diagnostics identify only the affected Pattern IDs.
- Pattern-check work has its own deterministic budget and diagnostic counter; files are admitted only when all applicable Pattern checks fit the remaining allowance.
- The package is intentionally independent of MCP, tool contracts, ScanEngine rules, findings, and AuditFlow types.

## 2026-09-17 canonical flow query

- `tools/flowquery` is the single profile-driven source-to-target execution service used by query services, MCP tools, and the mgsast adapter.
- Graph identity scope is enforced during traversal; package, language, and node-kind filters remain endpoint filters.
- Route-handler and method-dispatch projections have independent modes. Expected analysis revisions fail with a typed revision-mismatch error.
- Multi-endpoint results include pair states and preserve zero-hop identity paths within the global path budget.
- TraversalBoundary is enforced while expanding edges, including external modules, standard library, cross-language, synthetic, contract, and projection boundaries.
- SQLite node text search now covers ID, name, qualified name, and file path; node-kind filtering can therefore expand a file-name hit directly into callable declarations.
- Path-budget truncation marks unfinished endpoint pairs as `not_evaluated` instead of reporting a false `no_path` result.

## 2026-09-19 query-time enriched fact overlay

- `graph/graphquery/traverse.NewGraphViewWithFacts` wraps a `ContextQueryReader` with immutable query-session nodes and edges. It merges base adjacency and enriched adjacency for forward, reverse, batch, and snapshot reads without writing to Memory or SQLite.
- Logical edge identity uses `basetypes.EdgeKeyOf`; base facts win on conflicts, while enriched clones carry `MetaFactOrigin=enriched_facts` and optional `MetaAnalysisRevision`. The overlay never changes the base reader or its revision.
- The wrapper is a reader/view composition only. Traversal, FlowData, FlowTaint, relation search, and WebUI continue to consume one `GraphView` policy engine rather than implementing overlay-specific propagation.

## 2026-09-19 FlowTaint memory binding gaps

- Once a FlowTaint carrier is bound, raw `reads` and `writes` are rejected from verified carrier propagation and produce `missing_memory_binding`. They remain available to FlowData and can be consumed by a future bounded FullValueFlow memory-location capability.
- This is deliberately conservative: field names, container names, confidence, or reachability alone never prove a memory location. A future enriched `value_flow`/memory fact must carry the location identity and owner/scope evidence before it can participate in verified propagation.

## 2026-09-18 strict semantic path retention

- Added strict retention keyed globally by the canonical ordered node sequence and ordered edge-kind sequence.
- Strict IDs use `S:` plus the first 16 hexadecimal characters of SHA-256; confidence is excluded from the key and only selects the representative.

## 2026-09-18 shared semantic path retention

- Added `graph/graphquery/pathdedup` as the policy-neutral implementation for `all`, `best`, and `conservative` path retention.
- The package hashes ordered canonical node keys and ignores edge metadata; callers adapt `graphquery.Path`, `toolscontract.GraphPath`, or scan findings without merging their transport structures.
- Conservative retention globally removes an exact duplicate path and removes a weaker shorter contiguous path covered by a longer path. Tie-breaking is deterministic and independent of input order.

## 2026-09-19 FlowTaint source-binding gap reconciliation

- A contract-to-sink traversal can enumerate both a source-bound value path and an execution branch that reaches the same sink without request binding. The latter remains rejected, but no longer marks the confirmed source-bound pair as incomplete.
- `source_binding_missing` is retained when no source-bound path exists for the same source and target. When a bound path exists, rejected unbound branches are exposed as a deterministic diagnostic rather than a pair-level gap.
- This was an incremental query-result correction. The continuous carrier state and path-level rejected-branch evidence are now implemented; as of 2026-09-20, FlowTaint no longer uses the legacy `pathHasDataFlow` gate.
- Contract-root FlowTaint traversal now carries an explicit `sourceBound` state. Before binding it may follow execution edges to locate a framework input; after binding it only follows data-flow edges, preventing a bound value from switching back to execution-only reachability.
- Contract-root and rule-selected source acceptance no longer use the legacy "at least one data edge" predicate. Sources without authoritative endpoint binding remain candidate or execution-only rather than becoming verified through reachability.
- Source state now retains the bound carrier, a deterministic callsite identity derived from the invocation occurrence, semantic category, and return slot. Only semantic `returns_to` edges can establish this state; attaching a request category to an execution or argument edge cannot seed verified contract flow.
- Flow-query edge DTOs now expose source column, argument slot, and return slot with explicit presence flags. This lets relation search, audit consumers, and WebUI verify the dangerous sink slot without decoding parser metadata.
- A rule-selected shared request API may seed FlowTaint from its root `returns_to` edges when those edges carry a recognized request-binding semantic. Each return edge creates its own callsite/carrier state.
- Cross-function value propagation now pairs `calls`/`arg_of` and `returns_to` with a stack of canonical invocation identities. Identity uses graph scope plus the AST call-expression file/line/column and occurrence; it deliberately excludes the callee projection because resolver normalization may change that value. Legacy owner-in-path fallback was removed, so shared callables cannot return through another invocation merely because their owner appears in the path.
- `FlowPathRequest.TargetArgIndexes` carries target-specific dangerous argument slots into the canonical traversal policy. FlowTaint accepts a constrained target only when the final `arg_of` edge has an allowed slot, so confidence or endpoint reachability cannot substitute for sink binding.
- `ReturnTopPaths` no longer terminates merely because a query has one target. This is required to inspect later callsite branches when an earlier branch reaches the same function through a non-dangerous sink slot.
- FlowTaint paths are classified as `verified` only when both source return slots and target argument slots are explicit. Paths without both endpoint bindings remain `candidate`; FlowCall paths are `execution_only`.
- The mgsast TF adapter now supplies these target slot constraints from structured rule `sink_bindings`; the Go command-injection fixture binds `os/exec.Command` to slot 2 instead of treating any argument as dangerous.

## 2026-09-20 FlowTaint implementation status reconciliation

- The public argument and Sink parameter-slot contract is 1-based; Source return slots and `MetaReturnPosition` retain the existing 0-based contract, and unknown values remain 0.
- The workspace compile regression, static architecture checks, and full Parser, Semantic, CodeIndex, and Mgsast test suites passed after the current implementation changes.
- This confirms the core FlowTaint path-state, binding, gap, overlay, and bounded-upgrade implementation, but does not close the final race/vet/fuzz/performance and complete multi-language capability gates.

## 2026-09-19 authoritative framework binding

- Route registration remains a `Provides` fact and is projected to `route_to_handler`; it is never converted into an ordinary `calls` edge.
- Initial synthesis, RouteMap enrichment, and Phase 3 unique-handler resolution all emit the same authoritative `FrameworkBinding` contract.
- Memory and SQLite duplicate writes merge authoritative binding metadata. A weaker later producer can no longer erase route dispatch evidence.
- Identity scoping rewrites framework endpoints and `caller_callable`. Early callable identities that predate QualName or ArgCount completion are mapped to the final canonical callable.
- FlowTaint accepts an HTTP helper return as a route source only when its `caller_callable` equals the bound runtime handler. Callback and async boundaries remain candidate gaps until dedicated dispatch/join facts exist.
- The go-sec-code `/unsafe/dig` regression now returns one candidate path with zero gaps and excludes `InitRouter`, `safe.DigHost`, `BadTemplate1/2`, `BadFileRead1/2`, and `Ping`.

## 2026-09-19 unresolved local arg_of binding

- Pending `arg_of` facts now resolve a bare local/parameter name using the same-file value candidate before callsite/type fallback. When `caller_callable` is present, the candidate must be owned by that callable through `member_of` or `param_of`; same-name locals in another callable are rejected.
- This keeps resolver repair conservative while preserving callsite and slot metadata. Parser extraction remains authoritative: resolver cannot create an `arg_of` when the parser emitted no fact.

## 2026-09-19 WP10/WP11 Memory and taint-bound memory facts

- Memory `ApplyEdgeMutation` now treats an explicit replacement as last-write-wins for provenance while preserving the union of `Vias`. This matches SQLite when multiple replacements converge on one logical edge and keeps ordinary `AddEdge` duplicate merging unchanged.
- Taint traversal keeps raw `reads`/`writes` available to FlowData. FlowTaint admits them only when a non-empty memory location and callable owner are present, with non-empty field/container identity when those dimensions are declared; otherwise it emits `missing_memory_binding`.
- Location equality, alias disambiguation, and callback/async joins remain capability gaps rather than being inferred from names or confidence.

## 2026-09-20 1-based graph position and argument-index migration

- Resolver parameter lookup now validates public parameter indexes and converts them to internal slice indexes only at the lookup boundary.
- Query and projection DTOs preserve the public 1-based argument slot emitted by parser facts; return positions remain unchanged.
- Existing generated CodeIndex databases are not migrated. The affected index must be rebuilt so old 0-based data cannot merge with new facts.
## 2026-09-19 Graph query provenance DTO

- FlowQuery and QueryServ EdgeInfo carry `fact_origin` and `analysis_revision` so relation graph and WebUI consume the same overlay evidence as FlowTaint.
- The propagation algorithm remains language-neutral and does not branch on framework or language names.

## 2026-09-19 overlay binding identity

- Facts-overlay merge now uses the parser-owned dataflow binding identity in addition to the structural edge key, so different call-site and slot bindings remain separate while base facts still win exact logical conflicts.
