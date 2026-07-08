# internal/resolver 包分析报告 — 跨文件引用解析

## 一、功能定位

`internal/resolver` 是 Gortex 的**跨文件引用解析引擎**。它负责将解析阶段产出的"未解析边"（`unresolved::<name>`）转换为指向图中真实节点的"已解析边"。这是索引流水线中至关重要的一步——没有 resolver，所有跨文件的调用、类型引用、导入等关系都将无法建立。

**核心职责：**
- 将 `unresolved::UserService` 解析为 `repo::src/auth.go::UserService`
- 将 `unresolved::import::fmt` 解析为对应的包文件节点
- 将 `unresolved::extern::encoding/json::Unmarshal` 解析为标准库或依赖节点
- 处理方法调用、字段访问、类型继承等多种引用场景

## 二、核心数据结构

### 2.1 Resolver 结构体

```go
type Resolver struct {
    graph               graph_store.Store       // 图存储层
    logger              *zap.Logger       // 日志记录器
    
    // 目录索引（加速导入解析）
    dirIndex            map[string][]*basetypes.Node      // dir → 文件节点列表
    lastDirIndex        map[string][]*basetypes.Node      // 最后路径组件 → 文件节点列表
    
    // DI 绑定索引（NestJS 等框架）
    providesForIdx      map[string]map[string]struct{} // 抽象类型 → 具体实现
    
    // 可达性索引（跨包引用过滤）
    reachableDirsByFile map[string]map[string]struct{} // 文件 → 可达目录集
    
    // 依赖模块索引（Go 模块绑定）
    depModuleIndex      map[string][]depModuleEntry   // RepoPrefix → 模块列表
    
    // 查找缓存（批量预加载）
    nodeByID            map[string]*basetypes.Node
    nodesByName         map[string][]*basetypes.Node
    nodesByQualName     map[string]*basetypes.Node
    
    // 扩展能力
    lspHelper           LSPHelper           // LSP 辅助解析（TS/JS）
    npmAlias            NpmAliasResolver    // npm alias 重写
    workspaceMembers    WorkspaceMembership // 包管理器 workspace 归属
    
    mu                  *sync.Mutex         // 解析互斥锁（跨仓库序列化）
}
```

### 2.2 解析结果统计

```go
type ResolveStats struct {
    Resolved   int  // 成功解析的边数
    Unresolved int  // 未解析的边数
    External   int  // 外部引用（标准库/依赖）
}
```

### 2.3 关键索引结构

| 索引 | 键 | 值 | 用途 |
|------|----|----|------|
| `dirIndex` | 完整目录路径 | 文件节点列表 | 精确匹配导入路径 |
| `lastDirIndex` | 目录最后组件 | 文件节点列表 | 匹配如 `logger` 这样的短导入名 |
| `depModuleIndex` | RepoPrefix | depModuleEntry 列表 | Go 模块导入绑定 |
| `reachableDirsByFile` | 文件 ID | 目录集合 | 过滤不可达的跨包引用 |
| `providesForIdx` | 抽象类型名 | 具体类型集合 | NestJS DI 绑定解析 |

## 三、实现原理

### 3.1 整体架构

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                        ResolveAll() 入口                                  │
│  ├─ 构建索引阶段                                                          │
│  │     ├─ buildDirIndexes()                                              │
│  │     ├─ buildDepModuleIndex()                                          │
│  │     ├─ buildProvidesForIndex()                                        │
│  │     └─ buildReachabilityIndex()                                       │
│  │                                                                      │
│  ├─ 后端批量解析（可选）                                                   │
│  │     └─ graph.BackendResolver.ResolveAllBulk()                         │
│  │                                                                      │
│  ├─ 收集待解析边                                                          │
│  │     └─ basetypes.EdgesWithUnresolvedTarget()                              │
│  │                                                                      │
│  ├─ 预热查找缓存                                                          │
│  │     └─ warmLookupCache(pending)                                       │
│  │                                                                      │
│  ├─ 并行解析阶段（Worker Pool）                                           │
│  │     └─ resolveEdge() → 根据目标类型分发到具体解析方法                    │
│  │           ├─ resolveImport()                                          │
│  │           ├─ resolveExtern()                                          │
│  │           ├─ resolveFunctionCall()                                    │
│  │           ├─ resolveMethodCall()                                      │
│  │           ├─ resolveTypeRef()                                         │
│  │           ├─ resolveFieldRef()                                        │
│  │           └─ resolveTokenRef()                                        │
│  │                                                                      │
│  ├─ 应用变更（批量 reindex）                                               │
│  │     └─ graph.ReindexEdges()                                           │
│  │                                                                      │
│  └─ 后处理阶段                                                            │
│        ├─ guardCrossPackageCallEdges()  // 跨包调用防护                   │
│        ├─ rebindGoMethodReceivers()     // Go 方法接收器重绑定              │
│        ├─ bindBareNameScopeRefs()       // 作用域内裸名绑定                 │
│        ├─ bindGenericParamRefs()        // 泛型参数绑定                    │
│        ├─ attributeGoBuiltins()         // Go 内置函数归因                 │
│        ├─ attributeGoExternalCalls()    // Go 外部调用归因                 │
│        ├─ resolveRelativeImports()     // Python/Dart 相对导入             │
│        └─ attributeNonGoModuleImports() // 非 Go 模块导入归因              │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 3.2 解析流程详解

#### 阶段 1：索引构建

在解析开始前，Resolver 会构建多个辅助索引来加速后续查找：

```go
func (r *Resolver) buildDirIndexes() {
    r.dirIndex = make(map[string][]*basetypes.Node, 128)
    r.lastDirIndex = make(map[string][]*basetypes.Node, 128)
    
    for n := range r.graph.NodesByKind(basetypes.KindFile) {
        dir := filepath.Dir(n.FilePath)
        r.dirIndex[dir] = append(r.dirIndex[dir], n)
        
        last := lastPathComponent(dir)
        if last != "" && last != dir {
            r.lastDirIndex[last] = append(r.lastDirIndex[last], n)
        }
    }
}
```

**设计意图**：将 O(N) 的目录扫描转换为 O(1) 的哈希查找，在大型仓库（如 VS Code，150k+ 节点）上节省 80%+ 的解析时间。

#### 阶段 2：批量预热缓存

```go
func (r *Resolver) warmLookupCache(pending []*basetypes.Edge) {
    // 收集所有需要查找的 ID 和名称
    idSet := make(map[string]struct{}, len(pending)*2)
    nameSet := make(map[string]struct{}, len(pending))
    
    for _, e := range pending {
        if e.From != "" {
            idSet[e.From] = struct{}{}
        }
        // 提取未解析目标中的标识符名称
        if name := identifierFromTarget(basetypes.UnresolvedName(e.To)); name != "" {
            nameSet[name] = struct{}{}
        }
    }
    
    // 批量查询并填充缓存
    r.nodeByID = r.graph.GetNodesByIDs(ids)
    r.nodesByName = r.graph.FindNodesByNames(names)
    
    // 记录"权威否定"——查询过但不存在的名称
    for n := range nameSet {
        if _, ok := r.nodesByName[n]; !ok {
            r.nodesByName[n] = nil
        }
    }
}
```

**设计意图**：将 100k+ 次单独查询合并为 2 次批量查询，避免磁盘后端的大量往返开销。

#### 阶段 3：并行边解析

核心的 `resolveEdge()` 方法根据目标类型分发到不同的解析器：

```go
func (r *Resolver) resolveEdge(e *basetypes.Edge, stats *ResolveStats) (oldTo string, changed bool) {
    oldTo = e.To
    target := basetypes.UnresolvedName(e.To)
    
    // 优先尝试 LSP 解析（TS/JS）
    if r.tryResolveViaLSP(e, target, stats) {
        return oldTo, e.To != oldTo
    }
    
    // 根据目标前缀分发
    switch {
    case strings.HasPrefix(target, "import::"):
        r.resolveImport(e, strings.TrimPrefix(target, "import::"), stats)
    case strings.HasPrefix(target, "extern::"):
        r.resolveExtern(e, strings.TrimPrefix(target, "extern::"), stats)
    case strings.HasPrefix(target, "*.") && (e.Kind == basetypes.EdgeWrites || e.Kind == basetypes.EdgeReads):
        r.resolveFieldRef(e, strings.TrimPrefix(target, "*."), stats)
    case strings.HasPrefix(target, "*."):
        r.resolveMethodCall(e, strings.TrimPrefix(target, "*."), stats)
    case e.Kind == basetypes.EdgeExtends || e.Kind == basetypes.EdgeImplements:
        r.resolveTypeRef(e, target, stats)
    // ... 其他情况
    }
    
    return oldTo, e.To != oldTo
}
```

#### 阶段 4：方法调用解析（核心算法）

`resolveMethodCall()` 是最复杂的解析方法，采用多层级优先级策略：

```go
func (r *Resolver) resolveMethodCall(e *basetypes.Edge, methodName string, stats *ResolveStats) {
    // 阶段 0：仅在同一仓库内查找
    candidates := r.cachedFindNodesByNameInRepo(methodName, r.callerRepoPrefix(e))
    if len(candidates) == 0 {
        stats.Unresolved++
        return
    }
    
    // 阶段 0.5：可达性过滤（移除调用者未导入的包中的候选）
    candidates = r.filterByReachability(e.FilePath, candidates)
    
    // 阶段 1：语言特定的作用域规则（C/C++/Java/PHP）
    if pick := r.preferScopeCandidate(e, methodName, candidates); pick != nil {
        e.To = pick.ID
        return
    }
    
    receiverType := edgeReceiverType(e)
    
    // 阶段 2：精确接收器类型匹配（最高置信度）
    if receiverType != "" {
        // 2.1：同目录 + 精确类型
        for _, c := range candidates {
            if c.Kind == basetypes.KindMethod &&
                filepath.Dir(c.FilePath) == callerDir &&
                nodeReceiverType(c) == receiverType {
                e.To = c.ID
                e.Confidence = 0.95
                return
            }
        }
        // 2.2：任意目录 + 精确类型
        for _, c := range candidates {
            if c.Kind == basetypes.KindMethod && nodeReceiverType(c) == receiverType {
                e.To = c.ID
                e.Confidence = 0.85
                return
            }
        }
        // 2.3：DI 绑定匹配（NestJS useClass）
        if bound := r.boundImplsFor(receiverType); len(bound) > 0 {
            for _, c := range candidates {
                if _, ok := bound[nodeReceiverType(c)]; ok {
                    e.To = c.ID
                    e.Confidence = 0.9
                    return
                }
            }
        }
    }
    
    // 阶段 3：从调用者推断接收器类型
    if callerNode := r.cachedGetNode(e.From); callerNode != nil && callerNode.Kind == basetypes.KindMethod {
        callerRecv := nodeReceiverType(callerNode)
        // ... 匹配调用者类型上的方法
    }
    
    // 阶段 4：局部性回退（同目录优先）
    // ...
}
```

**解析优先级总结**：

| 优先级 | 条件 | 置信度 |
|--------|------|--------|
| 1 | LSP 解析 | 1.0 |
| 2 | 语言作用域规则 | 0.92 |
| 3 | 同目录 + 精确接收器类型 | 0.95 |
| 4 | 任意目录 + 精确接收器类型 | 0.85 |
| 5 | DI 绑定匹配 | 0.9 |
| 6 | 同目录方法 | - |
| 7 | 任意可达方法 | - |

#### 阶段 5：跨包调用防护

```go
func (r *Resolver) guardCrossPackageCallEdges(jobs []reindexJob, closure map[string]struct{}) int {
    guarded := 0
    for _, j := range jobs {
        // 检查解析后的目标是否在调用者的导入闭包内
        targetDir := filepath.Dir(j.newTo)
        if _, ok := closure[targetDir]; !ok {
            // 不在闭包内，回退到未解析状态
            j.edge.To = j.oldTo
            guarded++
        }
    }
    return guarded
}
```

**设计意图**：防止通过名称匹配错误地解析到调用者未导入的包中的符号。

### 3.3 导入解析流程

```go
func (r *Resolver) resolveImport(e *basetypes.Edge, importPath string, stats *ResolveStats) {
    // 1. npm alias 重写（JS/TS）
    importPath, npmAliased := rewriteNpmAliasImport(r.npmAlias, e.FilePath, importPath)
    
    // 2. 查找匹配的包节点（qualified name）
    node := r.cachedGetNodeByQualName(importPath)
    if node != nil {
        e.To = node.ID
        return
    }
    
    // 3. 使用目录索引查找文件节点
    //    - dirIndex：精确匹配
    //    - lastDirIndex：最后组件匹配
    //    - 全图扫描（回退）
    
    // 4. 跨仓库文件匹配（精确导入路径后缀）
    
    // 5. dep:: 模块绑定（Go module）
    if depNode := r.lookupDepModule(callerRepo, importPath); depNode != nil {
        e.To = depNode.ID
        return
    }
    
    // 6. 外部导入（无法解析）
    e.To = "external::" + importPath
    stats.External++
}
```

### 3.4 外部引用解析

```go
func (r *Resolver) resolveExtern(e *basetypes.Edge, spec string, stats *ResolveStats) {
    // spec 格式：<importPath>::<symbol>
    sep := strings.LastIndex(spec, "::")
    importPath := spec[:sep]
    symbol := spec[sep+2:]
    
    // 1. 在同一导入路径下查找符号
    candidates := r.cachedFindNodesByName(symbol)
    for _, c := range candidates {
        dir := filepath.Dir(c.FilePath)
        if dirMatchesImport(dir, importPath) {
            e.To = c.ID
            stats.Resolved++
            return
        }
    }
    
    // 2. 分类为标准库或依赖
    if isStdlibLike(importPath) {
        e.To = basetypes.StubID(callerRepo, basetypes.StubKindStdlib, importPath, symbol)
    } else {
        e.To = "dep::" + importPath + "::" + symbol
    }
    stats.External++
}
```

## 四、调用关系

### 4.1 依赖的包

```
internal/resolver
    │
    ├─▶ internal/graph        (核心图存储)
    │       ├─ graph_store.Store
    │       ├─ basetypes.Node / basetypes.Edge
    │       ├─ basetypes.UnresolvedName() / basetypes.IsUnresolvedTarget()
    │       └─ basetypes.StubID() / basetypes.StubKindStdlib / basetypes.StubKindBuiltin
    │
    ├─▶ internal/parser       (间接依赖，用于 LSP 辅助)
    │
    └─▶ 标准库
            ├─ sync            (并发控制)
            ├─ filepath       (路径处理)
            ├─ strings        (字符串操作)
            └─ go.uber.org/zap (日志)
```

### 4.2 被调用方

```
调用 internal/resolver 的包:
    │
    ├─▶ internal/indexer     (索引流水线)
    │       ├─ Indexer.IndexRepo() → Resolver.ResolveAll()
    │       ├─ Indexer.IndexFile() → Resolver.ResolveFile()
    │       └─ Indexer.EvictFile() → Resolver.ResolveIncomingForFile()
    │
    ├─▶ internal/daemon      (守护进程，增量更新)
    │       └─ FileWatcher → Resolver.ResolveFile()
    │
    └─▶ internal/mcp/tools_resolve.go (MCP 工具，手动触发解析)
            └─ resolve_references() → Resolver.ResolveFile()
```

### 4.3 跨仓库解析（cross_repo.go）

Resolver 还包含跨仓库解析逻辑：

```
internal/resolver/cross_repo.go
    ├─ CrossRepoResolver 结构体
    ├─ ResolveAll() — 跨仓库解析入口
    ├─ resolveCrossRepoCallEdges() — 跨仓库调用边
    └─ stitchCrossRepoImports() — 跨仓库导入绑定
```

**跨仓库解析流程**：
1. 收集所有跨仓库的未解析边
2. 在其他仓库中查找匹配的符号
3. 检查工作空间边界配置（是否允许跨 workspace 引用）
4. 建立跨仓库边（标记 `CrossRepo = true`）

### 4.4 完整调用链路图

```
索引启动
    │
    ▼
┌──────────────────────────────────┐
│  internal/indexer.IndexRepo()    │
│  ├─ parser.Extract() 解析所有文件 │
│  ├─ graph.AddBatch() 写入图      │
│  └─ Resolver.ResolveAll()       │
│        ├─ buildDirIndexes()     │
│        ├─ buildDepModuleIndex() │
│        ├─ buildReachabilityIndex()
│        ├─ warmLookupCache()     │
│        ├─ 并行 resolveEdge()    │
│        │     ├─ resolveImport() │
│        │     ├─ resolveExtern() │
│        │     ├─ resolveMethodCall()
│        │     └─ resolveTypeRef() │
│        ├─ graph.ReindexEdges()  │
│        └─ 后处理 passes         │
└──────────────────────────────────┘
```

## 五、设计要点

### 5.1 性能优化策略

| 优化 | 技术 | 效果 |
|------|------|------|
| 目录索引 | `dirIndex` + `lastDirIndex` | 导入解析从 O(N) 降为 O(1) |
| 批量预热 | `warmLookupCache()` | 100k+ 查询合并为 2 次批量查询 |
| 可达性过滤 | `reachableDirsByFile` | 提前过滤不可达的候选符号 |
| DI 绑定索引 | `providesForIdx` | NestJS 绑定查找从 O(E) 降为 O(1) |
| Worker Pool | 并行解析 | 充分利用多核 CPU |
| 批量 reindex | `graph.ReindexEdges()` | 10k+ 边更新合并为单次事务 |

### 5.2 解析质量保障

| 机制 | 作用 |
|------|------|
| 仓库边界 | 同一仓库优先，跨仓库需要显式证据 |
| 导入可达性 | 只有调用者导入的包才能被解析到 |
| DI 绑定感知 | NestJS 的 `@Module` 绑定被正确处理 |
| LSP 集成 | TypeScript/JavaScript 使用 tsserver 精确解析 |
| 接口歧义标记 | 当接收器是接口且有多个实现时，标记为 `dispatch=interface` |

### 5.3 增量更新支持

Resolver 提供三个层级的增量解析：

| 方法 | 作用 | 适用场景 |
|------|------|---------|
| `ResolveAll()` | 全量解析 | 首次索引 |
| `ResolveFile(filePath)` | 解析单个文件的输出边 | 文件变更 |
| `ResolveIncomingForFile(filePath)` | 解析指向该文件的输入边 | 符号重命名 |

### 5.4 扩展能力

Resolver 支持多种扩展点：

| 扩展接口 | 作用 |
|----------|------|
| `LSPHelper` | 委托 LSP 服务器解析 TS/JS |
| `NpmAliasResolver` | 处理 npm 包别名 |
| `WorkspaceMembership` | 包管理器 workspace 归属 |

## 六、使用示例

### 6.1 编程式调用

```go
// 创建 Resolver
r := resolver.New(graphInstance)
r.SetLogger(zap.L())

// 设置扩展能力（可选）
r.SetLSPHelper(myLSPHelper)
r.SetNpmAliasResolver(myNpmResolver)
r.SetWorkspaceMembership(myWorkspaceHelper)

// 全量解析
stats := r.ResolveAll()
fmt.Printf("解析完成: %d 已解析, %d 未解析, %d 外部引用\n",
    stats.Resolved, stats.Unresolved, stats.External)

// 增量解析（文件变更）
stats = r.ResolveFile("src/auth.go")

// 反向解析（符号被重命名后）
stats = r.ResolveIncomingForFile("src/auth.go")
```

### 6.2 与 Indexer 集成

```go
type Indexer struct {
    graph    graph_store.Store
    resolver *resolver.Resolver
    // ...
}

func (i *Indexer) IndexRepo(root string) error {
    // 1. 解析文件
    for _, file := range walkDir(root) {
        result := i.parser.Extract(file)
        i.graph.AddBatch(result.Nodes, result.Edges)
    }
    
    // 2. 解析引用
    stats := i.resolver.ResolveAll()
    // ...
}
```

## 七、总结

`internal/resolver` 是一个**高性能、高精度、可扩展**的跨文件引用解析引擎：

1. **多级索引加速**：通过 `dirIndex`、`reachableDirsByFile` 等索引将 O(N) 操作降为 O(1)
2. **多层级优先级**：从 LSP 精确解析到局部性回退，逐级降低置信度
3. **并行执行**：Worker Pool 模式充分利用多核 CPU
4. **质量保障**：仓库边界、导入可达性、DI 绑定等机制确保解析准确性
5. **增量支持**：三个层级的增量解析方法支持编辑器实时更新
6. **扩展接口**：支持 LSP、npm alias、workspace 等扩展能力

该包是 Gortex 索引流水线的核心组件，其解析质量直接决定了图中边的准确性和后续分析的可靠性。
