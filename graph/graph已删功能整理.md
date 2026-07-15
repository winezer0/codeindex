# graph 包可移除功能整理（最终版）

> 基于 `codeindex/` 全项目（排除 `graph/` 自引用和 `_test.go`）的调用链深度分析。
> "无外部调用" = 核心管线（indexer3/resolver3/contracts3）无任何调用。

---

## 目录

- [一、整组 Enrichment 增强数据子系统（14个文件）](#一整组-enrichment-增强数据子系统14个文件)
- [二、全文搜索 FTS 子系统（5-7个文件）](#二全文搜索-fts-子系统5-7个文件)
- [三、专用分析功能（5组）](#三专用分析功能5组)
- [四、可选后端接口（3组）](#四可选后端接口3组)
- [五、Store 接口中无外部调用的方法（16个）](#五store-接口中无外部调用的方法16个)
- [六、已确认有外部调用的方法（纠正清单）](#六已确认有外部调用的方法纠正清单)
- [七、移除建议汇总](#七移除建议汇总)
- [附录：storetest 测试覆盖 vs 生产使用对照表](#附录storetest-测试覆盖-vs-生产使用对照表)

---

## 一、整组 Enrichment 增强数据子系统（14个文件）

### 涉及接口（`graph_store/iface_must.go` — 整文件，仅含这些接口）

| 接口对 | 写入 | 读取 | 删除 |
|--------|------|------|------|
| `CloneShingleWriter/Reader` | `BulkSetCloneShingles` | `LoadCloneShingles` | `DeleteCloneShingles` |
| `ChurnEnrichmentWriter/Reader` | `BulkSetChurn` | `ChurnRows` | `DeleteChurn` |
| `CoverageEnrichmentWriter/Reader` | `BulkSetCoverage` | `CoverageRows` | `DeleteCoverage` |
| `ReleaseEnrichmentWriter/Reader` | `BulkSetReleases` | `ReleaseRows` | `DeleteReleases` |
| `BlameEnrichmentWriter/Reader` | `BulkSetBlame` | `BlameRows` | `DeleteBlame` |
| `ConstantValueWriter/Reader` | `BulkSetConstantValues` | `ConstantValuesByNodeIDs` | `DeleteConstantValuesByFiles` |

### 涉及结构体（`graph_store/types.go`）

`ChurnEnrichment`, `CoverageEnrichment`, `ReleaseEnrichment`, `BlameEnrichment`, `ConstantValueRow`

### 涉及文件清单（14个）

| 文件 | 内容 |
|------|------|
| `graph_store/iface_must.go` | 12个接口定义（**整文件仅含这些**） |
| `graph_memory/types.go` 字段 | `cloneShingles`, `churnEnrich`, `coverageEnrich`, `releaseEnrich`, `blameEnrich`, `constValues` + 6个对应 mutex |
| `graph_memory/graph_methods_clone_shingles.go` | ⭐ 内存实现 |
| `graph_memory/graph_methods_churn.go` | ⭐ 内存实现 |
| `graph_memory/graph_methods_coverage.go` | ⭐ 内存实现 |
| `graph_memory/graph_methods_release.go` | ⭐ 内存实现 |
| `graph_memory/graph_methods_blame.go` | ⭐ 内存实现 |
| `graph_memory/graph_methods_const.go` | ⭐ 内存实现 |
| `graph_sqlite/store_clone_shingles.go` | ⭐ SQLite 实现 |
| `graph_sqlite/store_churn_enrichment.go` | ⭐ SQLite 实现 |
| `graph_sqlite/store_coverage_enrichment.go` | ⭐ SQLite 实现 |
| `graph_sqlite/store_release_enrichment.go` | ⭐ SQLite 实现 |
| `graph_sqlite/store_blame_enrichment.go` | ⭐ SQLite 实现 |
| `graph_sqlite/store_constvalues.go` | ⭐ SQLite 实现 |
| `graph_sqlite/store_constvalues_test.go` | 测试 |
| `graph_sqlite/schema.go` 中相关表 | `clone_shingles`, `churn_enrichment`, `coverage_enrichment`, `release_enrichment`, `blame_enrichment`, `const_values` 表 |

### 调用链证据

```
grep 搜索 codeindex/（排除 graph/ 自引用）：
BulkSetCloneShingles()   → 无
DeleteCloneShingles()    → 无
LoadCloneShingles()      → 无
BulkSetChurn()           → 无
DeleteChurn()            → 无
ChurnRows()              → 无
BulkSetCoverage()        → 无
DeleteCoverage()         → 无
CoverageRows()           → 无
BulkSetReleases()        → 无
DeleteReleases()         → 无
ReleaseRows()            → 无
BulkSetBlame()           → 无
DeleteBlame()            → 无
BlameRows()              → 无
BulkSetConstantValues()  → 无
DeleteConstantValuesByFiles() → 无
ConstantValuesByNodeIDs()     → 无
```

**结论**：属于"预先设计但尚未接入管线"的功能。**可整组安全移除。**

---

## 二、全文搜索 FTS 子系统（5-7个文件）

### 涉及接口/类型（`graph_store/iface_optional.go`）

- `SymbolSearcher`: `UpsertSymbolFTS`, `BulkUpsertSymbolFTS`, `BuildSymbolIndex`, `SearchSymbols`
- `SymbolBundleSearcher`: `SearchSymbolBundles`
- `SymbolHit`, `SymbolFTSItem`, `SymbolBundle` 结构体

### 涉及文件

| 文件 | 内容 |
|------|------|
| `graph_sqlite/store_fts.go` | ⭐ SQLite FTS5 实现（~400行） |
| `graph_sqlite/bundle_cache.go` | ⭐ 搜索 bundle 内容哈希缓存 |
| `graph_sqlite/bundle_cache_test.go` | 测试 |
| `graph_sqlite/schema.go` | `symbol_fts` FTS5 虚拟表定义 |
| `graph_store/iface_optional.go` | 接口定义 |

### 调用链证据

```
SearchSymbols()        → 仅 store_fts.go 内部 + others/query/engine.go:68 (实验性工具)
SearchSymbolBundles()  → 仅 store_fts.go 内部
BulkUpsertSymbolFTS()  → 无
BuildSymbolIndex()     → 无
UpsertSymbolFTS()      → 无
```

**结论**：`indexer3` 管线从未写入 FTS 索引。`others/query/` 是实验性独立工具，非核心管线。**可整组移除。**

---

## 三、专用分析功能（5组）

### 3.1 DeadCodeCandidates — 死代码候选检测

| 文件 | 行数 | 内容 |
|------|------|------|
| `graph_memory/graph_methods_deadcode.go` | 54 | 内存实现 |
| `graph_sqlite/store_analysis.go:56-94` | 39 | SQLite `NOT EXISTS` 实现 |
| `graph_store/iface_optional.go:456-466` | 11 | `DeadCodeCandidator` 接口 |

**深度追踪**：`others/query/engine.go` 通过类型断言探测 `DeadCodeCandidator` 接口（`ok` 检查），但**从未调用 `DeadCodeCandidates()` 方法**。

多个模块有同名 `Candidates` 函数（`resolver3/crossrepo/cache.go` 的候选缓存、`dataflow.go` 的 `ResolveCandidates`），**均与 `DeadCodeCandidates` 无关。**

**结论：无外部生产调用。**

---

### 3.2 ThrowerErrorSurface — 异常抛出表面分析

| 文件 | 内容 |
|------|------|
| `graph_memory/graph_methods_thrower.go` | 内存实现：遍历 `EdgeThrows` + `EdgeEmits` 边 |
| `graph_sqlite/store_analysis.go` | SQLite 实现 |
| `graph_store/iface_optional.go` | `ThrowerErrorSurfacer` 接口 + `ThrowerErrorRow` 结构体 |

**结论：无外部生产调用。**

---

### 3.3 ExtractCandidatesScanner — 提取候选节点扫描

| 文件 | 内容 |
|------|------|
| `graph_memory/graph_methods_extract_candidate.go` | 内存实现 |
| `graph_sqlite/store_analysis.go` | SQLite 实现 |
| `graph_store/iface_optional.go` | `ExtractCandidatesScanner` 接口 |

**结论：无外部生产调用。**

---

### 3.4 CrossRepoCandidateSearcher — 跨仓库候选搜索

| 文件 | 内容 |
|------|------|
| `graph_memory/graph_methods_cross.go` | 内存实现 |
| `graph_sqlite/store_aggregators.go` | SQLite 实现 |
| `graph_store/iface_optional.go` | `CrossRepoCandidateSearcher` 接口 + `CrossRepoCandidateRow` 结构体 |

**结论**：当前跨仓库解析（`resolver3/crossrepo/`）使用自己的 `scopeCache` 机制，未调用此接口。**无外部生产调用。**

---

### 3.5 ExternalCallCandidateSearcher — 外部调用候选搜索

| 文件 | 内容 |
|------|------|
| `graph_sqlite/store_aggregators.go` | SQLite 实现 |
| `graph_sqlite/store.go` | `externalCallTargetPredicate` 部分索引 |
| `graph_sqlite/external_call_candidates_test.go` | 测试 |
| `graph_store/iface_optional.go` | `ExternalCallCandidateSearcher` 接口 |

**结论：无外部生产调用。**

---

## 四、可选后端接口（3组）

### 4.1 FileSubGraphReader / FileSubGraphCountReader

| 文件 | 内容 |
|------|------|
| `graph_memory/graph_methods_file_graph.go` | 内存实现：`GetFileSubGraph` + `GetFileSubGraphCounts` |
| `graph_sqlite/store_traversal.go` | SQLite 实现 |
| `graph_sqlite/store_aggregators.go` | SQLite `GetFileSubGraphCounts` |
| `graph_store/iface_optional.go:1158-1205` | 接口定义 |

**结论：仅 graph 内部引用。无外部生产调用。**

### 4.2 NodeDegreeByKinds

- 定义于 `iface_optional.go:1207-1233`，**无实现**，仅接口声明。
- **无外部调用。**

### 4.3 FrontierBFS / FrontierHop

- `iface_optional.go:1165-1180` 定义，`graph_sqlite/store_traversal.go` 实现。
- **无外部调用。**

---

## 五、Store 接口中无外部调用的方法（17个）

以下方法在 `Store` 接口（`iface_store.go`）或 `Reader` 接口（`iface_reader.go`）中定义且已实现，但**核心管线无任何外部调用**：

| 方法 | 定义位置 | 备注 |
|------|---------|------|
| `GetNodesByQualNames` | `Store` | 批量 GetNodeByQualName |
| `FindNodesByNameInRepo` | `Store` | 仓库限定 FindNodesByName |
| `FindNodesByNames` | `Store` | 批量 FindNodesByName |
| `FindNodesByNameContaining` | `Store` / `Reader` | ⚠ 仅 others/query/engine.go 调用（实验性工具） |
| `GetInEdgesByNodeIDs` | `Store` / `Reader` | 批量 GetInEdges |
| `GetOutEdgesByNodeIDs` | `Store` / `Reader` | 批量 GetOutEdges |
| `Stats` | `Store` / `Reader` | 全图统计 |
| `RepoStats` | `Store` / `Reader` | 按仓库统计 |
| `RepoPrefixes` | `Store` | 仓库前缀列表 |
| `EdgeIdentityRevisions` | `Store` / `Reader` | 边溯源版本号 |
| `VerifyEdgeIdentities` | `Store` | 边一致性校验 |
| `RepoMemoryEstimate` | `Store` | 仓库内存估算 |
| `AllRepoMemoryEstimates` | `Store` | 全仓库内存估算 |
| `SetEdgeProvenanceBatch` | `Store` | 批量边溯源更新 |
| `EvictFile` | `Store` | 按文件驱逐 |
| `SetEdgeProvenance` | `Store` | 单条边溯源更新（仅 `references/` 旧版代码调用） |
| `EdgesWithUnresolvedTarget` | `Store` | ⚠ `resolver3` 使用 `AllEdges` + 字符串 `HasPrefix` 代替 |

### 非接口无外部调用的方法

| 方法 | 文件 | 备注 |
|------|------|------|
| `NodeDegreeCounts` | `graph_methods_node.go` | 节点度数统计 |
| `DrainNodes` / `DrainEdges` | `graph_methods_edges.go` | ⚠ 但 `indexer3/shadow.go` 在影子 Graph 上调用了它们（不是 Store 接口） |

---

## 六、已确认有外部调用的方法（纠正清单）

以下方法被我**误标**为未使用，深度追踪确认确实被核心管线使用：

| 方法 | 调用位置 | 用途 |
|------|----------|------|
| `GetNode` | `resolver3/passes/*`, `indexer3/phase3_passes.go:82`, `indexer3/dataflow.go`, `contracts3/matching/wrapper/wrapper.go:170` | 节点查询 |
| `GetInEdges` | `resolver3/passes/*`, `indexer3/dataflow.go:164`, `wrapper/wrapper.go:169` | 入边查询 |
| `GetOutEdges` | `resolver3/passes/*`, `indexer3/dataflow.go:107` | 出边查询 |
| `FindNodesByName` | `resolver3/*`（cache/resolve/imports/passes）, `others/query/engine.go` | 名称查节点 |
| `AllNodes` | `resolver3/resolve.go:57` | 构建解析上下文 |
| `AllEdges` | `resolver3/resolve.go:320,345` | 边解析遍历 |
| `AddBatch` | `indexer3/phase1.go:117`, `indexer3/shadow.go:189,195` | 批量写入 |
| `AddNode` | `indexer3/phase0.go`, `resolver3/passes/builtins*.go`, `tsalias_resolve.go` | 添加节点 |
| `AddEdge` | `indexer3/*`, `resolver3/passes/*` | 添加边 |
| `ReindexEdge` | `indexer3/tsalias_resolve.go:87` | 边重索引 |
| `ReindexEdges` | `resolver3/resolve.go:332,361` | 批量边重索引 |
| `RemoveEdge` | `indexer3/dataflow.go:73,98` | 数据流边重写 |
| `ReindexEdge` | `resolver3/crossrepo/resolve.go:121`, `passes/builtins_lang.go:100` | 单条边重索引 |
| `EvictRepo` | `indexer3/shadow.go:75` | 影子交换驱逐 |
| `NodeCount` / `EdgeCount` | `indexer3/shadow.go:74,130,131` | 统计 |
| `ResolveMutex` | `resolver3/resolver.go:23` | 解析锁 |
| `GetRepoNodes` | `indexer3/phase0.go:100`, `phase3_passes.go:54,116` | 仓库节点查询 |
| `GetRepoEdges` | `indexer3/phase3_passes.go:74` | 契约阶段全量边 |
| `GetNodeByQualName` | `resolver3/crossrepo/cache.go:40`, `others/query/engine.go:168` | 限定名查节点 |
| `GetNodesByIDs` | `resolver3/passes/rebind_receivers.go:55` | 批量ID查节点 |
| `GetFileNodes` | `resolver3/passes/file_edges.go:21` | 文件内节点查询 |
| `EdgesByKind` | `resolver3/passes/*`, `indexer3/dataflow.go:34,37` | 按边类型迭代 |
| `NodesByKind` | `resolver3/resolve.go:69,78`, `resolver3/passes/*` | 按节点类型迭代 |

---

## 七、移除建议汇总

### 第一优先级（整组独立模块，可整组删除）

| 模块 | 影响文件数 | 备注 |
|------|-----------|------|
| **Enrichment 子系统** | 16 文件 | `iface_must.go` 整文件可删；`types.go` 中删 5 结构体；`graph_memory/types.go` 删 6 字段+6mutex |
| **FTS 子系统** | 5-7 文件 | `store_fts.go`, `bundle_cache.go`, schema 中 `symbol_fts` 表 |

### 第二优先级（独立功能文件，可逐个删除）

| 文件 | 依赖 |
|------|------|
| `graph_methods_deadcode.go` | 独立 |
| `graph_methods_thrower.go` | 独立 |
| `graph_methods_extract_candidate.go` | 独立 |
| `graph_methods_cross.go` | 独立（CrossRepoCandidateEdges） |
| `graph_methods_file_graph.go` | 独立（FileSubGraph） |
| `graph_methods_degree.go` | 独立（NodeDegreeCounts） |
| `graph_methods_revisions.go` | 独立（EdgeIdentityRevisions） |

### 第三优先级（Store 接口裁剪）

从 `iface_store.go` + `iface_reader.go` 中删除这 16 个方法定义：
`GetNodesByQualNames`, `FindNodesByNameInRepo`, `FindNodesByNames`, `FindNodesByNameContaining`, `GetInEdgesByNodeIDs`, `GetOutEdgesByNodeIDs`, `Stats`, `RepoStats`, `RepoPrefixes`, `EdgeIdentityRevisions`, `VerifyEdgeIdentities`, `RepoMemoryEstimate`, `AllRepoMemoryEstimates`, `SetEdgeProvenanceBatch`, `SetEdgeProvenance`, `EvictFile`, `EdgesWithUnresolvedTarget`

同步删除：
- `graph_memory` 中对应的 16 个方法实现
- `graph_sqlite/store.go`/`store_lookups.go`/`store_traversal.go` 中对应的实现和预编译语句
- `storetest/storetest.go` 中对应的测试用例

---

## 附录：storetest 测试覆盖 vs 生产使用对照表

`storetest/storetest.go` 对 `graph_store.Store` 接口做契约测试（conformance test），包含所有接口方法的通用测试用例。

以下方法**仅在 storetest 中有测试引用，无外部生产代码调用**：

| 方法 | storetest 测试 | 核心管线调用 |
|------|:------------:|:----------:|
| `GetNodesByQualNames` | ✅ | ❌ |
| `FindNodesByNameInRepo` | ✅ | ❌ |
| `FindNodesByNames` | ✅ | ❌ |
| `GetInEdgesByNodeIDs` | ✅ | ❌ |
| `GetOutEdgesByNodeIDs` | ✅ | ❌ |
| `Stats` | ✅ | ❌ |
| `RepoStats` | ✅ | ❌ |
| `RepoPrefixes` | ✅ | ❌ |
| `EdgeIdentityRevisions` | ✅ | ❌ |
| `VerifyEdgeIdentities` | ✅ | ❌ |
| `RepoMemoryEstimate` | ✅ | ❌ |
| `AllRepoMemoryEstimates` | ✅ | ❌ |
| `SetEdgeProvenanceBatch` | ✅ | ❌ |
| `EvictFile` | ✅ | ❌ |
| `DeadCodeCandidates` | ✅ | ❌ |
| `ThrowerErrorSurface` | ✅ | ❌ |
| `ExtractCandidates` | ✅ | ❌ |
| `CrossRepoCandidateEdges` | ✅ | ❌ |
| `StructuralParentEdges` | ✅ | ❌ |
| `EdgesWithUnresolvedTarget` | ✅ | ❌ |
| `FindNodesByNameContaining` | ✅ | ❌（⚠ 仅 `others/query/engine.go` 实验性工具） |

---

### 编写说明

- "外部调用"指 `codeindex/` 下 `graph/` 包自身**之外**的生产代码（非 `_test.go`）调用。
- `others/query/` 是实验性独立工具，不在核心管线中（`indexer3` → `resolver3` → `contracts3`）。
- `storetest/storetest.go` 是契约测试辅助函数，不计入"生产调用"。