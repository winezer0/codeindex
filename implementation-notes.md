## 2026-12-15 Opt-in query-time value-flow expansion

- User-approved policy: FullValueFlowBudget.Enabled defaults to false. Automatic query retry performs the base query but does not discover or expand candidates unless explicitly enabled. Base value-flow facts and Taint queries remain available; original gaps/truncation survive. Upgrade identity includes this policy together with candidate, revision and numeric bounds. Explicit lower-level upgrade operations remain explicit operations.
- PreparedIndex carries the normalized policy for UI orchestration. Production-preparer integration covers enabled pair/neighborhood queries and disabled expansion. External fixture lookup honors MGSAST_TEST_VULNDEMO_ROOT; no junction or dependency-file workaround was introduced. MGSAST must carry the matching policy through config, RuleScan retry and shared/MultiAgent enrichment; this CodeIndex commit does not include that repository's changes.
- Closeout tests without short mode pass: enrichment 94.0%, seed 80.5%, ruleengine 76.6%, ruleengine/engine 86.6%, projectindex 92.1%. The ruleengine total remains below the 80% requirement. Production UI flow, exact node filters, snapshot/read-session parity and application policy tests pass. Scoped enrichment/seed/storage race tests and relevant vet pass; this is not whole-module or whole-workspace acceptance.
- Fixed Enola 3095dbdfefbf61c5a91e33d865c6ecbf237f60ba, unchanged numeric budgets and 300s matching deadline: the earlier isolated cases completed in 5.340s, 19.528s, 15.765s, 6.191s and 6.706s (command-08, HTTP handler command, SQL call surface, user command, user SQL), versus 308.208s timeout, 37.181s, 142.561s, 301.266s timeout and 300.006s timeout. These combined gains include exact symbol lookup plus deliberately disabled optional expansion, not equivalent full-enhancement cost.
- Earlier full CLI comparison: 58 -> 63 completely finished rules, five -> zero phase timeouts, ten unchanged native query-budget incomplete rules, and the same 1,435 candidate signatures. Five primary path-budget and five primary edge-budget losses retain discovered evidence. A 100-path cap returning 101 in five cases and single-primary-reason reporting remain separate traversal defects; they are not fixed here. Matching 305.280s -> 298.437s and start-to-complete 673.917s -> 695.467s show no overall speedup. Explicitly enabled expansion retains its known whole-project extraction cost.
- Reports, compressed logs, frozen SQLite snapshot, CPU profiles and the external diagnostic harness remain under benchmark-results/rulescan-enola-20261215-query-valueflow outside the repository. The closeout reruns offline tests only; no new whole-project scan or model request was performed. Full CLI metrics and limitations are recorded in the companion MGSAST test record. Both tasks remain unmerged and unpushed.

## 2026-12-15 Exact symbol query pushdown

- Enola CPU profiles showed endpoint resolution reading every node and decoding unrelated diagnostic bodies. This is finite full-snapshot work, not evidence of an infinite loop. Seed resolution now pushes exact case-sensitive name/qualified-name predicates through the existing snapshot node query. The existing scorer already requires exact method names; scope, ranking, candidate limits and cancellation remain authoritative in the resolver.
- Readers without predicate support retain the reference full-snapshot path and preserve backend errors. Memory/SQLite parity tests compare complete resolver results, casing and candidate truncation; an optimized-reader guard prohibits accidental all-node reads. No cross-query graph-object cache was added. The unrelated adjacency-pushdown experiment was not reused because catalog and complete-adjacency semantics require separate review.
- Closeout regression reran the complete seed package without short mode: 80.5% statement coverage. Exact node filters, Memory/SQLite snapshot and read-session regressions pass, as do scoped seed/storage race tests, vet and diff checks. The combined Enola benchmark also disables optional value-flow expansion, so its timing gains cannot be attributed to this predicate change alone. Combined benchmark data and remaining query-budget gaps belong to the separate expansion-policy closeout record.

## 2026-12-04 Default receiver allocation evidence (validation complete; coverage scope recorded)

- The complete Indexer acceptance exposed `TestFasthttpOutputModel` failing on both Memory and SQLite. Earlier Enola runs and narrower targeted checks did not exercise that fixture assertion, and no recorded complete Indexer run on the exact older baseline proves the failure was absent there. The existing `ZeroClientGet` fixture already contains a real empty Client literal; changing its expectation or removing the default-receiver guard would hide a missing proof path. A diagnostic overlay outside the repository confirms that the allocation carries `value_zero_initialized`, while the call names the lexical local and the connecting reference is a separate `value_binding_target` / `memory_location` node. Commit ancestry alone does not establish that the complete older baseline reproduces the failure.
- External content materialization now follows one exact, owned, source-anchored reference binding. It rejects ambiguous, candidate, loop, missing-position and foreign-scope bindings instead of selecting a last source-ordered alternative. Its reference index is confined to the materialization lifetime and reuses the existing file-node cache. It checks mutation calls through allocation aliases as well as the original receiver identity, retaining conservative configuration dependencies, cancellation, storage errors and owner budgets.
- Real fasthttp fixtures cover an unmodified alias, a write through an alias, a prior opaque alias call, reassignment to an independent zero allocation, conditional unknown receivers and loop-selected receivers. Indexer assertions identify `zeroBody` specifically and check model admission, exact return slot, proof and reopened backend parity; arbitrary client parameters remain negative cases. Resolver rule revision 125 invalidates graphs produced without this proof path.
- The first broad implementation failed the complete Indexer run (921.523s): Java `jdkInput` and Kotlin `okhttpInput` acquired conservative paths that should have been excluded. Following an allocation before checking its lexical factory result discarded the existing catalog creation proof. Keep factory-origin proof first; reference allocation proof is a separate fallback, not a replacement for factory semantics. A separate Base-mode probe also reproduced unsafe model admission after an opaque alias call, because Base extraction omits full mutable-output effects. Newly followed reference allocations therefore require an owner admitted to conservative FullValueFlow; explicit Base/Full backend regressions cover this boundary. Neither failure was accepted or hidden by changing expected language paths.
- Final review preserves both existing factory origins and existing incoming value-flow proofs before considering the new binding fallback. Only a catalog model with `accepts_zero_receiver` can use that fallback; reference storage does not establish constructor semantics for other libraries. The intermediate full-suite retry was stopped before completion to apply this boundary, and its partial logs remain separate from final acceptance.
- Final validation on the unchanged source hashes: `go test ./indexer/... -count=1` passes (root Indexer 929.032s; all 11 child packages pass); the resolver/dataflow and analysiscontract race suite passes; directed Indexer Fasthttp and Java/Kotlin candidate regressions pass under race (533.963s); and scoped `go vet` plus `git diff --check` pass. Unioning the final coverage profiles by source block gives externalflow 86.51% (1193/1379), analysiscontract 88.14% (52/59), Indexer 78.78% (1281/1626), and its parent dataflow package 73.37% (1072/1461). The modified production package clears 80%; the broader Indexer and parent dataflow package totals remain below 80% and are not represented as passing that threshold.
- Full no-Semantic Enola indexing uses the unchanged 1365-file source manifest and indexes 429 files under the 75% CPU / 12 GiB Job-commit limits. The run completes without an index error or timeout (358.951s; peak Job commit 4,062,019,584 bytes). All eight persisted fact tables and quality counts match the frozen prior acceptance exactly; full graph checks report SQLite integrity `ok`, no foreign-key or endpoint errors, identical FTS projection (92,700 rows), one scope, and unchanged schema/context/extractor/resolver contracts except the intentional Resolver rule revision 124→125. This is a correctness and persistence-parity result, not a paired performance acceptance: the single run is from a different time than its comparator, so its wall/CPU deltas are not claimed as gains.
- Rejected attempts remain recorded separately: the first broad binding fallback failed the full Indexer suite by admitting Java `jdkInput` and Kotlin `okhttpInput`; a Base-mode probe admitted a receiver after an opaque alias mutation. The final implementation preserves factory-origin ordering and requires FullValueFlow mutation evidence for the new binding fallback. An earlier interrupted coverage run caused by PowerShell argument splitting is retained but excluded from acceptance. Raw logs, profiles, source hashes, databases, and helper scripts are outside the repository under `%LOCALAPPDATA%/mgcodesec/benchmark-results/receiver-binding-fix-20261204T182131`.

## 2026-12-03 Rule execution configuration ownership

- Removed the obsolete `RuleConfig.Disable` switch. Application engine availability is owned by mgsast engine configuration; CodeIndex retains deterministic rule concurrency, deadline and rule-selection settings.
- Updated the YAML round-trip test to the surviving contract. `go test ./ruleengine/scanconfig -cover -count=1` passes with 100% statement coverage.

## 2026-11-30 Shadow publication lifecycle consolidation

- Keep one `shadow.SwapResult` shared with Indexer. Remove the root duplicate DTO, bidirectional field mapping, cached capability fields and unused Manager.Restore. Graph/resolver restoration stays with Indexer.
- Compose the complete persistent transaction capability into the private consumer-side `atomicBackend`. Preserve fail-closed backend validation and use one typed backend for Begin, batches, bindings, metadata, sidecars, Finish and Abort.
- Keep projection/swap decisions in swap.go, transaction ordering in publication.go, and concrete node/edge normalization and bounded writes in graph_batches.go. The small batchStats writer removes repeated flush accounting without introducing generic publication machinery or another package. Node/edge clones and repository projection ownership remain unchanged.
- Metadata construction is mandatory for persistent publication and runs on the repository projection before Begin. The explicit files argument is the complete file ledger: nil and empty both replace it with an empty ledger. Both production callers already supply this argument and the builder. Remove the optional variadic path and silent metadata omission.
- Copy import binding rows and candidate slices under the existing locks, then release locks before deterministic sorting. This shortens lock ownership without changing snapshot isolation or release semantics.
- Contract regressions use isolated SQLite stores to verify build-before-Begin ordering, projection-local statistics, empty ledger replacement, missing metadata capability, and source retention on preparation failure. Existing phase-failure and Indexer retry gates remain authoritative for transaction rollback and graph restoration.
- Migration exposed incomplete legacy test setup: the binding-only Indexer lacked repository fields, and its opaque node ID insertion error was ignored. Supply the real identity, initialize the canonical node ID, require insertion success and assert graph restoration, committed metadata and the persisted node. No production validation was weakened.
- Final full-mode targeted validation uses the initialized fixed workspace Go environment: `rtk proxy go test -race -cover -count=1 -timeout=8m ./graph/graph_memory ./graph/graph_sqlite ./indexer/internal/shadow` passes at 83.6%, 81.5% and 86.2% complete-package statement coverage; `rtk proxy go test -race -json -count=1 -timeout=5m ./indexer -run 'TestIndexerShadowFailureRetry|TestDrainShadow|TestReindexFilesContext'` passes all nine selected tests (22.799s). Indexer whole-package coverage was not measured. New contract JSON timings are 0.11–0.32s per test/subtest under race; they remain ordinary correctness gates. Explicit-package vet and diff whitespace checks pass. No full module/workspace suite or performance benchmark was run; no measured throughput claim is made for the lock-duration change.

## 2026-11-30 Shadow publication source ownership

- Move the first-index counter increment to the successful end of Indexer execution. Swap creation and every failed attempt leave the counter unchanged.
- Keep publication source ownership in graph_memory: SnapshotNodes and SnapshotEdges stream detached records under read locks, without a second complete graph copy. SnapshotImportBindings detaches candidate slices and sorts by repository/scope/file identity. ReleaseSnapshot replaces storage only after the disk transaction commits.
- Require scoped loading, rollbackable batches, import bindings, sidecars and freshness metadata before publication. Remove destructive DrainNodes/DrainEdges/DrainImportBindings, FlushBatch and all ordinary-write publication fallbacks. Join abort errors with the original publication failure.
- Tests inject failures into node/edge batches, bindings, sidecars, metadata and commit; retry the same source; check concurrent source reads, empty replacement, user configuration and repository isolation. These are publication correctness gates and intentionally remain enabled in short mode even when instrumented runs exceed ten seconds.
- Initial validation measured graph_memory at 67.2%. Follow-up tests close the snapshot ownership, sidecar validation, query-index, cancellation and node-removal gaps. Coverage reached 82.6% before removing any legacy code; final package race coverage is 83.6% after cleanup. SQLite and Shadow full package race tests pass at 81.5% and 80.0% respectively.
- Test refinement: initial injected metadata fixtures lacked scope identity and prevented later failure points from running; use complete repository state. Unthrottled full-graph reader loops overwhelmed the instrumented batch tests; sample reads at one millisecond intervals and retain separate complete source assertions.
- Final Shadow package race/coverage run includes failures after an earlier 1000-record batch and subsequent same-source retry. Runtime is 137.857 seconds. Commands from the codeindex module after loading the workspace environment: `rtk proxy go test -race ./graph/graph_memory ./graph/graph_sqlite ./indexer/internal/shadow -cover -count=1 -timeout=8m`, `rtk proxy go test -race ./indexer -run 'TestIndexerShadowFailureRetry|TestDrainShadow|TestShadow' -count=1 -timeout=5m`, and `rtk proxy go vet ./graph/graph_memory ./graph/graph_sqlite ./indexer/internal/shadow ./indexer`. No workspace-wide test run is required for this change.
- The Indexer lifecycle regression uses the existing vulndemo Go lexical fixture and the same Indexer for two failed commits and a successful third attempt. It verifies graph restoration, repeated Shadow publication and a counter transition from zero to one only after success; its initial JSON timing is 0.49 seconds. It remains enabled in short mode as a correctness gate.
- Remove graph_methods_reindex.go: its private reindexEdges/reindexEdgeByKey have no callers, while public reindex methods use ApplyEdgeMutationContext. Do not retain a parallel mutation path merely for coverage. Keep all new tests in the existing graph_memory and indexer packages; package dependencies and production capability boundaries are unchanged. graph_memory already exceeds the file-count warning, but its storage/index/snapshot responsibilities remain cohesive and this follow-up adds no production package or new production file.
- Fixture identity correction: qualified-name queries initially used nodes with no QualName. Adding QualName after InitNodeID made fields disagree with canonical IDs. Set qualified names before initializing IDs so the tests obey the production identity contract; no validator bypass or production change is needed.

## 2026-11-17 Shared rule engine and workbench

- Directory follow-up: CodeIndexUI has no YAML configuration support. Remove the automatic config.yaml loader and -config; expose --rules-dir. Remove --builtin-rules following the updated requirement: builtins start enabled and users disable them through the Web rule-management page, with process-local changes resetting on restart. The existing catalog package owns ResolveUserDirectory and the absolute path/source result: explicit override, existing executable/rules, existing startup-working-directory/rules, then executable/rules as a future save destination. Select one directory, including empty directories; never merge or fall back after invalid/unreadable candidates. Resolve without creating directories; user saves retain the existing lazy filesystem behavior. Rules live directly under language buckets, without a default user layer. Embedded rules, ID replacement and process-local policy are unchanged.
- Directory ownership: keep discovery in the existing filesystem-backed catalog package rather than adding a generic path utility or a second config loader. Both application composition roots call it; the scan engine receives frozen rules and never reads application YAML. Explicit MGSAST config paths are anchored by its config facade before selection. Skill discovery remains independent. No real application config or existing user rule file is rewritten or moved.
- Directory validation: normal-mode catalog, scanconfig, rulehttp and CodeIndexUI package tests pass, as do catalog race, portable-dependency and targeted vet checks. Coverage is 90.4%, 100%, 90.3% and 80.8% respectively. The real indexed rule HTTP regression takes 0.38 seconds and retains its existing short-mode skip; process-local policy/config preservation takes 0.01 seconds and remains a deterministic boundary test. No workspace-wide tests or frontend changes belong to this follow-up.
- Frontend ownership follow-up: relocate the complete rule UI into `cmd/codeindexui/frontend/src/rules` with relative imports. Remove the shared npm package, file dependencies and external-source Vite settings. Move rule editor, management, serialization and scan tests alongside this feature. MGSAST removes rule management and editing pages and keeps app-owned utilities; only backend Go rule capabilities remain shared. This supersedes the earlier two-host frontend composition below.
- Follow-up requirement: rule enablement is process-local. Initialize each Catalog from RuleConfig, retain optimistic revisions under a mutex, detach slices and remove configuration read/write metadata and storage. UI changes affect subsequent scans without creating or rewriting config.yaml or its lock; a new application restores startup defaults. User YAML authoring remains persistent. MGSAST management, identity and execution share one Catalog instance.
- Runtime-policy validation: targeted normal-mode catalog, scanconfig, shared HTTP and CodeIndexUI regressions pass; catalog race, portable dependency and targeted vet checks pass. Statement coverage is 91.4%, 100% and 90.3% for catalog, scanconfig and rulehttp. The real HTTP configuration-preservation/restart regression takes 0.01 seconds and stays in short mode as a deterministic boundary contract; no project indexing or external process is required by that test.
- Review follow-up: the directory-existence requirement concerns the configured user-rule storage directory, not a new filesystem detection rule. Keep the existing missing-directory-as-empty and invalid-directory error contracts.
- Extract the existing Session OS-lock mechanism into `pkg/filelock` (`Acquire`, idempotent `Close`, `ErrBusy`). User rule files and MGSAST Session locking share this implementation. Keep stable lock files to avoid unlink/reopen races; the kernel releases ownership on process termination. Propagate cleanup errors and keep optimistic revision checks.
- Preserve native root-only NODE candidates as one-node graph evidence with no edges, distinct semantic path IDs and their original evidence status. The shared results table also retains candidates without path evidence; absence of a path no longer hides a finding or enables an empty expansion.
- Follow-up validation: forced process termination recovery, abandoned catalog/configuration locks, stale revisions, complete Session regressions, real indexed source-only/sink-only HTTP results, 44 frontend tests, both shared hosts' builds/lint, targeted race/vet and Linux/macOS lock-package compilation pass. Windows lock statement coverage is 100%; Session coverage is 80.4%. The native HTTP regression takes 0.38 seconds versus 0.30 seconds before adding both zero-hop cases; forced process termination takes 0.06 seconds. No workspace-wide or browser visual acceptance is claimed.
- Move the original 84 MGSAST default YAML definitions into `ruleengine/builtin` with unchanged IDs and contents. The bundle is embedded, validated, immutable and identified by deterministic revisions. `ruleengine/catalog` composes it with the existing `rule.FileCatalog`; the engine depends only on a frozen RuleSet and borrowed query resources.
- Rule identity is the ID throughout selection, plans, findings and ownership. Same-name IDs remain independent. A user ID replaces the entire built-in definition; invalid overrides and duplicate source IDs fail explicitly. Source policy defaults to enabled and applies disabled IDs after merging.
- FileCatalog coordinates writers with an exclusive directory lock and optimistic revisions. User replacements record their reviewed built-in revision; upgrades require review without rewriting user definitions. Policy updates use only instance-local memory, with no configuration file dependency.
- Extract the actual MGSAST rule UI and public rule HTTP boundary into CodeIndex. MGSAST retains independent authoring, taxonomy validation and audit adaptation. Repository plan discovery uses native textsearch; CodeIndexUI borrows its current PreparedIndex without creating another graph session.
- Validation: catalog, bundle, source policy and HTTP coverage exceed 80%; deterministic engine, application, UI and embedded-host regressions pass. The existing root-package `TestScanNativePublication` fails identically on the untouched `7e073c49` worktree: it expects call-flow queries to trigger value-flow publication, which the current retry policy explicitly forbids. Keep its assertions unchanged and record it separately from the migration gates.

## 2026-11-16 Source-first diagnostic evidence

- Reuse the existing bounded source endpoint and line renderer in diagnostic evidence. Move `SourceContext` and `SourceLines` out of the graph inspector into one shared UI module, keeping dependencies directed from the inspector and flow results toward source presentation rather than importing the inspector back through the flow barrel.
- Source context and diagnostic JSON are sibling, independently collapsible sections, initially closed, without an outer original-evidence layer. Expanding source loads six surrounding lines and highlights the target line using the neutral theme. Prefer a valid boundary-edge location and fall back to a located diagnostic. Missing positions do not trigger guessed file reads; source errors leave JSON accessible.
- Source loading is lazy in the diagnostic dialog, cancellation prevents retired requests from replacing the current excerpt, and empty excerpts are reported as unavailable. Diagnostic classification, path selection, HTTP contracts and index contents are unchanged.
- Targeted validation includes diagnostic source loading, location fallback, missing and unreadable source, stale replies and cancellation, plus existing flow, graph/file inspection tests, frontend build and lint.

## 2026-11-16 Query-owned search limits and coverage diagnostics

- Replace the CodeIndexUI search response's merged `data_incomplete`, gaps, evidence and upgrade statuses with `diagnostics` grouped by the existing `call` / `taint` profiles. Each group retains native truncation reasons and independently calculates `coverage_limited` using the existing diagnostic-nature contract. Budget truncation does not imply missing evidence; missing evidence does not imply unfinished traversal. Both flags can coexist. Normal exclusions, complete no-path results and candidate paths alone imply neither limitation.
- Attribute response path budgets to the affected profile. Caller/callee results reuse the same backend classification. Preserve the actual nested `truncation` wire shape in frontend types rather than the former flattened fields. The native graph/rule/MGSAST query contracts and path selection are unchanged; no index rebuild is required.
- Reuse one neutral dialog and one evidence renderer with labeled call/data sections. Keep all limitation descriptions inside the dialog, preserve normal-filter disclosures and evidence contexts, and distinguish empty results caused by truncation from limited analysis coverage. Remove the replaced merged fields, completeness helper, accumulator gap storage and obsolete translations.
- Targeted validation covers independent query ownership, simultaneous limitations, normal filters, budgets, unchanged candidates, combined/data-only HTTP parity, actual Command/Output fixtures, frontend components/pages, build and lint. No full-workspace or paid-model tests are included.

## 2026-11-16 Neutral diagnostic theme and actionable access wording

- Use the existing white/blue-gray surface, border and text palette for diagnostic panels and their entry button, retaining disclosure indentation. Remove the yellow palette and obsolete filtered-only color branches.
- Missing access propagation evidence now explains that an access has not been bound to the value read/written, so that relation cannot establish a propagation path. Normal-filter records have a separate neutral title instead of repeating the missing-evidence label. Diagnostic classification and path proof remain backend-owned.
- Reuse the existing components and translations. Validation scope is targeted component/page tests, frontend build and ESLint.

## 2026-11-16 Diagnostics dialog hierarchy

- Reuse the existing native details/summary disclosure tree. Give top-level groups, individual access records and original evidence distinct borders, indentation and backgrounds; filtered records use a neutral palette even alongside warnings. Expanded bodies have a left guide and original JSON stays one level deeper. Keyboard focus remains visible.
- This is presentation-only: no changes to diagnostic classification, counts, grouping or query results. Targeted component/page tests, frontend build and lint are the validation scope.

## 2026-11-16 Request-source boundary access diagnostics

- Reverse traversal already stops value tracing at a bound request-source return and only reconstructs the entry context afterward. Access diagnostics ran before that boundary check and incorrectly reported incidental caller reads as missing propagation. Extend the existing access classifier using the current path state, without changing admitted edges or path proof.
- Normal filtering requires the exact noncandidate resolved request-source return and matching resolved Calls occurrence in this prefix, caller/file/position agreement, known return slot and no remaining return frame. Ordinary reads, writes, missing/ambiguous bindings, callbacks, asynchronous calls and budget diagnostics remain conservative. This is source-boundary exclusion, not proof that a field value propagated.
- Query contract is v53; the analysis/index contract is unchanged and no index rebuild is needed. Reuse the source-binding and call-frame predicates; no additional graph reads, model-specific field names, public DTOs or frontend filtering were added.
- Real easy/go semantic SQLite HTTP regression: Command keeps 2 call paths and 2 data paths; Request.URL accesses remain available as normal-filter evidence and no longer trigger data_incomplete. Repeated queries and combined/data-only propagation results match. The semantic provider may retain either repeated URL access at main.go:13/14; this change does not alter index occurrence handling. Go-sec-code Command/Output/Write regressions, targeted traversal/tool/contract race tests, MGSAST evidence consumers and go vet passed; full workspace and paid AI tests were not run.

## 2026-11-16 Diagnostic display deduplication

- Keep warning reasons in the existing dialog instead of repeating them in the result row. A category with detailed evidence no longer gets a second generic gap heading. Incomplete responses without reasons still expose a warning dialog.
- Group by reason, source location and accessed edge identity. Display the shared relation and scopes once; preserve every distinct prefix/target context in one folded original-evidence payload. Reuse edgeEndpointLabel rather than another node-ID parser. Different fields at one location remain separate.
- Explain unproven accesses as an evidence limitation, not a source-code error or invalidation of verified paths. Backend nature/completeness rules are unchanged. The live combined Command query reproduces two distinct prefixes for the same LSP-resolved Request.URL read at main.go:13; its metadata records location/type but lacks read-value binding. Retain missing evidence instead of inferring normal filtering from successful paths. Fresh fixture indexing does not publish the same access diagnostic.
- Validation: 69 targeted component/page tests passed, frontend production build and ESLint passed. The easy/go HTTP regression passed and the running service's combined Command response was inspected. No workspace-wide or paid AI tests were run.

## 2026-11-16 Diagnostic nature and query completeness

- Reuse the existing gap contract with `normal_filter`, `evidence_missing`, and `budget_truncated` nature. Unknown nature remains missing; truncation overrides filtering. HTTP, tool projections, pair/neighborhood completeness and MGSAST share the analysiscontract policy. Query contract is v52; no index rebuild is required.
- Receiver-selection filtering is limited to reverse traversal with an independently bound argument and matching resolved invocation, owner, occurrence, file and receiver span. It reuses the query-local call cache. Missing identity, candidates, callbacks, writes, other field reads and exhausted budgets remain gaps. No path scores, extra graph reads or data-to-call fallback were introduced.
- Remove the UI heuristic that treated access gaps as harmless merely because another path existed. Backend nature controls the existing diagnostics dialog; incomplete queries display concrete reasons and locations. Mixed normal-filter and missing evidence remain incomplete.
- Targeted Go tests with race detection passed for policy, traversal, flow results, tool projections, contracts and rule path matching. HTTP short tests and actual Go/C++ integration passed; Cmd.Output retains 2 call paths and 2 data paths without receiver-selection incompleteness. Frontend 72 targeted tests, build and lint passed. Targeted Go vet passed. No workspace-wide or paid AI tests were run; browser visual acceptance remains manual.

## 2026-11-16 Shifted endpoints and synchronous call consistency

- Value endpoints may shift for usability. TargetOrigins retains the original-root alternatives for each actual sink; native taint traversal checks path nodes and owned model binding evidence before spending a result slot. Directly selected shared sinks remain valid alternatives. Unresolved boundaries and query truncation remain incomplete evidence.
- The valueendpoint package owns origin projection, reused by WebUI and pathmatch. No application-side whitelist, duplicate traversal, proof category or persistent cache is added. Query contract v49 invalidates older results; Go extractor revision 96 invalidates graphs without actual base receiver identities.
- Native synchronous bindings are checked independently against Calls through GraphView using existing permissive call-frame matching. Known same-occurrence target or position conflicts are excluded. Missing calls, candidate calls and exhausted validation budgets keep candidate proof and located diagnostics. Missing IDs are not made mandatory for ordinary call queries.
- Evidence is cached per caller only inside one traversal snapshot. Validation has its own bounded allowance from the existing edge/state budgets; it does not recursively search each path. Truncated evidence cannot establish a conflict or non-reachability. Callback, async and shared-state relations continue using their existing models.
- Targeted query, resolver, endpoint and rule packages pass, and native traversal race coverage is above 80%. Real Go SQLite/HTTP regression retains Command's two call/three data paths and Output's two call/two data paths, excludes SSTI and unrelated Write upstreams, and checks both receiver identities. No new command-input-to-stdout proof is assumed.
- MGSAST tools and graphruntime tests, graphindex adapter short tests, and selected real SQLite verifier argument-slot positive/negative cases pass. Heavy adapter suites encountered a shared-fixture WAL lock and timeouts; these are not reported as complete integration acceptance. Workspace-wide and paid AI testing remain unrun at the user's request.

# 2026-11-16 Return binding origin refinement

- Return-source materialization reuses parser basetypes.ReturnBindingOrigin after resolving the exact call target. Fully identified assignments may advance from ast_inferred to ast_resolved; candidate/opaque propagation and incomplete identities retain their original grades. Ordinary call matching and ValueProof classification are unchanged. Go/Java extractor and resolver revisions invalidate earlier origins; affected indexes require rebuilds.
- Targeted parser, resolver, contract and query tests plus vet pass. The real SQLite-to-HTTP go-sec-code regression confirms the safe GetQuery return binding is ast_resolved and retains two call paths and three data paths without SSTI cross-caller paths. A path can still score 0.7 when another edge (for example an AST-only call in the semantic-disabled fixture) remains inferred; assignment refinement does not override the weakest-edge policy.

# 2026-11-16 Data propagation results and proof ownership

- ValueProofOf owns value-carrier detection and propagation grading. Public flow projection consumes that proof and applies endpoint bindings; removed its duplicate value-candidate classifier. Request-source categories and value-carrier kinds are shared with traversal rather than copied. Owned request returns retain their source-origin meaning; an opaque Calls-to-ReturnsTo bridge cannot independently prove propagation.
- Taint paths without value carriers are rejected before result collection, so they do not consume path limits. Unresolved execution-only branches retain diagnostic evidence, but no data potential path. Data zero-hop queries return no propagation; call/graph identity queries and native raw FlowData access-relation traversal retain their prior behavior. Ordinary call identity matching is unchanged.
- Removed execution_context_paths from WebUI DTOs, scope filtering, merge/retention/limits, frontend types, translations and rendering. Call-flow execution_only remains part of its existing contract. The Rule TF materialization guard remains defensive against independently supplied execution-only input rather than implementing a second data classifier.
- Query contract v48 invalidates stale classifications without changing parser/index facts or requiring index rebuilds. Memory/SQLite tests cover pair and forward/reverse neighborhoods, pure calls, zero-hop, result limits and path references. Independent call-flow consistency validation remains planned.
- Public FlowData path requests compile to the same propagation policy as FlowTaint, preventing raw access/execution branches from consuming propagation limits. Native raw FlowData relation traversal remains separate. Root outcomes require a propagation path rather than merely adjacent edges; missing/unresolved evidence remains incomplete. Targeted graph/query, Rule and MGSAST evidence consumers pass, together with the 54 frontend tests, build, lint, race and vet checks. The real go-sec-code query retains two call paths and three propagation candidates without either SSTI caller.

# 2026-11-16 Reverse value-flow invocation isolation

- Follow-up: a return without a call site now retains its explicit caller as a partial context. Reverse argument and execution branches cannot cross to another caller; same-caller arguments remain eligible without inventing a call-site identity. Partial contexts consume the existing depth budget. Ordinary Calls matching and value-proof classification are unchanged, as requested. Query contract v47 invalidates earlier results; persisted indexing facts are unchanged.
- Reverse traversal now checks ordinary Calls against the active return invocation before a request source is found. Matching Calls consume that frame consistently; known unrelated callers are excluded without generating a warning for each sibling invocation. Existing argument, return and source discovery mechanisms remain authoritative.
- Extended the shared-formatter regression to reproduce both unrelated template callers before the fix. A real go-sec-code SQLite-to-HTTP query preserves safe/unsafe DigHost data paths and rejects both BadTemplate handlers: two call paths and three data paths remain. No parser facts or index schema changed; query contract v46 invalidates prior query results without requiring index rebuilds.
- This implements the invocation-isolation fix only. Independent call-flow consistency validation remains planned.

# 2026-11-13 Bounded staged value-flow discovery

- Keep discovery and optional value-flow expansion in the existing enrichment capability. Start node, edge, candidate and fanout discovery at conservative defaults capped by the caller's explicit limits; increase only exhausted dimensions, with at most four read passes and one final expansion/query retry. Rule depth, extraction complexity and parser limits remain unchanged.
- A complete superseding discovery can clear earlier discovery truncation. Exhaustion at the configured hard limit retains the final native loss; mixed backend failures, cancellation and unsupported semantic mechanisms are never converted into success or unrestricted retry. The final discovery snapshot and truncation continue through the existing discovered-upgrade path.
- Targeted enrichment and Rule Engine packages pass, including race checks and vet. Tests cover bounded growth, hard-limit loss, backend failure, cancellation and the four-pass cap. No new public protocol, package or graph traversal implementation was added.

# 2026-11-13 Rule-owned path retention (implemented)

- Fixed the ownership boundary rather than introducing shared audit tasks or token pooling. Every retention policy now respects `Candidate.GroupKey`; strict had ignored it. Exact selection uses a composite group/path key so caller context is never folded into path topology or lost through separator ambiguity. No package, public field or query entrypoint was added.
- The Rule adapter now supplies strict with the same validated rule name/mode/locate/verify and root/query-shape boundary used by all/conservative. Unique rule names are already enforced at the Engine boundary. Each retained Finding remains one original rule-owned match with its own guidance; selection neither assigns another rule's path nor combines rule duties. Strict still selects a representative within that group by ordered nodes/edge kinds; best still intentionally selects one path per endpoint pair. Those policy semantics were not changed into lossless evidence aggregation.
- Regression covers R1 matching P1/P2 and R2 matching P2/P3 across all four policies, same-rule duplicates, input reversal/immutability and separate query roots/shapes. An actual native Engine scan exercises shared graph matching, BindRule and public collection for two rules matching the same path. The old cross-rule strict test was separated into within-rule representative selection and independent ownership assertions.
- Targeted acceptance: 198 engine/pathdedup tests/subtests plus 10 MGSAST WebUI consumer tests passed, no skips and no short mode. Changed function coverage: selectExact 88.5%, retainPaths 86.7%, retentionGroupKey 86.7%. Production callers were checked: Rule, WebUI and verifyctx; verifyctx uses conservative and is unaffected by the strict fix. Existing package boundaries and dependencies remain unchanged.
- Same-index replay with the same 84 archived rules: raw 83, default conservative 82; all 82; best 70; strict 78 (previously 54). Strict restores all 54 lost rule-associated relations and now retains 153/153 relations and all 31 matched rule names. All policy outputs are original raw findings, with zero foreign matches and order-independent selection. Best still retains 143/153 relations by its documented within-rule endpoint selection; it is not a coverage-preserving policy. Strict's 153 relation metric does not establish preservation of every binding alternative, because its within-group key remains node/edge-kind based.
- SQL/command taint rules remain incomplete with no runtime error. This increment did not change search matching, model prompts, budgets or token handling, and performed no paid call or full-module test. Before these edits, commit `22bf4aaa` checkpointed the prior conservative default change. Temporary replay data: `gobuild/codeindex-rule-owned-project.json` and `gobuild/policy-selections.json` (not committed).

# 2026-11-13 Rule default conservative retention (implemented)

- Rule Engine defaults now use `PathRetentionConservative`. The no-config constructor and both config factories share that default; explicit `all` remains supported. A production selection regression checks ABCD plus BC plus ACD: default selection keeps ABCD and ACD, while explicit all preserves all three. MGSAST's runner already inherits this default unless the caller supplies a policy.
- Targeted engine/pathdedup regression: 182 tests/subtests passed, no skips. Read-only replay of the same 84 archived rules on the existing go-sec-code index returns 83 raw findings and 82 selected with the new default; the same two SQL/command taint rules remain incomplete without runtime errors. No paid requests or full module tests were run.
- Frozen-input comparison: all 82 / 153 associated relations; conservative 82 / 153; best 70 / 143; strict 54 / 99. Baseline associated relations are 153. Best loses 7 global relations as well as 10 rule-associated relations; strict preserves global relation coverage here but loses 54 rule-associated relations because selection can collapse findings across rules without retaining every association. Input reversal produces the same selection for all four policies.
- This sample has no proper contiguous shorter node-and-edge-kind path among the selected paths, so conservative cannot reduce the count through long-path containment. The four equal-topology alternative pairs retain return-usage or module/resolution/provenance differences. No lower candidate count or token reduction is claimed solely from changing the default. Replay output: `gobuild/codeindex-conservative-default-project.json`.
- Checkpoint before this default change: `ff1b6007`, preserving the prior query identity fixes. The MGSAST Rule audit page also needs a matching default because it explicitly sends its selection; its implementation record is maintained in MGSAST.

# 2026-11-13 Query identity review fixes (implemented)

- Added `graph/graphquery/edgeidentity` as a shared low-level normalization capability for native traversal and public evidence DTOs. It does not introduce a query facade or change parser-owned persisted identities. Existing `StableEdgeSignature` is unsuitable here because query candidates and dynamic bindings must remain distinct and serialization failures must be reported.
- Evidence identities retain projected bindings, candidate evidence, framework registration/runtime/status, return usage, unknown metadata, source positions and resolution attributes. Coverage removes invocation positions only for Calls. Public path/edge IDs, evidence-map keys and references use evidence identity rather than coverage identity. Sequence components are length-prefixed, including canonical node IDs containing control characters.
- Valid resolver explanations and semantic-provider labels are annotations, not separate coverage branches. Deduplication unions those annotations and Vias without mutating graph edges. Origin remains the confidence authority; candidate/proof metadata and unknown fields are preserved. Malformed annotations and non-serializable metadata return `ErrInvalidMetadata`; they never receive pointer-address IDs or silently establish coverage. Legacy DTO retention preserves records with an empty identity independently.
- Native edge identities are cached only inside one query; ranking computes path keys before comparison. Public projection uses its own local DTO cache. There is no global cache of graph pointers across revisions. Only semantic metadata requires canonical JSON, with a typed-object fallback for Memory/SQLite consistency; full-edge JSON and long explanation text are excluded from identity calculation.
- The public call adapter also uses the shared evidence key instead of endpoint/file/line deduplication. The old FindCallees occurrence-count assertion was aligned with the requested call-coverage behavior. New forward/reverse tests preserve same-line alternatives with different columns/slots; raw outgoing reads still retain every invocation position. Query contract advanced to `codeindex-query-v45` to invalidate incompatible cached query results, without rebuilding or rewriting persisted facts.
- Acceptance: 614 tests/subtests in the six affected packages plus 103 selected queryserv tests passed, with no skips; this is targeted regression, not a module/workspace full run. New shared identity coverage is 94.3%, native identity/cache functions 100%, evidence materialization 83.1%; flowquery whole-package coverage remains 64.7% and is not claimed as fully covered.
- Read-only replay of the existing go-sec-code index and the same 84 archived rules: raw 83, exact dedup 82, selected 82 (previous selection 78). All 153 rule-associated relations remain. A separate canonical comparison retaining all exported semantic edge fields/metadata except validated annotations and Calls occurrence positions retains 155/155 facts (previous selection 153/155). Restored alternatives include assigned-versus-condition return usage and module/resolution/provenance differences. This metric is not exhaustive path or vulnerability correctness proof. SQL/command taint rules remain incomplete with no runtime error, as before.
- Local benchmark, 512 Calls each with a 1 KiB explanation, three runs, medians: checkpoint full JSON 964,578 ns/op and 1,504,698 B/op; new cold semantic identity 148,303 ns/op and 184,977 B/op; warmed query-local cache 26,574 ns/op and 50,656 B/op. This measures local identity work only. No paid model calls or token-saving claims were made. The checkpoint before these fixes is `eff78d2d`.

The following entry records the earlier implementation; its exception policy, public identity description and v44 version are superseded by the review fixes above.

# 2026-11-13 Query filtering and call coverage convergence

- Native query evidence identity now retains source columns, binding metadata, candidate markers and structured edge fields. This is a query-evidence identity, not a replacement for the parser-owned persisted structural/overlay identities. Vias remain excluded as required by the edge contract. Unsupported private metadata prevents merging rather than discarding an edge. Projection kinds no longer receive an endpoint-only identity or last-writer preference.
- Forward and reverse candidate expansion apply existing kind/family/layer and Origin selectors before candidate budgeting. The potential-state gate is checked separately from the unresolved parent state. Eligible overflow remains truncated; multiple eligible candidates remain potential alternatives. An empty eligible frontier avoids a node lookup.
- FlowCall path traversal converges only EdgeCalls that differ in source location, call-site ID or occurrence identity. All remaining edge fields and metadata must agree, including Origin, candidate state, receiver/slot/framework/dynamic semantics. Convergence happens once per scoped frontier before fan-out, edge, state and path budgets; the representative remains an original source edge. FlowTaint, non-call relations, raw graph reads and persisted facts keep occurrence-specific evidence. Different intermediate branches, roots and endpoint pairs are not collapsed by this operation.
- Path merging uses query evidence identity and checks duplicates before declaring path-budget exhaustion. Public flow evidence IDs also include the existing EdgeInfo.CoverageIdentity and query resolution state, avoiding ID collisions between binding/state alternatives. QueryContractVersion is now codeindex-query-v44 so revision-scoped consumers cannot reuse v43 query results.
- Implementation stays within the existing traversal and flow-query responsibilities, adds no package or interface dependency, and does not move model-input pooling into CodeIndex. The traversal package is already above the file-count warning threshold; edge identity is one internal traversal responsibility, not a new orchestration layer.
- Acceptance: 579 tests/subtests in traversal, pathdedup, flowquery, toolscontract and Rule engine packages, plus 98 selected queryserv tests/subtests, pass without short mode or skips. Traversal statement coverage is recorded in the accompanying acceptance report. No module/workspace full suite or paid model call was run.
- Read-only re-scan of the existing go-sec-code SQLite index with the same 84 archived rules: raw findings 94 -> 83, final coverage selection 78, and all 153 rule-associated relation identities retained in both raw and selected output. The two pre-existing incomplete taint rules remain visible. These counts establish result filtering behavior, not model token savings or vulnerability correctness.

# 2026-11-12 Unified catalog return consumption

- Factory and method adapters retain complete return_types rather than a separately maintained scalar result. Factory receiver inference and query seed receiver inference share langmeta.ReturnSignature.ReceiverAt for slot selection, package identity, await and success projection. Binding facts carry their zero-based return slot so secondary or missing results cannot inherit the primary receiver identity.
- Qualified Go pointers, Java/C# generics, JavaScript/TypeScript await carriers, and Rust Result/Future projections retain their catalog contracts. Cross-language adapter tests cover actual catalog entries and negative evidence cases. Existing scalar AST node metadata is a separate graph contract and is unchanged.
- Parser contract revision 118, Go extractor revision 94 and resolver rule revision 117 invalidate older graph decisions; catalog revision/fingerprint changes also participate in freshness checks. No persisted-data migration or compatibility alias was introduced.
- Targeted callresolution, calltarget, query seed and analysiscontract tests pass without short mode. No full workspace suite was run.

# 2026-11-10 Compact symbol identity projection

- NodeInfoFromNode now retains TypeName and ResolutionState in compact output, matching the existing evidence projection. Consumers must not infer receiver identity from names when these facts are unavailable.
- Query contract is codeindex-query-v43. Parser analysis revision 117 invalidates graphs built before the imported-call package guard and typed tar reader return correction; rebuild affected indexes rather than migrating persisted facts.
- Targeted queryprojection, toolscontract, queryserv and analysiscontract tests pass: four packages, 541 passing test events, one existing opt-in skip. This is not workspace-wide acceptance.

# 2026-11-09 Portable Rule execution diagnostics

ExecutePlan separates completed queries with retained semantic gaps from execution failures. Native pair/root states and raw evidence remain unchanged in `diagnostics`, with code `rule_evidence_uncertain`. Only complete preparation, matching snapshots, nontruncated evaluated queries and complete node materialization qualify. Backend errors, endpoint loss, missing nodes, unevaluated outcomes and truncation still fail execution. Existing finding-only APIs retain their uncertainty error contract. Consumers must not interpret a completed execution receipt as proof of exhaustive paths or vulnerability correctness.

## 2026-11-09 Final migration acceptance complete

The complete CodeIndex retry passed 138 packages and 9,907 test pass events in 1,504 seconds, with 16 existing skip events, using `./... -p 2 -count=1 -timeout=60m`. The earlier 30-minute package limit stopped the indexer after 1,800 seconds; that complete command remains failed. The retry kept the same source behavior, test scope and assertions, and the indexer completed in 1,441 seconds. Skip events include packages without tests, existing symlink permissions, an optional historical index comparison and the opt-in Go type-analysis integration gate.

MGSAST's final complete command also passed, alongside the cross-consumer race matrix, frontend checks and all five architecture guards. The eight-shape controlled benchmark preserves scanned-node/edge counts; full shared evidence retains a measured allocation cost. The migrated path-security, extractor and SARIF documentation now describes native ownership and removes pre-existing encoding damage. The closed plan and detailed measurements are in `mgsast/TODO/[已实施]Graphprov移除与CodeIndex统一查询实施方案.md` and `Graphprov统一查询迁移验收记录.md`. Older sections below retain their historical state and are superseded by this final result. No real Provider was invoked.

## 2026-11-09 Shared evidence materialization allocation review

The migration acceptance now compares real SQLite requests across native queries, Rule, WebUI and the model evidence adapter. A reconstructed comparison against CodeIndex 852b0cbc uses the same current parser/semantic dependencies and fixed query workloads; it is not a claim that the complete historical environment was preserved. The newer public response includes shared node/edge evidence, full snapshot identity and effective options that the earlier response did not provide. These additions explain part of its allocation cost.

Allocation profiling located avoidable wide EdgeInfo copies in the materialization deduplication map. That map now keeps pointers to already detached DTOs and copies only when emitting the sorted catalog. No reader, lease or borrowed service escapes, no second traversal is introduced, and path objects retain their own unmodified IDs. A new regression retains separate call sites and argument slots while checking complete edge equality; targeted native race passed 25 events across two packages. Final benchmark and complete-module outcomes are recorded in the MGSAST migration acceptance record.

## 2026-11-09 Native query and Rule ownership fully adopted by MGSAST

MGSAST removed the remaining Graphprov implementation and all consumer imports. Rule, WebUI, model evidence and verifier context now use the same public Session/query service; the HTTP layer owns only response projections. Existing raw/base/overlay precedence remains unchanged: duplicate structural relations keep base provenance. Publication identity and actual value paths, rather than a forced enriched provenance marker, validate this behavior. Application-level targeted eleven-language overlay and concurrent project-owner replacement regressions passed.

Complete-scope execution passed 137 packages before the indexer exceeded the first command's 20-minute deadline. A complete, unfiltered indexer retry under the repository's 30-minute setting passed 3,907 events with one existing skip in 1,434 seconds. This is supplemental coverage, not a successful first command. A subsequent strict-read architecture check found one missed native edge-kind read in valueflow collection. It now calls ReadEdgesByKindStrict; new negative tests retain backend errors and reject absent origins, and the complete affected package passed 30 events. The five architecture guards passed without changing parser behavior, fixtures, budgets or performance thresholds. Final MGSAST consumer acceptance is tracked in its migration ledger; no Provider was called.

The existing 64-node public call-path benchmark was run in isolation with three 100ms samples and allocation reporting. Median Memory cost was 2.548ms, 2,175,730 B and 10,476 allocations; SQLite was 11.916ms, 3,603,977 B and 44,320 allocations. All samples scanned 64 nodes and 63 edges and returned one path. No comparable pre-migration time/allocation sample exists for this run, so these values establish the current baseline without asserting an improvement.

MGSAST complete-scope consumer acceptance finished with full retries of its three failing packages: native index adapter 151 events, scripts ten events (one opt-in Provider skip), and WebUI 525 events including all eleven native HTTP language cases (two existing environment skips). Both main CLI entries compiled. Its source HTTP boundary was corrected to preserve 409 for a missing project and 503 for an unavailable query owner; twelve race events passed. Original failed module commands remain recorded as failures; supplemental counts are not accumulated as new unique tests. Cross-consumer metric completeness and comparable historical performance remain separate acceptance work.

## 2026-11-08 Native flow expansion evidence shared by consumers (in progress)

The enrichment package now owns native flow retry eligibility and discovery-loss retention. Rule execution and WebUI native flow queries share that policy. Conflicts and unsupported mechanisms prevent automatic expansion; unrelated unassigned root branches do not suppress an otherwise eligible pair. Positive verified/candidate paths prevent unnecessary expansion. Discovery truncation preserves positive paths, converts complete negative pairs/roots to incomplete, keeps missing endpoint states distinct and deduplicates the retained gap. Requests pinned to a native snapshot remain the caller's immutable query rather than being silently upgraded.

Focused race acceptance of graph/enrichment and the root ruleengine package passed 78 test events across two packages with no skips. Related MGSAST native-context and lifecycle tests remain consumer acceptance, not proof of complete module migration. The full module run previously in progress was stopped after the user reiterated targeted-only testing; it is not a passing result. Full CodeIndex and MGSAST tests remain deferred until the remaining application WebUI, index-owner and legacy Graphprov removal edits are complete. No performance threshold, evidence gate or test fixture was weakened for this migration.

## 2026-11-08 Native ScanEngine consumers and behavior acceptance (in progress)

`ruleengine/engine` now owns all public scan entry points, frozen-plan execution, diagnostics, deduplication, sorting, retention and extraction. Its focused race run passed 126 tests with 86.2% statement coverage. Legacy mocked CF/TF assertions were replaced by actual native memory-graph traversals, including single-ended queries, missing endpoints, disconnection, sanitizers, language filters, gadgets, sink enumeration and kind/regex filters. The application corpus tests now consume native Finding and native execution evidence rather than Graphprov projections.

The native SQLite rule corpus passed all eleven language cases (12 test events including the parent); go-sec-code/DVWA focused cases passed 24 events. After removing legacy endpoint/entrypoint query adapters from these assertions, the affected Go graph regressions passed another nine events. These are targeted runs, not final module acceptance.

Explicit flow budgets now survive policy defaults and map to native query options without losing the requested snapshot. Native enhancement publication and base-overlay projection share `graphquery.MergeNodeCompleteness`, retaining both old and new diagnostics and failing publication on corrupt metadata. Optional enhancement unavailability uses the native sentinel throughout adapters; joined genuine backend failures remain visible.

The entire application scanengine directory is now empty and all old Go imports are gone. Native valueflow fixture/rebuild/search tests and benchmarks moved to indexprep/valueflow without weakening their assertions; six focused events passed and benchmarks were not executed. Native code occurrences retain independent same-sink matches and unbound locations. The remaining generic Graphprov query bridge belongs to mgsast/graphprov/codeindex; its retired Rule-specific entrypoints were deleted. The bridge and composition root passed 122 race events. A complete non-race application overlay matrix passed 145 events in 284 seconds; the earlier race timeout is not counted as passing. A production SQL-injection integration case and the application architecture guard passed under race. Remaining Graphprov/WebUI query and DTO adapters still prevent declaring the overall migration complete; production edits must freeze before full suites. No Provider requests were made.

Full-module acceptance exposed a representation regression in the new completeness merge: the enriched-node clone collapsed initialized empty AccessScopes into nil, so paged and whole-catalog overlay reads differed. The fix uses slices.Clone for scopes and nested grants, preserving nil/empty shape and snapshot isolation. New table cases cover nil, empty, nil/empty grants and mutable nested grants. The original pagination assertions remain unchanged; four focused native packages passed 74 race events. The first full run was stopped after this confirmed failure and is not a passing baseline; final full acceptance must restart from the corrected source.

## 2026-11-08 Complete ScanEngine ownership migration (in progress)

The migration scope now includes the entire MGSAST scanengine subsystem. Portable source extraction, SARIF, fixture validation, scheduling, finding projection and bounded enhancement/retry belong to CodeIndex. Existing ruleengine matching and preparation packages remain authoritative; their policies must not be copied into another scanner. The destination is ruleengine and its capability-specific subpackages, not a second scanengine implementation. MGSAST keeps its YAML corpus, corpus acceptance tests, model review and audit-specific orchestration/report adapters. No production CodeIndex package may import MGSAST or depend on its filesystem layout.

Implementation order: move independent extraction/SARIF/fixture capabilities and their tests; move native finding and execution contracts; unify scheduling and bounded retries; migrate application consumers; remove old Graphprov/query/scanengine entrypoints only after checking references. Filesystem containment moves to pkg/pathsecurity as the single shared implementation required by extraction. Rule corpus tests stay in MGSAST and exercise the public CodeIndex fixture API. During this increment run targeted tests and necessary compilation only, with no agents; freeze all production edits before the final two-module full acceptance.

The previous increment moved format and matching authority but did not migrate the complete engine: MGSAST still schedules rules, implements retry/fallback branches and projects legacy DTOs. The independent ruleengine.Scan API is not yet the sole MGSAST runtime entrypoint. These are remaining migration tasks, not evidence that the whole scanengine directory is application-specific.

## 2026-11-08 Portable rule contracts and backend snapshot identity (in progress)

Candidate materialization now belongs to ruleengine/pathmatch: native evidence nodes are reused, missing IDs are batch-read once under the pinned snapshot, and candidate evidence is detached from siblings. NODE composition belongs to graphmatch.Execute. CODE occurrence preparation/composition belongs to ruleengine/codegraph, reusing codematch, codeanchor, valueendpoint and pathmatch; it retains text occurrence indexes and independent occurrence-pair queries. This boundary avoids placing source-range interpretation or traversal policy in the public root. The public ruleengine.Scan entrypoint accepts the caller's shared queryserv.Session and source inventory; it never owns index writes, a Provider or the rule corpus.

This public-engine increment passed complete non-short CodeIndex acceptance: 9565 pass events in 127 tested packages, four existing skips, zero failures, 1873 seconds. The log is mgcodesec-test-4268.json in the local Temp directory. Native Rule/contract race regression passed 583 events in fourteen packages; additional state-boundary regression passed 102 events. Root, graphmatch, pathmatch and codegraph statement coverage is 98.4%, 99.6%, 98.4% and 94.3%, respectively. Native vet passed. These results cover the standalone public engine, not the remaining application Graphprov DTO/custom-provider/upgrade migration. The preparation results below are historical snapshots.

The corrected preparation snapshot passed complete non-short module acceptance: CodeIndex 9458 pass events in 126 tested packages, four existing skips, 1764 seconds; MGSAST 8247 events in 200 tested packages, thirty existing skips, 1094 seconds. Related native/application vet and both module diff checks pass. These results close the preparation increment, not the standalone Rule executor or Graphprov migration.

Next boundary decision: path annotations and materialized candidates belong in the existing ruleengine/pathmatch capability, using only native NodeInfo/EdgeInfo and public catalogs. CODE occurrence preparation/composition will borrow the same native source and preserve independent occurrence/slot contexts. The ruleengine root will remain a thin public composition entrypoint; model review, application Finding/report assembly and the YAML corpus stay in MGSAST. Native preparation/flow implementations must be reused, with no second traversal, backend owner or copied application GraphProvider.

Full-module acceptance exposed a real policy regression in the first NODE preparation migration: CF sink-only enumeration had been replaced with single-symbol identity admission, losing the C execve, C++ popen, Java ProcessBuilder and Go filepath.Join cases. Native endpoint.Discover now owns declared-expression exploration, reusing the bounded pattern catalog while keeping paired/source identity resolution strict. Explicit kind filters override the callable default; package filters remain conjunctive. Real C/C++ indexing regressions and the unchanged application Rule corpus acceptance pass. No language/API allowlists or Rule YAML changes were introduced.

Preparation now pins the borrowed owner's snapshot identity and preserves failed value-context requests, partial results and original error identity. Backend failures cannot be suppressed as a harmless one-hop depth boundary. Catalog enumeration retains same-page partial evidence, rejects foreign continuation snapshots and respects oversized-page budgets. Thirteen native packages passed 485 complete race events; endpoint coverage is 99.0%, graphmatch 99.5%, valueendpoint 97.2%, and rule 82.4%. Application propagation to structured execution/report evidence is being accepted separately.

The first full native attempt used an insufficient 20-minute package timeout and failed in the long indexer suite; its resource baseline also exceeded the unchanged 15-second index-time limit under overlapping module workloads. Isolated resource acceptance passed all three events in 21 seconds overall. A new full native run uses a 60-minute package timeout; it has not yet completed. These records do not establish whole-engine completion.

Native NODE preparation now belongs to ruleengine/graphmatch. The public Prepare API composes existing symbol, catalog and value-context capabilities within the caller's lease, preserving scoped identities, diagnostics, partial failures and every external source/handler context. A real Memory regression reproduced the former TF single-value map overwriting handler-a with handler-b; the native multi-context preparation and its production application consumer preserve both. Thirteen native Rule/contract packages passed 463 race events; graphmatch covers 173/174 statements (99.4%). Six complete application packages passed 409 race events. These are package-level acceptance snapshots, not full-module or root-engine completion.

Native edge detachment now has one CloneEdgeInfo implementation, also used by flow/boundary cloning and external prefixes. A mutation regression reproduced CandidateEvidence.Supports sharing across the application edge projection; deep cloning fixes it. The old query-adapter mapper moved to the temporary Graphprov DTO boundary rather than being duplicated. Native clone/entrypoint packages passed 76 race events; application projection/query-adapter packages passed 168. The subsequent 463/409 joint snapshot includes these fixes.

Native EndpointFilters.Allows acceptance completed: eleven Rule packages passed 387 race events, with the migrated filter at 15/15 statements (100%); five complete application packages passed 343 race events, including real Rule fixture scans. No Rule matching policy remains in the application's nil/node filter adapter.

Next package boundary: ruleengine/graphmatch will own NODE rule preparation using the existing native symbol, external entrypoint and value endpoint operations. Its preparation API borrows only their public read capabilities; it must not create a runtime or accept a renamed application GraphProvider. Native endpoint contexts retain external source, handler, prefix and explicit slots separately. Application consumers will map DTOs only, and the standalone scan scheduler/CODE composition plus optional preparation ownership remain separate unfinished steps.

External-source acceptance completed: eleven native Rule packages passed 374 race/coverage events, with entrypoint at 100%; nine complete application packages passed 999 events and two existing skips, including the eleven-language native HTTP matrix (597 seconds). The old custom-provider adapter now compiles selectors, checks identities and selects relation kinds through the same native policy instead of retaining a second implementation. It remains a query-DTO adapter and is not claimed as retired.

A further failure reproduced admission of an initial catalog with no snapshot identity: the query performed all three reads and returned a joined entry as complete. Native resolution now rejects that unknown identity before reading relations. The fresh native thirteen-package race/coverage run passed 751 events with one existing skip; four application packages passed 310 race events. The entrypoint package remains 139/139 statements (100%). Native Rule vet and scoped production diff checks passed before this final guard; latest scope checks still need refreshing.

Endpoint kind/package matching is moving to the native Rule definition's Allows method, preserving the existing exact kind and substring package semantics. It accepts only scalar identity fields, so neither application graph DTOs nor an application matcher enter the public rule package. The remaining application function is a nil/node adapter; acceptance is running. The standalone root executor, graph preparation orchestration, preparation contracts, and legacy graph provider deletion remain pending.

Latest pre-v42 joint acceptance completed: 747 pass events in thirteen native packages under race/coverage (one existing skip), and 986 events in nine complete application packages (two existing skips), including the eleven-language native HTTP matrix. All portable Rule packages meet the 80% coverage gate; codeanchor is 97.0%, valueendpoint 97.2%, pathmatch 100%. This is not whole-module or standalone-root-engine acceptance.

Transient traversal orientation now belongs to EdgeInfo using the existing native FlowDirection enum; the duplicate Graphprov enum was deleted and all consumers use the native owner directly. Query contract v42 separates this transport shape from earlier cached projections without a database migration. JSON/flow-copy and application edge mapping regressions cover forward/reverse/unspecified direction while preserving persisted relation provenance. Native query/tool packages passed 376 race events with one existing skip; five application packages passed 317 race events.

The next portable boundary is ruleengine/entrypoint: HTTP/contract/config selectors join the existing public source, relation and exact-handler catalogs within one borrowed service. Source and relation pages are explicitly bounded; partial pages remain incomplete evidence. Diagnostic text alone never establishes contract identity, and changed-snapshot relation/handler pages are rejected before joining. A structured incomplete error retains raw native reads across the remaining finding-only application APIs. Production native delegation is in place; final integration acceptance and retirement of legacy custom-provider entrypoint code remain pending.

The CODE anchor consumer snapshot passed 961 test events in eight complete application packages with two existing skips, including the eleven-language native HTTP matrix (643 seconds). Final native anchor coverage is 263/271 statements (97.0%). This acceptance predates the subsequent native Rule-flow and CODE compound-read changes and must not be relabeled as latest-source joint acceptance.

Native ruleengine/pathmatch now owns Rule-to-flow compilation and execution over QueryFlowPaths and QueryFlowNeighborhood. Its two production files preserve native partial results, selection incompleteness, exact identity, explicit slots, depth, confidence and caller budgets. Duplicate endpoint IDs retain the union of explicitly selected slots. The initial native race run passed 12 events at 100% statement coverage; additional moved depth assertions await the next joint run. MGSAST pair and one-sided consumers now delegate native Rule policy; temporary custom providers receive only DTO conversion. The native reverse/legacy backward spelling difference caused four unchanged application tests to fail and was corrected at that boundary; the corrected four-package complete race run passed 397 events. No graph traversal or backend owner was copied into this package.

The CODE pipeline's previously separate leases were reproduced with real alternating Memory graphs: pair execution used four reads, while one-sided execution used four to six. CODE now resolves text anchors and slots, executes flow queries and materializes findings inside one read pass. Optional expansion and coalescing remain outside it, and retry resolves text ranges again, including changed node IDs. Occurrence/slot contexts keep independent pair queries; an attempted batch collapse failed the existing per-occurrence assertion and was removed, without changing that assertion. Native snapshot and upgrade-success/failure regressions pass; the two complete affected application packages passed 195 events under race. Latest joint acceptance and the standalone root executor remain pending.

CODE range resolution and role binding now live in ruleengine/codeanchor; MGSAST Rule and WebUI use the actual native request/enums and retain only application node conversion. The package has five production files, one narrow native Source, and no backend/runtime ownership. Native race regression passed 46 events, including a real Memory Session, at 93.7% statement coverage. Four application consumer packages passed 16 focused events; eight-package complete application regression is still running. This does not yet establish coherent CODE anchor-to-flow execution or complete engine migration.

Boundary regressions reproduced two page-admission defects before correction: a changed-snapshot page could be appended when it also carried an error, and an empty failed continuation erased the accepted snapshot identity. Page identity is now checked before admission regardless of backend error, the previous catalog survives failed continuation, and joined errors preserve both revision mismatch and backend cause. Candidate truncation counts eligible overlapping nodes rather than unrelated file declarations. One test incorrectly assumed the native physical-path normalizer trims filename whitespace; that expectation was corrected rather than changing path semantics.

Next execution boundary: native ruleengine/pathmatch will own rule-to-flow request compilation and public flow execution using native DTOs. MGSAST will retain finding/report materialization during migration. The native matcher borrows a Service, never opens a reader, and uses QueryFlowPaths/QueryFlowNeighborhood as the sole graph algorithms. CODE preparation, query and materialization must share a read pass; optional expansion must run outside it and reprepare endpoints afterward. No replacement GraphProvider abstraction or reverse application dependency is planned.

The corrected frozen joint snapshot passed 684 test events in eleven native packages under race and coverage (one existing skip), and 956 events in seven complete application packages (two existing skips), including the eleven-language native WebUI HTTP matrix. Native valueendpoint now covers 208/214 statements (97.2%) after unifying source/sink normalization rather than retaining duplicated algorithms. Portable Rule go vet passed. Earlier interrupted runs and the reproduced HTTP failure remain diagnostic history, not successful acceptance. The root general executor, CODE anchors/enrichment and complete Graphprov retirement remain incomplete.

Joint application regression exposed an overstrict new endpoint gate: generic one-hop context can report only max_depth after native BFS has completely expanded root adjacency. Treating that as lost incident slots returned HTTP 400 for the real easy/go sink-only flow query. The actual failure reported reasons=[max_depth], depth=1; this was reproduced before correction. Direct-slot preparation now accepts only that complete-first-layer, depth-only boundary. Deeper discovery, missing/unknown reasons or depth, any resource-loss reason, and joined/backend/cancellation errors remain incomplete failures. Native memory facts exercise both source and sink depth boundaries, and the original WebUI assertion remains unchanged. Focused native race regression passed 67 events; the real HTTP case and application adapter checks passed three events in two packages. The interrupted joint runs are not acceptance; fresh joint reruns are in progress.

The native valueendpoint package now owns value-slot discovery and source/sink normalization, moved from MGSAST flowresolve. It consumes the existing public QueryGraphContext contract, not a graph-provider replacement. Remaining application wrappers preserve original node evidence by ID and lend the already active native service where available. Direct values, explicit slots, independent roots, bounded discovery and optional unavailable-capability fallback retain their existing semantics. A new boundary test exposed that slot collection accepted an unrelated edge kind carrying slot metadata; collection now requires the requested relation kind as well as direction and explicit presence. Truncated context is no longer accepted as a complete slot set: IncompleteContextError retains the full native context, snapshot and truncation. Native eight-package non-short race/coverage regression passed 271 events; valueendpoint covers 233/253 statements (92.1%). Application three-package race regression passed 210 events before the final relation-kind guard. The standalone general graph executor and complete migration remain pending.

The endpoint API is now implemented and used by the shared Rule adapter. Native seven-package race/coverage regression passed 211 events, and the corresponding five application packages passed 419 events. Before that increment, complete native joint race regression passed 1495 events in fourteen packages with two existing skips; complete application joint regression passed 1059 events in nine packages with two existing skips. These frozen snapshots differ and are not latest whole-module acceptance.

The next portable capability is ruleengine/endpoint: rule-specific endpoint admission and bounded pattern enumeration over the existing public symbol-resolution and node-catalog operations. Its source interface uses the native request/result contracts and is satisfied by a borrowed queryserv.Service; it owns neither readers nor query runtimes. Endpoint identity, diagnostics and incomplete selection remain distinct from graph reachability and vulnerability confirmation. This is not a renamed GraphProvider.

Portable CODE matching now has a standalone ruleengine/codematch.Execute API, reusing pkg/textsearch rather than duplicating filesystem traversal. A request carries rules, optional frozen plan files, and search bounds; results preserve input alignment, exact text evidence, endpoint roles, structured per-rule issues and shared accounting. Endpoint role definitions moved to rule; MGSAST no longer owns duplicate text-execution or incomplete-error implementations. Empty frozen inventories validate rules without rediscovering the tree. Native seven-package race/coverage regression passed 179 test events with one existing skip; the new execution package initially measured 94.8% statement coverage before additional issue/budget tests. Complete joint acceptance remains pending. The general graph executor and legacy DTO migration are still incomplete.

The previous full native race run found obsolete parity normalization after backend namespaces were introduced. Its failed comparisons are retained as failed acceptance, not a production path mismatch. The helper now validates full-identity/base-revision binding before normalizing backend ownership and local counters, while retaining overlay suffixes and complete evidence comparison. The corrected focused query-service run passed 58 events; a complete joint race rerun is pending.

The caller selected migration of portable Rule execution and formats, leaving the existing YAML corpus in MGSAST. ruleengine/rule, plan, evidencekind and severity now own the actual portable definitions and tests; callers import them directly. Corpus integration tests remain in the owning application. No CodeIndex dependency on MGSAST, model providers or Eino is introduced; an architecture test guards this boundary. Graph execution and CODE graph enrichment are not fully migrated yet, so these packages do not constitute the complete standalone Rule engine.

Equal local projection counters were incorrectly sufficient to identify unrelated backend snapshots. Memory and SQLite now implement ContextSnapshotIdentityReader with an opaque backend-lifetime namespace plus the current analysis revision. Read-only Memory clones and SQLite transactions retain their owner's namespace and frozen revision; writable staging clones own separate namespaces. Memory publication advances past both owner and staging counters. Reopening SQLite intentionally yields a new namespace because local projection counters are not persisted. No schema migration or content hash over the full graph is added. Existing overlays already compose the complete base snapshot identity and their detached fact hash. Query contract v41 invalidates old query caches without changing the base analysis-revision contract. Full latest regression remains pending; the preceding complete result below belongs to the earlier diagnostic-merge snapshot.

## 2026-11-08 Full regression after diagnostic merge fix

The latest complete non-short CodeIndex run passed: 9004 test events, 114 tested packages, four existing skips, 2378 seconds total; indexer completed in 2306.185 seconds. The resource baseline passed with its original threshold. The ordered diagnostic identity collector preserves evidence identity, first-observed order and metadata; no scope, semantic assertion or performance threshold was weakened. Earlier failures below describe preceding snapshots and are retained for diagnosis.

## 2026-11-08 Earlier full regression diagnostics

The first complete module run returned nonzero, but RTK truncated JSON at 10 MiB and its saved log at 1 MiB. The partial 5186-test summary is not a successful full run and does not identify every failure. A second complete run uses streaming JSON aggregation with explicit failure capture and a 60-minute per-package timeout. It has reported the existing TestFullValueFlowResourceBaseline/16 P95 assertion: 36.4636 ms versus the frozen 20 ms threshold. The resource workload calls the native traversal engine directly; this observation alone does not establish a shared query-service regression or an environmental cause. Keep the threshold unchanged and repeat the isolated workload after other indexing runs finish. The complete rerun is still pending; no full-module pass is claimed.

## 2026-11-07 Public flow-query convergence (in progress)

Native OutEdges previously capped bidirectional context before selecting outgoing data-flow facts. Incoming edges could exhaust the cap, hide outgoing value_flow/arg_of/returns_to edges and falsely report complete absence; a second adjacency read also duplicated work. It now filters the existing strict outgoing adjacency directly and applies the output budget after kind selection. Incoming context is untouched by this operation. Regression reproduced all four failures before the fix; 23 focused tests then passed, including Memory/SQLite parity, scope isolation, missing roots and truncation. Strict adjacency retains its full-read cost contract.

QueryLocalDataFlow now exposes the existing native outgoing local-data-flow operation with full snapshot identity and truncation, including overlay evidence. It is separate from complete source-to-sink flow search because the existing operations have different semantics; no second local traversal is added. Memory/SQLite parity, cancellation, stale identities and invalid requests passed focused regression. Query contract v40 includes this operation and an explicit hotspots collection in serialized native hotspot results; empty HTTP results retain an empty array without duplicate hotspot fields.

QueryGraphContext exposes the existing bounded adjacency traversal under the same public Session lease as catalog and flow queries. It retains forward/backward/both direction, stored-only versus projected context, confidence, occurrence metadata, truncation and full snapshot identity; it does not claim to prove a source-to-sink path. No new traversal algorithm or MGSAST dependency is introduced.

Overlay edge catalog paging now computes additions, conflicting candidate annotations and scope exclusions from adjacency touched by overlay facts. It reads an adjusted bounded persisted catalog window rather than materializing the whole base graph, then applies the existing overlay merge semantics. Strict adjacency reads still have their existing complete-adjacency cost contract; the implementation does not claim a global scan budget for those reads. Tests compare every page/offset/limit with complete native merging, cover materialized cross-scope targets, cancellation/storage failures, and validate public Memory/SQLite pages and graph context together.

Memory edge catalogs previously omitted numeric source positions from their sort key, while SQLite sorted by line/column. Shared ordering now preserves numeric coordinates and relation-slot ties; SQLite literal text also uses the existing trimmed Memory policy. Edge endpoint/kind/text/scope filtering has one reference implementation shared by Memory and overlay; SQL retains equivalent pushdown. Query contract v39 invalidates changed ordering/overlay page semantics. Complete affected native regression passed 1454 tests in eleven packages after these changes.

The native indexprep package now owns explicit SQLite build/update/readonly validation by composing indexer, registry and graph_sqlite. Its request accepts IndexConfig and a deadline; its result retains IndexResult diagnostics, including partial file failures. It does not own a UI task, rule interpretation, a query Session or atomic publication. Dependencies remain indexprep -> indexer/storage; no MGSAST dependency or general GraphProvider is introduced. The project adapter delegates directly; remaining legacy preparation consumers still use a temporary forwarding adapter. All acquired resources close in reverse order and close errors join the operation error. Incremental admission validates readonly before opening the writer. A reopened store's process-lifetime projection counter is not a persisted revision, so lifecycle acceptance checks actual persisted source-coordinate changes instead.

Root-scoped parser operation diagnostics require different negative-pair treatment from unassigned candidate branches. A located diagnostic on a reached branch prevents proving absence for that source, even without a candidate for the requested target. Public pair projection now retains the diagnostic reference for negative pairs of that root, leaves other roots untouched, and keeps an existing concrete path found. The diagnostic itself does not acquire a target binding. Query contract v38 invalidates the changed pair-state semantics. Candidate-only branch matching remains constrained by explicit target evidence.

Latest complete non-short affected regression passed 1416 tests across eleven packages (indexprep, analysiscontract, flowquery, queryserv, toolscontract, queryprojection, graph_store, graph_memory, graph_sqlite, traverse and fullvalueflow). The new preparation package covers 77 of 92 statements (83.7%). The real go-sec-code rule integration requires the original source-read coordinates and four actually produced loss codes; fmt.Sprintf no longer supplies an opaque gap because its path contains verified go.fmt.Sprintf model evidence, now checked explicitly rather than assumed from absence of a gap.

QueryNodeTypeEvidence enumerates parameter/value evidence or callable return positions, including declaration-only and capacity-only nonzero return slots, then reuses ResolveTypeEvidence for each slot. Roles, modes, unknown/conflicting evidence, cancellation and backend failures retain the single-slot semantics. It is not a new receiver-role enumerator. WebUI borrows the existing Session rather than constructing a private reader or service for this operation.

Overlay node catalogs reuse graph_store.NodeMatchesQuery and NodeQueryLessFor. A bounded persisted window is merged with matching overlay-only identities; base node identity remains authoritative and only completeness metadata is combined. Backend page size grows by the bounded overlay size, not by the total persisted graph. Public Memory/SQLite continuation tests compare full node evidence to exact batches and reject an identity from another overlay. Edge catalog support over overlays is still pending; node pagination does not imply that capability exists.

Cross-backend text acceptance exposed a pre-existing difference: SQLite matches ID/name/qualified name/file path and applies relevance ranks, whereas Memory only matched ID and used identity order. The shared matcher now follows the existing SQLite alternatives and literal substring behavior; text ranking precedes the canonical identity tuple in Memory and overlay pages. Exact unit filters also reject an unknown unit, matching SQLite. Six rank levels, file-only matches, literal percent/underscore fragments and cross-backend overlay continuation are covered. Query contract v37 invalidates the changed Memory/overlay result semantics; SQL's existing text behavior is retained.

Native full-value-flow discovery accepts the minimal context reader. Structured edge pushdown remains preferred; readers without it use strict merged adjacency, cached once per endpoint and direction for the request. Native ordering and overflow sentinels are retained, and failures/cancellation remain errors. This bounds accepted traversal work, not the backend volume needed to retrieve a complete adjacency list. No graph copy or all-graph fallback is added.

The real go-sec-code integration exposed an incorrect base-only expectation for Query inside a binary string expression. Go BaseValueFlow intentionally accepts direct identifiers/selectors and call results; binary propagation belongs to explicit FullValueFlow. Increasing query depth did not fill the missing parser facts. Acceptance now checks the base gap, discovers common source/sink owners through the public API, explicitly indexes those candidates and resolves endpoints again on the prepared snapshot. Query-to-QueryContext and the existing GetQuery path pass together without changing parser stages or traversal thresholds. This is preparation acceptance, not a completed mutation/publication service.

After the text-contract correction, complete non-short regression across queryserv, toolscontract, queryprojection, graph_store, graph_memory, graph_sqlite, traverse and fullvalueflow passed 1235 tests. The Memory assertion now explicitly checks SQLite-compatible name matching and literal filters. Subsequent operation-gap regression passed 376 tests in flowquery/queryserv/toolscontract; indexprep and analysiscontract passed 147 tests. This does not establish full CodeIndex-module acceptance or removal of every MGSAST consumer.

Public QueryStatistics now assembles persisted exact counts, native graphstats quality and entrypoint analysis on the existing read lease. Active overlay identity is retained, but overlays do not inflate persisted index counts. Supplemental budgets are validated before traversal and capped at MaxStatisticsWorkLimit; entrypoint scans share one remaining budget across unique package filters. Index freshness is selected from matching persisted scopes, with absent optional timestamp capability represented by no timestamp and actual backend failures propagated. The readonly projection does not require a scope-write registry. Memory now implements native StatsQueryContext with a coherent read boundary and the same induced-edge counting semantics as SQLite; pagination does not affect aggregates.

toolscontract owns detached flow-evidence copying, including nested metadata, candidate supports, diagnostic pointers, pair references and lower bounds. These operations preserve concrete metadata types and nil/empty shapes, and let derived consumer caches isolate returned evidence without a second mapper or JSON round trip. Native graphstats exposes its existing deterministic ranking operation for statistics consumers; no duplicate ranking algorithm remains in the legacy adapter.

The Graphprov removal plan makes tools/toolscontract the public query boundary. SearchService exposes the existing SeedResolver-backed ResolveSymbolCandidates operation. QueryFlowNeighborhood delegates to the existing flowquery traversal, with explicit direction and root-scoped outcomes. FlowQueryOptions and FlowEvidence are shared with pair queries; JSON policy fields remain flat. Query contract v37 invalidates cached consumer results. The compact symbol/route node projection stays compact; flow evidence explicitly includes detached metadata and full coordinates.

CodeIndex owns query compilation, snapshot evidence and generic lifecycle capabilities. MGSAST owns rule interpretation, findings, model decisions and audit metrics. No CodeIndex package may import MGSAST. Graphprov deletion remains pending; the migration ledger in mgsast/TODO tracks the remaining responsibilities.

Readonly preparation now exposes DiscoverValueFlowCandidates through QueryService. It calls native fullvalueflow.Resolve, uses that engine's canonical budget normalization, and returns effective budgets, full base revision, active overlay identity, detached owner evidence, ambiguity, missing endpoint IDs, and every truncation reason. Discovery does not parse, upgrade, or publish facts. Missing IDs are recorded by the native batch lookup rather than a second read. Public catalog, statistics, and discovery requests share the same expected-snapshot guard. Explicit mutation/preparation orchestration and legacy retry/status contracts remain pending.

Session now owns shared parser resources and borrows one backend reader/facts lease per compound callback. SnapshotService is the single overlay binding implementation: base revision mismatches fail before projection, and detached overlay content contributes to a separate snapshot identity without changing the persistent analysis revision. Only the owner closes backend resources; borrowed services do not close the parser runtime. Public catalog operations expose exact node batches and bounded node/edge pages with explicit missing IDs and snapshot-pinned continuations; unavailable capabilities remain errors. Flow results retain all truncation reasons and depth, not just the legacy single summary reason. Public API additions stay in the existing contract/application packages; storage queries and traversal remain below them.

The focused tools/queryprojection package now owns detached node/edge transport projections. This extraction breaks the dependency cycle that would arise from either queryserv or flowquery calling the other's mapper; toolscontract remains the DTO boundary. Both consumers preserve target-resolution facts, call receiver mode, access scopes, arity and provenance through the same projection. This package does not open stores, compile queries or traverse graphs.

## 2026-11-04 Same-line callback receiver aliases

Deferred callback receiver aliases retain source columns as well as lines, rejecting a possible alias write only when it is demonstrably later than the request. Missing source coordinates stay conservative; alternate alias paths retain the earliest possible position. This addresses same-line registration/assignment timing without claiming unique callback execution. Resolver revision 110 invalidates prior graph facts.

## 2026-11-04 Overlay completeness preservation

When a query overlay and base graph contain the same node identity, base node identity and non-completeness metadata remain authoritative, while located value-flow diagnostics and unlocated gap codes are merged without mutating either input. Repeated overlay nodes are combined; malformed diagnostic metadata returns an error. Located diagnostics and other unlocated codes must both reach query results. This fixes lost uncertainty during real SQLite on-demand upgrades; query contract v33 invalidates cached projections.

## 2026-11-04 Deferred callback alias and internal source returns

Deferred callback captures follow same-owner local value-flow assignments to later receiver calls, including ambiguous conditional assignments. Only actual calls after registration and after the alias assignment receive candidate effects and their registration diagnostic; field accesses are not alias edges. The existing per-owner admission budget bounds the traversal. Resolver revision 109 invalidates older graphs.

When a bound source is created inside a callable and returned to a caller without an entered caller frame, query traversal retains the actual return binding as a candidate only if the adjacent producer evidence belongs to that callable and the return has a complete call identity. The missing call frame remains an explicit `callsite_missing` gap; stored edges are unchanged. Query contract v32 invalidates consumers of the prior projection. Neither behavior proves an alias or caller is unique.

## 2026-11-04 Cross-function partial buffer regression

The Go native HTTP fixture now sends the original buffer through a separate identity function before `io.ReadFull` and a subsequent indexed read. The existing conservative acceptance checks the original content as a candidate, with opaque diagnostics, in both directions and in Memory/SQLite before and after reopening. This single alias scenario does not close all mutable-buffer, chunk, or partial-write cases.

## 2026-11-03 HTTP precision expansion (W21, in progress)

- Ureq `into_reader` has an exact receiver-to-carrier effect guarded by the same actual `get`/successful `call` ancestry. Actual Rust `&mut` output writes use shared parser location evidence; read-to-buffer remains candidate and retains old content. Native reverse/forward, both stores and reopen verify reader content reachability, earlier reads and unrelated buffer isolation. Remaining reader variants and final coverage/resource gates are not complete.

- Rust explicit crate imports are selected by their actual lexical namespace and persisted external binding before free-function catalog dispatch. Stable untyped locals may cross the lexical receiver gate only when the existing factory inference proves their actual resolved producer, result projection, package and method. The gate does not mutate imports or infer by method name. Factory and content propagation share the basetypes projection predicate; missing await/success evidence keeps fallback. Native reqwest await/try/text and ureq get/call/try/into_string pass both backends, reopen, verified response-source paths and URL isolation. Resolver 104, externalapi 14 and stdlib 17 remain the current in-progress identities; final gates and other variants are pending.

- Nested Rust external crate paths require an exact syntax path and a stable imported crate root before catalog dispatch. Reqwest blocking get/try/text and bytes plus async bytes pass the same native source/URL isolation checks. Generic json methods retain opaque receiver-to-result candidates, including a custom deserializer, rather than claim a complete return; dynamic field reads retain a located diagnostic. Positive source queries explicitly bind return slot zero. Fixed SDK 14-case runtime passed; native and SDK checks do not close the remaining C9 variants.

- Producer-result property conditions now recognize two field inputs only when a persisted single-object reference binding proves that the actual result variable and allocation identify the same instance and exact field-read occurrence. Rebinding, foreign ownership, ambiguous objects and authority errors retain fallback. Bounded plain local aliases reuse the existing factory receiver inference; assignment owner metadata supplies ownership when declaration nodes do not carry it. Kotlin OkHttp string/bytes and byteStream/readAllBytes pass Memory/SQLite/reopen, verified content and URL isolation. Arbitrary/custom/closed body and stream cases remain candidates. Conditional receiver preservation is proved against its own actual origin/default-state conditions before excluding that operation from the final lifecycle horizon; unconditional state-only restrictions remain unchanged. Resolver 103 and externalapi 13.

- The native exact-content test selects the external source inside the target's actual callable and file. Selecting the first matching model globally incorrectly mixed string and bytes consumers after adding multiple signatures; target ownership now constrains the test authority as it does production bindings. Ten-language native regression and public calltarget/dataflow/externalflow/analysiscontract race pass. Final coverage/resource gates and remaining language variants are still pending.

- Result-field guard unit fixtures now register canonical source and target identities before strict edge insertion, including regenerated parameter identity. The complete externalflow package passes. Native Kotlin field consumption remains unresolved: an actual property read has both allocation and response-reference inputs. Exact persisted reference bindings must prove shared object identity before either alternative can be refined; multiple inputs alone cannot provide that proof. Temporary production tracing has been removed. This increment is not accepted as native consumer precision.

- Planned next increment: extend the existing bounded origin guard with an exact producer-result field selector. The basetypes contract and shared catalog validator own the selector; externalflow proves the actual field-read edge, unique producer, producer model prerequisites and final object lifecycle horizon. No Kotlin/OkHttp names enter generic propagation, no new package or query-filter rule is introduced, and uncertain aliases/keys/positions retain fallback. This is not yet an implemented property-consumer contract.
- Kotlin imported extension binding separates the declaring package from the receiver owning package through shared `ReceiverPackage` catalog metadata. Exact named imports, actual single factory receiver and exact actual arity are required; the existing factory inference request remains authoritative. Generic member lookup cannot claim extension entries. Ktor default construction/get/bodyAsText now has native content reachability and URL isolation; unknown/custom/closed clients retain candidates. Catalog versions are stdlib 15 and externalapi 11.
- Complete result coverage removes only stale AST-inferred opaque-call ValueFlow facts matching the actual owner, site, occurrence, file, position, destination and return slot. It uses exact EdgeKeys, leaving other occurrences, slots, field assumptions and verified facts unchanged. This handles late wildcard target refinement without relaxing query filtering. Resolver revision is 98. Kotlin Memory/SQLite/reopen and ten-language targeted regression pass; final gates remain pending.
- Imported Kotlin method aliases are retained at the existing unmatched-import retarget boundary before replacing the target name. Later exact extension refinement selects the same original local import name, rather than looking up the canonical library spelling as a source identifier. Native constructor/get/bodyAsText aliases pass both backends and reopen; a different imported alias cannot supply authority. Resolver revision is 99.
- Field and full-output refinement now remove only the exact original EdgeKey. Regression counterexamples showed endpoint-wide deletion losing an unmodeled headers read and an unrelated verified write, respectively; both share endpoints with the refined operation but have distinct source occurrences. Partial output extents keep existing union behavior. Resolver revision is 101; this preserves unrelated dependencies instead of treating precision as endpoint-wide replacement.

- Exact catalog receiver synthesis preserves actual constructor dispatch metadata, including typed Kotlin nested constructors. Kotlin OkHttp constructor/newCall/execute/string identities and partial body-field facts pass native Memory/SQLite/reopen checks. The body consumer remains explicitly unmodeled, preserving candidate paths and operation gaps. Resolver revision is 95 and external API catalog revision is 10; this is not a Kotlin complete-body claim.

- Origin proof failure now binds accumulated actual state dependencies before retaining fallback, including caller-supplied mutation arguments. Unconditional metadata-only preservation for OkHttp newCall permits independent requests on one default client without granting any content completeness. Conditional state-preserving output contracts cannot bypass the same guard through output-node lookup. Resolver revision is 94; external API catalog revision is 9. Java native variants and fixed SDK runtime checks pass; Apache byte-array consumer is being checked separately.

- Recursive content-origin proof now retains the final consumer horizon. Ancestor receiver calls and memory writes between extraction and consumption invalidate precision unless an unconditional state-preserving contract applies; unknown positions and loop-carried mutations remain conservative. Actual mutator argument values are retained as candidate dependencies alongside the affected object, including void calls. A native OkHttp parent-response-close counterexample failed before this change and now passes Memory/SQLite/reopen. Resolver revision is 93. Other lifecycle variants remain pending.

- Imported JVM methods normalize the declaring package through the existing code-unit adapter and consult the shared external API catalog with exact arity. The import cleanup pass now attempts that same authority before unresolved fallback. Actual constructor syntax is preserved on an exact same-type constructor target so callable policy does not reinterpret it as an ordinary method. Resolver revision is 92. OkHttp Memory native checks pass; lifecycle and final gates remain pending.

- The externalflow materializer interprets bounded required producer conditions over its existing actual result index before effects or return coverage are applied. Exact identity, actual slot-zero occurrence, same owner/file, earlier source position, authoritative scope, default receiver state and unchanged value are required. Unknown/multiple origins, aliases, reassignment, foreign scope and missing positions retain fallback; scope/budget/cancellation errors propagate. Finite any_of alternatives share the same budget and six-level recursion bound, reject mixed predicates at schema load and never mask authority errors. No second graph traversal or query-filter exception is introduced; resolver revision is 91.
- Async receiver consumption retains its actual candidate ReturnsTo binding instead of deleting it. Exact-key reindexing preserves other occurrences with the same callee/result endpoints, and repeated materialization remains idempotent. Projected async payload edges retain owner/site/occurrence/callee/slot identity. Only an actual matching receiver's async dependency can be recognized as its own producer effect by origin guards; the candidate return never supplies a verified shortcut.
- Repeated materialization distinguishes a competing value assignment from the conservative dependency of the same exact producer occurrence. Only matching owner/site/occurrence/position/slot-zero opaque dependencies can be ignored by provenance checks. This prevents the first pass's conservative send effect from invalidating its own subsequent proof, while other assignments still reject promotion.
- Inline argument-result syntax evidence permits nested calls whose textual start follows the enclosing call's start. The actual ArgOf must match owner, callee, site, occurrence, source position and port, and its actual ReturnsTo must still match the unique producer. This proves evaluation order without a source-text/name heuristic. Local values and unmarked/foreign argument occurrences still require strict earlier positions. Parser contract is 111 and Java extractor revision is 57.
- JDK HTTP carrier metadata and parser-owned nested catalog type selection make native static BodyHandlers and HttpRequest.Builder identities explicit. HttpResponse.body is precise only for a proven actual send, or unchanged sendAsync/join chain, from a fresh default client and an actual no-argument ofString/ofByteArray/ofInputStream handler result. A finite exact name set groups only these matching signatures. InputStream.readAllBytes additionally requires the proven body producer chain. Native Memory/SQLite/reopen checks prove body-source reachability and URL isolation; replacing/discarding, custom/reassigned clients, unknown/reassigned handlers, arbitrary/closed streams and canceled/manually completed futures retain diagnosed candidates. Caller-supplied complete(response) payloads remain reachable. Other JDK consumption variants remain pending.
- Default-state and origin guards index actual receiver invocations alongside actual results. An earlier opaque receiver call can invalidate state even if it is void and emits no mutable output node; only an unconditional catalog-declared preserving contract avoids that boundary. Unknown positions and loop-carried later calls stay conservative. A closed HTTP stream retains content reachability as candidate rather than being sanitized or modeled as a successful read.

- Native HTTP tests emit JSON observations of actual query outcomes and graph model-effect edges. Initial/reopened stores, directions and backend observations remain separate. Query expectations distinguish all-path proof requirements from the existing at-least-one-verified explicit return-source check. Effect counts are not interpreted as completed API coverage. Dynamic decoder field checks retain their original located missing-definition diagnostic.

- Exact C++ namespace calls can use explicit external header bindings from the shared catalog. The adapter requires a prior dependency include, exact namespace/function/arity, complete absent lexical qualifier evidence, no ambiguous include target and no source declaration with the same qualified name. Local headers, source qualifiers, bare names and unknown overloads cannot gain catalog identity. Existing external synthesis and call-site rebinding remain authoritative. CPR text is an additive field model only; complete_returns stays empty and request/configuration uncertainty remains visible.
- C# single-assignment local field aliases now reach the same factory-field authority; call-result reassignment and multiple field assignments reject promotion. Native Memory/SQLite assertions validate the actual alias consumer result.

- Factory receiver inference supports an optional exact declared field through the existing callresolution authority. Calltarget indexes actual object references once and admits one owned result inside the reference expression span. Later assignments, other files/owners, unknown spans and ambiguous results cannot establish a field receiver. This graph adapter and the existing collection-factory exact-position matcher have different contracts: the latter requires an unwrapped collection call position; the former accepts a single actual result inside a transparent await expression.
- The native C# consumer model assertion exposed await evidence lost by DataflowFact projection. That shared projection now preserves the evidence, and LocationValues retains expression end coordinates. ReadAsStringAsync, ReadAsByteArrayAsync and ReadAsStreamAsync model hits pass on Memory and SQLite. Request configuration, unknown overloads and aliases remain conservative; these results do not complete the whole C# batch.

- fasthttp SDK failure-buffer checks exposed a missing caller-buffer dependency in Get variants. Model return dependencies now include the actual first argument; literal arguments are admitted only with parser syntax evidence, never inferred from absent edges. Native Memory/SQLite and both query directions preserve prior buffer bytes and retain nil-buffer URL isolation. Return dependencies reuse the existing schema; mutable partial-output rules are unchanged.
- Predeclared nil is shadowable across Go package files. Calltarget therefore validates parser-local nil syntax against the existing shared package lexical environment before model admission. Missing/incomplete package facts and sibling declarations clear old proof; repeated validation is idempotent. There is no new lexical lookup implementation in externalflow.
- Diagnostic caching passed both warm-query limits in all three independent rounds. The third round still failed the scale-16 direct query p95 (27.3696ms versus 20ms), so resource acceptance remains open. The original failed log is retained; no threshold changed.

- Awaited method results reuse factory receiver inference with exact method receiver and package identity. Import inference now runs for already-known concrete receiver types, requires a unique catalog namespace and rejects visible source type shadows. This fixes RestSharp instance methods without introducing a library-name branch.
- HttpClient and RestSharp refine actual Content reads while retaining opaque request dependencies; a field model never implies complete request semantics. Same-client history remains candidate until default transport state is proved. Native C# checks retain this boundary in both directions and backends.
- Actual SDK runs cover .NET default/custom handlers and JDK handler variants. JDK replacing/discarding counterexamples prohibit unconditional independent-body models for send. These SDK observations do not substitute for graph acceptance.
- Full regression exposed JVM imports containing the imported class as well as the namespace. Exact receiver catalog guards must project those imports through the existing import code-unit and catalog normalization authorities; they must not treat a class import as a package mismatch or fall back to a foreign same-name receiver. Java async communication remains a required regression gate.
- Independent SQLite warm timing still exceeded the frozen 30ms p95 gate in one of three rounds. Profiling identified repeated node diagnostic decoding, especially for channel paths. FlowTaint queries now reuse completeness gaps only within the current request and existing MaxNodes budget; no engine-global or persisted cache is introduced. Cancellation, malformed diagnostics, backend errors on uncached reads and visibility of next-query updates have dedicated regressions. This changes neither traversal filters nor gap conversion semantics; resource gates must be rerun on the new source.
- Receiver resolution must respect the exact import-qualified package before standard-library receiver-name fallback or source homonyms. Native fasthttp tests exposed both Client.Do becoming net/http.Client.Do and Client.Get becoming a package Get; exact receiver catalog resolution now precedes those alternatives.
- Existing externalflow handles independent external output arguments using the real resolved callee and actual post-call write. Scope and shared budgets remain mandatory; no fabricated response node or second query traversal is introduced.
- Default receiver admission accepts actual zero-initialization only when the catalog explicitly allows it. Unknown parameters, configuration writes, ambiguous aliases and loop writes retain fallback.
- Parser contract, Go extractor and resolver revisions change with these facts; the external API catalog fingerprint and version change with the new models. No commit or push is authorized in this execution.

## 2026-11-03 Resty lifecycle follow-up (W19, accepted)

- externalflow interprets catalog default-state requirements over actual invocation results and existing object/write facts. It indexes creation and mutation sites once, uses the caller's admission budget, and rejects unknown, multiple, foreign or future origins. Missing proof cannot set independent_return or discharge an opaque gap.
- State-preserving creation chains retain live parent configuration dependencies. Unknown pre-use writes reach actual results as candidates; later writes cannot contaminate an earlier response. Unknown error results keep their own return-slot identity and remain candidate evidence.
- Existing opaque callback interpretation retains captured payloads in the registration invocation's actual mutable outputs. These uncertain edges do not assert callback execution, completion order, retry count or verified return semantics.
- receiver_state.go owns applicability; receiver_dependencies.go owns candidate effects; callback_effects.go owns captured mutation effects. Existing catalog loading, graph ownership, storage and query traversal retain their authorities. Reusable fixtures remain in vulndemo/others/full-value-flow/external-http/resty. The package remains one finite content-effect interpreter; no new public API or parallel graph-query service is introduced.
- W19 passed four complete module suites (actual engine effectiveness scans excluded), vet, scoped races and three unchanged resource rounds. Memory/SQLite/reopen and bidirectional observations retain candidate proof and the original diagnostic owner/site. Complete-package coverage is 87.48% for dataflow and 82.99% for externalflow. The earlier cross-call Write conflict remains rejected; the integration assertion now validates its foreign actual error slot rather than relying on enumeration order. Final evidence is in TODO/full-value-flow-acceptance/20261103/W19-resty-lifecycle at the workspace root.

## 2026-11-02 FullValueFlow final acceptance

W14 passed at Parser/Resolver 98/78 and query contract v27. Complete CodeIndex tests/vet passed v91; the MGSAST-only completeness correction was accepted by its separate complete v98 run. Core race v89, native v90 and lifecycle/integration coverage v93/v94 retain unchanged CodeIndex source. Exact-block OR coverage is 87.09% dataflow, 85.25% calltarget, 82.40% traverse, 91.44% fullvalueflow and 86.31% graph_memory. After all other tests stopped, v102 ran each 1/16-copy scale in a fresh child process three times and v103 ran each Base/Full Memory/SQLite warm combination three times. Every original W02 threshold passed. Earlier sections describe their historical rounds; final evidence is in TODO/FullValueFlow最终验收-20261102.md and the external W14 archive.

## 2026-11-02 Callable member and parameter identity

The shared callable value selector requires an actual value invocation, rejecting explicit receiver/type/path and Rust receiver evidence before treating a callee name as a callable parameter. Exact catalog receiver invocation protocols remain supported. A method node kind alone cannot reject a value invocation because C# represents direct delegate calls that way. The same guard serves callable parameter and lexical value resolution, preserving one identity authority. Resolver revision is 78. Combined native and real-project regression v88 restored Rust 34/34 and C++ 32/32 at the original thresholds; the complete CodeIndex test/vet run v91 passed without further source changes.

## 2026-11-02 Callable dependency discovery and consumer acceptance

Full workspace v50 exposed lifecycle regressions. Explicit C++ template uncertainty survives ordinary lexical refresh. A selected ordinary declaration with global class arguments remains a candidate; arguments introducing another associated namespace keep unknown dispatch. Candidate proof metadata propagates through actual call projections. The original namespace/template/pointer/inheritance boundary assertions and the new global-class candidate contrast pass v70/v71. Rust index fields carry explicit absent receiver evidence so a numeric index cannot bind to a same-named constant. PHP constructor results retain their exact instantiates structural occurrence, including Fiber callback storage; lifecycle validation accepts that constructor contract. Java's lifecycle assertion covers both assigned and directly returned invocation results. C++/PHP native positive and negative matrices plus lifecycle checks passed v65, and current production native regression passed v75. The warm-query CPU profile identified repeated canonical ID decoding in memory candidate reverse lookup; candidate evidence is checked before decoding a target, preserving the same matching set. Warm p95 passed v58 at 0.50/1.00 ms for Base/Full memory, with unchanged 10 ms threshold. Parser/Resolver revisions are 98/77; C++/PHP/Rust extractor revisions are 47/59/66. Two stale query contract assertions were updated from v24 to the implemented v27; production protocol semantics were not changed for that correction.

Package size review: dataflow has 13 handwritten production files, all within 500 lines. Calltarget has 40 files and the existing edge_resolution.go exceeds 500 lines; its responsibility remains the single authority for call identity, lexical selection and resolution decisions. The new batch callable API and constructor projection stay in that authority to avoid a second resolver or reverse dependency. This warning does not justify a mechanical package split. The shared metaconfig package has three production files, all within 500 lines.

C pthread communication uses one exact catalog protocol: actual callback/input/handle slots at creation, actual callback parameter and return, and the matching join output. Function value selection reuses lexical declarations. Fiber stores callback identity on the actual constructor result and consumes it only after an earlier same-instance start at an actual getReturn site. Callback returns reuse the existing bounded capture invocation materializer and shared ownership validator. Neither shared catalog nodes nor scheduling order establish a taint flow. Pending callback identities are rewritten with repository scope. Resolver revision 76; eleven-language native, conditional-reference and capture-timing regression passed v43. Fiber suspend/resume payloads and externally supplied lifecycle values remain explicit unsupported boundaries rather than verified paths.

Async callback selection now reuses calltarget.CallableArgumentTargets, the existing lexical initializer authority, in one batch. Dataflow depends on calltarget for identity selection; calltarget does not depend on dataflow. Scheduling payloads reuse materializeLocalCaptureInvocation and the existing bounded traversal stack. A persisted async callback invocation marker prevents a later ordinary call-result rewrite from replacing a proven callback with its scheduler. Exact Task.Run, CompletableFuture.supplyAsync, std::async and Rust thread spawn protocols have passed real positive/isolation cases across both stores and directions. Catalog version is 6; broader consumer, thread/Fiber and final acceptance remain open.

The exact async payload increment passed 1564 native directional observations and 100 Rule / 233 actual HTTP cases before the Java extension. CompletableFuture completedFuture and join/get now use the same bounded materializer and source-recorded receiver identities. Compact fact persistence and scope rewriting preserve those identities. Java's positive and task-isolation/replacement cases passed Memory and SQLite in both directions (`full-value-flow-future-protocol-v20.log`); expanded consumers remain under verification. Current parser/resolver revisions are 94/74.

The existing parameter materializer now owns exact catalog task-payload transfer. It requires actual argument/return invocation identity and same-scope values, emits candidate async communication, and removes replaced shared callable argument/return hops so different task instances cannot mix. The independent MaxAsyncBindings policy is selected from the actual caller repository, including multi-repository workspaces. Built-in receiver promotion requires an exact catalog type plus complete lexical absence of source bindings; user lookalikes are not accepted. Native and consumer regression for this increment remain in progress. Parser/Resolver revisions are 93/73; JavaScript/C# extractor revisions are 39/61.

The saved native task expansion passed 1516 directional observations, including 60 saved-task cases, across the complete native matrix (`full-value-flow-task-complete-matrix-v3.jsonl`, 67.812 seconds). Full consumer packages passed with 88 Rule cases and 221 actual HTTP cases (`full-value-flow-task-consumers-v5.jsonl`). Resource acceptance now starts a fresh copy of the same test binary per scale, so full-package history cannot pollute PeakWorkingSet64. Frozen thresholds remain unchanged; the first isolated 1/16-copy run passed (`full-value-flow-isolated-resource-v1.log`). Final workspace, coverage and three-round resource acceptance remain open.

The existing bounded candidate collector now follows actual callable ownership and value-flow relations. Only graph-proven executable nodes in the same workspace/repository/project/scope/language become candidates; this is extraction admission, not a new taint edge. Native owned closures therefore survive selective upgrades. Existing node/edge/depth/fanout/candidate budgets remain authoritative.

Eleven-language real SQLite overlay consumers exposed missing factory-owned closure dependencies. The updated collector and Base executable return facts restored 73 Rule cases and 206 actual HTTP cases (`full-value-flow-callable-consumers-v4.jsonl`, adapter 47.487 seconds, WebUI 82.148 seconds). Captured paths remain candidate and negative isolation cases remain empty. Parser/resolver revisions are 92/72. Saved task instances, full workspace, coverage and resource acceptance are still being completed.

## 2026-11-02 Local captured invocation contexts

The existing dataflow materializer adds a source-anchored value-flow projection for the actual local invocation when callable and captured storage have the same graph-proven owner. It invents no explicit parameter slot and excludes factory-created environments. Existing traversal frames match its caller/call-site/occurrence under the same MaxContextDepth budget. Projections remain candidate/deferred_capture and preserve return slots. Parser-owned canonical callable aliases resolve within the same file/language/scope; exact lexical names survive subsequent visibility checks. No new traversal engine or package boundary was added.

Parser/resolver revisions are 91/71. Go/JavaScript/Python timing cases passed both backends/directions (`full-value-flow-capture-timing-v8.jsonl`). Full dataflow/calltarget/traverse packages passed (`full-value-flow-capture-local-core-v2.log`), around 83%/83%/80% coverage. The complete eleven-language native matrix, Go conditional/callback and timing tests passed (`full-value-flow-capture-local-matrix-v1.jsonl`, 31.727 seconds). Other language timing idioms, broader async and final consumer/workspace/resource acceptance remain open.

## 2026-11-02 Returned callable bindings

Capture continuation design: parser/basetypes will own the creator-invocation metadata contract. Existing calltarget binding selects the actual creator result; the existing dataflow materializer transfers that identity to the actual invocation result. The existing traverse call-frame authority will match either the invocation arguments or the recorded creator arguments. No new package or query engine is introduced. This work is not yet accepted; native captured-environment fixtures currently reproduce missing paths while instance-isolation negatives pass.

The initial creator continuation is implemented. Ten native closure languages passed capture positives and distinct-instance negatives in both backends/directions (`full-value-flow-capture-v4.jsonl`, indexer 27.083 seconds). C passed its native function-pointer plus explicit-context equivalent (`full-value-flow-capture-c-v1.jsonl`). Creator identity is transferred only from the exact owned invocation, copied before result mutation, and included in traversal state identity. All dataflow and calltarget unit tests passed at 82.9%/82.8% coverage; traversal return-slot regressions passed, with final coverage/consumer validation still pending. Parser/resolver revisions are 90/70. Mutable storage timing, direct in-scope capture invocation and broader async remain open.

The existing calltarget lexical-value resolver follows one exact local declaration through actual owned ReturnsTo facts and executable factory return values. Source file, caller identity, strict line/column order and return slot must agree. Rewritten bindings, foreign declarations, competing producers and scalar returns cannot become an exact callable target. The eleven-language native matrix passed memory/SQLite and both query directions, including consecutive-invocation isolation; targeted calltarget boundaries also passed. Parser/resolver revisions are 89/69. No second query traversal or name-based fallback was introduced. Capture-instance semantics and broader async acceptance remain open.

Default Kotlin array factories now resolve only after complete lexical absence and exact stdlib prelude evidence. Catalog resolution retains system-catalog evidence without inventing explicit-import evidence. Native default/explicit factory cases passed; stdlib/builtin catalog versions are 4/4.

## 2026-11-02 Catalog element writes and strict candidate reads

The dataflow capability interprets only exact resolved standard-library Factory.ElementsFromArguments contracts. It matches owned return bindings and argument occurrences to source-anchored object references, admits element writes under shared caller state limits, then replays them before local reads and existing callee reads. Unconfirmed indexing retains its protocol assumption; source functions cannot acquire the catalog contract by spelling. Native Kotlin explicit-import string/primitive factories, shadowing and invocation isolation passed across both stores. Default-import resolution under incomplete package lexical snapshots remains open. Dataflow package unit coverage is 82.5%.

The workspace compile regression passed for all four modules, but the subsequent strict edge-read check found two direct reads in candidate-call accounting. Those wrappers now use graph_store strict readers. Edge-read, legacy query, unified query architecture and framework projection checks passed after the fix. This is not full workspace test acceptance. Current parser contract 88, resolver rules 68 and standard-library catalog 4 invalidate earlier analysis snapshots.

## 2026-11-02 Nested location forwarding and overlay completeness

Location-read requirements propagate through actual parameter ArgOf bindings using a bounded fixed point. Synthetic reads belong to the actual forwarding caller and call site; their argument edges retain parameter memory identity and invocation metadata. This preserves intermediate call frames and terminates recursive forwarding without name-based matching. Native nested-reference cases passed across eleven languages in memory and SQLite (1,136 language observations); the final integrated rerun remains pending.

Overlay readers carry detached GapCodes through reader composition. Queries retain existing paths while exposing producer losses at query scope for data_flow and taint_flow. Parser contract 86, resolver rules 67 and query contract v27 identify this increment. Remaining alias, callback and async work is still open.

## 2026-11-02 Native candidate node and fanout limits

- Follow-up seed/depth hardening caps and deduplicates the actual seed batch before lookup. A bounded inspection at the depth frontier distinguishes a closed dependency leaf from an unexpanded callable; only the latter reports max_depth, without returning beyond-depth candidates. Unique-node/fanout/edge limits still apply to this inspection. Native coverage is now 91.4%; complete upgrade/SQLite/WebUI regression passes again in native-consumers-v8.

- The existing fullvalueflow candidate collector now owns request-wide unique-node accounting and per-endpoint unique callable fanout accounting alongside unique-edge limits. Repeated graph evidence does not spend a second node/fanout slot. Rejected work retains accepted candidates and reports max_nodes or max_fanout explicitly rather than misreporting max_edges.
- The SQLite consumer forwards MaxTraversalNodes and MaxFunctionFanout to the native query policy; there is no second traversal implementation. Native unit coverage is 90.3%; real SQLite tests check candidate, node and fanout truncation reasons.
- Resolver rule 66 and query contract codeindex-query-v26 invalidate older query decisions. Parser contract 85 and the five native extractor revisions cover the new conditional-reference identities. Combined native source and consumer regression is running; this does not close W14 or actual engine effectiveness acceptance.

## 2026-11-02 Candidate budget completeness (in progress)

- Existing query work state now retains the largest omitted candidate-set size. Forward, reverse and callback projections preserve this as `max_candidates` truncation, a query-level gap and an actual candidate-count lower bound. Bounded empty queries do not append `no_path`. Relation queries preserve the same truncation reason. Reverse fallback readers only account candidate sets intersecting the requested targets.
- No persisted edge metadata or alternate budget configuration is introduced. Candidate sets still use complete-set projection; over-limit subsets are not selected by iteration order. Native bidirectional query/relation tests, unrelated-target tests and ten multi-closure language gates pass across Memory/SQLite and snapshot/reopen. Foreign-scope and foreign-language projection tests use rebuilt canonical node identities.
- Resolver 63 and query contract v24 invalidate prior cached results. These changes do not close returned callbacks, captured mutation timing or async contexts.

## 2026-11-02 Read-only callback parameter flow (in progress)

- Eleven-language callback candidates and actual CF/TF paths survive Memory cloning and real SQLite close/reopen with complete native node/edge equality (lifecycle-v1, 12.584 seconds). Update/delete/recreate tests retain the same query engine and assert projection revisions change and stale paths disappear in both directions (incremental-v1, 16.449 seconds). These tests remain deterministic engineering acceptance; no MGSAST model scan is invoked.
- The eleven-language higher-order gate additionally passes cross-invocation isolation on both backends/directions (isolation-v2, 8.553 seconds). Positive paths must contain both projected argument and return edges for the actual callback on the same path. Two closure targets coexist without mixing the outer invocation return; C uses the same named function target. Combined unchanged-source block coverage across unit-v13 and integration-v2 is dataflow 381/438 (86.99%) and traverse 2072/2512 (82.48%); isolated unit percentages remain separately recorded.
- The existing resolver/dataflow package owns parameter selection for both materialization and read-only candidate projection. ProjectCandidateCall consumes the minimal context graph reader and returns detached argument/return alternatives plus accounted read work. Traverse invokes that authority rather than copying keyword, receiver or positional binding rules. Dependencies remain traverse → dataflow → graph_store/basetypes; there is no graph mutation or new package. Ambiguous positional slots are not selected by iteration order.
- Projection requires retained candidate evidence, an actual source occurrence, matching scope/language, and exact argument/result caller, call-site and position. Explicit returned-call facts can project the candidate's return to the enclosing callable. Temporary edges retain unresolved state and both query flags; captures and calls cannot bypass unsupported-context checks by carrying a callback flag. Reverse async boundaries now retain the same incomplete diagnostic as forward traversal.
- Real-source callback-parameter CF/TF tests pass for all eleven languages, both stores and directions (taint-all-v7). Raw unresolved boundaries still retain callback gaps; this baseline does not close multi-target isolation, capture timing, returned callbacks, lifecycle or resource acceptance. Core-v12 passes with dataflow 79.5%, traverse 78.3%, analysiscontract 86.8%; combined production integration coverage and final frozen-source acceptance remain pending. Parser 74 / Resolver 62 invalidate previous graph and query identities.

## 2026-11-02 Callable parameter candidates (in progress)

- Higher-order callback inference stays in resolver/calltarget and consumes existing materialized ArgOf/ParamOf facts. It adds no graph traversal or business package. Actual callable arguments and exact local initializer identities supply bounded candidates; unresolved sources, writes and missing parameter ownership remain uncertain. Candidate calls retain canonical unresolved targets and callback context rather than becoming confirmed calls. Resolver ownership metadata and the callback gap code belong to basetypes; detached selection copying has one public entry in the existing resolution package. This is an incremental mechanism, not W11 acceptance.
- Python real-source Memory/SQLite tests verify parameter-derived candidate identity and forward/reverse call projections. Callback context is copied to argument/result boundaries with explicit resolver ownership; raw value seeds retain unsupported-callback gaps too, including reverse filtering. The shared gap code now belongs to basetypes. The resolver decision package owns detached copying of selection metadata, preserving candidate counts, truncation, supports and conflicts without copying unrelated argument fields.
- Workspace v5 exposed five indexer regression groups. Targeted validation passes after refining Go direct closure calls into one structural edge, updating field argument assertions to actual source-anchored read values, retaining argument candidate evidence and synchronizing stale callee identity. Source endpoint rewrites now join pending target reindexes in one batch instead of committing an intermediate edge. Resolver 60 / Parser 72 / Go 74 invalidate prior analysis identities. Workspace v6 frontend and parser/semantic compilation passed; codeindex compilation overlapped source edits and failed, so this run is not accepted. Final workspace validation must use frozen source.
- Result-node capture now includes incomplete boundary paths and gap identities even when complete paths are absent. It delegates nested metadata, arity and access-scope copying to graph_store.CloneNode instead of maintaining a shallow second implementation. Snapshot/error/cancellation and candidate evidence JSON-transport tests pass; traverse package coverage is 80.3%.

## 2026-11-02 FullValueFlow language field gate (in progress)

- The ten-language matrix passes 388 observations including direct callback invocation and unused closure isolation on both stores/directions. Callable literals and C function references use an indexed scope/file/declaration identity. The resolver retains the original lexical slot name after selecting a differently named closure; callable candidate filtering admits closures and visibility rechecks recognize their exact initializer proof.
- Pending call results now bind by explicit call marker, caller and exact source column to one structural call, independent of the callable's display name. Their callee metadata is updated with the actual target for invocation frames. Java functional receiver calls require an exact catalog method capability; arbitrary lambda object members cannot execute the body. The catalog extension remains in parser/langmeta, with language facts flowing into the existing resolver. No new business package or second lookup engine is introduced. Parser 71 / Resolver 59 / Stdlib 3 invalidate prior analysis identities. Full acceptance and higher-order callback/async mechanisms remain open.

- The source matrix now has 308 passing non-Go observations, including JS/TS/Python/PHP initializer call isolation, Python typed key/alias checks and PHP array value-copy isolation. Go has 38 cases and 304 observations including named spawned closures and nested field/key paths. Extractor revisions advance to Go 73, JS 29, TS 114, Python 61 and PHP 47. The remaining language mechanisms and final acceptance stay open.

- Late resolver/pending passes now run the same parameter materializer again before final edge normalization. This fixes C++ source-call arguments exposed after the first pass without introducing another binding implementation. The ten-language gate reaches 200 observations. Actual source update/delete/recreation passes on both stores while retaining one query engine; projection revisions change at each publication.
- Invocation contexts use a configurable depth budget (default four); rejected pushes retain the exact boundary edge and `value_context_budget` gap. Query completeness also inspects visited breakpoints when no full path is materialized. New files stay within traversal/completeness and existing resolver responsibilities; the already-large packages are not split by arbitrary file count.

- The source gate now has 164 passing observations: ten non-Go languages with same/distinct fields, and seven with cross-call positive, call-isolation and overwrite checks, on Memory/SQLite in both directions. This is still a bounded mechanism subset.
- Query traversal consumes node-persisted parser value losses at endpoints, materialized paths and visited breakpoints. The same metadata survives normal storage and overlays; missing definitions and parser budgets remain explicit gaps instead of a clean empty result. File-level conservative attribution intentionally prioritizes incomplete-analysis reporting over silent omission. Parser contract revision advances to 69; C# extraction advances to 49.

- Production indexing and FlowTaint now gate the shared ten-language field-same/field-distinct source fixtures on Memory/SQLite in both directions: 80 observations, with actual parameter/local endpoints. All positive paths and negative isolation assertions pass. Go remains separately covered by the 32-case matrix. These tests do not close nested locations, pointer/alias, callback, async or consumer acceptance.
- Extractor revisions advance for C, C++, JavaScript, TypeScript, Python, PHP, Kotlin and Rust to invalidate graphs created before their changed extraction semantics. The parser binding contract and existing resolver revision remain authoritative; no migration or compatibility branch is added.

## 2026-11-01 Graph contract ownership and construction boundary

- Query policy aliases the shared basetypes query evidence vocabulary, including canonical state validation. The analysis-contract access/value proof gap also reuses the same constant. Serialized values and resolver/query behavior are unchanged; analysis and query revisions therefore remain unchanged.
- Removed unused exported legacy GraphView/route-projector constructors. Existing internal context-only composition remains authoritative; two internal test/benchmark callers now use that composition directly. The unchanged MGSAST graph architecture script passes. No constructor allowlist or second graph instance is introduced.
- Targeted policy/analysiscontract coverage is 86.7%/86.8%. Traverse's original isolated coverage was 73.6%; added overlay discovery regressions verify enriched facts remain discoverable without mutating the base and partial readers expose capability errors. Combined graphquery, flowquery and queryserv coverage reaches 81.43% (1943/2386 statements). Constructor removal does not add production traversal logic.

## 2026-11-01 Route participant reference and composition phase (completed)

- Extend the existing bounded router context traversal to collect registration evidence. Registration collections do not assert execution order or effective control.
- Reuse persisted lexical snapshots and scoped import facts for reference projection. Missing, dynamic or ambiguous evidence remains explicit; unique names alone cannot establish binding.
- Keep query logic in the existing route capability; no parallel graph traversal or audit-owned resolver.
- Scope composition by workspace/project/repository/file/lexical owner. Persisted import units constrain mounts; unresolved imports block unrelated-name fallback. Name-only mounts remain candidates, and cross-file global use never propagates by name. Multiple parents retain possible ancestor registrations without claiming runtime order.
- Fix temporary-registry-only projection: atomically rewrite stable Contract/Event instances and existing Provides dispatch metadata under the expected graph revision. Recompute original paths and local participants to keep repeated resolution idempotent. Real Memory/SQLite indexer tests check alias mounts, Go global/group registrations, exact bindings, canonical dispatch identity and complete repeated-query equality.
- Queryserv has 22 production files after review; this remains the existing public query projection capability. Import/lexical authorities and the contracts traversal are reused; no new business package or reverse dependency. Resolver revision 54 and query contract v22 invalidate earlier projections.
- Non-short contracts/queryserv/calltarget and expanded route indexer tests passed. Contracts coverage is 83.0%; queryserv coverage is 80.1%. Conflict alternatives retain separate sequences after binding; corrupt lexical snapshots fail only inside the selected frozen project boundary.
- Expanded indexer regression exposed cross-framework same-name mount fallback. Context identities now include language/framework; framework-neutral returned-router exports specialize only within candidate mounts. TypeScript Express no longer inherits a Fastify prefix. Persisted routemap event state now matches the contract's existing unique-handler promotion, which does not prove authorization.
- Full acceptance exposed cross-framework Contract/Event projection collisions in Hono; the event matcher now checks language and framework. The post-fix full indexer rerun passed 940 test items in 569.481 seconds. Every other package passed in the full module run, including testdata-indexer in 1177.720 seconds; final full vet passed. Workspace acceptance was closed by explicit fixes and reruns, not a fabricated single successful script run. Evidence is in ../TODO/[已实施]路由参与者引用绑定与传播实施方案.md.

## 2026-11-01 Access gap evidence

- Access edges without proven value transfer use the shared `access_value_flow_unproven` code instead of asserting missing memory binding. Explicit malformed field/container metadata remains separately classified.
- Traversal retains each rejected edge; normalized results carry its identity and root, pair, or query scope. Query contract v20 invalidates older query cache identities. Memory/SQLite and real-source focused checks cover this contract; it does not establish value propagation.

## 2026-11-01 Reverse taint memory binding

- Taint traversal no longer treats read/write access edges as value carriers merely because location metadata is present. It retains a memory binding gap, or a more specific malformed field/container gap, for pair and one-sided queries. Other flow profiles retain their access semantics. Query contract v18 invalidates prior query cache identities.
- Binding gaps are reconciled per endpoint pair so a path to one target cannot suppress another target's gap. Non-short targeted traverse, queryserv, flowquery and toolscontract tests passed; Memory/SQLite access parity, MGSAST graph providers, adapter and WebUI packages passed. Full workspace tests and real model scans were not run.
- Sink-only reverse traversal now applies the same memory, field and container binding checks as forward traversal before accepting read/write edges. Focused and full traverse package tests passed without short mode.
- Production Go extraction does not yet emit these memory binding facts. Field and index assignments still use coarse targets, so object identity and cross-location isolation require further implementation and real-source acceptance.

## 2026-11-01 Hono route queries and mechanism baseline

- Added real Hono parser→synthesis→Memory/SQLite→route projection checks, including same-method/path routers with distinct handlers. JavaScript extractor revision 24 rejects pre-binding graphs.
- Added seven controlled query-fact mechanisms on both stores, explicit callback/async and missing-binding gaps, and negative sink slots. These tests validate query contracts, not complete language extraction support.
- Four focused packages ordinary/race: 419 checks; indexer selection ordinary/race: 6 checks; relevant vet passed. Warm mechanism query baseline sampled three times. Evidence: ../mgsast/docs/根目录TODO四阶段收尾验收-20261101.md.

## 2026-11-01 Route registration identity closure

- Route synthesis now isolates registration positions, router scopes, frameworks and project boundaries; missing fallback identity aligns only to a unique compatible site. Scoped HTTP/WS node identities remain consistent with provider edge targets. Repeated equal-strength facts cannot resolve a genuine binding conflict.
- Exact-site JavaScript/TypeScript parser bindings suppress duplicate generic Express fallback across frameworks. Added shared JavaScript fixture, synthesis regression and real Memory/SQLite indexer parity. Parser contract 64 / JavaScript extractor 23 invalidate old graphs.
- Focused four-package tests and race: 219 passed; indexer selection: 13 passed; relevant vet passed. Detailed evidence: ../mgsast/docs/根目录三项正确性修复验收-20261101.md. Full local binding, middleware semantics and complete query coverage remain separate work.

## 2026-10-29 Java method dispatch signature filtering

- Method-dispatch snapshots in Memory and SQLite now include formal parameter nodes and `param_of` edges. The projector matches Java methods by ordered, complete parameter signatures after generic erasure; varargs use array-form signatures. Unknown or malformed signatures produce no projected dispatch edge.
- This prevents same-name, same-arity overloads with different parameter types from being reported as override targets. Simple versus qualified type-name equivalence and class-generic substitutions remain unresolved, so some valid dispatch relations may be omitted conservatively.
- Added a four-file Java fixture and an indexer integration regression. It checks that parser parameter positions/types, implementation edges, and the interface call survive indexing; the real projector keeps both `String` implementations and filters the same-arity `Integer` overload.
- Reused `ReceiverJava.java` for an indexer regression: the static caller's `value.receiverTarget()` resolves to the zero-argument method despite a same-name one-argument overload; CodeIndex SourceOperations retains the caller receiver and the callee's exact `this` range. The test joins evidence by indexed call target and owner span; it does not claim interprocedural value binding.
- Validation: Java Parser/tsmgr receiver tests, CodeIndex queryserv receiver tests, targeted indexer receiver tests, and traverse/Memory/SQLite package tests passed. mgsast tests remain deferred to the final stage.

## 2026-10-29 JavaScript/TypeScript 实例 receiver 查询

- 复用既有 SourceOperations DTO 与查询路径，透传 class instance method 的真实 `this` 语法范围；不改 Query 结构，也不新增 schema。
- JavaScript/TypeScript extractor revision 从 21/108 升至 22/109，避免复用缺少 receiver use 的旧索引。`TestSourceOperationsReceiverUses` 验证两种语言的精确范围及静态方法排除；mgsast 跨函数绑定留待最后阶段。

## 2026-10-29 目标类别、稳定存储与目标级 BindingGaps（待验证）

- SourceOperations DTO 双向传递 Result.TargetKind、Access.BaseStable 与 BindingGapFacts，复用原查询、克隆及 JSON 路径，不新增数据库 schema 或查询入口。
- ParserContractRevision=63，11 个语言 extractor revision 各递增 1，Query 契约升至 v16，要求重建旧索引。`go build ./...` 通过；按本轮约束未运行测试，DTO/查询回归待执行。

## 2026-10-29 接收者、引用方向与解构缺口查询

- SourceOperations 双向传递 ReceiverUses、BindingGaps 与实参 ReferenceMode；NodeInfo 暴露声明的 reference_mode，继续使用既有查询与存储路径。克隆、JSON 和共享样例生产查询回归通过。
- Query 契约升至 v15。analysiscontract/toolscontract/queryserv race 与定向 vet 通过；完整 indexer 包用时 432.730 秒并通过。testdata-indexer 在 8 分钟上限超时后单独按 20 分钟上限复查通过，测试输出 1061.913 秒、JSON 包总耗时 1141.878 秒，命令退出码 0。此前超时上限不足；包 PASS 后仍有约 80 秒收尾，未定位具体内部阶段，不判为解析失败或死锁。未再次执行单次全量命令。

## 2026-10-29 值投影与读写事实查询

- 既有 SourceOperations DTO 双向投影 ProjectedReturns、Results.ValuePath、Accesses，复用 Parser 深拷贝；嵌套路径、原始出现位置及写入标记经过克隆和 JSON 往返保持独立。没有新增查询入口或数据库 schema。
- 六语言共享真实 fixture 的生产查询回归核查返回槽 0 下的路径 [1]、实际接收目标与解构成员写入，定向 race 通过。toolscontract/analysiscontract/queryserv 完整 race 通过；查询契约断言同步更新。
- Parser 修订 61，11 个受影响 extractor 各提升 1；Query v14，Resolver 仍为 53。失效回归包含 C，不静默复用旧索引。本轮不重建 mgsast 索引或执行审计。


## 2026-10-29 Go 多返回转发事实投影

- 补充生产 SourceOperations 对共享 forwarded_returns.go 的查询回归，精确比对两层转发的调用/声明结果数、调用原始字节、普通/忽略接收槽，以及同一行两次调用分别对应的接收槽。定向 SourceOperations 回归通过；该结果不代替 mgsast 跨层验收。

- 现有 SourceOperations DTO 双向投影 ForwardedReturns；复用 Parser 深拷贝，JSON 往返保留调用字节身份和外层声明结果数。不新增查询入口或数据库 schema。
- Parser/Go 修订为 60/66，Query 为 codeindex-query-v13；旧索引须重建。新增此前 59/65 身份拒绝回归，本轮未执行 mgsast 索引、审计或测试。

## 2026-10-29 扩展槽位事实的分析身份

- 消费公共 Parser 固定序列、返回归属及 by_reference 参数类别，不新增图模型、数据库字段或查询入口。Query 契约提升至 v12，Parser 为 59，Resolver 仍为 53；新增旧修订拒绝回归，本地 go-sec-code 索引已重建。
- analysiscontract/toolscontract/queryserv/dataflow 定向 race 共 312 项通过。Memory/SQLite 相同真实槽位矩阵由 mgsast adapter 验证；工作区最终门禁另录。

## 2026-10-29 Python 固定字典展开身份

- ParserContractRevision 升至 58，Python extractor 升至 55；此前 57/54 的索引不能复用。新增旧身份的持久化及运行时失效回归。
- 固定映射复用既有具名实参事实及 SourceOperations 投影，未新增查询入口或 schema；Query v11、Resolver 53 保持不变。

## 2026-10-29 显式返回值的透明包装身份

- SourceOperations DTO 增加 TransparentReturns，映射内部真实表达式到原始返回槽位；Returns 原文保持不变。双向投影、深拷贝和 JSON 往返均保留该字段，没有新增查询入口或数据库 schema。
- Parser 契约升至 57，Go/Python/JavaScript/TypeScript/Java/C#/PHP/Kotlin/Rust/C/C++ extractor 分别为 65/54/18/105/37/41/40/22/47/9/29。逐语言旧身份和 Parser 旧身份均验证持久化及运行时索引失效；Query 升至 v11，Resolver 仍为 53。

## 2026-10-29 Go 具名结果声明投影

- 现有 SourceOperations DTO 双向投影 NamedReturns，复用 Parser 深拷贝；不新增查询入口或数据库字段。查询契约升至 v10，Parser/Go 修订为 56/64。
- DTO 往返、克隆隔离及旧分析身份失效回归通过。查询服务、toolscontract、analysiscontract 整包测试通过。

## 2026-10-29 括号返回接收的分析身份

- 复用 SourceOperations 查询及原有语法事实 DTO，无新增存储字段或查询入口。纯括号包装中的结果调用仍以内部真实调用范围关联图调用点。
- Go/Python/JavaScript/TypeScript/Java/C#/PHP/Kotlin/Rust/C/C++ extractor 修订分别提升至 63/53/17/104/36/40/39/21/46/8/28。逐语言旧修订回归检查持久化和运行时契约均要求重建，不静默复用缺少接收关系的索引。

## 2026-10-29 逐语言槽位补齐（实施中）

- 查询契约 v8 增加调用边的 receiver convention，复用 Parser metadata，不在审计侧推断类型。ParserContractRevision=54、Go extractor=62；新增 receiver 参数类别不占普通位置。
- 复核相邻生产路径发现 `resolver/dataflow` 也需消费方法表达式约定；现在按同一文件/行/列的调用边调整显式 receiver 位置，未知约定不把 receiver 错连普通形参。位置转换唯一归属 basetypes.ParameterPositionForCall；ResolverRuleRevision=53，旧索引必须重建。
- 新代码继续归属现有语言、pipeline、basetypes、queryserv、dataflow 包，无新增业务包或反向依赖；真实跨层回归使用共享 fixture，并经过 Journal 和报告重验。

## 2026-10-28 表达式身份查询契约

- `SourceOperations` 原查询补齐列、字节、出现位置、所属函数、直接调用实参及接收槽位；以 Parser 事实为唯一来源，不新增查询入口、解析器或图遍历。`SourceOperationFromFact/SourceFact` 负责边界投影，深拷贝复用 basetypes。
- `NodeInfo` 补齐已有参数声明的位置、类别和 variadic 标记；未知位置仍为 0，不猜测默认槽位。内存和 JSON/SQLite 数字投影使用同一 metadataInt。
- 查询契约升至 `codeindex-query-v7`；真实可变参数回归进一步发现 Go 形参节点漏传 variadic 标记，已在 Parser 产生处补齐。ParserContractRevision=53、Go 提取修订=61 使旧索引失效，Schema 仍为 16；ResolverRuleRevision 仍为 52。真实 Session 索引与 DTO/JSON/克隆回归由对应单测及 mgsast 跨层用例覆盖。
- 完整门禁仍在执行，未将定向通过表述为项目整体验收。

## 2026-10-25 C++ nominal declaration and definition candidates

The existing matcher consumes nominal signature facts only when the declaration proves all referenced namespace class names. Exact includes, unique definitions, call positions, owner and incomplete-visibility safeguards remain authoritative. Nodes and original arities are preserved; no virtual-dispatch rule is added. Parser/C++/resolver revisions are 51/26/50. TinyXML2 retains all 32 reviewed targets, with five extras and zero overflow sites. All six clone/equality sites retain seven exact source identities and unresolved primary edges across Memory/SQLite lifecycle checks. Final CountOne non-short workspace acceptance passes in 2122.69s: 425 packages, four-module vet/compile, frontend build, architecture/contracts and all coverage gates. C++ coverage is 1982/2186 (90.66788655%). See TODO/[已实施]Cpp自定义类型声明定义关联实施方案.md.

## 2026-10-24 Rust real-project truth baseline

Q2 freezes 34 source-reviewed anyhow call targets before the first graph comparison and reuses the Java/C# source-position, complete declaration and candidate evaluator. An independently reproduced generic-call omission is fixed in the existing Rust parser call adapter. Parser contract advances to 47 and Rust extractor to 44; old graphs and runtime identities are rejected without migration. The Memory baseline has 14 correct confirmations, 20 candidate sets containing the true target, five extra candidates and no wrong or missing calls. Configuration is unchanged; no semantic provider, macro expansion or cfg evaluation is implied. Three-language truth and snapshot acceptance passes in 22.653s; Java and C# retain their baselines. Analysiscontract complete race passes in 1.282s. Final CountOne workspace acceptance exits zero with PASS in 1345.34s, including frontend build, four-module compile/test/vet, architecture/contracts and full language coverage. Passing test packages are 103/25/110/187 (425 total); Rust root coverage is 1857/2057 (90.27710258%). See TODO/[已实施]Rust真实项目词法绑定评估记录.md; Java dependency-type work remains deferred.

## 2026-10-24 CSharp real-project truth baseline

Q1 reuses the frozen Dapper archive and reviews 35 directed internal call sites before indexing. Existing Java source-position/declaration/candidate checks now live in real_project_truth_test.go and accept an extractor; no production evaluation package or alternate lexical selector is introduced. Raw emission checks include method names, declaration matching uses existing exact-token metadata, and retained native trees are released by test cleanup. The C# baseline has six correct confirmations, 26 correct candidate sets, three unknowns, three extra candidates and zero wrong confirmed or missing calls. Java remains 31 confirmed plus five correct candidates. This does not establish project-wide or security-chain accuracy.

Three parser defects are fixed upstream: derived-interface edge kind, missing constructor declaration identity, and recovered argument syntax used as exact arity. Analysis identities advance to parser 46 and C# 37; immediate-previous identities are rejected, with no migration. Analysiscontract complete race passes in 1.249s. Final CountOne workspace acceptance exits zero with PASS in 1435.38s, including frontend build, four-module compile/test/vet, architecture/contracts and full language coverage. Passing test packages are 103/25/110/187 (425 total); C# root coverage is 1721/1906 (90.29380902%). See TODO/[已实施]CSharp真实项目词法绑定评估记录.md for reproducible inputs, measured gaps and final status; Java dependency-type work remains explicitly deferred.

## 2026-10-24 Pinned real-project quality evaluation

The frozen fix passes the complete CountOne workspace gate in 1443.76s with exit zero, all-module compile/test/vet, architecture/contracts and full language coverage. Current and historical UTF-16 logs contain 103/25/110/187 passing test packages (425 total) after removing BOM; prior totals omitted three first lines. Snapshot and Java truth tests pass twice, and analysiscontract complete race passes in 1.156s. Detailed evidence and pending capability gaps are recorded in TODO/[已实施]六语言真实项目评估首批记录.md.

Six upstream release archives with original licenses, exact commits and byte-preserving SHA256 manifests live only in vulndemo/others/lexical-real-projects. Existing indexer configuration and resolution metrics remain authoritative; new tests add independent source-position truth and immutable-input checks, not another resolver or framework. A directed Commons CLI sample has 36 parser calls, 31 correct confirmed targets and five single correct candidates with zero wrong or missing calls. javac and javap independently confirm the five static Util targets; incomplete inherited-value proof remains a measured capability gap, not a name-based fallback. The sample does not estimate whole-project or security-rule accuracy.

A legal generic throws endpoint previously caused Converter.java to fail indexing. The shared parser contract fix advances parser 44 to 45 and Java extractor 33 to 34; immediate-previous identities are rejected by dedicated tests. Old indexes require a rebuild. The prior implementation was committed in root 9696a14 and the corresponding child repositories before this evaluation; the acceptance below remains historical evidence for that tree.

## 2026-10-24 Six-language workspace acceptance complete

The frozen production tree passes the complete go-test-workspace.ps1 -CountOne gate: exit zero, WORKSPACE_TEST_RESULT=PASS, 1401.50s, without short or skip flags. Parser/semantic/codeindex/mgsast have 102/25/109/186 passing test packages, with vet passing for each module. Compilation, architecture, diagnostic and coverage contract gates and all language coverage checks pass. The latest complete indexer takes 291.348s and expanded testdata acceptance 50.738s; actual mgsast rule and SQLite audit regressions pass. Related race and dual-store lifecycle gates pass separately. Final identities are parser 44, resolver 47, C# extractor 36, Rust extractor 43, lexical wire 8 and import semantics 9. Existing indexes require a rebuild. The six-language plan is marked implemented only after this final pass; no code is committed.

## 2026-10-24 Full audit catalog receiver proof

Actual mgsast security-rule acceptance exposed missing evidence for Rust factory/fluent expressions and C# namespace imports. Rust derives chained receiver types only from selected declarations and declared catalog return metadata. C# retains lexical unknown while a shared system decision proves one namespace-import catalog member; source candidates cannot borrow this proof. The resolver rechecks the persisted facts and excludes same-scope source type homonyms, global using boundaries and incomplete snapshots. Parser contract 44, resolver rule 47, C# extractor 36 and Rust extractor 43 invalidate previous graphs; no storage migration is introduced.

## 2026-10-24 Expanded workspace regression review

Expanded testdata acceptance now follows effective edge classification, canonical PHP type identities and conservative inherited/include boundaries. Kotlin same-file private calls already have exact source endpoints; raw ResolutionUnspecified is interpreted through EffectiveEdgeResolutionState. Three Gradle script calls were previously omitted and now retain exact file owners, positions and arity as unknown calls. The candidate evaluation baseline changes to 59 calls and 14 without candidates, with independent assertions for all three script sites.

PHP isset/empty are reserved bare constructs, not shadowable function slots. Both builtin shadowing paths reuse the shared system classifier; ordinary include-dependent functions and receivers remain unknown. The web fixture requires at least 165 resolved edges, nine exact builtin constructs and thirteen unknown include-dependent calls. The easy PHP fixture separately verifies its three unknown include boundaries without lowering the confirmed-region budget. Java reflection evaluation counts four proven dynamic boundaries; inherited Class uncertainty is independently tested at the parser boundary.

## 2026-10-23 C++ expanded regression boundaries

Source declaration proof queries exact persisted declaration visibility points when an exclusive syntax end equals the file end. This accepts valid headers without trailing newlines without inventing source offsets. Receiver selectors start from the authoritative lexical root and require one visible exact field declaration per step; receiver_type metadata cannot substitute for that proof. Explicit C++ unknown states remain blocked across repeated resolution, including ADL and dependent call syntax. Nested owner metadata uses full native qualification.

## 2026-10-23 C++ lexical consumer migration accepted

Resolver rule 46 adds independent C++ certainty and exact source-declaration gates, including namespace-alias paths, receiver type-parameter uncertainty and resolved header units. All language certainty gates now share one dispatcher; C++ argument/results use structural callsite identity. Final C++ adapter coverage is 154/157 (98.09%), standalone calltarget 82.2%; complete race and vet pass. Memory/SQLite lifecycle checks every node, edge and metadata across edit/restore/delete/repeated resolution/clone/reopen. Expanded indexer passes in 347.144s. Missing snapshots cannot confirm a previously bound source target. The final four-module workspace gate remains pending.

## 2026-10-23 C lexical consumer migration accepted

C source and builtin decisions consume authoritative ordinary identifier facts; tag, label and member lookups remain independent. Include/unit evidence and indirect-call analysis keep their existing ownership. Structural call identity also governs argument and result projections.

Resolver rule 45 enables C lexical candidate filtering and conservative unknown-slot gates. A header candidate requires a resolved exact target unit and a complete persisted function declaration fact; the declarator-end visibility point is checked independently from the source name token. A prototype remains its own source declaration instead of borrowing a definition's identity. Header fields require selected receiver facts, matching analysis scope and exact member facts. The C resolver covers 67/68 statements (98.53%); standalone calltarget covers 81.6%. Dual-store full lifecycle/reopen passes, full indexer passes in 310.883s and focused race/vet pass. Canonical JSON comparisons preserve all metadata while removing typed-struct/map key-order differences.

## 2026-10-23 PHP lexical consumer migration accepted

PHP consumes separate variable, function, type and constant facts, preserves exact namespace/import classification and projects argument/results through structural call identity. Batch identities are PHP extractor 36, parser contract 41, resolver rule 44, import semantics 9 and lexical wire 7. The PHP resolver adapter covers 97.48%, standalone calltarget covers 81.3%, complete indexer passed in 340.815s, and dual-store lifecycle/reopen tests passed. Imported argument names follow the exact structural callee while correctly owned parameter endpoints remain intact. The workspace compile gate passed for all four modules; final workspace tests remain pending.

## 2026-10-23 Rust lexical consumer migration accepted

Rust calltarget reads authoritative file snapshots with distinct macro/value/type namespaces and exact local item declaration filtering. Unknown and uninitialized slots, generic receiver types and homonymous source types cannot become confirmed concrete dispatch through name heuristics. Exact persisted import units distinguish qualified free functions from receiver methods; standalone root crates can resolve modules outside src. Method-name overlap cannot infer Rust trait implementations. Arguments and results reuse structural caller/column identity; stable closure targets additionally match persisted initializer positions. Rust batch identities were extractor 42, parser contract 40, resolver rule 43 and lexical wire 6. Dual-store edit/delete/restore, repeated resolution and reopen pass; final indexer full tests pass in 296.133s. New Rust resolver coverage is 95.60%, standalone calltarget coverage 80.7%; relevant race and vet pass.

## 2026-10-23 C# lexical consumer identity

Calltarget enables C# authoritative file facts and exact callable declaration filtering. Unknown/uninitialized receiver slots, dynamic and generic type parameters cannot be promoted through name or receiver heuristics. Original lexical names survive unresolved retargeting and repeated resolution. Parser contract 39 accounts for nested callable ownership/captures, resolver rule 42 invalidates older decisions; extractor 35 and lexical wire 5 remain the current C# batch identities. Prior parser/resolver identities are explicitly rejected by revision tests.

Memory/SQLite full graph lifecycle fixtures exercise aliases, nested callables, deferred captures and generic/dynamic boundaries. C# argument and call-result projections follow the exact structural call owner, file, line and column. Unknown calls retain unresolved argument targets and caller result placeholders; they cannot independently confirm source parameters or callees. Global-using file deletion/restoration and repeated resolution preserve complete graph parity in both backends. Final indexer package passes in 289.213s; focused race and vet pass. See TODO/[已实施]CSharp词法绑定验收记录.md.

## 2026-10-23 C# lexical foundation identity (historical stage)

C# extraction now publishes source-local lexical snapshots through the existing parser file-node path. Extractor revision 35 rejects prior revision 34 graphs without those facts. Parser contract 38, resolver rule 41 and lexical wire version 5 remain unchanged: calltarget has not yet enabled C# authoritative candidate filtering, and consumer migration plus dual-store acceptance remain pending. Revision tests verify rebuilding the previous C# identity without coupling the change to unrelated language revisions.

## 2026-10-23 Kotlin expanded regression repair

Canonical Kotlin import slots no longer require duplicated import_path metadata on a bare call. The lexical adapter reuses importedSymbolForEdge and requires consistent canonical import identities; conflicting imports, including later occurrences, do not overwrite each other. Candidate visibility intersects the imported name, target unit and caller analysis scope. The alias decision preserves import_local_name before retargeting, so subsequent passes query the original occupied slot rather than the renamed target. Missing, ambiguous, shadowed and unknown imports retain conservative decisions. No production package or file is added; existing lexical responsibilities remain in calltarget. Resolver rule revision 41 invalidates cached blocked-alias decisions; parser and extractor versions remain unchanged.

The Kotlin member and receiver-flow fixtures now put a newline before class-member closure, avoiding the actual grammar's missing automatic-semicolon nodes. A parser test rejects syntax errors or incomplete snapshots for these fixtures. Only fixture source positions change; receiver, graph path and target assertions remain intact. Exact shifted line assertions follow the three added newlines. The new cross-file import fixture is owned by vulndemo, and Memory/SQLite tests check repeated ResolveAll and caller reindexing. Final validation is recorded in TODO/[已实施]Kotlin扩大回归修复验收记录.md.

## 2026-10-23 Java lexical acceptance

Java producer snapshots now persist through the existing file-node codec. Resolver namespace selection distinguishes bare methods, value receivers and constructors; exact name-token metadata retains source overload identities even when graph declaration spans begin at modifiers. Selected static imports reuse parser import facts for owner evidence. Unknown snapshots retain bounded candidates without definite source or builtin promotion.

Return materialization uses caller_callable when present, preserving the original owner after From has already been resolved; exact source columns synchronize return sources with structural calls. A Java overload regression and both storage backends verify idempotence. Parser contract is 38, resolver rule 40, Java extractor 33 and lexical format 5. Java-specific gates pass, while expanded indexer regression exposes Kotlin failures; no whole-workspace gate is claimed. Full details: TODO/[已实施]Java词法绑定验收记录.md.

## 2026-10-23 Java batch prerequisite: namespace wire contract

Shared lexical format 5 adds explicit value/type/method categories to declarations, redirects, and ambient writes. Parser contract 37 and resolver rule 39 invalidate persisted format-4 facts and their cached decisions. Existing producers retain empty-namespace behavior; their extractor revisions advance together (Go 59, Python 51, JavaScript 15, TypeScript 102, Kotlin 19) because their serialized format version changes. Java has not yet been migrated, so its extractor revision remains 32. No compatibility decoder, schema migration, or batch acceptance is implied. Shared lookup and namespace codec tests pass; language integration remains pending.

## 2026-10-23 Kotlin lexical integration in progress

Kotlin is now enabled in the persisted lexical resolver path. Package aggregation is deterministic by sorted file identities, includes overload declaration positions and isolates language/analysis-scope/package boundaries. A file-level wildcard boundary permits same-package declarations to be checked first; a receiver boundary does not. Rejected weak Kotlin source targets restore their bare callable identity when authoritative lookup proves absence, removing stale source package/file qualifiers that otherwise prevent builtin catalog fallback. An isolated resolver regression and real parser/indexer fixtures cover this distinction.

The existing review lifecycle harness now includes a Kotlin fixture with file initialization, source functions, parameter/local shadows, delayed captures, inheritance, extensions and receiver lambdas. Memory/SQLite real edits, restore/delete, repeated resolution, memory clone and SQLite reopen pass with independent source markers and complete edge JSON. Standalone calltarget race coverage exceeds 80%; Kotlin's final full-workspace acceptance is pending. No commit or completion of later languages is implied.

Parser contract revision 36 invalidates stored format-3 lexical snapshots after format 4 introduces explicit ordered visibility, overloaded declaration identities and implicit names. No migration or fallback decoder is added. Kotlin remains unsupported by the resolver until its complete producer/consumer and package-name paths are integrated and tested; this prerequisite change does not imply Kotlin batch acceptance.

Kotlin extractor revision becomes 18. Resolver rule 38 adds explicit overloaded declaration identities and language-isolated package indexes. Go retains directory-based aggregation; Kotlin uses analysis scope and package identity across directories. Package candidates must match stored source files and exact declaration positions, including additional overload identities, while local declarations select their own environment. Standalone package-boundary tests cover scope/language/package isolation, multiple overload locations and local shadows. The calltarget package now contains twenty production files; new responsibilities must fit existing files or require a further business split.

## 2026-10-23 Lexical boundary acceptance

Final full workspace acceptance passes in 1204.47 seconds with 411 tested packages, all module builds/tests/vet, frontend, architecture/diagnostic checks and twelve exact language coverage gates. Standalone calltarget race coverage reaches 3058/3822 without combined coverage substitution. Core review persistence/lifecycle race passes eleven tests/subtests without skips in 30.806 seconds. The earlier interrupted run is excluded. Kotlin begins the next batch; no commit is implied.

## 2026-10-23 Lexical boundary strengthening

Standalone calltarget unit coverage was remeasured at 2716/3822 statements (71.0623%). New independent tests cover immutable snapshot readers, cancellation, receiver value/return paths and cycles, Java parent and return-chain ownership, exact callable catalogs, arity rejection, heuristic fallback provenance and missing lexical ownership. Standalone race coverage reaches 3058/3822 (80.01046572475144%); combined integration coverage is not substituted. Existing review persistence/lifecycle tests now exercise parenthesized writes, global member/rest edits and default-RHS reads, plus Python keyword-pattern labels, using independent source markers and complete edge JSON across Memory/SQLite. These deterministic semantic gates remain in short mode despite exceeding ten seconds. Final workspace acceptance of this batch is pending. No commit is implied.

## 2026-10-23 Lexical review repairs

The previous full workspace pass remains historical evidence; four newly reproduced semantic gaps reopened acceptance. Parser-owned format-3 ambient writes and evaluation environments flow through the existing resolver query without language-AST interpretation here. The independent fixture, complete persisted JSON, dual-store lifecycle and real edit oracles cover these repairs. Preserve stronger provider evidence and avoid confirming targets under unknown effects. Final acceptance now passes and both related plans are archived.

The integration regression exposed a later shared language-builtin promotion that ignored unknown effects when no source binding existed. The parser-owned catalog now respects lexical adjudication; calltarget requires no additional production branch or syntax interpretation. Resolver rule 37, parser contract 35 and import semantics 8 invalidate analysis results. Independent fixture markers remain authoritative: missing computed/default/top-level call edges were repaired at extraction, not removed from the oracle.

Final core short race passes 79 tests/subtests with no skips in 111.075 seconds, including real semantic edits/deletion/restoration, repeat resolution, Memory clone and SQLite reopen. These are necessary correctness gates even where persistence tests exceed ten seconds. Final related CodeIndex race passes all eight packages, including indexer in 688.946 seconds and resolver/pipeline after its synthetic filter fixture gained complete/missing/incomplete fact cases. Final workspace acceptance passes with exit code 0 in 1214.47 seconds: 411 tested packages, all four module compilation/tests/vet, frontend build, architecture and script contracts, and all 12 language coverage gates. See TODO/[已实施]Python与JSTS词法缺陷修复验收记录.md for the current batch; the preceding acceptance remains historical. No commit was made.

## 2026-10-23 Python and JS/TS lexical migration

One batch extends the parser-owned immutable lexical snapshot through Python and JS/TS. Resolver sessions load all four supported lexical languages, preserve Go-only package aggregation, and select source candidates using the actual binding declaration. Known occupancy, uninitialized slots, and unknown dynamic/temporal evidence block intrinsic fallback while retaining candidate diagnostics. Strong compiler/provider evidence remains protected. Syntax facts remain parser-owned; resolver does not interpret language ASTs. Full workspace tests run after implementation of all requested languages.

Candidate caches include callsite position. Runtime/catalog targets keep their existing boundary. Repeated module import assignments in Python are unknown inside delayed callables; declaration source order no longer chooses a module value. Candidate collection retains plausible functions without confirming them. Subsequent import/receiver passes and cross-repository fallback respect lexical adjudication; cross-repository filtering previously erased policy counts on its first run, causing repeat-resolution metadata drift.

New core tests use independent fixture state markers and compare complete persisted call-edge JSON across Memory/SQLite, repeated resolution, clone/reopen, real edits/restoration and fresh full indexing. Additional edits cover local declaration moves, global/nonlocal changes, let/var changes and actual file deletion/restoration. Existing import-callee mutation tests continue to cover unchanged callers after imported declarations change. Resolver rules advance to 36; import semantics advance to 7 because CommonJS facts now require an unshadowed require binding.

Final workspace acceptance passes with exit code 0 in 1317.58 seconds: frontend build, all four module compilation/tests/vet, architecture checks, coverage/diagnostic contract tests, and all 12 language coverage gates. All 411 tested packages pass, including 109 codeindex packages. The complete related race run passes, including indexer in 816.237 seconds; the final core short race run passes 284 tests/subtests with no skips. Whole calltarget coverage is 84.3799% across the unit/integration combination (3225/3822 statements); standalone unit coverage is separately retained as 71.0623%. See TODO/[已实施]Python与JSTS词法作用域实施验收记录.md for commands, exact metrics, retained failed-round diagnoses, and scope boundaries. No commit was made.

## 2026-10-23 Go lexical facts and builtin decisions

Baseline before this batch: root 3c386e37433fe00689ebe6e9e1766391e69a57b3; parser 6ae2b8c6d809eb4cfd2724e73c647da8fc9f0755; codeindex 8a2776d57686ce0ba20b474bdc2e0b847928996d; vulndemo b86a30eacf46d55f411dcc4dca077ba8b24f0863. The previous grouped-arity/Kotlin/builtin-shadow changes, binding matrix/mutation tests, fixtures, revisions 32/34/Go55/Kotlin17, and acceptance record were already uncommitted. They are retained. The root mgsast pointer differs from its recorded commit due to an external documentation commit; this batch does not change it or commit any module.

Resolver sessions decode Go file snapshots once and index them by analysis ScopeID plus canonical file path. Same-package declarations are indexed by scope, directory, package and name. File-local bindings precede package declarations; imports remain file-local. Missing/incomplete facts never prove that an intrinsic builtin is visible. Explicitly bound non-function names block even weak prebound source calls; unknown non-builtin names continue through the existing candidate pipeline rather than losing candidate evidence. Structured receiver calls and stronger LSP evidence retain their original protection.

The lexical lookup result is recorded separately from MetaBuiltinShadowed: unknown evidence without a known occupant does not assert a declaration exists. A known local, parameter, type, constant, or import blocks catalog fallback and retains an unresolved call. Function values are conservatively unresolved without a proven callable value. Source functions and catalog arity/type diagnostics continue through the existing candidate filter.

The persisted payload is an immutable JSON string owned by parser/modelutils/lexical. No new database schema or migration is introduced. Invalid snapshot decoding aborts resolver construction with file context. Core tests cover scope isolation, missing/corrupt facts, statement boundaries, clone/reopen, repeated resolution, real block/name edits, unchanged callers after package declaration edits, deletion and restoration. Unknown lexical decisions retain compatible source candidates and existing arity exclusions without promoting them to a resolved target; changed facts clear obsolete lexical and shadow metadata even without reparsing the caller.

Complete non-short tests pass in calltarget, indexer, analysiscontract, graph_memory, and graph_sqlite (indexer 238.546 seconds). Complete calltarget race tests and related vet pass. The short-mode core race run passes 116 tests/subtests with no skips. Complete parser tests pass in 89 tested packages. Calltarget's overall coverage is 71.2%, an existing package-wide gap; the lexical facts file is 84.6% and the shadow decision file is 97.6%. The Go first-batch acceptance record contains commands, logs, and architecture checks.

Core edited-incremental and backend-equivalence tests remain enabled in short mode because they guard call-binding correctness. New shared packages each contain two production files; calltarget contains 19. Go's existing 53-file language root does not gain a production file. Python and JS/TS migration and final workspace acceptance remain open; this batch is not committed automatically.

## 2026-10-22 CLI exclusion and incremental parity

The CLI now builds its existing IndexConfig exclusion specification before ScanLayoutContext, so Phase0 and IndexPrecontext share the same test-file policy. No new exclusion model or matching implementation was introduced. Cancellation is also passed to Phase0.

The full/incremental regression exposed a second bypass: explicit ReindexFilesContext requests reparsed excluded paths. Incremental staging now intersects affected paths with the existing sourcewalk result before parsing and route enrichment, then publishes that same walk's mtimes. Invalidation still includes excluded/deleted paths so their stale graph facts are removed. The unused ExistingFiles entry was removed. New selection code stays in the existing indexer file; package dependencies and production file counts do not increase.

The reusable fixture is vulndemo/others/test-exclusion. The core CLI regression compares exact file identities for default exclusion and explicit inclusion through CLI, IndexCtx, IndexPrecontext and explicit incremental reindex, with a separate SQLite publication regression. A real no-semantic go-sec-code CLI run indexes 24 source files by default and 27 with --include-test-files, restoring exactly overflow_test.go, slice_test.go and utf8_test.go under pkg/handler/research. Full non-short related tests passed in 20 packages (indexer 241.778 seconds), followed by a complete CLI package rerun after adding SQLite coverage. Targeted race, vet and architecture checks passed. The new selection function has 100% statement coverage; core regressions remain enabled in short mode.

## 2026-10-22 Builtin binding follow-up acceptance

Go lexical binding must be evaluated before argument compatibility: rejecting a same-unit source `len` signature previously admitted the builtin homonym. Source visibility is checked with existing callable policy; call compatibility remains in the existing candidate pipeline, with exclusion evidence retained. The existing local receiver-binding lookup also detects callable parameters and locals. A resolver-owned `builtin_shadowed` fact blocks both catalog entry points. Compiler-confirmed targets remain protected by the existing origin guard. Source rebinding drops stale system-catalog evidence. Imported name ambiguity now returns its concrete candidates instead of falling through to a weaker name lookup. No production package or file was added; dependencies remain calltarget -> callresolution/callablepolicy and parser/langmeta/system -> basetypes/catalog. Resolver revision is 33.

Reusable fixtures live in vulndemo/others/builtin-binding/go-arity and go-callable. The existing Memory/SQLite full/incremental matrix now covers six fixtures and asserts one authoritative callsite edge. Direct tests cover unique, ambiguous, arity-conflicting, prebound, callable-parameter, receiver and missing-source decisions. Both modified lexical decision functions reach 100% statement coverage. The system package reaches 88.0%. Combined calltarget unit and full indexer integration coverage is 83.9%; unit-only calltarget coverage is 70.6%.

The no-semantic IndexCtx rebuild excludes tests, uses one worker and disables crash isolation and external providers. Its 486 nodes, 1024 edges (excluding row IDs) and 92 bindings exactly equal the saved ownership-acceptance snapshot. Default hotspots return 39 local objects; including external symbols returns 129. The first 25 include 0 and 21 external objects respectively. DeCompressTar retains its local caller and scores 10; BadQueryUser retains its handler reference and route reachability and scores 8. Write, JSON and log.Println remain standard-library/dependency APIs with 11, 19 and 7 incoming calls. The current fmt console-output rule removes its confirmed output calls; no new name-only filter was introduced. Historical rank differences involve a different scoring revision and do not establish a binding improvement. Repeated complete hotspot results match after excluding generated_at.

An old snapshot is rejected read-only with an explicit rebuild-required error. An isolated copy rebuilds through IndexCtx with ContextContractRebuilt=true, closes its writer, loads read-only, and opens again with ContextContractRebuilt=false. Hotspot results remain identical. Immutable read-only connections must be opened after the writer closes/checkpoints; an initial diagnostic helper violated that lifecycle and was corrected. The CLI precontext path included three test files despite its exclusion configuration, so its exploratory 589-node/1270-edge snapshot is not the comparable baseline; acceptance uses the configured IndexCtx entry point. No active index was overwritten and no migration was added.

Default TEMP and explicit workspace GOTMPDIR both execute mgsast/skills successfully with count-one compilation. The earlier 0xffffffff failure is not reproduced and no system component is blamed. Full workspace compile succeeds twice (421.72 and 380.58 seconds) with GOTMPDIR unset; exact commands are recorded in TODO/[已实施]内置符号绑定修复验收记录.md. Existing cache-path/startup-script edits and the mgsast repeated-search commit are included under the user's explicit scope choice. That existing frontend commit receives focused regression, lint and build validation.

## 2026-10-22 Hotspot schema and Kotlin candidate-gap follow-up

The hotspot MCP schema already matches the query DTO and frontend consumers. Its test now asserts both optional sorting fields, exact allowed values, string types and defaults; no production API behavior changed.

The Kotlin candidate-gap discrepancy was a real false resolution, not a stale expected count. A zero-argument call could not access a private declaration in another file, then fell through to the builtin run entry without an arity check. Ordinary Kotlin call edges also copied a same-name declaration's parameter range instead of reading actual arguments; absent declarations therefore erased known call counts. They now count actual AST arguments, including trailing lambdas, while spread arguments remain unknown. The shared builtin loader retains the existing SymbolSpec arity metadata, and system.ResolveBuiltinCall checks it for both parser and resolver callers. Parser-owned and late-resolver builtin nodes carry catalog signatures so a valid sibling call cannot create an unconstrained node that resolves an invalid call. All changes remain within existing production packages and files.

The new Kotlin fixture is maintained in vulndemo/others/kotlin-builtin-arity. Indexing regressions verify complete canonical targets, scope, source positions, actual counts and exclusion evidence for zero-argument builtin calls, valid lambda calls and same-file/cross-file private calls. This small core correctness gate stays enabled in short mode. The candidate-gap baseline remains unchanged and passes with 56 calls and 11 no-candidate calls, including the intended Kotlin gap. Builtin catalog version is 3, parser contract revision 31 and resolver rule revision 32; existing indexes require rebuilding, with no migration.

Focused non-short tests pass for the schema, builtin resolver, Kotlin boundaries and candidate-gap evaluation. Full package tests pass for parser/langmeta/builtin, parser/langmeta/system, parser/languages/langutils/parserowned and parser/languages/kotlin (coverage 88.2%, 88.0%, 86.9% and 90.2%), plus codeindex/mcp/toolapi, codeindex/resolver/passes and codeindex/analysiscontract. Relevant vet and focused race checks pass. Candidate-gap evaluation completes in 4.96 seconds; the new core integration matrix takes 0.66 seconds. Evidence: %TEMP%/mgcodesec-next12-parser-tests.json, mgcodesec-next12-parser-cover.out, mgcodesec-next12-index-tests.json, mgcodesec-next12-full-packages.json, mgcodesec-next12-race.json and mgcodesec-next12-vet.log. Diff checks pass for parser, codeindex and vulndemo. This follow-up does not rerun full workspace acceptance, rebuild databases or create commits.

## 2026-10-22 Ownership acceptance tasks 1-4 (historical stage)

Contracts coverage increased from 76.8% to 84.86% (527/621 statements), using behavioral regressions for source-backed wrapper expansion, missing source, canonical prefix updates, preservation of peer contracts, cancellation, and cross-project route binding. Prefix application now uses the existing Registry.ReplaceInstance API: ReplaceByID deliberately retains the old ID and was inappropriate for a canonical route-key change.

The producer audit covered all 224 explicit ownership sites: C 10, C++ 16, C# 17, Go 23, Java 22, JavaScript 21, Kotlin 12, PHP 15, Python 22, Rust 18, TypeScript 33, shared producers 12, and MyBatis 3. Declaration producers retain ownership; configuration keys, SQL resources, messaging topics, synthetic annotation references, native-event references and external catalog symbols do not inherit it. Local upgrade operations, tracing/channel operations, route definitions, tasks, notebook cells and codegen declarations represent local code facts. TypeScript generic WebSocket methods and tRPC client hooks now retain Unknown. tRPC consumer direction is preserved through route projection and contract synthesis. A generic WebSocket registration no longer proves provider-symbol ownership during synthesis; explicit server route/framework evidence still permits it. Route provider candidates, including recorded IDs and existing Provides endpoints, are filtered through the complete scope tuple before inheritance. No new production package or production file was introduced.

The independent `vulndemo/others/go-sec-code/codeindex.ownership-acceptance.sqlite` snapshot was rebuilt with tests excluded and semantic/LSP/SCIP/GoAnalysis/crash isolation disabled, one worker, matching the earlier candidate configuration. SQLite integrity is OK. Its 486 complete node rows, 1024 complete edge rows (excluding auto-increment row IDs), and 92 complete import-binding rows equal the version 28 snapshot. Four Unknown nodes remain: DataSourceName, env::DataSourceName, and two external HTTP consumer occurrences. No active database was overwritten.

All 39 complete hotspot objects and result metadata match, excluding only GeneratedAt. The historical snapshot has a stale analysis contract, so immutable SQL facts were replayed into an isolated memory graph rather than changing its metadata or treating it as a current index. The replayed current snapshot was also compared with the real current SQLite query result to verify projection fidelity. Query results are untruncated. Evidence: `%TEMP%/mgcodesec-ownership-hotspots.json`, `%TEMP%/mgcodesec-contracts-final-tests.json` and `%TEMP%/mgcodesec-contracts-final-cover.out`. New deterministic resolver tests complete in under one second and remain enabled in short mode.

Current ParserContractRevision is 30 and ResolverRuleRevision is 31. The workspace cache path and diagnostic contract assertion now follow AGENTS.common.md (gobuild). Relevant race regressions, frontend installation/build, architecture checks and diagnostic contract checks passed. The first compile run passed every package except mgsast/skills, whose temporary executable could not be launched; its immediate isolated count-one compile/run retry passed. Remaining acceptance reused those completed frontend/compile steps.

Full non-short tests passed for parser, semantic and mgsast; all four modules passed vet. CodeIndex completed its full run with two existing failures: TestRiskHotspotsSchemaMatchesConsumerContract omits the supported sort_by/sort_order fields in its expected schema; TestIndexer_CandidateGapEvaluation expects one Kotlin no-candidate call, while the actual count is zero. Both reproduce with untouched codeindex d91e71b6 and parser 45b24762 in isolated worktrees; the baseline candidate binary ran against the same fixture paths and returned the same complete aggregate as the modified workspace. No expectations were relaxed. All 12 language-package coverage gates passed (90.0496% to 90.3356%). A full workspace PASS is not claimed. Evidence is retained under %TEMP%: mgcodesec-ownership-workspace-final.log, mgcodesec-74c727e2a9d749e08b95b7087a9562c4/go-test-codeindex.log, mgcodesec-ownership-baseline-tests.log, mgcodesec-ownership-baseline-candidate-tests.log, mgcodesec-ownership-mgsast-tests.log, mgcodesec-ownership-mgsast-vet.log, mgcodesec-ownership-codeindex-vet.log, and mgcodesec-ownership-language-coverage.log.

The existing scanner test file was split by responsibility: gRPC cases now reside in grpc_extractor_test.go. The original file is 461 lines and the new file is 95 lines; scanner regression passes after the split.

Commit preparation scope: parser ownership producers, shared contracts, graph projection and regressions; codeindex classification, binding, prefix replacement, context wiring and verification documentation; root workspace cache alignment. Preserve unrelated root mgsast pointer changes. Database snapshots, temporary helpers, validation logs and caches are excluded. This acceptance task prepares the changes for review and does not create commits.

## 2026-10-22 Rails binding ownership follow-up (historical stage)

Rails source scanning now emits controller/action facts without guessing a cross-file symbol. The resolver is the sole binding authority: a nonempty identical ScopeID and equal workspace/repository/project identity are required; all matching callable candidates are retained and sorted. Only one candidate permits resolved binding and class inheritance. Missing and ambiguous targets retain Unknown, binding status and route diagnostics without Provides edges. Generic route binding does not re-adjudicate Rails facts or erase their candidate evidence. Matching no longer accepts arbitrary controller substrings. No production packages or files were added; tests stay beside the existing resolver. Resolver rule revision advances to 30 and parser contract revision to 29. Existing databases require rebuilding; no migration is introduced.

Non-short regression passed for `./parser/...`, `./codeindex/resolver/contracts/...`, `./codeindex/separser/...`, `./codeindex/analysiscontract` and `./codeindex/indexer/...`; the indexer package completed in 248.643 seconds. Targeted Rails binding, resource-reference and server-definition race checks passed, followed by a complete contracts race run after stale-diagnostic cleanup. Relevant vet and diff checks passed. The new candidate selector has 100% statement coverage; the measured contracts package total is 76.8%, below the repository's 80% package target, so this follow-up does not claim that overall coverage gate is satisfied. The new deterministic binding matrix completes in under one second and remains enabled in short mode. No database was rebuilt during this follow-up, and no full workspace test pass is claimed.

## 2026-10-22 Producer-owned module classification

- Complete extractor adoption now covers all 12 registered languages, not just route producers. Ordinary declarations, package definitions, parameters, locals, closures, generic parameters, flags, tasks, WebSockets, tracing events and shared framework producers explicitly state ownership. MyBatis uses the same emitter. Node and file construction share basetypes.ApplyCurrentModuleOwnership; Phase 1's ClassifySourceNodes fallback and its node-kind whitelist were deleted. The discovered manifest/member callback remains restricted to file production.
- Full-adoption validation passed: 87 parser test packages, 22 related CodeIndex test packages (non-short), final registry-complete ownership/identity tests for all seven module classes, resource-reference tests, race checks, parser/codeindex vet, and semantic/mgsast production builds. The earlier broad downstream test-binary compilation was stopped and is not counted as passing tests; downstream verification uses go build. The version-28 independent snapshot codeindex.all-producer-classification.sqlite matches the version-27 candidate exactly for all 486 node records, 1024 edges and 92 import bindings; integrity_check passes and the same four resource nodes remain unknown. The active database is not overwritten.

- Dependency graph materialization consumes the same per-module ParserContext used by import classification. It calls ParserContext.ClassifyImportModule rather than maintaining another path/protocol classifier or a parallel classification map. Missing context remains unknown.
- Source discovery supplies ModuleContext.ModuleClass. NodeSpec.OwnedByCurrentModule identifies module-owned definitions through the existing Node constructor; the separate SourceNode entry point was removed. Route producers in Go, C#, Java, Kotlin, PHP, Python, Rust, TypeScript and JavaScript now use this rule, including their router-composition facts and Go log events. Referenced resources remain unchanged. Source provenance alone does not imply ownership; import classification and confirmed provider binding remain authoritative in their respective stages.
- Constructor consolidation verification: full, non-short tests passed for indexer, enrich/modulelink, separser/contractmodel, separser/synthesis and resolver/contracts. Parser passed all 87 test packages, followed by ownership/resource and real Go/JavaScript/Python extraction tests; vet passed for tsemitter and all language packages. These checks do not constitute a full workspace test or publish a rebuilt database.
- Contract synthesis and graph-level provider binding share contractmodel.BindProvider. Only confirmed provider bindings supply ownership; consumers do not inherit the caller's module. Binding success also replaces stale binding status/reason/candidate metadata. Existing explicit module classifications remain unchanged. Rails bindings now persist the updated node, matching the route binding path.
- ContractBindingStatus and all four existing binding state values are centralized in parser/basetypes/const_meta_contract.go. The local synthesis definitions and temporary contractmodel constant are removed. RouterResolutionResolved remains specific to route extraction, not source-symbol binding.
- Physical location and module ownership are independent: NormalizeNodeLocation retains a real source path with an unknown line on a dependency declaration. External/synthetic endpoints without source lines still discard borrowed paths. This prevents assigning a dependency category from invalidating its already canonical manifest node identity.
- ParserContractRevision advances from 26 through the intermediate 27 to 28 for complete producer adoption; existing databases require a complete rebuild. No schema migration, ownership metadata mirror, event whitelist, protocol-string classification or general graph ownership propagation is introduced.
- A same-configuration, no-semantic go-sec-code snapshot has the same 486 node IDs, 1024 edges and 92 import bindings as the previous saved snapshot. Exactly 96 classifications change: 18 dependency modules, 55 local events and 23 local provider contracts. Only those 23 contracts also change binding metadata, replacing stale invalid/missing-symbol diagnostics with resolved provider bindings. Unknown drops from 100 to 4 (one config key, one environment contract, two external HTTP consumer contracts). integrity_check passes.
- The currently active codeindex.sqlite changed independently to 520 nodes/1311 edges during this work, so it is not an equivalent baseline. The new snapshot is retained as codeindex.producer-classification.sqlite and is not published over that concurrently changed database. Old-contract snapshots are correctly rejected by the public read-only API; hotspot identity across contract versions has not been claimed for this revision.

## 2026-10-22 Source declaration module classification (historical stage, superseded above)

- Extend the existing indexer/internal/identity classification entry before supplementary synthesis and graph writes. Full and incremental indexing share it. No new package, dependency, schema field, ownership mirror or migration is introduced.
- The source whitelist is file, function, method, closure, type, interface, field, variable, constant, enum member, parameter, local, generic parameter and macro. DeclarationSource, a matching discovered repository file and a non-external boundary are required; all except file also require a real source line. Existing explicit classes are preserved. Parameters and locals use direct parser location facts, not graph inheritance; missing/conflicting evidence stays unknown.
- Module/package, contract, event, configuration, generated, inline, synthetic and external producers are excluded. Parser-produced file nodes are classified at the same boundary, independently of their line numbers. Phase 2 injects ClassifyDiscoveredFile through enrich into modulelink: only the discovered manifest/member file producer invokes the shared classifier before writes; its module/package artifacts are never passed to it. This callback keeps dependencies one-way (indexer -> enrich -> modulelink) without making the producer depend on indexer internals. No broad post-synthesis classification pass is added.
- ParserContractRevision advances from 25 to 26. Existing databases require a complete rebuild. Classification does not rewrite node identity or raw edges. Hotspot statistics may change when corrected node ownership changes the existing local-target predicate; such differences are derived effects, not a requirement to preserve an incorrect score.
- The no-semantic go-sec-code rebuild excludes tests and indexes 24 files. A callable-only baseline and the new rule have identical 486 node identities/non-class fields, 1024 edges and 92 bindings. Exactly 228 unknown source/file nodes become local (25 files, 3 types, 7 fields, 40 parameters, 131 locals, 13 variables and 9 closures); the remaining 100 unknowns are 18 modules, 26 contracts, 55 events and one config key. All 39 public hotspot objects remain identical. The original database was backed up before publication, and integrity_check passes.
- Memory/SQLite full/incremental classifications and public symbol projections pass, including Server/User and three-file reindexing. Changed classification functions have 100% coverage; changed modulelink materialization functions exceed 80%. Focused non-short tests and race, full module vet, package direction/size checks and diff checks pass. Full-suite execution status is recorded in the implementation plan rather than treating an interrupted broad run as successful.

## 2026-10-22 hotspot numeric sorting

- Keep sorting authoritative in tools/hotspot/sort.go with NormalizeSort and Sort. queryserv validates sort_by (score/fan_in/fan_out) and sort_order (asc/desc) before graph reads, orders the complete filtered candidate set before pagination and returns normalized values in Filter. Defaults stay score descending; ties always use ascending canonical node ID. Scores remain unrounded and integer counts are compared as integers.
- Carry the same parameters and allowed values through the canonical contract and MCP schema. Invalid sorting returns the shared invalid_hotspot_sort contract error. No graph, index schema, score formula or candidate/reachability semantics change. The hotspot package has three production files and queryserv remains at 20.
- Earlier focused short tests passed for queryserv/toolscontract/MCP, and hotspot metric/scoring tests reached 100% statement coverage before sorting was introduced. The earlier workspace -Short -CountOne run stopped during the mgsast compile gate because import archives under the Go cache could not be found; it did not reach the workspace test stage. Do not report that run as passing.
- Sorting validation: affected CodeIndex packages compile, the transport mappings preserve both sort fields, and whitespace checks pass. Tests were not added or run for the sorting request.

## 2026-10-22 external call contribution damping

- Introduce tools/hotspot as the sole owner of call metric collection and structural scoring. Collect accepts a context reader and candidate nodes; Score accepts metrics and entrypoint reachability. Dependencies point from queryserv to hotspot, then graph_store/toolscontract/basetypes; adapters only copy results. No graph facts, schema, source classification or reachability semantics change.
- Keep fan-in and raw fan-out as stored Calls edge counts, without distinct-caller/target deduplication. Split fan-out into project, external and unknown; resolve destination nodes outside the candidate scope in bounded batches. Explicit external node/edge evidence takes precedence; known local/workspace evidence is project, otherwise unknown, including missing targets without classification. Preserve backend failures and aggregated fan-in; fallback uses batched incoming reads.
- User-approved v2 formula: 2*fan_in + project_fan_out + unknown_fan_out + min(log2(1+external_fan_out),3) + 5*entrypoint_reachable. Keep full precision for ranking and stable node-ID ties. Factor details retain raw values and an explicit nonlinear transform, so displayed linear weights do not misrepresent the external term. No security-name whitelist, zero-score exclusion or general logarithmic fan-in damping is introduced.
- Put entrypoint reachability alongside entrypoint analysis, keeping advanced.go below 500 lines. Consolidate three tiny service wiring files into service.go so queryserv has 20 production files. Existing assertions are updated for v2 and five contributions; tests are not added or run for this request.
- Validation: go build and go vet pass for hotspot, queryserv, toolscontract and MCP toolapi using the fixed workspace Go caches. No index rebuild or Provider invocation is required. Ranking quality on a real project has not been re-evaluated in this change.

## 2026-10-22 local source callable ownership

- Scope is limited to functions and methods. Go declaration emitters leave ModuleClass unknown; the emitter, identity rewrite and storage preserve that zero rather than losing an earlier classification. Fill ownership once at the shared Phase 1 parser-output boundary, before supplementary synthesis and endpoint materialization. Parser provenance and the discovered current repository file establish ownership; nonempty paths or source-origin zero alone are insufficient.
- Keep the authority in indexer/internal/identity, with one small source_classification.go (four production files in that package). Both full and incremental parsing call the same rule. Preserve every explicit module class, generated/inline/synthetic declarations, external resolution/boundaries, missing locations and other-file nodes. Do not change storage defaults, names, scores or workspace semantics. No schema or data migration is added.
- Incremental real-project verification exposed an existing missing pending-dataflow store in stagingIndexer. Give each staged indexer its own store and close it on all returns, preserving isolation and reporting close errors. Include file errors in the existing incremental failure message.
- Bump ParserContractRevision from 23 to 24 so stored analysis metadata requires a full rebuild. Controlled go-sec-code builds with the same source, flags and single worker retain all 589 node IDs and all 1270 edge payloads; exactly 51 node module_class values change from Unknown to LocalProject. External counts remain 114 standard-library and 21 dependency nodes. Other node fields are identical. SQLite edge row IDs are allocation artifacts and are excluded from content comparison.
- Validation: the new classification functions have 100% statement coverage. Normal uncached regression across 13 relevant packages reports 901 passing, six failing and two skipped tests/subtests. The same six Kotlin/PHP failures reproduce with the classification call removed; restore the call after the controlled comparison. Final focused regression passes 57 tests/subtests across five packages, including real Memory/SQLite full/incremental classification and incremental publication tests. Relevant go vet and whitespace checks pass. The live WebUI rebuild and API/table classification checks pass; no Provider is called.
- Race regression passes 29 tests/subtests across identity and indexer, including both real full/incremental backends. Implementation and acceptance record: TODO/[已实施]本地源码节点模块类别补齐实施方案.md and TODO/本地函数模块类别修复验收记录.md.

## 2026-10-22 hotspot candidate noise reduction

- Propagate the authoritative ModuleClass through compact NodeInfo and its shared node projection so hotspot consumers can display the same module classification as node details. Unknown (zero) classification stays optional in JSON and does not manufacture a local/external category. Classification projection regression and all 167 tests/subtests across queryserv/toolscontract/MCP toolapi pass in normal uncached mode; the existing-index opt-in test is skipped unless explicitly configured.
- Implement only the narrowed first phase: retain score v1 and all call/reachability facts, but exclude basetypes.IsExternalNode candidates by default before ranking pagination. Unknown classifications and zero-score nodes remain eligible. Add include_external to the canonical request and MCP schema and an external result flag; no name blacklist, schema migration or new production package is introduced.
- Read-only comparison against the existing vulndemo/others/go-sec-code index: 135 total candidates including externals, 39 default candidates; explicit external symbols in the first 25 drop from 10 to 0. First five default results: unsafe.DeCompressTar, unsafe.BadQueryUser, unsafe.BadTarDecompress, research.GunzipHandler, safe.DigHost. Retained scores are unchanged. The explicit comparison test completes in 0.09s and does not rebuild the fixture or call a Provider.
- Normal uncached tests for queryserv, toolscontract and MCP toolapi pass (167 tests/subtests before adding the opt-in existing-index verification, which also passes explicitly). Cover local same-name symbols, unknown metadata, standard/dependency/system classifications, external resolution and execution boundaries, pagination and unchanged scores. Existing oversized advanced.go and queryserv production-file count predate this change; avoid adding a second production implementation or broad unrelated package reorganization.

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

## 2026-09-24 parser extractor revisions

- Incremented C++ (4→5), C# (6→7), Java (5→6), and Python (5→6) extractor revisions after persisted parser graph semantics changed. Existing graphs for these languages are stale and must be rebuilt before comparing new field-access and Java closure facts.
- Added an analysis-contract regression test that rejects the previous revision for each affected language. This is invalidation only; it does not migrate old graph data.

## 2026-09-24 Java catch and resource lexical facts

- Bumped the Java extractor revision from 6 to 7 because catch/resource local nodes, capture edges, field targets, and value-flow facts can change for the same source. Prior Java graph snapshots must be rebuilt; the existing stale-revision regression covers the previous revision.

## 2026-09-24 TypeScript dynamic field access facts

- Bumped the TypeScript extractor revision from 6 to 7 because computed-key field reads and writes now persist as unresolved access edges. Prior TypeScript graphs must be rebuilt. The stale-revision regression includes TypeScript; JavaScript has no revision change because only its tests changed.

## 2026-09-24 Go/Rust compound field access facts

- Bumped Go extractor revision 6 to 7 and Rust extractor revision 5 to 6 because compound/update field access now persists the previously missing read or write direction. Previous Go and Rust graph snapshots must be rebuilt; the stale-revision regression covers both. The shared graph contract and schema are unchanged.

## 2026-09-24 C++/C#/Python scoped field access facts

- Bumped C++ extractor revision 5 to 6, C# 7 to 8, and Python 6 to 7. Receiver-scope changes and preserved unresolved field edges alter persisted parser facts for the same source, so previous graphs for these languages must be rebuilt. The existing stale-revision regression includes all three; the shared schema is unchanged.

## 2026-09-24 Kotlin/PHP scoped field access facts

- Bumped Kotlin extractor revision 4 to 5 and PHP 3 to 4 because AST-site receiver scope and assignment-order handling change persisted field edges. Previous Kotlin/PHP graph snapshots must be rebuilt. The stale-revision regression now includes both languages; the shared parser graph schema is unchanged.

## 2026-09-24 Kotlin control scopes and PHP same-line calls

- Bumped Kotlin extractor revision 5 to 6 for catch/lambda receiver evidence and closure-owned field edges, and PHP 4 to 5 for byte-scoped member-call receiver and exact callable owner facts. Prior graph snapshots for both languages must be rebuilt; parser schema and global parser contract are unchanged. The existing stale-revision test covers both extractors.

## 2026-09-24 Receiver-flow acceptance and dynamic baseline

- Kotlin/PHP extractor revisions advance from 8/6 to 9/7 for parenthesized receiver and implicit arrow-capture facts. JavaScript advances from 5 to 6 because source-owned computed calls newly persist in callable bodies; the DVWA evaluation now observes 14 dynamic edges rather than the old six PHP-only edges. The failure diagnostic includes the exact dynamic edge sites and keys. All three revisions participate in stale-contract rejection.
- The GoSec truth audit now permits exactly one unresolved `file.Filename` read at its source site. The receiver comes from an external `FormFile` result and no unique local type declaration proves its field target. Other unresolved endpoints remain disallowed; the possible read is preserved rather than silently dropped or falsely confirmed.
- Indexer fixture paths derive from source location instead of one machine's checkout. Core Kotlin/PHP FullValueFlow integration tests run in short mode and cover parser facts, Phase 1–3 persisted edges, and a persisted-only graph query. A semantic-enabled, LSP/SCIP-free run checks Memory/SQLite parity for receiver facts.

## 2026-09-24 PHP control-flow receiver evidence

- PHP extractor revision advances from 7 to 8 for branch-sensitive persisted receiver targets. The FullValueFlow fixture now checks `if/else` calls: B in the then arm, A in the else arm, and an unresolved post-join call. The semantic-enabled Memory/SQLite parity signature retains that unresolved call. Constructor calls on the same line are excluded from member-call assertions by checking the target method name. Global parser graph schema remains unchanged.
- PHP extractor revision advances again from 8 to 9 for FullValueFlow `arg_of`/`returns_to` target and source-site corrections. The same fixture now checks that B/A arguments resolve to their own `sink` parameter and the post-join argument remains an unresolved wildcard method with candidates, never a falsely confirmed parameter. Memory/SQLite parity includes all three argument edges.
- The loop-header control-flow follow-up advances PHP revision from 9 to 10: assignments in an optional `while` condition or `for` update can no longer be treated as unconditional post-loop receiver evidence.
- PHP `switch` case isolation and conservative join advance its extractor revision from 10 to 11. The Phase 1–3 fixture adds A/B/wildcard `sink` calls and matching `arg_of` endpoints across cases and after the join; semantic-enabled Memory/SQLite parity includes them. Cached PHP graphs built with revision 10 require rebuilding.

## 2026-09-25 PHP match receiver evidence

- PHP extractor revision advances from 11 to 12 because `match` arm isolation changes persisted call and field targets. The Phase 1–3 fixture checks a default-arm A call, an unresolved post-match call, condition-side-effect calls that remain unresolved, and matching `arg_of` endpoints; semantic-enabled Memory/SQLite parity includes them.
- Parser emits `returns_to` from an unresolved post-match call to its local result. Because a canonical unresolved source cannot be a persisted edge `From`, Phase 3 retains one `source_unresolved_after_resolution` dataflow diagnostic instead of fabricating a graph edge. The integration test asserts that boundary and parity of the pending diagnostic.

## 2026-09-25 PHP match fallback and switch-label receiver evidence

- PHP extractor revision advances from 12 to 13. A default-first `match` and side-effecting `switch` case labels now preserve unresolved receiver targets rather than confirming an earlier class. Prior PHP graph snapshots require rebuilding; the shared schema is unchanged.
- The reusable receiver-flow fixture checks seven new `calls`/`arg_of` sites after Phase 1–3, with exact owner, target, argument slot and source column. Semantic-enabled Memory/SQLite parity includes the same unresolved facts.

## 2026-09-25 Python FullValueFlow without BaseValueFlow

- Python extractor revision advances from 7 to 8 because a Base-disabled FullValueFlow run now emits simple `arg_of` facts that were previously omitted. The Phase 1–3 receiver-flow fixture verifies that the local parameter, call target, slot, and source column survive indexing. Existing Python graph snapshots must be rebuilt; the shared schema is unchanged.
## 2026-10-08 PHP switch return-arm reachability

- PHP extractor revision advances from 13 to 14. A switch arm ending in a direct `return` no longer participates in the post-switch receiver-type join, which can change persisted method-call targets. Existing indexer and analysis-contract tests pass; a dedicated Phase 1–3 fixture for this exit path remains a follow-up.

## 2026-10-08 PHP switch throw-arm reachability

- PHP extractor revision advances from 14 to 15. A `switch` arm ending in a `throw` expression now terminates fall-through and is excluded from the post-switch receiver join. Parser and analysis-contract tests cover the changed target identity; the Phase 1–3 fixture is recorded below.

## 2026-10-08 PHP switch exit integration

- The receiver-flow fixture now checks direct `return` and `throw` exits through Phase 1–3. Both `calls` and `arg_of` point to the resolved `A.sink` method or its parameter at six one-based sites, with one edge of each kind per site. Existing Memory/SQLite receiver-flow parity passes. No further extractor revision change is needed.

## 2026-10-08 PHP attribute parameter contract

- PHP extractor revision advances from 15 to 16. PHP 8 attribute arguments are stored by the grammar in the `parameters` field, not `arguments`; the parser now reads `parameters` with a compatibility fallback. Named event and Symfony route values now produce the intended persisted semantic facts.

## 2026-10-08 PHP Symfony route method identity

- PHP extractor revision advances from 16 to 17 because multi-method Symfony attributes now persist separate route events and contract IDs. A Phase 1–3 fixture verifies GET and POST route identities while dynamic methods produce no confirmed route. Existing PHP graph snapshots must be rebuilt.
## 2026-10-08 PHP Symfony Route alias

- PHP extractor revision advances from 17 to 18 because Symfony Route import aliases now affect persisted route facts. The shared Symfony fixture checks the aliased route and excludes an unrelated route attribute.
## 2026-10-08 PHP framework attribute aliases

- PHP extractor revision advances to 19 for imported Symfony event/message and Doctrine entity attribute facts. The shared PHP fixture verifies these facts after indexing.

## 2026-10-08 PHP framework target aliases

- PHP extractor revision advances from 19 to 20 because imported event, message, and observer `::class` targets change persisted edge identities. The shared PHP fixture verifies these targets and the Doctrine `Table` alias after Phase 1–3 indexing.

## 2026-10-08 PHP Laravel route aliases

- PHP extractor revision advances from 20 to 21 because Laravel facade import identity and array handler actions change persisted route facts. A Phase 1–3 fixture verifies the aliased route contract and excludes a same-named unrelated facade.

## 2026-10-08 PHP property reassignment and controller routes

- PHP extractor revision advances from 21 to 22. An unknown constructor property reassignment now persists an unresolved call instead of an `A` target. Laravel routes retain `Controller.action` handler candidates; Phase 1–3 plus contracts resolution binds the intended cross-file controller and excludes a same-named method in another class.

## 2026-10-08 PHP route controller namespace identity

- PHP extractor revision advances from 22 to 23 for fully qualified Laravel controller handler candidates. Contract resolution now requires a unique candidate and matches the PHP namespace plus controller type; ambiguous short names stay unresolved instead of selecting a map iteration winner. A cross-file fixture verifies the intended namespace against a second `UserController.index`.

## 2026-10-08 PHP route and receiver graph revision

- PHP extractor revision advances to 31 after changes to receiver, framework, and ThinkPHP route facts. The ThinkPHP rule fixture verifies that only static GET/POST contracts persist; dynamic and invalid method values do not become confirmed graph nodes. Relative `static::` calls retain dynamic dispatch evidence, and resolver rule revision 14 prevents an implicit receiver pass from confirming a concrete target.

## 2026-10-08 Kotlin generic and Spring graph revision

- Kotlin extractor revision advances from 9 to 10 for generic bounds, signature metadata and corrected Spring/Ktor route, entity and injection facts. The `kotlin-contracts` Phase 1–3 fixture verifies those persisted facts, including the absence of routes for dynamic or interpolated paths. It also verifies separate GET/POST contracts from one static `RequestMapping` method array and class/singleton self-field writes.

## 2026-10-08 Kotlin field and companion graph revision

- Kotlin extractor revision advances from 10 to 11 because unqualified class-field reads, parameter-to-field and field-to-local flow, and companion object identity change persisted graph facts. The `kotlin-contracts` fixture verifies these through Phase 1–3 and semantic execution on Memory and SQLite stores; both backends retain the same field and companion signatures. The parser package reached 2034/2259 (90.0398%) statement coverage.

## 2026-10-09 Java route and receiver graph revision

- Java extractor revision advances to 9 for AST-based Spring route facts, lexical receiver identity, corrected call/dataflow facts and distinct same-line topic events. Parser contract revision advances to 17 because route event endpoint canonicalization now preserves distinct qualified GET/POST identities; old graph snapshots must be rebuilt.
- `java-spring-route-methods`, `java-scoped-receiver` and `java-pubsub-identity` fixtures verify Phase 1–3 facts. The Spring route fixture also checks separate GET/POST provider edges on Memory and SQLite with semantic phase enabled.

## 2026-10-09 Java declaration identity and HTTP category revision

- Java extractor revision advances to 12. Method/constructor deduplication now retains same-name declarations at distinct AST sites; `java-scoped-receiver` asserts both resolved Alpha/Beta targets. `java-http-response` imports Spring `ResponseEntity` and verifies that a normal `status()` call has no response category while `ResponseEntity.ok(...)` retains `response_encode` after Phase 1–3. A same-named local class is rejected by the parser classifier.

## 2026-10-09 Java nested declaration and shadowing revision

- Java extractor revision advances to 14. The `java-http-response` fixture verifies an imported type hidden by a parameter does not gain `response_encode`. The `java-scoped-receiver` fixture verifies same-name nested classes retain canonical member endpoints and distinct field-read targets after Phase 1–3.

## 2026-10-09 Java reflection and interface target revision

- Java extractor revision advances to 15. Ordinary `forName` calls, including value/import/local-type shadowing of `Class`, no longer persist as reflection type lookups; qualified `implements` and `extends` targets retain distinct package identities. Existing Java graphs require reindexing before comparison.
## 2026-10-09 Java constructed field identity

- Java extractor revision 16 invalidates cached graphs after direct constructed receiver field reads (`new Box().x`) gain a concrete `reads` target. The Phase 1–3 fixture verifies `Box.x` and its method owner, with same-name `Other.x` present to catch identity drift.

## 2026-10-09 Java enhanced-for flow

- Java extractor revision 17 includes loop-local value-flow facts. The Phase 1–3 fixture confirms `Box.x` and outer `Other.x` structural reads and `arg_of` parameter targets in both in-process and crash-isolated parsing. The shared indexer test helper previously registered default parser stages regardless of `cfg.ParserOptions`, which skipped FullValueFlow and produced a false cross-module gap; it now registers with the supplied options.

## 2026-10-09 Java same-line calls

- Java extractor revision 18 invalidates cached graphs after Base/Full call-completion matching gains source-column identity. A Phase 1–3 fixture verifies distinct `arg_of` facts for `sink(x)` and `sink(x + 1)` on the same line at columns 21 and 30.

## 2026-10-09 Java trailing return dimensions

- Java extractor revision 19 invalidates cached method facts after return dimensions written after parameters become part of `MetaReturnType` and the return type slot. A Phase 1–3 fixture checks persisted class and interface method return types.

## 2026-10-09 Java inherited field flow

- Java extractor revision 20 invalidates cached graphs after same-file inherited `this.x` gains structural read/write and Full-only argument facts. The Phase 1–3 fixture checks the stored `Base.x` target, method owner and parameter slot.

## 2026-10-09 Java cross-file inherited field flow

- Java extractor revision 21 and resolver rule revision 15 invalidate cached graphs after direct cross-file inherited field accesses gain unresolved parser facts and exact graph binding. Resolution requires a unique parent type in the child's package and a non-private field with an exact `member_of` edge to that parent. Qualified external parents and ambiguous matches stay unresolved; generic name fallback cannot confirm them.

## 2026-10-09 Java HTTP call evidence

- Java extractor revision 23 invalidates cached semantic categories after receiver-name heuristics are replaced with explicit servlet/client type and import evidence. The index fixture verifies positive and lookalike calls in default and Full-only modes; Full-only `arg_of` now preserves the call fact's category. Parser and resolver identity rules are otherwise unchanged.

## 2026-10-09 Java cross-package inherited fields

- Resolver rule revision 17 allows an imported or qualified superclass only when its declared path uniquely matches the candidate type in the same graph scope. Java `extends` candidate selection now applies the same identity check; a local homonym cannot supply a parent relation or a field for an external parent.
- `this` field reads and writes, plus Full-only `arg_of` sources, resolve public and protected superclass fields across packages. Private and package-private fields remain unresolved. The cross-package fixture checks source positions, duplicate edges, qualified parent identity, and argument ownership. Parser facts and Java extractor revision remain unchanged.

## 2026-10-09 Java multilevel inherited field flow

- Java extractor revision 22 and resolver rule revision 16 invalidate cached graphs after bounded ancestor traversal and cross-file Full-only `arg_of` resolution. Pending field sources retain the direct parent as structured type evidence; only a unique same-package chain and nearest non-private `member_of` declaration can confirm the source. Private intermediates, cycles, and ambiguous parents remain unresolved.
# 2026-10-09 Java method-return receiver chain

- The Java extractor revision advances from 24 to 25 because unique same-file method return types now provide persistent field, argument, and call receiver facts for chained expressions. The `java-chain` Phase 1–3 fixture checks both unqualified and typed cross-class method calls. Missing or ambiguous return type evidence does not confirm field or value-flow targets; existing static call-chain fallback is retained.

# 2026-10-09 Java exact overload evidence

- Java extractor revision 26 invalidates prior graphs because exact same-arity overload evidence can now change persisted field and argument targets. The `java-chain` fixture tests distinct overload results and confirms that a call to an external method binds across files without borrowing a local namesake. The downstream field chain remains an open unresolved-evidence gap.

# 2026-10-09 Java cross-file return-chain resolution

- Resolver rule revision 18 handles Java call-site-linked receiver evidence. It selects the resolved inner method, a unique same-scope declared return type, and each exact `member_of` field before confirming the final field or method. Missing and ambiguous return declarations preserve unresolved evidence, including pending `arg_of`; same-line Java calls use source columns to keep identities distinct. The dedup change is Java-scoped so existing non-Java dynamic dispatch counts remain stable.
- Java extractor revision 27 records call-site and field-path evidence in persisted facts. Revision 28 also corrects Base/Full call-result matching to include argument count. The `java-chain` fixture checks default, FullValueFlow, Full-only, private-member rejection, writes, Memory/SQLite parity, and semantic phase behavior. No package split was performed.

## 2026-10-09 Python destructuring field direction

- The reusable `receiver-flow/python` fixture now includes a tuple field assignment and a nested function call. Phase 1–3 verifies one persisted `writes` edge per target at the original 1-based source position, no replacement `reads` edge, and one `arg_of` owned by the inner callable. Python extractor revision advances to 9 so graphs produced with the previous edge direction or duplicate outer argument are invalidated.
## 2026-10-09 Python lambda fields and conditional argument sources

- The Python receiver-flow fixture now contains same-line lambdas and a conditional argument. Phase 1–3 verifies two distinct closure nodes and their field-read owners, plus Full-only `arg_of` sources from the two result arms without the condition variable. Python extractor revision 10 invalidates graphs containing the previous closure identity or missing argument facts.
## 2026-10-09 Python lambda call identity

- Python extractor revision 11 invalidates persisted graphs after lambda calls and argument sources gained independent closure ownership and canonical parameter nodes. The `receiver-flow/python` Phase 1–3 fixture asserts two same-line closures retain separate `calls` and `arg_of` facts.

## 2026-10-09 Python lambda returns and comprehension scope

- Python extractor revision 12 invalidates graphs after expression-bodied lambda returns and comprehension argument sources changed. The `receiver-flow/python` Phase 1–3 fixture verifies a canonical parameter-to-closure return and an outer parameter-to-call argument through a comprehension value body.

## 2026-10-09 Python generator ownership

- Python extractor revision 13 invalidates graphs after generator expressions gained closure identities and deferred call ownership. The `receiver-flow/python` Phase 1–3 fixture checks the eager iterable call belongs to the defining function, the value-body call belongs to the generator, and its local iteration variable is not borrowed from an outer parameter.

## 2026-10-09 Python generator captured parameter flow

- Python extractor revision 14 invalidates persisted graphs after generator captures and Full-only argument sources changed. The `receiver-flow/python` fixture verifies a generator-owned call with a canonical enclosing parameter and literal argument source.
## 2026-10-09 Python generator local binding

Python extractor revision 15 invalidates prior graph facts after Full-only generator calls gained a source from one definite, direct enclosing local assignment. Phase 1–3 verifies that `seed` uses its persisted local node; conditional and repeated assignments remain unconfirmed. No package split.

## 2026-10-09 Python fact identity refresh

Python extractor revision 18 invalidates graphs produced before the call, type, async, PubSub, config, and ORM corrections. The `receiver-flow/python` fixture verifies Phase 1–3 ownership and endpoints for these facts, including module-aliased environment reads. Shadowed module aliases, string text, and dynamic topics do not become persisted concrete facts. Package splitting remains out of scope.
The Python config and PubSub facts also have Memory/SQLite parity with semantic indexing enabled. This is a core graph contract and runs in normal tests (about three seconds for both backends).

## 2026-10-09 JavaScript dynamic key revision

JavaScript extractor revision 7 invalidates graphs that labeled a runtime computed-call identifier as a confirmed constant key. The `receiver-flow/javascript` fixture checks that Phase 1–3 preserves unknown versus literal key evidence and canonical unresolved call targets.

## 2026-10-10 JavaScript callable and import revision

JavaScript extractor revision 9 invalidates graphs after arrow signature/value-flow, nested receiver merge, constructor arity, field, JSX and route facts changed. Import semantics revision 3 invalidates quoted-name and CommonJS destructuring bindings. The JavaScript Phase 1–3 fixture checks Default and Full-only arrow arguments, zero-argument instantiation and Memory/SQLite parity. Unresolved evidence remains unresolved rather than becoming a similarly named local target.

## 2026-10-10 TypeScript call-site revision

TypeScript extractor revision 11 invalidates argument facts from same-line repeated calls that previously shared one line-only call identity. The `typescript-render-flow` Phase 1–3 fixture now checks both persisted `arg_of` source columns.

## 2026-10-10 TypeScript closure call revision

TypeScript extractor revision 12 invalidates call facts that assigned arrow-body calls to emitted function IDs or borrowed the arrow owner for an enclosing same-line call. The `typescript-render-flow` fixture verifies persisted ownership for multiline and same-line calls.

## 2026-10-10 TypeScript captured field and import revision

TypeScript extractor revision 13 invalidates captured field ownership, field argument sources, and calls that incorrectly consumed shadowed imports. The `typescript-render-flow` fixture verifies persisted callable owners and import targets. TypeScript coverage remains 78.6%; its single-language closure remains open.

## 2026-10-10 TypeScript event and constructor revisions

TypeScript extractor revision 14 includes Fastify unnamed plugin exports, AST-owned Pub/Sub facts, closure capture corrections, and the preceding callable and framework facts. Parser contract revision 18 permits closure-owned `emits` and `listens_on` edges. Resolver rule revision 19 restricts JavaScript/TypeScript constructor candidates to same-file declarations or the exact relative import target, and excludes shadowed imports. Phase 1–3 fixtures verify call and field owners, import targets, Fastify exports, Pub/Sub transports and topic identities; Memory/SQLite parity covers Pub/Sub facts. TypeScript's 90% package coverage and remaining single-language audit stay open.
## 2026-10-10 TypeScript object route revision

- TypeScript extractor revision 15 invalidates persisted Fastify/Hapi object route facts after switching path, method and handler evidence to AST fields. The `typescript-render-flow` Phase 1–3 fixtures assert separate GET/POST contracts and reject comment or dynamic-value routes.

## 2026-10-10 TypeScript index signature revision

- TypeScript extractor revision 16 invalidates index-signature and interface-property `member_of` edges that targeted synthetic type IDs, other member edges that borrowed an earlier same-name class, and duplicate-name method omissions. The parser now targets the exact emitted class or interface ID and deduplicates methods by declaration position; Phase 1–3 fixtures cover same-line containers and scoped duplicate class names.

## 2026-10-10 TypeScript Fastify prefix revision

- TypeScript extractor revision 17 invalidates parent Fastify route paths that incorrectly inherited a registered plugin's prefix, plus corrected catch-scope capture facts. The `typescript-render-flow` fixture verifies that the parent route remains unprefixed while the plugin mount is retained for resolver propagation.

## 2026-10-10 TypeScript Fastify plugin revision

- TypeScript extractor revision 18 invalidates Fastify receiver, export and mount facts formerly inferred from raw source text, including comments. AST-backed extraction also persists unnamed ESM arrow plugin routes. Parser and Phase 1–3 fixtures cover direct exports, static mounts and absent proof.

## 2026-10-10 TypeScript Fastify factory forms revision

- TypeScript extractor revision 19 invalidates route facts after recognizing named, namespace and CommonJS factory bindings documented by Fastify. Parser and Phase 1–3 fixtures verify each form.

## 2026-10-10 TypeScript scope and heritage revisions

- Revision 20 rejects Fastify factory calls when a local parameter shadows the imported factory; CommonJS remains supported.
- Revision 21 splits generic heritage clauses only at top-level commas. Parser and Phase 1–3 regressions exclude spurious targets from generic arguments.
- Revision 22 binds `this.value` in same-name local classes to the exact emitted class, including method-owned arrows. Parser and Phase 1–3 regressions cover exact field reads.
- Revision 23 resolves constructor-typed local variable field reads and writes against the nearest lexical class. Phase 1–3 checks both same-name classes.
- Revision 24 rejects Fastify routes and mounts when an unrelated function parameter shadows the instance; exported plugin parameters remain valid.
- Revision 25 tracks proven Fastify declaration positions, so an inner unrelated `app` variable cannot borrow an outer factory instance.
- Revision 26 rejects Fastify CommonJS factory calls whose alias is shadowed by a local parameter.
- Revision 27 resolves typed method-call receivers from visible parameters, locals and the enclosing class field instead of a file-wide name map. `ScopedCalls.ts` verifies persisted receiver evidence.
- Revision 28 gives anonymous TypeScript function expressions stable closure identities and requires executable AST proof for Express routes and mounts. `FunctionExpression.ts` and `ExpressEvidence.ts` verify indexed call ownership, captures and route facts.
- Revision 29 preserves a parser-stamped varying-receiver boundary when a TypeScript local may be reassigned before a method call; resolver rule revision 20 prevents constructor inference from choosing one branch. `ScopedCalls.ts` verifies the unresolved Phase 1–3 call.
- Revision 30 prevents a TypeScript field read after a conditional receiver reassignment from claiming the original class field. `ConditionalField.ts` verifies the indexed read before the branch and absence of a falsely resolved field afterward.
- Revision 31 carries the same conservative receiver boundary through captured TypeScript arrow functions; `CapturedReceiver.ts` verifies both the unresolved captured call and the independently typed shadow parameter.
- Revision 32 applies the varying-receiver boundary to a conditionally reassigned `this.service` field; `ReassignedClassField.ts` verifies the pre-write type and the unresolved later call.
- Revision 33 distinguishes nested lexical `let` writes from function-scoped `var` writes when attributing TypeScript receiver changes. `ScopedCalls.ts` verifies the outer `Alpha` call remains indexed with its type.
- Revision 34 carries completed TypeScript IIFE writes into receiver evidence before the next call. `ScopedCalls.ts` verifies that the indexed call remains unresolved.
- Revision 35 recognizes a directly invoked local `const` closure that writes the captured receiver. `ScopedCalls.ts` verifies its later indexed call remains unresolved.
- Revision 36 includes a possibly executed direct closure call inside a conditional branch, while rejecting a nested same-name callee. `ScopedCalls.ts` verifies the unresolved indexed receiver.
- Revision 37 follows immutable same-block aliases of a TypeScript closure before a receiver call. `ScopedCalls.ts` verifies Phase 1–3 keeps the affected call unresolved.
- Revision 38 recognizes named `Inject` and `UseGuards` aliases from `@nestjs/common`. `NestAlias.ts` verifies persisted NestJS consumer and dispatch facts with source lines.
- Revision 39 follows a directly invoked TypeScript `let` closure alias only while the alias still points to the original closure. `MutableAlias.ts` verifies Phase 1–3 does not resolve the later receiver to its stale declared class.
- Revision 40 follows a directly invoked TypeScript closure alias declared in a nested lexical block. `NestedAlias.ts` verifies Phase 1–3 preserves the varying receiver boundary.
- Revision 41 requires static NestJS WebSocket namespace and message literals. `WebSocketDynamic.ts` verifies Phase 1–3 persists the static route without inventing dynamic paths.
- Revision 42 follows directly invoked TypeScript closure alias chains through nested lexical blocks while respecting catch, loop, and reassigned bindings. `DeepAlias.ts` verifies that Phase 1–3 keeps the later receiver unresolved.
- Revision 43 rejects class-field receiver evidence for ordinary nested functions' dynamic `this`, while arrows keep lexical `this`. `DynamicThis.ts` verifies both persisted calls.
- Revision 44 separates TypeScript static and instance `this.field` call evidence. `StaticThis.ts` verifies both valid receiver types and both unresolved cross-side accesses.
- Revision 45 rejects Fastify CommonJS plugin mounts when `require` is shadowed. `FastifyRequireShadow.ts` verifies that Phase 1–3 persists only the unshadowed mount.
- Revision 46 assigns nested NestJS decorator dispatch and dynamic module provider facts to the inner class. `NestedNestClass.ts` verifies both owners after indexing.
- Revision 47 recognizes quoted static keys in NestJS dynamic module provider objects. The indexed `NestedNestClass.ts` fixture verifies the provider fact.
- Revision 48 rejects Express CommonJS factory routes when `require` resolves to a local parameter. `ExpressRequireShadow.ts` verifies Phase 1–3 persists only the global-loader route.
- Revision 49 preserves a bare TypeScript arrow parameter in callable arity, parameter identity, and `arg_of` flow. `BareArrow.ts` verifies Phase 1–3 keeps the one-based parameter slot.
- Revision 50 persists implicit returns from expression-body TypeScript arrows. `BareArrow.ts` verifies the parameter-to-function value-flow edge after Phase 1–3 indexing.
- Revision 51 keeps a named function expression's self binding local when indexing an imported dynamic receiver. `NamedFunctionShadow.ts` verifies the inner call does not borrow the import and the outer call does.
- Revision 52 requires a visible Angular `inject` import before deriving a class field receiver type from `inject(Service)`. `InjectInitializerShadow.ts` verifies both visible and shadowed calls after Phase 1–3 indexing.
- Revision 53 respects named class expression self bindings and block-scoped class declarations when classifying imported call receivers. `NamedClassShadow.ts` verifies inner and outer calls after Phase 1–3 indexing.
- Revision 54 requires a visible `@nestjs/common` `Inject` binding for NestJS DI consumer facts. `NestDecoratorShadow.ts` verifies real, shadowed, and unrelated decorators after Phase 1–3 indexing.
- Revision 55 requires a visible `@nestjs/common` binding for NestJS dispatch decorators. `NestDispatchShadow.ts` verifies that Phase 1–3 indexing persists the imported guard dispatch and excludes the block-local lookalike.
- Revision 56 preserves closure captures outside an inner lexical block despite a same-name local binding inside that block. `CaptureBlockScope.ts` checks the persisted capture.
- Revision 57 requires TypeORM `Entity` to remain visible at the decorator site; `typescript-orm/Model.ts` checks that a block-local decorator does not create a table fact.
- Revision 58 excludes computed tRPC procedure keys from confirmed route contracts; `TrpcRoutes.ts` checks both the excluded key and a static quoted key.
- Revisions 59–61 preserve only statically confirmed TypeORM table names across quoted keys, ordered spreads, and escaped literals; `typescript-orm/Model.ts` checks persisted table facts.
- Revision 62 applies ordered object-field evidence to Fastify and Hapi route contracts; `FastifyOverrides.ts` checks that an overriding spread cannot leave a false route.
- Revision 63 persists one `returns_to` edge per direct or nested call-result target in standalone FullValueFlow; `ResultFlow.ts` checks Phase 1–3.
- Revision 64 excludes escaped route strings from confirmed static contracts until decoded; `FastifyOverrides.ts` checks that no escaped path persists.
- Revision 65 reuses ordered object-field evidence for NestJS dynamic-module providers; `NestProviderOverrides.ts` preserves only the explicit final token.
- Revision 66 keeps outer references in destructuring parameter defaults as closure captures; `CaptureDestructuredDefault.ts` verifies the persisted edge.
- TypeScript class field arrow initializers now persist closure-owned calls and JSX render edges after Phase 1–3. The TypeScript extractor revision advances to 67 and the parser graph contract revision to 19 because `renders_child` now accepts closure sources. `ClassFieldArrow.ts` and `ClassFieldRender.tsx` are shared fixtures; indexed default and FullValueFlow regressions verify owner and receiver types.
- Revision 68 retains JSX render ownership for nested anonymous closures in class field function expressions. `NestedClassFieldRender.tsx` verifies the inner closure remains the persisted source; named nested arrows keep a single function-owned render fact.
- Revision 69 prevents escaped NestJS provider and injection strings from persisting as falsely exact DI tokens. `NestEscapedToken.ts` checks that only the plain token survives Phase 1–3.
- Revisions 70–71 reject escaped tRPC procedure keys and dynamic or escaped NestJS decorator paths as confirmed contracts. `TrpcRoutes.ts` and `NestStaticPaths.ts` retain static route contrasts after indexing.
- TypeScript extractor revisions 72–73 invalidate cached import and re-export facts that previously treated escaped raw source as an exact module path. Unknown dynamic paths also leave module class and unit hint empty. The indexed `EscapedImportPath.ts` contrast keeps the ordinary literal module call and leaves the escaped call unconfirmed.
- Import semantics revision 4 also invalidates shared import projections for this changed static path evidence; no database migration is needed.
- TypeScript extractor revision 73 invalidates switch-case call targets that previously borrowed a same-name file import. `SwitchImportShadow.ts` checks both case sites and the still-visible import after the switch.
- TypeScript extractor revision 74 invalidates local call receiver targets that previously discarded a direct `new Alpha()` initializer despite constructor value-flow evidence. `ConstructorReceiver.ts` checks the indexed call type.
- TypeScript extractor revision 75 invalidates same-name receiver call targets inside switch cases. `SwitchReceiverType.ts` verifies case-local `Beta`, unconfirmed default, and restored outer `Alpha` evidence.
TypeScript extractor revision 76 isolates switch-local lexical receiver types for persisted field reads. `SwitchFieldScope.ts` verifies case-local and post-switch field targets without a false default-arm field edge; the TypeScript 90% gate remains open.
TypeScript extractor revision 77 extends the switch lexical binding index to function and class declarations. `SwitchDeclarationShadow.ts` verifies that these declarations do not borrow an outer field. The new constructor and switch call fixtures use distinct method names so they do not exceed the shared fixture's resolver candidate limit for pre-existing `ScopedCalls.ts` tests.
Resolver rule revision 21 ignores constructor edges marked with no receiver evidence when inferring a local variable's type. TypeScript extractor revision 78 marks `new Box()` this way when `Box` is a callable parameter. Parser and indexed `ShadowConstructor.ts` regressions prevent a same-file class from becoming a false call target.
TypeScript extractor revision 79 requires visible `@nestjs/websockets` decorator imports before persisting NestJS WebSocket routes. The indexed `NestWebSocketImports.ts` fixture keeps aliased imports and rejects local same-name decorators.
TypeScript extractor revision 80 preserves distinct NestJS WebSocket handler occurrences that share one contract ID. `NestWebSocketImports.ts` now verifies both handlers after Phase 1–3.
TypeScript extractor revisions 81–83 preserve distinct NestJS HTTP and Express route occurrences and use AST fields for re-export symbol identity. Import semantics revision 5 invalidates source-text-derived names; `NestHttpOccurrences.ts`, `ExpressOccurrences.ts`, and `ReExportTrivia.ts` have Phase 1–3 regressions.
TypeScript extractor revision 84 requires visible `@nestjs/common` imports for confirmed HTTP decorator routes. `NestHttpImports.ts` contrasts local same-name decorators with aliased imports.
TypeScript extractor revisions 85–86 retain unresolved ordinary member read/write facts. Resolver rule revision 22 prevents no-evidence field edges from resolving by an unrelated field name while allowing typed fields. Import semantics revision 6 also recognizes commented wildcard re-exports. `UnknownMember.ts` and `ReExportTrivia.ts` verify these indexed facts; the TypeScript 90% gate remains open.
TypeScript extractor revisions 87–89 invalidate route occurrence and closure capture facts. Fastify, Hapi, and tRPC now keep separate source events for one contract; a closure also captures outer references used by destructured parameter defaults. `ObjectRouteOccurrences.ts`, `TRPCOccurrences.ts`, and `DefaultParameterCapture.ts` verify these Phase 1–3 facts. The TypeScript 90% gate remains open.
TypeScript extractor revision 90 creates nested closure identities inside parameter default expressions; `NestedDefaultCapture.ts` verifies the indexed owner and capture facts. Coverage and remaining P0/P1/D27 gates stay open.
TypeScript extractor revision 91 preserves separate call and parameter return sources for logical/nullish expressions; `LogicalReturns.ts` verifies indexed `returns_to` and `value_flow` facts. Coverage and remaining P0/P1/D27 gates stay open.
TypeScript extractor revision 92 preserves both return sources through grouping and type wrappers; indexed `LogicalReturns.ts` includes a wrapped ternary contrast. Revision 93 leaves a destructured member's receiver unconfirmed instead of borrowing its container type; indexed `DestructuredReceiver.ts` verifies the unresolved read. The 90% and remaining P0/P1/D27 gates stay open.
TypeScript extractor revisions 94–96 invalidate sequence return sources, NestJS WebSocket namespace route facts, and class-field-constructor call receiver evidence. LogicalReturns.ts, NestWebSocketSpread.ts, and ClassFieldConstructor.ts verify indexed positives and negatives. ClassFieldConstructor uses a unique method name to avoid the shared fixture candidate cap; the confirmed call resolves and the shadowed call stays unresolved.
2026-10-12 C++ extractor revision 8 and parser contract revision 20 invalidate same-line call/field ownership, no-evidence field endpoint decisions, and column-specific lambda identities and value flow. `cpp-flow/SameLine.cpp` checks Phase 1–3 ownership and closure return flow. Full module testing is deferred until the remaining language closures are complete.
2026-10-12 C# extractor revision 9, Go revision 10, and Rust revision 8 invalidate same-line field/call ownership, Full-only arguments, and proven Go Temporal name origin facts. Targeted `csharp-flow`, `go-flow`, and `rust-flow` indexer tests pass. These language closures remain below 90%; full module tests are deferred until all four remaining languages close.
2026-10-12 Rust revision 9 also invalidates `match` arm return flow and lexical block shadowing facts. Indexed `rust-flow/SameLine.rs` contrasts verify both `match` arm parameter sources and Alpha/Beta field targets after a nested scope exits.
2026-10-12 C++ revision 9 invalidates old default-parameter signature and type facts. `cpp-flow/SameLine.cpp` Phase 1–3 regression verifies that a defaulted `int` parameter retains `param_of`, `typed_as`, and an `arg_of` edge to the called function's parameter.
2026-10-12 C# revision 10 invalidates old interpolated-string return flow. `csharp-flow/SameLine.cs` verifies two input parameters survive as return `value_flow` edges under Full-only extraction and Phase 1–3 indexing.
2026-10-12 C# revision 11 invalidates incomplete tuple type-reference facts. Indexed `Pairing.Echo` verifies `int` and `string` references from both method and parameter nodes.
2026-10-12 Rust revision 10 invalidates missing primitive tuple references; indexed `rust-flow/SameLine.rs` verifies `i32` and `String` from parameter and function. Go revision 11 invalidates incomplete composite literal return flow; indexed `go-flow/SameLine.go` retains only initializer parameter sources under Full-only extraction.
2026-10-12 Rust revision 11 invalidates missing shorthand struct initializer value flow. Indexed `rust-flow/SameLine.rs` retains both parameter sources. Indexed `go-flow/TemporalName.go` also verifies an unchanged same-file literal helper trace with `var_trace` origin.
2026-10-12 C++ revision 10 invalidates incomplete template parameter identities. Indexed `cpp-flow/SameLine.cpp` verifies all three distinct parameter names; ambiguous qualified concept/value syntax retains no confirmed bound.
2026-10-12 C# revision 12 invalidates collapsed configuration reads. Indexed `csharp-flow/SameLine.cs` retains three `TOKEN` read occurrences with exact methods and source columns while sharing one key node.
2026-10-12 C# revision 12 also rejects computed `Environment.GetEnvironmentVariable("PRE" + suffix)` keys in the indexed fixture; no invented `PRE` configuration node persists.
2026-10-12 Rust revision 12 invalidates collapsed or misattributed configuration reads. Indexed `rust-flow/SameLine.rs` verifies three `TOKEN` occurrences across two same-line functions with distinct source columns and one shared key node. C# array initializer returns were also verified under Full-only indexing without a new revision.
2026-10-12 Rust revision 13 invalidates unresolved parameter field writes and removes the duplicate FullValueFlow write. Indexed `rust-flow/SameLine.rs` resolves `write_box` to the declared `Pair.left` field with exactly one write edge.
2026-10-12 Go revision 12 invalidates config reads collapsed by line-only ownership. Indexed `go-flow/Config.go` keeps three `TOKEN` occurrences across two same-line functions with distinct columns and one shared key node.
2026-10-12 Go revision 12 also decodes a complete escaped string argument before assigning config-key identity. Indexed `go-flow/Config.go` stores `PREA` rather than the source spelling `PRE\\x41`.
2026-10-12 C++ revision 11 invalidates truncated friend access metadata. Indexed `cpp-flow/SameLine.cpp` preserves `ns::Trusted` as the `Vault` friend owner.
2026-10-12 Rust revision 14 invalidates missing Full-only unary and dereference return flow. Indexed `rust-flow/SameLine.rs` links both `negate` and `dereference` to their parameter sources.
2026-10-12 C# revision 13 invalidates switch-expression return flow that included selector and pattern values. Indexed `csharp-flow/SameLine.cs` retains only `left` and `right` arm sources.
2026-10-12 Go revision 13 invalidates file-wide constant-alias resolution. Phase 1 now writes parser constant-value facts after scoped node identities are assigned; `go-flow/ConstScope.go` verifies local and package aliases in both Memory and SQLite. Parser contract revision 21 marks the newly persisted sidecar facts; file invalidation already removes those rows.
2026-10-12 C++ revision 12 invalidates unresolved field reads through unique `using` alias chains. Indexed `cpp-flow/Alias.cpp` links `aliasRead` to `AliasBox.value` at the original source line.
2026-10-12 Rust revision 15 invalidates closure identity and config reads formerly absent from the index. Indexed `rust-flow/ConfigClosure.rs` retains distinct `FIRST` and `SECOND` read owners on the same line; the shared graph contract admits closure-origin `reads_config` edges.
2026-10-12 C# revision 14 invalidates line-regex pub/sub facts. Indexed `csharp-flow/PubSub.cs` retains three distinct `TOPIC` emissions across two same-line methods with exact source columns; the comment produces no event.
2026-10-12 Go revision 14 invalidates dropped configuration reads inside function literals. Indexed `go-flow/ConfigClosure.go` retains distinct `FIRST` and `SECOND` closure owners on the same line.
2026-10-12 C++ revision 12 also covers same-name local aliases in separate functions. Indexed `cpp-flow/Alias.cpp` resolves each function's field read to its own declared type.
C# receiver HTTP evidence (2026-10-12): extractor revision 15 invalidates prior `arg_of` semantic categories. The `csharp-flow` fixture verifies that `Fake.GetAsync` has no `http_client` label while `HttpClient.GetAsync` retains it after Phase 1–3 indexing in default and Full-only modes.

C# query receiver evidence (2026-10-12): extractor revision 16 invalidates prior name-only query categories. Phase 1–3 checks Fake versus HttpRequest calls in default and Full-only modes.
Rust and Go pub/sub occurrence evidence (2026-10-12): Rust revision 16 and Go revision 15 invalidate prior event identities. Phase 1–3 tests verify repeated same-line calls, transport-specific topics, exact callable ownership, and source columns.
C++ Qt signal evidence (2026-10-12): extractor revision 13 invalidates prior `emit` edges. Phase 1–3 regression verifies exact same-line owners, distinct source columns, and rejection of comment text.

Rust Actix server evidence (2026-10-12): extractor revision 17 invalidates prior server spawn facts. Phase 1–3 regression preserves only the `HttpServer::new(...).run()` spawn at the exact method position.

Rust route evidence (2026-10-12): extractor revision 19 invalidates prior Actix attribute and Axum HTTP method facts. Indexer regressions verify the static Actix route owner and Axum GET contract identity.

Rust scoped evidence (2026-10-12): extractor revision 21 invalidates prior scoped call argument categories and false same-named local value flows. Phase 1–3 regressions verify `reqwest::get` classification and the absence of `Module::value` → local flow in Full-only mode.
C# response and binder evidence (2026-10-12): extractor revision 17 invalidates response_encode and request_binding categories created solely from member names. Phase 1–3 keeps only HttpResponse/ControllerBase/ModelBinder receiver evidence in default and Full-only modes.
Rust receiver spelling evidence (2026-10-12): extractor revision 22 invalidates HTTP argument categories inferred from substrings of arbitrary receiver names. Phase 1–3 rejects four false-positive receiver spellings.
Go HTTP receiver evidence (2026-10-12): extractor revision 16 invalidates categories derived from client-like variable names and uses a net/http import visible at the call site. Phase 1–3 regression checks FakeClient.Get, local alias shadowing, inner-block scope exit and the imported package call in default and Full-only modes.
Rust block flow identity (2026-10-12): extractor revision 23 invalidates value-flow facts previously sourced from a shadowed inner local after its block and return facts assigned to an outer function from a nested function or closure body. Phase 1–3 regressions verify local argument and return endpoints in default and Full-only modes.
Rust index and nested use evidence (2026-10-12): revision 24 invalidates missing index writes, same-line index facts assigned to the wrong callable, nested import groups stored as one invalid binding, and `self` leaves treated as a named symbol. Phase 1–3 tests verify index owner/target, three named leaf bindings, and an aliased module binding.
Rust Axum route ownership (2026-10-12): extractor revision 25 invalidates route `emits` edges assigned to the first function when multiple functions share one source line. Phase 1–3 regression verifies both owners.
Rust Axum raw path (2026-10-12): extractor revision 26 adds persisted route facts for static Rust raw string paths. Phase 1–3 regression verifies GET contract identity and excludes a dynamic path.
Rust Axum import evidence (2026-10-12): extractor revision 27 invalidates route events inferred from unrelated package names containing `axum`. Phase 1–3 regression rejects `fake_axum::Router`.
Rust implicit return flow (2026-10-12): extractor revision 28 adds persisted return flows for expression-bodied Rust functions. Phase 1–3 tests distinguish simple default-mode tails, Full-only branch alternatives, and semicolon statements.
Rust tail block scope (2026-10-12): extractor revision 29 replaces incorrectly sourced block-tail returns when a local shadows an outer binding. Phase 1–3 Full-only regression verifies the persisted inner local endpoint.
Rust initializer evaluation order (2026-10-12): extractor revision 30 invalidates missing block-initializer flow and arguments incorrectly sourced from a newly shadowing `let` binding. Phase 1–3 Full-only regression verifies both endpoint identities.
Rust source owner boundaries (2026-10-12): extractor revision 31 removes a false index-read fact attributed to a same-line function from a preceding top-level constant. Phase 1–3 regression checks absence of that fact.
Rust response receiver evidence (2026-10-12): extractor revision 32 invalidates response_encode categories inferred solely from `json`/`into_response` method names. Phase 1–3 regression keeps only an explicit Actix response constructor path.
Rust trait default methods (2026-10-12): extractor revision 33 invalidates graphs where a default trait method was emitted as a free function or omitted as a member. The dedicated Phase 1–3 fixture verifies `member_of`, `param_of`, and absence of a free `run` node.
Rust method generics (2026-10-12): extractor revision 34 invalidates graphs missing type parameters on trait or impl methods. The Phase 1–3 trait default fixture checks the `U` generic parameter's method ownership.
Go generic embedding (2026-10-12): extractor revision 17 invalidates composition edges that used a dotted generic argument as the embedded type name. A Phase 1–3 fixture confirms `GenericHolder` composes `GenericBox`.
C# nullable receiver (2026-10-12): extractor revision 18 invalidates field reads whose nullable receiver type was not reduced to the declared class. A Phase 1–3 fixture confirms the concrete `NullableProfile.Name` target.
C++ reference-return methods (2026-10-12): extractor revision 14 invalidates graphs where a class method returning by reference or pointer was emitted as a field. A Phase 1–3 fixture checks the method, function pointer field, and resolved chained read.
Rust assignment field reads (2026-10-12): extractor revision 35 invalidates graphs that omitted right-side field reads in assignments. Phase 1–3 verifies one `right` read and one `left` write for `value.left = value.right`.
Go asserted receiver chains (2026-10-12): extractor revision 18 invalidates calls that incorrectly used the pointer assertion type for a later method call. Phase 1–3 confirms `value.(*Parent).Next().Run()` has receiver type `Child`.
C# nested field types (2026-10-12): extractor revision 19 invalidates field nodes missing declared field types and nested reads that pointed to unresolved targets. Phase 1–3 checks both fields in `parent.Next.Value`.
C++ unknown local shadow (2026-10-12): extractor revision 15 invalidates reads that reused a parameter type after an `auto` local declaration shadowed it. Phase 1–3 checks that only outer accesses resolve to `ShadowA.value`.
C++ nested field facts (2026-10-12): extractor revision 16 invalidates structural reads/writes that used the containing `Parent` type for a nested `Child.value` field. Phase 1–3 checks exact field targets, excludes a spurious unresolved field, and confirms the declared `Child.run` call target.
C++ nested method flow (2026-10-12): extractor revision 17 invalidates graphs whose C++ nested member `arg_of` and `returns_to` used a different call target from `calls`. The `cpp-flow/NestedField.cpp` Phase 1–3 regression verifies that `arg_of` binds to the resolved method parameter and `returns_to` starts at the resolved method. The fixture keeps the prior nested field read/write contract.

C# same-arity overloads (2026-10-12): extractor revision 20 invalidates a false persisted target selected from same-line return evidence after the parser correctly marked the method call unresolved. The `csharp-flow/Overloads.cs` Phase 1–3 regression verifies the graph retains the unresolved call.

C# overload arity and reflection constants (2026-10-12): extractor revision 21 adds the uniquely arity-matched call, argument, and return facts while retaining ambiguous overload calls as unresolved. The C# reflection fixture also preserves a constant `nameof` key through Phase 3.

C# bare controller helpers (2026-10-12): extractor revision 22 invalidates response evidence emitted for bare helper names outside a controller owner. The C# HTTP fixture verifies PlainInline remains unclassified and Controller retains response encoding in default and Full-only indexing.

C++ overload arity evidence (2026-10-12): extractor revision 18 invalidates C++ graphs where a same-arity overload was persisted as a resolved call. The cpp-flow Overloads fixture verifies ambiguous evidence remains unresolved, while a unique arity call retains calls, arg_of, and returns_to after Phase 3.

C++ namespace-qualified receiver calls (2026-10-12): extractor revision 19 invalidates persisted C++ call targets that failed to match a namespaced local type to its method. The cpp-flow QualifiedReceiver fixture verifies pi::Client.ping resolves after Phase 3.

C# local function owner boundary (2026-10-12): extractor revision 23 invalidates reads, writes, calls, and flow facts formerly persisted under an outer method from an unmodeled local function. The csharp-flow LocalFunction fixture verifies the graph does not assign the inner 	his.Name read to Run.

C# lambda owner boundary (2026-10-12): extractor revision 24 invalidates graph facts assigned to an outer method from a lambda body. The csharp-flow Lambda fixture confirms the inner 	his.Name read is not persisted under Run after Phase 3.

C# conditional field access (2026-10-12): extractor revision 25 adds persisted reads for receiver?.Member. The csharp-flow ConditionalAccess fixture verifies Phase 3 retains the declared ConditionalProfile.Name target and receiver evidence.

C# conditional method calls (2026-10-12): extractor revision 26 invalidates C# conditional calls formerly indexed as an unresolved method named profile?.Ping and their false Ping field reads. The csharp-flow ConditionalCall fixture verifies the resolved target and absence of the false read after Phase 3.

C# named call arguments (2026-10-12): extractor revision 27 invalidates C# graphs missing `arg_of` from a named argument value. The shared ConditionalCall fixture verifies `profile?.Ping(value: value)` reaches Ping's parameter through Phase 3.

C++ lexical namespaces (2026-10-12): extractor revision 20 invalidates collided C++ class and method identities when a source file declares same-named types in two namespaces. The QualifiedReceiver fixture verifies `other::Client.ping` remains distinct through Phase 3.

Rust value-flow and generic impl closure (2026-10-12): extractor revision 37 invalidates false argument-to-call-result flow and missing generic impl call targets. rust-flow fixtures verify wrapped call results and Boxed<i32>.get through Phase 3.

Go reflection identifier keys (2026-10-12): extractor revision 19 invalidates graphs that omitted MethodByName(method).Call evidence. The go-flow Reflection fixture verifies the unresolved symbolic key through Phase 3.

Go extractor revision 25 (2026-10-12): generic call arguments, gRPC registration metadata, receiver-bound Viper configuration facts, aliased os environment reads, and Temporal pointer registrations changed persisted Go facts. go-flow fixtures and Phase 1-3 indexer regressions cover each behavior.

Go revision 26 (2026-10-12): selector read/write ownership now uses consistent 1-based source-column bounds for same-line Go functions. The Phase 1-3 same-line field-owner regression passes; affected Go facts invalidate through extractor revision 26.

Go revision 27 (2026-10-12): explicit generic local declarations now persist typed_as evidence through Phase 1-3. The generic-local indexer regression passes; extractor revision 27 invalidates affected Go type facts.

Go revision 28 (2026-10-12): GORM TableName overrides now persist the overridden table node identity and models_table metadata through Phase 1–3. The go-flow ORMOverride fixture verifies custom_users; prior Go ORM facts invalidate through extractor revision 28.

Go revision 29 (2026-10-12): generic composite literal receiver types now persist through Phase 1–3. The go-flow GenericComposite fixture verifies GenericLiteralBox.Run; affected Go call facts invalidate through extractor revision 29.

Go revision 30 (2026-10-12): conditional GORM TableName methods with divergent paths now retain conventional table facts through Phase 1–3. The go-flow ORMConditional fixture verifies the table derivation remains tag; affected Go ORM facts invalidate through extractor revision 30.

Go revision 31 (2026-10-12): generic constraint self references no longer persist as typed_as T facts through Phase 1–3. The go-flow GenericConstraint fixture verifies only GenericConstraint remains; affected Go generic facts invalidate through extractor revision 31.

Go revision 32 (2026-10-12): generic Temporal RegisterActivities worker literals now retain the normalized worker type through Phase 1–3. The go-flow TemporalGeneric fixture verifies GenericWorker; affected Temporal registration facts invalidate through extractor revision 32.

Go Temporal generic registrations (2026-10-12): RegisterActivities(&GenericWorker[string]{}) and qualified generic workers now normalize to GenericWorker for Temporal registration evidence. Parser and Phase 1–3 regressions pass; revision 32 invalidates affected Go Temporal facts. Go package coverage is 85.2%, so the language closure remains open.

Go revision 33 (2026-10-12): qualified generic composite literals now retain their imported package identity through Phase 1–3. The go-flow GenericQualified fixture verifies Worker.Close carries example.com/widgets; affected Go receiver facts invalidate through extractor revision 33.

Go revision 34 (2026-10-12): closure const declarations now materialize local nodes and preserve reads through Phase 1–3. The go-flow ClosureConst fixture verifies the closure-to-label read; affected Go closure facts invalidate through extractor revision 34.

Go revision 35 (2026-10-12): nested func literals now emit closure nodes recursively, with inner ownership and capture facts preserved through Phase 1–3. The go-flow NestedClosure fixture verifies both closure nodes; affected Go closure facts invalidate through extractor revision 35.

Go revision 36 (2026-10-12): Temporal helper return tracing now ignores nested func-literal returns and preserves the outer literal name through Phase 1–3. The go-flow TemporalNestedHelper fixture verifies NestedDaily; affected Go Temporal facts invalidate through extractor revision 36.

Go revision 37 (2026-10-12): pointer method expressions now persist receiver_type through Phase 1–3; visible local bindings retain precedence. The go-flow MethodExpression fixture verifies the resolved MethodExpressionWorker.Run target. Affected Go call facts invalidate through extractor revision 37.

Go revision 38 (2026-10-12): value method expressions now retain receiver_type through Phase 1–3 with the existing shadow-aware type lookup. The go-flow MethodExpression fixture verifies both pointer and value method expression targets; affected Go call facts invalidate through extractor revision 38.

Go revision 39 (2026-10-13): every grouped var-spec identifier now shadows a net/http import alias before HTTP semantic classification. The go-flow HTTPGroupedVar fixture verifies that no HTTP semantic category persists through Phase 1–3; affected Go call facts invalidate through extractor revision 39.

Go revision 40 (2026-10-13): typed net/http.Client receivers now retain HTTP client semantics through Phase 1–3. The go-flow HTTPClientTyped fixture verifies Get and Do in default and Full-only modes; affected Go HTTP call facts invalidate through extractor revision 40.

Go revision 41 (2026-10-13): http.DefaultClient now retains net/http consumer semantics through Phase 1–3. The go-flow HTTPClientTyped fixture verifies typed and default client calls in default and Full-only modes; affected Go HTTP call facts invalidate through extractor revision 41.

Go revision 42 (2026-10-13): Header.Get semantics now require a typed net/http.Request receiver through Phase 1–3. The go-flow HTTPHeaderEvidence fixture verifies that only the real request header carries semantic evidence; affected Go header facts invalidate through extractor revision 42.

Go revision 43 (2026-10-13): URL.Query().Get semantics now require a typed net/http.Request receiver through Phase 1–3. The go-flow HTTPQueryEvidence fixture verifies real and same-shaped local query chains; affected Go query facts invalidate through extractor revision 43.

Go revision 44 (2026-10-13): standard request accessor semantics now require net/http.Request receiver evidence through Phase 1–3. The go-flow HTTPRequestAccessors fixture verifies real and same-named local accessors; affected Go request-input facts invalidate through extractor revision 44.

Go revision 45 (2026-10-13): BaseValueFlow now discards return facts without both endpoints, preventing malformed returns_to edges from entering Phase 1–3. Go import binding and call-target regression tests also cover side-effect/wildcard/CGO imports and direct callable classifications. Go coverage is 86.4%; language closure remains open.

Go revision 46 (2026-10-13): Closure reference detection now excludes only an actual function or method name, preserving ordinary local uses and capture facts. Go coverage is 86.7%; language closure remains open.

Go revision 47 (2026-10-13): Feature flag extraction now accepts only the first literal argument as a flag key, preventing fallback values from becoming false flag facts. Parenthesized Temporal worker registrations are also recognized. Go coverage is 86.8%; language closure remains open.

Go revision 48 (2026-10-13): Blank Go parameter identifiers now consume their source slots, preserving subsequent parameter positions. Go coverage is 87.0%; language closure remains open.

Go revision 49 (2026-10-13): Grouped Go generic declarations now emit every parameter and exclude all grouped names from constraint targets. Go coverage remains 87.0%; language closure remains open.

Go revision 50 (2026-10-13): Argument hints preserve pointer operations and visible raw declarations; nested map keys keep complete types. Temporal names respect local declaration visibility and Go string escapes. Pointer argument and Temporal scope Phase 1-3 regressions passed in 0.90s and 0.88s; these core tests remain enabled without short-mode skips. Go closure remains open.

Parser contract 22 (2026-10-13): Repeated argument sources targeting different slots were merged before parameter resolution. Persisted EdgeArgOf identities now retain MetaArgIndex through the existing relation-identity field; no schema migration is introduced. Query overlay topology comparison remains unchanged and uses binding identity separately. Memory/SQLite parity and wrapped generic-call Phase 1-3 regressions pass. Go revision 50 also covers parenthesized callable identity and named error results; Go coverage is 90.025%, with shared-package acceptance still in progress.

- 2026-10-13 C++ revision 21：修复 Qt 标记的注释/字符串误识别、未命名参数槽位、模板指针/引用参数、嵌套限定调用名和内层类方法归属；结构调用目标复用于参数与返回值流，保留规范化未解析端点。可见性反例修复匿名命名空间嵌套、friend 归属和字段访问级别，struct 复用现有成员遍历。参数包展开由共享 arity 判为未知。C++ 全包非 short 测试通过，覆盖率 90.2%；声明与归属 Phase 1–3 测试分别 0.53s/0.45s。Go 已达 90.025%，Rust 先前 90.2%；下一阶段 C#（81.8%），全面工作区测试仍按约定留至四包全部达标。

## 2026-10-13 C# 调用、类型与框架审计

- C# revision 28：泛型调用名称与结构目标统一，var 初始化接收者和 cast/as/is/conditional 表达式按真实 AST 字段取证；params 数组按 parameter_list 的直接 name/type 字段建立参数身份、槽位与 arity。
- ASP.NET 属性路径只确认完整字面量，保留逗号和 verbatim 字符串，拒绝常量/拼接/插值；EF Core 只确认外层 DbSet 泛型，拒绝名称近似与嵌套容器。System/Microsoft 导入按命名空间边界分类。
- 统一参数枚举与返回类型发射，删除经固定语法字段验证不可达的旧回退。新增默认、FullValueFlow、Full-only、候选过滤及表达式来源回归。
- C# 独立覆盖率 1864/2070=90.0483%；Phase 1–3 检查 calls、arg_of 参数槽、returns_to、路由及实体事实，耗时 0.71s，属于核心门禁，不加 short 跳过。C++ 定向索引复跑通过。
- Go/C++/C#/Rust 四包达到独立覆盖率门槛，开始完整工作区非 short 验收。工作区脚本仍覆盖规范固定缓存，因此直接执行同等前端构建、静态门禁与各模块编译/测试命令，统一固定 GOCACHE/GOMODCACHE。不拆包，保留已有结构债；全量结果尚待记录。

验收执行方式补充：首次按脚本 GOWORK=off 启动的任务已停止，未计入验收；最终使用绝对 go.work 路径、固定缓存及 -p 2 测试本地六模块依赖，四个业务模块分别编译与完整非 short 测试。codeindex 根据既有长测记录使用 -timeout=30m。四模块 go vet、五项架构门禁与前端构建已通过。semantic 的 LSP 测试增加有序通知接收屏障后，20 次定向回归及完整模块复跑通过；其他模块全量结果仍待完成。

codeindex 首轮完整测试仅失败 TestCSharpSameLineArgumentsSurviveIndexing：fixture 的 Owners 和 ConfigReaders 均声明 First/Second，测试按名称收集 owner 时由无序节点遍历覆盖。生产字段边已正确归属 Owners。测试改为按 SameLine.cs 第 8 行精确选择方法，保留调用次数与字段边归属的严格断言；不改生产事实或 revision。连续 20 次回归通过，完整模块按 30 分钟超时复跑。

## 2026-10-13 本轮最终验收

- Rust 1621/1797=90.20590%、Go 4314/4792=90.02504%、C++ 1712/1898=90.20021%、C# 1864/2070=90.04831%；四包独立语句覆盖率达标。
- 四模块 parser、semantic、codeindex、mgsast 完整非 short 测试最终均通过；四模块编译与 go vet、前端 npm ci/build、五项架构静态门禁均通过。固定缓存与当前绝对 go.work 生效；Go 包调度 -p 2，codeindex 完整复跑使用 -timeout=30m，无 short 跳过参数。
- 全量门禁中处置三项问题：Go fulldemo 的表名预期改为源码明确的 shop_products；semantic 的异步通知观测使用有序请求屏障；C# 同名方法集成测试按源码位置选择 owner。后两项均连续 20 次定向通过，各所属模块随后完整复跑通过。
- 本轮语义修复、覆盖率和集成验收目标完成。动态常量、未知接收者、歧义调用等仍按既有契约保留未确认；不宣称全部语言/框架语法完备。既有生产文件数量结构债继续独立保留，未拆包，变更未提交。
- 后续进入回归维护：新增语法或框架需求须独立建立正反例和证据，再更新相应缓存 revision；结构治理须按独立范围安排，不在本轮自动扩张。

## 2026-10-13 C# where / Kotlin constructor facts

C# extractor revision 28→29：where 约束、泛型节点源码位置及 owner 改变。Kotlin revision 11→12：新增 instantiates，统一构造调用与值流端点，保留调用列号并修复 Full-only 返回值关系。共享泛型节点发射入口对其他语言保留原行为，ParserContractRevision 维持 22。

新增 generic_constructor_parity_test.go，统一引用 vulndemo/others/generic-constructor-contracts；Phase 1–3 + semantic 在 Memory/SQLite 下验证 C# bound、Kotlin 本地和导入别名构造事实。JSON 实测 0.91 秒，核心回归保留 short 模式。最终全面门禁待统一 workspace 脚本结果。

## 2026-10-13 C# / Kotlin 能力补全验收完成

C# where 与 Kotlin instantiates、构造值流端点、Full-only 返回边、同行归属均已修复；C# revision 29、Kotlin revision 12。根目录 `script/go-test-workspace.ps1 -CountOne` 完整非 short 门禁退出 0，1775.60 秒；前端构建、四模块编译/测试/vet、架构检查及 12 包精确覆盖率均通过。C# 1892/2099=90.13816103%，Kotlin 2054/2279=90.12724879%。Memory/SQLite + semantic 定向集成通过，普通模式保留核心回归。

日志目录：`C:\Users\jackma\AppData\Local\Temp\mgcodesec-f46b84ad0e4a405fbc499d290e93de25`。完整计数见 parser/docs/解析器整体完善实施计划.md 末尾。本輪约定任务完成；不拆包的结构例外保留，未提交。

## 2026-10-13 Route registration identity audit

PHP extractor revision 32 preserves every repeated Symfony Route attribute and its source line. Python revision 19 preserves equal local paths on distinct Flask routers and rejects conflicting Flask/FastAPI classification when imported constructor evidence is available. No shared parser contract change. route_registration_parity_test.go indexes the shared route-registration-contracts fixture in default, Full and Full-only modes on Memory/SQLite, asserting contracts, handlers, lines and provides endpoints. JSON runtime: 2.40 seconds; deterministic core gate remains enabled in short mode. Full parser/semantic/codeindex tests and vet passed. The initial workspace gate failed on an unrelated mgsast receipt replay count (2 instead of 1); five isolated repetitions and a full mgsast retry plus vet passed without assertion changes. The timing instability remains open. All 12 exact coverage thresholds passed. Evidence paths are recorded in parser/docs/解析器整体完善实施计划.md.

## 2026-10-14 Python binding evidence
Python extractor revision 20 invalidates stale receiver/import evidence after local function or class rebinding. The shared route-registration fixture now includes rebound.py. Default, Full and Full-only Memory/SQLite integration validates receiver metadata, owner and position. Initial JSON runtime: 14.10 seconds; this deterministic core correctness gate remains active in short mode. Strengthened assertions, analysiscontract tests, related vet and the full non-short parser regression passed. The entire workspace was not rerun in this batch; the previous mgsast timing instability remains open.

## 2026-10-14 Python scoped chain roots
Python revision 21 invalidates stale chain_type evidence from unrelated lexical scopes. The shared chains.py fixture verifies known, parameter and reassigned roots through Phase 1–3 in default/Full/Full-only on Memory/SQLite. JSON runtime: 2.50 seconds; core gate remains enabled. Full non-short parser regression and related vet passed. Shared chain resolution was reused without modification.

## 2026-10-14 Python module import rebinding
Python revision 22 invalidates stale module import evidence after assignment or definition rebinding. The shared module_rebound.py fixture checks source-ordered invalidation and reimport restoration in default/Full/Full-only on Memory/SQLite. This is static source evidence, not a runtime execution-order proof. Full non-short parser regression, integration and related vet passed. JSON integration runtime: 3.30 seconds; this core gate stays enabled in short mode. The entire workspace was not rerun.

## 2026-10-14 Python repeated import selection
Python revision 23 selects the path and original symbol from the same preceding lexical import. Shared repeated_alias.py checks module and named aliases in default/Full/Full-only on Memory/SQLite. Full non-short parser regression, integration and related vet passed. JSON runtime: 3.95 seconds; core regression remains enabled in short mode. The whole workspace was not rerun. Conditional imports and runtime execution order remain outside this bounded fix.

## 2026-10-14 Python factory binding evidence
Python extractor revision 24 invalidates stale chain types borrowed from unrelated or shadowed factory names. The shared factories.py fixture checks default/full/full-only calls, owners and columns on Memory and SQLite. This deterministic correctness gate remains enabled in ordinary tests; concurrent full-parser execution increased the indexer package runtime to 15.03 seconds.

## 2026-10-14 Python repeated method return evidence
Python revision 25 invalidates stale chain return evidence retained by method declaration deduplication. The shared method_chains.py fixture verifies missing stale return metadata and chain_type on Memory/SQLite in default/full/full-only modes. Indexer package JSON runtime: 5.61 seconds; core correctness test remains in ordinary mode.

## 2026-10-14 Python declaration identity
Python revision 26 preserves distinct function/method declarations by canonical node ID. This supersedes revision 25 metadata deletion: declared return annotations and edges remain intact, while duplicate method candidates are excluded from chain inference. Memory/SQLite default/full/full-only integration passes (indexer package 4.16 seconds); runtime rebinding and duplicate call-target selection remain separate audit items.

## 2026-10-14 Python call endpoint parity
Python revision 27 aligns parser argument/result endpoints with structural call identity and adds missing Full-only assigned returns. Memory/SQLite tests preserve both conditional candidates and pending unresolved returns. Argument targets may use resolver-normalized unresolved IDs; candidate sets, callsite and owner must agree. Shared resolver behavior is unchanged; indexer integration package runtime was 2.00 seconds.

## 2026-10-14 Python same-line and nested call validation
Shared call_sites.py verifies calls/arg_of/returns_to positions and resolved parameter ownership across default/full/full-only on Memory and SQLite. All assertions passed without production changes; Python revision remains 27. Integration test runtime 1.88 seconds (package 1.98 seconds), retained as a core ordinary-mode gate. Python package tests and related vet passed; no whole-workspace rerun for this test-only batch.

## 2026-10-14 Python keyword/unpacked argument slots

三模式反例确认：Base 漏收集关键字和解包参数，Full 将源码顺序误当成形参槽位。现在在现有 handleCall 中读取参数值，关键字、解包及解包后的参数使用未知槽位 0，确定的位置前缀仍使用 1-based 槽位。未实现按关键字名称匹配形参，不将未知槽位伪装成确定参数。Python 全包覆盖率 90.7%，extractor revision 28。下一阶段验证这些未知槽位经过 Phase 1–3 后的实际持久化结果，并审计关键字名称映射契约。

验收：parser 完整非 short 测试通过；codeindex analysiscontract、resolver/dataflow 全包及 Python/RouteRegistrationBackendParity 相关 indexer 回归通过（indexer 111.266 秒）；Python go vet、gofmt 和差异检查通过。未运行整个 workspace 全量测试。parser 日志位于临时目录 mgcodesec-python-arguments-parser.log。
## 2026-10-14 Python unknown argument slots: Phase 1–3

新增共享 argument_shapes.py 及 assertPythonArgumentShapes，复用既有三模式 Memory/SQLite 核心门禁。精确断言六条参数边的来源、槽位、目标、行列和 owner：关键字、解包以及解包后的参数保持槽位 0、目标为 callable；确定的首个位置参数连接 first 参数节点。六种组合全部通过，无生产修改，Python revision 维持 28，覆盖率沿用上一批 90.7%（本批未复测）。JSON 首次耗时 2.28 秒（包 2.392 秒），保留普通模式核心门禁。证据：临时目录 mgcodesec-argument-shapes-index.json。

审计发现 resolver/dataflow 仅按 MetaArgIndex 映射形参，尚无 Python 关键字名称到形参的消费路径。MetaArgNames 是通用名称列表，不能直接当作已定义的逐实参映射契约。下一阶段先建立重排关键字、仅关键字形参、位置专用形参及解包混用的反例矩阵，再设计名称证据与 resolver 消费规则；未知解包保持保守。此测试批次不重复运行整个工作区全量。
## 2026-10-14 Python variadic parameter identity

关键字参数审计发现前置缺陷：extractPyParamName 将任意可变形参写成 *args/**kwargs；带注解的可变形参未生成参数节点，函数体按裸名引用也未绑定。新增三模式红测后修复：保留 *items/**options 等真实声明名，递归读取 typed_parameter 内的 splat pattern，统一以去星号名称建立正文绑定，MetaVariadic 根据声明名前缀识别。沿用现有文件和入口，没有新增生产文件。

Python 全包非 short 通过，覆盖率 90.7%，revision 29。共享 argument_shapes.py 增加带注解的 forward_shapes，验证 Phase 1–3 参数来源与 first/second 目标。关键字名称到形参的映射仍未实现；下一阶段建立重排、仅关键字和位置专用形参的映射契约，避免仅按名称连接不允许关键字传入的参数。

本批最终验收：parser 完整非 short 测试、analysiscontract、三模式 Memory/SQLite 集成以及 Python/indexer go vet 全部通过。集成测试 JSON 耗时 28.96 秒，为确定性核心回归，保留普通模式；未运行整个 workspace 全量。日志：临时目录 mgcodesec-variadic-parser.log、mgcodesec-variadic-index.json。格式和差异检查通过。
## 2026-10-14 Python keyword argument binding

新增 argument_name（单条 arg_of 的显式关键字名）和 parameter_kind（positional_only、positional_or_keyword、keyword_only、var_positional、var_keyword）事实。Python 从 AST 分隔符和 splat 声明提取类别，实参保留未知 MetaArgIndex=0 与独立名称证据；resolver 只对已解析目标的唯一同名、允许关键字的参数改写端点。位置参数不会按序号连接 keyword_only/var_keyword；缺类别、未知名称、动态解包不伪造命名映射。本次不展开 **kwargs 字典，也不实现整个调用的重复赋值或签名合法性判定。

红测证实重排关键字未连接形参、同一来源的两个关键字参数被合并。共享 EdgeRelationIdentity、DataflowEdgeIdentity 和 CallArgumentFact 去重现都保留名称；无名称的旧身份不变。未新增生产文件或包。Python revision=30、ParserContractRevision=23、ResolverRuleRevision=23。Python 全包覆盖率 90.8%；参数类别、resolver 禁止映射与共享去重测试通过。Memory/SQLite 的默认、Full、Full-only 集成通过，JSON 耗时14.40秒，为核心门禁，保留普通模式。

下一阶段审计跨文件关键字映射以及仅关键字必填参数的 arity 证据，补复杂表达式关键字与解包混用反例；不得将本批标为 Python 全部语义完成。

最终验收：parser 与 codeindex 完整非 short 测试均退出 0；相关 go vet、gofmt、差异检查通过。未执行 semantic/mgsast 全量。日志位于临时目录 mgcodesec-keyword-parser.log、mgcodesec-keyword-codeindex.log、mgcodesec-keyword-index.json。
## 2026-10-14 Python keyword arity and cross-file binding

红测确认：函数参数计数将 /、* 分隔符计为必填参数，带注解的 *items/**options 误判为固定参数。现在通过共享 arity.CountFieldParameters 和 Python 专用分类器计数；方法继续排除既有 self/cls 隐式接收者，复用同一分类规则，删除重复的范围构造逻辑。必填关键字参数计入最小数量，默认参数只计入最大数量，可变参数保留开放上界。

TestPythonKeywordArity 精确断言 keyword=1..2、mixed=2..3、variadic=1..*、method=1。共享 keyword_api.py/keyword_client.py 验证跨文件导入、重排名称、默认值、复杂表达式和 **extra：默认模式保留简单来源，Full/Full-only 补齐复杂表达式来源；未知解包保留 callable 目标。Memory/SQLite 六种组合通过，核心集成耗时 4.77 秒（包 4.951 秒），保留普通模式。Python 全包覆盖率 90.9%，revision 31；公共 parser/resolver revision 保持 23。

下一阶段审计实例/类/静态方法接收者对参数槽位的影响，以及同一调用中重复关键字/位置赋值的证据边界。当前 arity 是数量范围，不代表已验证所有 Python 调用合法性。日志：临时目录 mgcodesec-keyword-import.json。

最终验收：parser 完整非 short 测试退出 0；跨文件三模式 Memory/SQLite、analysiscontract 和相关 go vet 全部通过。格式与差异检查通过。未重复执行整个 codeindex/workspace 全量。parser 日志：临时目录 mgcodesec-keyword-arity-parser.log。

## 2026-10-14 全语言审计与 Python 接收者参数

复核现有全语言字段读写、作用域、导入绑定、类型关系及语言专用调用/框架契约；languages 与 testdata-parser 非 short 回归通过。12 个包精确覆盖率门禁通过，Python 为 2501/2752，其余计数见当前账本。

Python 最小反例确认：普通函数/静态方法的 self、cls、_ 被按名字漏掉，而自定义实例/类方法接收者误占显式参数槽。现统一通过 pyImplicitReceiver 按直接类成员、首参数及静态方法装饰器判定；声明计数、参数节点、值流参数初始化共用该规则。TestPythonReceiverParameterRoles 与跨文件 receiver_parameters.py 在默认、Full、Full-only 及 Memory/SQLite 下精确验证来源、目标和槽位；核心集成约 10.24 秒，作为正确性门禁保留普通模式。Python revision=32，公共 parser/resolver revision=23。

审计结论仅覆盖当前静态提取契约，不等于完整运行时语义：动态装饰器/装饰器别名、重复关键字与位置赋值的调用合法性、运行时定义替换仍不声明已解决。九包文件数结构例外按用户要求保留，不拆包。历史 mgsast 回执重放计数偶发失败未确认根因，不因一次复跑通过删除记录。四模块统一全量门禁正在执行，结果随后补录。

最终验收（2026-10-14）：关闭 npm 更新提示后执行 script/go-test-workspace.ps1 -CountOne，退出 0，WORKSPACE_TEST_RESULT=PASS，耗时 1949.93 秒。前端安装/构建、四模块编译、架构与工具契约检查、parser/semantic/codeindex/mgsast 完整非 short 测试、四模块 go vet、12 包精确覆盖率门禁全部通过。测试前最后改动仅调整两个新增测试的导入分组。未拆包，未提交变更。

日志：C:/Users/jackma/AppData/Local/Temp/mgcodesec-final-workspace-audit-retry.log；各模块详细日志位于 C:/Users/jackma/AppData/Local/Temp/mgcodesec-67e4a416b8984218804782839a90b8ad。首次 npm 提示中止的日志为 mgcodesec-final-workspace-audit.log。本轮约定契约审计及测试目标完成；运行时建模边界与九包结构债继续作为明确例外，不宣称所有语言运行时语义或全部结构规范完成。

## 2026-10-14 Python decorated receivers and argument conflicts

红测确认 @static_alias 等未知装饰器下首参数被错误排除，导致 arity、param_of 和 arg_of 丢失。现在仅对无装饰器、明确 @classmethod 或 @property 的直接类成员排除首个隐式接收者；其他装饰器保留显式参数证据，不猜测运行时绑定方式。TestPythonReceiverParameterRoles 在默认、Full、Full-only 模式通过；共享 receiver_parameters.py 的 Memory/SQLite 六种组合验证别名路径。Python extractor revision 33。任意装饰器的运行时替换规则仍未实现。

同一调用中的位置与关键字双重绑定被 resolver 同时提升到同一形参，红测确认了错误确定性。MaterializeParams 现在仅对同调用点、同形参且同时有位置/关键字角色的边保留 callable 目标；其他实参仍逐条按既有规则处理。单元和三模式 Memory/SQLite 索引回归通过。ResolverRuleRevision=24。重复显式关键字、动态 ** 解包与整次调用是否合法仍不是当前图契约的已验证结论。

## 2026-10-14 风险收口最终验收

Python extractor revision 33、ResolverRuleRevision 24 的接收者/实参冲突修复通过完整非 short codeindex 测试与 vet；Memory/SQLite 三模式集成回归通过。四模块统一门禁 `script/go-test-workspace.ps1 -CountOne` 最终退出 0，索引测试包含在内。完整日志：`C:/Users/jackma/AppData/Local/Temp/mgcodesec-risk-closeout-workspace.log`。重复显式关键字、动态 `**` 展开及运行时调用合法性仍超出当前静态图契约范围。

## 2026-10-14 Python classmethod alias indexing

Python extractor revision advanced to 34 for source-visible module-level `classmethod` aliases. The shared receiver parameter fixture checks the persisted method arity and `param_of`, plus call and `arg_of` targets in default, Full, and Full-only modes on both Memory and SQLite. The focused parity test passes; the parser package reports 2557/2837 statements (90.13%).

Final focused gate: `go test ./analysiscontract ./indexer ./resolver/dataflow -count=1` and `go vet ./analysiscontract ./indexer ./resolver/dataflow` passed. The complete indexer package ran in 288.654 seconds; the focused Memory/SQLite fixture parity ran in 4.936 seconds as part of the package suite.

## 2026-10-14 Python builtins classmethod import alias indexing

Python extractor revision advanced from 34 to 35. A statically explicit `from builtins import classmethod as builtin_classmethod` decorator now excludes the implicit receiver; imports from other modules and source-visible rebinding remain conservative. The shared receiver fixture asserts persisted arity, `param_of`, call, and `arg_of` endpoints and positions for Memory/SQLite under default, Full, and Full-only modes. `TestRouteRegistrationBackendParity` passed in 4.367 seconds and remains a core non-skipped regression. Full `analysiscontract`, `indexer`, and `resolver/dataflow` tests and their `go vet` checks passed.

## 2026-10-14 Python chained classmethod alias indexing

Extractor revision advanced from 35 to 36. The shared `receiver_parameters.py` fixture now verifies a chained `builtins.classmethod` alias through persisted method arity, `param_of`, call, and `arg_of` endpoints/positions on Memory and SQLite under default, Full, and Full-only modes. `TestRouteRegistrationBackendParity` passed. Full `go test ./analysiscontract ./indexer ./resolver/dataflow -count=1` completed successfully; the indexer package took 295.757 seconds. Matching `go vet` checks passed.

## 2026-10-14 Python deleted decorator aliases

Extractor revision advanced from 36 to 38 because module-level deletion and conditional imports now invalidate stale classmethod alias evidence, changing persisted parameter arity/slots for affected files. Parser regressions cover direct alias deletion and conditional-import rebinding under default, Full, and Full-only extraction. Full `go test ./analysiscontract ./indexer ./resolver/dataflow -count=1` passed; indexer took 284.207 seconds. Matching `go vet` checks passed.

## 2026-10-14 Python builtins attribute deletion

Extractor revision advanced from 38 to 39 because deletion of `classmethod` through a proven builtins-module alias now invalidates qualified decorator evidence. A default/Full/Full-only parser regression asserts the receiver remains explicit. Full `go test ./analysiscontract ./indexer ./resolver/dataflow -count=1` passed; the indexer package took 281.540 seconds. Matching `go vet` checks passed.

## 2026-10-14 Python exhaustive classmethod alias branches

Extractor revision advanced from 39 to 40 for deterministic module-level decorator binding on exhaustive `if/else` branches. The shared `receiver_parameters.py` fixture verifies persisted method arity, parameter ownership, calls, and argument slot targeting across Memory/SQLite and default, Full, and Full-only modes. Parser Python package tests and the focused indexer parity test passed; full workspace tests remain deferred until the static semantic audit completes.

## 2026-10-14 Python alias exception, loop, and finally parity

Python extractor revision remains 41. Added exception-target, loop-target, and finally-rebinding cases to the shared receiver alias contract; Memory/SQLite parity under default, Full, and Full-only continues to pass. No persisted facts changed in this batch. Full workspace testing remains deferred until the static semantic audit completes.
## 2026-10-14 Python with-as alias parity

The `with context as class_alias` regression exposed a persisted arity/parameter-slot change. Python extractor revision advanced from 41 to 42. The shared receiver fixture now verifies explicit owner/value parameters and the resulting call/argument edges across Memory and SQLite under default, Full, and Full-only modes. Analysiscontract, focused indexer parity, and relevant vet checks passed.
## 2026-10-14 Python type-alias rebinding parity

Extractor revision advanced from 42 to 43 because Python 3.12 `type class_alias = object` rebinding changes persisted receiver arity and argument targets. The shared fixture now verifies the with-as and type-alias cases across Memory/SQLite in default, Full, and Full-only modes. Focused indexer parity and relevant vet checks passed.
## 2026-10-14 Python walrus alias parity

Extractor revision remains 43 for the combined type-alias and walrus binding changes. The shared receiver fixture now exercises a walrus rebinding and verifies persisted explicit receiver arity, parameter ownership, call and argument targets across Memory/SQLite under default, Full, and Full-only modes. Focused parity and relevant vet checks passed.
## 2026-10-14 Python match-pattern alias parity

Extractor revision 43 includes the new `match` capture binding behavior. The shared fixture verifies that a bare capture invalidates the previous decorator alias, persisted receiver arity and argument targets remain correct across Memory/SQLite and default/Full/Full-only modes. Qualified value patterns are covered by parser regressions and do not invalidate the alias. Focused parity and related vet passed.
## 2026-10-14 Final workspace acceptance after Python alias audit

`script/go-test-workspace.ps1 -CountOne` passed with `WORKSPACE_TEST_RESULT=PASS` in 1878.62 seconds. All four modules passed complete non-short tests and vet; workspace compilation, static architecture/diagnostic contracts, and 12 language package coverage gates (all >=90%) passed. Python extractor revision is 43; Python coverage is 2651/2929 (90.51%). Logs are in `C:/Users/jackma/AppData/Local/Temp/mgcodesec-81874c79a75a4ea2aba3fc9b564a7692` and `C:/Users/jackma/AppData/Local/Temp/mgcodesec-e97c0b0ccdad4aab88b19625ab1a34b0`.

## 2026-10-14 Go imported-call alias lexical shadowing

The Go extractor previously applied imported package aliases file-wide when classifying selector calls. A local parameter or nested lexical binding could be misclassified as an imported function call. Call targets now honor lexical scope and declaration start timing. The `go-flow/ImportAliasShadow.go` Phase 1–3 regression verifies the indexed call remains an unresolved method target with local receiver evidence and without import-path metadata. Go extractor revision advances from 50 to 51. Focused indexer integration passed.

## 2026-10-14 C#, Kotlin, and Java import audit integration

The C# parser now stamps explicit import-local-name evidence for visible namespace aliases and an empty marker for aliases outside their namespace or shadowed by a local parameter/local variable. Resolver import matching honors this decision, preventing file-level bindings from leaking across namespaces. Kotlin local uppercase callables are kept as calls rather than false `instantiates` facts. Java static imports persist a normalized path without the `static` token. Extractor revisions advance to C# 30, Kotlin 13, and Java 29; ResolverRuleRevision advances to 25 for explicit import-alias evidence. Phase 1–3 fixture coverage verifies the C# namespace/local-shadow cases, Kotlin call identity, and Java static binding/call. Focused resolver and indexer tests pass. The 2026-10-14 full workspace gate (`go-test-workspace.ps1 -CountOne`) passed in 1927.00 seconds, including complete non-short tests and vet for all four modules, compile regression, architecture checks, and 12 language coverage gates.

## 2026-10-14 Same-line SQL callsite ownership

A C# fixture exposed that same-line SQL calls in separate methods were persisted under one owner. SQL callsite extraction now resolves from the call's byte offset through each language's AST function-body index. Parser tests cover C#, Java, JavaScript, TypeScript, PHP, Rust, and Go; the C# fixture has a Phase 1–3 indexer regression. Extractor revisions advance for all affected adapters. Focused parser and indexer validation follows this entry.

## 2026-10-14 Nested callable SQL and Go callsite ownership

Parser-persisted caller identities now include PHP closures, Python lambdas, Rust closures, and Go function literals for SQL callsites. Python's parallel PubSub emitters use the same AST call offset so they cannot persist conflicting outer-function ownership. Go call, SQL table, logging, flag, route, router-fact, and WebSocket edges now resolve call offsets through callable bodies; router route facts use the function-only index to preserve the graph contract that route scopes must be file/function/method nodes. Extractor revisions advance to Go 53, PHP 34, Python 45, and Rust 39. A parser package gate passed for the eight touched language packages; workspace-wide tests remain deferred until the static semantic audit closes.
## 2026-10-14 PHP route owner persistence

Added a one-file `vulndemo/others/php-route-owner` fixture with two ThinkPHP routes in same-line methods. Phase 1–3 indexing verifies persisted `EdgeEmits` owners match the corresponding methods. PHP extractor revision advances from 34 to 35; the focused indexer integration test passes.

## 2026-10-14 Rust Actix route owner persistence

Added a same-line two-function Actix builder case to `vulndemo/others/rust-flow/ActixSameLine.rs`. The focused Phase 1–3 integration test confirms each persisted `EdgeEmits` edge originates from its registering function. Rust extractor revision advances from 39 to 40.

## 2026-10-14 Kotlin, C#, and Java same-line owners

Added focused Phase 1–3 fixtures/tests for Ktor and Spring routes, ASP.NET action routes, Azure Function triggers, and Java `System.getenv` reads inside same-line sibling methods. Persisted owner edges now match each exact method. Revisions advance to Kotlin 15, C# 33, and Java 31.

## 2026-10-14 Rust same-line event ownership

Added `EventSameLine.rs` with two same-line functions, each emitting a tracing event and sending on a distinct channel. The Phase 1–3 index regression confirms both tracing event nodes survive with distinct messages and each persisted `EdgeEmits` edge has the correct function owner. Rust extractor revision advances from 40 to 41.

## 2026-10-14 Python lambda config and WebSocket ownership

Added `vulndemo/others/receiver-flow/python/LambdaConfig.py` with config and WebSocket reads inside a lambda. The focused Phase 1–3 test confirms persisted config and event edges retain the closure owner and source column. Python extractor revision advances from 45 to 46.

Python callable-owner follow-up: the shared lambda fixture now also checks WebSocket events after indexing. Default expressions remain attached to the enclosing function that evaluates them, while lambda-body reads use closure ownership. Python revision remains 46.

## 2026-10-14 C# event declaration contract

C# extractor revision advances from 33 to 34 after removing the invalid emission edge from event declarations. The parser regression and C# indexer tests pass.

## 2026-10-14 Shared reference candidate ownership

The Go same-line reference regression also covered speculative callback and value-reference candidates. Shared collectors now accept an AST owner resolver and preserve source nodes; Go, Java, and Python pass language-specific callable resolution. Extractor revisions advance to Go=54, Java=32, Python=47. Focused Go Phase 1–3 indexing and vet pass.

## 2026-10-14 Kotlin anonymous callable ownership

Added `AnonymousFunction.kt` with two same-line anonymous functions. Parser and Phase 1–3 index tests confirm that each call and field-read edge is owned by a distinct closure. Kotlin extractor revision advances from 15 to 16.

## 2026-10-15 Full workspace acceptance for callable-owner audit

The full non-short workspace script passed after updating the Java FullValueFlow integration assertion to require at least one successful candidate and extending Kotlin contract expectations for the added same-line Spring and Ktor routes. The tests now verify each persisted contract ID and source line. The complete script passed parser, semantic, codeindex, and mgsast tests and vet, workspace compile regression, static checks, and all language coverage gates.

## 2026-10-15 JavaScript and TypeScript loop-local flow scope

`vulndemo/others/nested-loop-flow` reproduces lexical binding leakage through nested loop blocks in both JavaScript and TypeScript. The Phase 1-3 integration regression confirms that `arg_of` sources at the inner call, post-loop call, and post-loop shadowed-parameter call persist with the correct local/parameter identities. JavaScript and TypeScript extractor revisions advance to 11 and 98. The focused indexer integration test and full `go test ./... -count=1` and `go vet ./...` for codeindex pass.
## 2026-10-16 Constructor callsite identity

`vulndemo/others/typescript-render-flow/ConstructorSites.ts` reproduced that same-line constructor calls with the same target and arity were collapsed before resolution. Unresolved and resolved callsite identity now includes `SourceCol` across languages, rather than only Java. Replacing a constructor call with an `instantiates` edge preserves `SourceCol` and `ArgCount`. Resolver unit tests and the Phase 1–3 TypeScript integration test pass; the latter confirms distinct persisted columns and arities. `ResolverRuleRevision` advances to 26. Full workspace acceptance after this change passed on 2026-10-16. The dynamic-dispatch baseline also records the additional distinct same-line DVWA callsite (15 edges, 13 unknown keys, 15 boundaries); focused and full tests pass.

## 2026-10-16 Exact-column resolver callsite matching

When a resolver edge has a known source column, callsite matching now uses exact-column calls first and falls back to legacy zero-column calls only when no exact match exists. A regression confirms that a same-line zero-column call cannot steal `returns_to` ownership from the exact call, while legacy-only callsites still resolve through fallback. Constructor deduplication also requires matching argument arity, so same-line legacy callsites with different arities are not collapsed. Resolver unit tests pass; `ResolverRuleRevision` advances to 27 so cached resolved graphs are rebuilt under the corrected callsite selection rule.

## 2026-10-22 Builtin binding precedence and evidence

Builtin call eligibility is shared through `parser/langmeta/system.ResolveBuiltinCall`; the catalog remains independent of graph storage. The main resolver and final builtin pass enforce member/global shape, qualifier and shadow/candidate constraints. Scoped source declarations are considered before catalog fallback, and parser-materialized builtin calls are reconsidered for later cross-file declarations without overriding compiler-grade bindings. Actual members precede wildcard builtin extensions. Exact decisions clear obsolete synthetic edge markers while preserving declaration provenance on nodes. Kotlin unnamed-namespace incremental dependencies use an existing explicit UnitID when PkgName is empty, preserving scope/project/language isolation. ParserContractRevision is 25 and ResolverRuleRevision is 29; older indexes require rebuilding through the existing contract gate. No database migration is introduced. Reusable regressions reside in `vulndemo/others/builtin-binding`.

## 2026-10-17 Return-edge callsite identity

`returns_to` materialization now matches resolved calls by exact source column, with zero-column legacy calls as the only fallback. Calls at other known columns are never substituted, and ambiguous candidates remain unresolved. Regression coverage verifies two same-line same-name calls independently in memory and SQLite, plus legacy fallback and ambiguity behavior. `ResolverRuleRevision` advances from 27 to 28 so persisted resolved graphs are rebuilt under the corrected selection rule.
## 2026-10-23 Cross-language builtin binding regression

The existing calltarget package owns lexical builtin shadow decisions. Its dedicated builtin_shadowing.go separates this policy from catalog and imported-call orchestration to keep production files within the repository size limit; no package or dependency direction was added. Go local declarations respect source order, parameters occupy their callable scope, and import aliases occupy their file scope. Python locals shadow throughout the callable; JS/TS parameters prevent fallback to the builtin catalog. Scope checks use existing owner edges and import bindings rather than scanning unrelated functions.

Source candidate filtering excludes materialized builtin nodes from retained source candidates, while the shared candidate pipeline still records their rejected arity/type diagnostics. Catalog nodes bypass source-container access policy during this diagnostic evaluation; the catalog remains the authority for confirming these nodes during repeated indexing. Full acceptance caught an overly early builtin exclusion that discarded Kotlin's required arity-conflict evidence. The implementation was corrected and both cache-hit/cache-miss diagnostic tests were added without weakening the existing boundary assertions. Materialized builtin declarations carry complete unrestricted access facts, preventing persisted unknown access state from turning a valid builtin into an indeterminate source candidate on reindex. Resolver revision advances to 34; parser contract 32 and Go/Kotlin extractors 55/17 cover extraction changes.

The 25-case matrix checks exact canonical targets, origin, state, candidate identities, Go arity exclusions and one authoritative callsite edge across Memory/SQLite full and incremental indexing. Core semantic gates remain enabled in short mode. Separate repeated-resolution tests protect both lsp_resolved and lsp_dispatch source/builtin decisions from weaker lexical/catalog evidence.

Review added real declaration-edit lifecycle tests beyond unchanged-file reindexing. Go arity conflicts and unique matches, and Kotlin ambiguous and unique overload sets, alternate through edit/restore/edit stages on both backends. Each incremental result is compared with a newly built full graph, including candidate supports and exclusion diagnostics. Reusable fixture files are copied to test temporary directories before mutation.

Final complete workspace acceptance passes: 408 test packages (parser 87, semantic 25, codeindex 109, mgsast 187), vet on all four modules, 12 parser-package coverage gates above 90%, and the static/diagnostic gates. The corrected full rerun takes 750.00 seconds with count=1 and no short flag; it reuses the already passed frontend build and workspace compile regression. Frontend tests pass 38 files/257 cases. Relevant parser race tests and corrected core short/race gates pass. Combined full indexer/calltarget tests cover 84.1% of calltarget statements, including 100% of the lexical-shadow and candidate-filter functions. The acceptance record in TODO documents the initial diagnostic-loss regression and its correction.

Kotlin extension calls with incomplete container visibility remain unresolved with their source candidate; unknown receivers retain the existing conservative boundary. JS/TS local/hoisted functions retain AST-inferred targets with unspecified resolution state; the matrix does not promote temporal-dead-zone calls to confirmed calls. These tests establish the current static evidence boundary, without claiming full compiler scope analysis for nested blocks or initializer execution.
## 2026-10-24 Remaining real-project baselines and lifecycle evaluation

Source-position truth now covers all eight psr-log production calls, 34 TinyCThread calls and 32 TinyXML2 calls. The existing evaluator accepts both function and method declarations, explicitly reports missing target declarations, and continues to flag any mismatched confirmed target. Per-language gates bound known gaps and require retained candidate sets to contain the source-reviewed identity. Missing declarations are never counted as correct candidates.

The fixed-seed textual sample is independent of graph output, excludes directed truth lines and records non-call draws without replacement. It covers a limited source-file/member-call stratum, not project-wide random accuracy. Existing lexical lifecycle fixtures remain the authority for edit/delete/restore and forbidden-target checks. A real-project integration test adds Memory/SQLite initial builds, repeated resolution, unchanged-file reindex, reopen, exact reviewed target/candidate identity parity and cost measurements. Go heap sampling is distinguished from OS process working-set peaks and native allocations.

Parser contract 48 and PHP/C/C++ extractor revisions invalidate prior facts; stale contract regression coverage is added. No storage migration, dependency-type implementation, new production package or duplicate declaration-selection rule is introduced.

## 2026-10-25 C# enclosing owners and reduced extension calls

The calltarget adapter follows explicit method membership and nested type defines edges. Private access across partial declarations requires matching scope, project, namespace unit, qualified type name and explicit nongeneric partial markers; same-spelled siblings, unrelated namespaces and ownership cycles do not grant access. Other callable boundaries still use the shared policy. Extension candidate arity and argument-type alignment exclude the implicit receiver only for reduced member-call syntax, preserving static invocation and source arities. Proven primitive receiver conflicts are rejected; incomplete lexical evidence still prevents unique confirmation.

An unknown receiver retains both ordinary and reduced invocation arity possibilities, without guessing positional type alignment. Only a selected parameter, local variable or field proves reduced syntax; selected type/import bindings keep the static form. C++ annotation recovery keeps preprocessor conditions and include directives verbatim. Restored header members expand the candidate pool; the measured whole-graph truncation count is disclosed separately rather than interpreted as confirmed resolution or complete recall.

Dapper's three reviewed unknown calls now retain their exact independently frozen target candidates. TinyXML2 recovers all fifteen previously missing target declarations; thirty of thirty-two sites contain the frozen identity. The two SetStr calls retain header-declaration candidates but still lack the frozen implementation identity because cross-declaration default-argument merging is deferred. Tests list those two positions explicitly and do not relabel a header as the reviewed implementation. No source truth or upstream snapshot is changed. Parser contract 49, C++ 24, C# 38 and resolver rule 48 invalidate prior graph/cache identities.

## 2026-10-25 C++ declaration and definition candidates

The C++ calltarget adapter associates one explicit supported member declaration with one definition under identical scope/project/workspace/repository, full owner and strict signature facts. Both source nodes remain intact. Exact earlier inclusion of the declaring unit is shared with existing C++ visibility checks. Call-visible defaults adapt candidate arity only; original declaration/definition arities are never overwritten. Multiple declarations or bodies, unsupported shapes and absent/later includes do not grant equivalence.

Incomplete lexical snapshots may retain a candidate through a directly included explicit AST declaration, but shared callable policy remains indeterminate and cannot uniquely confirm it. Out-of-line member access uses the exact included class to reconcile file-unit owner identities, without weakening unrelated private access. The first supported equivalence domain deliberately excludes custom/alias/template types and complex return declarators. There is no second resolver or new production package. Parser 50, C++ 25 and resolver 49 invalidate old analysis identities; other language revisions are unchanged.

The frozen TinyXML2 baseline initially had 104 overflows, all with unknown lexical lookup and 12–16 candidates. Supported declaration/body consolidation reduced this to 24 without raising the budget: Visit 4, Accept 14, ShallowClone 2 and ShallowEqual 4 remain. All 32 reviewed implementation identities are now reachable, including both SetStr default-argument calls. Unknown lookup is not replaced by guessed receiver selection. Complete workspace validation passed all 425 test packages, vet, build, architecture and actual language coverage gates in 2,030.17 seconds; C++ coverage is 1874/2076. Evidence and remaining boundaries are recorded in [the completed plan](TODO/[已实施]Cpp声明定义关联与候选截断治理方案.md).
# Source operation query contract v5 (2026-10-27)

- `SourceOperations` reads at most 4,000 lines using the existing inventory-confined file service, then delegates syntax range extraction to the registered parser. It does not open another graph or create a flow proof.
- Query names and syntax availability/budget gap codes are defined once in `tools/toolscontract` and reused at the mgsast boundary.
- Query contract version is `codeindex-query-v5`; Rule preparation uses its own version to invalidate stale prepared evidence.

## Session syntax-query lifecycle (2026-10-27)

- Query contract v6 exposes explicit operation-budget gaps. SourceOperations retains one parser registry per query service and serializes its use; CloseSourceOperations releases it independently of graph-store ownership.
- mgsast closes syntax resources for both injected shared readers and owned SQLite stores. No verifier-specific graph connection is opened.
- DefaultSymbolEdgeLimit is owned by toolscontract and reused by the query service and exact callable-target adapter. A result at the bound is conservatively treated as truncated, not globally unique.

- Follow-up: SourceOperationRuntime separates parser-resource lifetime from temporary graph-reader Service lifetime. Sharing the runtime never retains the graph reader beyond its read session. Registry ownership belongs to the Session adapter.


## 2026-10-28: Scope-owned SQLite index freshness (schema 15)

- Folded the seven freshness fields into `code_scopes` and removed the physical `repo_index_state` table. Scope identity remains authoritative; public `RepoIndexState` interfaces and the Memory representation are unchanged. No new package or external dependency is introduced.
- A CHECK constraint requires freshness fields to be either all NULL or all non-NULL. NULL represents absent/invalidated state; explicit zero timestamps, zero counts and empty snapshots retain their previous write semantics. Analysis-contract validation still rejects stale/empty snapshots on read and ignores registered scopes without freshness.
- Writes update the registered scope rather than replacing its row. Direct writes and Shadow metadata now share one context-aware transaction helper. File invalidation clears freshness without removing scope registration. Repository eviction clears freshness even for scopes retained by user-configured import bindings.
- Schema version advances from 14 to 15. Existing databases require rebuilding; no migration or compatibility branch is provided. This is only the scope-state consolidation portion of the broader SQLite storage-reduction plan; constant-value pipelines, unrelated indexes and route deduplication remain outside this change.
- Validation: SQLite and Memory conformance/parity suites passed with race enabled (SQLite package 46.633 seconds); targeted `go vet` passed. Added regression coverage for absent and zero-valued state, scope re-registration, repeated invalidation/restoration, reopen persistence, retained user-binding scopes, partial-state rejection and read-only contract checks with unindexed scopes. Core correctness tests remain enabled without short-mode skipping.
- The targeted indexer stale-contract rebuild test passed (0.783 seconds). An additional race regression verifies that aborting Shadow publication restores the complete previous freshness state (1.382 seconds). Test JSON logs are stored under the system temporary directory with the `mgcodesec-scope-state-` prefix. The full workspace suite was not run for this SQLite-only consolidation.


## 2026-10-28: Remaining SQLite reduction items (schema 16)

- Removed `code_scopes_by_repository` and `import_bindings_by_file`: the existing unique scope key and WITHOUT ROWID import primary key provide their complete access paths. EXPLAIN regression tests verify indexed lookup and ordering without a temporary sort.
- Removed edges AUTOINCREMENT after auditing all integer edge-ID consumers: IDs stay inside SQLite candidate joins and triggers, while public edges use logical endpoint identities. A row-ID reuse regression verifies old candidate rows are deleted before a new edge reuses the number; `sqlite_sequence` is absent.
- Dropped constant_values workspace_id/repo_prefix columns. Public snapshots reconstruct those dimensions by joining code_scopes; writes, Shadow imports, scope validation, eviction and schema contracts use the narrower physical representation. The public DTO and Memory representation are preserved.
- Crashpool response, public Result, worker, pool and indexer reconstruction now preserve ConstValues and ImportBindingFacts. A real subprocess test compares both complete fact collections with direct Go extraction.
- Import candidates are copied, trimmed, emptied and deduplicated in stable order at write boundaries. Memory and SQLite expose non-nil empty arrays. SQLite CHECK rejects non-array JSON; readers reject corrupt `null` values. Shadow expectations now reflect the explicit array contract.
- Shared parser/graphrelations route identities include scope, project, language, canonical path, file and line; HTTP methods remain distinct. Resolver contract publication coalesces duplicate route events, retains stronger provider/contract facts, unions complementary metadata and emits the shared metadata-conflict diagnostic. Node references and framework binding metadata are rewritten together with edge endpoints through ReindexEdgesContext. Query defense and RouteMap lookup use the same registration identity. Missing source positions are not guessed. The common pass serves single-repo, multi-repo and incremental resolution under the existing coordinator.
- Added a read-only SQLite storage API and `cmd/codeindex-storage`: logical pages, free pages, exact table counts, named/automatic index allocation, optional dbstat, input-contract provenance and optional representative read plans/P50/P95. It neither checkpoints nor vacuums. Repeated query timing uses minimum 2-ms batches to amortize coarse Windows clock resolution; first-read time is reported separately and is not described as an OS-cold measurement. New code stays in existing storage/contract/graph-relation packages; the command is only a composition entry point, with no new business layer or dependency.
- Schema advances to 16 and ResolverRuleRevision to 51; old indices require rebuilding without migration or compatibility handling.
- Rebuilt go-sec-code to a temporary output: 486 nodes, 1024 edges, 92 import bindings, 23 route events, zero constant values, no duplicate same-site/method route events, and integrity_check=ok. The original current fixture already has 23 routes, so the historical 23-duplicate-groups observation is not a current baseline and no route-size saving is claimed. On equally vacuumed copies containing identical facts, recreating only the two redundant indexes costs 16384 bytes (3604480 versus 3588096 bytes). The untouched rebuilt file is 3883008 bytes; compaction differences must not be attributed to index removal.
- Validation evidence is saved outside the repository under the temporary `mgcodesec-shrink-` prefix: normal and race JSON suites, the complete indexer run, corrected Shadow expectation rerun, space/provenance reports and benchmark query plans. The initial complete indexer run had one nil-versus-empty expectation failure; its targeted corrected rerun passed. Full final integration coverage validation is recorded below after completion. No generated databases or binaries are committed.

- A second complete go-sec-code rebuild with identical input/configuration produced exactly equal sorted node, logical-edge, import-binding, constant-sidecar and file-mtime rows (486/1024/92/0/24). The storage command's same-transaction provenance and read-plan output are included in the temporary JSON reports. The graph edge-read architecture gate, targeted vet and diff checks passed.

- Final complete integration rerun passed all four selected packages (SQLite, indexer, queryserv and resolver/contracts), including the corrected Shadow test; indexer test execution was 378.570 seconds (617.124 seconds including final process/output cleanup). All targeted race suites, targeted vet, architecture and whitespace checks passed. The full four-module workspace/frontend gate was not run.
- Coverage limitation is explicit: new SQLite statistics/benchmark files cover 130/154 statements (84.4%); the entire SQLite package covers 2462/3369 statements (73.1%) after merging integration coverage. That package-wide result remains below the repository's 80% requirement and is not claimed as a passed coverage gate. Resolver/contracts standalone race coverage is 86.8%; parser crashpool 82.2%; graphrelations 91.0%.

## 2026-10-28：存储缩减收口与原子写入

- 新增 `graph_store.GraphRewrite` 和版本冲突契约。路由归并在一个 SQLite 事务内更新节点、替换边和删除旧节点；内存后端复用隔离快照与条件发布。归并最多重算三次，失败或提交前取消不改变已发布图及其版本，成功提交后不再返回事后取消错误。更新只能覆盖原作用域中已存在的节点。
- 事务边更新与节点删除均复用既有实现，删除无调用方的旧重建代码和预编译语句。图版本在对应写锁内推进；内存节点批量写入、Scope 注册和常量侧车也参与版本检测。内存 ImportBinding 写入调用内部 Scope 注册入口，避免快照锁递归读取在有等待写者时死锁。
- 内存读取会话使用独立快照，SQLite 会话在读取版本时建立数据库快照。补齐数据流契约增强的显式节点写回，并修复内存后端对脱离存储指针的边属性与来源更新，保持两个后端的写入语义一致。测试从存储读取结果，不依赖输入指针的副作用。
- 所有路由身份消费者共用方法、路径和位置规则，包括嵌套契约元数据。未知方法不并入已知方法；同一行以列号或明确 authoritative 注册身份区分，证据不足时保留原节点。元数据只改写声明的节点引用字段和类型化候选证据，保留描述、诊断原因和其他文本。
- 常量新增按 Scope＋文件原子替换入口；空集合清除旧值。批量、替换和 Shadow 写入共用节点归属、文件、类型和重复冲突校验。`KindEnumMember` 也属于合法常量类别，保留 Go 枚举字面量语义。禁用常量时同步移除侧车事实；组合入口拒绝缺少替换能力的后端。完整性审计检查孤儿常量、错误类型和文件/Scope 错配。
- 普通只读 SQLite 使用 `mode=ro`，读取当前 WAL 中的已提交数据。逻辑快照时间与文件大小采样时间分开记录。新增六类流水线基准和至少五次采样的 10% 持续退化检查，保存输入/源码摘要、配置、环境、分配量和包级进程峰值内存观测；不把数据库体积当作运行时内存。基准复用 `vulndemo/others/go-sec-code`，不新增业务包或测试 fixture 副本。
- Schema 保持 16；ParserContractRevision、ResolverRuleRevision 为 52，Go 提取规则修订为 60。没有迁移或旧数据兼容分支。上述改动归属现有存储、图契约、路由及解析职责，未增加分层依赖。
- 本轮相关测试覆盖 SQLite 原子写入各阶段失败、64 个取消检查点、版本冲突重试、读取会话、常量替换、真实子进程事实传输和同一行路由；相关包普通及 race 回归结果保存在系统临时目录 `shrink-*` 文件中。SQLite 单包覆盖率已达到 80%；项目级门禁结果在后续验收记录补充。
- 首轮项目级测试发现导入查询的三处旧 `nil` 候选数组期望，以及组合关系未解析诊断依赖内存指针副作用的问题。前者按 `[]` 契约更新测试数据；后者在 Resolver 主循环中统一记录目标未解析成功时发生的属性变化，不改变“已解析”计数，沿原有批量属性提交路径显式持久化。Memory/SQLite 组合关系回归及相关 Resolver race 复测通过。WebUI 真实 HTTP 集成测试同步使用含真实列号的路由 ID，未削弱节点或路径断言。
- 最新源码的两次同配置完整样例重建，其节点、逻辑边、导入绑定、常量和文件时间戳事实逐字段一致（486/1024/92/0/24）。重新生成的主库为 3,919,872 bytes；相同 VACUUM 条件下的副本为 3,575,808 bytes，恢复两个重复索引后的副本为 3,592,192 bytes，净差仍为 16,384 bytes。页分布波动不归因为表/索引缩减收益。

- 最终项目级验收通过：前端安装/构建、四模块编译回归、完整 Go 测试与 vet、架构及诊断契约门禁、各语言覆盖率门禁均通过。完整 Go 门禁复跑耗时 1,940.57 秒，复用此前已通过且代码未变的前端/编译阶段；SQLite 独立覆盖率为 80.1%。先定向回归，再执行项目级测试。
- 全量样例测试会在源目录生成被 Git 忽略的数据库文件。性能工具与基准输入复制统一使用 Git 源文件清单，排除这些产物，避免摘要漂移和输入污染；生成产物保留原处。
- 性能比较严格拒绝了与旧报告不同的输入摘要；新清单下重新建立六场景、每场景五次的基线。旧报告不修改摘要以强行比较，本轮不声称相对历史版本无性能退化。大型工作区历史对照仍待建立，因此总体方案文档保留部分实施状态。
- 最终独立性能采样成功退出，报告位于系统临时目录 `shrink-performance-final.json`。五次采样中位数：完整索引 2,044.6 ms、Resolver 2,012.2 ms、增量 1,900.6 ms、删除 1,797.2 ms、双仓库 10,829.4 ms、200 组路由归并 100.5 ms。最终四个仓库的差异格式检查通过。
## 2026-10-29 逐语言槽位契约续实施

- Parser 55 与 Query v9 增加 ParameterSourceName；查询映射与 JSON 重放保留规范化符号名及原始参数标识符的区别。接收者调用约定仍由现有调用边及 DataflowFact 传递，不增加图查询入口。
- 各语言 extractor revision 已同步更新；源码 receiver 的独立类别与调用元数修订参与既有版本身份。Rust 与 Go/Python 统一使用独立接收者和普通参数序号；无法唯一绑定的类型、展开或分派仍拒绝确定匹配。
- 路由 backend parity 回归同步独立 receiver 参数契约，保留普通参数原序号；遮蔽装饰器反例必须留下 synthetic unresolved 实参关系，不能把首实参确证为 owner。断言同时覆盖 memory/SQLite 及三种流水线模式。

## 2026-10-29 Python 固定序列投影缺口身份

- Python extractor revision 从 57 升至 58，使旧索引不会复用缺少目标级星号解构 gap 的事实。既有 `SourceOperations` DTO 传递 `BindingGapFacts`，没有新增查询入口或数据库字段。
- `TestExtendedSlotRevisionRejectsPriorGraph` 的 Python 旧 revision 用例通过；Memory/SQLite 真实证据查询验证 gap 目标及固定嵌套投影。

## 2026-11-01 Scoped syntax queries and explicit runtime ownership

- Extend the existing SourceOperations request with an optional complete source-line range. Scoped requests read unchanged full-file bytes through fileops under its existing 4 MiB ceiling, parse the complete file and return only operations inside the requested range. This preserves absolute byte offsets and callable ownership for functions beyond the legacy 4000-line whole-file paging bound. It does not parse fabricated fragments or salvage facts from a file with parse errors. Unscoped requests retain their previous source budget; invalid ranges remain explicit gaps.
- Add fileops.ReadSource as the single confined raw-byte read boundary, sharing size checks with line reads. Source roots, inventory restrictions and cancellation remain enforced. No parser, graph traversal, database field or new production package is introduced.
- Service now keeps its parser runtime private. NewServiceWithSyntaxRuntime explicitly borrows the Session-owned runtime; a borrowed service's CloseSourceOperations does not release it. Standalone services retain ownership, and Session Close remains authoritative and idempotent. SourceOperations checks cancellation after locking and after parsing, so cancellation never returns accepted partial facts.
- Query contract v17 invalidates older consumer caches. Tests cover late CRLF functions, absolute offsets/owner identity, invalid ranges, whole-file parse errors, confinement, size limits, cancellation, borrowed closure and repeated owner closure. Existing JS/TS receiver tests now derive byte offsets from the actual fixture newline bytes while preserving exact line/column and source-slice assertions; their LF-only offsets were stale on CRLF checkouts.
- Targeted normal and race source-query regressions passed; no full-workspace regression or model request was performed. The mgsast closure record lists the complete executed scope and retained limitations.
# 2026-11-01 Route participant metadata (in progress)

- Synthesis retains parser-owned route participant facts when constructing HTTP contracts; conflicting sequences are discarded with an explicit conflict state. QueryRoutes projects the partial sequence and unknown/conflict states, including SQLite-decoded metadata. The sequence must not be interpreted as a resolved or complete middleware execution chain. JavaScript extractor revision is 25 and the query contract is v21. Real parser-to-query Memory/SQLite checks pass for the existing Express fixture; other frameworks and the full acceptance matrix remain open.

## Route participant conflict retention and acceptance (2026-11-01)

- Supersedes the initial conflict-discard behavior above: incompatible observations are preserved as separate `participant_alternatives`, with a sticky conflict state and query diagnostic. Typed and persisted representations are normalized by the parser-owned decoder before comparison. Neither conflicting sequence is selected as authoritative.
- QueryRoutes remains the only audit route query. Its v21 DTO carries registration candidates, property/source locations, unknown/partial/conflict state and alternative observations. Existing middleware node lookup remains a candidate mechanism rather than execution evidence.
- Global parser revision 65 plus Go/JavaScript/TypeScript revisions 70/25/110 invalidate affected analysis caches. No database migration or old-index compatibility is introduced.
- Production parser → indexer → Memory/SQLite → QueryRoutes → audit snapshot regression covers nine route languages and the existing framework matrix via shared vulndemo fixtures. C/C++ have no corresponding route extractor. Local hook syntax is exact where supported; other lifecycle propagation remains explicitly unproven.
- Unify route metadata lookup for events and nested contract projections. The C# endpoint-filter E2E exposed middleware source loss on synthesized contracts; participant, middleware, method and parameter projections now use the same metadata boundary. Both stores preserve the named filter and its exact source location.
- Named local middleware hooks, including conflicting alternatives, supply frozen-inventory source candidates. Candidate lookup enforces the query scope and defaults workspace/project/repository identity to the owning route, preventing same-name declarations in unrelated graphs from entering audit context. No candidate match establishes execution.

## Route participant acceptance closure (2026-11-01)

- The full workspace driver passed, including complete CodeIndex tests and vet (1564.09 seconds), architecture boundaries and all-module compilation. New conflict-merge/alternative-retention functions have 100% coverage; participant query and metadata functions have 83.3%–100% coverage. Shared Memory/SQLite acceptance covers 28 paths across nine route languages. No new module dependencies or database migration were introduced.
# 路由生命周期：增量派生状态所有权

- 全局注册按完整 workspace/project/repo/language/framework 边界保留；部署应用归属未证明时明确输出 `global_registration_scope_unknown`，包括没有 router 元数据的 Java/C# 路由。绝不基于全局注册候选驳回漏洞。
- 适用性只做可复核的只读投影：同接收者 Express 字面路径不匹配、Gin 发生于该路由之后的 Use 可标注 excluded；跨文件/不同接收者/模式路径及其他框架时序保持 unknown。原始参与者仍全部保留，Middleware 展示不提升已排除候选。
- 本轮公共图契约 67、解析规则 Go71/JS27/TS112/Python59/Java41/C#47/Kotlin27/PHP45/Rust52，import semantics10，resolver55，query-v23；旧索引要求重建，无迁移。

- Go/Kotlin 包级声明聚合上移至 parser/modelutils/lexical 的 `Package`，调用解析与路由引用投影共用，前者不再保留第二套聚合规则。查询包新增 `route_reference_package.go` 只将已选声明投影为唯一源码节点，外层仍校验完整 CodeScope、语言、目录、包名和冻结文件集合。缺失库存使包级回退保持未知；局部遮蔽优先。

- `resolver/contracts/router_context_metadata.go` 只负责路由组合元数据的原始/派生边界，不新增解析或存储业务包；既有 contracts 包职责保持收敛。
- 原始诊断与参与者完整性状态保存在 `MetaRouterSourceMetadata`。每次组合先恢复原始值，再按当前图事实计算；删除挂载或注册不能保留上次组合诊断。Event 投影先清理受管理键再复制，确保缺席表示删除。
- 原始文件重新索引会生成新元数据；不对旧图执行迁移。冲突备选仍由生产源的合并入口管理，不能仅因删除父挂载抹掉真实的解析器冲突。

- 本轮包规模复核：queryserv 25 个、contracts 11 个生产文件，均无超过 500 行的文件。queryserv 保持既有只读查询投影职责；包级聚合和重导出遍历分别由 lexical.Package 与 graphquery/importbinding 统一提供，新增文件不持有另一套身份解析规则。超过约 20 文件的预警已评审，不按文件数量拆出无独立生命周期的小包。
- 增补无本地 router 标识的全局注册删除回归，并保留另一个 workspace 的同名全局事实，验证清除旧参与者/诊断后不会跨 workspace 重新污染；Memory/SQLite 均通过。
- 七语言生产链路回归发现旧 `routeMiddlewareNodes` 名字候选投影仍可能重新带入 excluded 目标。统一在最终 bound middleware 投影中按目标身份检查所有参与者和冲突备选：只有全部已绑定观察均 excluded 才清除旧候选；存在未知观察、绑定不明或纯旧元数据时继续保留。原始参与者不删除，不将候选视为安全控制。
## 2026-11-02 FullValueFlow source baseline

### Subsequent implementation (in progress)

- The following W01 paragraphs describe the immutable historical baseline. Current implementation adds parser-owned operation/location metadata and bounded reaching definitions. Identity scope conversion now rewrites binding references on nodes, edges and compact facts together. Parser/Go/resolver revisions advance to 68/72/56.
- Parameter materialization retains the resolved callee identity before retargeting arguments to parameter nodes. Query call frames use that identity, preserve internal return slots and admit actual intraprocedural return flow during reverse traversal. Separate invocations and unrelated argument slots remain isolated.
- Location arguments reuse `modelutils/valueflow.State` to replay source-ordered writes before each call, including constant overwrites. Only real external-parameter read evidence receives these bindings; an internal overwrite cannot be bypassed. These bindings remain candidates. Budget exhaustion fails explicitly instead of silently publishing a complete result; richer completeness reporting remains unfinished.
- Query paths expose value proof separately from relation state. Tools and graphprov reuse basetypes proof constants; tool classification recognizes explicit proof uncertainty. Endpoint-binding requirements remain separate and are not removed.
- Current shared source matrix has 32 cases and 256 base/full/backend/direction observations. Completed location and call behaviors have explicit assertions. Unknown-key, conditional and async paths must remain candidate. A real file SQLite close/reopen test compares all nodes/edges and persisted analysis identity, then reruns source gates; process-local ProjectionRevision is intentionally excluded from persistence identity equality.
- Go synchronous literal/function-value calls and actual channel messages now have source-backed paths. This does not close callback/async support across all promised syntax or languages. Final workspace, coverage and resource gates remain pending.

- Added an observational source baseline in indexer tests using the shared vulndemo/others/full-value-flow/go fixture. It uses production indexing and FlowTaint traversal with fixed real parameter/local endpoints, scope, budget and revision, independently for base/full, Memory/SQLite and forward/reverse queries. Twenty-four scenarios produce 192 records; five warm repetitions per record check stable full-edge path signatures. Target labels remain independent and are not asserted as current successful behavior. No production logic or analysis revision changed.
- Distinct instances currently connect through a shared field declaration; static distinct keys and indices also connect through coarse container candidate edges. Cross-call return, range, callbacks and channels retain missing paths. Resolved relation state is not a verified value-flow proof. Baseline logs preserve these defects rather than weakening traversal guards or silently treating no_path as complete analysis.
- SQLite here is the real engine with an in-memory database, not a persistence/reopen or disk-size acceptance. W02 must freeze contracts and scale/resource thresholds before production changes. Existing parameter/return/slot tests and the explicitly enabled HTTP go-sec-code graph regression passed; engine scanning effectiveness remains excluded by user request. See ../TODO/FullValueFlow基线记录-20261102.md.
## 2026-11-02 Conditional object identities and resolver policy

- Phase3 replays parser-owned bounded object components preceding the actual call. It preserves candidate proof and exact member/key separation instead of losing the old object at a conditional reference assignment. Six native language fixtures passed 120 new bidirectional Memory/SQLite observations as part of the 948-observation language baseline.
- Configured local abstraction limits now reach both parameter materialization passes. Single-repo resolution uses the actual parser options; multi-repo resolution reads the actual caller node's workspace/repo fields and selects that repository's policy. Serialized IDs intentionally do not carry the entire workspace/repo tuple, so decoding those fields from the ID was rejected by an isolation regression. Unknown caller configurations and invalid limits are explicit errors; a larger default is not substituted.
- Native FullValueFlow candidate selection can traverse configured dependency depth using existing relation/scoring/scope rules. Cycles visit owners once; repeated evidence edges share one request-wide budget and do not consume it again. Original endpoints remain seeds rather than consuming dependency candidate slots. Candidate-only adapters preserve actual truncation as a typed incomplete error. Upgrade/SQLite/WebUI package regression passed in `full-value-flow-dependency-consumers-v2.jsonl`; subsequent caller-limit changes are undergoing integrated regression.
- Parser contract 84 / resolver 65 / query contract v25. These are targeted improvements; remaining language adapters, exact library protocols, returned/captured callbacks, broader async mechanisms and full workspace acceptance are unfinished.
Full workspace v79 exposed a shared callback dispatch regression in pinned Rust and C++ projects: member receivers recorded as rust_recv or receiver_path were mistaken for callable parameters, dropping Error.context and StrPair.Reset. Callable parameter and initializer resolution now share lexicalValueInvocation, which checks explicit receiver, receiver type, receiver path and Rust receiver representations before selecting the value itself; exact Java receiver invocation protocols remain supported. Resolver revision 78 invalidates stale decisions. C# direct delegate invocations may use a method target without a receiver, so target kind alone never blocks value dispatch. Original independent truth thresholds remain unchanged; acceptance passed v88/v90 and complete CodeIndex tests/vet v91.

## 2026-11-02 Nested-reference regression

The Java nested-reference matrix now rejects query truncation and value_context_budget at the original limits, on memory/SQLite and forward/reverse queries. Production traversal is unchanged. The producer fix removes unbound call-result shortcuts; existing value_definition_missing evidence remains explicit and is not a complete-proof claim.

Go resolution monotonicity admits compiler-proven reads-to-references refinement only for local/parameter targets at the identical owner, target and source occurrence. The original reference signature remains in the set; field/global accesses and speculative or unconfirmed references cannot use this refinement. Directed mode-matrix and positive/negative refinement regressions passed v117.

## 2026-11-02 Diagnostic attribution

Final W16 acceptance passed: complete CodeIndex tests (100 tested packages), vet, traverse/flowquery race, real SQLite reopen, three isolated resource repetitions and three source-baseline repetitions. Frozen W02 budgets remain unchanged; warm Memory/SQLite p95 maxima are 1.003ms/8.045ms. Final source and raw evidence are archived in W16-definition-attribution.

Traversal completeness retains original producer diagnostics and anchors gaps at the actual omitted operation rather than every node observing a file code. Stable identity includes original diagnostic provenance. Flow normalization and tools preserve that same contract; malformed metadata is a query error. Unknown/unscoped losses remain conservative and found paths do not suppress them. Query contract v28 invalidates cached query evidence. Java native nested-reference acceptance now requires no gaps after proven initial values close the original unrelated producer loss, while conditional paths remain candidate proofs. No query budget or traversal expansion was increased.
## 2026-11-02 Conservative external call results

Package decision for the authorized 1–4 follow-up: resolver/dataflow/externalflow owns external content effects, model coverage and operation-specific diagnostic discharge. The parent remains the actual-call collector and orchestration boundary, supplying existing scope validation and caller limits. The child cannot import its parent; it consumes existing graph_store and parser contracts without adding a query engine. Output effects target source-anchored post-call operations, never shared declaration nodes.

The existing dataflow materializer adds opaque argument/receiver-to-result candidates only for FullValueFlow-admitted owners without a local target body. Exact owner, call site, occurrence, source position, complete scope and actual value nodes are required. Return slots remain distinct and each edge retains an opaque_value_flow diagnostic. This is a possible dependency, not an HTTP semantic summary or proof that response content equals the request URL. Caller state budgets remain unchanged; repeated pairs are deduplicated and selection order is deterministic. Base mode avoids scanning argument/result families when no call is eligible. Parser contract 101 and resolver revision 80 invalidate earlier indexes.

Native Go HTTP regression checks request-to-response-field-to-ReadAll candidate reachability in both query directions on memory/SQLite, unknown evidence retention, and independent invocation isolation. Output parameters, callback/async library semantics and precise multi-language HTTP models are still separate obligations; this first slice does not discharge them. W16 archives are unchanged.
# External content follow-up boundaries (2026-11-02)

## W20 conservative boundary decisions (2026-11-03)

Actual callable parameters are not treated as locally implemented bodies. Opaque result dependencies retain operation diagnostics while target-selection candidate metadata is removed from edges between real value IDs. Original return bindings preserve their callback context. Callback payload candidates use actual non-callback arguments and lexical receiver values; they never establish verified execution from registration.

Unknown receiver calls may carry dependencies from arguments of earlier calls on the same actual lexical receiver and owner. Distinct receiver identities and later calls are excluded, and existing per-owner admission limits still apply. Such history is an opaque state possibility, not a field definition or an exact library model. Exact content models continue to discharge only their declared slots.

The pipeline completes actual parameter/return binding, reruns the existing call resolver, then evaluates external and opaque effects. This lets returned local callables acquire their actual target before receiver history is considered. Source-backed resolved closures in the same scope are local bodies even when their module classification is absent. The public MaterializeParamsWithPolicy entry retains its combined behavior; the pipeline reuses the same binding and effect authorities with a resolution boundary between them. The Java repeated-call isolation regression remains a required acceptance case.

Native HTTP acceptance covers all eleven existing languages with Memory/SQLite, both query directions and reopen equality. Candidate paths must retain structured opaque diagnostics. libcurl callback registrations remain uncertain execution boundaries; the generic fallback does not claim that easy/multi execution occurred or that URL bytes equal response payload bytes. Exact fasthttp package response body models are separate from opaque configured Client/HostClient and mutable Do responses. No query filter was relaxed.

W20 final acceptance passed 105/25/112/204 tested packages across Parser/Semantic/CodeIndex/MGSAST, with the actual MGSAST engine-effect scan tests excluded. CodeIndex resource/source timing tests ran separately for three isolated repetitions. Shared complete-package coverage includes dataflow 87.40%, externalflow 82.89% and pipeline 80.73%; modified extractors meet 90%. Context cancellation leaves graph facts unchanged, and source-root fidelity has independent wrapper/prefix regressions. Commit/push remains a delivery plan, not an action performed by this work.

Resty follow-up (authorized tasks 1–3): externalflow selects third-party models only from resolved dependency calls with an exact package, receiver and signature. Independent whole returns cover only declared slots; receiver accessors preserve actual value dependencies, while Result/Error have signatures but no content model and retain opaque fallback. Generic field inputs require actual owned pre-call field-read nodes; missing, ambiguous or invalidated evidence cannot close fallback. Models remain in externalapi, with existing metaconfig validation and cache fingerprinting. Parser 105, Go extractor 88, import semantics 11, resolver 84, external API catalog 2 and third-party classification 2 invalidate previous indexes; query DTO v30 is unchanged.

- External content interpretation stays in resolver/dataflow/externalflow. Parent dataflow retains actual-call collection, authoritative scope, admission, async limits and capture binding.
- Written-prefix outputs retain explicit interval uncertainty and length-slot identity; a model may discharge only the operation it covers. Receiver content is selected from actual invocation metadata rather than name matching.
- Partial effects retain generic prior-content alternatives. Model metadata, candidate proof, extent and length-slot identity cross EdgeInfo.meta and MGSAST consumers through existing deep-copy helpers; query contract v30 invalidates earlier projections. HTTP request inputs remain distinct from independent response content.
- Final identity: resolver 83, parser 104, Go extractor 87, catalog 10, query v30. Same-source complete package and native consumer coverage includes every production file; final workspace/race gates are recorded in W17 rather than inferred from local coverage.
# Callback parameter completeness (2026-11-04)

An opaque callback parameter with no usable position now records `value_definition_missing` at the original registration on the caller, parameter and actual invocation inputs and results. No argument slot or candidate edge is invented. Resolver revision 108 invalidates graphs without this diagnostic; unknown-position callbacks remain incomplete, not proven safe.

Flow-taint traversal no longer treats a local value returned to its callable as execution of an unrelated call in that callable. The rejected unproven transition retains a `value_definition_missing` gap instead of silently asserting completeness. Callable-valued inputs and unknown identities are unchanged. Axios registration-order and independent-client isolation, ten-language source paths and bounded callback regressions pass; full integration validation remains in progress. Query contract v31 reflects the changed result semantics.

Deferred callback receiver effects now use the caller's existing loop-depth metadata before excluding earlier source positions. A loop or unknown loop metadata permits an earlier textual request to use a callback or alias from a previous iteration; missing position components also remain possible. This is a bounded opaque candidate with its original diagnostic, not proof of callback execution. When the caller is known to have no loop, proven later registrations and aliases remain excluded. Resolver revision 111 invalidates graphs produced before this correction.

For a typed Java receiver, a private static method of a provably incompatible owner is not an active receiver candidate. Private static methods cannot be dynamically inherited; public static methods, instance methods and unknown owners remain candidates. This avoids a self-recursive candidate caused by a same-name wrapper while retaining unresolved external behavior and diagnostics. The existing receiver-ranking authority supplies the conflict decision.
- C++ 外部 receiver 方法仅在实际声明、完整限定类型、先前明确依赖头文件、无本地同名声明及目录签名均一致时绑定；不将未知会话配置提升为完整模型。CPR Session 的 `text` 是局部模型，未知配置到正文仍保留候选。

PHP extractor revision 65 invalidates graphs created before exact-location candidate summaries. A summary retains a graph path from all pre-call definitions to the candidate write; ambiguous aliases, multiple mutable arguments and truncated state remain uncompressed. This changes no PHP option or HTTP content model.

PHP loop-carried opaque location dependencies are candidate-only. Regression checks include read-before-write across iterations, initially empty objects, all four loop forms, pre-loop reads and independent locations; the existing query filtering is unchanged.

PHP `ob_get_clean`, `ob_get_contents` and `ob_get_flush` results can carry callable-local possible output from actual calls, echo and print as opaque candidates. The cURL false-option captured-output regression and loop timing are exercised on both graph backends. This does not model buffering lifecycle or discharge option semantics.

PHP extractor revision 68 retains candidate-only variable bindings in dynamic scopes and snapshots prior unresolved output calls at each buffer read. Resolver revision 113 joins output ports at the same caller and occurrence after full scope validation; call markers also allow output through multiple cross-file wrappers, including calls within expressions. Resolved calls require the exact target; unresolved names are candidate evidence, while variable-function calls retain scope-valid output ports and dynamic static method names retain method ports, subject to the existing budget. These candidates may overapproximate. Other dynamic target forms and output-buffer lifecycle remain incomplete. Parser budget exhaustion records truncation; resolver admission exhaustion returns a budget error rather than silently dropping candidates.

Dynamic instance method dispatch with parser evidence also retains scope-valid method ports. Multiple ports and multiple later reads share an occurrence marker to avoid a Cartesian set of edges; one-to-one reads keep a direct path. Calls whose source positions coincide share the existing occurrence identity, so their candidates may merge. This compression does not prove execution or establish a query-time improvement.
PHP extractor revision 69 invalidates graphs created before the bounded cURL content-mode option-array facts. The revision regression rejects revision 68 metadata; the PHP Memory/SQLite bidirectional and reopen matrix passes with revision 69. Other option keys remain candidate-only, and this does not assert successful configuration or transfer.
## 2026-11-05 HTTP final acceptance (W22)

- The bounded PHP cURL content-mode facts are tied to extractor revision 69; revision 68 graphs are rejected. Only the documented literal, straight-line cases distinguish return from output. Dynamic configuration, handle escape and output-buffer lifetime remain candidate/incomplete.
- The locked HTTP observation suite reports 2,824 observations over 353 unique source/target pairs: all 242 positive pairs are reachable, 111 negative pairs have no prohibited flow, and the suite reports no mismatches or truncations. Candidate reachability is not an exact model hit.
- Three independent resource rounds passed the unchanged W02 index, query, SQLite-size, working-set and graph-size limits. The 16x direct-query p95 values are 4.5971, 5.1277 and 6.5678 ms; Memory/SQLite graph identities remain stable across rounds.
- Parser and CodeIndex resolver/query race suites and the targeted HTTP/FastHTTP indexer race cases pass. The full HTTP multi-language race combination exceeded its 20-minute test timeout in PHP Memory/reopen; the isolated PHP Memory/reopen case passed with a 20-minute limit in 609.281 seconds. No data race was reported. This limitation is recorded in the W22 acceptance evidence.

## 2026-11-06 Pair-scoped flow-query completeness

Flow-query projection attaches located gaps and potential boundaries to only the source-target pairs they can affect, matching unresolved boundary evidence to its source prefix and candidate target IDs. Pair-scoped truncation remains incomplete for those pairs; unscoped truncation still blocks negative conclusions globally. A confirmed path remains usable even when unrelated pairs have gaps, while negative pairs require complete pair-local evidence.

Query-scoped gaps stay in the result-level evidence and do not spread across a multi-pair matrix. When a query contains exactly one requested source-target pair, its query-scoped gap is attached to that sole pair because no alternative pair exists. Root and pair scopes require their declared endpoint bindings; unknown scopes require an exact source and target. This keeps pair state useful without discarding query-level completeness evidence.

## 2026-11-07 Public persisted catalogs and detached evidence

`QueryProjects`, `QueryImportBindings`, and `QueryImportBindingPage` expose persisted project boundaries and import declarations through the existing public query lease. A snapshot service retains its borrowed base reader separately from the overlay reader: index counts and declarations remain persisted facts, while their results carry the active snapshot identity. Overlay nodes cannot create indexed projects or inflate their counts. Unsupported capabilities, stale continuations, cancellation and reader failures remain errors.

Import grouping and ordering reuse the native `importbinding` implementation. Complete file pages use backend pushdown for a selected scope; the all-scope view still reads matching scope snapshots before grouping and paging, so this change does not claim bounded total scan work for that view. Cross-scope file ordering includes complete scope dimensions. The focused `queryprojection` package owns detached node, edge and import DTO projection; it performs no traversal, query compilation or backend ownership.

Memory/SQLite catalog parity, source ordering, detached fields and complete-file pages have dedicated tests. Project counts reject package filters rather than silently return an unrelated aggregate. No database migration or compatibility aliases were introduced.

## 2026-11-06 Identity-aware rule endpoint resolution

CodeIndex exposes a SeedResolver-backed endpoint contract with explicit exact, constrained-candidate, ambiguous, no-match, and incomplete states. The endpoint path enables text identity lookup without changing ordinary fuzzy symbol search, constrains results to the requested language, and adapts Go package-level and pointer-receiver names. Candidate identity evidence is carried to MGSAST so only exact or identity-constrained candidates proceed to path validation.

Known argument or return slot mismatches now exclude a path without emitting `slot_conflict`; missing slot metadata still emits the gap. Persisted value-flow diagnostics retain their parser source location and are projected with the traversed root and path prefix instead of being broadcast as query-wide gaps. Source-binding gaps remain available when the graph lacks the required binding evidence.

Opaque parser call-result placeholders bind to an exact resolved target only when caller, call site, occurrence, source position, return slot, and unresolved callee identity all match. An unresolved external method can bind only when the call has an exact import path, typed receiver, language, arity, owner scope, and matching placeholder identity at that same call site; its edge keeps `ResolutionUnresolved`, and no argument-to-return propagation is added. These links are persisted independently of conservative content-model admission, with an unresolved synthetic endpoint node when the typed API node is absent. Query traversal accepts a compatible unresolved argument endpoint only when its target identity and complete call-site facts match. Known mismatched return call sites are treated as unrelated edges, while creator bindings retain conflict diagnostics. Resolver revision 116 and query contract v35 invalidate earlier graph and query results.
# 2026-11-08 Query diagnostic merge complexity (regression in progress)

- The final collector increment passed the PHP Memory/SQLite initial/reopen regression: seven test events, 299.52 seconds package time. The isolated full-value-flow resource baseline passed three test events in 12.904 seconds without changing its 20 ms query threshold. The 1000/10000-gap microbenchmark measured approximately 1.07/11.35 ms over three iterations; this is limited local evidence, not a whole-project performance claim. A new complete module run remains required.

- The complete module run returned nonzero after 8474 passing test events. Besides the already captured 16-copy resource-baseline P95 failure, `indexer` timed out at 60 minutes in the PHP Memory HTTP query gate. A separate three-minute reproduction showed the active goroutine recomputing `ValueFlowDiagnosticIdentity` in the linear `appendQueryGap` scan; this was query CPU work, not a SQLite reader deadlock.
- Bulk diagnostic collection and traversal merging now use one ordered identity set. Identity remains exactly the previous diagnostic identity, code, scope, source/target, breakpoint, full prefix sequence, edge kind and boundary-edge identity. First-observed evidence and output order are preserved; no diagnostic, candidate, budget or fixture was removed. Prefixes use length encoding rather than an ambiguous delimiter.
- The existing `traverse` package owns this internal accumulator; no new public API or production package/file was added. It remains part of native query execution shared by all public callers. The package has 25 production files and therefore remains a responsibility-review warning under the repository guideline; this increment keeps the code in the existing query and completeness files (largest changed query file 413 lines).
- The initial full traverse regression passed 281 tests; the subsequent structural-call diagnostic merge uses the same accumulator and requires its follow-up regression. PHP Memory/SQLite, resource baseline and latest module-wide acceptance remain pending. No paid audit or model metric was recorded.
## 2026-11-08 Native publication ownership (implementation in progress)

The remaining Graphprov lifecycle is being migrated without moving its wide query facade. `tools/queryserv.PublishSource` is the single composed backend owner and implements the existing read-session and SnapshotSource contracts. A public Session borrows it for queries and closes it only when explicitly configured as Closer. Publication and resource reclamation run outside borrowed read callbacks; base analysis revision and full query snapshot identity remain distinct. Rebuilt and overlay publication have explicit modes and report Committed separately from cleanup errors. The source serializes publication, waits for active leases, detaches overlay facts, and preserves Close failures instead of discarding them. Generic enrichment policy and deterministic extraction will remain separate from query Session implementation.

## 2026-11-13 Assignment correctness and scoped overlay reads

- Rust extractor revision 69 invalidates graphs that merged sequential writes into one declaration node. The shared async overwrite negative case now has no prohibited path; positive and isolated cases are retained on Memory and SQLite in both directions. The fix belongs to parser reaching definitions, not MGSAST result filtering.
- CPU profiling of the Rust native HTTP matrix identified repeated overlay adjacency reads and duplicate endpoint hydration during candidate discovery. Endpoint-scoped edge catalogs now read only the requested outgoing or incoming adjacency, apply exact endpoint/kind filters before hydration, and reuse one base-node batch for the merged view. Unscoped catalogs keep their existing overlay-boundary behavior; there is no shared mutable cache or public interface change.
- Regression tests retain distinct call occurrences, candidate annotations, complete page ordering, offsets/limits, text/project filtering, cancellation and storage errors. A reader-count test with 100 unrelated overlay owners requires one relevant adjacency batch and one node batch. Existing multilingual parser/indexer, adapter and HTTP matrix assertions are retained.
- The same Rust HTTP matrix measured 75.807 seconds before and 9.505 seconds after this increment (local runs, including profiling). This is limited local evidence, not a whole-project throughput guarantee. The earlier 16-copy resource baseline failed under the full workspace load but passed in isolation with unchanged limits; its threshold was not relaxed.
- Targeted acceptance passed: Rust parser/lexical packages (451 passing test events); CodeIndex language baseline, Go conditional references and captured timing on Memory/SQLite (2,607); analysis contract, traversal, full value flow, enrichment, query service and Rule packages (1,709); MGSAST adapter and native HTTP matrices for all 11 existing languages (399). These counts include parent/subtest events. `go vet` passed for the modified parser and CodeIndex packages, and both repositories passed `git diff --check`. The complete workspace suite was not rerun for this increment. Logs are under root `gobuild/{rust-assignment-final,valueflow-joint-after,codeindex-flow-final,mgsast-flow-joint-after}.json`.

## 2026-11-16 Flow query diagnostics

- Call summaries now distinguish explicit native `unresolved` from missing or unrecognized path states (`unknown`). Unknown counts are displayed only when nonzero. Wording describes resolved targets or contained candidate/unresolved calls; it does not claim runtime certainty or assume the unresolved call is the final hop in both traversal directions. This reuses the existing counter, DTO and diagnostics component without adding files or classification logic to the parser.

- Flow result presentation now separates native call-target resolution counts from data-propagation classifications. The existing path state remains authoritative; no new parser classification, confidence threshold or traversal is introduced. `call_path_counts` describes displayed calls, while `path_counts` contains only verified/candidate propagation counts after scope, retention and limit filtering.
- Execution-only paths already excluded by the HTTP data filter are retained as bounded `execution_context_paths` for a collapsed context section. They do not count as data propagation. Query-mode flags describe the completed request, so subsequent checkbox edits do not reinterpret an existing result. `data_incomplete` retains data-query losses independently of call-query truncation.
- The implementation reuses existing classification/scope/retention/limit functions, native resolution badges, and flow list/diagnostics components. Repeated summary refresh branches were consolidated in the existing HTTP package; no production package or source file was added. Regression checks cover candidate/unknown calls, mixed counts, recomputation, missing binding and data budgets, collapsed context, and complete/incomplete empty results.

- Calls-only queries do not request full value-flow extraction: the producer publishes value and binding facts, not missing Calls edges or external source bodies. Taint/data queries retain their bounded retry and discovery-loss evidence.
- The existing enrichment retry boundary now reports only statuses selected for its attempted candidates, revisions and normalized budget. CodeIndexUI no longer attaches the project coordinator's historical status snapshot to every response. Queries without an upgrade attempt return no upgrade statuses.
- Explicitly different owners and files are excluded from extraction without manufacturing scope gaps. Unknown ownership remains conservative, including caller-missing evidence for admitted same-file facts and scope-unresolved evidence when location cannot establish relevance.
- The existing flow diagnostics component translates candidate-discovery loss, suppresses duplicate code-only evidence, and groups equal upgrade outcomes with counts and expandable candidate/error details. Published facts are labelled as publication, not proof of a path.
- Validation: the three affected Go packages passed in short mode, including production index/HTTP lifecycle tests. Additional scope and native-loss regressions passed after the final changes. The targeted frontend suite passed 32 tests; frontend build/lint and affected Go package vet checks passed. No paid AI calls or workspace-wide suite were run.

## 2026-11-16 模型值传播可信度

- 复用 externalflow 的模型物化、既有调用身份匹配及 basetypes.IsResolvedEdge；不新增评分体系或生产包，普通调用查询的宽松匹配保持不变。
- 直接参数到返回槽的模型传播，只有实际调用、参数和结果身份完整一致、作用域验证通过、传播证明已验证且无候选或剩余假设时，才使用 ast_resolved（90%）。身份缺失保留 ast_inferred（70%），明确冲突的绑定不能生成传播或解除返回覆盖缺口。
- 接收者、字段、回调和异步效果不纳入本次标量传播提权；模型覆盖普通 opaque 假设后仍须检查实际调用证据，不能凭模型标签单独提权。
- ResolverRuleRevision 升至 119，已有索引需重建。Memory/SQLite 回归覆盖完整、缺失、候选与冲突证据，真实 Go 项目 HTTP 回归校验两条 unsafe/dig 路径和 SSTI 串线排除；仅运行受影响包测试，不运行全量或付费 AI 审计。

## 2026-11-16 调用上下文阶段一验收补充

- 复用现有 resolver 与 overlay 测试包，不增加生产接口、遍历或证明分类。新增 Memory/SQLite 返回绑定物化测试，精确比较完整边，覆盖同一调用者多调用点、不同调用者、零号及一号返回槽和候选保留，并验证重复物化不改变身份。
- 新增 Memory/SQLite 上的 overlay 组合测试，检查调用者、目标、调用点、出现身份、返回槽、位置和候选证明均被保留；缺失调用身份不被补造，overlay 不写入底层图。
- 现有嵌套调用帧、同一行不同列、身份缺失、跨调用者隔离及模型返回槽测试随相关包整体回归。Go 解析器和共享 endpoints 包完整通过；Go/Rust/Java/TypeScript/C#/C++ 所选实际索引用例及 Go 安全项目 HTTP 串线回归通过。
- 遍历、数据流 resolver 及 flowquery 的非 short 针对性包测试通过 race，相关包 vet 通过。仅验收上述场景；不声明所有语言、所有元数据组合或 MGSAST 重集成已完成，不运行 workspace 全量测试。

## 2026-11-16 调用一致性验收收尾

- 正反向 neighborhood 补测原始目标约束，与双端查询一致：合法偏移路径保留，不相关原始目标不返回数据路径。Memory/SQLite、data/taint profile 均复用同一服务入口。
- 修复候选 Calls 被用于反证另一目标的问题：候选关系不能证明同次调用存在确定冲突。Memory/SQLite/overlay 均覆盖候选目标、缺少调用点／调用者／位置、异步、回调、事件和共享状态边界；不收紧普通调用查询。
- 完整读取到空的 Calls 集合后立即记录缓存已读取状态，避免最后一个调用者预算刚好用完时把“证据缺失”误报成“预算耗尽”。真实截断仍保留预算缺口且不能否定路径；候选克隆复用 graphcopy.CloneEdge，移除重复的 Meta 深拷贝。
- 查询契约提升至 v50 以失效旧查询结果；本轮不修改索引契约，不额外要求重建当前有效索引。
- 受影响 graphquery、enrichment、flowquery、queryserv、toolscontract 及规则路径包测试通过；遍历／flowquery race、相关 vet 通过，遍历包覆盖率 83.9%。真实 Go SQLite/HTTP 和消费者一致性回归通过，未执行工作区全量或付费模型测试。

## 2026-11-16 查询展示与性能验收

- 复用真实 go-sec-code SQLite/HTTP 回归，在同一查询所有者上重复请求 Command、Output 和直接 Write，完整比较响应证据。分别保持 2/3、2/2、10/11 条调用/数据路径，Write 保留独立文件读取来源，Output 仍排除这些不相关来源。未增加查询接口、DTO、持久缓存或递归可达性引擎。
- 修复 FlowDiagnostics 把完整 no_path 结果作为黄色警告的问题：空结果仍由既有结果区呈现，no_path 不计入警告类别；真实截断及证据缺失继续显示原诊断。补测高可信度不升级候选传播证明，以及调用证据缺失和上下文预算耗尽的独立标签。
- 真实 HTTP 请求不计索引时间，JSON 时序采样 Command 约 52–54 ms、Output 约 76–80 ms、Write 约 103–126 ms；遍历节点/边分别为 15/16、39/49、55/67，均无截断。这是本机采样，不是历史版本性能回归证明。128 次绑定校验仅读取一次实际 Calls，查询内复用 127 次；缓存校验微基准约 2.74 µs/op，不跨查询复用证据。
- 前端相关 60 项测试、生产构建、修改文件 ESLint、Go 定向 HTTP 回归、遍历 race 和相关 vet 通过。真实集成 JSON 时长约 5.34 秒，保留原有 short 模式跳过。未执行工作区全量测试或付费模型测试。
- Computer Use 已按技能初始化，但 sky.list_apps 返回 native pipe unavailable；没有浏览器视觉验收证据。前端渲染、弹窗交互和构建通过不能替代该项；本轮没有据此声称实际页面视觉验收完成。

## 2026-11-16 偏移目标诊断范围与弹窗生命周期

- 在现有 traverse/endpoint_origins 中复用原始目标关联判断，限制偏移 sink 反向遍历的分支诊断。原生遍历前缀、被拒边及已保留路径的调用模型证据共同确定归属；共享 Write 起点不能单独证明其他调用者的诊断相关。无法定位的诊断和预算耗尽继续保留，不以截断结果证明无缺口。正向尚未到达目标的前缀保持保守，不做推测排除。
- 新搜索开始时清空旧响应，卸载旧诊断弹窗；新结果的弹窗默认关闭。复用现有结果生命周期，不增加弹窗状态同步接口或另一套遍历。
- 查询契约升级到 v51，使消费者缓存失效；未修改持久化索引契约，无需重建索引。补充诊断范围、连续搜索弹窗和真实 Output/Write 查询回归；不执行工作区全量或付费模型测试。
- 验证通过：前端相关 56 项测试及生产构建，traverse/toolscontract race、相关 vet、真实 SQLite/HTTP Command/Output/Write 回归。Output 保持 2 条调用及 2 条数据路径，边诊断与结构化操作诊断均不含无关文件；直接 Write 保持 10/11 条调用/数据路径。JSON 测试耗时约 8.94 秒，既有集成测试 short 跳过策略不变。

## 2026-11-16 访问关系过滤详情展示

- 复用现有警告与诊断弹窗，不增加菜单、独立窗口或后端诊断分类。已有展示数据路径时，带 reads/writes 边的 access_value_flow_unproven 分支记录进入默认折叠的“已排除的访问关系”，不计入警告类别；只有这些记录时使用中性入口和配色。空数据结果、无定位记录、持久化操作诊断和截断证据保持警告，预算及其他缺口照常显示；不改变后端完整性状态或证明等级。
- 按原因与文件行列位置合并摘要，保留不同 scope、边、原始前缀和完整诊断对象的展开详情；重复 ID 只展示一次。没有源码位置的记录保留独立身份，避免错误合并未知位置。前端补齐既有 HTTP 字段类型，无查询/索引契约修改，无需重建索引。
- 验证通过：相关组件、调用流页面和双语资源共 68 项测试、TypeScript/Vite 生产构建、修改文件 ESLint 与 diff 检查；本次仅前端展示变更，未运行 Go 或工作区全量测试，未进行浏览器视觉验收。

## 2026-11-16 撤回非空数据流的笼统完整性提示

- 按用户反馈撤回 a96a20f 新增的非空数据路径完整性横幅及双语文案；后端诊断尚未准确分类前，不把 data_incomplete 直接转成非空结果的泛化警告。已有路径恢复原展示，空结果继续使用原有完整性说明。
- 保留诊断按钮、过滤记录折叠与聚合、原始证据、偏移目标诊断范围和搜索弹窗生命周期修复。后端完整性字段、路径及可信度不变，诊断分类及完整性语义统一仍待实施。
- 验证通过：相关组件、页面和双语资源 67 项测试、生产构建、修改文件 ESLint、diff 检查；已确认移除文案没有残留引用。未执行 Go 或工作区全量测试。

## 2026-11-13 Saved-rule batch lifecycle

- Add `batch.Manager.Shutdown(context.Context)` in the existing rule-check batch capability. It closes admission under the worker-registration lock, cancels all job contexts, and waits for actual worker completion. `ErrClosed` distinguishes shutdown from an active-batch conflict.
- Repeated calls share one completion signal; a caller timeout does not reopen admission or release running workers' dependencies. The caller can retry waiting, and no second executor or batch state store is introduced.
- Targeted package tests pass with the race detector: cancellation, idle shutdown, admission rejection and timeout/retry are covered. Batch package statement coverage is 90.9%; the new Shutdown function is 100%. `go vet` passes. The workspace-wide suite was not run.


## 2026-11-19 Index exclusion policy handoff
- CodeIndex already exposes IndexConfig.ExcludePatterns and its shared .gitignore-style exclusion policy. The project-index adapter forwards request patterns and OverrideBuiltinExclusions into index generation and update.
- Exclusions are deduplicated by normalized pattern while keeping the last occurrence to preserve ordered negation semantics. No policy-specific index filename is used; each MGSAST task owns an isolated source snapshot.

## 2026-11-23 Audit index preparation progress
- PrepareOptions now forwards existing lifecycle and IndexProgress callbacks through project preparation; no new traversal or query owner is introduced. Publishing has an explicit lifecycle milestone. Hosts remain responsible for persistence, throttling and presentation.
- Targeted projectindex tests pass with 90.6% statement coverage; tests check callback propagation and failure/publication phase order.

## 2026-11-24 Rule applicability selection

- The existing ruleengine/plan package owns suffix applicability. Scan-plan/v3 freezes all source targets but keeps only applicable rules, with shared file-index sets for identical suffix unions. Dotted suffix indexing supports compound extensions and avoids repeated rule-by-file scans during execution and receipt projection.
- SelectionSummary binds complete candidate definition digests, caller mode/ID selectors, frozen files, selected work and suffix-selection/v1. Both engine execution and audit receipts validate the frozen contract. Definition validation still precedes filtering; selection with no applicable rules is a valid empty plan, while no candidate rules remains an admission error.
- Repository discovery coalesces equivalent suffix patterns. The repository API accepts optional caller rule IDs for provenance; the CodeIndex UI passes its existing selector. Native results retain selection and expected work; HTTP summaries explicitly identify no_applicable_rules.
- A selection-only benchmark with 2,000 rules, 1,000 files and 1% applicability measured approximately 30.2 ms / 98 MB per operation for repeated filtering versus 0.63 ms / 0.59 MB with indexing. Representative serialized plan volume was 362,127 versus 57,422 bytes. These measurements exclude catalog loading, source freezing and content scanning.

- Source anchor resolution preserves an unknown start line as code-only and never queries line one on its behalf. AST query capture positions reuse named protocol conversions.

### Source excerpt range correction

- Context extraction returns `SourceExcerpt` with the actual inclusive 1-based range after context expansion, EOF clipping and MaxLines clipping. Unknown or reversed requested coordinates are rejected before expansion.
- Text-match source quotations retain complete matched-line context; display-only summaries keep their existing truncation limits. Extraction deduplication also checks the resulting range.
- CRLF is normalized to LF for extracted display text; a file-ending newline does not create a fictitious source line. Finding anchors remain independent of excerpt ranges.


### 2026-11-25 Strict evidence paths and reusable rule cloning

- EvidencePathID reuses pathdedup.StrictPathID with canonical edge EvidenceIdentity values, retaining occurrence coordinates, binding slots and origins. ContainsEvidencePath requires a continuous sequence of identical evidence edges; shortcut paths are not treated as exact fragments.
- pathmatch.AcceptSupplemental reapplies rule flow profile, depth, edge kinds/origins, resolution states and sanitizer policy to detached discoveries. Endpoint binding remains the caller adapter responsibility; the helper performs no traversal and assigns no vulnerability verdict.
- Rule.Clone owns detached copying of mutable definitions, filters and embedded test files. RuleSet.Clone delegates to this implementation, allowing report snapshots and supplemental mapping to reuse the same definition without hand-maintained field conversion.

### 2026-11-25 Supplemental runtime policy acceptance

- AcceptSupplemental receives the caller's FlowQueryOptions and uses the same compileOptions/EffectiveDepth policy as native queries. An explicit rule depth overrides the runtime default; the portable maximum still applies. No detached discovery can silently use a hardcoded 500-hop default.
- Existing entrydedup.Retain remains the sole event/contract equivalence policy. The mgsast adapter binds its registration key to the strict execution suffix before calling it, preserving different invocations, slots and branches.
- Complete-mode targeted tests passed: pathmatch coverage 98.9%, entrydedup coverage 93.5%. The workspace-wide suite was not run.

### 2026-11-26 Enriched snapshot query capabilities

- The live facts overlay exposed graph traversal but dropped file-subgraph and scoped-import capabilities. Consequently get_file_summary failed on enriched live snapshots while a plain persisted reader could succeed. The overlay now gathers file nodes and their incoming/outgoing edges from the same read lease, deduplicates adjacent edges, and delegates authoritative scoped imports to that lease. Missing capability and cancellation remain explicit errors; no second index or storage fallback is opened.
- Regression tests cover overlay nodes and incoming edges, unchanged base storage, cancellation, missing imports, and public merged-snapshot file summaries on memory and SQLite backends. Targeted complete-mode tests in traverse and queryserv pass. Real easy/go scans through all three MGSAST engines recorded zero CodeIndex query failures; this is not a workspace-wide test claim.


## Shared SHA-256 calculation and explicit display length (2026-11-26)

- parser/contenthash is the single public SHA-256 calculation entry for parser, codeindex and mgsast. It depends only on the standard library; no reverse module dependency or additional module is introduced.
- Sum256 and New retain full binary and streaming contracts. Hex and ID return lowercase strings and accept one optional hexadecimal character count, defaulting to 64. Explicit lengths must be 1 through 64, including odd lengths. Invalid lengths return ErrInvalidLength and an empty result.
- ID preserves the caller prefix verbatim; length excludes the prefix and separators. Existing integrity digests, cache identities and path serialization remain unchanged. Truncation is opt-in and is not used as a substitute for model reference persistence.
- Production callers no longer calculate SHA-256 directly outside the shared implementation. Standard-library calls in tests remain independent reference implementations. semantic has no production SHA-256 caller to migrate.
- The previous mgsast/internal/contenthash implementation is removed. The model reference transport and its outstanding acceptance remain a separate work item.


## Full SHA-256 string formatting (2026-11-26)

- The shared parser/contenthash package exposes FullHex(data) and FullID(prefix, data) for complete hexadecimal digests without fallible length parameters. Hex and ID retain explicit length validation and error returns; Hex delegates formatting to FullHex.
- Pure hexadecimal call sites use the shared string API. Existing digest inputs, hexadecimal lengths, prefixes and letter casing remain unchanged. Fixed truncation converts byte counts into hexadecimal character counts; no canonical identity or storage schema changes.
- Binary digest comparisons, Base32 encoding, streaming hashes and HMAC retain Sum256 or New because they consume binary digest contracts.
- No business function signatures, error handling policies or dependency directions change. Existing packages own business identity composition; contenthash owns SHA-256 calculation and hexadecimal formatting.

## 2026-11-28 Index progress and measured SQLite endpoint validation

- The inott-epg-go baseline is 269 files, 33,984 nodes, 112,239 edges and 20 resolver passes. The original run took 1,277.6 s in the indexer and 1,286.1 s wall-clock; sampled process-tree CPU was 2,085 s and coarse sampled peak working set was 6.0 GiB. One failed file and 139 partial files were preserved as quality outcomes; no scope, depth or unresolved-fact policy changed.
- A pprof-confirmed first optimization replaced full graph node-map reconstruction during scoped in-memory edge validation with endpoint-ID lookup. Two optimized target runs took 492.2 s and 472.3 s in the indexer. Their file statuses, diagnostic counts, nodes and edge counts were stable, while independent LSP/AST edge rows remained nondeterministic across runs.
- The optimized SQLite pprof then identified `graph_sqlite.(*Store).validateEdgeEndpointsForModeContext` / `GetNodesByIDsContext` at 102.30 CPU s cumulative (13.0% of samples), called during shadow-batch flush. The scoped shadow loader now validates same-batch nodes directly, checks only SQLite endpoint IDs for uncached legacy endpoints, and keeps a transaction-local 65,536-ID positive FIFO cache for earlier staged batches. Full node materialization remains the invalid-edge diagnostic path. The cache resets on begin, finish and abort and is populated only for successfully staged scoped batches.
- The next target run took 392.3 s in the indexer and 397.9 s wall-clock. It retained 269 files, 33,984 nodes, 112,239 edges, 20 resolver passes and the same file-quality counts. The new validator accounts for 1.36 CPU s (0.21% of pprof samples), down from 102.30 s. The run's pprof sampled 640.2 CPU s. A separate sampler observed a 6.46 GiB peak working set; this is not evidence of a leak or of peak-memory improvement. Post-GC `HeapAlloc` was 3.8 MB, `HeapSys` 6.27 GiB and cumulative `TotalAlloc` 235.5 GB; these metrics are not interchangeable.
- `BenchmarkProgressObserverIndexing` on the local fixture measured 197.0 ms/op with observation disabled and 198.4 ms/op enabled (about 0.7% difference); allocation volume was effectively equal. This fixture is a small observer-overhead check, not a substitute for the target run.
- Attempted and rejected: broad graph-row byte equality as a gate is not reproducible because independent LSP/AST resolver runs produce different derived rows. Retain integrity checks, stable counts/quality, and explicit route-handler-service queries instead. The first cache-capacity unit test used Unicode scalar IDs and produced duplicate replacement characters; it was corrected to decimal IDs before acceptance.
- Latest target acceptance also passed `indexprep.ValidateAnalysisContract`; the read-only route-handler-service chain was present with `ast_resolved` edges at `routes.go:146` and `controllers/videoChannel_getModulesAndDatas.go:149`. Byte-for-byte LSP/AST edge identity is not a gate because independent runs are nondeterministic. OS process-tree hard limits and service-wide admission remain separate plan stages.


### 2026-11-28 SQLite internal index budget follow-up

- `indexprep.Request` now carries an explicit SQLite read-connection cap and per-connection page-cache byte budget. Ordinary graph readers retain `Open`'s runtime-CPU connection and 32 MiB cache defaults. The standard index request uses four connections and an 8 MiB per-connection page cache, bounding the configured SQLite page cache to 32 MiB; this is a cache budget, not a whole-process memory cap.
- With the shadow endpoint cache retained, the budgeted target run took 401.5 s indexer / 406.6 s wall-clock, versus 392.3 s / 397.9 s in the preceding unbudgeted run. This single pair is a 2.4% wall-time regression, within the observed run spread; resolver and publication were 199.8 s and 129.9 s. Peak process-tree working set sampled at 6.03 GiB versus 6.46 GiB on the preceding run, but it remains close to the earlier ~6 GiB baseline and does not show that whole-process memory is bounded. Post-GC HeapSys was 6.18 GiB and cumulative TotalAlloc 219.4 GB.
- The latest budgeted artifact retained 269 files, 33,984 nodes, 112,239 edges, 20 resolver passes and the same 1 failed / 139 partial / 130 successful file statuses; audit graph integrity, `ValidateAnalysisContract`, and the route-handler-service query passed. The endpoint validator remained 1.40 pprof CPU seconds (0.22% of samples). Continue measuring the cache-budget throughput tradeoff; do not call this a hard memory limit.

### 2026-11-28 Progress, admission and isolated worker follow-up

- Project indexing uses the existing `indexprogress` event vocabulary from generation through publication. The project service owns a cancellable admission gate with a default of one active index job per service instance; it is not a cross-process or machine-wide scheduler. Waiting reports an admission operation and is included before full existing-index validation.
- Optional worker isolation is configured with `CODEINDEX_INDEX_WORKER_PROCESS=1`. On Windows, `CODEINDEX_INDEX_HARD_CPU_PERCENT` applies a Job Object hard cap as a percentage of total system CPU capacity, and `CODEINDEX_INDEX_HARD_MEMORY_COMMIT_BYTES` caps committed memory for the worker process tree in bytes. These are opt-in operating-system limits; the memory value is not RSS, working set or Go heap. No shared Go runtime CPU or memory limit is changed. Unix worker mode supports process-group cancellation but rejects hard-limit requests explicitly; other unsupported platforms report that isolation is unavailable.
- Worker progress is transported through the existing index callback and retains sequence, elapsed time and terminal state. Worker resource usage is attached to final preparation diagnostics and persisted in the existing MGSAST `index_completed` log fields. A failed worker gets an explicit terminal progress event; a generic abnormal exit is not mislabeled as memory exhaustion. Existing staging/publication remains responsible for preserving the prior index on failure.
- Current deterministic tests cover event transport, admission and cancellation, worker configuration, Windows Job Object controls/descendant termination, and graph/SQLite validation. At this intermediate stage these acceptance cases were pending; the subsequent target and Windows resource-test sections record their completed results.
## 2026-11-28 Progress heartbeats and real-target index acceptance

- Long-running operations now publish a bounded elapsed-time heartbeat from the canonical indexprogress.Publisher. A heartbeat retains the latest completed count, total and unit; it never advances progress. Timer generations coordinate refresh with progress and terminal events, and Finish stops the heartbeat. Worker frames preserve elapsed time across the process boundary.
- The MGSAST browser acceptance indexed the unchanged target C:\Users\windows\Desktop\workspace\inott-epg-go snapshot (363 files, 16,244,017 bytes). The result selected 275 entries, excluded 88, indexed 269 files, and produced 33,984 nodes and 112,239 edges; skipped 0, failed 1, quarantined 0; languages Go 269 and Python 1. Integrity checks completed before graph and index-file publication.
- The isolated Windows worker had a hard CPU quota of 75% of total system CPU capacity and a hard memory limit of 12,884,901,888 committed bytes for its process tree. Job telemetry reported peak committed bytes of 6,732,918,784 (~6.27 GiB). The run completed in 424.831 s wall-clock; the project-index operation took 421.461 s. The run proves completion under this configured limit, but does not measure whether the CPU quota was saturated or exercise memory-limit exhaustion.
- Recorded long stages were resolver pipeline 204.645 s, graph snapshot publication 139.376 s, final graph integrity audit 36.444 s, source parsing 32.533 s, and semantic enrichment 26.116 s. This narrows the remaining runtime cost to resolver and graph publication/checking; the earlier profiled endpoint-validation hot path is no longer a material share. A read-only query found the route-to-handler-to-service chain at routes.go:146, controllers/videoChannel_getModulesAndDatas.go:59, and services/video_channel_common.go:388, with AST-resolved call evidence.
- The 424.831 s worker-isolated, CPU-capped browser run is not a controlled comparison with the prior unisolated 392.3 s / 397.9 s optimized run. The comparable historical evidence remains the unchanged 269-file, 33,984-node, 112,239-edge graph and its successful integrity and critical-call checks. Do not attribute the timing difference to the quota or heartbeat.
- The 3-iteration small-fixture observer benchmark measured 185.617 ms/op disabled and 180.472 ms/op enabled, with 178,790 versus 178,876 allocations/op. This noisy microbenchmark shows no measurable observer penalty; it is not target-scale performance evidence.
- Full go test -count=1 ./indexer did not finish within its 10-minute Go test timeout. The timeout stack was in the existing TestFasthttpOutputModel/memory fixture during external-flow materialization (externalflow.materializer.defaultValue), not in progress publication. ./resolver/pipeline and focused ./indexer -run TestPhase3ResolveGraph passed; the full indexer package remains unverified.
### 2026-11-28 Final-code target repeat with CPU sampling

- Repeated the same target through the rebuilt MGSAST WebUI/CodeIndex worker after the final recorder-priority change. It completed in 413.374 s wall-clock; the worker operation took 409.846 s and project preparation 409.876 s. The graph again contained 269 indexed files, 33,984 nodes and 112,239 edges, with 0 skipped and 1 failed file. The existing integrity-check operation completed before publication.
- The final run retained the 75% system-capacity CPU quota and 12,884,901,888-byte Job Object committed-memory limit. Job telemetry reported a 6,699,331,584-byte (~6.24 GiB) peak committed-memory value. A 2-second process-tree sampler recorded approximately 730 CPU seconds and 6.19 GiB peak sampled working set; that tree includes the API/Go launcher as well as the worker, and short-lived descendants may be under-sampled. CPU quota saturation was not measured.
- The final graph query again verified an AST-resolved route-provides-handler relation at routes.go:146 and an AST-resolved handler-calls-service relation at controllers/videoChannel_getModulesAndDatas.go:59 -> services/video_channel_common.go:388. The final run took 11.457 s less than the preceding capped run, a 2.7% run-to-run difference; this is not evidence of a code optimization between the runs.
- The 10-second MGSAST recorder limit preserved detailed resolver, graph-snapshot and integrity-check running samples while producing zero running samples for the prepare_project_index and index_worker_process wrappers. Final terminal events were present; the 136-event record was not truncated.
- Windows hard-limit tests separately confirmed Job Object CPU/commit-memory configuration, child-process termination on cancellation, allocation failure when a test worker exceeds its committed-memory cap, and preservation of the prior published index plus stage cleanup. The expected child-process allocation panic did not fail the parent test.

### 2026-11-28 CPU-cap stress and abnormal-worker-exit acceptance

- Added a CPU hard-cap stress test that starts eight CPU-burning child processes for 1.5 seconds under the isolated Job Object. It observed 12.14 seconds of process CPU time without a cap and 0.766 seconds with a 1% system-capacity hard cap; under `-race`, the corresponding measurements were 12.17 and 0.641 seconds. This is worker-tree CPU time, not API-wide utilization.
- Added project-index recovery coverage for a worker forced to exit nonzero before returning a protocol frame. The adapter reports `ErrWorkerProcessFailure`, not a resource-limit error; the published SQLite index and sidecars remain byte-identical, the graph contract still validates, and rebuild/backup artifacts are absent. The same project-level test then checks committed-memory exhaustion behavior.
- CPU/memory Job Object configuration, CPU hard-cap enforcement, committed-memory exhaustion classification, child-process cancellation, abnormal-exit classification, old-index preservation and temporary-file cleanup pass both the Windows targeted tests and the applicable `-race` tests. Other platforms explicitly reject unsupported hard limits rather than claiming equivalent OS enforcement.


## 2026-11-28 Basic test setup cost

- Keep inott-epg-go as a manual target; no test imports its path or snapshot. Five basic packages measured 0.085-0.288 seconds except SQLite at 3.964 seconds; the large cumulative cost is in indexer integration tests.
- CPU profiling ten empty-graph resolver tests attributed 98.11% of sampled CPU to RegisterAll/Tree-sitter query compilation. Graph-only resolver and contract tests now use their own empty registry; extraction tests retain all languages. Every helper-created indexer now closes at test cleanup. No shared graph/registry cache, test skips, parser reduction or production behavior changes are introduced.
- Ten empty-graph repetitions with CPU profiling enabled in both runs measured 1.779 seconds before and 0.144 seconds after (about 92% less package runtime); the unprofiled after-run took 0.131 seconds. These are small repeated tests, not an estimate of whole-suite savings. The full selected graph/contract group passes ten repetitions in 0.356 seconds. Applicable race regression including prescan and real-language filtering passes in 4.995 seconds. These results do not establish a complete indexer-package pass.


### Basic-test matrix profiling follow-up

- A controlled callback-parameter matrix profile completed in 28.239 seconds. Whole-graph node reads and JSON decoding are measurable query-assertion costs, but most cost remains actual indexing, graph cloning and GC. An attempted per-snapshot nodes/engine reuse completed in 33.129 seconds, with all assertions passing but no demonstrated speedup. The change was reverted; no new query-state cache is retained.
- Full indexer package acceptance completed with JSON timing output and a 30-minute allowance, without short mode: 1159.034 seconds, exit 0, 3908 pass events including the package event and one skip event. HTTP multilingual candidates took 387.26 seconds, callback-source candidates 32.01 seconds, captured timing 26.12 seconds, language baseline 25.25 seconds and incremental callback tests 24.31 seconds. This is not a controlled before/after whole-package speed comparison. Earlier 3-minute diagnostic runs are incomplete measurements, not failing individual semantic assertions or a full-package acceptance.

## 2026-11-28 Resource baseline and identity-formatting optimization

- Reuse indexdiagnostic with GenerateWithWorker and private worker dispatch for controlled baseline runs. Worker mode leaves parent CPU profiling disabled and removes per-event file Sync. Summary now carries Worker telemetry and labels the heap process as diagnostic, so parent heap metrics are not interpreted as worker heap.
- Baseline A (no hard limits) took 429.760, 454.278 and 498.042 seconds. Baseline B (75% system CPU and 12 GiB committed-memory cap) took 442.186, 485.928 and 465.743 seconds. Medians were 454.278 and 465.743 seconds; overlapping ranges do not establish a stable resource-limit effect. These runs do not explain the original historical 30-minute timeout.
- A separate current-version CPU profile took 477.89 seconds, sampling 754.37 CPU seconds. Canonical target decoding/re-encoding accounted for 122.80 CPU seconds. Parser fixed-format Builder writes reduce canonical encoding allocations while preserving validation semantics.
- Three optimized capped runs took 352.678, 358.168 and 357.552 seconds. A trailing unchanged baseline binary took 399.733 seconds. Report the 23.2% median improvement against the earlier B samples together with the more conservative 10.6% improvement against the trailing control. Before/after samples were collected in blocks, not fully interleaved.
- All runs retain 270 files, 34,046 nodes, 112,439 edges, 20 resolver passes and 131 successful/139 partial file statuses with zero failed files. Three optimized route-handler reads edges and handler-service calls edges match baseline relation, location and evidence values.
- Targeted graph, progress, indexprep, project adapter and diagnostic command tests pass. Applicable graph/indexprep/adapter race checks and diagnostic vet pass. Parser basetypes tests, race and vet pass. Full workspace tests were not requested in this round.
- Artifacts are retained under TEMP/codeindex-perf-next-59d4105b5e55471cb1fe39e261c93919. A1 resource sampling starts mid-run. Historical original summaries also recover optimized wall times of 500.839 and 480.699 seconds. Historical full indexer package acceptance subsequently passed in 1159.034 seconds, as recorded above.

## 2026-11-28 Ordered shadow node publication experiment

- Start from a2cbaaf5 (parser 98daa167), preserving the prior canonical-ID optimization. Existing shadow publication already uses one transaction, prepared node/edge statements and bounded batches; do not add parallel SQLite writers or relax validation.
- A SQL-only replay of the same 34,733 persisted nodes (1,727,206,969 payload bytes) measured random-order node execution at 86.790 s versus 41.668 s in binary ID order. Source reads took 52.468/50.077 s, commit 11.313/12.307 s and checkpoint 0.213/0.215 s. There were 34,733 source SELECTs and destination INSERTs each, one commit and one explicit checkpoint per replay. Secondary-index/FTS maintenance executes inside the inserts, not as an independently timed phase. This single replay is diagnostic evidence, not the full-index performance claim.
- Nodes use a WITHOUT ROWID primary-key B-tree and carry approximately 1.71 GB of metadata. Stable batch-local ID ordering reduces random primary-key page churn without changing encoding, constraints, statement count, graph scope or transaction ownership. Sorting a cloned pointer slice preserves caller order and last-write-wins behavior for duplicate IDs. No cache/schema/identity revision change is necessary.
- Regression checks cover duplicate replacement order, caller ownership, nil nodes and rollback of both graph rows and FTS rows after metadata encoding fails. Existing SQLite/indexprep tests also pass; final acceptance and measurements follow below.
- cmd/indexdiagnostic/measure.ps1 reproduces sequential B1/O1/B2/O2/B3/O3 isolated runs with identical 75% CPU/12 GiB Job limits, fresh outputs, binary hashes, sampled same-executable CPU/I/O/working-set/private-byte counters and system pressure samples. Short-lived descendants may be missed; process transfer counters include cached I/O, and system disk rates include unrelated activity. Job peak commit is authoritative for the worker Job. Diagnostic parent heap data is not worker heap data.
- Fixed target manifest: 363 files, 16,244,017 bytes, SHA256 31e8d3182b9e870627ddb154436c3f97d7752f57712c785a2d6d62838211026d. Artifacts: TEMP/codeindex-publication-81af52d97b9b42509ed581c55af9ab8b. No cold-cache reset is performed; report these as normal OS-cache runs.

### Interleaved target measurements and final profile

| Trial | Wall seconds | Resolver seconds | Publish seconds | Final integrity seconds | Sampled CPU seconds | Job peak commit GiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| B1 | 424.333 | 193.043 | 149.905 | 34.322 | 693.750 | 6.134 |
| O1 | 312.609 | 157.798 | 79.164 | 31.496 | 583.891 | 6.123 |
| B2 | 359.654 | 156.022 | 128.254 | 31.481 | 634.344 | 6.729 |
| O2 | 313.087 | 156.467 | 81.540 | 31.815 | 583.141 | 6.168 |
| B3 | 358.015 | 154.034 | 128.623 | 31.311 | 630.891 | 6.454 |
| O3 | 312.746 | 157.998 | 79.943 | 31.838 | 585.875 | 6.308 |

- Median wall time improves 359.654 -> 312.746 s (13.0%); publication improves 128.623 -> 79.943 s (37.8%); sampled CPU improves 634.344 -> 583.891 s (8.0%). B1 also has slower upstream resolution, which the node-order change cannot explain; do not attribute all of that sample's difference to publication. Every candidate is faster than every baseline in this run set.
- Median peak sampled working set/private bytes are 6.198/6.257 GiB before versus 6.155/6.214 GiB after. Median Job peak commit is 6.454 -> 6.168 GiB. These supplement memory measurements for the already-ID-optimized baseline; no controlled old-ID memory comparison was performed, and no large memory reduction is claimed.
- Median sampled process read/write transfers are 29.923/6.810 GiB before versus 12.771/5.217 GiB after. These include cached I/O and cannot establish a physical-device write reduction attributable to the worker. System-level disk-rate samples are retained separately.
- All six summaries retain 270 files, 34,046 nodes, 112,439 edges and 20 resolver passes, with 131 success/139 partial/zero failed files. File/stage/language status maps and diagnostic counts match exactly. Source manifest remains unchanged. Raw nodes/FTS rows are 34,733 in each database; raw edges vary 133,159-133,204 across unchanged baseline and candidate runs. Varying groups include semantic-provider and inferred relation classifications; this is upstream-derived nondeterminism, not proof of byte-for-byte graph equality. Exact varying-edge root causes were not diagnosed in this experiment. A fixed-batch control compares complete logical nodes/edges against the existing unsorted AddBatch writer and passes under race.
- All six critical paths match kind, file, line, column, resolution state and evidence: route-to-handler reads at routes.go:146:61, handler-to-service calls at controllers/videoChannel_getModulesAndDatas.go:149:8, both resolution evidence 48. Definitions remain at routes.go:36, handler line 59 and service line 388. Baseline B3 independently passes ValidateAnalysisContract; final candidate validation follows below.
- A separate SDK diagnostic run enables the existing structured logger and CPU/heap profiling, with no Job cap and without benchmark event transport. It completes index/close/checkpoint/heap output with the same summary counts; elapsed after SDK setup is 306.635 s, not a seventh controlled timing sample. Existing drain logs show one 34,733-node batch (39.867 s), two edge batches/133,181 rows (23.111 s), 2,130 import bindings (0.165 s) and one commit (12.999 s), within 77.791 s drain wall time. The remaining 1.649 s includes normalization, metadata, sidecars and other work, not an isolated metadata measurement. Index/FTS maintenance remains inside insert timings.
- CPU samples total 537.99 s over 310.71 s. insertNodeLocked accounts for 38.38 cumulative CPU seconds, including 36.34 s at SQL Exec and 1.94 s at metadata encoding. The primary process allocates 219,938,231,080 bytes cumulatively; this is not live or peak memory, and excludes child-process allocations. Alloc-space identifies persistValueDiagnostic (29.3%) and resolverEdgeKey (15.2%) as future candidates. CPU and allocation samples are nested statistical measurements, not additive wall times.
- The profile launcher used native stderr redirection through PowerShell/RTK and reported exit 1 despite complete SDK summary/profile output; do not count that launcher as a passing test. Subsequent benchmark/validation launchers keep explicit process exit checks; use Start-Process redirection for future verbose diagnostic runs. No production error is inferred solely from the wrapper status.
- Keep the small ordering change. Deferred FTS/index construction and schema changes carry a larger atomicity/reopen/rollback surface and are not combined with this measured experiment. Resolver reuse and streaming validation remain separate evidence-driven candidates.
- Final acceptance: B3 and O1/O2/O3 independently pass ValidateAnalysisContract (exit 0). The initial sequential validator was deliberately stopped after B3 passed so the three candidate validations could run independently; that interruption is not a failed contract check. All six critical-path comparisons pass. Targeted graph_sqlite, indexprep, projectindex/adapter and diagnostic compilation pass; applicable graph/indexprep/adapter race tests pass. Focused indexer shadow-import, atomic SQLite publication and phase3 guard tests pass under race. Vet passes for the modified storage and related preparation/adapter/diagnostic packages. Full workspace tests were not requested or run in this round.
- Explicit checkpoint events take 0.322/0.249/0.256 s for B1/B2/B3 and round to 0 ms for all candidates; commit can already perform automatic WAL checkpoint work, so a zero explicit event does not mean durability work was skipped. The profiled primary node/edge write loops imply 34,733 node Exec calls and 266,362 edge SELECT/UPSERT calls; this is source-path accounting, not a trace of every trigger, validation, metadata or sidecar SQL operation.

## 2026-11-28 Full CodeIndex regression acceptance follow-up

- The first non-short, uncached module-wide test invocation on 7d871619 exposed a SARIF setup failure and an outdated UI-workspace rebuild-stage assertion. It was deliberately stopped after these failures were captured, so it is not a complete test result. Artifacts: TEMP/codeindex-full-acceptance-_0z2ro8e.
- With GOWORK=off, the existing pinned github.com/git-pkgs/sarif v0.1.1 requires github.com/santhosh-tekuri/jsonschema/v6 v6.0.2, but CodeIndex did not include the indirect requirement/checksums. Re-running go get for the already-pinned SARIF version adds only that fixed indirect dependency and its two checksums; no existing dependency version changes.
- Rebuild already emits resolving/removing/indexing/publishing/opening/ready. ProjectService's existing test verifies the publishing stage, while the workspace test still omitted it. Update the complete expected sequence rather than removing the publication event or weakening the assertion. Targeted SARIF/workspace tests and vet pass after both corrections. Neither correction changes node ordering or graph semantics.
- Main-workspace frontend acceptance passes all 39 test files/336 cases and the TypeScript/Vite production build. Full Go acceptance uses go test -json -count=1 -timeout=30m -p=2 ./..., without short mode and with stable shared caches. The 30-minute package allowance matches the previously accepted long indexer suite; package parallelism is bounded to reduce resource contention.
- The complete invocation on 555e2bbd finishes in 1,180.505 s: 155 packages pass, 13 packages have no tests, and testdata-indexer fails only TestRealProjectSnapshots/csharp. The indexer package itself passes in 1,092.822 s, including the previously timed-out Fasthttp integration path. The invocation exits 1 and is not described as a single green full-suite run. Artifacts: TEMP/codeindex-full-fixed-dn693wvx (run.json, raw JSON events, summary.json).
- The snapshot failure compares file counts, not graph nodes: 224 expected files versus 265 actual files. All 41 extra files are ignored .NET build artifacts under ten obj directories in the isolated Dapper fixture; tracked upstream source is unchanged. Preserve these directories by moving them to TEMP/codeindex-dapper-build-artifacts-1b87d37108ec4639b42e7d1093a42354, then rerun the complete testdata-indexer package without changing expected counts, source hashes, assertions or production behavior. It passes in 461.616 s, with 396 passing test/subtest events and no skips. Artifacts: TEMP/codeindex-fixture-rerun-v1w3_t_j. Combined full-run and failed-package rerun results cover all 156 test-bearing packages successfully; the 13 no-test packages are not counted as tested packages.
- Four opt-in integration tests are also explicitly enabled after the normal suite: CODEINDEXUI_HTTP_E2E=1 runs TestHTTPGoSecCodeE2E and TestHTTPLanguageFlowMatrix successfully (6.487 s); CODEINDEX_RUN_GO_TYPE_TESTS=1 and CODEINDEX_HOTSPOT_VERIFY_INDEX pointing to a newly generated go-sec-code fixture index run the incremental Go type-analysis and existing-index hotspot comparisons successfully (5.066 s). The fixture index is generated through indexdiagnostic, whose launcher exits 0. No model service is used. Artifacts: TEMP/codeindex-http-e2e-z3uu0ui9 and TEMP/codeindex-opt-in-fh4xsycx.
- The remaining eight skipped tests require Windows symlink creation privileges unavailable in this environment (filebrowser, pathsecurity, textsearch, ruleengine/extractor, ruleengine/rule and scope). They are not treated as passes. Full go vet -p=2 ./... passes; the two corrected SARIF/workspace packages also pass targeted race tests. No new graph/storage production changes are made during this acceptance round. These results find no regression attributable to the node-order optimization within the exercised coverage; they do not establish that unexercised environments are defect-free.

## 2026-11-28 Indexing follow-up: isolated upstream fixture execution

- Preserve the pinned upstream inputs and manifests. All six real-project indexing, truth, random-review and lifecycle entry points now copy the complete upstream checkout into t.TempDir before indexing. A Dapper subproject retains its solution siblings and configuration in the copy. Snapshot hashes still inspect the original inputs and are not relaxed to ignore generated files.
- A regression writes provider-style obj output into two independent Dapper copies and checks the original file count, source count and exact digest after each write. Targeted isolation and all upstream snapshot checks pass. The complete package will also run in the non-short module suite.
- The user explicitly excludes rerunning the eight unavailable Windows symlink tests this round; retain the existing security tests and report their environment skips without changing OS permissions. No provider, parser option or fact extraction is disabled by fixture isolation.

## 2026-11-28 Indexing follow-up: resolver ordering keys

- Existing allocation profiling attributes 15.2% of primary-process alloc-space to resolverEdgeKey. The graph-wide and same-callsite stable sorts previously rebuilt the complete key on every comparator call. Decorate each edge once, stable-sort the temporary key/edge pairs, then write back edge pointers. The key protocol, string comparison and stable tie behavior are unchanged; nil edges remain supported.
- Key reuse is scoped to a single synchronous sorting window. No cache crosses resolver mutations, graph revisions, repeated passes or backend replacements. A full pointer-order comparison against the old comparator covers shuffled inputs, nils, duplicate pointers, equal keys and a changed target before a second sort.
- Three 10,000-edge microbenchmarks: old comparator 32.705-37.650 ms/op, 27.481 MB/op and about 535,432 allocations/op; decorated sort 2.983-3.018 ms/op, 1.147 MB/op and 16,002 allocations/op. This demonstrates sorting cost reduction, not end-to-end index speedup. Targeted calltarget tests pass; real-target and complete module acceptance follow separately. Raw benchmark output: TEMP/codeindex-followup-bench-zi2n84lt.
- The larger persistValueDiagnostic allocation hotspot belongs to parser/basetypes. Its nested propagation retains conservative callable/file coverage and copies diagnostic slices to protect ownership. A future batching change must prove copy ownership, exact diagnostics, gap codes and repeated-call behavior; this round does not remove diagnostics or introduce cross-node shared mutable slices.

## 2026-11-28 Indexing follow-up: publication experiment and streamed audit

- Publication already uses one shadow transaction, prepared INSERT/UPSERT statements and bounded batches. Test a transaction-bound prepared duplicate-edge SELECT separately, preserving the same existing-row merge and insert path. The isolated three-repeat 1,000-edge benchmark has a 27.427 -> 25.174 ms median, but allocated bytes increase approximately 7% (about 4.18 -> 4.47 MB/op). This is not evidence of a material full-index improvement. Revert the production experiment; retain its benchmark and a cross-batch duplicate-merge parity test. Raw output: TEMP/codeindex-lookup-isolated-8ash0qbn. An earlier overlapping test/benchmark run is exploratory, not a controlled measurement. No schema, FTS, checkpoint or transaction durability policy changes are retained.
- The final AuditGraphContext previously loaded every node and edge at once. Add an optional snapshot-streaming capability owned by graph_store; SQLite implements it using the existing consistent read-session transaction. Each complete node row is decoded and validated before retaining only identity/kind/name/file for endpoint and ownership checks. Complete edge rows are decoded and checked; binding ownership edges are retained for the existing conflict validator. Other backends keep the original materialized path. This bounds retained audit data without weakening metadata decoding, canonical identities, endpoints or ownership rules.
- Reuse the shared ValidatePersistedNode, ValidateScopedEdgeEndpoints and validateBindingOwnership rules. Do not add a second backend-specific rule set or skip late resolver rewrites. Tests compare valid/corrupt node and edge acceptance, backend error categories and binding-owner conflicts against the materialized path, plus cancellation, callback failure, concurrent-write snapshot isolation, nested read-session reuse and rejection of expired sessions.
- Initial malformed-JSON test injection was rejected by SQLite's existing JSON trigger before the audit ran; change only the test payload to valid JSON with an invalid metadata shape (an array). This exercises decoder failure without disabling triggers. Review also catches and corrects backend-error classification in the new streaming scanner. Stop the preliminary full-suite run and restart after this correction; do not count the interrupted run as acceptance. Final full-suite, race and controlled-target results follow below.

### Final full-module regression and controlled measurements

- Final production commit 77451ef0 passes a single complete, non-short, uncached `go test -json -count=1 -timeout=30m -p=2 ./...` invocation in 1,097.846 s: 156 test-bearing packages pass, 13 have no tests, and 11,225 test/subtest pass events are recorded. The indexer package passes in 1,017.009 s. Twelve tests skip by default: four opt-in integrations are explicitly enabled and pass separately; the remaining eight Windows symlink tests are preserved and not supplemented this round at the user's explicit request. Environment skips are not passes. Artifacts: TEMP/codeindex-followup-full-final-7loh2uz1.
- Final graph_store, graph_sqlite, resolver/calltarget, indexprep and projectindex/adapter race tests pass (46.863 s); full-module `go vet -p=2 ./...` passes (20.819 s). Artifacts: TEMP/codeindex-final-race-euzta6_6 and TEMP/codeindex-followup-vet-k8u2mf0w. Frontend code is unchanged; prior frontend results are not claimed as rerun here.
- The initial opt-in attempts find an outdated ignored go-sec-code fixture database with a stale analysis identity. Preserve that cache and its sidecars under the experiment's http-cache-backup, generate a fresh database through final indexdiagnostic (exit 0), and replace only the ignored fixture cache. No analysis-contract checks are weakened. The two HTTP tests then pass in 6.090 s, and incremental Go enrichment plus existing-index hotspot comparison pass in 3.997 s. Artifacts: TEMP/codeindex-http-e2e-aeld23mq and TEMP/codeindex-opt-in-3tl9ixg7.
- Compare baseline c59ff454 against candidate 77451ef0 in B1/O1/B2/O2/B3/O3 order, fresh databases, identical 363-file source manifest, 75% system CPU/12 GiB Job commit limits, four parser workers and four SQLite connections with 8 MiB caches. No parallel tests, CPU profiles or forced OS-cache clearing run during timing. Baseline already includes prior canonical-ID and ordered-node publication optimizations; these are incremental results.

| Trial | Wall s | Resolver s | Publish s | Integrity s | Sampled CPU s | Job peak commit GiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| B1 | 314.724 | 158.815 | 79.163 | 31.802 | 588.172 | 6.903 |
| O1 | 292.206 | 140.757 | 76.535 | 31.102 | 537.031 | 3.067 |
| B2 | 309.882 | 157.557 | 76.094 | 32.187 | 585.828 | 6.339 |
| O2 | 291.604 | 140.031 | 77.271 | 30.809 | 534.812 | 3.257 |
| B3 | 311.601 | 159.321 | 75.690 | 32.186 | 580.922 | 6.236 |
| O3 | 293.798 | 140.130 | 78.238 | 31.147 | 536.859 | 3.001 |

- Median wall time 311.601 -> 292.206 s (6.2% lower), resolver 158.815 -> 140.130 s (11.8% lower), sampled CPU 585.828 -> 536.859 s (8.4% lower). Publication 76.094 -> 77.271 s does not improve; final integrity 32.186 -> 31.102 s improves only 3.4%. Do not attribute a large integrity-time gain to streaming. Median Job peak commit 6.339 -> 3.067 GiB (51.6% lower), sampled peak working set 6.278 -> 2.999 GiB (52.2% lower). These measure the combined candidate, not isolated end-to-end contributions of each change.
- All six runs finish without errors, retain 270 indexed files, 34,046 nodes, 112,439 edges and 20 resolver passes. Exact file/stage/language quality maps and diagnostics match: 131 success, 139 partial, zero failed; stage_disabled=270, value_binding_budget=1, value_definition_missing=5,921 and one truncated file. Existing partial extraction is retained, not described as complete coverage. The source manifest remains unchanged.
- The two critical paths match relationship kind, file, line, column, resolution state and evidence across all runs (routes.go:146:61 reads, controllers/videoChannel_getModulesAndDatas.go:149:8 calls; evidence 48). Raw nodes/FTS rows are 34,733; raw edges range 133,230-133,243, including variation among unchanged baseline repeats. This does not establish complete edge-by-edge equality or explain upstream nondeterminism. Comparator parity and streamed-versus-materialized corruption tests provide separate deterministic controls.
- Measurement binaries, identity hashes, manifests, summaries, resource samples and comparison.json are retained under TEMP/codeindex-followup-perf-2qkqn7n9. Each native process exit is checked; the six-run launcher exits 0. Independent legacy-rule validation is recorded separately below.
- Independent acceptance uses the c59ff454 implementation of ValidateAnalysisContract and the original fully materialized AuditGraphContext. B1 passes in 171.373 s. The first candidate open is rejected before graph checks because the baseline checkout embeds CRLF resolver YAML while the main checkout embeds LF: raw SHA256 d7942bbd... versus 61cd81e0.... Removing CRLF differences yields identical rule bytes; persisted contract fields differ only in resolver_rule_fingerprint. This is a build-input identity difference, not evidence of altered resolver rules. Preserve that failed attempt under TEMP/codeindex-legacy-audit-rhpfi6_c.
- Rebuild the temporary c59ff454 validator using a Go build overlay that substitutes only the candidate's exact resolver YAML bytes. Production sources, graph rows and contract checks are unchanged; no fingerprint is ignored. All three candidates then independently pass contract, edge-identity, scope and original materialized graph checks: O1 182.691 s, O2 169.652 s, O3 159.545 s; launcher exit 0. Artifacts: TEMP/codeindex-legacy-aligned-audit-6qtie36k, with overlay/source/binary retained in the measurement directory. Do not claim B2/B3 received this extra independent validation; all six did complete their normal internal audits. Measurement identity is recorded honestly despite line-ending-sensitive fingerprints.

## 2026-11-28 Semantic stability follow-up

- Complete edge comparison of the prior databases finds much more than net count variation: B1/B2 have 6,255/6,250 differing complete rows. These include Go semantic provenance upgrades and repeated-use positions. Fix the authoritative Go semantic provider rather than hiding variation in storage/export or weakening comparison.
- Increment ResolverRuleRevision 119 -> 120 for occurrence-aware Go confirmation, exact internal stub claims and declaration attribution. Old semantic graphs must rebuild; parser extraction revision is unchanged. Details and rejected assumptions are recorded in semantic/implementation-notes.md.
- CodeIndex analysis-contract and semantic indexer tests pass; related analysiscontract/indexer/diagnostic vet passes. Explicitly enabled TestIndexFile_IncrementalEnrichment_Go passes. These are targeted checks, not a new full-module acceptance run; historical full-suite acceptance is not carried forward as a new test result. Go provider/enrich full-package tests and race pass. Eight symlink tests remain unchanged and excluded per the user's choice.
- Three fresh target repeats with the same binary, frozen 363-file source and 75% CPU / 12 GiB commit limits finish without errors. Complete persisted edge comparison preserves all 18 fields except insertion ID, normalizing only JSON object-key order: R1/R2/R3 each have 164,257 rows, common/union 164,257 and zero pairwise differences. Node ID sets match at 34,734. The old O3 comparison has references +19,065, reads +12,326, calls -359 and type_candidate -5; semantic occurrence retention, selector coordinates, exact stub claims and declaration attribution intentionally correct the old graph. See semantic notes for examples and limits.
- Summary statistics remain 270 files / 34,046 nodes / 112,439 edges / 20 resolver passes and are not final SQLite row counts. Quality mappings and diagnostics remain identical (131 success / 139 partial, value_definition_missing=5,921, one value_binding_budget and truncated file); this round does not resolve extraction coverage gaps. Critical route/handler/service rows and the source manifest match across all three databases.
- Correctness-run wall times are 298.589 / 295.416 / 323.769 seconds; overlapping targeted checks and extra validation mean no new speedup/regression claim. Artifacts and binary SHA256 are recorded in semantic notes under TEMP/codeindex-occurrence-acceptance-s2hbra4f; full comparison output is TEMP/codeindex-occurrence-edge-comparison-n3o25nde. The root task document records P0 as complete while retaining the remaining quality/performance tasks and unclosed plan status.
- Extra independent R1 acceptance passes current analysis-contract validation and the original materialized graph audit through a ContextReader-only wrapper (streaming dispatch hidden), exit 0 in 194.917 seconds. Keep the temporary validator source/binary and TEMP/codeindex-occurrence-materialized-audit-69i36nso output. No checks or data are weakened; R2/R3 receive normal internal checks and complete edge comparison, not this extra materialized run.
## 2026-11-28 Quality attribution and value-state follow-up

- Parser-side attribution accounts for all 139 partial Go files: 5,920 old diagnostic entries represent 2,515 unique missing-read identities, plus one additional Python loss in the complete index. Original evidence and partial status remain; repeated traversal is no longer counted as independent losses. ParserContractRevision advances 119 -> 120 to invalidate prior diagnostic semantics without changing ResolverRuleRevision 120 or extractor revisions.
- The existing parser capabilities own diagnostic batching, missing-read identity and bounded object-state indexing. All 269 Go files retain exact node content and unique diagnostic sets on replay; see parser notes and TEMP/codeindex-quality-d4rdcnrq/quality-attribution.json for complete source-position evidence. Declaration-origin classes are not a claim that all external field definitions have been recovered.
- The config Load budget is a genuine 64-location limit, not repeated-query work. An explicit 256-location experiment removes truncation but retains a separate missing-read/partial result. Keep defaults and diagnostics; the existing parser options provide bounded explicit configuration. No unbounded solver, whole-object-to-field verified edge or fabricated zero definition is introduced.
- Controlled B1/O1/B2/O2/B3/O3 target measurements are followed sequentially by full CodeIndex tests; the eight symlink tests remain excluded by the user's prior decision. Final results and candidate decisions will be recorded after completion. Existing MGSAST edits remain untouched.
## 2026-11-28 Final quality candidate acceptance follow-up

- Preserve interrupted O3 as O3-interrupted and rerun only that candidate. O3 exits 0 in 293.651 s. Six valid graph outputs have identical complete nodes and edges, 34,734 nodes and 164,257 edges, with unchanged source manifest. Median wall 293.568 -> 287.052 s, approximately 2.2% lower. Unique losses are preserved while raw missing diagnostics decrease from 5,921 to 2,516. All 139 partial files and one budget truncation remain visible.
- Full CodeIndex uncached non-short regression runs for 1,190.542 s and exits 1 because the direct Write HTTP flow regression fails. The preceding production-source overlay reproduces that failure. Fix promoted receiver method package confirmation in semantic and advance ResolverRuleRevision to 121. The entire flowhttp package and analysiscontract then pass in 157.317 s. Keep the failed full invocation as evidence rather than relabeling it as a passing invocation.
- Explicit HTTP E2E initially exposes an open project connection during temporary SQLite cleanup. Register CloseProject cleanup after workspace creation. Explicit HTTP tests pass in 16.891 s and the affected E2E race passes in 48.790 s. The earlier final-ui-optin invocation lacked the environment switch and cannot count as explicit E2E acceptance.
- Full parser regression passes in 247.932 s. Semantic goanalysis/enrich tests, race and vet pass. Full CodeIndex vet passes and explicitly enabled Go incremental regression passes. Eight symlink tests retain the user's existing exclusion. No new target performance baseline is rerun after the promoted-method correctness fix.
## 2026-11-28 Incomplete evidence classification

- Inspect the shared analysiscontract boundary before extending incomplete-analysis reporting. An initial attempt to force known loss codes to evidence_missing fails TestQueryGapCollectionIdentity/filtered_nature. Explicit normal_filter can identify a legitimately excluded branch. Withdraw that production change, preserving scope-aware classification. Do not repeat code-only normalization without endpoint/branch ownership evidence.
- Add contract cases distinguishing excluded and unresolved definition/opaque branches and retained budgets. HTTP regressions verify unresolved gap codes and coverage flags. Field summaries and unknown-call candidate expansion remain pending. The first combined test regex was unquoted in PowerShell and parsed as a pipeline; rerun using a quoted argument.

## 2026-11-28 Publication locality and resolver node ordering

- Reuse H07 O4 (286.304 s) as the normal historical reference. A separate TEMP-only diagnostic entry profiles the actual worker, not its parent, under the same 75% CPU/12 GiB Job settings. Its 288.572 s wall time is profiling evidence only. The CPU profile contains 409.85 sampled CPU seconds: shadow drain 78.09 s, including 60.90 s in AddShadowBatchContext and 40.88 s in Windows syscall paths. Allocated-space sampling totals 111.23 GB, including 7.75 GB in resolverNodeKey; this is cumulative allocation, not peak memory.
- Keep publication in graph_sqlite and candidate ordering in calltarget; no new production package, schema or public API. Shadow edge batches clone the pointer slice and stable-sort by From/To, the leading unique-index columns, reducing random B-tree access while preserving same-endpoint duplicate order. Nodes retain existing ordered insertion; transactions, endpoint validation, provenance merge, FTS, rollback and durability are unchanged.
- Reuse the existing ephemeral keyed sorting capability for resolver nodes and edges. Name/directory candidates and file fallback compute the unchanged node key once per sorting window. Dependency module ties use a local node-key map, preserving module-path-first ordering. Nothing is cached across graph mutations; selection rules, rounds, budgets and contract revisions stay unchanged.
- Targeted graph_sqlite/calltarget/pipeline/shadow tests, corresponding race and vet pass. Add exact legacy stable-pointer order tests with nils, path normalization, ties and subsequent mutation; compare shadow/direct facts with repeated edges across batches. First test build used a nonexistent ViaAST constant; corrected to existing ViaContracts/ViaFrameworkEntry constants before successful regression. Do not repeat the previously withdrawn prepared-edge-lookup experiment. Current node-sort benchmark (10,000 nodes): 2.451 ms, 807,722 B, 10,002 allocations; no newly measured old-version benchmark.
- Candidate-only O5 finishes in 282.957 s versus historical H07 O4 286.304 s (about 1.2% less wall time). Sampled CPU is 430.375 versus 446.125 s; peak Job commit rises from 3,602,956,288 to 3,712,503,808 bytes. Publication takes 78.171 versus 81.582 s, resolver 148.308 versus 149.867 s, final integrity 32.463 versus 30.914 s. Keep the modest combined improvement, explicitly retaining the single-sample and memory-regression limits; do not attribute all differences to one optimization.
- Complete persisted-row SHA256 multiset comparison against O4 matches all node fields and all edge fields except generated edge IDs, normalizing JSON object order only: 34,733 nodes and 164,145 edges, zero additions/removals. File/stage/language quality and diagnostics match, source hashes unchanged (363 files), FTS coverage matches and SQLite quick_check passes. Both ast_resolved route/handler/service relationships retain exact evidence and source locations. The 139 partial files and one budget truncation remain; no full CodeIndex rerun or supplemental symlink tests. Evidence: TEMP/codeindex-current-hotspots, unified performance history H08.
## 2026-11-28 Target decoding reuse candidate (H10)

- Reuse the already decoded target language and builtin classification in the first resolveAll edge traversal. Remove four conditional edgeLanguage calls and the nested duplicate ToNodeFromID. Catalog resolution either preserves the target on false/nil, retargets and continues, or returns an error. Add a rejection-path target identity assertion to the existing catalog boundary test. Reuse stops at mutating branches.
- ParseUnresolvedTarget decodes each candidate once and returns that validated value. Preserve the first optional repository-prefix marker, malformed/unknown field rejection, resolved-ID rejection and pointer-valued fields. Keep the former implementation only as a differential test oracle, with fuzz and benchmarks in the existing test file. No new production package, public API, cache, contract revision or dependency.
- Related package tests, three-package race and vet pass. Ten-second differential fuzz passes 1,480,136 executions. The final added catalog invariant passes separately under race. Local canonical parsing changes 1686 -> 574.9 ns/op, 2112 -> 704 B/op, 30 -> 10 allocs/op; prefixed changes 1158 -> 603.6 ns/op, 1408 -> 704 B/op, 20 -> 10 allocs/op. These local old-oracle comparisons do not rerun an old complete index.
- Candidate O7 normal run exits 0 in 337.648 s, versus historical accepted O5 282.957 s (+19.33%). Sampled CPU 482.078125 versus 430.375 s; peak Job commit 3,467,051,008 versus 3,712,503,808 bytes (-6.61%). Resolver 176.648 s, contracts 47.520 s (nested), publication 96.242 s, final audit 34.061 s. Full 34,733-node/164,145-edge persisted-fact multisets match O5, excluding generated edge IDs and normalizing JSON key order only. Quality and diagnostics, 363 source hashes, key chain, FTS coverage and SQLite quick_check pass. Keep 139 partial files and one budget truncation visible.
- As required after regression, collect an additional actual-worker CPU/heap profile in a separate instrumented P1 run. It completes in 306.565 s, resolver 142.879 s, publication 94.123 s. CPU samples total 467.32 s, canonical decoding 61.58 s, cumulative allocation 102.19 GB. The older 409.85-s CPU profile predates H08 and is not an exact O5 profile. Windows syscalln samples are 114.96 versus 59.99 s; stacks include SQLite and process-pipe reads. This localizes investigation but does not establish process ownership or the cause of normal O7 regression. Instrumented timing is not a replacement normal baseline.
- The normal whole-index speed gate does not pass. Restore both production files and retain the differential tests, catalog invariant and TEMP/codeindex-h10/source.patch for future investigation. The separate candidate-production.patch can reapply only the two production changes. Local savings remain measured candidate results; benchmarks of restored production exercise the old implementation again. Restored repoutils/calltarget/pipeline tests and diff checks pass; both production files match HEAD. This withdrawal does not establish a correctness defect or a causal regression from the optimization. O5 remains the accepted reference. No full-suite rerun, main-branch merge or push. Evidence: TEMP/codeindex-h10, regression logs TEMP/codeindex-h10-regression-9rm5i0ju. Candidate SHA256 C89323E26D8FB6BD354A1A5E88A76AD61C5F9DC211BE11A00C4ED9849A979F26.

### H10 same-binary normal repeat O8

At the user's request, repeat the exact O7 executable (SHA256 C89323E26D8FB6BD354A1A5E88A76AD61C5F9DC211BE11A00C4ED9849A979F26) on the same 363-file manifest, 75% CPU / 12 GiB limits and fresh output. O8 exits 0 in 311.559 s, sampled CPU 463.109375 s, peak Job commit 3,834,114,048 B and sampled working set 3,816,718,336 B. It is 26.089 s faster than O7, but 28.602 s (10.1%) slower than historical O5. Resolver 145.374 s and nested contracts 30.930 s: O7's resolver regression does not repeat. Publication 94.805 s and final audit 41.009 s remain above O5 by 16.634 and 8.546 s. The earlier 6.6% memory reduction also does not repeat; O8 Job peak is 3.3% above O5. These normal repeats show variation, not a proven causal regression or a confirmed whole-index speed improvement.

Complete persisted facts match O5 again (34,733 nodes, 164,145 edges), with unchanged source hashes, quality/diagnostics, key chain, FTS coverage and SQLite quick_check. Keep the production withdrawal and retained candidate patch. Evidence: TEMP/codeindex-h10/repeat/O8 and repeat-verification.json. This repeat uses the saved candidate executable, while the working-tree production source remains restored.

## 2026-11-28 Publication/audit decomposition and metadata scan candidate (H11)

- Start from accepted H08 production; keep H09/H10 withdrawn. Reuse the actual-worker H10 P1 profile for localization only. Publication includes node/edge SQL, live FTS triggers and the final shadow transaction commit; explicit checkpoint follows final audit and resolution reporting. Automatic/background checkpoint may still affect publication. The existing index.drain_shadow debug timer also includes final audit and must not be confused with the narrower progress operation.
- Profile cumulative CPU: shadow drain 89.50 s, node insert 42.92 s, edge insert 26.06 s, commit 14.10 s; edge merge SELECT 8.90 s includes SQL prepare 3.49 s. AuditGraphContext totals 33.46 s, including 26.23 s in metadata decoding. These are nested samples, not additive wall times. Do not repeat the previously withdrawn prepared-edge-lookup experiment solely on this evidence.
- A read-only O5 metadata survey finds 1,714,811,430 bytes in returned nonempty node blobs and approximately 1,686,068,860 bytes in reserialized value_flow_diagnostics values across 21,849 nodes. The latter uses compact UTF-8 JSON and excludes field names; 98.3% is approximate, not an independent disk-byte audit or proof that all values are duplicates.
- Trial one caller-only optimization in meta_json.go: directly invoke the existing wire decoder for object-leading input, avoiding encoding/json's outer duplicate syntax scan. Retain the old wrapper for leading whitespace to preserve UnmarshalTypeError.Offset. Keep all internal typed/Extra decoding, syntax/depth/trailing-value validation and normalization. No schema, contract, cache, package, or dependency change.
- Add a frozen-wrapper differential oracle, complete result/error equality, fuzz and local benchmarks in meta_json_decode_equivalence_test.go. graph_sqlite, graph_store, analysiscontract and indexprep targeted tests/race/vet pass; ten-second fuzz passes 234,431 executions. Median local times: small node 3559 -> 3045 ns, candidate edge 6288 -> 6645 ns, synthetic diagnostic arrays around 80 KiB 1.298 -> 1.017 ms and 850 KiB 11.226 -> 8.501 ms. Keep the noisy edge regression visible; local gains do not establish whole-index gains.
- Run only new candidate O9 with the frozen 363-file source, 75% CPU / 12 GiB Job limit, fresh output and no concurrent tests/build/profile from this task. Wall 306.076 s versus historical O5 282.957 s; sampled CPU 462.796875 versus 430.375 s; peak Job commit 3,664,736,256 versus 3,712,503,808 B. Resolver 143.596 s, nested contracts 30.248 s, publication 99.768 s, final audit 33.089 s, resolution report 4.004 s. Publication accounts for 21.597 s of the 23.119 s historical wall gap. Do not infer a causal code regression or an end-to-end speedup from this single historical comparison.
- Complete persisted facts match O5: 34,733 nodes and 164,145 edges, preserving every column and duplicate count except generated edge IDs, normalizing JSON object-key order only. Source hashes, quality/diagnostics, key chain, FTS coverage and SQLite quick_check pass. The 139 partial files and one budget truncation remain.
- Apply the established conservative acceptance policy: restore meta_json.go exactly to HEAD and retain the candidate binary/patch plus tests. Restored graph_sqlite tests pass. Benchmarks of current production now exercise the original wrapper; candidate numbers above belong to the saved experiment. O5 remains the accepted reference; no full-suite rerun, main merge or push. Evidence: TEMP/codeindex-h11 (normal O9, versions, complete verification, logs and candidate-production.patch); candidate SHA256 0656D741869120FB76EB4649118878C56122EC3E574EA3A0C8E7FB57F6A38A3A.
- Follow-up should first quantify repeated diagnostic metadata and ownership, then separate publication FTS/index/commit cost. Preserve complete diagnostic evidence and validation; do not introduce unbounded or shared mutable caches to avoid decoding.

## 2026-11-28 Scoped complete diagnostic-set storage (H12)

- Checkpoint the retained H10/H11 tests and notes in local commit `46400114` before this change, keeping the existing feature branch during implementation. H09/H10/H11 withdrawn production experiments remain withdrawn. The new capability stays private to the SQLite backend: one focused production codec file, no new package, dependency, public API, parser policy or diagnostic applicability rule.
- P0 reuses O5 and O9 without another old index run. Both have 21,849 diagnostic-bearing nodes, 2,336,969 diagnostic occurrences and only 146 distinct complete ordered arrays within scope. Repeated compact UTF-8 array values occupy 1,686,068,860 bytes; unique values occupy 1,825,121 bytes. All scalar and complete-content fingerprints match. These are serialized-value measurements, not physical disk savings. Keep every node's own array, including Count, duplicates, order and unknown fields; the existing diagnostic operation identity is not a full-content key.
- P2 reuses the H10 actual-worker profile. Node SQL execution accounts for 40.85 cumulative CPU seconds; FTS-named samples within node insertion account for 1.98 seconds, while metadata encoding totals 2.78 seconds (nodes 1.99, edges 0.79). Commit totals 14.10 seconds and contains 8.16 seconds of automatic WAL checkpoint work. These nested CPU samples are not additive wall time. The evidence favors reducing repeated payload/page/WAL traffic; retain existing FTS behavior and do not repeat the withdrawn edge-lookup or JSON-wrapper changes.
- Schema 17 stores a complete JSON diagnostic value in `node_diagnostic_sets` keyed by scope and SHA256, with a nullable node reference. All four node write paths share transaction-bound statement ownership and a cache limited to 1,024 identities. Cache reuse is restricted to strictly increasing node-ID windows; a repeated/decreasing ID clears the window before replacement, preventing reuse after payload GC. No cache survives the batch.
- Replace node OR REPLACE with a full-column UPSERT. Insert the new payload/reference in the same transaction; update/delete triggers collect only the old unreferenced scoped payload. Preserve last-write-wins, nullable-column clearing, FTS updates and rollback semantics. Read the payload in the same SQL statement/snapshot, validate its hash and presence, then decode an independent complete value through the existing metadata normalization. Reject dangling/corrupt references and conflicting inline/referenced values. Old schemas are rejected and rebuilt; there is no migration or compatibility mode.
- Normal related-package tests pass for graph_sqlite, graph_store, analysiscontract and indexprep. Applicable graph_sqlite/analysiscontract/indexprep race and four-package vet pass. Additional JSON test timing records 78 pass events including subtests, no failures/skips, slowest parent 0.28 seconds. Tests cover exact original-codec parity, null/empty/arbitrary valid JSON values, Count/order/duplicates, scope isolation, all-column replacement, FTS, cache invalidation, GC, cancellation, read snapshots and mutable ownership, corruption failure, graph-rewrite atomicity and rollback. These are core deterministic storage checks and remain active in short mode. No full module-suite rerun; the earlier symlink-test decision is unchanged.
- Run only normal new candidate O10 on the frozen 363-file manifest, 75% system CPU / 12 GiB Job commit limit, fresh output and no concurrent task tests/builds/profiles during timing. Wall 257.359 seconds versus historical O5 282.957 (-9.05%); sampled CPU 410.484375 versus 430.375 seconds (-4.62%). Publication 53.925 versus 78.171 seconds (-31.02%), final audit 28.537 versus 32.463 seconds (-12.09%). Resolver 143.877 seconds, nested contracts 31.052, semantic enrichment 16.676, parse 13.375 and resolution report 5.280. A single historical comparison does not establish a stable speedup in every environment.
- Database size falls from 2,311,589,888 to 641,462,272 bytes (-72.25%). Actual inline node metadata is 28,174,496 bytes plus 1,825,121 bytes in 146 scoped diagnostic sets referenced by 21,849 nodes. This is the confirmed storage benefit. Peak Job commit rises from 3,712,503,808 to 3,927,408,640 bytes (+5.79%); sampled peak working set rises from 3,682,852,864 to 3,772,063,744 (+2.42%). Do not claim a process-memory reduction. Parent diagnostic heap counters are not worker heap measurements.
- Complete logical persisted facts match O5: 34,733 nodes and 164,145 edges, all original columns and multiplicities, excluding only generated edge IDs and the new internal diagnostic reference while restoring its full value; normalize JSON object-key order only. FTS full eight-column projection/unique coverage, every payload hash, zero orphan/dangling diagnostic references, foreign_key_check, quick_check, key-chain locations, quality and all 363 source hashes pass. Raw endpoint checks find the same 3,725 UNRS targets in both artifacts, with no missing source nodes; these are distinct from diagnostic references. Summary counts remain 270 files / 34,046 nodes / 112,439 edges / 20 resolver passes. Retain 139 partial files, one budget truncation and 2,516 missing-definition diagnostics.
- The first read-only verification attempt spent excessive time on endpoint SQL index probes after complete fact equality had already printed. Stop that verifier and replace its endpoint query with one node-ID set plus a complete streaming check of both endpoints of every edge, preserving multiplicity. The full verifier then passes, including all supplementary checks; no index trial is repeated. Verification time is separate from O10 timing.
- Retain the scoped storage change for its measured storage/publication benefit; memory reduction and remaining semantic work stay open. Evidence: TEMP/codeindex-h12 (P0 reports, P2 profile decomposition, versions, production patch, diagnostic test timings, O10 and complete candidate-verification.json). Candidate SHA256: `DC0D7F4962EB5AC4974BA3C4AFEF7B4F43A23BB65FBC562D8F6EB63BB4DA0707`. Complete local commit/main integration after documentation checks; no push.

## 2026-11-28 Call-local endpoint classification reuse (H13)

- Start from accepted main 2bde2ce8/schema 17 on perf/resolver-query-lifetime-h13. Keep parser/semantic revisions, 363 frozen source files, four parse workers, 75% system CPU and 12 GiB Job commit limits. Reuse historical O10; measure only new normal O11. No public API, schema, dependency, semantic policy, budget or resolver-pass change.
- P0 uses a TEMP-only actual-worker overlay, excluding parent/subprocess CPU. It completes in 271.914 s with 413.90 CPU sample seconds. Canonical decoding costs 63.33 cumulative CPU seconds, CloneContext 49.92, scoped validation 13.25. Memory endpoint collection classification alone costs 6.17; the enclosing method costs 17.13 including 10.08 shared validation. Nested values must not be added. Sampled cumulative allocation is 103.84 GiB, Builder.WriteString 25.53 and splitBracketAware 21.00 GiB. Instrumented timing is not a normal baseline.
- Twelve MemStats samples and three phase heaps use natural GC only. HeapAlloc falls from 2,604,048,824 B after contracts to 1,679,783,440 after the next collection and 1,080,163,584 after publication. Final-audit HeapSys is 3,698,622,464 and HeapReleased 2,116,386,816 B. Graph/diagnostic temporary allocations partly disappear; sampled go/types allocations persist, but retaining roots remain unproved. These counters are not Job commit or forced-GC live measurements and do not explain historical O10's 5.79% commit increase.
- In graph_memory, deduplicate IDs in the existing call-local seen set before canonical-UNRS classification. Preserve endpoint order/set, lookups, error fallback and cancellation points. In graph_store.ValidateScopedEdgeEndpoints, classify each unique complete ID once into a private enum map and reuse it during existence checking. Cache no mutable parsed objects or membership; release it within the call, bounded by twice the nonnil edge count. Keep whole-batch projection checks, edge-order From/To canonical checks, then edge-order existence checks, with all original errors/unresolved-target behavior.
- Reject memoizing standalone ValidateScopedPersistedEdges: an all-unique resolved 512-edge fixture grows from 457,962 to 566,724 B/op. A nil-cache helper removes allocation but does not establish stable time benefit. Preserve the standalone public function's original direct-loop source and a private cached loop solely for the following existence pass. This deliberate small duplication avoids cache cost in canonical-only writes. Restored same-algorithm local timings also vary; do not claim a standalone speedup or causal production regression.
- Frozen original validators/collector cover 26 shared and 23 memory boundary cases, full errors/error classes, call isolation, 512 fixed-seed cases and bounded fuzz (72,011 executions passed). Related normal tests ultimately pass for graph_store, graph_memory, graph_sqlite, calltarget, contracts, pipeline, analysiscontract and indexprep. Eight-package race records 1,945 test/subtest pass events, zero failures/skips; vet passes. After final standalone restoration, 68 affected-key-case events pass again in normal and race, and affected vet passes. No full-module-suite rerun; earlier symlink-test decision is unchanged.
- The first normal run exposes an existing worker-test PID handshake race: creation is visible before WriteFile completes, allowing empty ReadFile. Only the helper now writes a same-directory temp file completely before rename publication; real descendant PID/handle and kill assertions remain. The cancellation case passes ten normal and three race repeats, then indexprep normal and related race pass. Preserve the initial failure log; this is unrelated to endpoint production behavior.
- Three-sample local medians for 512 repeated resolved edges: complete validation 1,173,502 -> 33,748 ns/op, 675,844 -> 8,424 B/op, 10,752 -> 117 allocs/op. Unique complete validation 976,965 -> 826,049 ns/op, 686,948 -> 566,722 B/op. Keep raw standalone timing variation; local gains do not replace index acceptance.
- Normal O11 completes in 245.925 versus historical O10 257.359 s (-4.44%), sampled CPU 381.890625 versus 410.484375 (-6.97%), peak Job commit 3,589,492,736 versus 3,927,408,640 B (-8.60%), sampled working set 3,572,350,976 versus 3,772,063,744 B (-5.29%). Resolver 137.635 vs 143.877 s, nested contracts 25.008 vs 31.052, publication 50.530 vs 53.925, final audit 27.689 vs 28.537. Nested semantic enrichment rises from 16.676 to 19.844 s. No concurrent task tests/build/profile or forced cache flush during timing. One historical comparison does not establish stable causal gains in every environment.
- Full logical facts match O10: 34,733 nodes (original 30 columns, complete diagnostics restored), 164,145 edges (18 logical columns), multiplicities and array order preserved. Exclude only generated edge IDs/internal diagnostic references; normalize JSON object-key order only. Both have 146 payloads / 1,825,121 B / 21,849 references. Hash/GC/dangling checks, eight-column FTS, FK/quick_check, key-chain positions and 363 source hashes pass. Physical DB size 641,290,240 vs 641,462,272 B may vary by page/row layout. Summary remains 270 files / 34,046 nodes / 112,439 edges / 20 passes. Retain 139 partial files, one budget truncation and 2,516 missing-definition diagnostics.
- Retain the measured candidate; complete local commit/main integration after documentation, no push. TEMP/codeindex-h13 holds versions/source patch, P0 profiles/MemStats/memory analysis, rejected variants, initial failure/test timing, benchmarks, O11/comparison and full candidate-verification.json. Candidate SHA256: 24D45A1E06953CF11B9235C2519805E7F756DDDFEA17BB66D443BC3779776C42. The existing typed StageDiagnostic clone-isolation gap is recorded in the root tracker and deferred to a later bug batch.

## 2026-11-28 Audit-stream diagnostic decode reuse (H14)

- Start from accepted main ce3a2bca/schema 17 on perf/sqlite-audit-diagnostic-cache-h14. Keep parser e138d04c, semantic f4ab008e, Go 1.26.4, the frozen 363-file source manifest, four parse workers and 75% CPU / 12 GiB Job commit limits. Reuse historical O11; run only new normal O12 once, without another worker profile or baseline index run.
- P0 traces AuditGraphContext through the SQLite stream and scanNode to per-row diagnostic restoration. O11 has 21,849 references to 146 payloads totaling 1,825,121 B, maximum 435,208 B; referenced bytes total 1,686,068,860 B. Existing H13 worker-profile decoding costs 8.46 cumulative CPU seconds within restoration's 9.85, out of 413.90 total. These nested localization samples are not a normal baseline or proof of retaining roots.
- Keep this change private to three existing SQLite production files. One audit node stream owns a raw JSON decode cache keyed by complete scope and SHA256, capped at 256 entries and 4 MiB of cumulative input payloads. Cache successful values including null; do not evict; decode normally after bounds are reached. Input bytes are not a Go heap hard limit. No cache survives a stream or read transaction, and ordinary reads remain uncached.
- Validate every row's reference, hash length, payload presence, inline conflict and SHA before looking up the template. Reuse only raw decoder output; existing normalization independently allocates each returned map, slice and known string array. Preserve exact numbers, ordered duplicates, Count, unknown fields, full node/edge decoding, access boundaries, error order/wrapping, cancellation and snapshot lifetime. There is no schema, public API, dependency, semantic policy, extraction-budget or resolver-pass change, and repeated SQL payload transfer remains.
- Related normal and race tests pass for graph_sqlite, graph_store, storetest, indexprep and projectindex/adapter: each records 295 top-level and 698 subtest passes, zero test skips. cmd/indexdiagnostic has no test files and compiles; six-package vet passes. New tests retain the original restore/decoder oracle and cover complete metadata/error parity, numeric fidelity/null, cache-hit corruption checks, scopes, both capacity limits, recursive ownership, complete stream rows/edges, replacement/read snapshots and callback/cancel cleanup. No full-module-suite rerun; the earlier eight-symlink-test decision remains.
- Code review of local database/sql shows Rows.Next observes cancellation through an asynchronous watcher. The new integration test therefore permits 2-3 rows from its three-row cancellation fixture while preserving context.Canceled, zero edge callbacks and subsequent full reads; callback failure still stops strictly at row two. Production cancellation is unchanged. Final six integration cases plus six subtests pass again in normal and race (0.357 / 2.292 s).
- Three-sample synthetic repeated-payload restoration medians, including hashing and independent normalization: 382,505 -> 114,517 ns/op (-70.06%), 334,325 -> 72,809 B/op (-78.22%), 4,725 -> 676 allocs/op (-85.69%). This local repeated-input result does not imply an equal whole-index speedup.
- O12 normal wall time is 221.257 versus historical O11 245.925 s (-10.03%); sampled CPU 354.875 versus 381.890625 s (-7.07%). Post-publication SQLite audit is 15.425 versus 27.689 s (-44.29%). Peak Job commit increases from 3,589,492,736 to 3,654,111,232 B (+1.80%), while sampled working set falls from 3,572,350,976 to 3,370,532,864 B (-5.65%). Do not claim lower process commit memory.
- Publication is 41.661 versus 50.530 s and resolver 135.037 versus 137.635 s; both precede this measured cache's use, so their improvement and the entire 10.03% wall change cannot be attributed to this cache. Parse is 13.746 s, nested contracts 24.261, semantic enrichment 14.668, report 4.345. Do not add nested stages. No concurrent task tests/build/profile or forced cache flush during timing. Available-memory and system-disk samples differ and cannot identify per-process pressure or stable causal gains across environments.
- All complete logical facts match O11: 34,733 nodes across the original 30 columns with diagnostics restored, and 164,145 edges across 18 logical columns, preserving multiplicities and arrays. Exclude only generated edge IDs/internal diagnostic references; normalize JSON object keys only. All 146 payload hashes / 21,849 references, no orphan/dangling diagnostic references, eight-column FTS / 34,733 rows, FK/quick_check, exact key-chain source locations and 363 source hashes pass. Raw endpoint gaps remain from=0/to=3,725 UNRS targets, distinct from diagnostic references. Database size is 641,277,952 versus 641,290,240 B, a layout variation rather than a claimed storage saving.
- Summary remains 270 files / 34,046 nodes / 112,439 edges / 20 passes. Retain 139 partial files, one budget truncation, 2,516 missing-definition diagnostics and the previously tracked typed StageDiagnostic clone-isolation gap. Keep this implementation; update the normal reference to O12 and complete local commit/main integration without pushing. TEMP/codeindex-h14 holds versions/production patch, P0, test timing, benchmarks, O12/comparison and complete verification. Candidate SHA256: 94985E5F213500188BD1290342FCFBF0E21CFF8C68801E3FDE00BD785A7BC001; verification-report SHA256: 94a26fb0668ef2f312463f9788b2d59b8e2d7e360899f604ff422c6298a626dd.
- Defer the independent Go type-state candidate: Indexer.semanticMgr -> Manager.providers -> Provider.stashes -> packages.Package.Imports/Syntax/TypesInfo retains dependency state through publication/audit. EnrichRepo is followed by ImportBindings and public LookupTypeAtLine also uses the stash. A private root-package Syntax/TypesInfo projection may sever direct dependency-package ownership while preserving these APIs, repository replacement and concurrent readers; it needs its own correctness/memory acceptance and cannot promise complete dependency-type reclamation. Do not clear the stash immediately after enrichment or change semantic code in this batch.

## 2026-11-29 Actual-worker phase memory observation and Go stash projection acceptance (H15)

- Start from main 244d1774 on perf/worker-phase-memory-h15, paired with the separately scoped Semantic change from f4ab008e. Keep Parser e138d04c, Go 1.26.4, schema 17, the frozen 363-file source manifest, four parse workers and 75% CPU/12 GiB Job commit limits. Six CodeIndex command files and four Semantic files form this batch; no graph/schema/public API/protocol/dependency or semantic-policy change.
- Add a private diagnostic worker wrapper, enabled only by the existing worker argument plus explicit CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR. Forward stdout bytes/counts before bounded progress inspection, discard large result/error bodies, preserve short-write errors and keep observation output separate. The normal empty-environment path delegates directly without observer, polling, MemStats or extra heap profiles.
- Read stage MemStats at selected first-start/terminal boundaries, and write natural-GC heap profiles for selected completed operations and worker return. Poll only the worker's immediate Job every 250 ms, writing new cumulative high-water observations. Wait for the first request byte before querying: the parent assigns the Job before sending input, preventing inherited-Job startup contamination. Mark startup pending, preserve the last successful observation/highest peak across failures, join polling before closing files, refuse evidence overwrites and report observation failures separately. No worker runtime.GC or runtime global tuning is introduced; the existing parent post-GC profile retains its separate process boundary.
- Independent instrumented P1 completes in 245.979 s and records 122 observations: 20 operation boundaries, three worker boundaries and 99 polling records, five natural heap profiles, 23 MemStats with NumForcedGC=0 and zero Job query errors. Both in-memory and final SQLite audits have distinct execution start/end samples. Peak Job commit 2,718,519,296 B matches the parent. Its first observation at worker +138.501 s follows a successful +138.252 s query, between semantic completion and contracts start; these bounds locate observation, not the true peak instant or causal operation. They cannot retroactively locate H14's peak.
- P1 HeapAlloc drops from 1,953,917,920 B after semantic to 1,342,191,816 after contracts and 521,765,232 after publication. Natural GC advances 302 -> 303 during publication heap writing, so the heap and boundary MemStats are not necessarily the same GC state. Heap profiles have sampling/two-cycle lag; current worker heap, Job process-tree peak and sampled parent/same-executable private/working set are different scopes. P1 timing is instrumented evidence only.
- Normal/race tests each pass 281 CodeIndex test/subtest events across indexprep, analysiscontract, resolver/pipeline, cmd/indexdiagnostic and selected indexer semantic/import/phase cases; paired Semantic tests add 98, totaling 379 per mode with zero failures/test skips. Related seven-package vet passes. Cover protocol splits/large frames/short writes, gating, natural samples, Job errors/high-water recovery, stop/close, and Windows helper queries; ordinary index tests preserve import/incremental integration. No full-module rerun; the prior eight-symlink-test decision is unchanged.
- Clear the diagnostic environment and run only new normal O13 once, reusing historical O12. No concurrent task tests/build/profile/complete verifier or forced cache flush during timing; P1 precedes O13. O13 wall is 231.377 versus 221.257 s (+4.57%), sampled CPU 373.046875 versus 354.875 s (+5.12%). Job peak falls 3,654,111,232 -> 2,778,886,144 B (-23.95%); sampled working set 3,370,532,864 -> 2,776,530,944 B (-17.62%), private 3,426,590,720 -> 2,832,904,192 B (-17.33%). Retain this as memory optimization with an observed time cost, not a speedup claim.
- Resolver is 145.784 versus 135.037 s, publication 43.103 versus 41.661, final audit 15.351 versus 15.425. Event alignment places pre-semantic resolver at 98.939 versus 85.519 s, semantic at 12.356 versus 14.668, and post-semantic resolver at 34.489 versus 34.852. Projection is published inside semantic loading, so most observed time difference precedes its use. System disk/page-input samples and cache conditions also differ; their process attribution is unknown, and this historical comparison cannot prove the cause or universal effects. No matched normal cumulative-allocation reduction is claimed.
- Full O13/O12 verification matches 34,733 nodes across original 30 columns with diagnostics restored and 164,145 edges across 18 logical columns, including multiplicity/array order. All 146 diagnostic payloads/1,825,121 B/21,849 references, hashes, no diagnostic orphan/dangling references, eight-column FTS/34,733 rows, FK/quick_check, exact key-chain source locations and 363 source hashes pass. Raw edge endpoint gaps remain from=0/to=3,725 UNRS targets. Summary/quality remain 270 files/34,046 nodes/112,439 edges/20 passes with 139 partial files, one truncation and 2,516 missing definitions. DB 641,261,568 versus 641,277,952 B is layout variation. Existing typed StageDiagnostic ownership bug remains deferred.
- Retain evidence under TEMP/codeindex-h15: versions, ten-file source hashes/archive, tests, P1/phase heaps, O13/resources, comparison, boundary analysis and complete verification. Candidate SHA256: 3979f009a049749008ca0213a2a9373ca8a3ca0c52bd3d9452fb3e1b0c5ada43; verification SHA256: 6b277ae82a7cb1218c8651131c98488c52f572830a073b721e364de48028817d. Complete both modules' local commit/main integration after records; no push, no unrelated root/MGSAST changes. Investigate pre-semantic resolver CPU/allocation/snapshot costs next using this evidence, retaining O12 as the faster historical observation.

## 2026-11-29 Contract snapshot-sharing experiment withdrawn (H16)

- User-requested root checkpoint 47bdfd0 preserves prior documentation/module refs before the isolated batch. Start from accepted CodeIndex 4d222c16 / Semantic ac88643d / Parser e138d04c, Go 1.26.4, schema 17 and the frozen target. Keep four parse workers and 75% CPU / 12 GiB Job commit limits.
- A single actual-worker P0 uses a TEMP Go overlay CPU wrapper plus the existing explicit H15 observer. Instrumented wall 237.532 s, CPU samples 369.67 s and Job peak 2,700,275,712 B are localization evidence only. CloneContext totals 40.20 CPU s and buildResolverContext 24.66 s, overlapping. Registry and adjacent wrapper input leases clone separately for 2.62/2.70 CPU s with no intervening write; only one clone is potentially removable. The smaller callsite scan costs 0.94 CPU s and its draft is deferred without a normal trial.
- Try provider-only registry/wrapper input sharing, callbacks outside the lease and lazy per-ID CloneNode ownership. Preserve fallback/standalone behavior and fresh reads after router writes. Independent review restores the lost post-lease cancellation gate; a TEMP overlay removing only that gate makes the complete Resolve test fail with two callbacks instead of zero. Production source remains unchanged by this negative control.
- Normal/race each pass 151 targeted test/subtest events with zero test skips; vet passes. Local four-node three-sample medians are 133,115 -> 149,057 ns/op, 126,507 -> 82,776 B/op and 1,278 -> 718 allocs/op. Preserve slower samples and do not infer whole-index speed from allocation savings. No full-module suite or previously waived symlink-test rerun.
- Reuse historical O13; run only new O14. Wall 231.377 -> 231.981 s (+0.261%), sampled CPU 373.046875 -> 370.265625 s (-0.746%), Job peak 2,778,886,144 -> 2,733,330,432 B (-1.639%). Contracts 24.596 -> 22.029 s, resolver 145.784 -> 137.031, publication 43.103 -> 49.422 and audit 15.351 -> 16.729. Pre-semantic improvements precede this candidate; one historical sample cannot explain either the gains or later regression.
- Full 30-column/34,733-node and 18-column/164,145-edge multiset parity, complete diagnostic restoration, 146 payloads/21,849 references, hashes/GC, eight-column FTS, SQLite checks, exact key chains and 363 source hashes pass. Retain 139 partial files, one truncation, 2,516 missing definitions and the earlier typed diagnostic clone gap.
- Withdraw production and dedicated tests because whole-index benefit is insufficient; retain accepted H15/O13. TEMP/codeindex-h16 includes all source/patches, profile, tests, negative control, benchmark and O14 verification; rejected-snapshot-share contains the withdrawn files. Candidate SHA256 afcbfb082508c06e46303b7ad8e3ebf7e5e5a20718b0ea871f318df890f1d6d2; verification SHA256 1523f1973f7edd902f7743f4f4de0d01189d58c43291dfc59352e72c6b35bda1. Continue independently with the same P0's 19.17 CPU-second factory receiver query, keeping the same working branch.

## 2026-11-29 Factory receiver candidate index retained (H17)

- Continue from the user-requested root checkpoint 47bdfd0 on the same isolated branch; H16 production/tests are withdrawn. Accepted starting revisions are CodeIndex 4d222c16, Semantic ac88643d and Parser e138d04c. Reuse the single current actual-worker P0: factoryReceiverRequest totals 19.17 CPU s, nested receiver-name reads 5.67 s and candidate predicate 12.99 s. This path performs metadata lookup/TrimSpace, not canonical ID decoding.
- During the existing resolver-context edge traversal, collect ReturnsTo pointers by exact raw SourceFile; fallback requests scan only that bucket and compute receiver name once. Keep the complete old predicate, owner precedence and field fallback. Preserve raw/empty paths, traversal multiplicity and pointer identity; live From/To/Meta/node facts are not memoized. A nil index preserves old manually built contexts; an initialized empty index is authoritative. This is context-local O(ReturnsTo + files) pointer storage, not a cross-round cache or deep metadata copy.
- Current reachable production paths preserve Kind/SourceFile and ReturnsTo membership; unresolved dedup removes Calls only. The sole caller of rewriteEdgeFrom currently has no production caller. Future membership/kind/file mutations must maintain this index. No public API/schema/dependency, scope, budget, rounds, diagnostics or global Go-runtime setting changes.
- Normal/race each pass 965 targeted tests/subtests, fail/actual-test-skip zero; five related packages pass vet. Frozen legacy selector oracle, complete binding facts/downstream inference, 64 seeded graphs, nil/raw-path/owner/scope/field boundaries, duplicate identities and live updates, real constructor and dedup are covered. Initial new-test compilation/fixture-provenance errors were fixed, not production checks; original failures remain in TEMP. No full-module or previously waived symlink-test rerun.
- One 200ms local complete-request benchmark with prebuilt context: 1,024 irrelevant edges 9,536 -> 524.1 ns/op; 16,384 edges 149,443 -> 514.6 ns/op; both versions 424 B/op and 7 allocs/op. It excludes index construction and does not predict a whole-index ratio; the normal run includes all construction costs.
- Reuse accepted historical H15/O13 and run only new normal O15 once, with the observer disabled, four parse workers and unchanged 75% CPU/12 GiB Job commit cap. Wall 231.377 -> 203.241 s (-12.16%), indexer 224.679 -> 197.655 s, sampled CPU 373.046875 -> 347.781250 s (-6.77%), Job peak 2,778,886,144 -> 2,654,302,208 B (-4.48%). Sampled working set 2,776,530,944 -> 2,638,487,552 B, private 2,832,904,192 -> 2,692,329,472 B. One historical comparison cannot isolate system/cache effects or prove causal memory reduction. The parent post-run heap is not worker allocation evidence.
- Resolver 145.784 -> 121.626 s, pre-semantic 98.939 -> 72.935, semantic 12.356 -> 11.170 and post-semantic 34.489 -> 37.521. Contracts increases 24.596 -> 28.207 s; publication 43.103 -> 41.933, final audit 15.351 -> 14.694. Preserve all slower stages. O15 also improves on historical H14/O12 wall 221.257 s. DB 641,490,944 versus 641,261,568 B is page-layout variation, not fact growth.
- Full restored 30-column/34,733-node and 18-column/164,145-edge multiset comparison has zero additions/removals. Complete diagnostics (146 payloads/1,825,121 B/21,849 references), SHA/GC, eight-column FTS, SQLite checks, exact source-location chains and all 363 source hashes pass. Raw endpoint gaps remain 0/3,725 UNRS. Summary stays 270 files/34,046 nodes/112,439 edges/20 passes; 139 partial files, one budget truncation, 2,516 missing definitions and the deferred typed diagnostic clone gap remain. This pair's full parity is not a universal repeat-determinism claim.
- Retain H17 on this target based on whole-index results plus targeted and full-fact verification; complete local main integration after records, no push. TEMP/codeindex-h17 preserves source/version hashes, original fixture failures, final tests, benchmark, O15/resources, comparison and full verifier; reuse P0 in codeindex-h16. Candidate SHA256 468ffc188a6ef30823098e5158ea6261467c26649850201ea05e3b6cba8f3032; verification 17fae05302ba7b1ff16843256824b09416382a2752b026a6f40c5e0bd262a421; comparison 8a73cb03a0a9ab31ea981740e704d9c7cd5f5e2daa9e5efdd7220b767cb87fbc.
- Next investigate context-local repeated snapshot/reachability/lexical construction and remaining publication encoding/SQL using current evidence, retaining O15 as normal reference and O12/O13 history. Do not reintroduce H16 or cross-write snapshot sharing without ownership proof. Concurrent MGSAST Git-repository work is unrelated and must remain unstaged/untouched.

## 2026-11-29 Reuse unit-file candidates for owner lookup (H18)

- User selected H18 and authorized implementation from accepted CodeIndex 32735634 / root b268017, with Semantic ac88643d and Parser e138d04c unchanged. Use perf/unit-file-lookup-h18 for the batch; only two production files plus a 335-line test file. No new package/cache field/public API/dependency, schema, scope, budget, rounds or global-runtime setting changes. Concurrent MGSAST main 06b1410e is outside the CodeIndex dependency and this batch's root pointer update.
- Reuse H16/P0's actual-worker raw cumulative report: fileOwnerForUnit flat 10.16 / cumulative 13.83 CPU s, reachability cumulative 10.16 and addPersistedImportBindings 5.07 overlap. The previously extracted JSON omitted this symbol. No fresh profile or old normal run; historical samples localize this candidate rather than measure its post-H17 cost.
- The constructor already groups every File by nonempty UnitID. Treat filesByUnit bucket entries as ID hints, reload each current nodeByID object, and preserve the old Kind/exact UnitID/different-ID ambiguity rules. Repeated snapshot IDs cannot return an obsolete pointer. An initialized empty index is authoritative; a nil index retains the original full scan. Lookup becomes proportional to the unit's candidates rather than all graph nodes, with no result memoization.
- Constructor and ensureResolverNode are the only production nodeByID writers; no other filesByUnit consumer or in-place Kind/UnitID/ID write was found. Generic materialization can accept File, so preserve that boundary explicitly: after old nil guards but before backend IO, input/previous File invalidates the index to nil; actual existing File also invalidates before context publication. This handles new/replaced files and borrowed objects whose unit has already changed when read/write/cancel fails. Keep graph operation/error order; ordinary targets keep the index. Future node mutations must respect this entry point or maintain the same invariant.
- Normal/race each pass 997 targeted tests/subtests (fail/actual test skip zero), and five related packages pass vet. New tests freeze the independent old scan, compare full fields and pointer identity, run 96 duplicate-ID snapshots, exercise the real constructor and unique/ambiguous/scope/empty/nil cases, File additions/replacements/unit/kind changes, actual backend File and ordinary targets, and read/write/cancel failures with complete resulting queries/call counts. Dedicated tests first pass in 0.070 s; no initial failed attempts. No full-module or previously waived symlink-test rerun.
- One 200ms complete-query benchmark with prebuilt existing index: 1,024 nodes legacy/indexed/nil-fallback = 6,027/14.01/6,084 ns/op; 16,384 = 118,306/13.20/120,774 ns/op. All zero B/op and allocs/op. Preserve fallback costs; this excludes construction and is not a whole-index speed ratio. Normal O16 includes all context construction/publication/audit.
- Run only new normal O16 with observer disabled, frozen 363 files, four parse workers and unchanged 75% CPU/12 GiB Job cap. Reuse accepted O15: wall 203.241 -> 183.034 s (-9.94%), indexer 197.655 -> 176.388 s, sampled CPU 347.781250 -> 329.875000 s (-5.15%). Job peak rises 2,654,302,208 -> 2,814,021,632 B (+159,719,424 B, +6.02%), working set 2,638,487,552 -> 2,810,142,720 B (+6.51%), private 2,692,329,472 -> 2,868,985,856 B (+6.56%). Retain for speed/CPU with an explicit observed peak-memory cost, not a memory optimization claim. No matched worker cumulative-allocation data; parent post-run heap is not worker evidence. No new retained cache does not explain the observed peak or prove a GC cause.
- Resolver 121.626 -> 101.487 s; pre-semantic 72.935 -> 57.806, semantic 11.170 -> 11.243, post-semantic 37.521 -> 32.438, nested contracts 28.207 -> 23.843. Publication 41.933 -> 39.377, final audit 14.694 -> 14.582; parsing 12.758 -> 13.834 and initial enrichment 2.169 -> 2.476 are slower. Single historical comparison/system/cache differences prevent attributing every delta to this change. DB 641,490,944 -> 641,253,376 B is page layout, not removed facts.
- Full restored 30-column/34,733-node and 18-column/164,145-edge multiset parity, 146 diagnostic payloads/1,825,121 B/21,849 references, hashes/GC, eight-column FTS, SQLite checks, exact key chains and all 363 source hashes pass. Raw endpoint gaps stay 0/3,725 UNRS; summary stays 270 files/34,046 nodes/112,439 edges/20 passes. Keep 139 partial files, one truncation, 2,516 missing definitions and the deferred typed diagnostic clone issue. This pair does not prove universal repeat determinism.
- Retain H18 and complete local main integration after records, no push. TEMP/codeindex-h18 preserves starting/build versions, three-file source/archive/patch, tests, benchmark, O16/resources and complete reports. Candidate SHA256 d5c6cef886cf04bf323df37de7c36ec55782d020cef6b8f730980c3e0015bf96; verification be5b54e5543646e18fb0fc9ff0b14874c6583f06df0485999e3ad72c90d39970; comparison 77e0dfbd9f2fbcadb780747a2e90f4b005a5721970983632a2c511c538599455. Keep O16 as normal reference and O15 as the lower-memory historical reference.
- Reassess remaining full cloning/context construction and 39.4-second publication before the next independent candidate. Previous reachability time includes the owner scan now addressed; do not count it again. Old addReachableImportDir totals only 0.32 CPU s, so defer that backup behind larger evidenced costs. If necessary take one fresh worker localization run without routinely repeating old baselines. Investigate memory ownership/lifetimes separately; do not reintroduce withdrawn H16 or global GC tuning.
## 2026-11-29 Size endpoint validation by actual nodes (H19)

- Start from accepted CodeIndex e978b695 / root d9c29062 on perf/snapshot-allocation-h19; Parser e138d04c and Semantic ac88643d remain unchanged. One current unchanged-worker diagnostic P0 localizes allocations; it is not a normal baseline. Worker CPU is 344.15 s, with CloneContext 42.78 / AddBatchContext 41.20 cumulative s overlapping. Resolver-end sampled cumulative allocation is 79.01 GB. The endpoint node-table allocation line accounts for 254,997,798 B (243.18 MiB), including 230.38 MiB under CloneContext; its later natural-heap in-use sample is 11.80 MiB. Neither is a promised Job peak reduction or evidence of a leak. The 2,813,706,240 B Job high-water observation occurs after semantic enrichment; later heap snapshots cannot identify objects at that earlier interval. No worker forced GC or global runtime tuning.
- Keep one production-function change: collect the same ordered unique IDs and perform the same getNodesByIDs lookup, then allocate the validation node table with len(batchNodes)+len(existingNodes). Populate batch nodes in order, followed by existing nodes, exactly preserving duplicate and stored-node precedence. Unique final keys cannot exceed that hint, and lookup hits cannot exceed 2*len(edges), so it is sufficient without exceeding the old hint. No extra query, lock, retained cache, validation bypass, schema/API/analysis revision, dependency, scope, budget or round change. Keep the seen/ID capacities, deduplication, fallback candidate diagnostics, cancellation and write boundaries.
- Review disproves an assumed second full deep clone: private addBatch rebuilds indexes but does not recursively clone again. Publication already drains node/edge/index/binding storage and switches both Indexer and Resolver to disk. Clearing deferred shadow pointers has no proven whole-graph benefit. Do not implement either shortcut or speculative lifetime changes. Exact snapshot capacity and drain-buffer clearing remain unmeasured alternatives, not completed optimizations.
- Extend the existing endpoint-equivalence test to 357 lines; freeze the exact pre-H19 function, including seen-before-UNRS ordering, so the benchmark does not count H13 gains again. Cover full errors/sentinels and candidate fallback, duplicate batch/stored IDs, 3 distributions with 32 deterministic permutations, nil/malformed boundaries, actual unique line-specific edges, full clone node/edge facts, outgoing/incoming indexes and supported nested metadata isolation. Targeted normal/race each pass 1,347 tests/subtests with fail/actual-test-skip zero; seven packages pass vet, diagnostic entry builds, gofmt/diff checks pass. No full-module or previously waived eight symlink-test rerun. No failed repair attempts in this batch.
- One 200ms local complete-validation benchmark: repeated-resolved old/current 197,620/168,573 ns, 504,423/285,984 B and 65/48 allocs; clone-batch 224,130/194,604 ns, 535,650/319,049 B and 494/480 allocs; unique-unresolved 1,946,488/1,984,330 ns, 2,556,534/2,338,108 B and 36,944/36,927 allocs. Preserve the last scenario's 1.9% time increase. Input construction is outside timing; allocation reductions of 8.54-43.30% are local, not whole-index or peak ratios.
- Run only new normal O17 with worker observer/CPU overlay disabled, frozen 363 files, four parse workers and unchanged 75% CPU / 12 GiB Job cap. Reuse historical H18/O16: wall 183.034 -> 179.814 s (-1.76%), indexer 176.388 -> 174.304 s, sampled CPU 329.875 -> 322.984375 s (-2.09%), Job peak 2,814,021,632 -> 2,753,552,384 B (-60,469,248 B, -2.15%). Sampled working set 2,810,142,720 -> 2,659,033,088 B (-5.38%), private 2,868,985,856 -> 2,716,192,768 B (-5.33%). This is a small single historical observation, not isolated causal proof; Job remains above H17/O15. Do not claim recovery of all H18's observed memory increase.
- Resolver 101.487 -> 100.257 s, pre-semantic 57.806 -> 56.667, semantic 11.243 -> 10.952 and post-semantic 32.438 -> 32.639. Publication 39.377 -> 38.457 s. Preserve slower parsing 13.834 -> 13.920, contracts 23.843 -> 23.947 and final SQLite audit 14.582 -> 14.839; report 4.450 -> 4.408. Database 641,253,376 -> 641,359,872 B (+106,496) is page layout, not additional facts. Existing unrelated services remain untouched; cache/system load is not strictly controlled.
- Full 30-column/34,733-node and 18-column/164,145-edge multisets match. H19 additionally verifies import_bindings (2,130 x 27 columns), import_binding_unit_candidates (1,082 x 8) and edge_candidate_targets (3,632 x all owning-edge facts + target + ordinal), independent of auto IDs; all zero additions/removals and no orphan owners. Do not retrospectively attribute these three new independent checks to H18. Complete diagnostics (146 payloads / 1,825,121 B / 21,849 refs), SHA/GC, FTS 34,733 x 8, SQLite/FK, exact reads/calls key chain and 363 source hashes pass; raw endpoint gaps stay 0/3,725 UNRS. Summary remains 270 files/34,046 nodes/112,439 edges/20 passes, 139 partial, one truncated file and 2,516 missing definitions. The deferred typed StageDiagnostic clone gap remains out of scope.
- Retain this small allocation reduction after complete gates and local main integration; no push. TEMP/codeindex-h19 holds P0 provenance/profiles, frozen source, test/benchmark evidence, normal binary/O17 and reports. Binary SHA256 b63a9fe37f6cf516043e61853859f29f862e45ac26d8e601548de66ca50bbca2; verification 7dc8a1e4eb8e7463f6f345c0150f7c7c8ec870e623002bb95d9f6ca5fc3eeca2; comparison b070eb03fe05959542bdcf222779c06863a82bb7905b8b23eefa9d0f02afb111. Reuse O17 as the latest normal reference and P0 for further localization; retain O15 as lower-Job history. Next assess normalization and dedup allocations with exact ownership/identity proof rather than repeat withdrawn H09/H10/H16 shortcuts or another routine baseline run. Overall optimization plan remains open.

## 2026-11-29 Exact snapshot slice capacity H21 (withdrawn)

- Evaluate only snapshotStructure pointer-slice allocation. Within the existing all-shard read-lock window, count raw node entries and every out-edge bucket element, then allocate exact capacities. Preserve all CloneNode/CloneEdge calls, AddBatch validation, scope/sidecar copying, nil/duplicate handling and cancellation/lock boundaries. Map enumeration remains unordered. No new cache, API, schema, budget, provider or global runtime tuning.
- A dedicated 331-line test froze the entire old snapshot and CloneContext, including normal AddBatch validation. It covered complete node/edge facts, outgoing/incoming/file indexes, metadata/arity/Vias ownership, six graph distributions, nil/cancellation and validation failures. Dedicated ordinary (0.107 s) and race (1.361 s) checks passed. Only isolated inline fixtures and existing canonical constructors were used; the known typed StageDiagnostic clone isolation gap was not changed.
- One 200ms complete-Clone benchmark excluded graph construction and used the same unmodified source graph for old/new. Empty: 8488 -> 8454 ns, unchanged 17392 B and 313 allocs. Small: 241380 -> 635577 ns, 235036 -> 234676 B, 3029 -> 3020 allocs. Spread: 19634050 -> 19646558 ns, 15615944 -> 15489522 B, 197224 -> 197200 allocs. Edge-dense: 16036200 -> 16749433 ns, 13909140 -> 13786708 B, 146449 -> 146429 allocs. Larger-fixture allocation drops only 0.81%/0.88%, with no time benefit; the small-case timing is a single unexplained observation, not proven patch causality.
- Withdraw at the agreed local gate. Archive both candidate production and its dedicated frozen-oracle test, then restore production byte-for-byte and remove the redundant test from the repository. Do not build a normal candidate or run O19/full-target verification. Do not treat the historical 117,046,728 sampled cumulative slice bytes as Job peak savings. Current evidence does not justify another full-project experiment or repeating this exact-capacity design without new evidence.
- After restoration, related graph backends, incremental/boundary, targeted Phase3 and resolver pipeline ordinary/race runs each pass 955 tests/subtests, zero failures/skips; seven-package vet and formatting/diff checks pass. No full module run or rerun of the eight waived symlink tests. All CodeIndex Go sources match pre-H21 7d962194; Parser remains the accepted H20 61cf3205. This batch does not claim a newly measured graph or performance result.
- Accepted normal reference remains H20/O18: wall 176.026 s, sampled CPU 308.109375 s, Job peak commit 2,847,432,704 B. Existing 139 partial files, one budget truncation, 2,516 missing definitions and typed StageDiagnostic gap remain historical/open issues. Keep H20's memory increase explicit; this withdrawn experiment does not resolve it.
- Evidence: TEMP/codeindex-h21. Withdrawn source ZIP SHA256 f7733b9cb0c09845c43efef6a66fc32483c9a4814c4c8c4ccc821731c18e85b3; benchmark 631fceb6bf30f256c5593b8ce9b6a1bf7a684c26812b221334937dfcf161e2a7. Candidate snapshot/test SHA256 fabe31694bf1778798a3603b80b23f19db515d08739c029d087759139a91cb63 / f55b267a4a39d5a0c3a3467577a02b459cc27a5299e0e2e3fdf977f275de6f7a; restored snapshot cd11eb40c334d52c4c0f31895e2f454a2d25e0a9f76940225786d9b9b52e1160. Keep raw logs, restored checks, decision and prepared-but-unexecuted full verifier. Only implementation records are integrated; no unrelated MGSAST changes or push.

## 2026-11-29 Persisted-edge copy deferral and complete Clone acceptance H22

- All three production changes are in Parser, not CodeIndex: a shared private strict target-normalization helper, the narrow NormalizedEdgeKeyOf capability and copy-on-duplicate persisted deduplication. CodeIndex adds only graph/graph_memory/persisted_dedup_benchmark_test.go plus this record. Existing graph snapshot/deep-copy, AddBatch endpoint validation, scope/sidecars, cancellation, storage and index rebuilding remain unchanged. H21 exact snapshot capacity is not revived.
- The key capability reuses existing canonical target parsing, location normalization and EdgeKeyOf. Its boolean reports whether borrowed identity slots are safe for a lightweight read, not edge validity. Built-in scalar argument slots and json.Number are supported; unknown, composite, typed-nil or custom formatting values retain the original copied-Meta path before any formatting. Unique output edges preserve the original pointer/evidence. Duplicate incoming evidence is fully normalized before copying the first output and merging in original order. No opaque ownership assumptions, metadata isolation shortcut, cross-round cache, schema/revision, budget, round or global runtime change.
- Related Parser and CodeIndex normal/race runs each pass 3,184 tests/subtests, 16-package vet passes and new functions have 100% coverage. A 10-second/four-worker fuzz run covers 710,982 inputs. Full ordered old-oracle tests include shared Meta, repeated pointers, aliases, relation identities and formatting side effects. No full-module run or rerun of the eight previously waived symlink tests. Parser's implementation record retains the API and fallback details.
- Measure full production Graph.CloneContext with the same prebuilt canonical graph and normal validation in both runs, excluding construction. The old run overlays all three changed Parser source files from 61cf32051a4aa7c384625e187b18d3ed37b163f5; a frozen snapshot alone would incorrectly call the new deduplicator on both sides. Five 200ms/count-one cases verify actual unique node/edge counts. Spread ns/B per op 41786260/38370246 -> 40815833/36273950 (-2.32%/-5.46%); edge-dense 31507529/25859202 -> 30161943/21664950 (-4.27%/-16.22%). Preserve node-heavy 35204667/34098976 -> 36615671/34065316 (+4.01%/-0.10%). Small improves 2.95%/7.09%; empty allocation is unchanged. These local cumulative allocations are not Job peak memory.
- Preserve direct-dedup negative evidence instead of generalizing the Clone gains. Unique ns/B 149118/178473 -> 93686/100650 and Meta-heavy 266113/294192 -> 109811/100648 improve, but mixed 207515/224810 -> 263628/249130 and high-duplicate 187755/198603 -> 256813/252715 regress approximately 27.0%/10.8% and 36.8%/27.2%. Duplicate lightweight edges pay an additional strict decode before full normalization. Retain that safe boundary instead of adding a prepared-target public API or another cache merely to hide the regression. Prefer this optimization for predominantly unique edges in already-deduplicated graph rebuilding; it is not universally faster direct deduplication.
- Run only new normal O19, using historical H20/O18 and no new profile or old normal rerun. Keep observer/CPU overlay off, frozen 363-file input, four parsing workers and the same 75% CPU/12 GiB Job cap. O18 -> O19: wall 176.026 -> 171.970 s (-2.30%), indexer 170.734 -> 166.661 s; sampled CPU 308.109375 -> 303.937500 s (-1.35%), Job peak commit 2,847,432,704 -> 2,763,206,656 B (-2.96%, -80.324 MiB). Sampled working set 2,791,784,448 -> 2,629,578,752 B (-5.810%), private 2,847,891,456 -> 2,683,625,472 B (-5.768%). A single historical comparison cannot isolate system/cache effects, attribute peak differences to Go heap or guarantee universal benefit.
- Resolver 96.326 -> 92.597 s, pre-semantic 55.086 -> 53.259, semantic 11.508 -> 11.216, post-semantic 29.730 -> 28.121 and nested contracts 21.533 -> 20.289. Publication is slightly slower, 39.637 -> 39.703 s; parsing 13.386 -> 13.477 and checkpoint 0.058 -> 0.078 are also slower. Final audit 14.805 -> 14.565 s; report 4.311 -> 4.291. Nested phases are not additive. Database 641,150,976 -> 641,155,072 B has no logical fact growth in this comparison; the exact page-allocation cause was not investigated, and this is not a storage-saving claim.
- Full persisted facts match with zero additions/removals: 34,733 nodes x30 logical columns, 164,145 edges x18, 2,130 import bindings x27, 1,082 binding-unit candidates x8, 3,632 edge-target candidates x20. All ordered diagnostics (146 payloads/1,825,121 B/21,849 references), FTS, integrity/hash/GC/FK checks, exact source key chains and 363 source hashes pass. Summary remains 270 indexed files/34,046 nodes/112,439 edges/20 passes. Keep 139 partial files, one budget truncation, 2,516 missing definitions and the deferred typed StageDiagnostic clone isolation gap. Pairwise complete parity does not claim deterministic edge equality in every environment or complete analysis.
- Retain H22 after full-fact verification and whole-Clone/target evidence, with all slower workloads recorded. TEMP/codeindex-h22 contains the old Parser overlay manifest, normal/race/vet/fuzz and coverage logs, raw local/complete-Clone benchmarks, normal O19/resources and full comparison. Normal candidate SHA256 94b47256d3dcc76d470df8693bacbed1d873c9a7ddfe99418813346299a00b04; verification e9c29feb2196fe07e0ae8278d08411ae12ed66203d879a4a68c07b9893e10713; comparison 3e1eb5cd93bf5f2f24905c1e4222a74f39d2c4d69e6a16cd42753c484914e9af. Integrate locally into CodeIndex main and the original Parser fix/value-quality-and-index-performance branch after records, without push or unrelated MGSAST pointer changes. O19 becomes the accepted normal reference; broader optimization and existing quality gaps remain open.

## 2026-11-29 H23 Full-index validation boundary and measured outcome

- The user selected full-project indexing first; this batch does not extend incremental indexing. Parser removes a byte-invariant decode only from pure persisted-edge key calculation; actual normalization, endpoint/projection validation and publication stay authoritative.
- Add graph/storetest/persisted_key_validation_test.go, reusing the existing backend fixture. Both Memory and SQLite accept complete resolved/unresolved facts, then reject six invalid endpoint/projection classes after lightweight keying and deduplication. Rejected batches preserve all nodes/edges, constant sidecars and revision.
- Focused Parser/graph/resolver/boundary/Phase3/indexprep ordinary and race checks each pass 3420 tests/subtests, 16-package vet and a 10-second/692826-case fuzz pass. No full-module suite or waived symlink rerun. Current-only local benchmarks reuse H22 history; direct Dedup improves but complete Clone has both positive and negative timing samples.
- O20 completes the same full target in 177.889 s versus historical O19 171.970 (+3.442%); sampled CPU 306.703125 versus 303.937500 (+0.910%), Job peak 2807336960 versus 2763206656 B (+1.597%). Resolver 95.224/publish 41.937/final audit 15.045 s. No global speedup is established. All complete logical facts, auxiliary rows, full diagnostics, FTS, integrity, key-chain positions and 363 source hashes match. Summary 270 files/34046 nodes/112439 edges/20 passes; 139 partial/1 budget truncation/2516 missing definitions remain.
- Keep the one-line Parser simplification for its proven local work/allocation reduction while retaining all global regressions in history. TEMP/codeindex-h23 contains complete evidence; verification SHA256 7c03f7658f1b4e1ce61e4da98db52302eaa09c7df159ca607c6b2aeef1ffaaba and comparison cce27fe04b10a6edd97edd0e4d72c0cc58453f9d0edf251f843c0817e620c5c0. H24 is a separate candidate; both O19 and O20 remain comparison references. This is not a fully optimized or complete-analysis claim.

## 2026-11-29 H24 New-private full-index publication candidate

- H23 is checkpointed first (root 6be958e, Parser 57d7c60b, CodeIndex 3e18ad37); keep the same task branch until both batches finish. H24 changes ten code files in the existing SQLite/indexprep/adapter/diagnostic boundaries. No incremental feature, alternate Generate pipeline, new package, analysis/schema revision, cache, graph range, budget or pass-count change.
- Add OpenNewPrivateWithOptions to reserve a real path using O_EXCL. Reject existing base files, WAL/SHM/journal sidecars and memory/URI/query-string paths; failed reservation cleans up only its owned base file. The caller owns an unpublished path and trusted directory; exclusive creation is not a substitute for that publication contract. Ordinary Open and default Generate remain unchanged.
- Request.PrivateStaging is an explicit runtime ownership fact, defaults false and passes through the existing worker JSON with omitempty. Reject private+Update both natively and before worker source copying/decoding. Only the existing ProjectService.generateAndPublish stagedPath owner enables it in generateProject; update and shared request construction do not. The diagnostic candidate explicitly owns a fresh TEMP output. No filename or update=false heuristic grants eligibility.
- Keep the canonical schema SQL byte-for-byte through one shared three-index constant. Only the first empty private shadow transaction drops edges_by_from/edges_by_to/edges_by_kind; build them inside that same transaction before commit. Probe before repository clearing; existing facts disable deferral. Preserve every PK/UNIQUE constraint, diagnostic lookup index, FTS and diagnostic/candidate/import triggers. Failed Begin must roll back itself because its caller installs Abort only after Begin succeeds. Abort/cancellation/failed rebuild/active private Close roll back data and DDL together; Close reads private state under writeMu. Successful commit consumes eligibility.
- The backend remains the existing SQLite storage capability. The small private shadow-index file owns only this schema-loading lifecycle; it does not create a generic helper layer or mix resolver semantics into storage. Existing prepared statements are reused and exercised across DROP/write/merge/CREATE and same-store/read-only-reopen queries.
- First focused tests exposed missing analysis-contract metadata in the test fixture, not a production failure. Keep backend-private-normal.log. Fix only the new fixture with current ContractSnapshot and real shadow metadata; keep OpenReadOnlyValidated first so ordinary schema creation cannot conceal missing indexes. Final 47 private-boundary test events pass. Related ordinary checks pass 1357 tests/subtests (including 75 command tests), race checks pass 1282, nine-package vet passes, all zero failures/skips. New private function coverage: exclusive open 81.0%, prepare 91.7%, rebuild 100%, failed-Begin rollback 83.3%, Close abort 90.9%. No full-module or waived symlink rerun.
- Use a TEMP Go overlay, not an eleventh permanent code file, for a same-candidate ordinary/private local replay. There is no historical same-fixture publish reference, so this small control is distinct from rerunning an old real-index baseline. Include Open/schema/prepare, Begin/DROP, all nodes/edges/FTS/diagnostics/constants/current freshness metadata, Finish/rebuild+commit, explicit checkpoint and Close/final checkpoint. Fixture construction and post-close read-only validation are outside timing. Each fixed workload runs once with 4 connections/8 MiB cache and no worker Job cap; cumulative B/op is not Job peak.
- Spread (4096 nodes/32768 edges): 2.7031566 -> 2.8496669 s (+5.420%), 394662080 -> 392645304 B/op (-0.511%), final DB 46288896 -> 44785664 B. Dense (8192/98304): 13.2371328 -> 9.2133487 s (-30.398%), 1143927656 -> 1128829640 B/op (-1.320%), final DB 129269760 -> 125472768 B. Rebuild+commit grows 0.314256 -> 0.554150 s / 0.945203 -> 1.439703 s; it is included, not moved outside the measurement. Preserve the slower small sample. Zero begin/drop duration in some rows is a single-sample clock-resolution observation; the benchmark asserts actual deferral.
- The dense local gate supports one new normal O21. Keep the faster H22/O19 as primary historical reference and H23/O20 as secondary; do not choose only the slower reference or rerun either old normal. Binary SHA256 c370e1716b8f4fa4a5bdf9a838434fbefd086bcd52cf4d3f86699774b89764f6; ten-source archive 7e115d369b89235faf628d8d877c485e948cb74f52fb12b1c512a3c67963ca0c. TEMP/codeindex-h24 preserves initial failed tests, fixed checks/coverage, full local replay/DBs, source hashes and pending final evidence. Final normal/fact verification and retain/withdraw decision are recorded below after completion.

### H24 Final full-index acceptance and retention

- O21 completes in 165.754 s, indexer 160.334 s, sampled CPU 291.078125 s and Job peak commit 2689511424 B. Against the faster H22/O19 (171.970 s), wall -3.6146%, CPU -4.2309%, Job -2.6670% (-70.281 MiB); publish 39.703 -> 31.936 s (-19.5628%). Preserve sampled working-set/private increases 2.3823%/2.3690%, process read-transfer +6.1402%, final audit 14.565 -> 15.355 s and resolver 92.597 -> 93.816 s. Process write transfer falls 14.8105%; DB 641155072 -> 631447552 B (-1.5141%). Transfer counters include cached IO; neither them nor the system PagesInput spike proves a particular process caused contention.
- Also show H23/O20 rather than selecting it as the sole, slower baseline: wall 177.889 -> 165.754 s (-6.8217%), publish 41.937 -> 31.936 (-23.8477%), CPU -5.0945%, Job -4.1971%, sampled WS/private -4.0736%/-4.0431%. This is one new full-target run, not repeated controlled causal proof or universal improvement. Do not call all memory metrics lower or equate Job peak with worker Go heap.
- Full persisted logical multisets pass with zero additions/removals: 34733 nodes x30, 164145 edges x18, 2130 import bindings x27, 1082 unit candidates x8 and 3632 full-owner edge candidates x20. Complete diagnostics remain 146 sets/1825121 B/21849 references with correct hashes and no dangling/orphan sets. FTS34733x8, quick_check, FK, endpoint-gap counts, exact reads/calls source chains and all 363 source hashes match. All 46 schema objects (19 indexes/16 tables/11 triggers) have identical SQL; edge index unique/origin/partial flags and xinfo match, and all six from/to/kind query-plan checks use SEARCH indexes. Rebuild cost has not been removed from timing or checks.
- Quality remains 139 partial files, one budget truncation and 2516 missing definitions; the typed StageDiagnostic clone-isolation gap remains outside scope. Keep the slower small local replay and H23's slower O20 result explicit. Full-project indexing is the delivery scope; incremental engine expansion is deferred by user instruction.
- Retain H24 as an independently measured full-index publication optimization. Verification SHA256 fa9ca21d6a1e3e972b84fba2174bb32dae9d2872a65e2ea88e084a4eaa8d977c; two-reference comparison 5f3bff2b598ae32943f39eae9b7e88bdc45b3438c19d07a93d38d3b4f48952c6. Source hashes still match all ten measured Go files. TEMP/codeindex-h24 contains the complete positive/negative/failed-fixture evidence and final decision. O21 is the next normal reference; preserve O19/O20 history. Commit and integrate locally without push or unrelated MGSAST changes.

### H25 Single-lookup target reuse and full-index acceptance

- Start from CodeIndex 0fd25dca/root 9a6bbb3c, with clean module sources and only the pre-existing root MGSAST gitlink difference. Keep one task branch through acceptance. Limit production changes to lexicalLookup in resolver/calltarget/lexical_facts.go plus one 270-line test file; no new package, API, config, cache, schema or analysis revision.
- Preserve all nil/context/lexical/caller guards, decode call.To once after the caller guard, and reuse its Language and Java NodeKind within the same read-only call. Actual lexical Index and Package methods cannot access or retarget the edge; no injected callback exists. Keep query order, name precedence, namespaces, package identity and uncertainty. Recompute on every invocation after retargeting; never retain decoded values across mutable graph windows. Historical H19 worker edgeLanguage 13.85 CPU s and lexicalLookup 9.02 CPU s overlap and only justify investigation, not a current guaranteed saving.
- Freeze the complete HEAD function byte-for-byte except the oracle name. Cover real indexes, language routes, full lookup values, Java type namespace, Go/Kotlin package fallback, malformed/escaped/empty-kind IDs, target versus caller language, successive target changes, complete input/context state and pointer identity, and zero-allocation early returns. Six related packages pass 1173 ordinary and 1173 race test/subtest events, zero failures/skips; six-package vet and diagnostic-entry build pass. lexicalLookup coverage is 100%. No whole-module or waived symlink rerun.
- One 200ms local sample per language/implementation measures the complete lookup including decode and queries, excluding fixture construction. Seven language workloads reduce time 61.19%-77.06% and bytes 61.54%-79.55%. Go: 3031 -> 797.7 ns, 2816 -> 576 B, 69 -> 13 allocations; Java: 3771 -> 962.3 ns, 3344 -> 784 B, 79 -> 15 allocations. There is no historical same-fixture sample; the frozen oracle is a small local control, not a rerun of the old full-project normal baseline.
- Run only new normal O22 against historical H24/O21 with the same frozen 363 files, four parser workers, 75% CPU/12 GiB Job and SQLite budget, observer/overlay off, no concurrent tests/build/DB verifier, cache flush or service shutdown. Wall 165.754 -> 160.780 s (-3.0008%), indexer 160.334 -> 151.980 (-5.2104%), sampled CPU 291.078125 -> 277.546875 (-4.6487%). Job peak 2689511424 -> 2652651520 B (-1.3705%, -35.152 MiB), sampled working set/private peaks -3.2946%/-3.2344%.
- Resolver 93.816 -> 86.336 s (-7.9731%), before semantic 55.089 -> 49.007 (-11.0387%), after semantic 27.577 -> 25.625 (-7.0780%), publish 31.936 -> 31.220, final SQLite audit 15.355 -> 14.944. Preserve slower enrich 1.693 -> 2.029, semantic 11.152 -> 11.703, report 4.120 -> 4.150, checkpoint .073 -> .088 s, some pending operations and read transfer +1.5848%. Outside-indexer wall component 5.420 -> 8.800 s is not attributed to this function. Nested stages overlap; one historical comparison is not causal or universal proof, process transfer is not physical IO, and allocation/Job/WS/private are distinct metrics.
- Full persisted logical multisets remain identical: 34733 nodes x30, 164145 edges x18, 2130 bindings x27, 1082 unit candidates x8 and 3632 full-owner edge candidates x20. Complete diagnostics 146 sets/1825121 B/21849 references, hashes/GC/no dangling/orphan, FTS34733x8, 46 schema objects/index flags/xinfo/all six SEARCH query plans, quick_check/FK, endpoint gaps 0/3725, exact source reads/calls chain and all 363 source hashes pass. Summary remains 270 files/34046 nodes/112439 edges/20 passes.
- Retain H25 using the local complete-path and full-target evidence; O22 becomes the next normal reference. Keep all negative observations and old O21. Quality remains 139 partial files, one budget truncation, 2516 missing definitions and the typed StageDiagnostic clone-isolation gap. Full-project indexing remains the scope; incremental expansion stays deferred. TEMP/codeindex-h25 preserves source/oracle/test/coverage/benchmark/build/normal/full-fact/retention evidence; no failing repair attempt occurred this round.
- Binary SHA256 d0c8e76348a3b6720a0ed51ebe819e1f05c72ecb11d9e463d89fd288513f127e; source archive cb00082ee744a4217b671554d3b0697a71f2cbebf6a2e6e5cde3941c3ac97f94; verification 34102512f46d7157c27dec80340acc4da2f60e01f2018a22c4abe4ae6be6782a; comparison 8a47941ff53860d14d8ca758640b1ee83296ed59ba2c55ce311dbd8cccf8b92d. All measured Go sources remain byte-identical through documentation and final local integration. Do not push or stage unrelated MGSAST changes.

## 2026-11-29 H26 Builtin-shadow local target experiment, withdrawn

- Start from CodeIndex bd86c189/root 75f9ccb2 and keep the same task branch through acceptance. The candidate changes only lexicalBuiltinShadow in resolver/calltarget/builtin_shadowing.go and adds a 227-line frozen-oracle test/benchmark. Decode call.To once within the read-only predicate, preserving nil behavior, construct gate, language/type decisions, receiver/import handling and all lookup/short-circuit order. Independent review confirms callees cannot retarget the edge. resolveVisibleSourceCallable and the accepted H25 lexicalLookup remain unchanged. No API, cache, schema/revision, graph range, round, budget or incremental-engine change.
- Freeze the complete bd86c189 predicate byte-for-byte except its name. Test 26 explicit scenarios, malformed/escaped/empty-kind/resolved IDs, target-versus-caller language, successive target changes and complete edge/context immutability. Candidate six-package ordinary and race runs each pass 1211 tests/subtests with zero failures/skips; six-package vet and diagnostic build pass. Predicate coverage 100%, calltarget package statement coverage 82.4%. Old and new predicates both call accepted H25 lexicalLookup, avoiding double-counting H25 gains.
- One 200ms full-predicate local sample per scenario includes decode and all queries, with fixture construction outside timing. Go 4707/3968/95 -> 3700/2688/63 ns/B/allocs; Java unknown source 3999/3296/86 -> 2928/1696/46; C++ qualified 5419/3008/80 -> 4855/2368/64; Kotlin import 11955/5552/105 -> 8754/3760/69. Preserve PHP construct 607.5 -> 767.5 ns (+26.34%), unchanged 320 B/8 allocations. Nil 2.085 -> 1.699 ns, zero allocations both sides. Local single-sample gains do not establish whole-index retention.
- Run only new normal O23 against historical accepted H25/O22. Keep frozen 363 files/16244017 B, four parser workers, 75% total-system CPU/12 GiB Job cap, four SQLite readers/8 MiB cache each, worker observer and CPU overlay off. Do not rerun an old normal, flush caches, stop the existing server or overlap measurement with tests/build/DB verification. O22 -> O23 wall 160.780 -> 172.662 s (+7.3902%), indexer 151.980 -> 163.026 (+7.2681%), sampled CPU 277.546875 -> 283.109375 s (+2.0042%). Job peak 2652651520 -> 2680418304 B (+1.0468%, +26.480 MiB); sampled WS 2603524096 -> 2614358016 (+0.4161%), private 2658344960 -> 2667335680 (+0.3382%). Read transfer -1.4487%, write transfer +0.0097%; DB 631345152 -> 631398400 B, no logical fact growth.
- Resolver 86.336 -> 91.377 s; before semantic 49.007459 -> 52.629049, semantic 11.703 -> 12.265, after semantic 25.624744 -> 26.483115. Nested contracts 18.263 -> 19.062 and memory audit .392 -> .452. Parse 13.101 -> 14.561, enrich 2.029 -> 2.411, publish 31.220 -> 35.291, final SQLite audit 14.944 -> 14.865, report 4.150 -> 4.288, checkpoint .088 -> .078. Outside-indexer wall difference 8.800 -> 9.636 s is unassigned. Nested stages overlap. Minimum available memory is 38.879 -> 41.395 GB; system paging/disk counters do not identify another process. Several unchanged stages are slower, so this one historical comparison cannot attribute all regression to the predicate or environment. Allocation, Job, sampled WS/private and physical IO remain distinct.
- Full logical multisets pass: 34733 nodes x30, 164145 edges x18 (exclude only auto edge ID), 2130 bindings x27, 1082 unit candidates x8 and 3632 full-owner edge candidates x20. Full ordered diagnostics 146 sets/1825121 B/21849 references, hashes/GC, FTS34733x8, 46 schema objects/index flags/xinfo/six SEARCH plans, quick_check/FK, endpoint gaps 0/3725, both exact-position facts in the route-handler-service chain and all 363 source hashes match. Summary remains 270 indexed files/34046 nodes/112439 edges/20 passes. Keep 139 partial files, one budget truncation, 2516 missing definitions and the typed StageDiagnostic clone-isolation gap; passing pairwise facts is not complete analysis or global determinism.
- Decision: withdraw H26. No whole-target metric supports retention despite local allocation gains; this does not prove the technique universally invalid. Preserve both candidate files/patches, binary identity and every raw test/benchmark/normal/verification result before restoring builtin_shadowing.go exactly to bd86c189 and removing only the candidate-specific oracle/benchmark. Accepted H25 and all preexisting tests remain. Final restored tree passes 1173 ordinary test/subtest events and six-package vet, zero failures/skips; distinguish that final run from candidate race 1211. No whole-module suite or rerun of the eight previously waived symlink tests. Continue using H25/O22 as the accepted reference.
- TEMP/codeindex-h26 source archive 5c35accdf73534561670df9938faf18e2156c8e3f622e9648f5ff36ca29c79c0; measured binary 5a94bd9b7bf72f732276cd72eaf0d4ebdc1e8bc45d426a107633089f6ecaec27; full verification 67e0742cb89f8950a3bacc184d80a37b20f494fa489741875019fff46e4938d8; comparison bf515384be187b9fcc682d38008a8bd589d0013a96bad6471e972f7083c843db; summary 9a992eed97de9d8e2596e8545de1e9b99692099fa6589c0836797efb9810af0c. Measured source 52bbb60a3446718125dfed42e828d3a04b47462cbb8ddac6bb3723836c2d0bd7; restored production 02cdcbaa2d257bf3c4c0ca582f3a977265f16f21bb3101fb73482e65436b3af3. Do not misidentify the restored source as the measured O23 binary. retention-decision.json preserves that distinction. Two inspection-command failures occurred before file execution/access; use complete UTF-8 Python heredocs and do not pass PowerShell cmdlets as executables through RTK. Preserve shell-command-note.txt rather than repeating those command forms.
- Update the existing shared ledger/plan/catalog, then commit documentation and integrate locally without push or unrelated MGSAST pointer changes. The broader performance plan remains open; inspect final SQLite audit, contracts or outer worker costs as separate evidence-led candidates, without silently implementing them in H26.

## 2026-11-29 H27 Snapshot-local audit classification experiment, withdrawn

- Start at root `44407f0` / CodeIndex `c7bc4a6c` and keep one task branch through acceptance. The authoritative final stage is AuditGraphContext -> auditStreamContext -> SQLite full-row streamer, not qualitybaseline or ValidateScopeIntegrity. Streaming, thin endpoint nodes and raw diagnostic JSON caching already exist. Limit this batch to final auditing; leave contracts and incremental expansion open.
- First replay existing O22 read-only once with a TEMP-only 150-line Go overlay, embedding Store and overriding only streaming timing. Preserve the same read transaction/bind, complete node/edge SELECTs, diagnostic cache, scanners, hashes, access normalization, authoritative callbacks and Err/Close ordering. No warmup or forced GC; OpenReadOnly defaults/no Job cap differ from normal index budgets. DB SHA stays unchanged. Full old audit is 8.2285545 s, node/edge scans 2.3087143/2.9174282, Next 1.4759544/.7976359 and visitors .0866869/.5739641. Scan dominates; repeated classification is a bounded part of the total.
- Candidate production changes only errors.go and audit_stream.go (9 additions/4 removals). Extract the unchanged public validator body into a private helper with caller-owned endpointClasses; the public entry still makes fresh classes per batch. One synchronous audit owns one pure full-ID classification map, still validating each edge immediately. Preserve public all-projection -> all-canonical -> all-existence ordering, stream first-error order, every nodes lookup/candidate search, scope/projection/ownership checks, CloneEdge and cancellation. No Store/global/cross-audit state, API, schema/revision, budget, pass-count or graph-range change. Added memory is O(unique full endpoint IDs), including unresolved IDs.
- Freeze the complete prior audit byte-for-byte except its name, and verify the private validator body equals the old public body minus only the moved map creation. A 369-line candidate test covers complete error text/errors.Is, early endpoint before later projection, guards/cancellation/stream failures, reused edge buffers, later target/meta changes and fresh audits after node deletion/restoration. Normalize valid fixtures using existing access-scope normalization before clone/purity checks and outside benchmark timing. Candidate six-package normal and race each pass 1,086 tests/subtests, no failures/skips; vet for all six packages and diagnostic build pass. All three changed functions have 100% statement coverage. Graph-store whole-package coverage 72.0% and six-package aggregate 73.4% are recorded, without claiming all packages meet 80% or a full-module suite passed.
- One 200 ms complete old/candidate audit benchmark includes strict node validation, all edges and binding ownership, excluding construction. Repeated 16 nodes / 2,048 edges: 1899246 ->118866 ns,1817651 ->24080 B,28828 ->275 allocations. Unique 4,096 nodes / 2,048 edges with no shared endpoints:6513094 ->6401225 ns (-1.718%),5776630 ->6213142 B (+7.557%),73583 ->73631 allocations. Do not extrapolate the highly repetitive case or hide unique-ID memory cost.
- Same complete O22 DB candidate replay 7.8588721 s (-4.4927%), edge visitor .5739641 ->.1983231 (-65.4468%); TotalAlloc 7,089,904,408 ->6798288344 B (-4.1131%), mallocs 34,134,612 ->31103936 (-8.8786%), natural GCs 354 ->344. Preserve node total 3.8713556 ->3.8794139 and edge scan 2.9174282 ->2.9309305 s regressions. End-of-audit HeapAlloc 83,850,264 ->119444128 B is read immediately after the audit returns, with GC running naturally; it is not peak memory/retained-heap proof or Job telemetry. Per-row clocks add diagnostic overhead; local replay is not an old full-index baseline rerun.
- Run only new normal O24 vs accepted historical H25/O22, not withdrawn O23. Keep frozen 363 files / 16,244,017 B, 4 workers, 75% total-system CPU / 12 GiB Job and SQLite 4 readers / 8 MiB cache each, worker observer/overlay off. Do not overlap normal measurement with tests/build/DB verification, flush caches or stop the original service. Wall 160.780 ->170.101 s (+5.7974%), indexer 151.980 ->161.191 (+6.0607%), sampled CPU 277.546875 ->282.156250 (+1.6608%). Job 2,652,651,520 ->2761568256 B (+4.1060%), sampled WS 2,603,524,096 ->2681970688 (+3.0131%), private 2,658,344,960 ->2737291264 (+2.9698%). Read/write transfer -0.7571%/-0.0206%; DB 631,345,152 ->631279616 B, no logical fact loss.
- Target final SQLite audit 14.944 ->15.313 s (+2.4692%), resolver 86.336 ->92.737, pre-semantic 49.007459 ->52.853675, semantic 11.703 ->12.339, post-semantic 25.624744 ->27.544051. Nested contracts 18.263 ->19.965, memory audit .392 ->.527. Parse 13.101 ->13.289, enrich 2.029 ->2.094, publish 31.220 ->32.678, report 4.150 ->4.892, checkpoint .088 ->.066. All 20 pre-semantic operations increase; nested stages overlap. Outside-indexer wall 8.800 ->8.910 s is unassigned. Minimum system available memory 38.879 ->37.177 GB, PagesInput peak 2,854 ->8823/s and system disk-write peak 10.263 ->452.447 MB/s have no process attribution. One historical comparison cannot blame the candidate or another process for all differences; process transfer is not physical IO.
- Complete logical multisets match: 34,733 nodes x 30, 164,145 edges x 18 excluding only auto edge ID, 2,130 bindings x 27, 1,082 unit candidates x 8, 3,632 full-owner candidates x 20. Ordered diagnostics 146 sets / 1,825,121 B / 21,849 references, hashes/GC, FTS 34,733 x 8, 46 schema objects/index flags/xinfo/six SEARCH plans, quick_check/FK, endpoint gaps 0 / 3,725, both exact-position facts in the route-handler-service chain and 363 source hashes pass. Summary remains 270 indexed files / 34,046 nodes / 112,439 edges / 20 passes. Keep 139 partial files, 1 budget truncation, 2,516 missing definitions and typed StageDiagnostic clone-isolation gap.
- Decision: withdraw H27. Local full-audit gains did not establish normal-target audit/wall/CPU/peak benefits. Archive all three measured files and patches, binary, tests, replay and O24 facts before restoring both production files exactly to c7bc4a6c and removing only the candidate test. Keep all preexisting tests/H25 and accepted normal O22. Restored six-package ordinary passes 1,050 test/subtest events, vet for all six packages passes, no failures/skips; distinguish final 1,050 from candidate race 1,086. No full module or rerun of the eight previously waived symlink tests.
- TEMP/codeindex-h27 binary a10c5e54aad7e0bc60dee024c60e721db9d3686af29c12aa108ca51b2e84fe88; source archive b8ba887996917cb2f3d0eee0335861660eb9640462a1177cc4354feef6f5d67b; full verification 462ba7f1b2052b7bdaca1d428ee183c425e2151085b21758a25a1da8b06069ed; comparison b95c0eff3b121b031873d471ff161809bb55cc1c7a186fc96bdb736286c7578c; summary f579d329f0855996b52f06d59b17a1809769e5dabc98d119f78dc44568cf4625. oracle-proof, replay-comparison and retention-decision retain measured versus restored identities. Unexecuted draft-runner report-key/CPU-option mismatches were discarded before use; actual acceptance uses run_replay.py and frozen Go overlay. Preserve experiment-preparation-notes.txt to avoid repeating that draft. Future audit work should measure dominant complete-row decode/diagnostic transport/hash/normalization costs while retaining per-row corruption checks and mutable-value isolation. Shared ledger/plan/catalog record withdrawal; integrate documentation locally without push or unrelated MGSAST changes.

## 2026-11-29 H28 Audit decoding, contracts and constructor cost gates; no production candidate

- Start from root 9dc9ed8d / CodeIndex aab01005 with all Go sources still at accepted H25. Keep one task branch and evaluate the planned audit -> contracts -> outer-initialization sequence. No candidate passes the benefit/evidence gate, so do not modify production or repository tests, build/run O25, repeat an old full-index baseline, or claim a new speedup. H25/O22 remains the normal reference (160.780 s).
- Run one TEMP-only authoritative read-only audit with full SELECTs, read session/bind, Rows.Scan, existing decoder/cache/every-reference SHA, independent normalization, callbacks and Err/Close behavior intact. It passes and scans/visits all 34733 nodes and 164145 edges. Main DB SHA before/after is equal; hashes exclude WAL/SHM and prehash warms the file cache. Default OpenReadOnly/no Job and timer overhead differ from normal indexing. Do not compare its 7.9489318 s directly with normal O22 final-audit 14.944 s as a speedup.
- Node/edge Scan totals 4.9602066 s. Disjoint components include raw UseNumber 1.3621919, typed alias body .6293815, decoder remainder .7776964, diagnostic SHA .7177844, diagnostic normalization .6694321, two default-ID derivations .1195459, Extra copy+normalize .1092196 and miss-only diagnostic JSON .0085191 s. Nested parents must not be added. The two small regions are removal ceilings, not attainable savings; stop the tiny Extra/ID candidates before production. The TEMP 271-line frozen-oracle draft is neither compiled nor run and is not a retained test.
- Diagnostics have 21849 references, 21703 raw-cache hits and 146 misses / 1825121 unique input bytes; repeated input totals 1686068860 B, not physical IO. TotalAlloc 7090009072 B / mallocs 34134610 / natural GCs355 are whole-audit cumulative observations, not per-stage allocations, retained heap or process/Job peaks. Keep every-row hash validation and independent mutable diagnostic values. JSON case folding, duplicate/null/error offsets and partial receiver state prevent casually merging both decoders. No normalized-template sharing or global clone change is made.
- Read existing H16 CPU profile only: Resolve cum24.31 CPU s, read-session18.78, route binding5.05 (including read-session2.49), routeNodesInScope1.48, providersFromEdges.18, all historical nested samples. H19/H20/H22/H23 already changed clone/decode/allocation internals; this is not current H25/O22 savings evidence. Do not retry withdrawn H16 sharing or build a cross-route index from intuition alone. Reject and do not execute final-O22-DB -> memory -> contracts replay: final facts are already bound/canonicalized and generic JSON types differ from the real typed diagnostic input. A current resolver profile with valid intermediate input is the next evidence prerequisite.
- O22 wall-indexer is8.800 s; open-store-complete -> layout-start is8.1976062 s around registry/indexer construction and adjacent overhead. Both audits are already inside indexer and no duplicate post-generation final audit is found. Parent timing excludes later heap/report/poll waits. The constructor gap is not proven OS-process startup or removable work.
- Run two sequential TEMP-only constructor tests, each once, not a repeated normal sample: first registry.1626017 / indexer5.1454939 s (semantic manager5127 ms); second provider-detail registry.1701858 / indexer5.1991429 s (manager5180 ms). Both open/close fresh private empty stores, never call IndexCtx/layout/source scans and have no normal Job/IPC. The second preserves exact provider construction, HealthCheck and Available invocation counts/order with aggregate timers.
- Detail includes35 construction attempts (5 SCIP nil), 30 distinct registered providers with one deep health check each: total4.9767312 s, construction.0915285 s, registration-log Available.110888 s. Slowest checks: omnisharp1.9114251, scip-go.5777780, intelephense.4197406, bash-language-server.3874288, kotlin-language-server.3057291 s. First health results are already cached. Available and deep health are different (typescript-language-server is available but unhealthy due to missing tsserver), so neither can replace the other. No duplicate expensive deep check is established. Cross-task caching, target-language-only/lazy initialization or concurrent registration changes readiness, invalidation or external timing; none is implemented as a no-behavior-change optimization.
- All three TEMP diagnostic tests pass. No production/test code changes require new ordinary/race/vet, whole-module or waived-symlink reruns; do not call these three diagnostics full regression. All module Go sources remain unchanged, the original service is untouched. Existing 139 partial files, one budget truncation,2516 missing definitions and typed StageDiagnostic clone-isolation gap remain; incremental expansion stays deferred and the larger plan is open.
- TEMP/codeindex-h28 retains frozen overlays, source hashes/manifests, original logs, exclusive timing/interpretation, historical profile review, outer timing boundaries, provider records and retention-decision.json. P0 report eac2a7f04ce09a63bd2d492c6a8ec7a9b66ff033c2e2753087613c7ae2b3d345; instrumentation patch1b79481be36891bd45cb36deace95dea81f0f786ac716ea451a0f75161f3bfe1; provider report17136d4193942164186841ebe1853a4cd19c89e119a91af662e604f88c94988a. Prepared normal runners and the Extra test draft were not used. Failed preparation commands were outside measurements; preserve their records and use UTF-8 Python heredocs/argv instead of nested PowerShell quoting or implicit console decoding. Maintain existing four records and integrate documentation locally, without push or staging unrelated MGSAST state.

## 2026-11-30 H29 Stream unified ToNode fields; retain CPU efficiency with explicit peak cost

- Profile one current pre-candidate worker with a TEMP-only CPU overlay, never the memory observer: 266.35 sampled CPU seconds include unified ID decode 35.71 and bracket splitting 9.78 (nested). Resolver includes 22.52/6.31. Pending work is10.99 with context10.86, but lexical loading, edges/sorting and write/error visibility prevent casually deleting or sharing that context. Keep the original service and do not retry withdrawn H16.
- Production changes only Parser basetypes/tonode_encoder.go (316 lines). One private bracketFieldIterator replaces the complete decoder parts slice; collect all five base fields before decoding and consume extensions in original order. Existing splitBracketAware shares the scanner and preserves n/remainder/trailing-empty behavior. The strict decoder still re-encodes and compares exact ID bytes. No API, cache, unsafe, schema/revision, budget, round, range or incremental-engine change. Unlike withdrawn H09, there is no capacity guess or full intermediate slice.
- Freeze the complete old decoder except its name/legacy-splitter call. Full raw/strict/public ToNode and concrete error/text/sentinel comparisons cover37 seed forms, malformed/escaped/duplicate/overflow cases, min/max n, mutable ArgCount isolation and concurrency. Keep preexisting H09 tests. Parser ordinary/race each pass1227 test/subtest events; six CodeIndex packages ordinary/race each pass1902, all zero failures/skips. Parser/CodeIndex plus diagnostic entry total eight packages pass vet. Five-second/four-worker decoder and old-splitter fuzz execute267480/470629 inputs. Changed decode/next coverage100%, split90%; basetypes whole-package75.9% remains below80%, not a whole-module acceptance claim. Do not rerun or count the eight user-waived symlink tests.
- One200ms complete strict-decode local old/new pair includes canonical re-encoding, with construction outside timing. Six valid cases improve8.13%-24.25% time and5.71%-49.60% bytes. Go781.8/1000/11 ->608.4/504/6 ns/B/allocs; all-fields1921/2372/27 ->1711/1362/21; Java676.2/1024/13 ->512.2/528/8; C++462/488/9 ->365.6/248/5; Kotlin773.5/1057/16 ->636.1/560/11; long-escaped12229/17719/27 ->11235/16708/21. Empty remains zero allocation. These local values are not worker peak or cumulative allocation measurements.
- Run only new normal H29/O25 vs historical accepted H25/O22, never rerun the old whole index or use withdrawn O23/O24 as primary. Freeze363 source files/16244017B, four parser workers,75% total-system CPU/12GiB Job and SQLite4 readers/8MiB each; no CPU/memory observer or overlay, concurrent tests/build/DB verification, cache flush or original-server stop. Wall160.780 ->160.880s (+0.062%, effectively flat), indexer151.980 ->151.958; sampled tree CPU277.546875 ->262s (-5.602%), resolver86.336 ->82.915 (-3.962%). Preserve publication31.220 ->33.934 (+8.693%) and final SQLite audit14.944 ->16.591 (+11.021%) regressions. Job2652651520 ->2734993408B (+3.104%, +78.527MiB), sampled WS/private +2.221%/+2.172%. No normal whole-worker TotalAlloc was measured. Changed system counters have no process attribution; a single historical sample cannot assign every difference to the patch or host.
- Complete logical multisets pass:34733 nodes x30,164145 edges x18 excluding only automatic edge ID,2130 bindings x27,1082 unit candidates x8,3632 full-owner candidates x20. Ordered diagnostics146 sets/1825121B/21849refs, hashes/GC, FTS34733 full projection,46 schema objects/index flags/xinfo/six SEARCH plans, quick_check/FK, endpoint gaps0/3725, exact route-handler-service facts and all363 source hashes match. Preserve arrays, Count, duplicates and multiplicity; the existing Python decimal comparison is not arbitrary-precision JSON proof. Summary270files/34046nodes/112439edges/20passes and139 partial/one budget truncation/2516 missing definitions/typed StageDiagnostic clone-isolation gap remain.
- Retain the minimal scanner work reduction as CPU efficiency, with wall gain unproven and the bounded +78.527MiB observed Job cost accepted under unchanged12GiB. No overall acceleration or peak-memory reduction claim. Keep faster-wall O22 and current-code O25 as dual future references. Do not repeatedly sample for a positive wall result; leave other performance/semantic candidates open and incremental expansion deferred.
- TEMP/codeindex-h29 retains P0 profile, original/frozen source proof, all checks/fuzz/coverage/benchmark logs, candidate archive, sole O25, comparison/full verification and retention-decision. Binary d38b502f02f59db8cf7fe07d4000596b316c4fe8b10214c0417ba132268eaf68; source archive7e74ac068627ed4b9fe0eb5dc19d0ba100e3ed7a9c93ee9dbd73d6b241bf67ff; verification d85b9186faea48d0984b16d18405e1bcf6a50614bc8ae4058ee466ed6d860d55; comparison cfd027aed6d2fb9506944f83e939cbc87349ddf03dcec491b6f9db558dd0d004. Shared full history remains ../TODO/索引性能优化历程与对比记录.md. Preparation errors (strict old-server preflight then precise command/PID/creation-time allowlist; empty-stdin Python interrupted before writes) are outside measurements and recorded to avoid repeating them.
- Integrate only measured Parser code/tests and existing performance records locally; CodeIndex Go remains H25. Restore Parser's original fix/value-quality-and-index-performance target, CodeIndex main and root master only at final integration. Preserve BOM/line endings, all measured Go hashes, original MGSAST gitlink index state and the old server. No push.

## 2026-11-30 H30 Bounded diagnostic JSON scratch in publication; retained

- Reuse H29 CPU evidence for publication costs; transactions, prepared writes, validation, H24 index deferral and checkpoint remain. Do not retry the withdrawn H11 duplicate-edge SELECT candidate. One current accepted-H29-binary memory P0 uses the existing natural-GC observer, no forced worker GC: elapsed152.997s is diagnostic only, not normal comparison. First observed Job high-water2757402624B is at76.5s during semantic, before publication101.183s; publication does not increase it. Heap readings at different GC points do not establish live peak causality.
- Publication runtime.TotalAlloc delta3978261208B demonstrates churn. Natural-heap post-minus-pre samples lag GC and differ from exact MemStats; old diagnostic Marshal result-copy attribution is about1648.44MiB, not an exact obtainable saving. Edited-source pprof listing mismatch is excluded; archived old source and raw line/peek attribution are retained.
- Modify only graph_sqlite/node_diagnostics.go in production. A private nodeWriteStatements-owned bytes.Buffer/Encoder replaces repeated Marshal result-slice allocations, with default JSON/HTML behavior and exactly one terminal newline removed. Every present value still encodes once before hash/seen, including mutable/custom-Marshaler hits; rest-Meta encoding, errors, scope/ID state and synchronous SQL order remain unchanged. Borrowed bytes never escape synchronous use. Reset after every operation; discard capacity above1MiB. This is a retention cap, not single-encode or process memory control. No encoded-result cache, API/schema/revision/config/range/budget/pass/incremental change or new package/dependency.
- Freeze full old encodeMeta and insertNodeLocked only in two responsibility-scoped test files (385/298lines); inverse replacement proves original bodies unchanged. Differential bytes/errors/state/DB rows cover nil/typed nil, RawMessage/invalid values/custom side effects/rest errors/cancellation/closed-statement recovery/mutable values. Real AddBatchContext validates raw blobs/digests/payload and complete GetNode Meta after scratch reuse, large/small transitions and caller mutation. Keeping a frozen test oracle is deliberate verification, not a second production encoder.
- Seven targeted-package ordinary/race commands each pass1984 test/subtest events, no test failures/skips; shadow's no-test package status is recorded separately. Eight packages pass vet. Five-second/four-worker fuzz executes73547 inputs. Three changed functions have100% coverage; SQLite81.5%, seven-package75.6% does not satisfy a blanket80% claim. No whole-module or eight user-waived Windows symlink reruns. Ordinary tests precede a benchmark-only metric-location/fifth-scenario update; final benchmark bytes are compiled by race/vet/fuzz/benchmark, with unchanged production/tests and exact hashes recorded.
- One200ms complete transactional benchmark compares prepare/normalization/encoding/hash/seen/bind/SQL/close/rollback, fixture creation and full DB/FTS warmup equality outside timing. Small repeated time/B -1.426%/-46.985%;64KiB message repeated -15.409%/-94.737%; unique -.318%/-43.215%; absent -1.264%/-.021% with unchanged allocation count; over-limit time+.136%,B-19.731%.64KiB refers message; three ordered diagnostics including duplicates/Count yield approximately192KiB payload. Local B/op is neither worker TotalAlloc nor retained/process/Job peak.
- Run only new normal O26, no overlay/worker CPU/memory observer, same363files/16244017B,Go1.26.4,four workers,75% total-system CPU/12GiB Job,SQLite4readers/8MiB each. Keep original service with exact PID/command/creation allowlist; no concurrent tests/builds/DB verification or cache flush. Preserve primary historical O22 and secondary current-code O25, not withdrawn slow references.
- O22/O25/O26 wall160.780/160.880/156.531s; indexer151.980/151.958/147.602; sampled CPU277.546875/262/255.328125s. O26 vsO22/O25 wall-2.643%/-2.703%,CPU-8.005%/-2.547%. Publication31.220/33.934/31.234s is flat vsO22 and-7.957% vsO25; final audit14.944/16.591/14.728s. Preserve resolver86.336/82.915/83.125s and semantic11.703/11.023/11.736s regressions vsO25; nested stages cannot be added. Normal whole-worker TotalAlloc is unmeasured; one historical pair cannot assign all stage/wall/CPU changes to the patch or host.
- Job2652651520/2734993408/2679148544B: O26 +25.270MiB vsO22, -53.258MiB vsO25. Sampled WS2675826688B/private2730713088B are higher than both (vsO22 +2.777%/+2.722%,vsO25 +.544%/+.539%). DB631418880B is+73728/+49152B despite equal facts. Read7417238439B decreases,write1374042424B slightly increases. No claim of universal peak reduction; system disk/paging counters have no per-process attribution.
- Direct O22/O26 full logical multisets match34733nodes x30,164145edges x18 (only auto edge ID excluded),2130bindings,1082unit candidates,3632full-owner edge candidates. Ordered diagnostics146sets/1825121B/21849refs, every-reference hashes/GC,FTS34733,46schema objects/index flags/xinfo/six SEARCH plans,quick_check/FK,endpoint gaps0/3725,exact AST-resolved route-handler-service chain and363source SHA all pass. O25 logical equivalence is transitive via hash-guarded existing O22/O25 proof; metrics read directly for each. JSON arrays/Count/duplicates/multiplicity retained; Python decimal oracle remains not arbitrary-precision proof.
- Summary270files/34046nodes/112439edges/20passes,139partial/one budget truncation/2516missing definitions and typed StageDiagnostic clone-isolation gap remain. Retain the minimal allocation reduction with complete gates and sole normal improvements, not a universal causal speedup or all-metric memory reduction. O26 becomes current implementation reference; keepO22/O25 historical. Next evaluate semantic high-water or contracts on valid intermediate input before selecting one candidate; whole-index priority and deferred incremental expansion remain.
- TEMP/codeindex-h30 retains all original artifacts, commands/source hashes, oracle proof, P0/profile analysis, five benchmark pairs, candidate archive,soleO26,comparison/full verification/retention decision. Binaryac4e9feb2cb6a942950afc7bac1e10a85b26d0df1239427c80e5afdcdbc70361;archive6f128625e0d0d53bd807cc2ddc469a3abf5db378bccf4d39f9cb38557963e42a;verification57a2e08c702a705910a50d22c10e68bfd398f38561c0e1b9ecc4e805b75c4a3e;comparisonbef2a343ef0fbe28e363328bc06901db6682d28591ddda76fe00d948bee87b75. Unquoted coverprofile first command failed at argument parsing; explicit Python argv normal-fixed passes. Preparation errors remain outside normal measurements. Maintain existing four records; integrate CodeIndex/root locally, preserve Parser/Semantic/MGSAST and the original MGSAST gitlink mismatch, no push.


## 2026-11-30 H31 Reproducible diagnostics and indexed read snapshots

- Add cmd/indexdiagnostic/run.ps1: fixed GOWORK=off, empty GOFLAGS, stable Go caches, CGO/toolchain path, one fresh output, source hashes before/after, build identity/dirty modules, available memory and 75% CPU/12GiB Job settings. Restore changed process environment on exit. Profile mode is explicit; normal mode clears worker observers. No historical binary rerun.
- Add opt-in CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE in the diagnostic worker only, with exclusive evidence creation. Reuse the existing natural-GC memory observer. P0 TEMP/codeindex-o28-profile is instrumented (174.289s), not a normal baseline: 304.14 CPU sample seconds; contracts 19.37 CPU seconds, of which CloneContext 15.93; cumulative worker TotalAlloc63312526032B,268GCs,PauseTotalNs71754000. GC pause alone does not explain wall variation.
- Fast copies apply only to WithContextReadSession. Copy existing shard indexes and accounting, remap each node/edge once to an independent deep copy, preserve adjacency pointer identity, ordering, position maps, stored hash keys, metadata isolation and snapshot namespace. Retain node/edge/endpoint validation and cancellation. No cross-run cache or graph mutation bypass; writable CloneContext keeps its original canonical rebuild/deduplication path. This benefits contracts and repeated resolver read sessions without changing pass count or budgets. No new public API or dependency.
- Early broad CloneContext candidate O29 (163.424s,260.359375 sampledCPU seconds) was not retained: it mixed writable-clone semantics with the read optimization and omitted rebuild validation. Narrow to validated read leases before final acceptance. The initial invalid-fact regression wrongly expected an empty Origin to fail ValidatePersistedEdges; source inspection showed this validator rejects projection facts, while provenance checking is a separate contract. Replace the test with MetaQueryCandidateBranch, not weaker production validation. No repeated Origin-based fix.
- Sole final-code normal O30:155.038s,256.453125 sampledCPU seconds,Job peak2653126656B. Parse13.748s,resolver81.419s,contracts14.022s,publish30.810s,final audit16.462s. Versus recent O27:165.824s/263.03125CPU/2749427712B gives -6.50% wall,-2.50% sampledCPU,-3.50% Job peak. Versus historical O26:156.531s/255.328125CPU/2679148544B gives -0.95% wall,+0.44% sampledCPU,-0.97% Job peak. Small historical wall difference is not universal causal speedup. O27 used workspace build; O30 restores historical off mode, so O27 comparison includes build/environment differences.
- O27/O30 canonical JSON logical multisets equal:34733 nodes,164145 edges(excluding auto row IDs only),146 ordered diagnostic payload sets,2130 import bindings,1082 unit candidates,196 constants and3632 full-owner edge candidates. Code-scope difference is indexed_at only; diagnostic sample multiset including multiplicity matches (ordering differs). Quality270files/34046nodes/112439edges/20passes,139partial/one budget truncation/2516missing definitions unchanged. Final graph checks,SQLite quick_check and foreign_key_check pass. Worker observers absent in O30 normal run.
- Full targeted (not short) tests pass for memory,contracts,pipeline,diagnostic,calltarget,dataflow/externalflow,indexprep,graphboundary,SQLite; memory/contracts/pipeline/diagnostic race and vet pass. New snapshot functions80-100%,CPU wrapper90.9% statement coverage. Existing whole-package coverage remains64.3% memory/67.8% diagnostic; no claim of package-wide80% or workspace-wide tests. Runner syntax and real profile/normal invocations pass.
- Evidence: TEMP/codeindex-o28-profile; intermediate TEMP/codeindex-o29-normal; final TEMP/codeindex-o30-final, binary SHA256c1701aedf9244b8a8c43267140fe1770dcb6d0dce91711638f87a4d5b23a6f4a. Source frozen under TEMP/codeindex-main-perf-7r_0c1iw/source (363files,16244017B). Source/code changes remain local and uncommitted. Existing partial analysis, budget and typed diagnostic cloning limitations are not repaired by this performance change; incremental indexing remains deferred.

- Final inventory detected an external concurrent edit to graph_sqlite/node_diagnostics.go at10:12:43, after O30 binary build10:10:44 (sha256 replaced by parser/contenthash). This task did not modify or revert it. O30 metrics certify the retained binary, not that later working-tree edit; SQLite targeted tests ran after the edit and passed. Add build-input fingerprints before build/after measurement to the runner so future concurrent Go/config/module changes invalidate stable-source acceptance. Runner guard was checked separately without rerunning the performance workload. Nested PowerShell command quoting initially failed before execution; structured subprocess argv avoids that transport issue.


### 2026-11-30 H31 P0/P1 closure

- Reviewed the concurrent node_diagnostics contenthash edit: Size and Sum256 delegate directly to crypto/sha256, preserving digest bytes, length, storage keys and validation. Keep it as a separate reviewed refactor commit; no claim that historical O30 measured that later edit.
- Runner harness covers eight cases: normal clears observers, profile sets both, same-count source modification, added source, changed build input, failed build, existing output and output under input. Verify the specific error for each rejected case, all changed environment variables and working-directory restoration. Acceptance markers remain pending until all checks pass; failures record rejected instead of leaving a successful summary as acceptance. Git filename quoting disabled for the build manifest.
- Read snapshot regressions exercise concurrent atomic batches, an open lease during writes and ReplaceFromContext, preserved snapshot identity, nested metadata/candidate isolation and independent writable indexes. All checks use local hardcoded isolated unit data; no new shared fixture, cache, public API or production subsystem.
- Full-mode targeted tests pass: memory,diagnostic,SQLite,contracts,pipeline,calltarget,dataflow/externalflow,indexprep,parser/contenthash. Applicable memory/diagnostic/SQLite/contracts/pipeline race and targeted vet pass; runner harness passes. No workspace-wide suite or additional project benchmark requested or run. P0/P1 changes and H31 implementation are committed locally; unrelated MGSAST work is excluded.

## 2026-11-30 managed isolated index workers

- Replaced worker_windows.go and worker_unix.go with worker_managed.go. processkit owns creation, interactive stdio, waits and tree cleanup. Windows CPU hard caps, job commit limits, peak accounting and memory-limit classification are retained.
- Windows resource policies are configured before execution through processkit creation-time Job assignment. The old Start-then-AssignProcessToJobObject race is removed.
- Native policy-query assertions moved into processkit; CodeIndex retains actual CPU/memory enforcement and descendant-cancellation tests. No policy enforcement test was removed.
- Added actual RunWorkerMode subprocess dispatch to package TestMain. Real GenerateWithWorker, UpdateWithWorker, cancellation, native fallback, protocol/configuration failure and copy-boundary tests cover the host adapter.
- runWorker joins cleanup errors even when the primary return is cancellation, malformed output or a worker error. Existing unsupported-platform errors are preserved.
- Targeted indexprep tests pass at >=80% complete-package coverage. Applicable race tests include real dispatch and descendant cancellation; CPU/memory hard-cap measurements run without race instrumentation to preserve their measurement contract.

- Final indexprep complete-package coverage is 80.3%; JSON timing records show no new individual lifecycle test above 10 seconds. The final read-only service/fixture process snapshot is empty after excluding the query process.


## 2026-11-30 processkit v0.2.0 API consolidation

- Invocation owns Limits and HideWindow. Run, Start and StartStdio retain distinct execution contracts and share one internal lifecycle implementation. Removed the parallel startup entry points and their redundant options type; no compatibility shims remain.
- This supersedes the v0.1.10 positional-layout compatibility decision. Keyed Invocation literals are required when migrating positional literals; Runner and AsyncRunner method sets remain unchanged. Resource enforcement, fail-closed Windows Job creation, bounded cleanup and platform guarantees are unchanged.
- Parser, Semantic, CodeIndex and MGSAST require v0.2.0 with the existing adjacent-source replacements. API growth rules are recorded in the workspace AGENTS.common.md.
- Verification: go test ./indexprep -count=1 -cover -timeout=180s PASS (80.5%); targeted managed-worker dispatch, boundary and descendant cancellation race tests PASS; go vet ./indexprep PASS.

## 2026-11-30 processkit dependency verification

- Select v0.2.1 while retaining the repository-convention adjacent-source replacement. The replacement includes the unpublished Darwin lifecycle repair; a subsequent release version is intentionally undecided. No new public API or compatibility adapter was added.
- Targeted go test ./indexprep -race -count=1 -timeout=180s and matching explicit-package go vet PASS. No full module/workspace tests were run. Fixed workspace GOCACHE/GOMODCACHE remain in use.

## 2026-11-30 published processkit v0.2.2 migration

- Select v0.2.2, published by the user, retaining the established adjacent-source replacement. The downloaded tag resolves to afd24f9cde7765a91c2994701bf5bd0a35ab4ed0 and includes the accepted Darwin group-exit repair; all local processrunner production Go sources match the released sources. No API adapter or parallel startup entry point was added.
- GOWORK=off go test -mod=readonly -race -count=1 -timeout=240s ./indexprep and matching explicit-package go vet PASS. Semantic real-language tests require installed servers and did not use unavailable-server skips. Fixed workspace Go caches were reused. No full module/workspace tests were run.

## 2026-11-30 SQLite closure continuation after published processkit dependency

- Removing the local processkit replace exposed missing v0.2.2 checksums in CodeIndex. Download the already selected module and add only its module/go.mod checksums. Preserve existing go.mod changes and all unrelated work; no branch switch or business logic change.
- Initialize the shared Go environment, then retain GOWORK=off. Incremental/Shadow/import targeted indexer tests pass in full mode (25.054s); indexprep/indexer/diagnostic vet passes. No workspace-wide suite or new coverage measurement.
- One normal current-workspace run accepts stable build/source inputs:172.921s,279.593750 sampled CPU seconds,Job peak2716475392B,591982592B database. Current facts:34737 nodes,164142 edges,2130 imports,1082 binding candidates,3630 edge candidates,196 constants,146 diagnostic payload sets. Quality remains139partial/one truncation/2516missing definitions. Final audit and supplemental read-only checks pass; route-function reference is reads/ast_resolved, controller-service relation is calls/ast_resolved.
- Historical TEMP raw data and frozen files were removed. Re-freeze the available363file/16244017B original and record per-file hashes; matching size/count does not establish historical byte identity. Current Go catalog/dependency inputs and graph totals differ from recorded O30. No old-binary rerun, full-graph equality claim, shrink speedup claim or causal regression claim. The original pre-shrink large-workspace comparison remains missing and requires explicit acceptance-scope decision before marking the plan implemented.
- Supplemental FTS LEFT JOIN caused an expensive virtual-table scan; stop only the verified owned read-only process and replace the check with bidirectional EXCEPT. It runs after measurement and changes no product query. Evidence TEMP/sqlite-final-e7e73dd77101; permanent conclusions in TODO/[已实施]SQLite存储缩减方案.md section23.

### SQLite limited-scope closure approved

The user explicitly accepted functional/current-run closure while retaining unproven historical performance benefits. Update the plan acceptance scope and mark its filename implemented; historical performance and percentile regression checks remain unverified, not passed. Preserve quality gaps and actual test-version boundaries. Documentation only; no new code, tests or measurement in this closure step.
## 2026-11-30 Full-test architecture and freshness repairs

- Route factsOverlayReader.GetFileSubGraphContext adjacency reads through the existing graph_store strict readers. This restores the architecture boundary and rejects edges missing Origin. Correct the existing overlay fixture's provenance and add explicit missing-Origin rejection; do not weaken the static checker or provenance validator.
- Graph edge read static check and traverse package tests pass. Analysiscontract tests and targeted vet pass. Rust extractor revision advances from 69 to 70 for the catalog receiver repair documented in Parser implementation-notes.md.
- Parser and Semantic full-test failures are addressed independently in their module notes. The previously stopped workspace run is not reported as passing, and these repairs do not rerun the workspace suite.
# Rule confirmation_kind naming (2026-11-30)

- Renamed the portable Rule, PlannedRule, Finding and rule-management HTTP field from verify to confirmation_kind; all 84 embedded rule assets and consumers use the new spelling.
- ConfirmationKind remains an explicit, required evidencekind.Kind. Missing, empty, unknown and auto values fail validation. Matching, task verification switches and verifier engine routing retain their existing behavior.
- Rule.UnmarshalYAML and Rule.UnmarshalJSON use their standard strict decoders to reject unknown fields, including verify. No obsolete-field detection or migration-specific error is retained. Invalid input cannot mutate the target Rule.
- Scan plan schema is scan-plan/v4. Canonical rule JSON and embedded YAML bytes change definition, plan and bundle digests through the existing identity mechanisms; no parallel cache identity or compatibility model was added.
- The shared React rule editor owns the new API field, required selector, accessible help text, category checks and YAML/JSON exports. Audit-only frontend DTOs and clients use the same field.
- Targeted ruleengine, CodeIndex UI backend and valueflow tests pass. The rule, plan, finding and rulehttp packages measure 83.6%, 88.6%, 96.6% and 90.4% statement coverage. Two packages with test-data-only Go changes measure below 80%: ruleengine (78.8%) and cmd/codeindexui (78.7%); no threshold was lowered.
- Validation commands, after initializing the prescribed workspace Go environment: `go test ./ruleengine/... ./cmd/codeindexui ./indexprep/valueflow -cover -count=1 -timeout=15m`; `go test -race ./ruleengine/rule ./ruleengine/plan ./ruleengine/finding ./ruleengine/rulehttp -count=1`; `go vet ./ruleengine/... ./cmd/codeindexui ./indexprep/valueflow`. The frontend uses `npm test -- src/rules src/pages/rule_policy_test.tsx`, `npx eslint src/rules src/pages/rule_policy_test.tsx` and `npm run build`.

## 2026-11-30 External Enola benchmark and current-version comparison

- User-selected Enola is an external manual performance input, not a new checked-in fixture or default unit-test dependency. Pin commit 3095dbdfefbf61c5a91e33d865c6ecbf237f60ba, use an LF checkout under LocalAppData, retain Git origin/tree and an ordinal-path/NUL/SHA256/LF source digest, and refuse local or ignored source changes. Cached acquisition performs no GitHub fetch. Keep outputs outside both workspace and source tree.
- Extend the existing diagnostic runner with an explicit module root, trial label and optional external modfile. Share the repaired current Parser and unchanged Semantic across old CodeIndex 92cb7846 and current 2beb5c98 plus Go extractor revision 98. The old worktree remains detached and clean; only its external dependency lock selects the current Parser's published processkit dependency. Preserve build/source fingerprints, environment restoration and rejected-run evidence. Sample only the exact executable path to avoid unrelated same-name processes.
- Initial B1/O1 wall differences were concentrated in semantic enrichment; supplement with the same old binary as B2 after warming caches. B2/O1 differs by about 1% wall time and does not establish a stable performance gain. All eight full fact tables and quality aggregates agree across both comparisons. The root TODO/索引性能优化历程与对比记录.md is the authoritative metric/quality ledger; cmd/indexdiagnostic/README.md owns usage.
- The Go extractor repair is guarded by complete golang/pipeline tests, three-package race and four-package vet. analysiscontract package coverage is 88.1%; old extractor snapshots are rejected by its existing per-language revision test. Runner harnesses pass nine general and seven Enola acquisition/failure scenarios. Python checks cover canonical object keys, surrogate edge references, array order and lossless invalid UTF-8 distinction. No full workspace suite or multi-language coverage gate was run.
- Verification attempts: strict SQLite TEXT decoding failed on five invalid UTF-8 doc values. Preserve them with a distinct raw-byte representation and report their count; never replace bytes to force equality. The first read-only verification with default SQLite paging was stopped after confirming ownership because it produced no progress. Add bounded verification cache and per-table/check progress, then memory-mapped reads for subsequent checks. A duplicate read-only verifier launched at an ownership/completion boundary was stopped; all three timed samples and successful comparison reports remain intact. Validation costs are excluded from benchmark timings.
- Reusable source code and generated databases remain outside the repository. Remaining three file-node reads failures, 281 partial files and five invalid doc values stay explicit; successful writer completion is not a claim that all files or semantics succeeded. No push, branch switch or performance optimization was performed.

## 2026-12-01 Enola quality contract refresh

- Parser repairs early Go literal ownership, package selector semantics, UTF-8 documentation boundaries and proven top-level local zero definitions. Advance Go extractor revision 98 to 99; stdlib catalog revision 19 and its fingerprint reflect the added exact Go constants. Shared parser-owned normalization must also preserve imported constant identities instead of rewriting them as inline literals, so ParserContractRevision advances 120 to 121. Prior snapshots are rejected by targeted regressions; the wire format and Phase3 resolver rules do not change.
- This correctness repair intentionally changes graph facts and quality diagnostics. Reuse the pinned external Enola source and historical measurements, rebuild one current candidate, and validate actual repaired relations and persistence rather than requiring full fact equality. Keep range, unknown returns, nested-field replacement and package-initializer value-flow limitations explicit; a failed-file count of zero is not complete semantic coverage.
- Acceptance: targeted analysiscontract tests/race/vet pass (88.1% coverage), along with the relevant Parser packages and diagnostic vet. The single new normal index and full comparison pass persistence/integrity checks; three import bindings now resolve the recovered hookstate package. Five existing JavaScript unresolved edges only change global candidate pool totals as Go facts grow; all other non-Go facts remain unchanged. Normal source hashes and timings are untouched by post-run verification. Exact counters, hashes, observed resource increases and the verification paging correction are maintained in the root performance ledger.

## 2026-12-01 E01 lexical analysis identity

- Parser now uses declaration-owned Go storage and occurrence-based captures, and shared capture endpoint normalization honors complete lexical evidence. Advance ParserContractRevision 121 to 122 and Go extractor revision 99 to 100; retain stdlib revision 19 and resolver rules. A dedicated regression rejects the prior analysis identity.
- Complete targeted analysiscontract tests pass at 88.1% coverage, with race and vet. Indexer regressions for nested closures, constants, configuration reads, grouped var/import shadowing, captured timing and Go conditional references pass (25.207 seconds), including Memory/SQLite persistence. No full workspace suite or new full Enola quality/performance sample was run. Historical Enola figures describe the previous source revisions and must not be reported as measurements of this repair.
## 2026-11-30 full regression follow-up

- Update the resolver Request.URL field assertion to preserve the exact *net/url.URL pointer spelling already owned by the Parser standard-library catalog. Production inference remains unchanged.
- A 16 MiB worker Job Object budget can reject process creation with Windows ERROR_COMMITMENT_LIMIT before a process Handle exists. Classify this native startup error as ErrWorkerResourceLimit only when a memory budget is configured, retaining the original error through errors.Join. Do not invent peak-memory measurements or match error text; CPU-only, unrestricted and unrelated startup failures retain their original classification.
- The full run exposed both the stale type assertion and the startup classification failure. Retrying the worker case alone reproduced the failure; no test expectation or budget was weakened. The separate diagnostic-shell exit -1 did not reproduce in either subsequent contract run.
- Targeted full-mode regression passes: go test ./indexprep ./projectindex/adapter ./resolver/calltarget -cover -count=1 -timeout=10m (981 tests; 80.5%, 83.8%, 82.3% coverage respectively). Matching vet passes. go test -race ./indexprep ./projectindex/adapter -count=1 -timeout=10m passes (99 tests). The original full CodeIndex run passed all other packages; it was not rerun after these focused fixes.

## 2026-12-01 Scoped immutable lexical reuse during resolver context construction

- Resolver contexts contain mutable graph, candidate, package, filtered-call and reaching-definition state; never retain complete contexts across passes. Reuse only the detached read-only lexical.Index produced by the existing lexical.Decode authority, keyed by canonical file identity and the exact validated snapshot string. The wire includes its lexical version; this is in-process pure-decoder memoization, not a graph/query/persistent cache. Changed bytes and invalid metadata go through Decode again, without caching errors or bypassing validation.
- ReuseLexicalSnapshots returns an idempotent release lease. The resolution pipeline enables reuse only after acquiring its backend resolution gate and releases it on every return. Nested/overlapping leases are synchronized; the last release drops retained facts. Each successful context replaces the reuse map with only its current files, so deleted, unsupported or missing snapshots cannot accumulate. Default standalone context construction retains no cache. Mutable indexes and package environments are freshly built from a new backend read snapshot on every pass. A private mutex protects reuse bookkeeping and enabled construction, without adding dependencies or global state.
- Remove redundant callsite-bucket sorting: buckets are stable subsequences of the already globally sorted resolver edge slice. A regression compares exact bucket/pointer order against the legacy per-bucket sort, including duplicate and tied inputs. Sorting keys are not retained across graph mutations.
- Keep the new lifecycle and decoding helper inside calltarget, with pipeline owning its lifetime. The existing large resolution_run file remains responsible for the same context orchestration/construction; no new architectural layer or parallel codec is introduced. Reuse the existing unit fixture builders through testing.TB instead of duplicating their graph/lexical rules. No resolver decision rule, public wire format or analysis revision changes.
- Regression coverage includes disabled reuse, identical and changed bytes, malformed snapshots, missing facts, deleted files, same-path scope separation, fresh mutable node/filter state, nested/idempotent release, concurrent builders and cancellation. Complete calltarget/pipeline/dataflow/memory/SQLite tests pass; final coverage is 82.4%, 76.2%, 73.3%, 83.6% and 81.5%. Pipeline and dataflow have existing deficits below the 80% requirement; do not claim full coverage compliance. Complete calltarget/pipeline race and relevant vet pass. Targeted indexer closure, config, grouped-var, captured-timing and conditional-reference tests pass, including Memory/SQLite paths. No workspace-wide suite was run.
- Synthetic benchmark: one inline file with 2,000 lexical bindings, three samples, fresh complete context every iteration and one untimed warm-up. Median cold-context construction is 4,948,806 ns with about 4,937,641 B and 10,853 allocations; enabled hot reuse is 77,735 ns with about 47,525 B and 749 allocations. The tiny graph deliberately isolates repeated lexical decoding; its speedup is not an Enola speedup estimate.
- Normal pinned Enola acceptance is serial baseline then candidate, without concurrent tests or verification. All eight persisted fact tables and quality counters are identical and both stores pass integrity checks. One pair observes wall -1.25%, sampled CPU -0.92%, peak Job commit -7.44%; this does not establish stable large wall-time gains or a universally lower peak. Exact versions, metrics and source/build fingerprints are maintained in the root performance ledger. Persistent caching and whole-context reuse were rejected because their invalidation and ownership would exceed this bounded repair.
## 2026-12-01 Publication FTS experiment: production change rejected

- Review confirms publication already uses one atomic shadow transaction, prepared inserts, ordered bounded batches and deferred secondary edge indexes in exclusive new staging files. Do not retry the previously rejected prepared duplicate-edge SELECT experiment; its small isolated timing gain increased allocation and did not establish a material full-index benefit.
- Evaluate FTS deferral only in test-owned unpublished transactions: capture the exact original trigger DDL, temporarily remove the three search triggers, stage nodes, populate the search projection with one INSERT SELECT and restore the original DDL before the unchanged commit path. Keep this as an experiment test/benchmark; do not change the production schema, trigger lifecycle, durability or write path.
- Three single-iteration 10,000-node measurements (every node has a 328-byte document) show median 471.5046ms with normal triggers versus 403.7222ms with bulk FTS (-14.38% for this node-only workload). Median allocated bytes increase 24,242,968 to 24,435,248 (+0.79%), allocation count 285,719 to 294,384 (+3.03%). Do not extrapolate this synthetic node-only result to complete publication or indexing.
- Existing actual-worker profile enola-profile-20261201T001018Z attributes 7.29 CPU seconds out of 901.74 to FTS5 call paths (about 0.81%). SQLite production sources are unchanged between that profile's CodeIndex 62fe093a and the current 75938310 baseline, confirmed by git diff. This is attribution from an earlier run, not a new performance measurement or a wall-time ceiling. Current accepted Enola contains 92,167 persisted nodes, 4,229 non-null docs and 1,010,342 document bytes; the experiment's all-docs input is not representative of the full graph.
- Reject production FTS deferral because evidence does not justify adding trigger teardown/restoration and failure paths for a small overall hotspot. Retain repeatable experimental coverage comparing exact schema, logical graph/projection facts and ranked search results, plus the benchmark, to avoid repeating this candidate without new evidence.
- Complete graph_sqlite and shadow-manager tests pass at 81.5% and 86.2% coverage. Targeted Shadow/Private/Search race and relevant vet pass. No new full Enola run or workspace-wide suite is needed for this test-only evaluation; existing timings are not relabeled as optimization results.
## 2026-12-01 Private publication edge absence proof and real-graph replay

- Add an opt-in test-only backend replay diagnostic. It reads an explicit external completed graph through one read-only snapshot, closes the source, and separately times nodes, new edges, duplicate edges, index restoration and finish/commit. CPU profiles use replay_phase labels; production normalization, lookup, JSON merge/encoding and SQL calls can be attributed by source lines. Finish deliberately rechecks restored indexes. Replay is instrumented, excludes source loading and final Close from stage totals, and does not represent complete indexing. No downloaded project is attached to the repository.
- Real Enola replay contains 92,167 persisted nodes, 369,277 edges, 1,855 edge metadata blobs above 4 KiB (maximum 268,088 bytes), and 5,422 candidate records. Baseline node/new-edge/duplicate-edge/index/finish timings are 31.992/66.213/80.486/8.359/12.801 seconds. The mixed replay profile attributes about 56 CPU seconds to merge lookup, 13.27 to stored-meta decode/merge path, 6.09 to encoding and 36.92 to insert query execution. These cumulative CPU values cannot be summed as independent wall stages. Do not repeat the rejected prepared-lookup or FTS deferral experiments.
- Qualify absence proof only for an exclusively created private database whose initial schema is still unchanged and whose shadow transaction starts without graph facts. Preserve the existing initial-facts probe and deferred-index policy. Capture the canonical schema epoch at private creation and recheck it before edge batches; schema changes disable the proof. Public/previously populated stores and small first edge batches retain normal lookup. A later large batch cannot initialize an empty filter after earlier small writes.
- Use a fixed two-MiB transaction-local membership filter, seeded per transaction, with two bits from the comparable complete SQL key. Negative results prove no successful prior write for that key; positive results always execute the existing SELECT, metadata/Vias merge and unchanged UPSERT. Hash the actual stored alias and relation identity columns after successful writes, rather than assuming the query's canonical alias equals the stored alias. Hash collisions only add lookups. No edge payload, graph identity or provenance is cached or changed. Clear all proof state on finish, abort and Close; retain all validations and unique constraints.
- Review identified cancellation work formerly performed by the negative SELECT. Add an explicit context check on the proven-absent branch before metadata encoding and verify cancellation takes precedence over an unencodable metadata value. This final guard was present before the candidate's normal build; targeted tests/race/vet were rerun against the final source after normal timing. No tests ran concurrently with normal Enola measurements.
- Regression cases cover full private/normal fact parity across batches, duplicate upgrades, forced false positives, embedded key delimiters, schema changes before/after qualification, small batches, failed insert rollback, cancellation and proof release. Complete SQLite, Memory and shadow packages pass (81.7%, 83.6%, 86.2% coverage); matching SQLite/shadow race and vet pass, with final targeted race/vet after the cancellation guard. Relevant indexprep/indexer regressions pass. The replay is explicitly opt-in and skipped in normal unit runs; no workspace-wide suite ran.
- Instrumented candidate replay observes node/new-edge/duplicate-edge/index/finish timings 34.204/40.805/80.239/8.954/13.093 seconds. Some early replay activity overlapped the preceding race validation, so these are exploratory stage evidence; use the subsequent serial normal pair for performance acceptance. Both replay runs pass their duplicate-count check. Normal pinned Enola baseline/candidate runs have identical eight fact tables and quality counters and pass all integrity checks. Exact measurements, memory increase and source fingerprints are in the root performance ledger. No wire, schema, analysis revision or transaction durability changes are needed.

## 2026-12-01 Edge publication memory review and measurement path repair

- Reuse the exact prior baseline/candidate diagnostic binaries (SHA256 c7e80b0d37df442e0cb0148992877f829f888f2c51c0521213ea12b7b3271e5e / 3f0f262cf993b4175ded91f04fc7c1de37f3d0cb74009567313329cea0df6a2b) against the same pinned Enola LF checkout. Candidate production build inputs match accepted CodeIndex 0d69720a, Parser adeb652 and Semantic 64067ec. No rebuild, forced GC, cache clearing or production graph/resolver change. The 1365-file source manifest matches after both normal runs and again after profiling; these are post-run checks, not a newly captured pre-run manifest.
- Supplement normal B2/O2 serially: wall 585.732/460.149s, publication 128.200/99.871s, resolver 320.342/222.194s, Job peak 4528107520/4387164160B. B2 semantic enrichment alone took119.809s versus24.039s in O2 and about23s in the original pair. Preserve this variation rather than attribute the21.44% total difference to publication. Both observed publication pairs improve by about22-23%; two observations per version do not establish statistical significance or stable end-to-end gains. Memory increased8.12% in the original pair but decreased3.11% in the repeat; do not claim a stable reduction, no regression, or an exact GC explanation.
- Found a diagnostic sampler defect: forward-slash executable paths launch correctly but fail literal matching against Windows CIM backslash paths. B2/O2 retain valid elapsed time and worker Job peaks, while their external CPU/private-memory counters are missing. Do not substitute zero or count those CPU values as replicated evidence. Resolve both executables to native absolute filesystem paths before launch and sampling; retain exact-path isolation. Add SampledProcessCount so an empty sample set is visible. Four isolated measure harness cases cover native/forward/relative paths with spaces, unrelated same-name process exclusion, both trial selections, process failure and environment restoration; the existing nine run harness cases also pass. No Go production file changed, no new Go coverage measurement or workspace-wide tests.
- Original process-private peak samples occur during resolve_contracts,9.575/18.001s before publication. These samples sum exact-path parent/worker private bytes and are not timestamps of the Job's precise peak. A separate current memory-only instrumented run observes Job peak4444405760B; its final new-high-water observation bounds04:48:52.478327Z-04:48:52.714746Z both fall in resolve_contracts,17.536s before publication. No later Job peak increase was observed. The observer uses natural GC and does not enable worker CPU profiling; its459.424s timing is excluded from normal comparisons.
- At publication start HeapSys=4227203072B, HeapAlloc=2176001512B, HeapIdle=1478639616B, HeapReleased=996990976B. HeapSys includes released/idle space and is not the Job commit count. At final audit completion HeapAlloc falls to513535944B and HeapReleased reaches3464871936B; report construction subsequently allocates again. Resolver-end sampled in-use heap is1171.31MB, with CloneMeta285.71MB flat and CloneEdge267.69MB cumulative; these overlap and must not be added. Read snapshot creation accounts for approximately10.94GB cumulative sampled allocations, not simultaneous retention; no surviving samples from that stack appear in the resolver-end focused heap report. Heap profiles can lag natural GC by up to two cycles, so they do not prove exact peak ownership or absence of leaks.
- The new filter allocates only during publication, retains a fixed2MiB bit array rather than graph payload references, and resets on finish/abort/close. Stage timing rules out its direct payload retention as the explanation for the earlier peak. Existing graph snapshots, metadata and GC/heap-space behavior remain supported memory-pressure mechanisms, but the cause of the between-run delta is not isolated. Do not add forced GC or weaken read-session ownership to chase a non-reproducing difference. Snapshot cumulative allocation is evidence for a separately scoped future investigation, not authorization for a new production optimization here.
- B2/O2 and O2/instrumented-M1 comparisons pass all eight full-fact tables, quality counters and SQLite/graph integrity checks. The original and repeated normal table fingerprints also agree across all four runs. All runs retain429 files,150 success/279 partial, no failed files and3114 missing-definition diagnostics. Profiling does not repair these known quality gaps. Evidence: LocalAppData/mgcodesec/benchmark-results/edge-memory-review-20261201; authoritative metric history remains the root TODO/索引性能优化历程与对比记录.md. All verification ran after normal timing; no tests or comparisons overlapped the normal pair.

## 2026-12-01 Independent no-semantic benchmark mode (comparison pending Parser repair)

- Preserve native Semantic-enabled defaults and all historical comparisons. Add explicit -NoSemantic to the existing diagnostic runners; disable SemanticPhase, GoAnalysis, LSP and SCIP only in the diagnostic request. Record actual AnalysisConfig in the summary, selected mode in run metadata, restore the diagnostic environment on every exit, and reject a no-semantic binary that does not confirm all four switches. Resolver, contracts, publication and integrity checks remain active; this is not single-file AST-only timing.
- Record complete FailedFiles, FileErrors, QuarantinedFiles and SkippedFiles after elapsed timing. The bounded quality samples omitted the failing generated C file. FileErrors also includes partial syntax errors and is not itself a failed-file predicate; use FailedFiles and quality failed states. No product default, indexing algorithm or public API changed.
- Diagnostic package complete tests pass at88.1% coverage, race and vet pass. Three targeted indexer config/manager tests pass. Runner, Enola-wrapper and sampler harnesses pass11/8/4 scenarios. The new inline diagnostic smoke test completes in0.21s under Go JSON timing and preserves contracts/publication/audit while excluding provider follow-up. Its first assertion incorrectly assumed disabled Semantic produces no progress marker; Phase3 emits a no-op wrapper even when no manager is created, so assert actual configuration and preserved stage behavior instead. No workspace-wide tests.
- Fixed external Enola3095dbdf LF and shared Parser adeb652/Semantic64067ec, compare CodeIndex95326865 against311f3ffe with identical diagnostic overlays. Serial B1/O1 and B2/O2 use75%CPU/12GiB/newDB/fixed caches, without profiling or concurrent tests/checks. Valid old baselines426.493/422.947s both contain429 files and identical full-fact fingerprints; quality150success/279partial/3114missing definitions. Candidates319.971/319.364s each fail the20,628,657-byte generated internal/extractors/swiftextractor/grammar/src/parser.c and omit16132 source nodes. Their apparent24-25% speedups are rejected. Integrity checks passing does not establish full-input equivalence.
- O2 exposes tree-sitter parse: context deadline exceeded. Its exact source is Parser prequery.ParseFile's fixed5-second context, not the45-second crashpool request timeout. The immediate failure mechanism is established; why one build crosses that deadline while another completes is not isolated. Do not retry unchanged, exclude generated C silently, or infer a publication speedup from an earlier extraction failure. User explicitly approved investigating and repairing this Parser timeout, then repeating the identical-input comparison. Acceptance remains pending that work.
- Evidence: LocalAppData/mgcodesec/benchmark-results/enola-no-semantic-publication-20261201, retaining both rejected comparisons, all binaries/manifests, complete errors and mode-and-failure-analysis.json. Keep these no-semantic results separate from accepted historical Semantic-enabled performance data.

### No-semantic baseline and Parser repair final acceptance

- User approved the Parser deadline repair after the two rejected candidate samples. Shared prequery syntax admission now preserves5seconds through4MiB, scales by5seconds per ceiling4MiB and caps at30seconds; the observed20,628,657-byte source receives25seconds. Advance ParserContractRevision122to123 and reject old fixed-deadline metadata in both persistent/runtime freshness checks. This affects shared admission across grammars, not a C-only whitelist, input selection, node/edge schema or semantic rules. Both old CodeIndex95326865 and candidate84287668 use identical diagnostic/123-contract overlays and repaired Parser bytes; manifests, rather than parent revisions alone, identify these binaries.
- Complete targeted prequery/tsitter/pipeline/C-language/analysiscontract tests measure88.7/81.4/82.5/90.9/88.1% coverage; matching race/vet pass. Diagnostic tests measure88.1%, prior diagnostic race and final vet pass, and script harnesses remain11/8/4 passing cases. Final changes after timing are only two test import groups and implementation documentation; runtime production hashes match measured inputs. No full workspace suite.
- Repaired B3 wall417.402s, sampled CPU692.187500s, Job peak3710414848B, publication105.682s. Candidate O3 wall546.943s/CPU667.093750s/peak3965722624B/publication232.548s contains synchronized parent heartbeat and external resource gaps of86.35/86.60s and25.14/27.38s. System-log lookup yielded no matching event; do not assert a sleep cause, code regression or adjusted wall-time gain. Preserve this raw result and its matching facts.
- Predeclare only one supplement using the exact O3 binary, no rebuild/cache clearing/profiling or time subtraction. O4 wall400.547s, CPU669.140625s, peak3883122688B, publication86.408s; maximum parent heartbeat gap1.014s. Relative to B3, observations are wall-4.04%, CPU-3.33%, publication-18.24%, peak+4.65%. Do not replace the anomalous O3 or infer stable/significant gains or reduced memory from this limited sample set.
- B3/O3 and B3/O4 have identical eight fact tables/quality and pass integrity/FK/endpoint/Origin/scope/projection checks. Complete graph counts91572nodes,265870edges,2402imports,725binding candidates,19216constants,317diagnostic sets,9667edge candidates and429file records. All429 files retain150success/279partial and3114missing-definition diagnostics. Full pre-repair baseline fact fingerprints match repaired facts; incomplete O1/O2 remain rejected. Final evidence acceptance.json and comparisons are under LocalAppData/mgcodesec/benchmark-results/enola-no-semantic-publication-20261201. The independent no-semantic baseline and shared timeout repair are now accepted; known parse/definition gaps and timing-source uncertainty remain explicit.

## 2026-12-01 No-semantic Resolver profiling and registry input snapshot consolidation (acceptance pending)

- Start from root d8633da, CodeIndex24b279e7, Parserfc40fd3 and Semantic64067ec. Profile the actual no-semantic worker with the pinned external Enola input and existing diagnostic runner; the instrumented426.247s result is not a normal timing baseline. It processes429files with150success/279partial and no failed/quarantined/skipped files. All four Semantic/GoAnalysis/LSP/SCIP switches are false.
- New worker CPU profile totals694.85sampled CPU seconds. Read snapshots account for44.01cumulative CPU seconds,40.77within Phase3 and22.32within contracts; resolver-end heap profiling attributes9.58GB cumulative allocation to read snapshots,4.43GB to contracts. These are overlapping call-tree totals and cumulative allocations, not additive phase wall time or retained peak memory. The wrapper input path alone attributes3.14CPU seconds and0.76GB allocations, including3.04CPU/0.74GB from its snapshot. Do not reuse the previous Semantic-enabled10.94GB estimate as this mode's measurement.
- Consolidate BuildRegistry and wrapper input materialization into one existing backend read lease. Both are consecutive reads with no intervening graph write. Keep all earlier/later write boundaries and fresh read sessions. Materialize maps before closing the lease, retain no reader/transaction/backend pointer, and invoke source callbacks only afterward, preserving SQLite callback writes and avoiding deadlocks. Clone contract nodes exposed to callbacks so registry metadata does not acquire a new alias; reuse graph_store.CloneNode. Remove the unused callbackErr path, without suppressing any actual read error. No public interface, dependency, cache, fact identity, schema or analysis revision changes.
- Scope stays in the existing contracts orchestration file; the package remains responsible for contract resolution and matching and gains no production file. Tests cover Memory/SQLite one-lease preparation, callbacks after lease close, backend replacement after capture, registry/callback metadata isolation, write-capable source callbacks, missing source, optional-provider fallback, cancellation and errors at every read boundary. New tests are0-0.02s in Go JSON output and remain normal core tests.
- A1000-node synthetic microbenchmark compares two versus one snapshot using the same materialization implementation,5iterations/count3. Medians:6498500to3066160ns/op,6293364to3285659B/op,51128to26083allocs/op. This isolates snapshot boundaries and is not an end-to-end speedup claim or literal historical binary comparison. Raw observations are retained in registry-micro.json outside the repository.
- Full contracts package still fails only TestParserToCodeindexPropagatesChiMount: the expected/admin/users prefix remains/users. The test invokes unchanged resolveRouterContexts directly, not the modified path. Both unmodified main workspace and candidate fail three isolated repetitions identically. No test, assertion or routing behavior is disabled; record the baseline defect rather than retry or expand this performance task into a routing fix. Full attempted coverage is87.3%, but the full package is not passing. Relevant registry/inline/prefix/Resolve/BuildRegistry/enrichment tests pass (selected-run coverage60.4%); changed helpers measure100%,94.4%,100%. Pipeline/calltarget full tests pass at76.2%/82.4%, retaining the pipeline coverage deficit. Relevant contracts and full pipeline race plus three-package vet pass. No workspace-wide suite.
- Freeze code before normal serial baseline/candidate Enola runs; require complete429-file mode, identical eight fact tables/quality, and all integrity checks. Performance acceptance remains pending. Evidence is under LocalAppData/mgcodesec/benchmark-results/resolver-no-semantic-20261201, with profile, test JSON/coverage and microbenchmark observations; the root performance ledger owns final metrics.

### Registry input snapshot consolidation final acceptance

- Serial normal no-semantic B1/O1 use the same pinned Enola LF source, Parserfc40fd3, Semantic64067ec,75%CPU/12GiB/four workers/fixed caches/newDB, with no concurrent tests, comparison or worker profiling. Before is clean CodeIndex24b279e7; candidate is that parent plus the fingerprinted contract orchestration/tests. Raw source/build checks pass, and all candidate build-input hashes remain unchanged after timing.
- Normal observations: wall423.206to396.622s(-6.28%), sampled CPU699.406250to662.359375s(-5.30%), Job peak3716575232to3945975808B(+6.17%). Resolver186.278to174.339s includes contracts26.758to23.784s(-11.11%); parse78.636to70.511s and publish93.470to87.434s also vary despite unchanged implementations. Maximum parent heartbeat gaps1.017/1.015s. One pair does not establish stable or significant total speedup, cannot attribute all26.584seconds to this change, and does not show lower peak memory.
- Both process429files,150success/279partial, no failed/quarantined/skipped files,185parse diagnostics and3114missing definitions. All eight complete fact tables and quality counters agree; SQLite integrity/FK/endpoint/Origin/scope/projection checks pass. Keep the small orchestration change for one fewer snapshot, measured local allocation reduction and validated data/callback ownership. Do not add further caching, validation bypass or forced GC.
- Full contracts execution remains failing only the independently reproduced preexisting Chi Mount case; coverage87.3% is measured execution coverage, not a passing-suite claim. Relevant contract cases and full pipeline/calltarget tests pass, as do relevant contract/full pipeline race and three-package vet. The pipeline's76.2% coverage and selected contract run's60.4% are explicitly not coverage compliance. No full workspace suite or unrelated routing repair. Final acceptance.json records accepted_with_known_baseline_test_failure.
- Final evidence: LocalAppData/mgcodesec/benchmark-results/resolver-no-semantic-20261201, including actual-worker profile/heap reports, contracts-test.jsonl/contracts-cover.out, registry-micro.json, normal-stage-analysis.json and comparison.json. The root performance ledger records exact measurements and limitations. No analysis-contract revision, persistent schema or public API changes are required for this allocation-only orchestration repair.

## 2026-12-01 Chi Mount parser ownership correction

- The existing Chi Mount regression failed because the Go parser assigned exported router facts to the file rather than the returned router's function. Parser now locates export events inside the function body; Resolver rules remain unchanged.
- Increment Go extractor revision 100 to 101 so old graph/cache facts require rebuilding; add persisted/runtime stale-contract regression.
- Complete contracts and analysiscontract package tests pass (87.3% and 88.1% statements before the additional stale-contract test); contracts race and vet pass. No workspace-wide suite or performance rerun was performed.

## 2026-12-01 Router file-path snapshot consolidation

- The unchanged joinPrefixes path in the prior no-Semantic worker profile consumed 3.15 sampled CPU seconds, including 3.14 in read-snapshot construction; the later natural-GC heap profile attributes about 0.74 GB cumulative allocation to that path. These are cumulative samples, not wall time or retained memory. The earlier resolver-end heap sample did not yet contain this stack.
- Prepare contract file paths in the existing router-context read session, using the same scoped ContractNodes query and deduplication. Router projection only changes metadata; kind, repository and file path remain unchanged. Preserve projection-revision checks and graph rewrites, then invoke source callbacks after the read lease closes and projection succeeds. Wrapper callbacks still run before this fresh session. A path-read failure now returns before router writes rather than afterward.
- Keep only materialized inputs and path strings, with no transaction, persistent cache, new public API, schema or analysis-revision change. All private callers migrated. No production file or package added; contracts still has 11 production files and router_context.go remains below 500 lines.
- Memory/SQLite tests verify one session, exact scoped/deduplicated paths, equality with a fresh post-projection path query, projected metadata before callbacks and callback writes outside the lease. Cover lease/node/path failures, cancellation, disabled callbacks and the generic writer fallback. The tracked test adapter must forward the optional atomic-rewrite capability; hiding it correctly caused ErrGraphRewriteUnavailable during initial test setup.
- Complete contracts/pipeline package tests pass: 87.6% / 76.7% statements. Pipeline remains below the 80% requirement; no threshold lowered or unrelated coverage work added. Both packages pass race and vet. New ordinary unit tests take 0–0.01 seconds in JSON output and require no short-mode skip. No workspace-wide test suite was run.
- Synthetic 1000-node microbenchmark, 5 iterations/count 3: medians 5151840 -> 3301460 ns/op, 6038384 -> 3032220 B/op, 50102 -> 25060 allocs/op. This isolates snapshot boundaries, not end-to-end throughput.
- Fixed Enola 3095dbdf LF, Parser 9e36787, Semantic 64067ec, all Semantic flags off, normal O2 -> router-O3: wall 393.038 -> 398.424 s (+1.37%), sampled CPU 662.390625 -> 666.406250 s (+0.61%), Job peak commit 3778473984 -> 3797225472 B (+0.50%), contracts 24.644 -> 22.759 s (-7.65%). Parsing/publication also varied. Retain the bounded removal of one full snapshot and proven local allocation reduction; this single pair does not demonstrate end-to-end speedup or peak-memory reduction. No extra favorable rerun was selected.
- Full eight-table facts and quality counts remain identical; both databases pass SQLite/foreign-key/endpoint/Origin/scope/projection checks. All 429 files retained (150 success/279 partial), no new failure. Maximum parent heartbeat gaps 1.0154/1.0159 s. All 4466 candidate build-input hashes still match after measurement. Evidence: LocalAppData/mgcodesec/benchmark-results/resolver-next-20261201.

## 2026-12-01 Current-worker profiling and duplicate Memory node-validation removal

- Reprofiled current CodeIndex 2090ae64 with Parser 9e36787 and Semantic 64067ec on fixed Enola 3095dbdf LF. All Semantic flags were disabled. The instrumented run retained 429 files (150 success/279 partial), took 411.902 s and sampled 682.87 CPU seconds; it is excluded from normal timing comparisons. Its full facts and quality match the normal baseline. Larger cumulative costs still include GC, parsing and SQLite.
- Memory validateNodesForWrite sampled 9.16 CPU seconds, including 7.87 under read-snapshot construction. Its second ValidatePersistedNode call alone sampled 3.88 CPU seconds (about 0.57% of total); the final natural-GC heap sample attributes 850.60 MB cumulative allocation to that call. This is not retained or peak memory and cannot predict wall-time gain.
- Remove only the second full-validation call. The first loop retains access-boundary normalization, complete identity/field/access validation for every non-nil scoped node, and external qualified-name checks. The later loop still detects an active or newly scoped batch and rejects unscoped nodes. Nil validation previously returned nil. Keeping this later boundary preserves mixed-batch error priority. No parser/SQLite change, cache, new production file/API or analysis revision is needed for unchanged decisions and facts.
- A frozen test-only previous algorithm checks exact error text/classification and normalized nodes across both registered/unregistered scope modes: nil, opaque/empty/malformed/unresolved IDs, scope/field mismatches, external names, parsed/normalized boundaries, shared node pointers and mixed-batch ordering. An injected corrupt stored node still fails indexed read-snapshot validation. Memory and SQLite public conformance tests pass.
- Full graph_memory/graph_store tests pass, coverage 83.8% / 69.3%. The unchanged shared graph_store package remains below 80%; no threshold was lowered or unrelated coverage expansion performed. Full graph_memory race and both-package vet pass; contracts/pipeline regressions pass. New tests report 0 s in JSON and require no short-mode skip. No workspace-wide suite was run.
- 1000-node synthetic microbenchmarks, 10 iterations/count 3, median unrestricted: 852210 ->456410 ns/op,72000 ->48000 B/op,3000 ->2000 allocations. With assembly boundaries:2320530 ->1378250 ns/op,1488025 ->992011 B/op,24000 ->16000 allocations. These measure local validation cost only.
- Fresh normal serial B1/O1, fixed caches/new databases, 75% CPU/12 GiB/4 workers, no concurrent tests/comparison/profile and no system-cache clearing: wall407.905 ->413.364 s (+1.34%), sampled CPU675.265625 ->677.921875 s (+0.39%), Job peak3755753472 ->3822182400 B (+1.77%). Resolver177.929 ->184.256 s; contracts21.184 ->19.315 s; publication91.195 ->86.971 s. This single pair does not show end-to-end speedup or peak-memory reduction; no favorable rerun was selected. Retain only the small proven duplicate-work removal, with the observed overall regressions explicitly recorded.
- Both normal databases have identical complete eight-table facts and quality; SQLite/foreign-key/endpoints/Origin/scope/persisted-projection checks pass. All429 files retained; known partial parsing and missing definitions remain. Maximum parent heartbeat gaps1.0406/1.0124 s. All4467 candidate build-input hashes match after measurement. Evidence: LocalAppData/mgcodesec/benchmark-results/resolver-reprofile-20261201. Remote updates remain unmerged and nothing is pushed.

## 2026-12-01 Fixed pre-resolver graph stage replay (ordered tooling accepted; production candidate rejected)

- Add an explicitly requested test-only replay diagnostic in indexer, with no production hook/API or checked-in real repository. Parse and Phase 2 run once outside timers; retain the pending store past the default indexing cleanup, then restore independent graph/store/indexer instances for every Resolver iteration. Native metadata types and original byte strings remain observable. Pending facts retain the original store order, which participates in the input fingerprint; reject cross-build comparisons when that order differs.
- Snapshot timing uses the actual backend read lease. Resolver timing uses Phase3ResolveGraphReport, including contracts/finalization/audit. Publication timing uses full shadow.Manager.Drain, including normalization, indexes, bindings, sidecars and metadata; prepared graph clones, store opening, audit and Close are outside the timer. Drain releases its own shadow, never the frozen input. Always close each independent disk store.
- Exact reflection fingerprints retain nil/empty distinctions, array ordering, invalid UTF-8, scalar and evidence types; supported opaque values use their declared codecs. An early generic custom-Marshaler attempt invoked a value-receiver wrapper on nil ArityRange pointers; fixed by normal pointer/nil handling and limiting codecs to opaque structs. Do not reintroduce that shortcut. Typed graph clones, pending facts and source files are checked for mutation.
- Two explicit collections before and after each action are outside timers and recorded. Allocation deltas and post-GC retained heap are distinct. Optional snapshot profiling is a separately labeled extra observation; heap allocation analysis uses before/after profiles. These diagnostic timings are not normal indexing results or evidence of production peak reduction.
- Ordinary helper tests cover exact identities, isolation, errors, boundary paths and exclusive profile/output files. The Go coverage tool does not instrument this new _test.go diagnostic code; selected indexer helper tests report 0.0% of unrelated production statements, not package coverage compliance. Targeted helper race and indexer vet pass. Existing external go-cli-flow and go-flow smoke replays pass twice; the latter covers a nonempty pending store. Final frozen diagnostic is committed before optimization and shared by baseline/candidate.

- Final Enola 3095dbdf LF baseline/candidate replays both complete twice per stage. Fixed Phase2 input:429 files,90847 nodes,261650 edges,5466 pending; resolved:91572 nodes,265870 edges,3674 remaining pending. Source, raw/type/pending identities, analysis contract and immutable-input/source checks match. Four published databases have identical full eight-table facts and pass integrity/foreign-key/endpoint/Origin/scope/projection checks. Ordinary indexing reference comparison found two value_assumption differences; the original sorted-pending replays are therefore invalid for production-parity acceptance.
- Uninstrumented baseline snapshot2.6552813/2.6498466s, Resolver162.5719509/162.3427767s, publication83.9772628/83.8313456s. The optional extra profile is excluded. Snapshot allocation samples attribute roughly497MB cumulative to index copying,265MB to CloneMeta (overlapping),112MB to node validation; these are cumulative allocation samples, not retained memory or additive totals.
- Rejected three Parser trials. Bulk maps.Clone retained sparse backing capacity: a512-capacity map reduced to4 live keys used41048B versus336B, so do not retry bulk cloning or infer capacity from len. A string-scalar shortcut had unstable/nested regressions. Both were stopped before full candidate replay. A0/1-access-scope shortcut retained every original validation and skipped only merge/key/sort work. Exact previous-algorithm parity, callable package tests(82.7%),race and vet passed; singleton microallocation656B/6allocs ->600B/4allocs, empty408B/2 ->384B/1, multi816B/9 unchanged.
- Full singleton candidate snapshot2.6123788/2.5863044s:median wall-2.006%,allocation-2.469%; Resolver163.1548363/164.0785187s:wall+0.714%; publication84.0173806/244.1433801s:median wall+95.557%. The final slow publication is retained; its cause was not established and cannot be attributed to the tiny normalization change. The snapshot already fails the predeclared5% threshold independently. Revert all production candidates and their temporary test files, preserve external patches and evidence. No end-to-end pair was run after the stage gate failed; no overall speedup or peak-memory claim is made.
- Interrupted stage-baseline lacks replay.json and is excluded. Fresh stage-baseline-r2 and stage-candidate contain completed reports and external logs. Evidence:LocalAppData/mgcodesec/benchmark-results/stage-replay-20261201, including acceptance-plan.json and stage-comparison.json. Ordered tooling passed final full-input validation; do not merge any Parser optimization or remote changes and do not push. Final helper tests/race/vet pass; no workspace-wide suite was run. Standard Go coverage does not instrument the diagnostic _test.go code and cannot establish package coverage compliance.

- Full ordinary-index parity found exactly two differing edges: annotations.go105:4 and vue.go280:21, value_assumption may_alias in normal indexing versus control_flow after replay. Node facts and the other seven tables match. The diagnostic's full-fact-hash pending sort changed intra-file evidence processing order; remove sorting entirely, preserve captured store order and include sequence in PendingHash. A dedicated test covers colliding assumptions separated by another file, deep-copy isolation, unchanged retained store and reordered hash inequality. Do not normalize away value_assumption or repair production deduplication in this performance task. Fresh ordered Enola replay completed and passed tool acceptance. Sorted-run stage timings remain historical experiments only, not an accepted production-equivalent comparison; candidate rejection remains conservative.

- Final original-order replay completes in802.18s total including untimed setup/checks: snapshot2.6238217/2.6374231s, Resolver162.7427823/161.8348842s, publication83.1668344/83.3830604s. Both complete eight-table publication outputs match the previous normal indexing reference exactly, including both value_assumption fields, file_mtimes and sidecar evidence. All integrity checks pass and frozen graph/source remain unchanged. Evidence:ordered-comparison.json and stage-ordered/replay.json. Keep test-only tooling and records locally; no production optimization is accepted. Future cross-build runs must reject any ordered pending/input fingerprint difference rather than force a canonical reorder.


## 2026-12-01 Cross-build fixed Phase 2 artifacts (tooling accepted; capacity candidate rejected)

- Extend only the explicit test diagnostic, with SAVE/INPUT/CAPTURE_ONLY environment modes. Store graph rows, scopes, bindings, constant sidecars and ordered pending facts in an external records.gob; manifest.json is published only after successful capture and contains schema version, complete raw/type/pending/source/file/Phase0 identities and payload SHA256. Rebuild Phase0 indexes from byte-identical source outside timers, validate their observable project/module/package/alias/config facts, then restore the graph without parsing or Phase2. No production hook, API, external repository fixture or source-embedded cache is added.
- Use a tagged native value tree over a row-streamed gob transport. Preserve invalid UTF8 string bytes, scalar widths, typed evidence, pointer nil and nil/empty maps and slices; reject unknown dynamic types/private fields/incompatible layouts rather than coercing through JSON. Registry is explicit and local, not a global gob registration. Initial go-flow smoke correctly rejected []basetypes.TypeSlotFact before publishing its manifest; add that native type and a regression. The corrected36-file303-node568-edge/1-pending save/load smoke passes both replay repetitions.
- Include manifest and payload hashes in the artifact identity before/after replay, and compare exact ordered pending fingerprints across binaries. Original graph/metadata/pending/source immutability checks remain mandatory. Partial captures without completed manifests are rejected. Fixed-source root and observable Phase0 identity must match, so these artifacts are diagnostic fixtures, not a portable production graph cache. No blanket unsafe serialization of precontext mutexes, provider caches or function closures.
- New roundtrip, type/error, corrupt-manifest, payload-mutation, order and concurrent-read tests pass. The diagnostic remains _test.go code, not instrumented by Go statement coverage; no package coverage compliance claim. Complete Enola artifact/replay acceptance and candidate results are recorded below. No workspace-wide tests or remote integration/push.

- Additional full-input preflight found native []StageDiagnostic and []RouteParticipant metadata absent from the first registry. Add explicit registrations and regressions; expose complete MetaTypeCounts in graph identities and reject all unknown types before creating payload files. Failed capture/capture-r2 directories remain excluded because they have no completed manifest. Avoid repeated blind per-row attempts: the preflight now reports the complete unsupported dynamic type set.

- Enola3095dbdf LF final capture-r3 succeeds:429 files,90847 nodes,261650 edges,5466 pending; source/type/fact identities match the preceding captured input. artifact-r3/records.gob is1851926239B, SHA256 fff9a9b0b288b529590fd5c0840fdd77e139add78b0261e0d94dd55abb8bd192. Ordered pending fingerprint ee8bd13240ac8b2f428203154095355d3b0c00edb5eba8e2a0cc8ad435d83356. Both binaries load this exact file, skip file extraction/Phase2, and verify source, configuration/observable Phase0 indexes, file ledger, full graph/types and ordered pending. Manifest and payload hashes remain unchanged after both complete replays. Rebuilt objects need not preserve cross-row pointer sharing or original map capacity, so compare only runs loading the same artifact; these are not direct-capture or whole-index timings.
- New baseline allocation profile still attributes266.21MB cumulative to CloneMeta, with17.81MB flat under the edge memo closure; sampled totals are overlapping cumulative allocation, not retained memory. Try only live-count capacity hints for the read-snapshot node/edge memo maps. Reuse existing nodeCount/edgeCount under the caller's frozen snapshot boundary; cloning, validation, canonical writes and all acceptance decisions remain unchanged. Complete graph_memory tests pass83.8%, snapshot/isolation/concurrent batch targeted race and vet pass. After rejection, restore the original production file and rerun full package tests and vet successfully.
- Baseline/candidate micro medians for empty/small/spread/node-heavy/edge-dense:wall+16.96%/-1.16%/+0.08%/-3.41%/+5.71%; allocated bytes0%/-0.82%/-1.90%/-1.64%/-2.79%. Small absolute empty cost increases from16.16 to18.90us. These mixed local results do not show a general speedup.
- Fixed-artifact stage baseline/candidate snapshot2.861056/2.8217083 ->2.8217346/2.8639215s, median+0.0509%, allocated723514192 ->711691424B (-1.6341%). Resolver176.4634896/181.6503092 ->181.8672279/182.1665156s (+1.6531%); publication89.6663975/87.7024977 ->86.4083854/125.5781859s (+19.5173%). Retain the slow sample, whose cause was not established. Snapshot fails the5% gate independently. Reject and revert the capacity candidate; do not run B1/O1/B2/O2 end-to-end acceptance after a failed stage gate. No overall speedup or production peak-memory claim.
- Both replays resolve to91572 nodes/265870 edges and3674 remaining pending, with equal raw/type/ordered-input/output identities. Four independently published databases have identical complete eight-table facts, equal to the previously verified ordinary-index reference, including sidecars, evidence fields and file mtimes. SQLite/foreign-key/endpoints/Origin/scope/unresolved-node/persisted-projection checks all pass. No fact exclusions beyond the established SQLite surrogate-ID remapping and JSON object-key ordering.
- Evidence:LocalAppData/mgcodesec/benchmark-results/frozen-replay-20261201, artifact-r3,stage-B1,stage-O1,comparison.json,acceptance-plan.json,capacity-candidate.patch and binary/log/micro evidence. The comparison's first micro-log read failed because PowerShell Tee wrote UTF16LE; detect the BOM and decode correctly, retaining the successful full-fact report without repeating timed runs. Final helper JSON tests are under1s total and need no short skip; explicit external replay remains short-skipped. _test.go diagnostic code is not instrumented by Go coverage, so no indexer-package threshold claim; no workspace-wide suite. Keep verified tools/benchmark and records only, merge locally and clean the temporary worktree, no remote merge or push.


## 2026-12-01 CloneMeta ownership investigation (no safe production candidate)

- Add only an explicitly invoked test diagnostic and unit tests in indexer; no Parser or production code changes. Load the previously verified fixed Enola artifact and independently capture the same Phase2 source to distinguish value reconstruction from original object sharing. Inspect the graph's frozen borrowed nodes/edges, not publication clones. Count root-map sizes/keys/types and supported deep-copy container identities; retain pointer observations only within this diagnostic and never expose addresses as persisted facts. Slice observations match nonempty slices of the same dynamic type/start address, not all overlapping ranges. Unsupported-by-clone types retain their existing return behavior; this is not an immutability proof.
- Both inputs have equal exact graph/type/source identities,90847 nodes/261650 edges,352497 model ownership boundaries. One nil root map, no nonnil empty roots;352496 distinct nonnil root maps plus729 nested maps =353225 map visits/unique identities. Zero within-owner or cross-owner repeated map identities. Supported nonempty slices have124337 observed start addresses/visits and zero same-start repeats in both inputs. Source map counts and shapes match the loaded artifact, so the absence of map repeats is not merely caused by serialization rebuilding objects.
- Node root entries739938 (mean8.145); edge entries3437595 (mean13.138). String-valued root entries3553028/4177533 =85.0509%. The largest repeated edge keys are project_id/repo_prefix/scope_id/workspace_id, each261650 occurrences; these are different model maps and cannot be interned under independently mutable metadata semantics. Strings and other scalar values already copy by value; current cost mainly allocates/writes independent map storage, not duplicating string backing bytes. No claim that arbitrary nested values are immutable.
- Two loaded-node CloneMeta-only samples129.729/134.003ms,47358080B and374302 allocations each; loaded-edge371.847/361.738ms,227207336B and1049390 allocations each. Direct-node143.929/120.990ms and direct-edge431.025/419.217ms, with exactly the same allocations. Total274565416B/1423692 allocations per traversal. These are cumulative allocations for standalone CloneMeta calls, not retained/peak memory or additive full-snapshot wall times; no timing comparison between reconstruction modes is presented as a speedup.
- Static ownership audit: indexed snapshots memoize original Node/Edge pointers, so each graph object invokes its metadata clone once across all secondary indexes and both adjacency directions. Snapshot validation normalizes access boundaries and validates identities/endpoints without another CloneMeta. Writable CloneContext deep-copies in snapshotStructure; the persisted deduplicator already uses lightweight normalized keys on ordinary unique edges and only shallow-copies metadata for fallback/duplicates. Do not infer a second deep copy from its normalization helper. This investigation covers the fixed Phase2 snapshot boundary, not a new whole-Resolver call trace or a proof that all later read sessions are necessary.
- Regression intentionally shares a root/nested map and slice across source ownership boundaries, then verifies existing CloneMeta separates sibling fields, separate clone results and source data. Pointer-memoizing metadata would violate that observed behavior even if shared input maps were encountered. Cyclic inputs are bounded and nil/empty statistics remain distinct. Unit tests/race/indexer vet and existing replay helper regressions pass; new unit JSON tests are below1s, no ordinary short skip. Go coverage excludes the diagnostic _test.go implementation, so no indexer coverage threshold claim; no workspace-wide suite.
- Decision: no safely removable repeated metadata copy found within this boundary. Do not implement a speculative production candidate, retry the rejected maps.Clone/string shortcut/capacity hint, share mutable maps, or add a cross-snapshot cache. Consequently no candidate stage gate or two-pair end-to-end run is started, and no production speedup is claimed. Retain verified diagnostics and analysis only. If optimization continues, investigate read-session creation/count under a separately evidenced scope rather than memoizing Meta values.
- Evidence:LocalAppData/mgcodesec/benchmark-results/meta-ownership-20261201,loaded/metadata.json,captured/metadata.json,analysis.json,unit-tests.jsonl and separate logs/binary hash. Both graph/source identities remain unchanged; loaded artifact manifest/payload identity also remains unchanged. Merge tools/records locally and clean the temporary worktree; remote updates and pushes remain excluded.


## 2026-12-02 Standalone metadata count candidate on main

- Extract only shadow_load.go and two related count test/benchmark files from22da98d6 onto main385f62a1. No Resolver/session or publication instrumentation changes. Scope/workspace/repository/source-owned edge count semantics and transaction boundaries preserved. Combined query operation context is shadow_metadata_count_repo_facts; error classes remain unchanged.
- Validation and fixed-Enola no-semantic full-index comparison pending. This is an independent review candidate, not merged. Prior publication evidence on the Resolver-session branch is supporting local evidence only, not acceptance on main.
- Worktree setup correction: git -C changes relative path resolution, and git worktree move into an existing directory nests the worktree. Use absolute paths and nonexistent destinations; verify empty setup directories before nonrecursive removal. No original worktree or data was removed.

### Main-based metadata acceptance result (2026-12-02)

- Frozen code candidate 2033553b against main 385f62a1 completed B1/O1/O2/B2 fresh Enola3095dbdf LF indexing, 429 files, Semantic/GoAnalysis/LSP/SCIP disabled, four workers, 75% Job CPU and 12GiB Job commit ceiling. Fixed shared Go caches, no worker profiles or concurrent validation, no discarded or repeated timing samples.
- Wall seconds: baseline 266.131/266.783, candidate 265.562/265.463; median -0.35%. Sampled CPU median -0.76%; Job peak commit median +1.25%, paired +3.75%/-1.26%. Predeclared paired/median wall and CPU +3% and paired peak commit +5% gates pass. Two runs per version cannot establish a meaningful end-to-end speedup.
- All eight complete fact tables match across all four runs: 91,572 persisted nodes and 265,870 edges. Quality, static scope metadata, independently recomputed repository counts, full FTS rows, schema identities, integrity/FK/endpoints/Origin/scope/projection checks pass. Source/build stability and explicit no-Semantic configuration pass. Existing eight partial C/header parse diagnostics are preserved, not silently treated as clean parsing.
- Targeted full graph/graph_sqlite package tests pass at 82.0% coverage; targeted shadow metadata regression and graph/graph_sqlite vet pass. No module/workspace-wide or race run. External modfiles mirror identical adjacent dependency commits and go-pointer replacement under GOWORK=off without changing repository dependency locks.
- Evidence and validated Git bundles: LocalAppData/mgcodesec/benchmark-results/metadata-main-full-20261202-092217. Production code remains frozen; this follow-up is documentation only. User review of local merge/cleanup is pending; original Resolver worktree and historical evidence remain intact. Overall ledger and cleanup scope live in root todo/索引性能优化历程与对比记录.md.

## 2026-12-01 graph query budget propagation

- Add an explicit `FlowQueryBudget` to `GraphQueryRequest` and `CallQueryRequest`. Caller/callee queries apply node, edge, path, state, fanout and candidate ceilings through the existing canonical flow-query policy; request depth and result limits remain bounded by their effective limits.
- `GraphQuery` applies the same explicit budget to taint-path requests. The query service continues to report stable truncation reasons and does not create a second traversal path.
- Targeted call-query truncation and GraphQuery budget tests pass. No full CodeIndex suite was run.

## 2026-12-02 Remote integration candidate

- Merge origin/main7c38423b with local main5d67053c in an isolated integration worktree; preserve accepted local optimization and remote query budgets/call source spans. Parser combines local9e36787 and origin/main6fef996; Semantic/Vulndemo remain unchanged and MGSAST advances to its accepted remote head.
- Both parents independently used ParserContractRevision123 for different changes (bounded source admission versus exact invocation spans). Use124 for the combined contract, retaining Go extractor101, and explicitly reject both parent snapshots. Keeping123 would accept local indexes lacking remote source-span facts. This is a new combined identity, not a change to either parent's historical claim.
- Preserve both complete implementation-note sections. Targeted verification and fixed-source no-Semantic full-index comparison are pending; no local main merge or remote push is authorized by this candidate's existence.

- Both parents independently used ParserContractRevision123: local changes shared parse admission deadlines and remote changes exact call occurrence metadata. Increment the combined contract to124 and explicitly reject both parent snapshots (Go extractor100 remote and101 local); preserve Go extractor101. Keeping123 would allow local no-span indexes to appear current after merging spans. Preserve both implementation note sections rather than choosing a side.
- Root merge cannot automatically reconcile divergent submodule pointers and printed object lookup errors during recursive submodule comparison. Verify local and remote parents are ancestors of each completed module merge, then stage those merged commits as root gitlinks. No dependency is reset to either parent and no missing-object error is ignored as proof of a valid merge.

### Remote integration acceptance: held for contract decision and regression (2026-12-02)

- Frozen candidate2383055f, Parser6d24b8b and MGSASTce4134fb retain both local and remote histories. Local main remains5d67053c; the primary workspace remains unchanged. Targeted analysiscontract, edgeidentity, toolscontract, queryserv, queryprojection, SQLite, contracts and Go closure/Chi/captured-flow regressions pass; corresponding CodeIndex vet passes. Parser basetypes/graphcopy/tsemitter/prequery tests and vet pass. MGSAST budget/classification compatibility tests and vet pass; no live model, frontend, module/workspace-wide or race acceptance was run.
- Coverage: analysiscontract88.1%, edgeidentity94.4%, toolscontract86.4%, queryserv81.8%, queryprojection100.0%, SQLite82.0%, contracts87.6%; Parser graphcopy96.7%, tsemitter89.5%, prequery88.7%. Basetypes76.5% remains below80% (primary baseline76.2%). Do not claim blanket coverage compliance or indexer/MGSAST package coverage for filtered tests.
- Fresh fixed Enola3095dbdf LF B1/O1/O2/B2, 429 files, Semantic/GoAnalysis/LSP/SCIP disabled,4 workers,75% CPU,12GiB Job commit. Baseline wall269.146/267.332s, candidate287.705/288.291s: median268.239 to287.998s (+7.37%). Sampled CPU479.08594 to520.91406s (+8.73%); peak Job commit3845257216 to4123080704 bytes (+7.23%). Both pairs fail predeclared +3% wall/CPU and +5% memory ceilings. Preserve all four samples; no favorable reruns or relaxed gates.
- All four databases contain91572 nodes/265870 edges. Raw changes are restricted to new call_source_span edge metadata and corresponding surrogate-edge-ID remapping in candidate sidecars. All other eight-table facts match after removing only that declared field in a secondary view, while raw hashes/differences are retained. Each version repeats with identical raw facts. Both candidate runs have45497 spans, independently validated for Calls-only shape, frozen-source bounds and byte/line/column consistency. Quality, static scope rows, independently recomputed counts, FTS, schema identities and integrity/FK/endpoint/Origin/scope checks pass. Persisted contract differs only123 to124. All source manifests and external dependency-modfile/sum equivalence checks pass.
- Phase wall medians locate16248ms of the19760.5ms worker increase in resolver_pipeline, including7063ms in resolve_contracts; nested timings are not additive. Generic reflective CloneMeta and new span containers are hypotheses, not profiled causal attribution. Do not roll back typed evidence isolation or remove spans merely to improve performance.
- Additional compatibility regression TestMetaOwnershipCounts FAILS: local behavior detaches sibling maps (left/right) while remote graphcopy memoizes references, so changing cloned left also changes cloned right. Remote TestCloneMetaMemoizesRecursiveReferences deliberately requires shared pointer identity and cycles. These represent different ownership assumptions; preserve both tests and request an explicit contract decision before changing either behavior or assertion. The source-index workload lacks repeated maps at the measured boundary, so equal persisted Enola facts do not prove ownership-contract compatibility. No assertion was weakened and no speculative repair applied.
- Evidence:LocalAppData/mgcodesec/benchmark-results/remote-integration-20261202-100823. Initial external-modfile preparation used a root cwd and failed before timings; corrected to actual module cwd. Verification preparation failed to save a script, then an inline summary used the Revision JSON name instead of ContractMetadata's __codeindex_context_contract. Correct the verifier to the persisted key, save incremental reports and rerun read-only validation only; no timed sample was replaced. Final full-comparison.json is complete; performance acceptance remains false.
- Hold integration worktree/branches, bundles and all raw evidence for user choice. No primary merge, cleanup or remote push. Follow-up requires choosing the CloneMeta contract and whether to repair or explicitly accept measured performance cost.

## 2026-12-02 Local-first clone repair and pending-context lifetime investigation

- User chose sibling-field independence and local performance code as the foundation. Parser4d602c0 restores independent branches while retaining typed containers and active cycles;6489d16 adds immutable Go-type copy plans and bulk value-slice copies. Original CodeIndex ownership regression is unchanged and passes. This supersedes the earlier unresolved CloneMeta-contract status; no primary merge or push.
- First clone-only acceptance still fails (+5.71% wall/+7.09% sampled CPU/+7.76% Job peak); separate O3 profile locates generic typed diagnostic-slice reflection. Type-plan acceptance brings wall/CPU within original3% bounds (+1.95%/+2.81%) but Job peak+7.34% still fails5%. Full facts, quality, FTS, static scope/count/contract identities and integrity pass; candidate eight-table raw fact hashes equal the original remote-integration candidate, with45497 valid new spans. Full evidence and all failed samples retained under clone-isolation-20261202 and clone-type-plan-20261202.
- User selected broader read-only snapshot lifetime analysis. Static audit finds normal Resolver contexts detach their reader into resolverContextReader and are not stored on Resolver; do not assume a leaked whole snapshot from a closed lease. The first profile's final high-water first appears at72.001s in pending-dataflow batch construction. ResolvePendingDataflowFacts directly calls buildResolverContext, bypassing the already accepted bounded lexical decoder reuse despite a pipeline reuse lease remaining active. This duplicates decoded immutable indexes while retaining the previous round's cached facts.
- Keep pending's existing direct graph-read boundary and rebuild every mutable context/index per batch. Route both snapshot and pending builders through one lease/mutex/cache-lifecycle authority, caching only canonical-file-ID/exact-wire immutable lexical.Index values. No whole-context reuse, cross-round persistence, new full snapshot, snapshot write sharing or forced GC. Existing graph resolution write barriers and analysis identities remain unchanged. This is not a retry of rejected contracts preparation/session candidate319d7359.
- Five public-path micro samples, enabled lease: before median4814876ns/4898051B/10214 allocations; after20491ns/8438B/110 allocations. Disabled lease remains a fresh decode (~4.9MB). Regression verifies actual public pending wiring, same-wire pointer reuse, changed-wire refresh, file deletion pruning, release/no-retention and no added graph read sessions. Full calltarget/pipeline/dataflow tests and vet pass; coverage82.4%/76.2%/73.3% (unchanged latter deficits, no blanket80% claim). Targeted indexer pending/ownership/closure/capture tests pass. MGSAST ModelProjection tests now explicitly selected for multiagent/promptscan/rule; previous PrivateEvidence regex did not select the differently named projection tests, so it was supplemented without claiming earlier coverage.
- Full same-source acceptance for pending reuse remains pending. Primary worktrees unchanged; current candidate retained for user review. Root performance ledger owns overall numbers. No module/workspace-wide, frontend/live-audit or race run.

### Pending trial rejected; snapshot lifetime analysis completed

- Pending reuse trial bf11c8eb completes all four fresh no-Semantic samples: B1/O1/O2/B2 wall266.850/284.292/264.778/286.698s, sampled CPU479.046875/487.484375/475.671875/497.703125s, Job peak3780280320/4234080256/4125036544/3740872704 bytes. Median wall-0.81%/CPU-1.39% cannot override paired wall+6.54% and paired memory+12.00%/+10.27%; median memory+11.14%. Do not infer a consistent overall improvement from the synthetic decoder benchmark. Complete facts/quality/scope/FTS/integrity checks pass and candidate repeats remain raw-identical. Keep every sample; no favorable rerun or raised ceiling.
- Archive attempted source/tests as pending-lexical-20261202/attempt-bf11c8eb.patch and verified attempt-codeindex.bundle, then restore only the three attempted production files from pre-trial cca290a9 and remove the trial-only public-path test/benchmark. Retain its commit and evidence in history. Restored calltarget/pipeline and unchanged metadata ownership regressions pass. Current production Go source equals measured type-plan candidate (CodeIndex cca290a9, Parser6489d16); docs may advance. Do not retry this as an established memory fix.
- Diagnostic-only build overlays add weak graph/file-node observations and one explicitly labeled first-pending GC probe; no overlay hook, public tracing API, weak registry or forced GC enters repository production code. One whole-input diagnostic records12 read sessions (1 Phase2 plus11 Resolver), max1 logical lease open, and all closed at completion. At first pending entry no lease is open;430 old file-node observations survive before the probe. After one diagnostic GC, all tracked old graph/file observations are gone, HeapAlloc3001814904 ->982913096 bytes, while HeapSys3543695360 bytes remains unchanged. Returned/published objects can legitimately outlive leases; these weak probes do not inventory every edge/model.
- This evidence rejects the specific forgotten-lease/persistently retained whole-snapshot hypothesis for the observed boundary. It supports collectable transient allocation/GC and heap-reservation pressure; it does not prove an intrinsic minimum Job peak, a process-wide absence of leaks, or that forcing GC is an appropriate production repair. HeapAlloc/HeapSys/Job commit must remain separate metrics. The diagnostic database's eight raw fact-table hashes exactly match the uninstrumented pending trial, despite the observation/GC perturbation.
- Evidence:LocalAppData/mgcodesec/benchmark-results/snapshot-lifetime-20261202 (overlay sources/hash/build binary, plan, weak trace, after-GC heap, analysis.json, facts-check.json and logs). Preserve successful local-first clone and immutable-type copy repair; current full acceptance remains the earlier type-plan result (+1.95% wall/+2.81% CPU/+7.34% Job peak, last gate still failing). Primary main, workspace and remote remain unchanged. Further memory work should target allocation before/during snapshot/context construction and requires its own evidence; do not share mutable model metadata or silently relax5%.


## 2026-12-02 Snapshot validation allocation trial: full acceptance failed, reverted

- Two isolated changes were measured before combining: callable read-only validation avoids internal defensive copies, then snapshot-only endpoint collection bypasses ids/seen/existingNodes for dense graphs. Trial0e79553c keeps standalone edge validation and ordinary mutation collection. Primary map keys and canonical shard routing preserve getNode behavior; all endpoint errors return through the old fallback, retaining unusual caller-mutated Node.ID outcomes and candidate diagnostics. Sparse graphs keep the old path. No write index, model isolation, public API, ID codec, rule, budget or analysis revision changes; no new production file/package.
- Differential/full-clone tests cover valid and malformed endpoints, projection error priority, scoped/unscoped, dense/sparse, unresolved targets, missing-node candidates, nil/secondary/wrong-shard/changed-ID/duplicate-key cases, including a wrong-shard unchanged-ID graph accepted by old fallback. Memory/store package tests pass (83.9%/69.3%; unchanged shared-store coverage deficit remains), relevant vet passes. SQLite/contracts/pipeline full-mode targeted package tests pass. New unit JSON events <=0.01s, so no short skip; no module/workspace-wide or race run.
- Five-repeat endpoint micro medians: repeated2048 edges303939 ->115538ns,284225 ->1832B,20 ->3alloc; unique-unresolved2048 edges1818811 ->957433ns,518590 ->228001B,8241 ->4128alloc. Four-edge cases keep the same allocation counts and have small timing variation. Native429-file Phase2 input has90847nodes/261650edges/5466pending; all three captures have identical native facts/types/source hashes. Ordinary snapshot allocation before/scopes-only/combined900965304/875888040/827527728B, respectively; combined -8.15% (about70MiB). Node validation112019592 ->86829216B and endpoint validation69063784 ->20539888B are per-stage counters, not peak savings.
- Pre-registered B1/O1/O2/B2 complete no-Semantic Enola uses fresh databases, shared fixed caches,4workers,75%CPU/12GiB Job and no concurrent tests/builds/verification/profiles. Wall265.618/267.481/269.760/265.549s; CPU472.484375/489.53125/487.3125/473.390625s; Job peaks3796647936/4325261312/4066775040/3777142784B. Median wall+1.1435%, CPU+3.2741%, peak+10.8036%. Pair1 wall/CPU/peak+0.7014/+3.6079/+13.9232%; pair2+1.5858/+2.9409/+7.6680%. CPU and peak gates fail; no favorable reruns or raised thresholds.
- Eight complete facts/quality/FTS/source-owned scope counts/static contracts/integrity/endpoint checks pass;45497 declared new spans validate against source in both candidate runs. Candidate repeats and prior type-plan candidate raw hashes match. Existing partial diagnostics remain; correctness success does not override performance failure. No individual full-Enola isolation of the two changes was run; do not infer each one causes regression or assert GC as the cause.
- Archive attempted commits Parser731505a/CodeIndex0e79553c, complete patches and verified module bundles under LocalAppData/mgcodesec/benchmark-results/snapshot-validation-20261202. Restore both production files and remove trial-only tests; original callable, Memory/store and TestMetaOwnershipCounts/Bounds pass. Current Go source equals pre-trial CodeIndex7ca46675/Parser38408c (measured type-plan production cca290a9/6489d16). Preserve the earlier necessary copy repair, main/worktree and remote. This combined allocation-only proposal is rejected as a peak-memory fix; further work needs evidence at the actual Job high-water, not another favorable microbenchmark.

### Resolver context scope trial rejected at the Job peak gate

- The integration trial separated pending and callback construction from full resolution (92275687, f3fc8b07, 3096c0d2). Pending kept the per-batch graph reads and lexical validation order, dropping unused derived indexes. Callback retained node and lexical lookup indexes and strict read validation. Full resolution reused node-kind views and the checked edge set only inside an existing backend read session. No cross-round cache or analysis revision change.
- Targeted tests and vet passed. SQLite snapshot parity reduced full-edge and node-kind reads from 3/3 to 1/0. Memory and SQLite tests confirmed the next pending batch sees new calls, and the public callback test selected both a closure initializer and a direct function. Candidate calltarget coverage was 83.0%; pipeline/dataflow/externalflow were 76.2%/73.3%/68.2%, respectively.
- Fixed Enola 3095dbdf LF, 429 indexed files, no Semantic/GoAnalysis/LSP/SCIP, fresh DBs, 4 workers, 75% CPU, 12 GiB Job. Sequential B1/L1/O1/O2/L2/B2 included two main controls and two exact pre-trial integration controls. Candidate median wall/CPU/Job peak versus main changed by -0.06%/+1.27%/+13.88%. Paired peaks increased 19.38% and 8.44%, exceeding the +5% ceiling. Versus the pre-trial integration, the candidate median wall/CPU/pending-pass wall changed by -1.98%/-1.80%/-9.83%, while median peak increased 3.42% and paired peaks changed +7.69%/-0.85%.
- Both exact pre-trial comparisons matched all eight complete fact tables. Main controls matched after the previously approved call-source-span and context contract differences; 45,497 spans per candidate, source positions, index quality, source-owned scope counts, FTS, endpoints, foreign keys and SQLite integrity passed.
- The separate instrumented run observed 5 full, 43 pending and 2 callback builds. Median pending process-wide allocations attributed to the edge read/sort/index window and lexical validation window were about 174 MB and 153 MB per build. The final Job high-water was first observed at 73.0 s during a pending build, following a GC that reduced HeapAlloc from 3.69 GB at 72.0 s to 1.17 GB at 72.5 s while HeapSys rose to 4.29 GB. These are sampled values and cumulative allocations, so they do not establish exact live ownership or the causal effect of individual changes. All eight diagnostic fact hashes matched the uninstrumented candidate.
- Revert the three combined trial changes after the peak gate failure. Staged Go sources exactly match pre-trial 86170bcd, and restored calltarget/pipeline/dataflow/externalflow tests pass. The necessary metadata ownership repair remains in the integration branch. Retain all normal and separately instrumented samples under LocalAppData/mgcodesec/benchmark-results/resolver-context-20261202-163632. Do not treat the measured per-pass or microbenchmark improvements as evidence that any isolated change improves the full-run peak.

## 2026-12-02 动态调用目标证据统一

- Resolver 复用 `parser/modelutils/dynamicdispatch.CallableValueMatches`，PHP／Rust 按持久化的初始化声明身份匹配函数和闭包；文件、作用域及候选预算检查仍归 Resolver。真正未知的 PHP 调用保留有界跨文件候选，不按名称随意确认目标。
- Parser 统一源码证据优先级，覆盖 PHP、Rust、Go、Java、C#、Kotlin；适配器负责语言 AST 与词法证据。分析契约更新为 Parser 125、Resolver 122，并更新六种语言 extractor revision，旧索引必须重建。
- 26 组内存／SQLite 定向回归通过，每组验证初次索引及关闭后重开。最终 `go test -count=1 -timeout 30m ./codeindex/indexer` 通过，耗时 616.902 秒；此前中间版本完整运行 657.893 秒也通过。相关 vet 和 whitespace 检查通过。
- 原始 774.334 秒基线采用 JSON 事件输出，当前完整测试采用普通输出；输入及输出方式未按性能实验冻结，不能据此宣称性能收益。未进行 workspace 全量或 race 测试，未合并或推送。
- 相关 calltarget／analysiscontract 覆盖率为 82.4%／88.1%。Parser 有 3 个主分支已复现的 Pipeline 快照失败；共享 endpoints 覆盖率 79.6% 仍低于 80%（原基线 78.9%），不可宣称全部验收门槛通过。

### 2026-12-02 全解析器证据验收补齐

- 复用 vulndemo 的12类提取器证据矩阵，新增24组 Memory／SQLite 初次索引及重开检查；另有4组 MyBatis 跨文件唯一／歧义后端回归。原26组动态目标回归及11语言 BindingMatrix 继续执行。Semantic 由现有确定性测试配置关闭，不据此声称验证外部语义 provider。
- MyBatis 持久化测试发现 namespace 误连：Parser 单独保留 unknown 外部引用仍会被普通名称回退升级为本地目标。新增 Resolver 语言适配器，以 namespace＋节点类型＋名称匹配，并复用 scope/project/workspace/repo 隔离及统一 edge replacement、候选持久化规则。不存在精确目标则保持 unresolved，多个精确目标保留有界候选。该行为同时验证 include 和 resultMap；没有按名称任取一个目标。
- ParserContractRevision126、ResolverRuleRevision123；新增 MyBatis extractor identity1，更新 C30、C++54、Python72、JavaScript45、TypeScript128。旧契约和缺失 MyBatis identity 的图必须重建，缓存不能沿用。
- 相关 analysiscontract／calltarget 包测试及 vet 通过，覆盖率88.1%／82.4%。新增集成测试是确定性正确性门禁，不因使用存储或重开而在 short 模式跳过；按 JSON 事件检查实际耗时。未进行完整 indexer 包、workspace、race 或配对性能验收；此前616.902秒属于上一候选，不代表本次新增修改的完整包耗时。
- Parser 仍有3个原分支已复现的 Pipeline 快照失败和部分包覆盖率欠项，详见 Parser implementation-notes 的全提取器证据检查。保留独立工作区，未合并、推送；性能优化尚未开始。

### 2026-12-02 验收收口与诊断身份编码性能对照

- 上节快照欠项已修复：历史投影漏排除已独立验收的 call_source_span，而不是生产事实丢失。保留旧摘要并新增精确位置／round-trip 断言后，完整 Pipeline 包通过。项目正式语言覆盖率脚本全部通过，TypeScript 合并口径90.0753%；callsutils／endpoints 独立覆盖率97.0%／85.4%，basetypes 在本包＋Pipeline＋Registry 范围85.1%（独立本包仍77.7%）。详见 Parser 对应收口记录。
- 对当前正确性候选重新剖析 TestHTTPMultiLanguageCandidates/php/memory，初次＋重开均执行完整原测试，不删候选、路径、诊断或观察日志。基线 CPU sample62.11s、wall43.75s；gapIdentity 累计35.61% CPU。alloc_space 采样估算总103.77GB，其中 Builder 写入75.63GB、gapIdentity累计80.46GB。累计分配不是峰值或存活内存。
- 仅改两个生产编码点：queryPrefixIdentity 先计算精确长度并一次 Grow，以栈缓冲写入十进制长度；Parser 的诊断身份用直接连接替代 fmt。分隔符、字段顺序及字节值保持一致，不增缓存、不更改预算或分析／查询契约。差分测试覆盖 nil／空字符串、Unicode、NUL、长度十进制边界及整数极值；prefix fuzz5秒完成63326次输入，无失败。
- 冻结优化前后独立测试二进制，未开启 profiler 的顺序 B1/O1/O2/B2 同输入、同原测试输出方式，无并行测试／构建／剖析。wall44.2263978/25.6183274/25.8402596/43.5840509s；进程CPU63.890625/33.578125/34.859375/62.15625s；200ms采样的进程峰值工作集1478221824/1468465152/1465638912/1474707456B，全部PASS。两样本中位wall43.90522435→25.7292935s（-41.3981%）、CPU63.0234375→34.21875s（-45.7047%）、峰值工作集1476464640→1467052032B（-0.6375%）。该内存口径不是 Job commit。
- 独立优化后剖析估算累计分配53153.20MB，约51.91GB，相比基线约减半；保留两个原始 profile，不能把该比例当作峰值节省。旧/新无前缀 gap collection 微基准三次中位：1000条964572→744303ns、5036→3034alloc，10000条8326425→6507203ns、50110→30101alloc；端到端结论只使用上项配对样本。
- 优化后 basetypes、Pipeline、callsutils、endpoints、graph/graphquery/...、tools/flowquery、tools/queryserv 相关包完整模式测试通过，全部12类矩阵、54组新旧存储回归及BindingMatrix通过；相关vet、whitespace和fuzz通过，traverse单包覆盖率84.4%。没有重跑整个indexer包、workspace、race或Enola全量索引；此处41.4%仅指PHP内存索引与查询测试，不能外推为纯索引或SQLite整体收益。
- 二进制及CPU／分配profile位于 LocalAppData/mgcodesec/benchmark-results/query-diagnostics-20261202-2124，覆盖率profile仍在仓库外。保留全部配对样本，未放宽门槛或替换不利样本。当前修改继续保留在独立工作区，未合并或推送。

### 2026-12-02 冻结后验收发现 PHP 快照顺序漂移

- 初始冻结根31a3065／Parser75a2369／CodeIndex61e9d6d2。PHP SQLite B1/O1/O2/B2全部通过，wall110.4990377/90.424776/89.4229682/109.9307127秒，CPU137.34375/109.3125/111.046875/143.5秒；中位wall-18.4104%、CPU-21.5367%，采样峰值工作集-0.1591%。这些是修复顺序漂移之前的索引＋查询样本，不是纯索引结果。
- 独立完整结果指纹：Memory376条一致；SQLite全部372条查询及两次边集合一致，但初次／重开节点集合摘要不同。独立节点对照定位为PHP词法快照中不同名称绑定的数组顺序不确定。未忽略字段、重排数组或放宽验收标准。
- 用户选择修复PHP生产端的两处map输出后，重新冻结基线和候选。PHP extractor70→71，新增旧契约拒绝回归。之前完整indexer运行因候选将变更而中止，不能记为通过；完整包、重新配对、完整事实一致性和Enola验收待新的冻结版本执行。基线和候选都保留此正确性修复，性能差异仍仅为两个身份编码点。

- 第二次冻结b85a232／Parserb98d28c／CodeIndex4fc07bdd的Memory／SQLite各376条完整结果及图事实指纹全部一致，原数组顺序漂移消失。随后完整indexer JSON运行842.884秒失败：538个顶层测试通过、3个跳过、Laravel别名1个失败；消费约2.80GB JSON事件。最慢HTTP多语言测试287.23秒，其次回调候选28.25秒、增量回调23.08秒、词法持久化22.26秒。该失败运行只用于定位和慢测分布，不记为完整验收通过。
- Laravel实际根因位于共享NodeEmitter将编码FileID当物理路径规范化，破坏PHP命名空间，导致控制器文件的定义边端点校验失败。修复共享生产端后，Memory／SQLite初次及重开定向回归通过；新增文件成功数、失败／跳过文件检查和JSON形态无损handler比较。保留原同名控制器排除和唯一provider断言，不以宽松package匹配补救损坏身份。分析契约126→127及旧图拒绝回归同步完成。
- 最终完整包将使用普通go test输出，避免再序列化数GB成功观察日志；慢测分布明确归属于上述JSON运行，不能将两者时间差当作代码提速。重新冻结后的纯索引、配对性能和完整结果一致性验收待执行，未合并或推送。

### 2026-12-02 最终冻结后的完整验收与热点选择

- 冻结代码根bf95766／Parserb97abef／CodeIndex92874344。基线只用overlay回退search.go与ValueFlowDiagnosticIdentity的编码优化，保留全部解析／确定性／文件身份修复；独立二进制、源清单及hash位于LocalAppData/mgcodesec/benchmark-results/final-acceptance-fileid-20261202。旧的两次冻结、原始失败及全部样本均保留，未替换不利数据。
- Memory／SQLite各376条完整QueryResult及节点／边集合指纹一致，覆盖初次索引和重开，不剔除诊断／前缀／候选，也不重排事实内部数组。完整indexer普通模式通过：go test -count=1 -timeout=30m ./codeindex/indexer，包831.617秒，命令wall834.174秒。正式语言覆盖率脚本全部通过，相关vet／whitespace通过。慢测分布仍归属于上一轮JSON失败运行，不据两种输出模式的耗时差宣称提速；未扩大为workspace、前端或race验收。
- PHP Memory顺序B1/O1/O2/B2：wall57.6098386/36.1957757/36.4370023/56.1069572秒；进程CPU78.5/48.515625/48.84375/79.8125秒。中位wall56.8583979→36.316389秒（-36.1284%）、CPU79.15625→48.6796875秒（-38.5018%）；200ms采样峰值工作集中位1467678720→1467709440字节（+0.0021%）。全部PASS。
- PHP SQLite同顺序：wall163.0672147/136.1519883/135.3425906/153.2712383秒；CPU200.125/158.171875/158.0625/188.09375秒。中位wall158.1692265→135.74728945秒（-14.1759%）、CPU194.109375→158.1171875秒（-18.5422%），采样峰值工作集中位1581647872→1574684672字节（-0.4402%）。全部PASS。两种后端均包含原完整索引／查询／重开／观察工作，无profiler或并行测试／构建；该工作集口径不是Job提交内存。
- 固定Enola3095dbdf LF，429文件，Semantic／GoAnalysis／LSP／SCIP均由实际summary确认关闭，4workers、75%CPU／12GiB Job上限。四轮B1/O1/O2/B2新库wall459.770/463.716/408.648/555.935秒；采样CPU752.421875/755.953125/696.734375/720.125秒；Job峰值4133343232/4166365184/4476420096/4320247808字节。中位wall-14.1125%、CPU-1.3486%、Job峰值+2.2380%。两组wall变化+0.8583%/-26.4936%，CPU+0.4693%/-3.2481%，Job峰值+0.7989%/+3.6149%；既定配对／中位wall与CPU+3%、Job峰值+5%门槛全部通过。耗时波动很大，不能据中位-14.11%宣称稳定的纯索引提速。
- 四份数据库两组交叉版本及两组同版本重复的八张完整事实表全部一致：93352节点、261587边。FTS全部字段与源节点投影一致，静态scope／schema／分析身份一致，仓库节点数与source-owned边数独立重算一致；完整性、外键、端点、Origin／scope、UNRS节点及持久化投影检查通过。源清单保持不变；保留8个部分解析文件（185个parse_error计数）、3114条value_definition_missing及429条stage_disabled诊断，文件状态partial279／success150，无失败文件或索引超时。事实一致不等于没有值流缺口。
- 独立O3 worker CPU剖析不计入计时样本，516.160秒；与正常O1完整八表、质量及完整性再次一致。profile总样本1009.17秒，OS进程CPU采样694.75秒，不能把profile中的syscall/cgocall样本直接视为实际CPU消耗或可节省比例。CheckpointWAL累计203.80样本秒，其中197.51来自runCheckpointLoop，6.29来自准备完成时调用。worker模式按设计不启动父进程CPU profiler，空的parent-cpu.pprof不是额外失败证据。
- 最后一组wall差147.288秒，其中publish_graph_snapshot从B2的228.397秒到O2的89.220秒，贡献139.177秒波动；Resolver差7.112秒，嵌套阶段不可重复相加。源码确认所有磁盘store当前每5分钟后台TRUNCATE checkpoint，私有staging也启动同一循环，且完成／关闭仍有显式checkpoint。该重叠是下一项需定向复现的明确线索，尚不能断言锁竞争是全部波动的唯一原因。
- 下一项建议在共享SQLite层统一维护策略并区分数据库生命周期，先仅调整私有staging周期任务，保留最终checkpoint和关闭／回滚边界。全局修改还涉及长期实例、长读事务、手动checkpoint及关闭协调，范围待用户选择；privateNewStaging会在提交后清除，不能直接作为永久维护模式。本轮尚未修改WAL生产代码，未合并或推送。
- 比较脚本import曾生成cmd/indexdiagnostic/__pycache__/compare.cpython-314.pyc；仅删除本轮产生的已核实缓存，未保留仓库内输出文件或改变测试输入。

### 2026-12-03 SQLite 生命周期统一：功能通过，性能验收未通过

- 通读链路为 ProjectService → native/worker preparation → Indexer shadow transaction → SQLite → writer sealing → filesystem publication → readonly snapshots。根因不只是五分钟定时器：私有产物继承在线维护策略；privateNewStaging 是一次性延迟索引资格，提交后清除，不能代表完整生命周期；连接池的自动 checkpoint 仍开启；旧 CheckpointWAL 用 Exec 丢弃 SQLite 返回的 busy/WAL/checkpointed 三列，SQL 成功被错误视为 TRUNCATE 完成；发布前删除非空目标 WAL 会掩盖未封存状态。
- 方案取舍：只停 staging 定时器不能解决连接级自动 checkpoint 和封存错误；所有 store 全局停维护会让长期在线库失去回收机制；采用不可变 StorePurpose 统一策略。Online 保留每连接 1000 页自动 checkpoint 和有界、可取消、跳过写入及 shadow transaction 的低优先级 PASSIVE；Artifact（新建与复制增量）在每个连接禁用自动和周期 checkpoint，仅在封存时严格 TRUNCATE。只读和内存库不启动 WAL 任务。journal_size_limit 是重置后保留大小，不是活动 WAL 硬上限。
- graph_sqlite 维护唯一的 Checkpoint/Seal/Close 核心：实际读取结果行、区分 SQL 执行与完成、保留等待/SQL 耗时；writeGate 支持取消准入；关闭先取消维护再取写锁，所有未提交 shadow transaction 回滚。Seal 成功同时关闭 writer，之后不能产生新 WAL；失败结果在重复关闭时保留，不能把普通 Close 当作封存成功。Pinned-reader 回归已复现旧实现错误返回 nil，改后按 ErrCheckpointIncomplete 拒绝封存。
- indexprep.StagingMode 统一 native/worker 的 none/new/copied 所有权，替换旧 PrivateStaging bool；旧 worker JSON 字段显式拒绝，不提供兼容包装。复制使用独占创建并拒绝已有目标 sidecar；读写关闭错误保留。Indexer/Registry 在封存前关闭。CLI 同样使用 Artifact 和显式 Seal，失败分支释放资源。分析 schema、事实、诊断、预算和分析契约不改变。
- ProjectService 强制注入 ValidateReady，并在实际发布准入闭包内执行；适配层与复制路径复用 indexprep.ValidateArtifactReady，拒绝非空 WAL/journal，禁止通过删除它们让产物看似完整。发布失败保留旧文件；增量失败只有显式 ErrRebuildRequired 才授权完整重建，维护/取消/存储错误直接返回。就绪检查依赖调用方拥有关闭的 artifact，不宣称支持复制外部活跃 writer；外部并发写入仍须走 SQLite snapshot/backup 或明确所有者协调。
- 包边界不新增全局 manager 或通用 util：graph_sqlite 只管数据库维护和关闭，indexprep 只管准备产物及资源所有权，projectindex 保留发布决策，adapter 负责文件替换，CLI 负责组合。新增文件按 checkpoint、关闭、写入准入、native index 资源生命周期分责；graph_sqlite 已超过文件数量预警，但本轮职责仍集中在单一 SQLite 后端，不为数量拆出循环依赖小包。
- 验证包含新库与复制增量的 native/实际 worker handler、每连接 PRAGMA、活动 shadow、固定旧读快照、取消、并发封存/关闭、普通/私有事务回滚、旧产物保留、发布闭包顺序及明确重建分类。相关完整包覆盖率、定向 race/vet、固定 Enola B1/O1/O2/B2 全事实和资源门槛待最终记录。当前在独立 fix/sqlite-checkpoint-lifecycle 工作区分支，未合并、未推送。
- 本次记录曾因 PowerShell 5.1 的管道默认 US-ASCII 导致新增中文段落成为问号；已整体替换该新增段落并使用直接 UTF-8 补丁校验。后续含中文内容不能经默认 Python stdin 管道写入。此问题未修改生产代码或测试输入。
- 完整模式定向测试命令：go test ./codeindex/graph/graph_sqlite ./codeindex/indexprep ./codeindex/projectindex/... ./codeindex/cmd/codeindex ./codeindex/cmd/indexdiagnostic -count=1 -coverprofile=<仓库外路径> -timeout=10m。全部通过；随后仅 CLI 新增失败清理回归后重跑该包并单独保留覆盖率。最终各包覆盖率分别为 graph_sqlite82.3%、indexprep81.1%、projectindex92.1%、adapter82.9%、domain100%、indexpath80%、CLI80.3%、indexdiagnostic88.1%。相关定向 race、vet 和 whitespace 检查通过。新增及修改用例的 JSON 慢测检查均未超过10秒；封存和发布正确性用例不因 short 跳过。
- 追加现有 indexer/internal/shadow、indexer 的增量原子发布、常量 sidecar、值流/词法快照重开、发布失败及重试定向回归，完整模式通过，两个包分别13.213秒、2.777秒。不扩大为整个 indexer、workspace、前端、所有语言覆盖率或全量 race 验收；此前全量结果不能冒充本轮重跑。
- 冻结基线复用上一轮 index-O.exe（SHA256845b3d0f…），与当前接受基线 CodeIndex dc89ff41／Parser88c8469 相比仅 implementation-notes 文档不同；候选154e46b7…保留完整生产源文件指纹。Enola 固定3095dbdf、1365份输入字节不变，429个索引文件，关闭 Semantic/GoAnalysis/LSP/SCIP，4workers、75%CPU、12GiB Job 上限均由实际摘要核实。正常测量 B1/O1/O2/B2，未并行构建、测试或剖析，不清空系统文件缓存。
- 四轮 wall385.291/382.116/441.111/369.250秒，采样CPU660.203125/657.5625/716.859375/645.8125秒，Job峰值4110098432/4484460544/4127162368/4124958720字节。中位 wall377.2705→411.6135秒（+9.1030%）、CPU653.0078125→687.2109375秒（+5.2378%）、Job峰值4117528576→4305811456字节（+4.5727%）。首组 wall-0.8241%／CPU-0.4000%／内存+9.1083%；第二组 wall+19.4613%／CPU+11.0012%／内存+0.0534%。原定 wall/CPU+3%、内存+5%的配对及中位门槛未通过，没有删去不利样本或放宽标准，不能宣称性能优化成功。
- 两组跨版本和两组同版本重复的八张完整事实表全部一致：93352节点、261587边；完整FTS、静态scope/schema/分析身份、source-owned计数、完整性/外键/端点/Origin/scope/UNRS与持久化投影检查通过。原有8个部分解析文件、185个parse_error计数、3114条value_definition_missing及429条stage_disabled保留，partial279/success150，无失败文件或索引超时。事实一致不等于消除这些既有解析/值流缺口。
- 进一步阶段定位：发布快照 B1/O1/O2/B2 为84.766/77.182/114.437/71.853秒，Resolver169.504/167.014/183.348/161.043秒。所有轮次的采样 private-memory 峰值均在 resolve_pending_dataflow，早于最终发布及五分钟维护，不能据本次数据把内存波动归因于 WAL 或直接认定为随机 GC。正常进程CPU与此前 syscall/cgocall 剖析样本不是同一口径；移除后台 checkpoint 热点不自动等于整体提速。
- 原始二进制、清单、四轮事件/资源/SQLite、完整对照与阶段分析位于 LocalAppData/mgcodesec/benchmark-results/sqlite-lifecycle-20261203；测试 JSON 与覆盖率亦在仓库外。冻结期间仅修复新增文档编码，生产源文件不变；计时后加强物理 WAL 清空测试，不改变性能样本对应的生产代码。分支仅保留候选，不合并或推送。下一步应分别验证生命周期正确性改造与维护策略的收益，优先剖析发布快照及 Resolver 对象持有，未授权为达到门槛随意扩大缓存或并发。

### 2026-12-03 Pending结构查询索引按用途裁剪（第七候选，三组独立完整验收通过）

- 第六候选独立worker PID21172：360.413秒、Job峰值4381286400字节、无主动GC、Job查询错误0；与正常O1八表/FTS/质量/身份/完整性完全一致。Resolver139.399秒/累计分配44.451GB，发布85.186秒/3.034GB，审计43.919秒/7.265GB，报告12.629秒/3.280GB。自然GC堆样本仍有两轮滞后，不将分配差视为峰值。复制的verify_profile脚本首次因默认编码误读BOM失败，错误副本保留；显式UTF-8重建后通过。
- CPU源码归因：context构建累计25.45秒，其中Pending调用链18.69秒；入边构建3.87秒、单元名称约1.95秒。SQLite重复身份解码仅约0.37秒，故不优先微调该处。沿Pending完整依赖确认保留节点/名称、出边归属、导入可达性、Java返回链与继承；省去反向值流、对象引用和单元名称派生索引。仍保留Defines入边以支持声明归属辅助路径；PHP规范名称索引保留，仅按相同purpose省去未使用的单元别名索引。完整Resolver及CallableArgumentTargets不变。
- 所有节点/边/导入读取及原错误检查保留，缓存生命周期不扩展。新增上下文测试检查完整边成员、精确调用桶顺序、Defines归属与派生结构边界。第一次夹具Meta未初始化、第二次错误要求出边桶顺序与完整全边排序相同，均保留失败日志；修正夹具与成员集合断言，不修改生产逻辑掩盖失败。完整calltarget/pipeline、定向race/vet通过，32项语言/后端矩阵继续执行。证据目录LocalAppData/mgcodesec/benchmark-results/pending-structural-purpose-20261203。
- 32项语言/后端顶层测试122.635秒，无失败/跳过；calltarget82.6%、pipeline80.7%，race/vet通过。候选SHA256 3cc4852ab26bdfdaad876f9046713c5d3b559c17142b56c6a063088baf788c6f，对照冻结C1 SHA256 3aafe3a330bc4a3534c03797b241bdd9217907892de52363f6086462715168c1；启动CPU4%。B1/O1/O2/B2 wall386.493/346.481/349.457/390.545秒，CPU657.03125/598.6875/599.421875/663.890625秒，Job峰值4125302784/4060532736/4056547328/4114055168字节。中位wall-10.4371%、CPU-9.2975%、Job-1.4841%；配对wall-10.3526%/-10.5207%、CPU-8.8799%/-9.7107%、Job-1.5701%/-1.3978%。全部保护门槛、四组完整八表/FTS/质量/身份/完整性及源字节检查通过。
- 首组两对wall均超过10%，但仅每版两样本；保存检查点后以同一二进制在独立目录继续B/O/O/B重复组，不把跨组百分比相加，不覆盖首组样本。
- 独立重复组位于pending-structural-repeat-20261203，使用上述同一候选与冻结C1二进制，启动CPU5%。B1/O1/O2/B2 wall389.364/347.493/348.102/388.058秒，CPU665.28125/599.96875/600.65625/665.28125秒，Job峰值4324564992/3951398912/4059185152/4048330752字节。中位wall-10.5254%、CPU-9.7656%、Job-4.3272%；配对wall-10.7537%/-10.2964%、CPU-9.8173%/-9.7139%、Job-8.6290%/+0.2681%。全部配对及中位保护门槛、四组完整事实/FTS/质量/身份/完整性与源字节检查通过。两组共四对wall均超过10%，结论仅适用于固定无Semantic Enola工作负载；继续同二进制第三组确认，原始数据不筛选。
- 第三组首次尝试目录pending-structural-confirm-20261203保留为未完成：B1为389.919秒；O1在约248秒时会话被中断，未生成summary/resources完整记录，故不纳入配对或门槛。没有启动O2/B2或事实验收。随后在独立新目录按完整B/O/O/B顺序重新执行，避免拼接不连续样本。
- 完整重跑组目录pending-structural-confirm-restart-20261203通过全部验收，启动CPU4%。B1/O1/O2/B2 wall390.569/349.741/348.409/389.026秒，CPU664.125/605.390625/599.765625/660.265625秒，Job峰值4106932224/4011405312/4077510656/4118900736字节。中位wall-10.4471%、CPU-9.0030%、Job-1.6645%；配对wall-10.4535%/-10.4407%、CPU-8.8439%/-9.1630%、Job-2.3260%/-1.0049%。四配对完整事实表、FTS、质量、身份、source bytes、SQLite完整性、外键和端点检查均通过；所有运行CPU限额75%，最大Job commit 4118900736字节，低于12GiB。四个worker资源记录退出码均为0且summary无错误；调用measure.ps1后的包装检查误将未设置的$LASTEXITCODE视为失败，因此直接调用冻结verify.py完成全部验收。三组共六对wall均超过10%，每组均单独对冻结C1比较；不把组间百分比相加，结论限定于该固定无Semantic Enola输入。初次被中断的样本仍保留为未完成记录。
- 后续顺序回归确认了上述 Pending 顺序差异：真实 `ResolvePendingDataflowFacts` 夹具用两个限定名不同、simple name 相同的 Java 父类型及继承字段，在 Memory/SQLite 和正反两种存储顺序下对照完整 Resolver；另以双父接口节点直接覆盖 `javaDeclaredParent` 的桶顺序。修复前，完整上下文按 `resolverEdgeKey` 选中首位父类型的字段，Pending 在反序时保留 unresolved，说明该边界会改变事实结果。Pending 构建现在只对 Java 类型节点的 `EdgeExtends` 出边子序列恢复同一排序，保持桶成员及其它边序列不变；两组回归共八种后端/顺序组合通过，继承字段最终边保留 `ast_resolved` Origin。calltarget 完整测试覆盖率 82.8%，pipeline 完整测试覆盖率 80.3%；回归及相关 Java 边界 race 测试、`go vet` 通过。
- 首次固定输入测量误将生产 CLI `cmd/codeindex` 当作诊断 worker：B1 完成后，O1 在 worker 启动前因缺少 `/repo` 参数退出；该目录 `pending-java-parent-order-20261203-021500Z` 的失败日志和资源记录保留，未纳入配对。随后使用正确的 `cmd/indexdiagnostic` 入口和冻结依赖构建，完成独立目录 `pending-java-parent-order-corrected-20261203-022100Z` 的完整 B/O/O/B。冻结 C1 源码为 `f540d4eb747cebfb7cf70e88518612f7b6878658`、二进制 SHA256 `3aafe3a330bc4a3534c03797b241bdd9217907892de52363f6086462715168c1`；候选 CodeIndex 源码为 `a5254e753900c5a4aef287cb9364f866f1ba9dd4`、诊断二进制 SHA256 `67ea0fef7a7b1b276ed7a330ae8b6d801e4e0130148ed27777ca13ee52fe2c10`。四轮 wall 为 388.834/349.526/352.407/390.924 秒，worker CPU 为 666.141/599.359/601.422/664.734 秒，Job commit 峰值为 4118601728/4058570752/4063436800/4073242624 字节；中位 wall/CPU/Job 分别改善 9.9807%/9.7751%/0.8525%，配对 wall 改善 10.1092%/9.8528%，CPU 改善 10.0251%/9.5245%，Job commit 改善 1.4576%/0.2407%。全部样本及中位数通过 wall/CPU +3%、Job +5% 保护门槛，但这组墙钟中位数略低于 10% 目标，且单组不足以证明稳定 10% 收益。四次运行的八类事实表、质量计数、FTS 投影、scope/schema/分析身份、SQLite integrity、外键、端点和持久化检查通过；固定 1365 文件源字节清单一致，四轮均索引 429 个文件且无失败/超时。该复测数据只适用于固定无 Semantic Enola 输入；此前三组性能结果属于不同候选二进制，不与本组拼接。共享 Resolver 的跨语言范围随后按既有 12 类语言/后端矩阵复跑 32 项 indexer 顶层测试，123.629 秒全部通过，无失败或跳过；矩阵包含 Memory/SQLite parity fixtures，不是 workspace 全量测试。

### 2026-12-03 Pending词法准备按用途裁剪（第六候选，完整验收通过）

- 从ResolvePendingDataflowFacts逐层检查ArgOf、ReturnsTo、ValueFlow：实际依赖当前节点/名称、调用位置、成员归属、Java返回链/继承及导入可达性；lexicalProjectionCall是结构调用位置选择，并不读取词法查询索引。后续类型关系/方法集构建也不消费callable/package/PHP词法派生索引。保留所有原图读取、错误检查和每批刷新，只在已有purpose边界内省去这些派生结构。
- buildLexicalFacts对Pending仅收集和排序文件节点ID，仍以相同文件顺序、语言规则和exact wire解码/验证；完整上下文仍排序全部节点并构建原派生索引。阶段内只读快照复用和release清空不变，独立CallableArgumentTargets保持完整builder。现有worker CPU该准备函数累计5.54秒，优化规模有限，不提前宣称10%收益。
- 在跨批新增节点、快照变化/损坏、取消及释放测试中补充完整与Pending结构差异；新增真实Pending存储失败/回调取消后门禁释放及同Resolver再次运行回归。完整calltarget/pipeline与定向race/vet通过，单包覆盖82.6%/79.4%；32项12类语言/后端/闭包/遮蔽/重开顶层测试123.116秒，无失败/跳过。合并集成覆盖calltarget87.64%、pipeline79.37%，后者仍未达80%，保留缺口。
- 候选SHA256 d8d3444d23c7f93b526c2aed59b71300b50c5eb7893e7e316b7762d405bac086；正常四轮独立对照冻结C1 3aafe3a330bc4a3534c03797b241bdd9217907892de52363f6086462715168c1。原始证据位于LocalAppData/mgcodesec/benchmark-results/pending-lexical-purpose-20261203。
- 启动CPU4%、无高占用业务进程。B1/O1/O2/B2 wall385.355/352.038/352.402/388.149秒，CPU659.78125/601.90625/605.5/659.046875秒，Job峰值4114874368/4038430720/4063170560/4159864832字节。中位wall-8.9287%、CPU-8.4486%、Job-2.0924%；配对wall-8.6458%/-9.2096%、CPU-8.7718%/-8.1249%、Job-1.8577%/-2.3245%，全部保护门槛通过但10%目标未达成。四组完整八表/FTS/质量/身份/完整性/FK/端点/Origin/UNRS/投影与源字节检查全部通过。
- 正常测量结束后补充公开入口对缺少解析协调门禁后端的拒绝契约，确认错误后图不变；pipeline完整测试覆盖80.3%、定向race/vet通过。此前79.37%缺口由真实错误边界补测解决，未改变计时生产代码或追加镜像实现测试。接续独立实际worker剖析，剖析不计入正常样本。

### 2026-12-03 元数据解码私有map所有权（第五候选，保护门槛通过，稳定10%未证明）

- 在第三轮已验证生产状态上实施，第四轮流式报告已撤回并保留失败提交。现有真实worker CPU中decodeMeta累计22.93秒；审计后自然GC堆样本中toMap累计分配约0.47GB、UnmarshalJSON自身约0.25GB，这些是累计采样分配，不是峰值或可直接换算的wall收益。
- 单次JSON decoder生成的raw map没有外部所有者，删除已知字段后直接作为Extra，再由消费式toMap转移给最终结果；保留全部标准JSON解码、typed DTO和数值归一化，不为小map预留所有已知字段容量。通用normalizeMetaValue还服务诊断恢复，仍深拷贝嵌套数据，不全局改为原地修改。无缓存、生命周期或持久化格式变化。
- 补充两次解码之间嵌套map/切片/候选证据隔离，以及null、空值、零值和大小写重复键的明确结果断言。SQLite完整测试82.3%、定向Meta/Diagnostic/StreamingAudit race及vet通过；现有跨后端、12类提取器证据和真实SQLite重开测试继续执行。证据目录LocalAppData/mgcodesec/benchmark-results/meta-ownership-20261203。
- 13项语言/后端/重开顶层测试全部通过、无跳过。候选SHA256为3f1c0f9ab78b3393f91c0aa285bcb24b073285660e93f9db73a9f6f4fc25dd62，对照仍为冻结C1 f540d4e/3aafe3a330bc4a3534c03797b241bdd9217907892de52363f6086462715168c1。B1/O1/O2/B2 wall435.714/357.764/362.083/388.836秒，CPU721.75/613.265625/618.953125/668.8125秒，Job峰值4097126400/4074074112/4148502528/4100227072字节。中位wall-12.6982%、CPU-11.3870%、Job+0.3077%；配对wall-17.8902%/-6.8803%、CPU-15.0307%/-7.4549%、Job-0.5626%/+1.1774%，保护门槛通过。
- 四组完整八表、FTS、质量、scope/schema/分析身份、源字节与完整性/FK/端点/Origin/UNRS/投影均一致。启动前CPU32%，B1期间另有basecrawler-a9c6ec4-final高负载，O2时该进程不在高负载名单，外部快照均保留，未停止他人任务。第二对wall仅-6.88%，不能据受干扰的中位-12.70%宣称稳定10%纯代码收益，也不能与前几轮相加。继续检查Pending词法准备中未被消费的派生索引。

### 2026-12-03 报告流式聚合（第四候选，资源门槛失败，撤回生产改动）

- 独立worker证据显示报告阶段15.433秒、累计分配3.880GB。选择先取消全量边集合持有，保留完整行解码；不以删列或跳过Meta/Vias/arity损坏检测换取速度。graph_store提供可选同步边快照遍历能力，SQLite复用已有事务和逐行扫描核心，Memory及其他后端保留完整读取路径；quality仅拥有聚合状态，任何读取错误均丢弃部分报告。接口仍归属图读取契约，不新增业务包或缓存。
- 保留原完整读取的错误优先级：Origin缺失被记录后继续解码，后续后端损坏错误优先返回；同时保留取消和访问者错误。补充可复用行缓冲所有权、晚到错误、损坏Meta/Vias/arity、Origin与解码错误同时出现、Memory/SQLite报告相等、事务快照及过期会话回归。
- 完整graph_store/graph_memory/graph_sqlite/quality测试与定向race/vet通过。单包覆盖graph_store70.5%、SQLite82.4%、quality92.9%；现有四包集成测试以coverpkg测量同一受影响范围后分别82.33%、82.38%、92.94%。首次coverpkg参数未加引号被PowerShell拆分，产生无覆盖结果；已明确作废并用正确引用重跑。此前pipeline76.7%缺口不变，不宣称全部包达标。
- 候选SHA256 d68137b532f6526bb212ceb90d8dd34cac5dc9981a5781c8f05dcac1f012d3cf；独立对照冻结C1 SHA256 3aafe3a330bc4a3534c03797b241bdd9217907892de52363f6086462715168c1。启动前CPU2%，四轮及完整事实验证正在串行运行，证据位于LocalAppData/mgcodesec/benchmark-results/report-stream-20261203；尚无收益结论。
- 完整B1/O1/O2/B2结果：wall393.828/393.006/383.466/413.184秒，CPU671.6875/664.140625/655.65625/690.09375秒，Job峰值4125487104/4105977856/4359823360/4103933952字节。中位wall-3.7843%、CPU-3.0830%、Job+2.8724%；配对wall-0.2087%/-7.1924%、CPU-1.1236%/-4.9903%、Job-0.4729%/+6.2352%。第二对内存超过+5%，故不采纳；不筛掉O2，不把累计分配降低解释为峰值改善，不能从跨组结果推断流式化增量收益。
- 四组完整八表、FTS、质量、scope/schema/分析身份、源字节、完整性/FK/端点/Origin/UNRS/投影全部通过；事实正确但资源门槛失败。保留失败提交、候选二进制及所有证据，随后恢复第三轮生产代码。下一方向只在剖析支持下减少解码器私有临时数据复制，通用诊断恢复仍保持隔离语义。

### 2026-12-03 调用位置证据读取裁剪（第三候选，完整验收通过）

- 前两轮均独立对照冻结C1生产f540d4eb747cebfb7cf70e88518612f7b6878658，二进制SHA256为3aafe3a330bc4a3534c03797b241bdd9217907892de52363f6086462715168c1。第一轮-1.9104%和第二轮-4.4480%不能相加，也不能跨组当作增量收益。
- 第二候选独立worker剖析398.667秒，Job峰值3932614656字节、查询错误0、无主动GC；与正常O1完整八表、FTS、身份及完整性一致。自然GC阶段差：Resolver分配44.948GB/158.512秒，发布3.037GB/92.521秒，发布后审计8.021GB/48.582秒，报告3.880GB/15.433秒。堆profile存在最多两个GC的滞后，累计分配不是峰值。worker CPU中hasStrongCallsiteEvidence累计10.39秒，审计47.71秒；这些CPU样本不能直接等同可节省wall。
- 下一项优先裁剪已有证据明确的全图重复读取：hasStrongCallsiteEvidence只需要同文件同一行Calls，却每次扫描ctx.edges。改用已有callsBySite桶，不新增索引或缓存，不扩生命周期；保留原始SourceFile完全相等、Line、排除自身及Origin条件，特别不使用会按列过滤的callsiteCalls，避免改变同一行不同列的既有升级行为。主builder建立索引、去重后同步重建，候选Origin仍读取当前对象。
- 新增不同列、文本来源、不同文件/行、规范路径碰撞、当前Origin变化及nil边界回归。初次完整测试暴露TestUpgradeWeakOriginPromotesArgOfFromStrongCallsite手工上下文未建立callsBySite；已补齐生产上下文不变量，保留原升级断言，没有添加全图扫描兜底。完整calltarget/pipeline、定向race/vet通过；12类语言后端矩阵正在执行。证据目录LocalAppData/mgcodesec/benchmark-results/callsite-read-20261203。
- 第三轮完整验收通过：31项语言/后端顶层测试119.407秒、无失败/跳过，calltarget覆盖率82.6%，pipeline仍为76.7%存量缺口。候选SHA256为0a97d80818eda7215cb12e903aaeb14b82215cd2c8d7d3773a21fc233645d9b2，启动前系统CPU0%。B1/O1/O2/B2 wall413.693/385.059/383.138/409.583秒，CPU691.015625/654.375/648.90625/689.28125秒，Job峰值4159463424/4075540480/4225236992/4051558400字节。中位wall411.638→384.0985秒（-6.6902%）、CPU690.1484375→651.640625秒（-5.5796%）、Job峰值4105510912→4150388736字节（+1.0931%）。两对wall-6.9216%/-6.4566%、CPU-5.3024%/-5.8576%、Job-2.0176%/+4.2867%，保护门槛均通过；O2内存不利样本保留，10%目标仍未达成。
- 四组完整事实比较及FTS/质量/静态scope/schema/分析身份/源字节/完整性/FK/端点/Origin/UNRS/持久化投影全部通过。所有正常样本无并行测试/构建/剖析/校验。下一项评估报告流式聚合，保持完整行解码，错误时不得输出部分报告，不引入跨图缓存。

### 2026-12-03 Pending 按读取用途缩小排序（第二候选，完整验收通过）

- 第一轮完整验收仅获得中位wall约1.91%改善，继续定位剩余构建成本。Pending来源裁决实际读取：节点/名称、同调用位置Calls、同文件值的member_of/param_of归属、导入可达目录、Java返回链及继承字段。只有调用位置候选采用首个匹配，必须保持原稳定排序；Java返回链判断唯一性、归属边检查存在性，不消费全边顺序。
- 统一builder增加内部用途枚举：主解析仍全边排序；Pending在全量严格读取后仅排序Calls位置桶，仍保持原NUL分隔/十进制文本排序键。全图事实、导入/词法错误检查和每批可变索引重建不减少，独立CallableArgumentTargets仍走完整模式。删除已无调用的resolverEdges包装，未另造构建实现或增加缓存生命周期。
- 首轮已验证提交为CodeIndex45329e61、根e0bb884；第二候选证据保存到LocalAppData/mgcodesec/benchmark-results/pending-order-20261203。定向完整calltarget/pipeline通过，calltarget覆盖率82.5%，新增消费顺序等价测试及已有稳定排序/修改后重算测试通过，定向race/vet通过；12类语言/后端矩阵正在重新执行，尚无测量收益结论。
- 第二轮完整验收完成：同样31个语言/后端顶层测试通过，122.046秒，无失败或跳过。候选hash98380d5b1f2e7d087c001b515b1f26bb11064f281b9c55e616b41674146cd5aa。B1/O1/O2/B2 wall398.137/376.431/393.404/407.534秒，CPU668.71875/642.25/650.140625/682.421875秒，Job峰值4115296256/4106203136/4084633600/4101578752字节。中位wall402.8355→384.9175秒（-4.4480%）、CPU675.5703125→646.1953125秒（-4.3482%）、Job峰值4108437504→4095418368字节（-0.3169%）。两对wall-5.4519%/-3.4672%、CPU-3.9581%/-4.7304%、Job-0.2210%/-0.4131%，保护门槛均通过，仍未达到10%整体目标。
- 两组跨版本及两组同版本重复的八表完整事实/质量计数、FTS、scope/schema/分析身份、完整性/FK/端点/Origin/UNRS/持久化投影全部一致；源字节清单一致，实际worker确认isolated=true、cpu_percent=75、memory_commit_limit_bytes=12884901888。启动前系统CPU11%。本轮无并行测试/构建/剖析，无筛样本；O2比O1慢约17秒，保留阶段事件而不武断归因。后续独立剖析不计入正常样本。

### 2026-12-03 Pending 上下文阶段内复用实验（首轮完成，10%目标未达成）

- 根因：Pending 每批调用独立 builder，未借用 pipeline 已有的有界词法租约；完整上下文重复解码相同文件。第一候选保留现有直接图读取所有权及每批全部可变索引重建，仅通过 Resolver 所有的锁与活跃租约复用 exact wire 的不可变词法索引。未切换会额外克隆图的 session 读取，未修改独立 CallableArgumentTargets，也未跳过空收益轮次。
- 方案比较：直接切换 session 会引入可变图隔离复制；直接删除词法构建会丢失原有损坏输入检查。当前采用保守的有界解码复用作为可单独测量的候选。更窄视图需要保留调用位置、同文件值归属、可达目录、Java 返回链和继承字段所依赖的导入、节点与边事实，不能只根据函数名裁剪。
- 已验证：新增跨批节点刷新、与 session 共享只读词法结果、损坏 wire、取消和释放回归；calltarget 完整包测试覆盖率 82.5%，pipeline 完整包 76.7%（尚有覆盖率缺口），定向 Pending/Reuse race 和两包 vet 通过。尚未完成全语言后端矩阵和完整事实验收，不宣称优化已采纳。
- 正常测量使用冻结 C1，B1/O1/O2/B2 串行、固定 Enola LF 输入、无 Semantic、75% CPU、12GiB Job；启动前系统 CPU 4%。候选 SHA256 为 7440e9cd2fc15c6c51526d1f57dabbff678908a6c25b33adddb1592b34a4b9ce。原始数据保存在 LocalAppData/mgcodesec/benchmark-results/pending-context-20261203；测量期间没有并行测试、构建或剖析。结果待完整四轮及八表/FTS/契约校验后补充。
- 四轮已完成：B1/O1/O2/B2 wall 为 401.398/398.367/393.033/405.415 秒，CPU 为 677.046875/670.109375/653.9375/675.609375 秒，Job 峰值为 4119683072/4136607744/4108177408/4171075584 字节。中位 wall 403.4065→395.700 秒（-1.9104%）、CPU 676.328125→662.0234375 秒（-2.1151%）、Job 峰值 4145379328→4122392576 字节（-0.5545%）。两对 wall -0.7551%/-3.0542%、CPU -1.0247%/-3.2078%、Job +0.4108%/-1.5080%，保护门槛均通过；每版仅两样本，整体至少10%目标未达成。
- B1/O1、B2/O2、B1/B2、O1/O2 的八表完整事实、质量计数、SQLite/FK/端点/Origin/UNRS/持久化投影完整性全部通过；完整 FTS 投影、静态 scope/schema/分析身份及冻结输入字节清单一致。独立语言回归正在执行，不把 Enola 的一致性扩大解释为全语言验收完成。第一对 Pending 五轮合计45.823→33.343秒，新增事实1761/27/4/0/0保持一致；阶段节省不能替代整体测量结果。
- 完整模式语言验收已通过：indexer 定向31个顶层测试、无跳过或失败，120.678秒。范围包含10语言完整值流的Memory/SQLite矩阵、Go条件引用/闭包/遮蔽/时间作用域、MyBatis命名空间、词法绑定/修改恢复/克隆重开、Java返回链、Kotlin字段、Python事实及泛型构造后端parity；覆盖全部12类提取器相关证据，不是workspace全量。日志见外部 language-tests.jsonl。calltarget/pipeline 完整包结果再次保存为 resolver-tests.jsonl 和 coverage.out；calltarget 82.5%，pipeline 76.7%为未修改编排包的存量缺口，不宣称该包达标。

### 2026-12-03 checkpoint 策略对照与全链路剖析完成：非退步验收通过，10%提速目标未达成

- 用户授权按计划全部实施：保留上一轮020a5609及全部失败证据；在已有独立工作区建立 perf/index-lifecycle-analysis 根仓库及 CodeIndex 分支。先比较同一生命周期实现的 Artifact 自动 checkpoint 关闭/1000页两种策略，再与上一轮已接受基线对照，最后完成快照发布拆解和 Resolver 对象持有分析。主分支不修改，不自动合并或推送。
- 首个实验仅恢复 Artifact 每连接1000页自动 checkpoint，保持周期任务关闭、严格 Seal、关闭协调、复制/发布保护和重建分类不变。更新既有双连接 PRAGMA 回归及生命周期注释，不新增运行时配置或复制写入实现。两版使用相同 Parser/Semantic、固定 Enola LF 输入、无 Semantic、4workers、75%CPU和12GiB Job；正常计时与剖析分开，原始样本全部保留。
- 冻结三版：已接受基线B为dc89ff41同生产源码的845b3d0f…二进制；C0为020a5609同生产源码、自动checkpoint关闭的154e46b7…；C1为f540d4eb、恢复1000页自动checkpoint的3aafe3a3…。本轮未修改Parser、Semantic或Resolver生产代码。八轮正常测量均使用同一固定Enola输入和资源上限，没有并行测试、构建、验证或剖析，也未清理系统文件缓存。
- 单变量实验C0/C1，顺序B1/O1/O2/B2，wall469.366/503.954/468.063/460.667秒。中位wall465.0165→486.0085秒（+4.5142%）、采样CPU767.2265625→779.8125秒（+1.6404%）、Job峰值4108754944→4223023104字节（+2.7811%）。首组wall+7.3691%、第二组+1.6055%，该实验未通过既定耗时门槛，不能将恢复自动checkpoint宣称为提速方案。
- 第二组以双方自动checkpoint均为1000页比较已接受基线B/C1，用于隔离其余生命周期改造。wall408.109/414.718/398.442/412.584秒；中位wall410.3465→406.580秒（-0.9179%）、CPU691.9296875→680.4765625秒（-1.6552%）、Job峰值4294225920→4162443264字节（-3.0688%）。两组配对wall+1.6194%/-3.4277%、CPU+0.2353%/-3.5382%、内存-8.1369%/+2.4713%，配对及中位的wall/CPU+3%、内存+5%保护门槛均通过；每版仅两个样本，没有达到稳定整体提速至少10%的目标。
- 两组实验不能串联比较收益：同一C1二进制的组间中位wall486.0085→406.580秒，存在约16.34%的跨时段差异。八轮及独立剖析的pending五轮解析数均为1761/27/4/0/0，最终剩余3674，未发现这些中间工作计数变化。现有数据不足以进一步把波动归因于具体运行时、缓存、调度或硬件因素；不通过换基线、筛样本或放宽门槛消除不利结果。
- 两组各两组跨版本及两组同版本重复的完整八表、质量计数、FTS、静态scope/schema/分析身份、source-owned计数及数据库/图完整性全部通过。独立剖析与正常C1再次完成完整八表、FTS、scope/schema及完整性一致性验收。均保留93352节点、261587边、8个部分解析文件、185个parse_error计数、3114条value_definition_missing、429条stage_disabled、partial279/success150，无失败文件或索引超时。原有缺口仍存在。
- 剖析复用现有诊断入口和自然GC观察器，仅在仓库外的8文件Go overlay中启用日志、批量编码计数、索引/提交计时和pending上下文计数；未增加产品配置、永久缓存或产品源码探针。overlay的生成/复制增量及WAL回归通过。独立运行404.449秒、Job峰值4275351552字节，明确不计入正常性能样本；Job查询错误0，未主动GC，30个阶段边界及worker CPU/堆证据完整。parent heap/CPU与实际worker数据保持各自口径。
- pending五轮共47.791秒，其中43次完整上下文构建47.1471311秒，占约98.65%；构建区间的进程级TotalAlloc差合计17864645112字节，单次中位415199736字节。最后一批90条事实与512条批次承担近似构建分配。累计分配不是常驻内存或可直接节省的峰值；区间可能包含并发观察开销，GC可使HeapAlloc在构建后下降，不能据此认定泄漏或全部47秒都可消除。
- 数据流根因链路为PendingStore.Process每512条→ResolvePendingDataflowFacts→buildResolverContext→全图边排序、节点/名称/邻接等索引及词法解码。该入口没有借用pipeline已开启的ReuseLexicalSnapshots；主调用解析经buildResolverContextInSession使用隔离读快照并复用内容完全相同的只读词法事实。直接内存图读取返回引用和切片，不是整图深拷贝；会话读取会克隆隔离索引，两者有不同所有权和成本，不能机械替换后直接认定收益。复用会话最后release会清空保留事实，不能扩大为跨图可变上下文缓存。
- 另一个直接构建入口CallableArgumentTargets被async/callback解析使用，确实依赖词法初始化器证据，且没有相同Resolver所有者。它需要单独明确读取需求和生命周期，不得为优化pending而全局删除词法索引。现有排序已在单次排序窗口内每条记录只计算一次key；alloc_space中resolverEdgeKey约5846.70MB的flat分配反映多次构建窗口的重复工作，不是比较器内重复构键。getInEdges等读取和cloneMetadataMap亦有大量分配，不能只增加缓存掩盖。
- 诊断运行的发布细分：节点阶段30.735秒，其中后端批量30.252秒、Meta编码0.568秒；边阶段28.875秒，其中后端批量28.028秒、Meta编码2.893秒；次级索引重建7.147秒，实际COMMIT12.454秒。Meta编码共357442次、377576445输出字节、3.461秒，已包含在后端耗时内；COMMIT可包含SQLite自动checkpoint。源迭代/准备的两个残差0.484/0.847秒不代表整个发布的全部投影/规范化成本，发布总阶段86.183秒另含投影、metadata和辅助事实等工作。
- 自然GC边界MemStats显示Resolver阶段累计分配53950169824字节、GC49次；发布3031926744字节；发布后审计8021439168字节、GC114次；解析报告3880204528字节、GC20次。这些是进程级阶段差值。堆profile最多滞后两个GC周期，差分profile可能带入上一阶段分配，不能把pprof差分全部归到当前阶段或重复相加；CPU样本也不能无条件换算为可节省时间。
- 审计已使用ContextAuditSnapshotStreamer，但SQLite仍SELECT完整lookupNodeCols/lookupEdgeCols并解码完整行，随后只保留身份/归属供验证；解析报告仍ReadAllEdges后聚合少量字段。后续应评估保持同等错误检测与计数契约的读取投影/聚合能力，不能关闭审计、删除诊断或放松错误输入校验。pending后两轮本次均0新增解析，但中间图可能变化，不得硬编码删轮次；若要减少重试，需完整输入身份与变化证据。
- 当前C1仅保留为相同默认维护参数的正确性候选，不以恢复开关作为性能优化采纳。下一项建议先设计按实际读取需求构建pending视图，并评估如何借用既有阶段内不可变词法事实，保持每批可变图事实刷新；再处理审计/报告的读取成本。需要跨批依赖、作用域/遮蔽、所有12类解析器及Memory/SQLite同结果验证。本轮第5项止于剖析和方案确定，未越过范围修改Resolver。
- 正常样本、完整事实对照、worker日志/CPU/堆、overlay内容与hash、计数和分析脚本全部保存在LocalAppData/mgcodesec/benchmark-results/sqlite-policy-20261203，Source字节与实际75%/12GiB限制已核对。主分支未修改，试验分支未合并、未推送；原失败候选和证据完整保留。
- 计数口径补充：上文93352节点/261587边来自诊断摘要，不是最终SQLite事实表行数；最终八表对照中nodes为91572行、edges为265870行，跨版本及同版本重复均完全相同。1365份输入的路径/字节hash与冻结清单一致，四份二进制hash一致，九次运行退出后的WAL均为空，源码输入仓库无未提交修改。
- 最终完整模式定向验收（均不带-short）：`go test -json ./codeindex/graph/graph_sqlite ./codeindex/indexprep ./codeindex/projectindex/... ./codeindex/cmd/codeindex ./codeindex/cmd/indexdiagnostic -count=1 -coverprofile=<外部证据目录>/final-coverage.out -timeout=10m`通过，八包覆盖率依次为graph_sqlite82.3%、indexprep81.3%、projectindex92.1%、adapter82.9%、domain100%、indexpath80.0%、cmd/codeindex80.3%、cmd/indexdiagnostic88.1%；无失败，最慢单测4.20秒。另行运行indexer及internal/shadow的SQLite发布、sidecar保留、词法克隆/重开、失败重试和生命周期守卫定向回归，通过；上述八包`go vet`通过。先前同轮graph_sqlite/indexprep/projectindex的checkpoint、artifact、shutdown、concurrent、staging、private、publication及update failure定向race通过。本轮没有运行workspace全量、完整indexer包或全语言覆盖率验收，不把固定Enola事实一致解释为所有解析器问题已修复。


## Resolver 内存事实快照

Phase 3 的调用目标 resolver 通过 `ContextFactReader` 读取同一时点的节点、出边和导入绑定，并在会话内构建自己的索引。Memory 在源图快照锁内深拷贝主事实与导入作用域，释放锁后执行节点、持久化边和端点校验。ScopedWriter 将能力转发到实际后端，SQLite 继续使用事务读会话。通用查询使用完整索引会话。

共享可变事实无法隔离会话对 metadata 的修改。写时复制需要改造各类写入口，以及原地修改边和导入事实的所有权。事实快照沿用主事实复制逻辑，省掉 resolver 不查询的次级结构。本机改动前目标 Memory 测试用时 0.70 秒，原始三分钟超时未复现，无法确认回归来源。

同进程对照容量基准使用 GOMAXPROCS=8、550ms、count=2。4,096 节点和 8,192 边的会话耗时从 35.75–39.54ms 降到 29.33–29.54ms，分配从 24.59MB 降到 14.12MB，复制的次级节点／边引用从 20,480 降到 0。仅含锁获取和事实捕获的基准为 13.72–15.19ms。节点密集和边密集场景分别从 18.92MB 降到 10.90MB、11.48MB 降到 8.35MB。完整 FullValueFlow Go 条件引用用例在三分钟上限内通过，Memory 与 SQLite 合计 1.47 秒。

## 2026-12-03 Pending 参数绑定读取复用候选

- worker profile 的旧样本中，`positionalArgumentTarget` 及其 `GetInEdges` 调用累计约 5.86 GB 分配；这是累计分配，不代表同时驻留内存。`MaterializeBindingsWithPolicy` 在重复绑定检测和逐参数重写期间反复读取同一 callee 的 `ParamOf` 边与声明节点。
- 新增只在一次绑定 pass 内生效的 reader，缓存经严格读取校验后的 `ParamOf` 入边及节点；每次方法调用重新创建，保留错误和取消检查，不跨 pass 保存可变事实。回归覆盖同 pass 复用、下一 pass 新增参数后的刷新，以及缓存命中时的取消上下文。
- 固定 Enola 单次 O1 与现有 main O1 对比：wall 335.816 秒（-6.49%）、worker CPU 573.484 秒（-6.75%）、Job commit 4,101,902,336 字节（持平）、工作集 4,099,493,888 字节（+1.04%）。对同一 audit-projection 候选已有 O1 样本，wall -0.21%、CPU -1.69%、Job commit -3.67%、工作集 -2.23%；`materialize_params` 阶段 20.943→18.465 秒，`materialize_final_params` 5.809→3.575 秒。以上是单次非配对样本，阶段改善不能替代稳定的全程收益，不能宣称该缓存单独取得了超过 5% 的端到端收益。
- 429 个索引文件及 1365 份源码字节清单一致；八类事实表、质量、SQLite/FK/端点、FTS、scope/schema/分析身份全部通过。dataflow 包 79 个测试及缺失外部样例的单测均通过；pipeline 包覆盖率 80.3%，一次秒级计时断言失败后单测重跑通过，未重跑全包。机器证据在 `LocalAppData/mgcodesec/benchmark-results/dataflow-parameter-cache-20261203`；该候选仍留在本地实验分支，未合并或推送。

## 2026-12-03 路由输入事实会话候选

- worker heap 样本显示完整只读索引会话 `Graph.WithContextReadSession` 在解析阶段关联约 450 MB 存活分配，元数据克隆函数 `cloneMetadataMap` 关联约 517 MB 直接存活分配；同期 `inuse_space` 总量约 1.62 GB。它们是指定采样点的堆归因，不等于峰值工作集或可直接节省量。旧 worker profile 还显示 `GetInEdges` 在参数位置查找期间累计约 5.80 GB 分配，已由上节的绑定 pass 局部读取复用处理；累计分配不是同时占用内存。
- 路由输入阶段只需同一时点的节点与导入绑定，却通过完整索引读会话复制了二级查找索引。现改用已有 `ContextFactSession`，路径从同一节点快照筛选，并沿用仓库查询排序；保存源回调在会话关闭后执行。Memory/SQLite 回归覆盖作用域过滤、重复文件路径、会话边界、取消与读取错误。
- 合约包定向完整测试通过，覆盖率 87.6%。Enola 单次 O1 完整事实/FTS/质量/身份/SQLite 完整性验收通过：1365 个源文件、429 个索引文件、FTS 91572 行，八类事实表与现有 main O1 一致。候选二进制 SHA256 `5C2A533102B9ACFF94FAE30A4A7B6D09D60D8CD077F0BD2E1F3E7ED78B8B8F3C`，原始证据在 `LocalAppData/mgcodesec/benchmark-results/router-fact-session-20261203-1013Z`。
- 相对已有 main O1，本次完整候选 wall 334.434 秒（-6.88%）、CPU 572.188 秒（-6.96%）、Job commit 4065480704 字节（-0.89%）、工作集 4052586496 字节（-0.11%）；相对上节 dataflow 候选单样本分别为 wall -0.41%、CPU -0.23%、Job -0.89%、工作集 -1.14%。这些均为不同时间的单次非配对比较；整体速度改善来自当前候选分支此前优化，不能归因于本次路由会话改动，也未证明本改动单独达到 5% 收益。Job commit 峰值低于 12 GiB；主工作区未修改，未合并或推送。

## 2026-12-03 E02/E03 Go 值流语义验收

- Parser `State.Write` 的父字段强／弱覆盖与 Go 浅复制／指针别名语义已修复；CodeIndex 将共享 `ParserContractRevision` 从 127 提升到 128，使旧图不会沿用旧值流契约。Go extractor revision 保持 102。
- 新增契约版本回归，确认 127 版本图被拒绝；新增 CodeIndex 端到端 fixture，Memory 与 SQLite 分别索引后比较目标值流、missing 诊断和规范化完整节点／边 JSON。SQLite 关闭并只读重开后再次检查，两个回归均通过。
- 定向命令 `go test github.com/winezer0/codeindex/analysiscontract github.com/winezer0/codeindex/indexer -run 'TestGoMemorySemanticsRevisionRejectsPreviousGraphs|TestGoValueFlowMemorySemanticsPersistAcrossBackends' -count=1` 与对应两个包的 `go vet` 通过。完整语言／共享状态测试及覆盖率、Go vet 记录见 Parser `implementation-notes.md` 的同日 E02/E03 章节。
- 固定 Enola 新索引与预修复同参数 O1 的事实差异均限于 Go 节点、边及诊断；SQLite 完整性、外键、端点、Origin、scope、FTS、schema／分析身份均通过。该轮是正确性验收，不是配对性能对比；未据单次 wall/CPU 样本宣称提速。机器原始证据及完整事实差分位于 `LocalAppData/mgcodesec/benchmark-results/valueflow-e02-e03-enola-20261203`。

## 2026-12-04 Go resolver 与查询快照边界修复

- `scanconfig.RuleConfig.Disable` 已从配置契约移除；CodeIndexUI 以加载后的规则目录是否为空判断可用性，不再读取过期字段。规则目录的启停仍由现行 builtin/user rule 设置表达。
- Go 接收者字段解析现在沿构造函数返回类型、精确字段归属和规范导入身份解析到外部 API；保留包限定类型，不使用宽松的裸名称回退。receiver diagnostics 只在读取列或成员 token 与接收者证据吻合时选择 receiver，并保持 CallSiteID、OccurrenceID 等调用身份。
- RouteComposition 的只读事实 reader 同时暴露当前快照的 import binding，保证 Memory/SQLite 后端在同一个事实时点恢复导入路由挂载。SQLite 替换测试使用空 WAL fixture；另加非空未 checkpoint WAL 时保留目标数据的回归，不以删除 sidecar 的方式绕开所有权约束。
- GoSec 精确 resolution truth、receiver/selector、route backend parity、WAL publication 及 CodeIndexUI 编译回归通过。根仓库官方全量脚本的 codeindex 测试和 vet 通过，模块全测 775.76 秒；其中 `indexer` 665.313 秒、`testdata-indexer` 390.985 秒、`cmd/codeindexui/internal/flowhttp` 120.708 秒，是主要慢包。

### Go 字段证据复审整改

- 字段和包变量 selector 推导新增调用方的 language/workspace/repo/project/scope 身份校验；同名异域字段既不能绑定，也不能污染本域唯一候选判断。该路径只确认同图身份的声明，不凭包名推断跨项目依赖。
- 接收者类型只接受唯一的非候选 typed_as/instantiates 事实；type_candidate、候选值边、候选节点、冲突类型和冲突返回均保持未知。值来源递归使用路径级循环检查，所有来源必须一致；不恢复旧的按遍历顺序取首项行为。
- ResolverRuleRevision 123→124，拒绝复用旧裁决图。回归覆盖规范 scope 身份、异语言同名字段、本域候选不受异域字段干扰、候选/冲突类型与逆序插入。初次 scope fixture 因未重建规范 ScopeID 被存储校验拒绝，随后用 BuildScopeID 修正夹具；未放松生产校验。
- calltarget 与 analysiscontract 完整包测试及 vet 通过，覆盖率分别 82.7% 与 88.1%；真实 GoSec resolution truth 定向通过。本轮未重跑整个 workspace。
## 2026-12-04 包级初始化 IIFE 数据流

- Parser 将 Go extractor revision 提至106、ParserContractRevision提至129。CodeIndex 版本回归通过，确保旧图不会因新增包级初始化参数与返回值事实而复用。
- `TestGoValueFlowMemorySemanticsPersistAcrossBackends` 已增加包级初始化 IIFE fixture；Memory 和 SQLite 关闭后只读重开均保留 package Variable 到闭包参数的 `arg_of`、闭包到结果 Variable 的 `returns_to`，且闭包参数仍归属于实际 closure。后端规范化完整节点／边 parity 通过。
- 完整 Enola 验收尚未运行；E06 本身是正确性修复，不据此宣称性能收益。

## 2026-12-04 E04/E05 复审修复的持久化回归

- Parser 复审修复了 range 全局 alias 污染与返回摘要的调用目标/未修改形参证明，详见 Parser 同日实施记录。Go extractor revision 从106更新为107，防止旧图继续复用错误事实；ParserContract 保持129。
- 扩展 TestGoValueFlowMemorySemanticsPersistAcrossBackends：同时验证被覆盖形参/同名回调仅保留 opaque_field_content 候选回退、只读 range 不污染独立指针、迭代写入逐候选弱更新，以及循环后独立强覆盖。Memory 与 SQLite 关闭后只读重开对完整 nodes/edges 语义签名相等，精确来源行、candidate 与 fallback assumption 均有断言。
- 相关 analysiscontract/indexer 定向集成测试与 vet 通过。revision107另跑单次固定Enola复验（原始证据LocalAppData/mgcodesec/benchmark-results/remaining-review-20261204/enola-repair）：429文件、完整八表对照与逐字段差异归因、FTS92696行、scope/schema/ParserContract129/Go107、integrity/FK/端点/Origin/UNRS/投影验证通过。200个Go节点只改meta，边3移除/5增加；其余6张事实表和全部质量计数与revision106一致，保留原parse errors，无失败/超时。不将这次跨时段单次wall变化作为性能收益或稳定退化证明。
## 2026-12-04 整合组合的标准库变量持久化回归

- 首轮最终组合Enola发生io.EOF外部Variable缺失QualName，导致upgrade.go未写入，FailedFiles非空而summary.Error为空。验收依据完整文件质量状态拒绝本轮；未放松graph_store.ValidateExternalNodeQualName，失败证据完整保留在index-correctness-integration-20261204/enola-final。
- 修复共享Parser标准库物化器后，ParserContract升至130以拒绝旧身份图，Go107、Resolver124保留。新增TestStdGlobalIdentityRejectsPreviousGraphs；Memory/SQLite持久化夹具加入aliased io.EOF、time.UTC、net/http.DefaultTransport，断言精确QualName、ID、file-less外部归属和完整图parity，不把“catalog能查到”视为“可成功持久化”。
- 最终组合的相关包测试、GoSec truth、indexer端到端/Memory-SQLite parity、vet通过；parserowned87.4%、Go90.2%、analysiscontract88.1%、calltarget82.7%，未修改依赖basetypes77.7%/graph_store68.7%为存量覆盖率缺口，未声明全包均达80%。未跑workspace无关全量或race。
- 单次修复后Enola377.037秒、worker CPU590.953125秒、Job峰值4063641600字节，429文件、failed/timeout/quarantine/skipped均为0；状态partial270/success159，诊断parse_error185/stage_disabled429/value_definition_missing3044，与原修复候选一致。八表全量对比nodes92696→92700（4个标准库节点，无旧节点变化/删除）、edges266219→266210（1154移除/1145增加）、edge candidates9678→9080（816移除/218增加），其余5表完全一致。全部边差异属于Go，包含远端精确字段所有权和权威接收者证据裁决；calls有升级也有降级，不以数量或强边增减代替正确性证明。FTS、schema、scope/分析身份、integrity/FK/端点/Origin/UNRS/持久化投影验证通过，io.EOF file-less规范限定名已持久化。原始证据位于index-correctness-integration-20261204/enola-final-fixed-global-identity，不把跨组合单次时长作为性能验收。

## 2026-12-04 诊断命令严格完成判定

- 根因：indexprep 有意允许返回部分图，调用 error 为空不代表每个文件均成功。严格验收策略放在 indexdiagnostic 命令入口，不修改库的部分结果契约；统一检查失败文件、失败质量/阶段、致命操作诊断、隔离和跳过，正常 partial parse 与保守诊断仍保留。失败输出完整 summary、事件、数据库和 profile 后返回退出码 2。
- 按执行编排、完成判定/summary、证据资源所有权拆分，证据编码/写入/关闭错误传播；进度回调串行写入并仅保留首组错误，资源只关闭一次。文件创建成功后才赋给接口，避免 typed nil 导致清理异常。父进程不采集隔离 worker 的 CPU profile，资源统计口径不变。
- 真实 Windows 文件共享冲突在原地/独立 worker 两模式下均先复现退出码 0 的错误，修复后均为 2，失败图仍通过只读分析契约检查。健康索引两模式退出 0；heap 输出失败两模式退出 2、summary 保留原因与成功文件。另覆盖正常 partial 不误拒、失败 stage/diagnostic、timeout 身份、summary 输出失败、并发回调与重复关闭。
- cmd/indexdiagnostic 整包测试通过，覆盖率 90.6%；资源所有权定向 race 和本包 vet 通过。证据位于仓库外 diagnostic-completion-release-20261204。未修改索引/解析事实语义，复用上一节完整 Enola 验收，不重复进行性能对照，不宣称新增提速。并非所有系统级 I/O 故障均已实际注入，未以覆盖率代替行为证明。

## 2026-12-04 typed 诊断的会话隔离回归

- 从独立候选中保留 `graph_memory` 的 typed `StageDiagnostic` 会话回归：修改 reader 返回的诊断切片不会改写存储源，也不会污染下一次事实/读取会话；nil、空切片、重复记录顺序与 Count 均保持。
- CodeIndex `graph_memory` 整包测试通过，覆盖率83.9%；新增用例定向 race 和本包 vet 通过。本次只增加回归，不改生产存储逻辑。验收命令和覆盖率产物在仓库外 `merge-next-20261204`。

## 2026-12-04 ResolutionReport SQLite 流式聚合

- `BuildResolutionReport` 原先通过 `ReadAllEdgesStrict` 持有全量 `[]Edge`，但最终只保留各类计数。新增可选 `ContextEdgeProjectionStreamer`，不扩大 `ContextReader` 必需方法；SQLite 实现在现有读会话事务内逐行扫描，回调只更新报告聚合 map，不保留边对象。无法提供流接口的后端继续走原有严格读取路径。
- 为保持严格读取契约，SQLite 仍扫描 `lookupEdgeCols` 的完整持久化行，并运行原有边、来源、候选证据和 Meta 解码校验；仅额外投影报告消费的 `resolver_reason`。其他 Meta 值校验后丢弃，不构造完整 Meta map。重复 JSON 键保持最后值语义；扫描失败时返回空报告，避免泄漏部分计数。无数据写入、格式或缓存生命周期变化。
- 回归覆盖 SQLite 流投影字段、无关 Meta 丢弃、重复键、损坏 Meta 拒绝，以及 Memory/SQLite 报告逐字段相等。定向命令 `go test -modfile=<外部 codeindex-test.mod> ./resolver/quality ./graph/graph_sqlite -count=1 -cover` 通过，覆盖率分别 91.5% 和 82.2%；两包 `-race` 与 `go vet` 通过。候选 `cmd/indexdiagnostic` 构建成功，二进制 SHA256 `9750D7614382A0C5BA28ABCABD61F459D9E50578358B9619804DCF96D6ADC571`。
- 固定无 Semantic Enola 验收使用 3095dbdf 输入；1365 个源文件、43,356,674 字节及逐文件哈希一致，索引429个文件，无错误、超时或失败文件。与已验收 O1 对照的8张完整事实表及质量计数字段一致；FTS 92,700行与节点投影相同，scope/schema/分析身份一致，SQLite integrity、外键、端点、Origin、scope 和持久化投影检查通过。节点和边逐字段差异均为0。原始结果及脚本在 `LocalAppData/mgcodesec/benchmark-results/report-stream-main-20261204`。
- 此次只运行一个候选正确性样本（wall 383.912秒、Job commit 峰值 4,042,805,248字节），不是受控性能配对。主分支生产源码与复用的 O1 基线提交 e06cbe8 一致；本轮比较器输出的单样本百分比不作为性能证据。2026-12-03 报告流实验中有一对 Job commit 增加 6.2352% 并未通过资源门槛，见上文原始记录；本次用户明确要求整合后按要求合并代码，但不据此宣称该实现已通过性能验收或已证明大项目收益。

## 2026-12-04 文本搜索公共列号统一为 UTF-8 字节

- 文本搜索原先按 Rune 计 `StartColumn`/`EndColumn`，现统一输出 1-based UTF-8 字节列；`StartByte`/`EndByte` 仍是原始源码快照中的零基半开字节范围。可选 CRLF 归一化保留删除的 CR 位置映射，因此命中坐标和字节范围仍指向原始输入。
- Code anchor、finding 和 graph 投影保持同一数值单位，不再在消费端转换。解析器原有 Tree-sitter 位置已是字节列，无需改动语言提取器；但 SCIP/LSP 语义边的持久化列值可能变化，故 `ParserContractRevision` 从 130 提到 131，使旧分析图失效并重建。未增加 extractor revision 或猜测性重解释旧值。
- 验证通过：`go test ./pkg/textsearch ./analysiscontract`、`go test ./ruleengine/codematch ./ruleengine/finding ./ruleengine/codegraph ./ruleengine/codeanchor`；`go test -race ./pkg/textsearch` 与对应 `go vet` 通过。测试包含中文前缀、CRLF 跨行原始字节范围，以及 130 版图契约拒绝。

## 2026-12-04 SCIP 坐标后端持久化复核

- 新增的 CodeIndex 集成回归通过公开 `scip.Provider.Enrich` 和现有 `process-lifecycle` 子进程夹具，将同一 SCIP JSON 分别写入 Memory 与 SQLite。UTF-16 字符偏移 26 在含 emoji 的源码快照中持久化为 UTF-8 字节列 29；SQLite 关闭并重开后字段与 Memory 一致。
- 无源码的负定义范围和有源码的越界未声明范围在两种后端均报错，且失败后重新打开 SQLite 仍无部分边。`go test ./indexer -run '^TestSCIPCoordinatesPersistConsistentlyAcrossGraphBackends$' -count=1`、该用例的 `-race` 与 `go vet ./indexer` 通过；用例耗时 1.292 秒。未运行 indexer 全包或完整 Enola 验收。
- `pkg/textsearch` 定向测试、race 和 vet 通过，包覆盖率为 74.1%；本轮只为共享坐标映射调用链增加 Unicode 命中断言，没有修改文本搜索生产代码。

## 2026-12-06 indexer 测试提速

- 默认快速测试由 `testing.Short()` 排除大型真实项目、多语言/后端矩阵、跨文件和完整增量生命周期用例；完整档仍保留原断言。短档保留轻量契约回归。HTTP 多语言用例短档运行代表性语言和 SQLite；完整档仍运行十语言内存矩阵及 SQLite 后端矩阵。SQLite 完整查询现在在真实关闭并重开后执行一次，避免重开前后重复跑相同查询断言。
- 高 fan-out HTTP 用例复用按配置严格 allowlist 的只读图快照；命中项 clone graph 和索引结果并检查调用方隔离，带 callback/自定义 provider 的生命周期场景不复用。可选 `MGCODESEC_TEST_TIMINGS=1` 与 `MGCODESEC_TEST_OBSERVATIONS=1` 输出阶段计时及观测，不改变断言。
- 此前 `-p2/-parallel2/GOMAXPROCS4` 基准的快速档三次包耗时 353.250/355.841/350.922 秒，中位数 353.250 秒；每次 1201 pass、67 skip、0 fail；峰值进程树内存 1.07–1.36 GiB。运行主机为 8 物理/16 逻辑核、约 15.8 GiB 可用内存。
- 慢测试阶段记录显示富语言索引夹具的查询可能占主要耗时；既有 CPU profile 指向 `traverse.(*Engine).enumerateRoots`、`queryGapCollection.add`、`gapIdentity` 与 `queryPrefixIdentity`。这是测试夹具上的生产查询候选热点，本轮未改生产代码，也未将其认定为线上阻塞；需用同机 profile 和正确性对照决定是否另行优化。
- `go test -short ./... -count=1` 经工作区 runner 的最终全模块冒烟耗时 455.2 秒，8822 pass/113 short skips/0 个测试事件失败，157 个包 pass；额外 1 个包 setup fail 是本次显式传入 `-SkipFrontendBuild` 后缺少 `frontend/dist`，并非测试断言失败。短档 indexer 专包的三次 373.9 秒中位数不受此嵌入资源问题影响。
- 最终 indexer 快速档相对需求草案 1363 秒参考约 25.9%；该参考来自不同机器/配置，因此只作比例参考。默认 -short 跳过 67 项，集中在完整 FullValueFlow 源/增量/10 语言和 SQLite reopen/resource baseline、真实项目生命周期、跨文件/跨仓库真值以及多语言 importer；对应完整断言仍在 Full 档。短档仍执行 TestBindingMatrix、HTTP/ConservativeContent、Resty/Fasthttp 两后端和动态词法回归。TestHTTPMultiLanguageCandidates 完整档仍覆盖十语言内存及 SQLite 后端，查询矩阵在真正关闭重开后执行；全档完整 HTTP 定向回归 51.96 秒通过。-p2/-parallel2/GOMAXPROCS4 下 adapter-independent indexer 重复三轮通过。TestPool_NormalExtraction 在临时 GOMAXPROCS1 参数组合下 20 次出现 1 次 Timing.Total 为零，GOMAXPROCS2 与最终 GOMAXPROCS4 参数各 20 次通过；这推动了独立 CPU 与内存预算，不修改 parser 生产或测试代码。
- 本机 `-p4/-parallel1/GOMAXPROCS2` CodeIndex 全模块短档 405.21 秒（8875 pass、118 skip、0 fail），相较此前 `2/2/4` 的 426.43 秒约快 5%；`indexer` 包 374.39 秒对 377.59 秒，峰值进程树约 1.36 GiB。后续完整 workspace 复验发现 `resolver/pipeline/TestRunResolvesUnresolvedCall` 的非零计时断言在当前 Windows 计时分辨率下不稳定；1,000 次重复中 GOMAXPROCS2 失败 499 次，GOMAXPROCS4 失败 486 次，属于既有测试输入过小导致的计时精度问题，不是 p4 回归。完整 workspace 需在放大该测试图规模、保持原断言后重新验收。
- 为稳定该回归，在 `TestRunResolvesUnresolvedCall` 中用 64 条独立未解析调用构成可测量工作量，保留正时长及 `PipelineDuration >= ResolutionDuration` 断言，并对每条调用逐项检查未解析边和候选证据。该改动仅在测试侧扩展输入，不调整生产计时或放宽断言；GOMAXPROCS2/4 下分别重复 1,000 次通过，`resolver/pipeline` 短档整包通过。

## 2026-12-06 真实项目生命周期分阶段计时

- 完整档定向运行 `TestRealProjectLifecycle`（Java、C#、Rust、PHP、C、C++ × Memory/SQLite）通过，19 项通过、0 跳过/失败；串行 `-p1/-parallel1/GOMAXPROCS4` 用时 339.28 秒，峰值进程树 435 MiB，平均 CPU 8.3%，最低可用内存 14.6 GiB。计时仅由 `MGCODESEC_TEST_TIMINGS=1` 打开，不改变断言。
- 初次索引 / 重复解析 / 单文件未变更重建（秒）：Java Memory 3.84/0.75/5.48、SQLite 8.22/5.17/10.33；C# Memory 9.59/1.27/9.58、SQLite 13.59/9.94/22.70；Rust Memory 1.93/0.38/1.94、SQLite 2.67/2.81/3.51；PHP Memory 0.11/0.03/0.11、SQLite 0.18/0.16/0.21；C Memory 0.32/0.09/0.31、SQLite 0.49/0.57/0.59；C++ Memory 25.74/8.95/23.42、SQLite 31.23/21.58/49.49。重复解析包含两次 ResolveAll 与真值快照；重建时间包含单文件重建及重建后真值快照。
- SQLite 数据库大小及关闭后重新 `graph_sqlite.Open` 用时：Java 30.9 MB/2.91 秒、C# 45.9 MB/13.63 秒、Rust 11.2 MB/0.44 秒、PHP 1.06 MB/未单独超过 10 秒、C 2.17 MB/未单独超过 10 秒、C++ 69.3 MB/29.69 秒。`Open` 的代码路径每次都会调用 `repairSearchIndexIfNeeded`，对 nodes/FTS 执行总数、distinct、缺项、孤项、重复组等完整一致性查询；这与大库重开耗时同步增长，是明确的生产热路径候选，但本轮尚未做函数级 profile，未改其完整性保障。
- `ReindexFilesContext` 对 SQLite 输入先完整克隆图，再做失效、Phase 2/Phase 3、报告和原子发布；C++ 单文件重建耗时已接近完整索引。该路径同样是生产优化候选，但需要进一步分解克隆、受影响文件解析、Phase 2/解析器和发布各阶段，并保持原子发布/边界契约，当前不据总耗时直接改生产实现。
- 快档缩减的完整场景保留在全档：`TestFullValueFlowSourceBaseline`、`TestFullValueFlowIncremental`、`TestFullValueFlowLanguageBaseline`、`TestFullValueFlowGoConditionalReferences`、`TestFullValueFlowSQLiteReopen`、`TestFullValueFlowResourceBaseline` 和 `TestRealProjectLifecycle`。快档仍执行 `TestHTTPMultiLanguageCandidates` 的 TypeScript/Python/Rust/Java 内存用例及 TypeScript SQLite reopen；增量原子发布、SQLite 快照与删除行为由 `TestReindexFilesContextPublishesOnlyAfterStagingCompletes`、`TestReindexFilesContextPublishesSQLiteSnapshotAtomically`、`TestReindexFilesContextRemovesDeletedFiles` 覆盖。全档 targeted/full `./indexer/...` 与本次六项目生命周期完整用例均已通过。

## 2026-12-06 Windows 规则文件原子替换回归

- `TestFileCatalogUsesFileTimeForLegacyRule` 在 Windows 上因短暂文件占用偶发 `os.Rename` Access denied；100 次复现确认失败位于规则文件临时文件发布边界。仅 Windows 对 Access denied、sharing violation、lock violation 做最多 10 次、25–225 ms 递增间隔重试；非 Windows 路径保持单次 rename，永久错误立即返回。
- 新增重试策略测试覆盖成功、三类可重试错误、耗尽预算及永久错误。`go test -count=100 -run '^TestFileCatalogUsesFileTimeForLegacyRule$' ./ruleengine/rule`、规则包整包测试及 vet 通过。此改动修复测试运行可靠性，不宣称带来性能收益。
- 本次 CodeIndex `./... -short` 通过 8,881 项、118 项跳过、0 失败，耗时 434.71 秒；模块 `go vet -p 2 ./...` 通过。短档跳过大型跨文件、多语言及真实项目矩阵；完整项目生命周期和完整 semantic/query 矩阵仍由完整模式保留。
- 大库 `Open` 中的 FTS 一致性修复扫描及 `ReindexFilesContext` 全图克隆仍是待 profile 的生产性能候选，本轮没有改变这两条数据完整性/发布路径。

## 2026-12-06 indexer 快档三轮与工作区回归

- 当前宿主预热构建缓存后以 `-p2/-parallel2/GOMAXPROCS2` 顺序运行 `./indexer/... -short` 三次，均 1,312 pass/67 short skip/0 fail；耗时 366.87/368.52/368.22 秒，中位数 368.22 秒。峰值进程树 1,396.9/1,098.4/1,104.4 MiB，平均进程树 CPU 均为 6.1%，最低可用内存 13.9/14.2/14.2 GiB。
- 相对需求草案给出的 1,363 秒 indexer 参考值，当前短档中位数约 27.0%；由于实测宿主为 8 物理核/16 逻辑核/29.8 GiB 总内存，与草案目标机不同，该数值不代表目标机器的同机配对结果。模块 `./... -short` 另通过 8,881 项、118 skip、0 fail，用时 435.05 秒，完整 vet 通过。
- Full 模式的多语言 Memory/SQLite 矩阵、增量行为及六项目 `TestRealProjectLifecycle` 仍由非-short回归覆盖；此前完整定向结果见本文件 2026-12-06 indexer 测试提速和生命周期计时记录。短档刻意跳过的项目只在 Full 档跳过标记关闭时执行。
- 当前无 `-short` 定向完整验收再次运行十语言 `TestHTTPMultiLanguageCandidates`、六项目 `TestRealProjectLifecycle`、完整 value-flow/SQLite reopen/resource 及三项增量发布回归：2,517 pass/0 skip/0 fail、12 包通过、446.84 秒。真实项目生命周期用时339秒，峰值进程树618.5 MiB；HTTP 多语言矩阵用时92.25秒。该命令按 `-p1/-parallel1/GOMAXPROCS4` 串行运行，以隔离资源测量；它是关键 Full 场景验收，不是整个 CodeIndex 模块的全量 Full 测试。

## 2026-12-06 CodeIndex 整模块 Full 收尾验收

- 当前宿主整模块非-short测试 `./...` 通过：158 包、12,305 pass、15 skip、0 fail，耗时 883.18 秒；进程树峰值 3,697 MiB，平均 CPU 18.7%，最低可用内存 13.5 GiB。跳过项由外部服务/标记或系统能力条件显式控制。
- `go vet -p2 ./...` 通过。该结果补全前文“定向 Full 场景验收”之外的整模块 Full 覆盖；仍不等同于前端构建或整个多模块工作区 Full 验收。
## 2026-12-09 HTTP listener review signal

builtin-go-network-bind-02 retains its call mode, net/http.ListenAndServe matcher and two existing rule cases. Its description now states that all-interface binding is common for public services and requires an independently evidenced violated restriction before confirmation. Matching remains deterministic and does not inspect deployment policy or silently suppress candidates. Catalog regression verifies this boundary; MGSAST performs source-based adjudication. No query, graph identity or persistence contract changes.

## 2026-12-15 Bounded traversal and query-local adjacency reuse

- Path admission previously checked `MaxPaths` after frontier finalization appended a path, while depth-terminal and single-target branches bypassed the check. Pending states in the current batch could also be ignored when reporting truncation. Centralized admission now bounds normal and boundary output and preserves unprocessed states. Explicit BestPairs/ShortestPair requests still rank alternatives per endpoint pair; one-sided neighborhoods and TopPaths retain their existing enumeration budget. No numerical query budget or timeout was increased.
- Truncation reasons are recorded where limits are actually encountered and projected consistently into stats, diagnostics and gaps. Fan-out and edge/path limits can coexist. Unknown omitted counts use an unspecified lower bound rather than an invented depth/count. This changes completeness reporting, not the audit-coverage definition. QueryContractVersion is v54 so consumer caches cannot reuse v53 query results; parser/index contracts are unchanged.
- Adjacency reuse belongs to one `enumerateRoots` invocation with fixed graph view, direction and policy. It caches scoped/projected node adjacency, including empty results, before path-specific call-frame, source/argument/return-slot checks. Only requested expandable nodes escape each read. Backend errors propagate without caching a failed partial read; evidence is not cached across queries, engines or snapshots. The old graph-store/SQLite predicate experiment was archived outside the repository and was not transplanted.
- Package-size review: traverse now has 33 handwritten production Go files (previously 30). The three small new files separate path admission, bound reporting and query-local adjacency within the existing traversal capability; no public API, new package dependency or parallel traversal implementation is introduced. Keeping them internal avoids exporting path-state details solely to meet a file-count warning. Modified production files remain under 500 lines.
- The same 30 forward/reverse path-bound cases fail in 18 subcases on clean main 17080b66 via an external test overlay, and pass on this branch. A convergent-path regression reduces repeated reads of the shared node from two to one while retaining both paths and five charged traversed edges; a second query observes intervening graph changes. Memory/SQLite explicit-pair ranking and existing binding, scope, cancellation and error propagation tests pass.
- Non-short scoped tests pass: traverse 85.0%, toolscontract 86.4%, queryserv 81.9%, flowquery 74.3%, ruleengine/codegraph 94.3%. The unmodified flowquery package remains below the required 80%; this task does not claim that gate passed. Scoped race (traverse/queryserv), vet and MGSAST native-diagnostic projection regressions pass. Five existing queryserv fixture files still assume a sibling vulndemo checkout; an external Go test overlay points only their fixture paths to the real shared checkout. No junction, dependency change or committed fixture workaround was introduced. This is scoped validation, not full workspace acceptance.
- Fixed Enola 3095dbdfefbf61c5a91e33d865c6ecbf237f60ba, identical configuration and default-off optional value-flow expansion: the original ten bounded query shapes read 675,317 -> 368,343 graph edges (-45.46%); charged traversal work remains 16,265 -> 16,265. ReadEdges counts backend query work, not physical disk I/O. Ten retained path lists equal the old prefixes after normalizing only Session-owned module/workspace roots and derived top-level path IDs. Five old 101st paths are no longer returned, reducing candidates 1,435 -> 1,430; the remaining public candidate signatures match exactly and none are added. Full enrichment archives were not asserted byte-identical.
- Two rules (`builtin-go-file-creation-atomicity`, `builtin-go-filesystem-path-containment`) now correctly report path truncation previously hidden by unprocessed current-batch states. Complete/partial rules change 63/10 -> 61/12 out of 73. All 73 selected rules have execution receipts, none has an individual phase_timeout, but the whole matching segment times out: 298.437s -> 309.638s. Enrichment is 22.018s -> 22.788s. Offline tests overlapped portions of the new run, so these single wall-time samples do not establish a controlled speed regression or improvement. End-to-end performance acceptance did not pass; the Session remains paused/partial and CLI exits 1. Do not mark the bounded rules complete, relax budgets or claim all timeouts fixed.
- Detailed baseline, final Session, receipt and path comparisons, logs and overlays are retained under `LocalAppData/mgcodesec/benchmark-results/rulescan-enola-20261215-traversal-final`; see the companion MGSAST test record. The first traversal run was explicitly interrupted during development and is not an acceptance result. Next profiling must separate slow rule execution, result/diagnostic projection and aggregate matching-deadline handling before further changes. This task remains on an independent branch pending merge confirmation.

## 2026-12-15 Rule endpoint identity enumeration

- A serial CPU profile against the same published Enola graph attributes about 72.4% of sampled aggregate CPU time to graph rule endpoint preparation. Pattern discovery paged through callable nodes using the full evidence catalog, fetching, decoding and cloning metadata and shared diagnostic payloads for unrelated symbols. Enumeration has an advancing-offset guard and a 10,000-node bound; this was repeated bounded work, not an infinite loop. The earlier exact-symbol lookup pushdown did not cover this separate discovery path.
- `NodeCatalogRequest.IdentityOnly` is an explicit projection of the existing catalog, not a second query API or cache. Storage filtering, ordering, scope, lookahead and page budgets stay unchanged. Memory, SQLite and overlay readers return detached identities without proof metadata/access facts; SQLite does not select metadata, documentation or diagnostic payloads. A matched page then uses the existing `GetNodes` batch API with its snapshot identity, restoring all selected evidence before successful preparation. Missing IDs, foreign snapshots, cancellation and corrupt selected evidence remain errors; previously observed identities can only survive such errors as incomplete diagnostics.
- No cross-query cache, graph-store adjacency interface, source substitution, graph mutation, numerical budget increase or query-time parsing was added. The query contract advances to v55; parser/index contracts and database schema are unchanged. `GetNodes` is now part of endpoint's required source capability and its test sources were migrated directly.
- A materialized narrow-ID paging SQL experiment did not materially improve the real query. An expression catalog index experiment added 28,884,992 bytes to a disposable database copy and did not establish an independent benefit. Neither experiment is retained in production. The proven fix avoids loading irrelevant evidence rather than discarding required facts or adding persistent storage.
- Serial profiling, GOMAXPROCS=4, identical read-only SQLite/source/config: Runner wall time 329.612s -> 85.579s, native execution 326.340s -> 82.857s. The old run exceeded its unchanged 300s matching deadline; the new run did not. Sampled aggregate CPU 714.94s -> 183.05s; process-lifetime sampled allocations (including loader, not peak/RSS) roughly 55.28 GiB -> 18.99 GiB. These are single profiled samples, not an unprofiled cold-index benchmark.
- Both profiles retain 1,430 identical complete Candidate objects, 61 complete and 12 bounded rules. Non-duration differences in receipts/gaps are process-local graph revision identifiers. Seven rules hit path limits, five hit edge limits; three of those also hit fan-out limits. No bounded result is relabeled complete and the audit-coverage contract is unchanged. The standalone CLI rerun and reopen comparison are recorded in the companion MGSAST test record.
- Package review: graph_store has 23 and graph_sqlite 50 handwritten production files; both remain their existing contract/backend capabilities. The identity contract mapper and SQLite row decoder belong to those owners; endpoint's three production files separate resolution, pattern enumeration and selected evidence materialization. No extra package dependency or parallel traversal was introduced; new production files are below 500 lines.
- Final non-short scoped tests pass: endpoint 98.5%, graphmatch 99.6%, SQLite 82.3%, Memory 83.8%, queryserv 81.9%, toolscontract 86.4%, traverse 85.0%. The expanded ruleengine suite also passes; existing ruleengine root (76.6%) and graph_store (68.9%) remain below the required 80%, so package coverage acceptance is not claimed globally. The new identity mapper and snapshot-pinned hydration are each 100% covered; the SQLite identity decoder is 83.3%. Scoped race and vet pass. Existing sibling-fixture and parser-root test assumptions are redirected only through external test overlays, without changing production dependencies or creating junctions.
- The unprofiled full Enola CLI run retains 429 indexed files, 94,477 nodes, 261,889 edges, all 1,430 candidate signatures and all 12 bounded-rule identities. Matching is 85.978s with no timeout, versus 309.638s in the prior overlapping-load sample; the serial same-graph profile above provides the controlled corroboration. Query activity remains 1,391 / 1,363 cache hits / 28 misses, showing this change reduces per-query evidence materialization rather than public query count. Evidence enhancement takes 22.003s and full start-to-complete takes 499.479s. The report reopens byte-identically. CLI exit 3 and paused/incomplete status remain expected for seven path-limited and five edge-limited rules, including three simultaneous fan-out limits; this is not complete-rule acceptance. No Provider requests or Token usage occurred.


## 2026-12-15 - F01 forwarded Go return-field persistence

Go extractor revision 107 to 108 invalidates persisted graphs lacking bounded same-file forwarded field summaries. ParserContract131/Resolver125 are unchanged. Existing inline-allocation backend integration now also checks distinct same-line wrapper calls, exact caller parameter sources and candidate grading, then compares complete Memory/SQLite canonical node/edge facts after read-only reopen. Initial integration assertion used shifted source lines (21/22 instead of 20/21); corrected the exact source fixture coordinates rather than weakening the proof assertion. Targeted backend integration and the complete analysiscontract package pass; related vet passes. Parser full Go/valueflow/tsemitter/pipeline tests pass; no current-workspace full Indexer/Enola/performance claim. See Parser F01 implementation notes for shape/budget boundaries.

F01 final targeted race: parser/languages/golang forwarded-return regressions and CodeIndex inline/forwarded-field Memory/SQLite persistence integration pass. Existing third-party Swift C compiler warnings are retained; no race failure occurred.


## 2026-12-15 - F01 boundary review and fixed-input acceptance

The additional review covers address aliases, captured/deferred parameter writes, independent shadowing, branch overwrite and mixed independent returns in Base/Full; all pass without further production edits. Existing conservative handling is retained, not described as a general alias/heap side-effect solver. Relevant Parser full package tests again pass (Go 90.4%, valueflow 94.5%, tsemitter 88.1%, pipeline 82.5%); analysiscontract, backend integration, vet and targeted race pass. No workspace-wide rerun.

Reused the existing receiver-binding-fix-20261204T182131/enola-results/O1 database (131/107/125), without rerunning the historical baseline. One frozen Enola 3095dbdfefbf61c5a91e33d865c6ecbf237f60ba NoSemantic correctness run completes 429 files with no failures/timeouts/quarantine/skips, 4 workers, CPU75% and Job12GiB. All 1365 source files / 43356674 bytes match the historical source manifest. Wall345.203s and peak Job commit4042899456 bytes are resource observations, not paired performance acceptance.

All eight persisted fact tables match row-for-row: nodes92700, edges266210, imports2402, import candidates725, constants19216, diagnostics308, edge candidates9080, file mtimes429. File status partial270/success159, parse_error185/stage_disabled429/value_definition_missing3043 and the eight historical parse-error files remain. FTS92700 matches source projection; scope counts, analysis131/108/125, schema/meta[1,17,3,3], integrity, FK/endpoints/Origin/scope/UNRS/projection invariants pass. This input shows no added F01 fact; targeted tests establish capability, while this run establishes fixed-input combination nonregression. It does not prove general recall or performance benefit.

Evidence: %LOCALAPPDATA%/mgcodesec/benchmark-results/f01-review-20261215; binary SHA256 440A1B1F84D3727CF142ADDB496816950FCA61820A3E4FB8C1631F070B4CE62E. Copied verification scripts validate Go108 without changing original baseline artifacts. Existing unrelated local changes remain separate, no gitlink/staging/commit/merge/push. Authoritative review checklist and remaining scope are in TODO index remaining-task plan.

## 2026-12-16 - Fixed Value Flow index capability and bounded query projections

Value Flow enhancement is now a fixed index-build capability. Index metadata records whether the required facts were built and validated; changing the setting requires a new index. Query paths no longer upgrade or mutate the graph. A failed or unavailable capability remains an explicit gap instead of triggering project-wide parsing during a query.

The query latency regression came from materializing Value Flow diagnostic sidecars for consumers that only need route or entrypoint nodes. Full SQLite node reads joined and decoded `node_diagnostic_sets` for every node. The full Enola index stored about 905 MB of these payloads with Value Flow enabled, versus about 3.85 MB disabled. Added optional graph-store projections that omit only Value Flow diagnostic metadata; SQLite uses the base node columns and avoids joining/decoding the sidecar, while the generic fallback clones nodes before filtering. Full node-read APIs retain their original behavior. Route and entrypoint consumers use the narrow projections; source, signature, visibility, scope, and other metadata remain intact.

On the same frozen Enola source and 1,365 tracked paths, the static-on/off read-only query replay produced identical route results (2 routes, no gaps/conflicts/diagnostics/truncation; SHA-256 `cad6965d...`) and identical entrypoint findings (6 findings, no truncation; normalized result SHA-256 `5bc588d2...`). Median route time was 2.909 s with Value Flow disabled and 4.952 s enabled; median entrypoint time was 879 ms and 995 ms. Enabled-index scan work was 5,893 versus 5,883 nodes, while returned findings stayed identical. The extra graph volume still costs time; the projections specifically remove diagnostic-sidecar materialization. A prior full-run route query logged 200.3 s, but its execution/request context differs, so it is an observational comparison rather than a controlled 40x claim.

The full-index comparison does not establish whole-report evidence parity. The report summary changed from 89 detected / 1,341 supported (Value Flow off) to 59 detected / 1,370 supported (on). Comparing serialized candidate records by rule and source span found 430 off versus 398 on, with 44 off-only and 12 on-only records. Among 386 matching keys, 5 statuses and 118 call paths changed; normalized evidence arrays were identical for every matching key. These no-verify runs were themselves partial: each scanned 452 files but remained incomplete, produced zero dataflow paths/queries, and reported source-anchor gaps (1,421 off / 1,420 on) plus 32 sink-anchor gaps. Therefore they do not exercise enhanced flow-path evidence. The cause and expectedness of candidate/path/status differences remain unclassified; zero query count does not explain the delta because rules may consume index facts through other paths. The legacy dynamic run was paused and also produced zero dataflow queries, so it is not a valid completed dynamic-versus-static baseline. Do not claim whole-report equivalence or that enabling Value Flow improved the complete audit. Existing index-size and peak-memory costs also remain material (about 1.64 GB off, 3.43 GB on; enabled peak process memory about 23 GB).

Validation: `graph/graph_store`, `graph/graph_sqlite`, `tools/queryserv`, and `tools/entrypoint` passed 1,317 tests in the external MGSAST workspace, excluding only `TestSchemaParityAudit`, whose parser-sibling assumption does not hold in this external worktree layout. The native Value Flow HTTP matrix passed 266 tests and the explicit native-gap HTTP regression passed 3 tests. New projection tests cover fallback cloning, metadata preservation, SQLite sidecar avoidance, full-read preservation, and read-session behavior. External fixture lookup uses `MGSAST_TEST_VULNDEMO_ROOT`; no junction or tracked dependency workaround was added. No Provider request, full workspace test, race test, commit, merge, or push was performed.

## 2026-12-16 - Compact persisted Value Flow diagnostic details after resolution

Full parser diagnostics remain available through graph construction and Phase 3, where their exact node identity and source location can discharge resolver gaps. After Phase 3 succeeds, full indexing and incremental staged indexing remove only `MetaValueFlowDiagnostics` for the target repository; compact `MetaValueFlowGaps`, modeled graph facts, and other node metadata remain. Backends without the optional compaction capability retain details. If Phase 3 is skipped or fails, compaction does not run.

Memory compaction replaces nodes under the graph snapshot write lock, preserving existing node references as immutable snapshots and updating repository memory estimates. SQLite removes the verbose JSON field and diagnostic digest transactionally; its diagnostic-sidecar trigger deletes payload rows after their final references disappear. Query-time structural call-through explanations remain generated from edges. A persisted code-only gap is returned with its graph breakpoint anchor and no fabricated parser-detail record.

Targeted compaction, SQLite reopen, graph-query fallback, and indexer integration tests pass for both backends. Tests assert that memory estimates and SQLite diagnostic-sidecar payload bytes decrease while gap codes, unrelated repositories, and non-diagnostic metadata survive. This does not claim reduced peak memory during parsing/Phase 3: the details must remain until resolution completes.

Two valid same-input Enola pairs used fixed source commit `3095dbdfefbf61c5a91e33d865c6ecbf237f60ba`, `no_semantic` mode, full Value Flow, separate SQLite stores, and the same 75% CPU / 12 GiB worker-commit limits. Both pairs produced identical analysis configuration, 429 indexed files, 126,466 nodes, 382,763 edges, 20 resolver passes, Value Flow statuses (416 success / 13 partial), quality counts, and the same eight parser-error files. File-error ordering varied in the second pair but the normalized sets matched. The session source tree had pre-existing fixture edits/deletions and local SQLite artifacts; both versions read that same tree, so this is a paired comparison of that snapshot, not a pristine checkout.

The earlier O1/O2 trial directories are excluded: O1 omitted the no-semantic setting and stopped at a missing `scip-typescript` executable; O2 omitted the full-Value-Flow setting and skipped the stage. Neither is used in the comparisons below.

The two baseline -> compact index timings were 909.864 -> 395.215 seconds and 698.418 -> 335.587 seconds. These are ordered single samples with no OS cache flush, so the total-time delta is not a statistically controlled speed claim. Phase timings consistently show that the cost is after resolver work: `audit_graph_integrity` fell from 434.168 -> 15.151 seconds and 295.069 -> 13.339 seconds; `publish_graph_snapshot` fell from 207.541 -> 112.318 seconds and 169.479 -> 90.535 seconds. Resolver-pipeline times remained similar (196.627 vs 186.692 seconds; 164.997 vs 168.155 seconds). This supports a large reduction in persisted-graph audit and publication work after the details are removed.

SQLite files fell from 3,264,126,976 to 2,287,443,968 bytes and from 3,264,606,208 to 2,287,656,960 bytes (about 29.9% smaller). The `node_diagnostic_sets` sidecar fell from 13,552 rows / 905,286,077 payload bytes to zero rows in both compacted databases. A hot `GetNodeContext` batch over the same 100 nodes (3,845 verbose diagnostics in the baseline) took 133/124/126 ms before compaction and 16/13/12 ms after; the medians were 126 ms and 13 ms. This is a bounded storage-read microbenchmark, not an end-to-end RuleScan query claim. A full `AllNodesContext` read of the baseline database was stopped at 16.5 GB process-private memory before completion; compacted full-node reads took 5.844/4.396 seconds. The measurement demonstrates the deserialization-memory risk, but does not provide a completed full-read baseline timing.

Compaction does not reduce indexing peak memory: sampled worker peak commit was 9.830/10.120 GB for the baselines and 10.097/9.776 GB for compacted runs, with no consistent decrease. This is expected because detailed diagnostics are required through Phase 3. The change targets persisted size, final graph auditing/publication, and subsequent reads; reducing Phase 3 peak would require a separate incremental/streaming diagnostic design and evidence that it preserves gap resolution.

Focused Memory, SQLite, traversal, and indexer tests passed, including `TestFullValueFlowSQLiteReopen` and `TestFullValueFlowIncremental`; the indexer package completed in 11.736 seconds. `TestHTTPMultiLanguageCandidates/python/memory` still fails the `hookInput/forward` reachability and call-site uncertainty assertions. Re-running it with the Phase-3 compaction call removed via an external Go overlay produced the same failures, so they are independent of compaction and remain outside this task. Do not weaken the reachability assertion to claim acceptance.

## 2026-12-17 - Intermediate Value Flow lifetime investigation

Baseline checkpoint is 68e63b96. Natural-GC phase profiles attribute about 1.1 GB of sampled live allocations at parse completion to ValueFlowDiagnostics copies from identity.ApplyIdentityScope -> RewriteValueBindingReferences. At the first pending-dataflow completion, diagnostics account for about 1.2 GB and graphcopy metadata cloning for about 1.7 GB cumulative sampled live space. These are allocation-site observations, not retained-owner proofs or additive estimates of process peak. Parser completeness currently attaches a callable's diagnostics to multiple nodes; scoped rewriting then creates detached slices. Sharing those mutable slices without a revised ownership contract would violate existing snapshot isolation.

The diagnostic observer now samples parse/enrichment and individual resolver pass completions, retaining separate executions, natural GC counters, unchanged stdout protocol, and bounded evidence. Repeated-pass observer regression passes. The first extended run ended without summary or a live process; its partial profiles are diagnostic evidence only. A separately launched B2 helper records terminal status outside the repository; no successful full baseline is claimed yet.

Synthesis is the last syntax-tree consumer in parseSingleFile. Native tree release now occurs immediately after synthesis, before identity rewriting and graph insertion, while deferred cleanup remains for errors. Release is idempotent. Focused indexer tests covering release, full Value Flow SQLite reopen and incremental lifecycle passed (4.661s); observer tests passed (0.383s). The identity package matched no tests in that filtered invocation, so no identity-package test pass is claimed. No peak-memory improvement is established until paired measurement. Diagnostic centralization and production/development behavior remain pending; hookInput stays an explicitly deferred independent failure.


## 2026-12-17 Extraction-local immutable diagnostic sharing

Baseline 68e63b96 plus observation-only instrumentation retained multi-gigabyte duplicate Value Flow diagnostic arrays. B2 first pending-dataflow inuse_space sampled 4.064 GB, including 1.171 GB ValueFlowDiagnostics and 1.135 GB reflective arrays; graphcopy cumulative 1.655 GB. Parser task commit f898523a seals diagnostic storage and permits graphcopy to share that immutable payload. Indexer freezes equal sequences after identity scoping and before AddBatch; AST release at the final synthesis consumer was committed separately as 1b0e627. Parsing already has an unbuffered jobs channel and bounded workers; no fictitious unbounded queue was added or replaced.

Detailed per-file extraction diagnostics now stream through the supplied logger at Debug. Production Info retains compact graph gaps and bounded quality samples; a configured Debug file sink can retain detail without an additional in-memory archive or database copy. Console filtering remains the responsibility of its separate sink. This does not switch analysis stages or graph facts.

Paired frozen Enola full-flow, NoSemantic, CPU75%, Job12GiB diagnostic runs B2/O1: indexed429 files, summary nodes126466/edges382763 and all quality/error records agree. Persisted nodes125235, edges398771, candidate targets9549, constants19261, imports2402 match normalized row hashes. Exclude only SQLite surrogate edge IDs and bind candidate targets through all parent edge fact fields; the initial raw edge hashes differed solely because concurrent insertion assigned different surrogate IDs. Diagnostic payload rows stay0. SQLite 2287673344 -> 2287267840 bytes. Peak Job commit10069622784 -> 5446041600 bytes; sampled private10127376384 -> 5504368640; sampled working set9630375936 -> 5421367296. First pending-dataflow sampled inuse_space4.064 -> 2.111 GB; TotalAlloc187164788960 -> 172331286312. Wall349580 -> 362766 ms: memory improved, speedup not demonstrated. Sampling, warm caches and short concurrent regression runs limit timing interpretation.

Targeted indexer full-flow/compaction/SQLite reopen and incremental regressions pass, as do graph memory/SQLite diagnostics/snapshots, cancellation and publication-failure tests, plus Parser basetypes/graphcopy and vet. Some old tests bypass internal/testfixture and hardcode ../../vulndemo; external fixture-only overlays were used (18 test files, no production or assertion changes), preserved under gobuild/tmp/flow-fixture-overlay. The first two broad test attempts failed on these paths and are not acceptance passes. hookInput remains deferred and unchanged; no claim of whole-workspace test acceptance. Parser basetypes coverage78.6% remains below80%; graphcopy92.9%. Artifacts: %LOCALAPPDATA%/mgcodesec/benchmark-results/value-flow-lifetime-20261217. Final repeat O2 is tracked separately. No merge or push.

Final repeat O2 (same full-flow source/config/resources) completed346342ms, peak Job commit5624070144 bytes, sampled private5676806144 and working set5419483136; DB2287366144 bytes. Files429, summary nodes126466/edges382763 and quality identical. Across O1/O2, peak Job commit falls44.1–45.9% against B2; wall346–363s against350s does not establish stable speedup. Immutable-set functions have100% statement coverage; basetypes overall78.6% remains the explicit package-wide limitation. O2 executable predates private-type encapsulation/test-only finalization; payload layout and runtime sharing algorithm are unchanged, and final source targeted tests/vet pass. No forced GC is used by the observer.

Comparison correction: relation_identity is not a unique edge identifier (114 distinct values for398771 rows). An O2 hash ordered only by relation_identity was insufficient to distinguish ordering and true differences. Candidate-target verification was rerun using every parent edge fact field (excluding surrogate ID), plus target and ordinal; B2/O1/O2 hashes match exactly. Edge facts require full-field ordering, not relation_identity-only ordering.

O2 full-field edge comparison DOES NOT match B2: exactly3 rows in internal/extractors/grpcextractor/grpc.go:46 differ in callee_target / opaque_callback_invocation / value_assumption. Endpoints, locations and counts match; this is real provenance variance, not merely sorting. The unchanged pre-optimization phase-profile.exe reproduces both variants on six independent builds of the original grpc.go bytes with original go.mod in external callback-repro/source (one opaque_call_result variant and five opaque_callback_execution variants). Thus this nondeterminism predates immutable sharing. Full original-input O1 matches all edge facts; O2 does not. Do not claim unconditional full graph equivalence or comprehensive acceptance; retain the provenance issue as a separately scoped semantic determinism investigation, do not normalize away these fields. No semantic correction is mixed into this memory change. hookInput is still deferred.

The redundant full B3 baseline repeat was cancelled after the six baseline single-file reproductions established both provenance variants. Its partial artifacts and cancelled status remain; B3 is excluded from all completion/performance statistics. Completed measurements remain B2/O1/O2.

### Diagnostic compaction boundary and replay acceptance

Complete and incremental indexing now publish the same dedicated `compact_value_flow_diagnostics` operation around the final diagnostic consumer. The diagnostic observer records start/end memory counters and a completed natural-heap profile; it neither forces collection nor changes the worker output. Success, failure and cancellation propagation tests pass. This makes compaction independently attributable instead of hiding it inside its parent stage.

Stage replay's reflection codec could not encode the new sealed diagnostic payload because its storage is private. The test-only codec now obtains a detached diagnostic sequence through Parser, preserves its raw native strings/types in the existing wire format, and restores sealed ownership through Parser. A round-trip case includes invalid UTF-8 to guard against accidental lossy JSON conversion. Replay wire/artifact/hash regressions pass. No production serialization or graph semantics changed.

Actual configured logger tests cover file Debug/console Info, file Info/console Debug, and both Info: diagnostic detail follows only each enabled sink. Relevant observer/progress/replay/logging tests and vet pass, as do targeted race tests in CodeIndex and Parser basetypes/graphcopy. Full-flow SQLite reopen, incremental update, atomic publication and pre-scan cancellation regressions pass using the previously recorded external fixture overlay. An attempted wider Parser consumer coverage run failed on legacy hardcoded fixture paths; it is not an acceptance pass and does not remove the previously measured 78.6% basetypes coverage shortfall. Latest-source Enola repeat O3 is tracked separately and must finish before its performance figures are used.

Latest-source O3 completed successfully: wall350298ms, peak Job commit5427253248 bytes, sampled private5485871104, sampled working set5363892224, worker cumulative TotalAlloc172211961696, SQLite2287202304 bytes. Versus B2, peak commit falls46.1%, allocation falls8.0%, while wall time is effectively unchanged (349580ms baseline). The summary's parent-process TotalAlloc is not the worker allocation measurement. Short targeted tests ran concurrently early in O3, so this is not an isolated timing benchmark. All observed forced-GC counters remain0.

O3 summary analysis configuration, quality,429 files,126466 nodes,382763 edges and normalized file errors match B2. SQLite normalized full-row multisets match for125235 nodes,19261 constants,2402 imports and0 diagnostic sidecar rows. All398771 edge rows were compared excluding surrogate IDs and normalizing only JSON key order: exactly3 removed/added variants remain, all at grpc.go:46, matching the previously reproduced old callback variant in O2. Do not claim unconditional edge equality. Diagnostic compaction took392ms and allocated262026184 bytes; HeapAlloc increased3217124296 ->3479150480 with no GC between boundaries. Removing references does not imply immediate heap or process-memory release. Exact final worker artifacts are in worker-memory-O3 and results/O3 alongside preserved B2/O1/O2 evidence. No merge or push.

### Follow-up acceptance: query outputs and trace-mode parity

Read-only Enola query comparison uses64 fixed source/target cases across60 files, each forward and reverse (128 requests per index), identical taint/call profiles and identical node/edge/depth/path/state/fanout/candidate budgets. B2 and O3 produce120 byte-identical complete outputs after removing only elapsed time, with0 request errors. All8 differences belong to the4 explicitly selected grpc.go:46 callback cases. These are not cosmetic: paths retain the changed opaque-callback provenance and4 requests also have a different gap count, with2 differing evaluated/read-edge counts. Their cause is the previously reproduced old graph variance, but strict all-path/all-gap equivalence is NOT established. Full results (about981MB each), fixed cases and harness are preserved under the lifetime artifact directory's query-parity; do not normalize away metadata or gaps to declare acceptance.

A real full-flow Go fixture Info/Debug paired-build regression verifies all node/edge facts, path/gap query results, diagnostic details absent from the published graph, and quality counts. The first five repeated runs found2 failures from diagnostic-sample completion order only; samples are appended by concurrent file completion. The corrected test compares the complete sample multiset and every other quality field exactly;10 paired repetitions pass (7.347s total, roughly0.7s each). It does not discard sample fields or weaken graph/path/gap comparisons, and remains explicitly skipped in short mode because it builds a real multi-file fixture. Independent file/console sink behavior is covered by the existing configured logger test.

The Parser consumer-aggregated profile now passes basetypes85.81% and graphcopy94.33%, using only the two changed packages as coverage targets and basetypes/graphcopy/pipeline/tsemitter as actual consumers. Three external fixture-path overlays resolve the earlier environment failure; no source or assertion changes. Individual basetypes-only78.6% is retained as a distinct narrower measurement.

O3 first pending-dataflow natural heap profile attributes sampled live space primarily to cloneMetadataMap588MB, string allocation362MB, setContextMeta188MB and graph edge buckets137MB (2017MB total sampled). About266MB of the string allocation stacks originate at callCandidateCacheKey. ResolverContext's candidate cache is local to resolveAll and is not stored on Resolver; the profiler can still include recently dead allocations until later natural GC. This is insufficient retained-owner evidence for adding a long-lived identity cache. Parse jobs are already unbuffered/bounded; publication already releases its snapshot/sidecars on successful commit. No speculative cache, extra forced GC, queue replacement or semantic fix is added. Strict graph/query equality remains the separately identified callback-provenance acceptance issue; hookInput remains deferred. The new paired-build test also passes race (4.428s); indexer vet and diff checks pass.


### Final independent binding and stage checks

B2/O3 candidate-target parity was checked by joining every target to its parent edge and comparing all parent fact fields (excluding surrogate edge ID), target ID and ordinal. All9549 bindings match; both indexes have0 orphan bindings and no foreign_key_check violations. The429 file_mtimes records and scope source identity/configuration snapshots match exactly. These metadata checks do not substitute for a contemporaneous content-hash manifest; no retroactive byte-for-byte source proof is claimed.

Natural HeapAlloc snapshots at completed stages, B2 -> O3: parse4303822328 ->1751678832 bytes; enrichment4841815640 ->2350674856; resolver pipeline6715704184 ->3502139032; publication1589976912 ->1323872072; final audit224602616 ->222610080. Corresponding elapsed stage times: parse52063 ->56010ms, enrichment5396 ->4883ms, resolver175999 ->171975ms, publication91053 ->92415ms, final audit13449 ->13279ms. Parent stages include nested work and must not be added together. These are natural-GC allocation snapshots, not a direct retained-owner census. Memory reduction is concentrated before publication; final retained heap and database size remain essentially unchanged. No new speedup claim or semantic production change.


### Callback return binding determinism (separate authorized semantic correction)

The actual-call return binder considered projected opaque/async callback calls at the registering call's unchanged source coordinates. For an unresolved external call such as WalkDir, the only resolved call at those coordinates was its possible callback. The binder therefore retargeted the external result onto the closure result. Those distinct facts then collided and their metadata depended on return-edge traversal order. Sorting metadata or deleting provenance would conceal the error.

The binding authority now excludes projected callback calls when locating the actual callee and leaves both opaque and async callback return projections untouched. Original external-result and callback-result facts remain separate. A regression failed before the fix for both callback kinds and both insertion orders; it now preserves complete detached expected edges over three repeated materialization passes. The initial detached assertion exposed unspecified fixture Origin being normalized by storage; fixtures now state inferred provenance explicitly. Ten race repetitions pass; dataflow and externalflow package tests pass, with package coverage73.5% and69.5% respectively (existing broad-package gaps, below80%). Vet passes. Six fresh full-flow builds of the unchanged original grpc.go produce the same normalized complete483-edge hash b9768295e62e56a4e7e8ae555d6afeebdf71c5005031f4f6cd678bc6b183e73a. Artifacts are callback-fixed/O1..O6. Full Enola parity remains to be rerun; no merge or push.
