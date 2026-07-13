# codeindex/enhance 功能包建议接入文档

## 总览

| 包 | 状态 | 接入位置 | 优先级 |
|---|---|---|---|
| `boundary` | 已有旧版，需升级 | 替换 `gortex-0.57.0/internal/graph/epistemic_boundary.go` | P1 |
| `concurrency` | **全新** | `runPostParsePasses()` 中新增阶段 | **P0** |
| `entrypoints` | 已存在，完全重复 | 与 `gortex-0.57.0/internal/entrypoints/` 相同，无需接入 | 跳过 |
| `modules` | **全新**（部分已有简化版） | `runPostParsePasses()` 中新增阶段 | **P0** |
| `tsalias` | 已接入 | 已被 `tsaliasutil` 依赖 | 跳过 |
| `tsaliasutil` | 已接入 | `codeindex/indexer/indexer.go` 已有 `tsalias *tsaliasutil.Resolver` | 跳过 |
| `zeroedge` | 已有旧版，基本一致 | 替换/对齐 `gortex-0.57.0/internal/graph/extraction_gap.go` | P2 |

---

## 逐包分析

### 1. `boundary` — 认知边界

**当前状态**：`gortex-0.57.0/internal/graph/epistemic_boundary.go` 已实现完全相同的功能（`EpistemicBoundary`、`BoundaryReason`、`CallerBoundaries`、`CalleeBoundaries`、`LowerBoundCaveat`、`ClassifyDroppedTarget`）。

**enhance 版本的改进**：
- `ClassifyDroppedTarget` 新增了对 `basetypes.IsExternalSource(targetID)` 的优先检查，解决了 stdlib 节点同时带有 `UNRS::` 前缀和 `Source:std` 时被误判为 `BoundaryDynamicDispatch` 的问题（应归类为 `BoundaryStub`）

**建议接入方式**：
- 直接用 `enhance/boundary` 替换现有 `gortex-0.57.0/internal/graph/epistemic_boundary.go` 中的核心逻辑
- 或者将 enhance 包作为升级源，把 `IsExternalSource` 优先级检查 cherry-pick 到现有代码
- `impact.go:153` 调用 `graph.CallerBoundaries()` 和 `graph.LowerBoundCaveat()` 无需改动

---

### 2. `concurrency` — 并发安全注解 🆕

**当前状态**：gortex 中无此功能。全新的增强层能力。

**功能**：
- `ClassifyConcurrency(r graph_store.Reader, nodeID string)` — 分析单个节点的并发特征
- `SyncGuarded`：方法接收者类型是否持有锁字段（Go sync.Mutex、Rust Mutex、Java ReentrantLock 等）
- `CrossConcurrent`：节点是否通过 `EdgeSpawns` 被异步拉起（goroutine、async、promise、worker_pool）

**建议接入位置**：`codeindex/indexer/indexer.go` 的 `runPostParsePasses()` 方法中，在 `InferImplements()` / `InferOverrides()` 之后新增一个阶段：

```go
// Stage 4.x: Concurrency annotation
idx.annotateConcurrency()
```

实现方式：遍历图中所有 `KindMethod` / `KindClosure` 节点，调用 `concurrency.ClassifyConcurrency()`，将返回的 `ConcurrencyAnnotation` 写入 `Node.Meta["concurrency"]`。

**价值**：服务于调用链分析、变更风险评估、并发安全检测等上层能力。

---

### 3. `entrypoints` — 框架入口点

**当前状态**：`gortex-0.57.0/internal/entrypoints/entrypoints.go` 已有完全相同的实现（`detectAlembic`、`detectNextJS`、`detectASPNet`、`detectJava`），功能一致。

**结论**：无需额外接入，两个包代码实质重复。如果 `enhance/entrypoints` 有改进版本，可以考虑统一到一个包。

---

### 4. `modules` — 依赖清单解析 🆕

**当前状态**：gortex 中有 `codeindex/contracts2/gomod/gomod.go` 的简化版（基于契约提取），但缺少完整的依赖图构建能力。

**enhance/modules 的完整能力**：
- `ParseGoMod` / `ParsePackageJSON` / `ParsePackageLockJSON` / `ParsePomXML` 等解析器
- `BuildGraphArtifacts` — 生成 `KindModule` 节点 + `EdgeDependsOnModule` 边
- `LinkImports` / `LinkImportsIn` — 将 import 节点与模块节点关联（最长前缀匹配）
- `DetectWorkspace` / `ResolveWorkspaceMembers` / `BuildWorkspaceArtifacts` — 工作区检测（npm/pnpm/Cargo）

**建议接入位置**：`codeindex/indexer/indexer.go` 的 `runPostParsePasses()` 中新增阶段：

```go
// Stage 4.x: Dependency module scanning
idx.scanDependencyManifests()
```

实现方式：
1. 遍历仓库根目录，检测 `go.mod`、`package.json`、`pom.xml`、`Cargo.toml`、`pnpm-workspace.yaml` 等文件
2. 调用对应 `Parse*` 函数解析 `[]Spec`
3. 调用 `BuildGraphArtifacts()` 生成模块节点和依赖边，写入 graph
4. 调用 `LinkImports()` 将图中 import 节点与模块节点关联
5. 调用 `DetectWorkspace()` + `ResolveWorkspaceMembers()` → `BuildWorkspaceArtifacts()` 处理工作区

**价值**：支持"查询仓库所有外部依赖"和"反向追溯 lodash@4 被哪些文件引用"等查询。

---

### 5. `tsalias` — TypeScript 路径别名解析

**当前状态**：已接入。`codeindex/enhance/tsaliasutil/resolver.go` 直接 `import "github.com/winezer0/codeindex/enhance/tsalias"` 使用。

---

### 6. `tsaliasutil` — TS 别名解析器封装

**当前状态**：已接入。`codeindex/indexer/indexer.go:48` 有 `tsalias *tsaliasutil.Resolver` 字段，`New()` 中初始化，`runPostParsePasses()` 中调用 `idx.resolveTypeScriptAliases()`。

---

### 7. `zeroedge` — 空边分类

**当前状态**：`gortex-0.57.0/internal/graph/extraction_gap.go` 已有完全相同的实现（`ZeroEdgeClass`、`ClassifyZeroEdge`、`CaveatForZeroEdge`）。

**enhance 版本的差异**：逻辑实质一致，enhance 版多了 `UsageInboundEdgeKinds()` 公开函数（供节点度数聚合器等上层使用）。

**建议**：如果只需要 `UsageInboundEdgeKinds()`，可以 cherry-pick 该函数到现有 `graph/extraction_gap.go`。无需整体替换。

---

## 接入优先级建议

| 优先级 | 包 | 理由 |
|---|---|---|
| **P0** | `concurrency` | 全新能力，零冲突，接入点明确（`runPostParsePasses`），变更风险低 |
| **P0** | `modules` | 全新能力，补充依赖图谱，接入点明确（`runPostParsePasses`），价值大 |
| **P1** | `boundary` | 修复 stdlib 节点误判问题，需对齐 API 后替换 |
| **P2** | `zeroedge` | 仅多一个公开函数，按需 cherry-pick |
| **跳过** | `entrypoints` / `tsalias` / `tsaliasutil` | 已接入或完全重复 |
