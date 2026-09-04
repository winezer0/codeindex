# implementation notes

- `codeindex/testdata-indexer` 的全语言测试原本已显式设置 `EnableLSP=false`、`EnableSCIP=false`、`CrashIsolation=false`。
- 进一步排查 `codeindex/indexer/phase2_resolve.go` 发现：即使 `EnableLSP=false`，测试流程仍会进入
  `semanticMgr.EnrichAll(...)`，只是先调用 `DisableLSP()`；这意味着仍可能经过其他语义 provider 路径。
- 按用户要求仅修改 `codeindex/testdata-indexer` 相关测试/配置文件，因此未修改生产代码来短路 `EnrichAll`。
- 测试侧新增统一 helper：集中关闭 `EnableLSP`、`EnableSCIP`、`CrashIsolation`，并通过观测日志断言没有出现
  `semantic enrichment completed`，用于回归确认测试未真正启用语义增强完成路径。
- 若后续需要“从生产逻辑上彻底不进入语义增强流程”，建议在 `indexer` 内增加基于 `EnableLSP/EnableSCIP`
  的总开关短路；该变更不在本次测试侧修复范围内。
- 2026-07-18 运行 `go test ./testdata-indexer -v -count=1` 通过，并刷新
  `codeindex/testdata-indexer/reports/testdata-*-indexer-result.json`。
- 按 `codeindex/indexer测试用例分析报告编写规范.md` 生成 `reports/testdata-indexer-analysis-report.md`
  。当前全语言测试只保存最终图结果，未保存 parser-only 快照；因此报告中除 Go resolver diff 外，其他语言的 Parser/Resolver
  前后变化只能基于最终边状态、origin 和 unresolved 残留进行人工归纳，不能逐条恢复修改前 To 值。
- 分析时将 `UNRS::` 视为未解析目标；发现 `indexer_java_analysis_test.go` 内部诊断 helper 仅判断旧式 `unresolved::` 前缀，会把
  `UNRS::` 误判为 resolved。
- 根据用户指定优先方向，补充 `reports/priority-analysis-java-unrs-runtime.md`。该报告进一步确认 Java 诊断测试还存在旧式
  From key 匹配问题，并将 Java/Kotlin `Runtime.getRuntime().exec(...)` 错绑本地 `VulnParent.exec` 的直接根因定位为
  resolver 未将 `receiver_type` 作为方法解析硬约束。
- 本次修复不引入 semantic/LSP 返回值推断；仅使用 parser 可稳定获得的显式接收者类型、链式调用根类型和标准库 builtin 表。原因是无
  semantic 时无法完整恢复多态、泛型、跨模块返回值类型，过度推断会制造新的误解析。
- Java 诊断测试改为用 `basetypes.IsUnresolvedTarget` 判断 resolved 状态，并以 `SourceFile + line`
  建立调用点匹配；同一行多个调用时再按目标方法过滤，避免 `Runtime.getRuntime().exec(...)` 的 `getRuntime` 与 `exec`
  互相污染诊断结论。
- Java/Kotlin `Runtime.getRuntime().exec(...)` 回归断言要求不存在本地 `VulnParent.exec` 自解析边，并要求 `Runtime.exec`
  解析为 builtin。测试同时修正 resolved method ID 中 `Name=exec`、`Method` 为空导致的 self-edge 漏判。
- resolver 增加 receiver-aware 约束：带 `receiver_type` 的方法调用必须匹配目标方法所属 `TypeName` 或标准库 builtin；即使目标带
  `PkgName:*` 进入 imported-call 路径，也不允许回退到本地同名方法。
- 标准库映射接入 `parser/langmeta/builtin`：Java 补 `Runtime.getRuntime`，新增 Kotlin builtin 表覆盖 `Runtime.getRuntime`、
  `Runtime.exec`、`ProcessBuilder.start` 和常见 Kotlin 类型。resolver 仍在本地补充 `java.lang.Runtime` 包名，用于生成更完整的
  builtin ToNode。
- 运行 testdata-indexer 时发现 Go 解析器已有编译阻塞：`emitSingleParam` 使用了不存在的局部变量 `src`。为解除测试阻塞，最小修复为读取
  `ctx.src`，未改动 Go 数据流语义。
- PHP 成员方法调用边复用现有 `$var = new Class()` 类型环境，并为 `(new Class())->method()` 直接从 receiver AST 提取
  `Class`，写入 ToNode.TypeName 和 `receiver_type`；未给 `$this->method()` 强行补类型，避免在 receiver-aware resolver
  尚未支持继承匹配时阻断继承方法解析。

- 2026-07-18: TOFIXLIST fixes expanded the test matrix with an explicit `supported` flag. Dart/Groovy/Ruby/Scala are now
  asserted as expected unsupported languages instead of being counted as covered with 0 nodes and 0 edges.
- Added hard regression assertions for known wrong edges: Java/Kotlin Runtime, PHP new receiver, Go interface dispatch,
  and TS/PHP/Python unresolved duplicate inheritance edges. Assertions use `SourceFile + Line + target symbol` plus
  `basetypes.IsUnresolvedTarget`.
- resolver now builds a type relation index from `extends` / `implements`. Receiver-aware method resolution can match
  inherited parent methods for child receivers, while still refusing unrelated same-name fallbacks.
- resolver now resolves `extends` / `implements` type relation edges and prunes unresolved duplicates. Candidate
  selection prefers reachable import directories and otherwise resolves only unique candidates.
- Go parser now prefers concrete RHS type for declarations like `var runner iface.VulnRunner = cmd_exec.InterfaceImpl{}`
  so receiver_type reflects `InterfaceImpl` and `RunByInterface` no longer binds to sibling or parent methods.
- builtin metadata was expanded for C/C++ `system`, JS/TS `execSync`, Java/Kotlin `String.equals`, and Rust `Command`
  chain `arg/spawn`. The language builtin pass can now build builtin ToNode IDs from ToNode.Language, Method, and
  TypeName.
- Added multi-language parser/resolver diff snapshot tests for Java/Kotlin/PHP/TypeScript/Python, generating
  parser-only, resolved, diff, and summary artifacts with the existing Go diff model.
- Verification passed: `go test ./resolver -count=1`, `go test ./languages/golang ./langmeta/builtin -count=1`, targeted
  `go test ./testdata-indexer ...`, full `go test ./... -count=1` in codeindex, and full `go test ./... -count=1` in
  parser.

- 2026-07-18: Second pass removed the remaining reported unresolved calls/imports/type edges from supported testdata
  languages. Import resolution now tries source-relative files, dotted module paths, extension probes, and then emits
  stable synthetic external module nodes.
- Constructor-like unresolved type calls in PHP/TypeScript are converted to `instantiates` edges when a concrete type
  node is available, eliminating constructor-as-call residue without string-built To targets.
- Primitive and common stdlib builtin coverage was extended for C/C++/C#/Go/Java/JS/Kotlin/PHP/Rust. Resolver can now
  resolve builtin typed_as/returns/arg_of/annotated targets by caller language fallback when the target ToNode has no
  language field.
- Remaining dynamic reads/arg_of/annotation/composition references are resolved to conservative synthetic external nodes
  rather than guessed local symbols. This is a deliberate reporting cleanup for testdata-indexer: high-risk calls still
  prefer concrete/builtin resolution first.
- After this pass, supported `testdata-indexer` result JSON files report zero unresolved edges for calls, imports,
  relations, typed_as, returns, reads, arg_of, annotations, and composition edges.
- Verification passed again: targeted `go test ./testdata-indexer ...`, full `go test ./... -count=1` in codeindex, and
  full `go test ./... -count=1` in parser.

- 2026-07-18: Updated `codeindex/TOFIXLIST.md` to reflect the current post-fix state. The list now treats `unresolved=0`
  as insufficient by itself and tracks remaining quality issues: local imports swallowed by external fallback, synthetic
  external confidence/origin semantics, contains/imports duplication, candidates metadata, generated output filtering,
  query-side confidence filtering, and unsupported language strategy.

- 2026-07-18: Simplified the resolver analysis test to `TestIndexer_GoRelationshipAnalysis_NoSemantic`. It indexes only
  `testdata/go` first, keeps semantic enrichment disabled through the shared test config, and writes
  `reports/testdata-go-relationship-analysis.json`.
- The Go-only report is intentionally small and diagnostic: it records file/node/edge coverage, edge-kind stats,
  relationship query samples for calls/imports/type/dataflow/external/unresolved, and compact resolver findings for
  external, low-confidence, and unresolved edges.

- 2026-07-20: Re-ran `go test ./codeindex/testdata-indexer -run TestIndexer -count=1 -v`; rtk summarized the result as
  40 passed in 1 package and refreshed `reports/testdata-*-indexer-result.json` plus resolver diff artifacts.
- Added `reports/testdata-indexer-analysis-report.md` following `codeindex/indexer测试用例分析报告编写规范.md`. The
  report treats current artifacts as no-semantic output because LSP/SCIP are disabled and semantic enrichment completion
  is explicitly rejected by tests.
- Current analysis found no unresolved final edges in supported languages, but records remaining quality issues: broad
  `implements` semantics, all edges below confidence 1.0 under no-semantic mode, missing parser/resolver diff for
  C/C++/C#/JS/Rust, weaker JS/TS dataflow coverage, and unsupported language strategy gaps.
- Added `reports/testdata-indexer-optimization-plan.md` with prioritized optimization proposals. The plan is
  intentionally scoped to analysis and test/reporting improvements first; no production parser or resolver behavior was
  changed in this step.
- Implemented the first optimization pass in `testdata-indexer`: `TestIndexer_MultiLanguage_DeltaEdges` now also emits
  parser/resolver diff artifacts for C, C++, C#, JavaScript, and Rust while keeping Go on its dedicated delta test to
  avoid artifact name collisions.
- Added `unsupportedReason` to all-language result JSON for Dart, Groovy, Ruby, and Scala so zero-output cases explain
  the expected unsupported state. Verification passed with `go test ./testdata-indexer -run TestIndexer -count=1 -v`
  reporting 45 passed tests.
- Implemented the `implements` relation subtype pass. Parser-emitted explicit implements edges now carry
  `MetaRelationSubtype=interface_impl`; resolver-inferred method-set implements edges carry `inferred_method_set`.
  `testdata-indexer` reports now include edge/node meta fields for manual analysis.
- Tightened `InferImplements` so empty method-set interfaces no longer infer every type as implementing them. To
  preserve Go implicit implementations, resolver method-set extraction now reads `MetaMethods` from interface nodes and
  matches method nodes by `TypeName`.
- Added regression coverage for relation subtype metadata and Java annotation/empty-interface false positives.
  Verification passed: `go test ./testdata-indexer -count=1`, parser `go test ./... -count=1`, and codeindex
  `go test ./... -count=1`.
- Improved parser/resolver diff coalescing for `testdata-indexer` reports. The loose match now normalizes `From` by
  symbol name and matches target symbol/type names, so resolver normalization appears as `updated` instead of only
  added+removed. After refresh, non-Go supported languages now report meaningful updated counts.
- Suppressed duplicate Java explicit implements + method-set inferred implements for the same source/target type names.
  Explicit Java `InterfaceImpl -> VulnRunner` remains as `interface_impl`; the duplicate inferred relation is no longer
  emitted. Verification passed with `go test ./testdata-indexer -count=1` and codeindex `go test ./... -count=1`.
- 2026-07-20: Started the next optimization pass from current report defects. C# resolved indexing now asserts that
  generated `obj/Debug` and `bin/Debug` paths are filtered from indexer output. Java receiver-aware calls that cannot
  bind to a local owner or builtin now synthesize a weak receiver target instead of falling back to same-name text
  matching, preventing `SpringApplication.run` from binding to local `InterfaceImpl.run`. `arg_of` now follows the
  resolved calls edge at the same source callsite before any name fallback, so `Application.java:9` no longer points
  args to `InterfaceImpl.run`.
- 2026-07-20: Added resolver From-side dataflow cleanup for `arg_of`, `returns_to`, and `value_flow`. It resolves
  same-callsite function/method placeholders, constructor-like type sources, and C++ member-expression argument bases.
  Refreshed delta reports now have no `UNRS::` occurrences in `testdata-*-indexer-resolved.edges.json`.
- 2026-07-20: Added a resolved-edge quality budget test. Multi-language and Go delta tests now fail on any `UNRS::`
  endpoint and cap `text_matched` / `speculative` origins by language-specific budgets from the current quality risk
  report.
- 2026-07-20: Added testdata edge report DTOs so parser/resolved/semantic/added edge artifacts include `confidence`,
  despite `basetypes.Edge` intentionally hiding the field from normal JSON. Refreshed resolved reports now expose
  `confidence` on all 1024 edges.
- 2026-07-20: Split report confidence into raw and derived display fields so raw zero values can be inspected without
  being misread as zero trust.
- 2026-07-20: Added per-language quality summary artifacts (`testdata-*-indexer-quality.json`). Each summary records
  origin/tier distribution, origin score buckets, raw confidence zero counts, origin score zero counts, and weak-origin
  samples for budget reduction work.
- 2026-07-20: Reclassified function-value callback references from `speculative` to `ast_inferred` in parser
  `langutils.EmitFnValueCandidates`. The edge still keeps `via=callback_candidate`, but testdata-indexer no longer
  treats Go `http.HandleFunc("/exec", execHandler)` as weak speculative dispatch; Go speculative budget is now zero.
- 2026-07-20: Resolved Go `http.ResponseWriter.Write` receiver calls as structured stdlib method targets. Parser now
  preserves qualified parameter receiver types for Go, and resolver/external-call synthesis preserves `SourceStd`
  receiver-method ToNodes instead of downgrading them to `text_matched`; Go `text_matched` budget is now zero.
- 2026-07-20: Resolved Java/C++ inherited bare method calls in `InterfaceImpl.run`. Resolver now promotes text-matched
  concrete calls when implicit receiver ownership proves the target through the extends chain, and callsite `arg_of`/
  `returns_to` edges inherit the resolved call origin. Java import-style `extends` targets now contribute parent type
  names, C++ simple type normalization handles `::`, and the C++ parser extracts qualified base classes such as
  `common::VulnChild`. Java and C++ `text_matched` budgets are now zero.
- 2026-07-20: Resolved the remaining Rust `self.child` field-read weak edge in `cmd_exec/interface_impl.rs`. Rust parser
  deferred field reads/writes now use `basetypes.MakeEdge` for concrete field nodes, so resolved field accesses carry
  `origin=ast_resolved` instead of falling back to origin-derived `text_matched`; unresolved field placeholders still
  use structured `ToNode` with `origin=ast_inferred`.
- Added a hardcoded Rust parser regression for `self.child.parent.exec(cmd)` to assert `run -> InterfaceImpl.child` is a
  resolved `reads` edge with `receiver_type=InterfaceImpl`. JS, TypeScript, and Rust `text_matched` budgets are now all
  zero.
- 2026-07-20: Adjusted quality report semantics so trust is judged by `Origin/Tier`, not derived confidence. Test
  reports now expose raw `confidence` / `confidence_raw` separately from display-only `origin_score`, and the quality
  budget no longer treats raw confidence zero as a defect.
- 2026-07-20: Added an A4 quality gate that rejects `contains -> external module`. `contains` is reserved for
  file-to-declaration/import-node containment, while module linkage must use import/dependency edges.
- 2026-07-20: Extended `PackageIndex` coverage for A1 with Kotlin `package`, PHP `namespace`, and Rust file/module path
  indexing. Rust has no file-level package declaration, so ordinary `.rs` files are indexed by inferred module path
  while `lib.rs`/`main.rs`/`mod.rs` use the containing directory. `Resolve` now normalizes PHP `\`, Rust `::`, slash
  paths, and leading `crate/self/super` prefixes for package lookup only.
- 2026-07-20: Added F3 candidate metadata for ambiguous resolver fallbacks. Low-confidence text fallback edges now
  retain sorted `candidate_ids`, `candidate_count`, `candidate_source`, and `resolver_reason=ambiguous_fallback` when
  more than one viable target exists. Precise AST-resolved branches are intentionally not annotated as ambiguous.
- 2026-07-20: Added F4 query-side edge filtering in `graph/edgequery`. `MinConfidence` intentionally uses
  `basetypes.EdgeTierScore(edge.Origin, edge.Kind)` rather than raw `Edge.Confidence`, because trust decisions are based
  on Origin/Tier. `OnlyPrecise` keeps LSP/AST tier edges, and speculative edges are hidden by default unless
  `IncludeSpeculative` is set.
- 2026-07-20: Extended A1 `PackageIndex` coverage to C#. The scanner now extracts both file-scoped
  `namespace App.Services;` and block-scoped `namespace App.Services {` declarations, and package lookup normalizes
  `using App.Services` before matching. C/C++ include path indexing remains a separate task because it is path/header
  based rather than namespace based.
- 2026-07-20: Fixed A5 by replacing module import longest-prefix linear scans with a module path matcher. The matcher
  stores dependency module paths in a map and checks `importPath` by walking parent path segments from longest to
  shortest, preserving longest-prefix semantics without scanning every candidate for every import.
- 2026-07-20: Implemented the remaining non-A6 optimization items for the current pass. `PackageIndex` now indexes C/C++
  include-style package paths for `.c/.h/.cc/.hh/.cpp/.hpp/.cxx/.hxx` and normalizes extension-stripped include
  candidates.
- 2026-07-20: Extended F3 candidate metadata to `importlink` ambiguous file fallbacks. Ambiguous import directory and
  last-directory-component matches now record `candidate_count`, `candidate_ids`, `candidate_source`, and
  `resolver_reason=ambiguous_fallback`.
- 2026-07-20: Connected F4 query filtering to `cmd/codeindex` JSON output with `--min-confidence`,
  `--include-speculative`, `--only-precise`, `--origin`, and `--tier`. The confidence filter remains display/query-side
  only and derives trust from Origin/Tier, not raw `Edge.Confidence`.
- 2026-07-20: Added a speculative metadata quality gate. Any `origin=speculative` edge in testdata-indexer output must
  include `speculative=true` and a non-empty `resolver_reason`, so dynamic fallback edges remain explainable.
- 2026-07-20: Added an A2/F1 regression gate for external fallback ordering. A C/C++ include that can resolve to a local
  header file is resolved by `ResolveFileImports` and must not be overwritten by `ResolveExternalImports`.
- 2026-07-20: External marking is intentionally based on structured `Node.Source` / `Edge.Source` values such as
  `SourceDep`, `SourceStd`, `SourceRpc`, and `SourceMiss`, checked through `basetypes.IsExternalSource`. `MetaSource` is
  retained as metadata on synthetic nodes, but quality gates should not rely on a single `source` meta key.

## 2026-08-27: Quality aggregation and query evidence contract

- Added bounded index quality aggregation by file, stage, language, diagnostic code, truncation, and unsupported
  construct.
- Query states now describe target shape only: `resolved` for real persisted targets, `candidate` for transient
  candidate projections, and `unresolved` for persisted UNRS targets.
- Empty state and Origin selectors do not filter results. Candidate expansion is capability-controlled and does not
  rewrite the requested state set.
- Removed MinConfidence and IncludeSpeculative filtering; callers select evidence sources through the Origin allowlist.
  OriginScore remains output and ordering metadata.
- `only_precise` maps to resolved targets plus the authoritative Origin allowlist instead of maintaining separate
  confidence logic.
