# dataflow 包分析

## 1. 概述

`dataflow` 包实现了轻量 CPG 数据流底层能力，定位为 **Joern CPG 可达性能力的最小可用子集**。

基于图中预生成的 `EdgeValueFlow` / `EdgeArgOf` / `EdgeReturnsTo` 三种数据流边进行有界 DFS 遍历，提供两套查询原语：

1. **FindPaths(Query)** — 多源到多目标的有界数据流路径查询（MCP 工具 `flow_between` / `find_dataflow_paths` 的后端）
2. **TaintPaths(source_pattern, sink_pattern)** — 模式驱动的批量污点路径查询（包内通用能力，不注册为 MCP 工具）

遍历方向固定为正向（沿节点出边），所有数据流边均按数值传递方向构建：

- `value_flow`：源头 → 使用者
- `arg_of`：实参 → 被调用函数形参
- `returns_to`：被调用返回值 → 接收赋值变量

## 2. 文件结构

| 文件                 | 行数  | 职责                                                                         |
|--------------------|-----|----------------------------------------------------------------------------|
| `dataflow.go`      | 309 | Engine 核心类型、FlowBetween 接口、TaintPaths 批量查询、候选解析、Sink 展开、置信度计算、路径排序         |
| `paths.go`         | 247 | FindPaths 多源多目标查询引擎、pathSearch DFS 遍历器、ScanBudget 截断、Query/QueryResult 结构体 |
| `taintpattern.go`  | 110 | TaintPattern 模式解析与匹配（name/path/kind 子句）                                    |
| `refine.go`        | 267 | CFG 到达定值精细化分析器（Refiner）、Binding ID 解析                                      |
| `dataflow_test.go` | 228 | FlowBetween + TaintPaths + ParsePattern 测试                                 |
| `paths_test.go`    | 117 | FindPaths 多源多目标、去重、截断测试                                                    |
| `refine_test.go`   | 317 | CFG 精细化确认/剪枝/排序/缓存/容错测试                                                    |

## 3. 架构分析

### 3.1 核心类型

```
Engine
├── g: graph_store.ContextReadPort    // 只读图存储接口（并发安全）
├── refiner: *Refiner        // 可选的 CFG 精细化器（非并发安全）
├── FindPaths(Query)         // 多源多目标有界查询（MCP 主入口）
├── FlowBetween()            // 单源单汇快捷接口
├── FlowBetweenWithTier()    // 带来源分层过滤
├── TaintPaths()             // 模式驱动批量污点查询
├── TaintPathsWithTier()     // 带来源分层过滤的批量查询
└── ResolveCandidates()      // 模式 → 节点候选集解析

Query / QueryResult (paths.go)
├── Query: SourceIDs, TargetIDs, MaxDepth, Limit, ScanBudget, Origins, States
└── QueryResult: Paths, ScannedNodes, ScannedEdges, Truncated, TruncationReason

pathSearch (paths.go)
├── engine, targets, query, result
├── seenNodes, seenPaths     // 去重
├── stop, depthBound         // 截断状态
├── fromSource() → walk()    // DFS 遍历
└── scanEdge(), addPath(), finish()

Refiner (refine.go)
├── g: graph_store.Store
├── resolve: SourceResolver  // 函数源码读取回调
├── entries: map[string]*refEntry  // CFG 缓存（FIFO 淘汰）
├── cap: int                 // 缓存容量（默认 DefaultMaxPaths×DefaultMaxDepth = 80）
└── refinePaths() → refineStep()  // 标记 confirmed / pruned

TaintPattern (taintpattern.go)
├── NameMatch: func(string) bool
├── PathMatch: func(string) bool
└── KindMatch: func(NodeKind) bool
```

### 3.2 数据流边类型

仅遍历三种边（`IsDataflowKind()` 过滤）：

| 边类型             | 语义                | 方向                      |
|-----------------|-------------------|-------------------------|
| `EdgeValueFlow` | 过程内值流动（def → use） | source → consumer       |
| `EdgeArgOf`     | 实参 → 被调用函数形参      | argument → callee param |
| `EdgeReturnsTo` | 被调用函数返回值 → 调用者赋值  | callee → assignment     |

### 3.3 DFS 遍历算法 (`paths.go`)

```
FindPaths(Query)
│
├── normalizeQuery(): 去重排序、填充默认值
│   ├── MaxDepth 默认 8
│   ├── Limit 默认 10
│   └── ScanBudget 默认 5000
│
├── existingIDs(): 过滤图中不存在的节点
│
├── 逐源节点执行 pathSearch.fromSource():
│   ├── source == target → 自环路径（Confidence=1）
│   └── walk(nodeID, depth, ids, steps, visited):
│       ├── depth ≥ MaxDepth → checkDepthBoundary() 标记截断
│       ├── GetOutEdges() + 稳定排序
│       ├── scanEdge(): ScanBudget 耗尽 → 停止
│       ├── IsDataflowKind() 过滤非数据流边
│       ├── visited 防环（回溯时 delete）
│       ├── Origins/States 来源与状态过滤
│       ├── 构造 EdgeStep（含 Origin/Tier/Via）
│       ├── 到达 target → addPath() + 置信度计算
│       └── 未到达 → 递归 walk(depth+1)
│
├── Refiner.refinePaths()  (可选, CFG 精细化)
├── rankPaths() 排序
└── finish(): 汇总 ScannedNodes、截断状态
```

**关键设计决策：**

- 使用 DFS + visited 回溯（非 BFS），允许发现多条路径
- `seenPaths` 基于路径完整键（节点序列+边证据）去重
- 三重预算截断：MaxDepth / Limit / ScanBudget
- 出边按 `edgeStableKey` 稳定排序，保证结果确定性

### 3.4 置信度计算 (`dataflow.go`)

```
confidenceFromEdges(edges) = ∏ confidenceFromOrigin(edge_i)
```

每条边的置信度由 `basetypes.OriginScore(origin)` 计算，整条路径取各边分数的最小值；边和路径不再维护 Tier 或独立评分字段。

### 3.5 路径排序 (`dataflow.go: rankPaths`)

优先级规则（`sort.SliceStable`）：

1. 无 pruned 跳转的合法路径 > 存在 pruned 跳转的路径
2. 同验证状态下，跳数越少越靠前
3. 跳数相同时，整体置信度越高越靠前
4. 以上均相同，按路径稳定键字典序

### 3.6 模式解析 (`taintpattern.go`)

支持的语法：

| 语法                          | 语义             |
|-----------------------------|----------------|
| `"Name"`                    | 大小写不敏感子串匹配     |
| `"exact:Name"`              | 精确名称匹配         |
| `"name:foo"` / `"name=foo"` | 大小写不敏感子串匹配（显式） |
| `"path:cmd/"`               | 文件路径前缀匹配       |
| `"kind:function"`           | 节点类型过滤         |
| `"name:foo kind:method"`    | 多子句空格分隔，AND 组合 |

多个子句通过 `chainName` / `chainKind` 闭包链式组合为 AND 逻辑。

### 3.7 候选解析 (`dataflow.go: ResolveCandidates`)

```
ResolveCandidates(pattern, limit)
│
├── 遍历 8 种 taintEligibleKinds 的 NodesByKind 桶:
│   function, method, param, field, variable, constant, type, interface
├── pattern.matches(n) 过滤
└── 按 ID 排序返回
```

**优化**: 按 Kind 遍历 `NodesByKind` 桶而非 `AllNodes()`，避免全表扫描。

### 3.8 Sink 展开 (`dataflow.go: expandSinkCandidates`)

当 sink pattern 匹配到函数/方法节点时，自动展开其参数节点：

```
expandSinkCandidates(rawSinks)
│
├── 保留原始函数节点
└── 对每个 function/method:
    └── GetInEdges(EdgeParamOf) → 加入参数节点
```

解决"数据流终止于参数而非函数本身"的语义问题。

## 4. CFG 精细化层 (`refine.go`)

### 4.1 核心思想

对 DFS 发现的 `EdgeValueFlow` 边进行**到达定值分析（reaching definitions）**验证：

- **confirmed_intraprocedural**: 源绑定的定义能到达目标绑定的使用（def → use 链存在）
- **pruned**: 源绑定的定义在到达目标之前被全部覆盖（定义被杀死），路径实际不可达

pruned 路径**不丢弃**，仅乘以 `prunedPenalty = 0.25` 降低置信度，排序时下沉。

### 4.2 精细化流程

```
refinePaths(paths)
│
├── 遍历每条路径的每个 EdgeStep
│   ├── 仅处理 EdgeValueFlow（跳过 arg_of / returns_to）
│   └── refineStep(step)
│       ├── splitBindingID(from) → (owner, name)
│       ├── splitBindingID(to) → (owner, name)
│       ├── 统一格式下 owner 为空 → ownerByEdgeMemberOf() 查找
│       ├── 检查 fromOwner == toOwner（同函数内）
│       ├── entryFor(owner) → 获取/构建 CFG + ReachingDefinitions
│       ├── bindingDefStmt() → 定义语句锚定
│       │   ├── KindParam → 匹配 CFG 入口块 param 语句
│       │   └── KindLocal → StatementAt(node.StartLine, name)
│       ├── CFG.StatementAt(toNode.StartLine, toName) → 使用语句锚定
│       ├── 检查 useStmt.Uses 包含 fromName
│       └── reachingResult.ChainsFor(useStmt.Index) → 检查 def 链
│           ├── 找到 defStmt → RefinedConfirmed
│           └── 未找到 → RefinedPruned
│
└── 被 pruned 的路径: Confidence *= 0.25
```

### 4.3 Binding ID 格式

当前 `splitBindingID()` 支持两种格式：

**统一格式（主路径）**：通过 `basetypes.ParseUnifiedNodeID(id)` 解析

- `UNRS::[local]::[name]::...` → KindLocal
- `UNRS::[param]::[name]::...` → KindParam
- 统一格式下 owner 不嵌入 ID，需通过 `GetOutEdges(EdgeMemberOf/EdgeParamOf)` 查找

**旧格式（兼容存量数据）**：

- `<owner>#local:<name>@+<offset>` → 局部变量
- `<owner>#param:<name>` → Go 参数
- `<owner>#param:<name>@<position>` → Python/TS/Rust/Java/C# 参数

`trimBindingSuffix()` 去除 `@position` 后缀，提取纯净变量名用于 CFG 匹配。

### 4.4 CFG 构建与缓存

```
entryFor(ownerID)
│
├── 缓存命中 → 返回（含负缓存：c=nil 代表解析失败，不再重试）
├── 缓存未命中:
│   ├── 检查 kind 是 function/method
│   ├── 检查 cfg.SupportedLanguage(language)
│   ├── 检查 StartLine/EndLine 非零
│   ├── resolve(fn) → 获取源码
│   ├── cfg.Build(src, language, Options{LineOffset, FuncName}) → 构建 CFG
│   ├── cfg.ReachingDefinitions() → GEN/KILL 不动点到达定值分析
│   └── 写入缓存（FIFO 淘汰，容量 defaultRefinerCapacity = 80）
```

## 5. 调用链路

```
MCP tool: flow_between(source_id, sink_id)
    └── tools/query.Service.FlowBetween()
        └── dataflow.Engine.FindPaths(Query{单源, 单汇})
            ├── DFS 遍历 EdgeValueFlow / EdgeArgOf / EdgeReturnsTo
            ├── Refiner.refinePaths()  (可选, CFG reaching defs)
            └── rankPaths()

MCP tool: find_dataflow_paths(source_ids, target_ids)
    └── tools/query.Service.FindDataflowPaths()
        └── dataflow.Engine.FindPaths(Query{多源, 多汇})

Package batch query: TaintPaths(source_pattern, sink_pattern)
    └── dataflow.Engine.TaintPaths() (不注册为 MCP 工具)
        ├── ResolveCandidates(sourcePattern)
        ├── ResolveCandidates(sinkPattern) → expandSinkCandidates()
        ├── FlowBetweenWithTier() × (sources × sinks)
        └── 排序 findings (by 最优路径长度 → 置信度)
```

## 6. 能力与局限

### 6.1 已实现

| 能力                                 | 状态                           |
|------------------------------------|------------------------------|
| 过程内值流动追踪                           | ✅ DFS + depth 限制             |
| 过程间调用绑定 (arg_of / returns_to)      | ✅ 通过 indexer 预生成             |
| 多源多目标批量查询                          | ✅ FindPaths + ScanBudget 截断  |
| 模式驱动的源/汇解析                         | ✅ 支持 name/path/kind/exact 子句 |
| 到达定值分析精细化                          | ✅ CFG + GEN/KILL 不动点         |
| 路径排序 (pruned 状态 > 长度 > 置信度)        | ✅                            |
| Sink 参数展开                          | ✅ 函数 sink 自动包含参数             |
| 来源过滤 (Origins)                     | ✅                            |
| 路径去重 (seenPaths)                   | ✅ 基于完整路径键                    |
| 三重预算截断 (MaxDepth/Limit/ScanBudget) | ✅                            |
| CFG 缓存 (FIFO)                      | ✅ 容量 80                      |
| 边解析机制证据保留 (Via 字段)                 | ✅                            |

### 6.2 未实现 / 局限

| 局限               | 说明                                                                     |
|------------------|------------------------------------------------------------------------|
| **反向流**          | 仅支持正向遍历 (source→sink)，不支持"这个值从哪来"的反向查询                                 |
| **别名分析**         | 不追踪指针/引用的别名关系                                                          |
| **流敏感到达定值**      | reaching defs 是流不敏感的（不区分条件分支）                                          |
| **跨过程精细化**       | Refiner 仅对同函数内的 value_flow 边做 CFG 验证，arg_of/returns_to 不精细化            |
| **语言支持**         | CFG 构建依赖 `cfg.SupportedLanguage()`，当前支持 Go/Python/JS/TS/Java/Rust/Ruby |
| **循环语义**         | visited 集合防环，循环内多次迭代的语义未建模                                             |
| **条件分支**         | 不区分条件真/假分支的数据流路径                                                       |
| **Sanitizer 建模** | 无显式 sanitizer 清除机制，依赖边不存在来体现                                           |
| **IFDS/IDE**     | 不采用重型过程间数据流框架                                                          |

## 7. 测试覆盖

### dataflow_test.go

| 测试                                          | 场景                                          |
|---------------------------------------------|---------------------------------------------|
| `TestEngine_FlowBetween_Direct`             | 单跳直连                                        |
| `TestEngine_FlowBetween_MultiHop`           | 3 跳多类型混合 (value_flow + arg_of + returns_to) |
| `TestEngine_FlowBetween_NoPath`             | 无路径                                         |
| `TestEngine_FlowBetween_DepthBound`         | 深度限制                                        |
| `TestEngine_FlowBetween_MultiplePaths`      | 菱形图多路径                                      |
| `TestEngine_FlowBetween_IgnoresNonDataflow` | 非数据流边过滤                                     |
| `TestEngine_FlowBetween_SelfPath`           | 自环                                          |
| `TestEngine_TaintPaths_PatternMatch`        | 模式匹配 + 多跳                                   |
| `TestEngine_TaintPaths_RanksByLength`       | 长度排序                                        |
| `TestParsePattern_Combined`                 | 多子句 AND 组合                                  |
| `TestParsePattern_Exact`                    | 精确匹配                                        |
| `TestParsePattern_Path`                     | 路径前缀匹配                                      |

### paths_test.go

| 测试                                                 | 场景            |
|----------------------------------------------------|---------------|
| `TestEngineFindPaths/multiple_sources_and_targets` | 多源多目标 + 去重    |
| `TestEngineFindPaths/path_limit`                   | Limit 截断      |
| `TestEngineFindPaths/scan_budget`                  | ScanBudget 截断 |
| `TestEngineFindPaths/depth_bound`                  | MaxDepth 截断   |
| `TestEngineFindPathsPreservesDistinctEdgeEvidence` | 同节点对不同边类型不去重  |
| `TestEngineFindPathsPreservesViaEvidence`          | Via 解析机制证据保留  |
| `TestEngineFindPathsRejectsMissingNodes`           | 不存在节点不生成路径    |

### refine_test.go

| 测试                                           | 场景                       |
|----------------------------------------------|--------------------------|
| `TestRefinerConfirmsTrueFlow`                | param→local 真流确认         |
| `TestRefinerConfirmsChainedFlow`             | local→local 链式流确认        |
| `TestRefinerPrunesStaleFlow`                 | 变量覆盖后过期流剪枝 + 置信度衰减       |
| `TestRefinerRanksConfirmedAbovePruned`       | confirmed 路径排序优先于 pruned |
| `TestRefinerConfirmsPositionalParamFlow`     | 带 @position 后缀的参数 ID 处理  |
| `TestRefinerSinksPrunedBelowLongerConfirmed` | pruned 路径绝对下沉（即使更短）      |
| `TestRefinerCachesPerFunctionCFG`            | 同函数 CFG 缓存复用（仅解析 1 次）    |
| `TestRefinerLeavesOutOfScopeHopsUnmarked`    | 跨函数/非绑定跳转不标记             |
| `TestRefinerSurvivesResolverFailure`         | 源码解析失败容错降级               |
| `TestSplitBindingID`                         | Binding ID 解析（新旧格式）      |

## 8. 总结

`dataflow` 包是 codeindex 的**轻量级 CPG 数据流引擎**，实现了：

- **核心**: 基于三种数据流边的有界 DFS 路径发现，三重预算截断
- **精细化**: CFG-backed reaching definitions 验证（confirmed / pruned 标记）
- **接口**: 多源多目标 ID 查询（MCP 工具后端）+ 模式驱动批量污点查询（包内能力）

作为 MCP 工具的后端，它在"重构安全性检查"和"安全污点追踪"场景下提供实用能力。CFG
精细化层是其相对于简单图遍历的核心差异化——能区分"真正的数据流"和"索引时的过期边"，降低安全审计假阳性率。

# internal/dataflow 包分析报告

### 功能介绍

对函数/方法级做数据流分析（use-def、taint、可达定义）。用于：

- `analyze_impact` 的细粒度版本：不仅说"X 调用 Y"，还能说"X 把参数 P 直接传给 Y 的参数 Q"
- `check_guards`（安全守卫检查）：是否有"用户输入直接进入 SQL 查询"的 taint 路径

### 实现原理

基于 SSA（Static Single Assignment）风格的分析：

1. 把函数体的 AST 翻译成简化的 CFG（Control Flow Graph）
2. 对每个变量做 use-def 链分析
3. 对 taint 分析：从"已知 tainted 源"（HTTP 请求参数、文件读取）出发做前向数据流迭代，直到不动点
4. 遇到"sanitizer"（参数校验、转义函数）时清除 taint

注意：这是"轻量级"数据流——不做过程间分析（跨函数 taint 追踪在大型代码库上不可行），而是在检测到 taint 传播进入另一个函数时在该函数的
entry 点打一个"可能被 taint 调用"的 Meta 标记。

## 1. 概述

`dataflow` 包实现了 CPG-lite（Code Property Graph 简化版）数据流分析原语。codeindex MCP 当前只公开规则无关的 `flow_between`
；模式批量查询仍是包内能力，后续将由多源到多目标的节点 ID 查询替代。

基于图中的 `EdgeValueFlow` / `EdgeArgOf` / `EdgeReturnsTo` 三种边进行 BFS 遍历，回答两个核心问题：

1. **flow_between(source, sink)** — 两个符号之间存在哪些数据流路径
2. **TaintPaths(source_pattern, sink_pattern)** — 包内模式批量查询，不属于 codeindex MCP 审计工具

## 2. 文件结构

| 文件                 | 行数  | 职责                                 |
|--------------------|-----|------------------------------------|
| `dataflow.go`      | 579 | 核心 BFS 引擎、模式解析、候选解析、TaintPaths     |
| `refine.go`        | 269 | CFG 回溯定义分析（reaching definitions）精化 |
| `dataflow_test.go` | 226 | BFS + 模式匹配测试                       |
| `refine_test.go`   | 318 | CFG 精化测试                           |

## 3. 架构分析

### 3.1 核心类型

```
Engine
├── g: graph.Store          // 图存储后端
├── refiner: *Refiner       // 可选的 CFG 精化器
├── FlowBetween()           // 单源单汇 BFS
├── FlowBetweenWithTier()   // 带来源过滤的 BFS
├── TaintPaths()            // 模式驱动的污染路径分析
├── TaintPathsWithTier()    // 带来源过滤的污染路径分析
└── ResolveCandidates()     // 模式 → 节点候选集解析

Refiner
├── g: graph.Store
├── resolve: SourceResolver  // 获取函数源码
├── entries: map[string]*refEntry  // CFG 缓存（FIFO）
└── refinePaths()           // 标记 confirmed / pruned

TaintPattern
├── NameMatch: func(string) bool
├── PathMatch: func(string) bool
└── KindMatch: func(NodeKind) bool
```

### 3.2 数据流边类型

仅遍历三种边：

| 边类型             | 语义                | 方向                      |
|-----------------|-------------------|-------------------------|
| `EdgeValueFlow` | 过程内值流动（def → use） | source → consumer       |
| `EdgeArgOf`     | 实参 → 被调用函数形参      | argument → callee param |
| `EdgeReturnsTo` | 被调用函数返回值 → 调用者赋值  | callee → assignment     |

### 3.3 BFS 遍历算法 (`dataflow.go:135-226`)

```
FlowBetweenWithTier(sourceID, sinkID, maxDepth, maxPaths, minTier)
│
├── 前置检查: sourceID==sinkID → 自环路径
├── DFS 遍历 (非 BFS，实际是 DFS):
│   ├── visited 集合防环
│   ├── depth < maxDepth 深度限制
│   ├── IsDataflowKind() 过滤非数据流边
│   ├── minTier 来源层级过滤
│   └── 到达 sinkID → 记录路径
│
├── Refiner.refinePaths()   // CFG 精化（可选）
└── rankPaths()              // 排序: confirmed > pruned, 短路径优先, 高置信度优先
```

**关键设计决策：**

- 使用 DFS 而非 BFS（代码注释称 BFS，实际实现是 DFS + 深度限制）
- `visited` 集合在回溯时删除（`delete(visited, ed.To)`），允许发现多条路径
- 默认 maxDepth=8, maxPaths=10

### 3.4 置信度计算 (`dataflow.go:277-292`)

```
confidenceFromEdges(edges) = ∏ confidenceFromOrigin(edge_i)
```

每条边的置信度由 `basetypes.OriginScore(origin)` 计算，整条路径取各边分数的最小值。

### 3.5 模式解析 (`dataflow.go:316-358`)

支持的语法：

| 语法                       | 语义             |
|--------------------------|----------------|
| `"Name"`                 | 大小写不敏感子串匹配     |
| `"exact:Name"`           | 精确名称匹配         |
| `"name:foo"`             | 大小写不敏感子串匹配（显式） |
| `"path:cmd/"`            | 文件路径前缀匹配       |
| `"kind:function"`        | 节点类型过滤         |
| `"name=foo kind=method"` | 多子句 AND 组合     |

多个子句通过 `chainName` / `chainKind` 闭包链式组合为 AND 逻辑。

### 3.6 候选解析 (`dataflow.go:412-451`)

```
ResolveCandidates(pattern, limit)
│
├── 遍历 8 种 taintEligibleKinds 的 NodesByKind 桶:
│   function, method, param, field, variable, constant, type, interface
├── pattern.matches(n) 后过滤
└── 排序返回 (by ID)
```

**优化**: 按 Kind 遍历 `NodesByKind` 桶而非 `AllNodes()`，避免全表扫描（磁盘后端 ~70k 行）。

### 3.7 Sink 展开 (`dataflow.go:536-569`)

当 sink pattern 匹配到函数/方法节点时，自动展开其参数节点：

```
expandSinkCandidates(rawSinks)
│
├── 保留原始函数节点
└── 对每个 function/method:
    └── GetInEdges(EdgeParamOf) → 加入参数节点
```

这解决了"流终止于参数而非函数本身"的语义问题。

## 4. CFG 精化层 (`refine.go`)

### 4.1 核心思想

对 BFS 发现的 `EdgeValueFlow` 边进行**到达定义分析（reaching definitions）**验证：

- **confirmed_intraprocedural**: 源绑定的定义能到达目标绑定的使用（def → use 链存在）
- **pruned**: 源绑定的定义在到达目标之前被杀死（定义被覆盖）

### 4.2 精化流程

```
refinePaths(paths)
│
├── 遍历每条路径的每个 EdgeStep
│   ├── 仅处理 EdgeValueFlow（跳过 arg_of / returns_to）
│   └── refineStep(step)
│       ├── splitBindingID(from) → (owner, name)
│       ├── splitBindingID(to) → (owner, name)
│       ├── 检查 fromOwner == toOwner（同函数内）
│       ├── entryFor(owner) → 获取/构建 CFG
│       ├── bindingDefStmt() → 定义语句锚定
│       ├── CFG.StatementAt(toNode.StartLine) → 使用语句锚定
│       ├── 检查 useStmt.Uses 包含 fromName
│       └── reachingDefs.ChainsFor(useStmt.Index) → 检查 def 链
│           ├── 找到 defStmt → RefinedConfirmed
│           └── 未找到 → RefinedPruned
│
└── 被 pruned 的路径: Confidence *= 0.25
```

### 4.3 Binding ID 格式

```
<owner>#local:<name>@+<offsetFromOwnerStartLine>   // 局部变量
<owner>#param:<name>                                 // Go 参数
<owner>#param:<name>@<position>                      // Python/TS/Rust/Java/C# 参数
```

`splitBindingID()` 解析这些格式，`trimBindingSuffix()` 去除 `@position` 后缀。

### 4.4 CFG 构建与缓存

```
entryFor(ownerID)
│
├── 缓存命中 → 返回
├── 缓存未命中:
│   ├── 检查 kind 是 function/method
│   ├── 检查 cfg.SupportedLanguage(language)
│   ├── resolve(fn) → 获取源码
│   ├── cfg.Build(src, language, options) → 构建 CFG
│   ├── cfg.ReachingDefinitions() → 计算到达定义
│   └── 缓存（FIFO 淘汰，容量 defaultRefinerCapacity=40）
```

## 5. 数据流边的产生（indexer 层）

`indexer/dataflow.go` 中的 `materializeDataflowParams` 在解析后将占位边提升为具体绑定：

### 5.1 EdgeArgOf 提升

```
解析时: arg_of(caller, "UNRS::callee", arg_position=2)
                ↓
提升后: arg_of(caller#local:x, callee#param:arg2)
```

通过 `paramNodeAtPosition(g, calleeID, pos)` 查找 `EdgeParamOf` 边匹配参数位置。

### 5.2 EdgeReturnsTo 提升

```
解析时: returns_to("UNRS::caller", callee_ret, call_line=10)
                ↓
提升后: returns_to(callee#local:ret, callee_ret)
```

通过 `findCallTarget(callerID, line, calleeText)` 匹配 `EdgeCalls` 边找到被调用者。

## 6. 调用链路

```
MCP tool: flow_between(source_id, sink_id)
    └── dataflow.Engine.FlowBetween()
        ├── DFS 遍历 EdgeValueFlow / EdgeArgOf / EdgeReturnsTo
        ├── Refiner.refinePaths()  (可选, CFG reaching defs)
        └── rankPaths()

Package batch query: TaintPaths(source_pattern, sink_pattern)
    └── dataflow.Engine.TaintPaths() (not registered as a codeindex MCP tool)
        ├── ResolveCandidates(sourcePattern)
        ├── ResolveCandidates(sinkPattern) → expandSinkCandidates()
        ├── FlowBetweenWithTier() × (sources × sinks)
        └── 排序 findings
```

## 7. 能力与局限

### 7.1 已实现

| 能力                            | 状态                       |
|-------------------------------|--------------------------|
| 过程内值流动追踪                      | ✅ DFS + depth 限制         |
| 过程间调用绑定 (arg_of / returns_to) | ✅ 通过 indexer materialize |
| 模式驱动的源/汇解析                    | ✅ 支持 name/path/kind 子句   |
| 到达定义分析精化                      | ✅ CFG + reaching defs    |
| 路径排序 (置信度 + 长度 + pruned 状态)   | ✅                        |
| Sink 参数展开                     | ✅ 函数 sink 自动包含参数         |
| 边来源层级过滤 (minTier)             | ✅                        |
| CFG 缓存 (FIFO)                 | ✅ 容量 40                  |

### 7.2 未实现 / 局限

| 局限              | 说明                                                          |
|-----------------|-------------------------------------------------------------|
| **反向流**         | 仅支持正向遍历 (source→sink)，不支持"这个值从哪来"的反向查询                      |
| **别名分析**        | 不追踪指针/引用的别名关系                                               |
| **别名敏感到达定义**    | reaching defs 是流不敏感的                                        |
| **跨过程精化**       | Refiner 仅对同函数内的 value_flow 边做 CFG 验证，arg_of/returns_to 边不精化 |
| **语言支持**        | CFG 构建依赖 `cfg.SupportedLanguage()`，受限于已实现的语言                |
| **循环处理**        | visited 集合防环，但循环内多次迭代的语义未建模                                 |
| **条件分支**        | 不区分条件真/假分支的数据流路径                                            |
| **无 memo化 DFS** | 注释提到 (node, depth) memoization 可优化但未实现                      |
| **无路径剪枝**       | 除 depth 限制外无启发式剪枝                                           |

## 8. 测试覆盖

| 测试                                           | 场景                                          |
|----------------------------------------------|---------------------------------------------|
| `TestEngine_FlowBetween_Direct`              | 单跳直连                                        |
| `TestEngine_FlowBetween_MultiHop`            | 3 跳多类型混合 (value_flow + arg_of + returns_to) |
| `TestEngine_FlowBetween_NoPath`              | 无路径                                         |
| `TestEngine_FlowBetween_DepthBound`          | 深度限制                                        |
| `TestEngine_FlowBetween_MultiplePaths`       | 菱形图多路径                                      |
| `TestEngine_FlowBetween_IgnoresNonDataflow`  | 非数据流边过滤                                     |
| `TestEngine_FlowBetween_SelfPath`            | 自环                                          |
| `TestEngine_TaintPaths_PatternMatch`         | 模式匹配 + 多跳                                   |
| `TestEngine_TaintPaths_RanksByLength`        | 长度排序                                        |
| `TestRefinerConfirmsTrueFlow`                | 真流确认                                        |
| `TestRefinerConfirmsChainedFlow`             | 链式流确认                                       |
| `TestRefinerPrunesStaleFlow`                 | 过期流剪枝                                       |
| `TestRefinerRanksConfirmedAbovePruned`       | confirmed 排序优先                              |
| `TestRefinerConfirmsPositionalParamFlow`     | 位置参数处理                                      |
| `TestRefinerSinksPrunedBelowLongerConfirmed` | pruned 路径下沉                                 |
| `TestRefinerCachesPerFunctionCFG`            | CFG 缓存                                      |
| `TestRefinerLeavesOutOfScopeHopsUnmarked`    | 越界边不标记                                      |
| `TestRefinerSurvivesResolverFailure`         | 源码解析失败容错                                    |
| `TestSplitBindingID`                         | Binding ID 解析                               |

## 9. 总结

`dataflow` 包是 gortex 的**轻量级 CPG 数据流引擎**，实现了：

- **核心**: 基于三种数据流边的 DFS 路径发现
- **精化**: CFG-backed reaching definitions 验证（确认/剪枝）
- **接口**: 模式驱动的源/汇解析 + BFS 路径追踪

作为 MCP 工具的后端，它在"重构安全性检查"和"安全污点追踪"场景下提供了实用能力。CFG
精化层是其相对于简单图遍历的核心差异化——能区分"真正的数据流"和"提取时的过期边"。
