# Indexer 执行流程

> 描述 `internal/indexer` 包当前的运行流程：从仓库遍历到图持久化的完整链路，以及 parser / resolver / semantic 三层的实际职责边界与调用顺序。本文档是对现有实现的客观记录，不包含改造建议。

---

## 1. 总览

Indexer 的主入口是 [`Indexer.IndexCtx`](file:///internal/indexer/indexer.go#L138-L177)，它按 **5 个 Stage** 顺序执行，全部写入同一个 `graph_store.Store`：

```
Stage 1  walkRepo              递归遍历仓库，收集可索引文件
Stage 2  maybeShadowSwap       冷启动影子图交换（内存图加速）
Stage 3  parseFileBatch        并发解析文件，AST → 节点/边进图
Stage 4  runPostParsePasses    解析后处理：resolver + semantic
Stage 5  drainShadow           影子图回写磁盘（冷启动收尾）
```

**三层实际顺序是 `parser → resolver → semantic`**（不是 parser → semantic → resolver）。Stage 3 是 parser，Stage 4 内部按 `LSP能力注入 → resolver → 数据流物化 → implements/overrides推导 → TS别名解析 → semantic增强` 顺序执行。resolver 与 semantic 存在单向耦合：resolver 运行前向 semantic 借 LSP 查询能力，semantic 的 `EnrichAll` 在 resolver 全部跑完后才执行。

---

## 2. 初始化：`New`

[`New`](file:///internal/indexer/indexer.go#L70-L133) 构造 Indexer 实例，完成以下初始化：

| 字段 | 作用 | 代码位置 |
|---|---|---|
| `graph` | 图存储后端（SQLite/内存） | [indexer.go:81](file:///internal/indexer/indexer.go#L81) |
| `registry` | tree-sitter 解析器注册表（`tsmgr.Registry`） | [indexer.go:82](file:///internal/indexer/indexer.go#L82) |
| `transforms` | 解析前字节变换管道 | [indexer.go:91](file:///internal/indexer/indexer.go#L91) |
| `excludeMatcher` | 全局排除规则 matcher（lazy） | [indexer.go:94-98](file:///internal/indexer/indexer.go#L94-L98) |
| `parsePool` / `parseQuar` | 崩溃隔离子进程池（可选） | [indexer.go:101-112](file:///internal/indexer/indexer.go#L101-L112) |
| `semanticMgr` | 语义增强管理器（注册 tstypes/goanalysis/scip/lsp） | [indexer.go:117-118](file:///internal/indexer/indexer.go#L117-L118) |
| `tsalias` | TypeScript 路径别名解析器 | [indexer.go:121](file:///internal/indexer/indexer.go#L121) |
| `contractRegistry` | HTTP/gRPC 契约注册表（可选） | [indexer.go:124-130](file:///internal/indexer/indexer.go#L124-L130) |

`semanticMgr` 采用**两阶段初始化**：阶段 1（`New` 时）注册内置 Provider；阶段 2（`IndexCtx` 时）按 workspaceRoot 挂载 LSP Router。

---

## 3. Stage 1：仓库遍历 `walkRepo`

[`walkRepo`](file:///internal/indexer/walk.go#L35-L95) 递归遍历 `absRoot`，单线程执行一次：

1. **初始化排除规则**（`sync.Once`）：
   - `excludeMatcher`：`Builtin` + `ExcludePatterns` 合并（[walk.go:39-44](file:///internal/indexer/walk.go#L39-L44)）
   - `dirIgnoreMatcher`：层级 `.gortexignore` 文件（[walk.go:47-49](file:///internal/indexer/walk.go#L47-L49)）

2. **遍历决策**（`filepath.WalkDir` 回调）：
   - 目录：`shouldPruneDir` 命中则 `SkipDir`（[walk.go:59-61](file:///internal/indexer/walk.go#L59-L61)）
   - 文件：`effectiveLanguage` 检测语言，不支持则跳过（[walk.go:64-67](file:///internal/indexer/walk.go#L64-L67)）
   - 排除：`shouldExclude` 命中则跳过（[walk.go:68-70](file:///internal/indexer/walk.go#L68-L70)）
   - 大文件：超过 `MaxFileSize` 记入 `skippedLarge`，不计入 `files`（[walk.go:76-85](file:///internal/indexer/walk.go#L76-L85)）

3. **产出**：`walkResult{files, skippedLarge, skippedBytes}`，每个 `walkedFile` 含 `path/lang/size/mtimeNano`。

---

## 4. Stage 2：影子图交换 `maybeShadowSwap`

[`maybeShadowSwap`](file:///internal/indexer/shadow.go#L54-L102) 在冷启动时将 `idx.graph` 临时替换为纯内存图，让后续解析/解析器操作在内存中执行（纳秒级延迟），结束时再 BulkLoad 回磁盘。

**触发条件（三者同时满足）**（[shadow.go:55-57](file:///internal/indexer/shadow.go#L55-L57)）：
1. 磁盘存储实现 `BulkLoader` 接口
2. 这是该 Indexer 实例的第一次全量索引（`indexCount==0`）
3. 文件数 ≤ `shadowMaxFileCount()`（默认 500,000，可由 `GORTEX_SHADOW_MAX_FILES` 覆盖）

**交换动作**：
- 热重启安全：若图非空，先 `EvictRepo` 驱逐旧数据（[shadow.go:74-80](file:///internal/indexer/shadow.go#L74-L80)）
- `idx.graph = shadow`（内存图）（[shadow.go:87](file:///internal/indexer/shadow.go#L87)）
- `idx.resolver.SetGraph(shadow)` 同步切换 resolver 的图指针（[shadow.go:90-92](file:///internal/indexer/shadow.go#L90-L92)）

**失败回滚**：[`restoreShadow`](file:///internal/indexer/shadow.go#L106-L115) 在 `IndexCtx` 出错时恢复 `idx.graph` 到磁盘存储，不执行 BulkLoad（`defer` 调用，[indexer.go:154](file:///internal/indexer/indexer.go#L154)）。

---

## 5. Stage 3：并发解析 `parseFileBatch` → `parseSingleFile`

### 5.1 并发模型

[`parseFileBatch`](file:///internal/indexer/indexer.go#L180-L219) 按 worker 分片：
- `MaxWorkers` 默认 4（[config.go:87](file:///internal/indexer/config.go#L87)），0 则用 1 worker
- 文件按 `chunkSize` 均分给各 worker goroutine（[indexer.go:198-217](file:///internal/indexer/indexer.go#L198-L217)）
- `workers <= 1` 走单线程路径（[indexer.go:189-195](file:///internal/indexer/indexer.go#L189-L195)）

### 5.2 单文件解析 `parseSingleFile`

[`parseSingleFile`](file:///internal/indexer/indexer.go#L223-L308) 是每个文件的处理链：

```
① ReadFile          读取文件字节
② transforms.run    解析前字节变换（BOM剥离/C#预处理空白化/外部命令）
③ effectiveLanguage 语言检测（扩展名 + 变换重归类）
④ parsePool or extractFile
   ├ CrashIsolation=true:  子进程解析（crashpool.Submit），崩溃/恐慌隔离
   └ CrashIsolation=false: 进程内解析（extractFile → registry.GetByLanguage → ext.Extract）
⑤ applyCoverageDomains  按配置过滤 Coverage 域节点/边
⑥ extractContracts      HTTP/gRPC 契约提取（EnableContracts 时）
⑦ applyRepoPrefix       多仓库前缀加到所有节点/边 ID
⑧ graph.AddBatch        批量写入图
```

**关键细节**：
- **变换管道**（[transform.go:43-60](file:///internal/indexer/transform.go#L43-L60)）：`prePass`（偏移保留，如 C# 预处理指令空白化）先于 `transforms`（偏移变化，如 BOM 剥离）运行
- **崩溃隔离**（[indexer.go:249-272](file:///internal/indexer/indexer.go#L249-L272)）：崩溃文件入 `Quarantine`，恐慌/出错入 `FailedFiles`
- **Coverage 过滤**（[coverage.go:19-46](file:///internal/indexer/coverage.go#L19-L46)）：`EnableFuncShape/TypeShape/Constants/Concurrency/PubSub` 为 false 时剥离对应节点/边（注意：todos/licenses/ownership 域已移除）
- **Extractor 接口**（[basetypes/extractor_iface.go](file:///internal/parser/basetypes/extractor_iface.go)）：`Extract(filePath, src) → ExtractionResult{Nodes, Edges, Tree, ConstValues}`，纯 AST 提取，不做跨文件语义解析

### 5.3 parser 层职责边界

parser 层（`internal/parser/languages`）**只做 AST → 节点/边提取**，跨文件引用一律发占位符：
- `unresolved::Name` / `unresolved::*.method` / `unresolved::extern::path::sym`（[unresolved.go](file:///internal/parser/basetypes/unresolved.go)）
- `stdlib::` / `builtin::` / `external_call::` / `module::`（[stub.go](file:///internal/parser/basetypes/stub.go)）

占位符由 Stage 4 的 resolver 绑定到真实节点。

---

## 6. Stage 4：解析后处理 `runPostParsePasses`

[`runPostParsePasses`](file:///internal/indexer/indexer.go#L321-L356) 是整个后处理的核心，按固定顺序执行 6 个步骤：

### 步骤 ①：LSP 能力注入

```
if EnableLSP && semanticMgr != nil:
    lspHelper := semanticMgr.BuildLSPHelper(rootPath, repoPrefix)
    resolver.SetLSPHelper(lspHelper)
```

[`BuildLSPHelper`](file:///internal/semantic/semmgr/manager.go#L378-L397) 从已注册的 LSP Provider 构造 `lspresolver.NewResolverHelper`，注入 resolver。**这是 resolver 与 semantic 的唯一耦合点**：resolver 运行前向 semantic 借 LSP 查询能力，而非消费 semantic 的产出数据。

### 步骤 ②：resolver 主解析 `ResolveAll`

[`resolver.ResolveAll`](file:///internal/resolver/resolver_all.go#L26-L302) 并发处理所有 `EdgesWithUnresolvedTarget()`，按 target 前缀分发：

| target 前缀 | 处理函数 | 作用 |
|---|---|---|
| `import::` | `resolveImport` | 导入路径解析 |
| `extern::` | `resolveExtern` | 外部调用归因（stdlib/dep 分类） |
| `*.` | `resolveMethodCall` | 方法调用接收者绑定 |
| 类型前缀 | `resolveTypeRef` | 类型引用绑定 |

resolver 还做：跨包守卫、Go 方法接收者重绑、裸名作用域绑定、泛型参数绑定、Go 内建归因、外部调用物化（`stdlib::`/`dep::` 存根节点直接 AddNode 进图）、相对导入解析、非 Go 模块归因。

**LSP 热路径**：`resolveEdge` 优先走 [`tryResolveViaLSP`](file:///internal/resolver/lsp_resolve.go#L29-L105)（查 `textDocument/definition`），命中则直接绑定并打 `OriginLSPResolved` 标记；未命中才走 AST 启发式级联。

### 步骤 ③：数据流参数物化 `materializeDataflowParams`

[`materializeDataflowParams`](file:///internal/indexer/dataflow.go#L30-L40) 把 `EdgeArgOf` / `EdgeReturnsTo` 的目标从函数节点提升到具体的参数节点：
- 遍历 `EdgesByKind(EdgeArgOf)` 和 `EdgesByKind(EdgeReturnsTo)`（用 `edges_by_kind` 索引，非全扫描）
- `rewriteArgOf`：根据边 Meta 的位置信息，查被调用方的 `param_of` 边，把 `e.To` 重写为参数节点 ID
- 用 `RemoveEdge + AddEdge` 保持分片存储桶/倒排索引一致

### 步骤 ④：implements/overrides 推导

```
resolver.InferImplements()   // 接口实现推导（方法集匹配）
resolver.InferOverrides()    // 方法覆盖推导
```

[`InferImplements`](file:///internal/resolver/resolver_infer.go#L13) / [`InferOverrides`](file:///internal/resolver/resolver_infer.go#L195) 通过方法集匹配推导类型关系，产出的 `EdgeImplements` / `EdgeOverrides` 边直接加入图。

### 步骤 ⑤：TypeScript 路径别名解析

[`resolveTypeScriptAliases`](file:///internal/indexer/tsalias_resolve.go#L14) 解析 `@/*`、`@components/*` 等路径别名导入，在 resolver 主解析后做二次修正。

### 步骤 ⑥：semantic 增强 `EnrichAll`

```
if semanticMgr != nil:
    roots := map[repoPrefix -> rootPath]
    semanticMgr.EnrichAll(graph, roots)
```

[`EnrichAll`](file:///internal/semantic/semmgr/manager_enrich.go#L21-L59) 按语言选最高优先级 Provider，调用 `provider.Enrich(g, repoRoot)`，产出 `EnrichResult{EdgesConfirmed, EdgesAdded, EdgesRefuted, NodesEnriched}`。

**semantic 层职责**：调用编译器/LSP/SCIP 等外部语义服务，对图做高精度增强——**确认** resolver 绑对的边、**补充** resolver 漏的边、**剔除** resolver 绑错的脏边、补充节点元数据。这是"复核+修正"角色，必须在 resolver 之后。

**Provider 优先级**（[manager.go:319-353](file:///internal/semantic/semmgr/manager.go#L319-L353)）：tstypes < goanalysis < scip < lsp，按语言选最高可用者。典型实现：[goanalysis](file:///internal/semantic/goanalysis/provider_enrich.go#L19-L80) 用 `go/packages` + `go/types`；[scip](file:///internal/semantic/scip/provider.go) 调用外部 scip 索引器。

---

## 7. Stage 5：影子图回写 `drainShadow`

[`drainShadow`](file:///internal/indexer/shadow.go#L121-L185) 仅在 Stage 2 触发了影子图交换时执行：

1. `bulkLoader.BeginBulkLoad()`（[shadow.go:134](file:///internal/indexer/shadow.go#L134)）
2. **分批迁移节点**：每 100,000 条一批，从 `shadow.DrainNodes()` 取出，`flushNodeBatch` 写磁盘（[shadow.go:137-151](file:///internal/indexer/shadow.go#L137-L151)）
3. **分批迁移边**：同上，从 `shadow.DrainEdges()` 取（[shadow.go:154-168](file:///internal/indexer/shadow.go#L154-L168)）
4. `bulkLoader.FlushBulk()`（[shadow.go:170](file:///internal/indexer/shadow.go#L170)）
5. 恢复 `idx.graph` 和 `idx.resolver` 到磁盘存储（[shadow.go:179-183](file:///internal/indexer/shadow.go#L179-L183)）

失败时返回错误，调用方应作为 `IndexCtx` 的返回错误。

---

## 8. 数据流转：共享单一 Store

三层都写入**同一个 `graph_store.Store`**（`idx.graph`），无独立中间结构：

| 层 | 产出 | 写入点 |
|---|---|---|
| parser | `ExtractionResult{Nodes, Edges}` | [`idx.graph.AddBatch`](file:///internal/indexer/indexer.go#L297) |
| resolver | 重写 `e.To`、新增存根节点、新增 implements/overrides 边 | `r.graph.ReindexEdges` / `g.AddNode` / `g.AddEdge` |
| semantic | 确认/新增/剔除边、补充节点 Meta | provider 内部 `g.AddEdge` / `g.AddNode` |

**冷启动时**，shadow 切换会让三层全部在内存图上操作，Stage 5 再 BulkLoad 回磁盘。shadow 切换时 resolver 的 graph 指针也同步切换（[shadow.go:90-92](file:///internal/indexer/shadow.go#L90-L92)）。

---

## 9. 关键配置项

[`IndexConfig`](file:///internal/indexer/config.go#L20-L81) 核心字段：

| 配置 | 默认 | 作用 |
|---|---|---|
| `MaxWorkers` | 4 | 并发解析 worker 数 |
| `MaxFileSize` | 0（无限制） | 单文件大小上限 |
| `CrashIsolation` | true | tree-sitter 解析隔离到子进程 |
| `EnableLSP` | true | LSP 辅助解析（需对应 LSP 二进制） |
| `EnableSCIP` | true | SCIP 语义索引辅助 |
| `EnableContracts` | true | HTTP/gRPC 契约提取 |
| `EnableFuncShape/TypeShape/Constants/Concurrency/PubSub` | 全 true | Coverage 域开关 |
| `RepoPrefix` | "" | 多仓库前缀 |
| `TransformRules` | nil | 外部命令变换规则（proto→go 等） |

`DefaultConfig()` 返回开箱即用配置（[config.go:85-98](file:///internal/indexer/config.go#L85-L98)）。

---

## 10. 三层职责边界总结

| 层 | 职责 | 产出 | 运行时机 |
|---|---|---|---|
| **parser** | 纯 AST → 节点/边提取，跨文件引用发占位符 | `ExtractionResult{Nodes, Edges}` | Stage 3，并发 |
| **resolver** | 占位边绑定到真实节点；物化外部存根；推导 implements/overrides | 重写 `e.To`、新增存根节点/关系边 | Stage 4 步骤②③④，主解析+推导 |
| **semantic** | 编译器级语义增强：确认/补充/剔除边、补充元数据 | `EnrichResult{EdgesConfirmed/Added/Refuted, NodesEnriched}` | Stage 4 步骤⑥，最后 |

**依赖方向**：resolver 运行前向 semantic 借 LSP 查询能力（`BuildLSPHelper` 注入）；semantic 的 `EnrichAll` 在 resolver 全部跑完后执行，对 resolver 的产出做复核修正。两者是"能力共享"+"后置复核"关系，非"数据流转"关系。
