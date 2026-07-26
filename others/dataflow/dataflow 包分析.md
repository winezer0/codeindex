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

注意：这是"轻量级"数据流——不做过程间分析（跨函数 taint 追踪在大型代码库上不可行），而是在检测到 taint 传播进入另一个函数时在该函数的 entry 点打一个"可能被 taint 调用"的 Meta 标记。


## 1. 概述

`dataflow` 包实现了 CPG-lite（Code Property Graph 简化版）数据流分析原语。codeindex MCP 当前只公开规则无关的 `flow_between`；模式批量查询仍是包内能力，后续将由多源到多目标的节点 ID 查询替代。

基于图中的 `EdgeValueFlow` / `EdgeArgOf` / `EdgeReturnsTo` 三种边进行 BFS 遍历，回答两个核心问题：

1. **flow_between(source, sink)** — 两个符号之间存在哪些数据流路径
2. **TaintPaths(source_pattern, sink_pattern)** — 包内模式批量查询，不属于 codeindex MCP 审计工具

## 2. 文件结构

| 文件 | 行数 | 职责 |
|------|------|------|
| `dataflow.go` | 579 | 核心 BFS 引擎、模式解析、候选解析、TaintPaths |
| `refine.go` | 269 | CFG 回溯定义分析（reaching definitions）精化 |
| `dataflow_test.go` | 226 | BFS + 模式匹配测试 |
| `refine_test.go` | 318 | CFG 精化测试 |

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

| 边类型 | 语义 | 方向 |
|--------|------|------|
| `EdgeValueFlow` | 过程内值流动（def → use） | source → consumer |
| `EdgeArgOf` | 实参 → 被调用函数形参 | argument → callee param |
| `EdgeReturnsTo` | 被调用函数返回值 → 调用者赋值 | callee → assignment |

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

每条边的置信度由 `graph.EdgeTierScore(origin, kind)` 计算，基于边的 Origin 层级（如 `ast_resolved` > `ast_inferred` > `heuristic`）。整条路径的置信度是各边置信度的**几何平均**——任何一条弱边都会拉低整体分数。

### 3.5 模式解析 (`dataflow.go:316-358`)

支持的语法：

| 语法 | 语义 |
|------|------|
| `"Name"` | 大小写不敏感子串匹配 |
| `"exact:Name"` | 精确名称匹配 |
| `"name:foo"` | 大小写不敏感子串匹配（显式） |
| `"path:cmd/"` | 文件路径前缀匹配 |
| `"kind:function"` | 节点类型过滤 |
| `"name=foo kind=method"` | 多子句 AND 组合 |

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

| 能力 | 状态 |
|------|------|
| 过程内值流动追踪 | ✅ DFS + depth 限制 |
| 过程间调用绑定 (arg_of / returns_to) | ✅ 通过 indexer materialize |
| 模式驱动的源/汇解析 | ✅ 支持 name/path/kind 子句 |
| 到达定义分析精化 | ✅ CFG + reaching defs |
| 路径排序 (置信度 + 长度 + pruned 状态) | ✅ |
| Sink 参数展开 | ✅ 函数 sink 自动包含参数 |
| 边来源层级过滤 (minTier) | ✅ |
| CFG 缓存 (FIFO) | ✅ 容量 40 |

### 7.2 未实现 / 局限

| 局限 | 说明 |
|------|------|
| **反向流** | 仅支持正向遍历 (source→sink)，不支持"这个值从哪来"的反向查询 |
| **别名分析** | 不追踪指针/引用的别名关系 |
| **别名敏感到达定义** | reaching defs 是流不敏感的 |
| **跨过程精化** | Refiner 仅对同函数内的 value_flow 边做 CFG 验证，arg_of/returns_to 边不精化 |
| **语言支持** | CFG 构建依赖 `cfg.SupportedLanguage()`，受限于已实现的语言 |
| **循环处理** | visited 集合防环，但循环内多次迭代的语义未建模 |
| **条件分支** | 不区分条件真/假分支的数据流路径 |
| **无 memo化 DFS** | 注释提到 (node, depth) memoization 可优化但未实现 |
| **无路径剪枝** | 除 depth 限制外无启发式剪枝 |

## 8. 测试覆盖

| 测试 | 场景 |
|------|------|
| `TestEngine_FlowBetween_Direct` | 单跳直连 |
| `TestEngine_FlowBetween_MultiHop` | 3 跳多类型混合 (value_flow + arg_of + returns_to) |
| `TestEngine_FlowBetween_NoPath` | 无路径 |
| `TestEngine_FlowBetween_DepthBound` | 深度限制 |
| `TestEngine_FlowBetween_MultiplePaths` | 菱形图多路径 |
| `TestEngine_FlowBetween_IgnoresNonDataflow` | 非数据流边过滤 |
| `TestEngine_FlowBetween_SelfPath` | 自环 |
| `TestEngine_TaintPaths_PatternMatch` | 模式匹配 + 多跳 |
| `TestEngine_TaintPaths_RanksByLength` | 长度排序 |
| `TestRefinerConfirmsTrueFlow` | 真流确认 |
| `TestRefinerConfirmsChainedFlow` | 链式流确认 |
| `TestRefinerPrunesStaleFlow` | 过期流剪枝 |
| `TestRefinerRanksConfirmedAbovePruned` | confirmed 排序优先 |
| `TestRefinerConfirmsPositionalParamFlow` | 位置参数处理 |
| `TestRefinerSinksPrunedBelowLongerConfirmed` | pruned 路径下沉 |
| `TestRefinerCachesPerFunctionCFG` | CFG 缓存 |
| `TestRefinerLeavesOutOfScopeHopsUnmarked` | 越界边不标记 |
| `TestRefinerSurvivesResolverFailure` | 源码解析失败容错 |
| `TestSplitBindingID` | Binding ID 解析 |

## 9. 总结

`dataflow` 包是 gortex 的**轻量级 CPG 数据流引擎**，实现了：

- **核心**: 基于三种数据流边的 DFS 路径发现
- **精化**: CFG-backed reaching definitions 验证（确认/剪枝）
- **接口**: 模式驱动的源/汇解析 + BFS 路径追踪

作为 MCP 工具的后端，它在"重构安全性检查"和"安全污点追踪"场景下提供了实用能力。CFG 精化层是其相对于简单图遍历的核心差异化——能区分"真正的数据流"和"提取时的过期边"。
