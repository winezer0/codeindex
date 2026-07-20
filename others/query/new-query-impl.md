# internal/query 包实施文档

> 代码审计（SAST）查询层。基于 `graph_store` 抽象，双入口接受 SQLite 数据库文件或内存图，覆盖代码流/数据流/类型层级/依赖闭包/死代码/热点/可视化等 SAST 审计场景。

---

## 1. 目标与范围

### 1.1 设计目标

| 目标 | 实现方式 |
|---|---|
| 传入 SQLite 数据库文件查询 | 便利构造 `NewFromSQLite(path)` |
| 传入内存图查询 | 主构造 `New(g graph_store.Store)`（内存/SQLite/OverlaidView 通用） |
| 接口化，后续可换后端 | 全部查询经 `graph_store.Store`/`Reader` + 30 个可选接口断言 |
| SAST 代码审计全场景 | 代码流/数据流/类型层级/依赖闭包/死代码/热点/入口点/可视化 |
| 零 search/rerank 重依赖 | 不引入任何外部 search/embedding 包；符号搜索用 graph 层原生 `SymbolSearcher` |
| 零向量搜索 | 向量搜索对审计弱相关且主仓库已"刻意删除"embedding 产出，本包不实现 |
| enhance 可选集成 | boundary/zeroedge/concurrency 默认不 import，`Enable*()` 方法开启时才集成 |

### 1.2 不做范围（明确排除）

- **向量相似搜索**：不实现 `SearchByVector`。主仓库 indexer 已"刻意删除"embedding 产出（[indexer_compare_report.md:41](file:///internal/indexer/indexer_compare_report.md)），图里无预存向量可查。若未来恢复 embedding 流水线，可经 `VectorSearcher` 接口补充，不影响本包核心。
- **LLM/RAG 集成**：不接入大模型。本包是给人看的代码审计工具，不是 LLM 上下文检索器。
- **索引构建**：本包只查询不构建。索引由 indexer 负责，本包消费已落库的图。
- **直连 SQL**：本包零 SQL。所有数据访问经 `graph_store` 接口；SQL 性能收益通过后端实现可选接口获得，query 层一行 SQL 都不写。

### 1.3 依赖边界

| 依赖 | 状态 | 说明 |
|---|---|---|
| `internal/graph/graph_store` | 必须 | 唯一数据边界，提供 Store/Reader + 30 个可选接口 |
| `internal/parser/basetypes` | 必须 | 节点/边类型定义 |
| `internal/audit` | 必须（仅 auditAdapter.go） | 漏洞查找能力接口契约，adapter 实现之；详见 §15 |
| `internal/enhance/boundary` | 可选 | 默认不 import，`EnableBoundary()` 后才集成 |
| `internal/enhance/zeroedge` | 可选 | 同上 |
| `internal/enhance/concurrency` | 可选 | 同上 |
| `gopkg.in/yaml.v3` | 可选 | 仅 `LoadRulesFromYAML` 用；不用文件加载则不 import |
| `internal/search` / `search/rerank` / `search/embedding` | **禁止** | 不引入 |
| `database/sql` | **禁止** | 零 SQL |

---

## 2. 包结构

```
internal/query/
├── new-query-impl.md   // 本文档
├── engine.go           // Engine 核心：构造、Reader 绑定、能力探测、Close
├── search.go           // 符号搜索（FTS BM25，经 SymbolSearcher 接口）
├── codeflow.go         // 代码流查询：Callers/CallChain/Callees/FindUsages
├── dataflow.go         // 数据流查询：ArgFlow/ReturnFlow/ValueFlow/TaintPath
├── hierarchy.go        // 类型层级：Implementations/Ancestors/Overrides/VirtualCallTargets
├── closure.go          // 依赖闭包：ImportClosure/Dependents/ModuleClosure
├── audit.go            // 审计专用：DeadCode/Hotspots/OrphanNodes/EntryPoints/UnresolvedTargets
├── rules.go            // 调用流审计规则：CallFlowRule/RuleResult/AuditReport + MatchCallFlow/MatchCallFlows + LoadRulesFromYAML
├── auditAdapter.go     // internal/audit 接口适配层：AuditAdapter 包装 Engine，实现 Auditor + 可选能力接口（详见 §15）
├── walk.go             // 通用 BFS 骨架：WalkBudgeted（预算+方向+EdgeKinds+可选 boundary）
├── subgraph.go         // SubGraph 结果集 + ToDot/ToMermaid 可视化
├── options.go          // WalkOptions/QueryOptions/AuditOptions/TaintOptions/Direction
├── engine_test.go      // 构造与能力探测测试
├── walk_test.go        // BFS 骨架测试
├── codeflow_test.go    // 代码流测试
├── dataflow_test.go    // 数据流测试（含 TaintPath）
├── hierarchy_test.go   // 类型层级测试
├── closure_test.go     // 依赖闭包测试
├── audit_test.go       // 审计专用测试
├── rules_test.go       // 调用流审计规则测试（含 YAML 加载）
├── auditAdapter_test.go // 适配层测试：验证 AuditAdapter 实现各 audit 接口、Node→NodeRef 映射正确
├── search_test.go      // 符号搜索测试（SQLite 后端，FTS 需要）
└── subgraph_test.go    // 可视化输出测试
```

---

## 3. 核心类型与构造

### 3.1 Engine（engine.go）

```go
// Engine 是代码审计查询引擎。它构建在 graph_store 抽象之上，
// 与具体后端（内存图 / SQLite / OverlaidView）完全解耦。
// 后端只需实现 graph_store.Store 接口即可被查询；
// 若额外实现 graph_store 的可选接口（SymbolSearcher/PageRanker/
// DeadCodeCandidator 等），Engine 会自动启用更强能力。
type Engine struct {
    g  graph_store.Store   // 主图存储
    rd graph_store.Reader  // 只读视图（默认 = g，WithReader 切换 overlay）

    // 可选能力（构造时一次探测，热路径查 nil 判断，零类型断言开销）
    sym  graph_store.SymbolSearcher       // FTS 搜索，nil=降级 FindNodesByNameContaining
    pr   graph_store.PageRanker           // 重要性排序，nil=降级度数排序
    dcc  graph_store.DeadCodeCandidator   // 死代码，nil=降级 Go 层全图扫描
    fsg  graph_store.FileSubGraphReader   // 文件子图批量，nil=逐边
    fe   graph_store.FrontierExpander     // 整层展开，nil=逐节点
    ndeg graph_store.NodeDegreeAggregator // 度数聚合，nil=逐节点
    cht  graph_store.ClassHierarchyTraverser // 类层级遍历，nil=Go 层 BFS

    // 可选 enhance 集成（默认全 false，不 import enhance 包）
    boundaryOn bool
    zeroEdgeOn bool
    concurOn   bool
}

// New 创建查询引擎，传入任意 graph_store.Store 实现。
// 内存图、SQLite Store、OverlaidView 均可。
func New(g graph_store.Store) *Engine

// NewFromSQLite 便利构造：打开 SQLite 文件并包装为引擎。
// 等价于 graph_sqlite.Open(path) 后调 New。
// 调用方负责 Close（关库）。
func NewFromSQLite(path string) (*Engine, error)

// WithReader 返回浅克隆，切换到指定只读视图（overlay 感知查询用）。
// 所有查询走 e.rd；构造后默认 rd=g。
func (e *Engine) WithReader(r graph_store.Reader) *Engine

// Reader 返回当前绑定的只读视图。
func (e *Engine) Reader() graph_store.Reader

// Store 返回底层 Store（供高级用户直接访问）。
func (e *Engine) Store() graph_store.Store

// Close 释放底层资源（SQLite 关库等）。内存图为 no-op。
func (e *Engine) Close() error
```

### 3.2 能力探测（构造时一次）

```go
func New(g graph_store.Store) *Engine {
    e := &Engine{g: g, rd: g}
    if s, ok := g.(graph_store.SymbolSearcher); ok { e.sym = s }
    if p, ok := g.(graph_store.PageRanker); ok { e.pr = p }
    if d, ok := g.(graph_store.DeadCodeCandidator); ok { e.dcc = d }
    if f, ok := g.(graph_store.FileSubGraphReader); ok { e.fsg = f }
    if f, ok := g.(graph_store.FrontierExpander); ok { e.fe = f }
    if n, ok := g.(graph_store.NodeDegreeAggregator); ok { e.ndeg = n }
    if c, ok := g.(graph_store.ClassHierarchyTraverser); ok { e.cht = c }
    return e
}
```

**设计要点**：构造时一次类型断言，存进字段。热路径查 `e.sym != nil`，零开销。后端实现哪些可选接口，Engine 自动启用哪些能力，不实现则降级到 Go 层等价实现。

### 3.3 enhance 可选集成

```go
// EnableBoundary 开启认知边界标记。BFS 中调 enhance/boundary.ClassifyDroppedTarget，
// 标记动态派发/未解析/外部/stub 边界，LowerBoundCaveat 标记结果为下限。
// 开启后本包才 import enhance/boundary。
func (e *Engine) EnableBoundary()

// EnableZeroEdge 开启空结果分类。空查询结果附带 enhance/zeroedge.CaveatForZeroEdge，
// 区分"未使用"vs"提取缺失"。
func (e *Engine) EnableZeroEdge()

// EnableConcurrency 开启并发注解。Callers 结果附带 enhance/concurrency.ClassifyConcurrency，
// 标记符号是否锁保护/跨并发边界。
func (e *Engine) EnableConcurrency()
```

**默认全关闭**：不开时 query 包核心零 enhance 依赖，用户按需开启。

---

## 4. SAST 审计能力清单

### 4.1 代码流查询（codeflow.go）

| 方法 | 功能 | 实现路径 | 边类型 |
|---|---|---|---|
| `Callers(symbolID, opts)` | 谁调用了 X（反向调用链） | 反向 BFS，优先 `e.fe.ExpandFrontier(false,...)`，降级逐节点 `GetInEdges` | EdgeCalls/EdgeInstantiates |
| `CallChain(symbolID, opts)` | X 调用了谁（正向调用链） | 正向 BFS，优先 `e.fe.ExpandFrontier(true,...)`，降级 `GetOutEdges` | EdgeCalls |
| `Callees(symbolID)` | 直接被调用方（1 跳） | `GetOutEdges` 过滤 EdgeCalls | EdgeCalls |
| `FindUsages(symbolID, opts)` | 全部使用方 | 反向 BFS 多种边 | EdgeCalls/References/Instantiates/Implements/Extends/Reads/Writes |
| `CallChainBidirectional(symbolID, depth)` | 双向调用链 | 正反 BFS 合并 | EdgeCalls |

### 4.2 数据流查询（dataflow.go）—— SAST 核心

| 方法 | 功能 | 实现路径 | 边类型 |
|---|---|---|---|
| `ArgFlow(paramID, opts)` | 参数流向（实参→被调参数→...） | 正向 BFS | EdgeArgOf + EdgeValueFlow |
| `ReturnFlow(callID, opts)` | 返回值流（被调返回→调用方→...） | 正向 BFS | EdgeReturnsTo + EdgeValueFlow |
| `ValueFlow(symbolID, opts)` | 函数内值流追踪 | 双向 BFS | EdgeValueFlow |
| `ReadsWrites(symbolID, opts)` | 变量读写审计 | 双向 BFS | EdgeReads + EdgeWrites |
| `TaintPath(sourceID, sinkID, opts)` | **source→sink 污染传播路径** | 双向 BFS 交集 / 正向 BFS 命中 sink | EdgeValueFlow+EdgeArgOf+EdgeReturnsTo+EdgeCalls |
| `FullDataContext(funcID)` | 函数完整数据上下文 | 邻域 BFS | EdgeValueFlow+EdgeArgOf+EdgeReturnsTo+EdgeReads+EdgeWrites |

**数据流边已在图里**：[indexer/dataflow.go:18-37](file:///internal/indexer/dataflow.go) 的 `Materialize dataflow parameters` 已在 `runPostParsePasses` 阶段产出 EdgeArgOf/EdgeReturnsTo；[go_function_shape.go:44-45](file:///internal/parser/languages/go_function_shape.go) 产出 EdgeValueFlow（CPG-lite intra-procedural dataflow）。查询层只需沿边 BFS。

**TaintPath 实现要点**：从 source 沿 `{EdgeValueFlow, EdgeArgOf, EdgeReturnsTo, EdgeCalls}` 正向 BFS，命中 sink 即返回路径。跨函数传播经 EdgeArgOf（实参→被调参数）与 EdgeReturnsTo（返回值→调用方）桥接。若 boundary 开启，动态派发目标标 LowerBound（污染路径可能为下限）。

### 4.3 类型层级查询（hierarchy.go）

| 方法 | 功能 | 实现路径 | 边类型 |
|---|---|---|---|
| `Implementations(interfaceID, opts)` | 接口的所有实现 | 优先 `e.cht.ClassHierarchyTraverse`，降级 Go 层 BFS | EdgeImplements |
| `Ancestors(typeID, opts)` | 父类型链 | BFS | EdgeExtends + EdgeImplements |
| `Descendants(typeID, opts)` | 子类型链 | 反向 BFS | EdgeExtends + EdgeImplements |
| `Overrides(methodID, opts)` | 方法的重写链 | BFS | EdgeOverrides |
| `OverriddenBy(methodID, opts)` | 被哪些方法重写 | 反向 BFS | EdgeOverrides |
| `VirtualCallTargets(callID, opts)` | **虚调用的可能目标集** | `GetOutEdges` 拿静态类型 + `ClassHierarchyTraverse` 拿子类实现，交集 | EdgeCalls + EdgeImplements/EdgeOverrides |

**VirtualCallTargets 是 SAST 关键**：动态派发的目标集需联合调用边与类型层级边解析。query 层做这个编排。

### 4.4 依赖闭包查询（closure.go）

| 方法 | 功能 | 边类型 |
|---|---|---|
| `ImportClosure(fileIDs, opts)` | 文件的传递依赖闭包 | EdgeImports + EdgeCalls + EdgeDependsOnModule |
| `Dependents(fileID, opts)` | 谁依赖了这个文件（反向闭包） | 上述反向 |
| `ModuleClosure(moduleID, opts)` | 模块依赖闭包 | EdgeDependsOnModule |

### 4.5 审计专用查询（audit.go）

本节分两类：**固定查询**（参数化但逻辑固定）与**规则驱动查询**（调用流审计，规则外部传入）。

#### 4.5.1 固定查询（逻辑固定，参数化）

| 方法 | 功能 | 实现路径 |
|---|---|---|
| `DeadCode(opts)` | 死代码候选 | 优先 `e.dcc.DeadCodeCandidates`，降级 Go 层全图扫描（无入边节点） |
| `Hotspots(opts)` | 热点节点（高影响） | 优先 `e.pr.PageRank`，降级 `e.ndeg` 度数排序 |
| `OrphanNodes(opts)` | 零出边/零入边节点 | `e.ndeg.NodeDegreeCounts` 找 InCount=0 或 OutCount=0 |
| `EntryPoints(opts)` | 入口点节点 | 查 `Meta["entry_point_kind"]` 非空（entrypoints 打的标） |
| `UnresolvedTargets(opts)` | 未解析目标报告 | 扫 `UNRS::`/`ext::`/`grpc::` 前缀节点 |
| `ConnectivityReport()` | 连通性健康报告 | `e.ndeg` 聚合 + 可选 zeroedge 分类 |

**死代码的审计定位**（详见 §8）：不是"找漏洞"工具，是"攻击面收敛 + 复活路径排查 + 修复完整性核查"的编排起点。

#### 4.5.2 规则驱动查询（调用流审计，规则外部传入）

审计规则是**查询参数的容器，不是引擎**。query 主要实现查询功能；规则让"入口→sink"这类常见审计意图写成一条数据、存进 YAML、批量跑。没有接口、没有框架、没有 DSL。

| 方法 | 功能 | 实现路径 |
|---|---|---|
| `MatchCallFlow(rule)` | 按单条 `CallFlowRule` 查询调用流 | 规则解析 Seed/Target → 复用 `WalkBudgeted` BFS（§4.7）→ `SubGraph` |
| `MatchCallFlows(rules)` | 批量执行规则，结果聚合到 `AuditReport` | 循环调 `MatchCallFlow`，每条规则一条 `RuleResult` |
| `LoadRulesFromYAML(path)` | 从 YAML 文件加载规则集 | `yaml.v3` 解析，零规则校验（只做反序列化） |

**`MatchCallFlow` 执行逻辑**（最简，无分支爆炸）：

```
1. 解析 Seed：精确名 FindNodesByName → 无匹配则子串 FindNodesByNameContaining → 是节点 ID 则 GetNode
2. 解析 Target（可空）：同上
3. Target 非空：从 Seed 沿 EdgeCalls 正向（forward）或反向（backward）BFS，命中 Target 即止，返回路径
4. Target 空：展开 Seed 的调用信息（forward=被调用方，backward=调用方），返回 SubGraph
5. 边类型固定 EdgeCalls/EdgeInstantiates（不暴露给规则，保持简单）
```

**三个典型审计场景直接映射**：

| 审计意图 | 规则 | 等价底层方法 |
|---|---|---|
| 查找指定入口方法的调用信息 | `{Seed:入口, Direction:forward, Target:""}` | `CallChain` |
| 查询指定危险方法的被调用信息 | `{Seed:危险方法, Direction:backward, Target:""}` | `Callers` |
| 输入函数节点查符合条件的方法们 | `{Seed:函数, Direction:forward, Target:危险方法}` | BFS 命中路径 |

**为何不做 AuditRule 接口/PatternRule/RunAudit 编排**：那会让 query 变成规则引擎，违背"主要实现查询功能"的定位。`CallFlowRule` 只是 `Callers`/`CallChain` 的参数化外壳，执行仍走 Engine 的 BFS，规则本身不含逻辑。

### 4.6 符号搜索（search.go）—— 经 graph 层接口，零重依赖

| 方法 | 功能 | 实现路径 |
|---|---|---|
| `SearchByName(query, limit)` | 按名搜索 | 优先 `e.sym.SearchSymbols`（FTS BM25），降级 `FindNodesByNameContaining` |
| `FindExact(name)` | 精确名查询 | `FindNodesByName` |
| `SearchSymbolsRanked(query, limit)` | 搜索+按 PageRank 重排 | `e.sym.SearchSymbols` + `e.pr.PageRank` 联合 |

**后端不支持 FTS 时**（如内存图）：`e.sym == nil`，降级到 `FindNodesByNameContaining` 子串匹配。功能可用但精度低，测试时用 SQLite 后端跑 FTS 用例。

### 4.7 通用 BFS 骨架（walk.go）

```go
// WalkBudgeted 是所有图遍历查询的底层骨架。
// 支持指定：起点集合、边类型过滤、方向、token 预算（防止全图爆炸）、
// 节点数上限、测试边排除、工作区 scope。
// 返回 SubGraph 结果集。
func (e *Engine) WalkBudgeted(seeds []string, opts WalkOptions) *SubGraph
```

**实现要点**：
- 优先用 `e.fe.ExpandFrontier(ids, forward, kinds, limit)` 批量展开整层（[iface_optional.go:1187](file:///internal/graph/graph_store/iface_optional.go)），降级逐节点 `GetOutEdges/GetInEdges`
- 可选 boundary 集成：`e.boundaryOn` 为 true 时，每个 dropped target 调 `boundary.ClassifyDroppedTarget`，记入 `SubGraph.Boundaries`
- token 预算：累计节点 Meta 大小超预算则截断，置 `SubGraph.Truncated=true`

### 4.8 结果与可视化（subgraph.go）

```go
type SubGraph struct {
    Nodes      []*basetypes.Node
    Edges      []*basetypes.Edge
    Boundaries []boundary.EpistemicBoundary  // e.boundaryOn 时填充
    Caveat     *zeroedge.ZeroEdgeCaveat      // e.zeroEdgeOn 且空结果时填充
    Truncated  bool                          // 是否触及预算上限
    LowerBound bool                          // 是否因动态派发边界导致结果为下限
}

func (s *SubGraph) ToDot() string              // graphviz DOT 输出
func (s *SubGraph) ToMermaid() string          // Mermaid 流程图输出
func (s *SubGraph) FilterByMinTier(t int) *SubGraph  // 按置信度过滤
func (s *SubGraph) FilterSpeculative() *SubGraph     // 滤除 speculative 边
```

---

## 5. 配置类型（options.go）

```go
type Direction int
const (
    Forward Direction = iota
    Backward
    Both
)

type WalkOptions struct {
    EdgeKinds    []basetypes.EdgeKind  // 空=所有边
    Direction    Direction             // Forward/Backward/Both
    MaxDepth     int                   // 0=无限制
    MaxNodes     int                   // 节点预算上限（0=无限制）
    ExcludeTests bool                  // 排除测试边
    WorkspaceID  string                // 工作区 scope（空=全局）
}

type AuditOptions struct {
    NodeKinds       []basetypes.NodeKind
    MinFanIn        int
    WithoutTests    bool
    IncludeExternal bool
    DeadCodeRules   map[basetypes.NodeKind][]basetypes.EdgeKind  // 死代码入边白名单
}

type TaintOptions struct {
    EdgeKinds    []basetypes.EdgeKind  // 默认 {EdgeValueFlow,EdgeArgOf,EdgeReturnsTo,EdgeCalls}
    MaxDepth     int
    MaxNodes     int
    WorkspaceID  string
}
```

### 5.4 调用流审计规则（rules.go）

审计规则是**查询参数的容器，不是引擎**。`CallFlowRule` 描述一次基于调用流的查询意图，执行仍走 `Engine.MatchCallFlow` 的 BFS。规则可从 YAML 加载，让审计规则集脱离 Go 代码修改/共享。

```go
// CallFlowRule 描述一次基于调用流的审计查询。
// 它只是查询参数的容器，不是引擎——执行仍走 Engine.MatchCallFlow 的 BFS。
// Seed/Target 是方法名或节点 ID；Direction 决定 BFS 方向；Target 空时只展开 Seed 调用信息。
type CallFlowRule struct {
    Name      string    `yaml:"name"`      // 规则名（报告标识用）
    Seed      string    `yaml:"seed"`      // 起点：方法名或节点 ID
    Direction Direction `yaml:"direction"` // forward=Seed 调用了谁；backward=谁调用了 Seed
    Target    string    `yaml:"target"`    // 目标方法名/ID；空=不限定，只展开 Seed 调用信息
    MaxDepth  int       `yaml:"max_depth"` // 0=默认上限
}

// RuleResult 是单条规则的执行结果。
type RuleResult struct {
    Rule     CallFlowRule
    SubGraph *SubGraph  // 命中子图；Target 非空时为路径，空时为 Seed 调用信息展开
    Hit      bool       // Target 非空时：是否命中 Target；Target 空时：恒 true
    Err      error      // 执行错误（如 Seed 解析失败）
}

// AuditReport 是 MatchCallFlows 的聚合结果。
type AuditReport struct {
    Results []RuleResult
}
```

**YAML 形态**：

```yaml
rules:
  - name: 入口调用面
    seed: main
    direction: forward
    target: ""
    max_depth: 8
  - name: 危险函数被谁调用
    seed: exec.Command
    direction: backward
    target: ""
  - name: handler 可达危险函数
    seed: handleRequest
    direction: forward
    target: exec.Command
    max_depth: 10
```

**设计约束**：
- `CallFlowRule` 字段固定 5 个，不扩展成嵌套选择器（保持简单）。
- 边类型固定 `EdgeCalls`/`EdgeInstantiates`，不暴露给规则（避免 DSL 化）。
- `LoadRulesFromYAML` 只做反序列化，零规则校验——校验由调用方或 `MatchCallFlow` 执行时自然暴露（Seed 找不到返回 Err）。
- 不提供 `SaveRulesToYAML`（规则集由人工或外部工具编写，query 只读不写）。

---

## 6. 数据流边类型与 SAST 场景映射

| SAST 场景 | 起点边类型 | 终点边类型 | 跨函数桥接 | 对应方法 |
|---|---|---|---|---|
| 污染传播 source→sink | EdgeValueFlow | EdgeValueFlow | EdgeArgOf（实参入）+ EdgeReturnsTo（返回出） | TaintPath |
| 参数来源追踪 | EdgeArgOf（反向） | EdgeValueFlow | EdgeReturnsTo | ArgFlow |
| 返回值去向追踪 | EdgeReturnsTo | EdgeValueFlow | EdgeArgOf | ReturnFlow |
| 函数内值流 | EdgeValueFlow | EdgeValueFlow | 无（函数内） | ValueFlow |
| 变量读写审计 | EdgeReads/EdgeWrites | 同 | 无 | ReadsWrites |
| 调用链回溯 | EdgeCalls（反向） | EdgeCalls | 无 | Callers |
| 虚调用目标解析 | EdgeCalls + EdgeImplements | EdgeOverrides | 类型层级 | VirtualCallTargets |

**数据流边产出证据**：
- `EdgeValueFlow`：[go_function_shape.go:44-45](file:///internal/parser/languages/go_function_shape.go) "CPG-lite intra-procedural dataflow"，函数内值流
- `EdgeArgOf`/`EdgeReturnsTo`：[indexer/dataflow.go:18-37](file:///internal/indexer/dataflow.go) `Materialize dataflow parameters`，在 `runPostParsePasses` 阶段产出

---

## 7. enhance 可选集成与能力降级

### 7.1 enhance 集成表

| enhance 包 | 集成方式 | 启用方法 | 填充字段 | 审计价值 |
|---|---|---|---|---|
| `boundary` | WalkBudgeted 内调 `ClassifyDroppedTarget` | `EnableBoundary()` | `SubGraph.Boundaries`/`LowerBound` | 防审计过度自信（动态派发目标统计为下限） |
| `zeroedge` | 空结果时调 `CaveatForZeroEdge` | `EnableZeroEdge()` | `SubGraph.Caveat` | 区分"死代码"vs"提取缺失" |
| `concurrency` | Callers 结果附带 `ConcurrencyAnnotation` | `EnableConcurrency()` | `SubGraph.CallerNotes` | 并发安全审计 |

### 7.2 后端能力降级表

| 能力 | 后端实现接口 | 后端不支持时降级 |
|---|---|---|
| 符号搜索 | `SymbolSearcher` | `FindNodesByNameContaining` 子串匹配（精度低） |
| 死代码 | `DeadCodeCandidator` | Go 层全图扫描无入边节点 |
| 热点排序 | `PageRanker` | `NodeDegreeAggregator` 度数排序 |
| 文件子图 | `FileSubGraphReader` | 逐节点 `GetOutEdges/GetInEdges` |
| BFS 批量 | `FrontierExpander` | 逐节点 `GetOutEdges/GetInEdges` |
| 度数聚合 | `NodeDegreeAggregator` | 逐节点数边 |
| 类层级 | `ClassHierarchyTraverser` | Go 层 BFS EdgeImplements/EdgeExtends |

**降级原则**：功能不丢失，仅性能下降。内存图后端多数可选接口未实现，但查询功能仍可用（逐节点路径）；SQLite 后端实现了全部可选接口，性能最优。

---

## 8. 死代码的审计定位

死代码检测在 SAST 审计中的四个用途：

| 用途 | 审计动作 | 价值 |
|---|---|---|
| 攻击面收敛 | 死代码候选 → 人工确认"是否真死" → 真死的从攻击面移除 | 缩小审计范围 |
| 复活路径排查 | 死代码候选 → 反查是否有框架入口/反射/动态派发指向它 | 发现"静态死但动态活"的隐藏攻击面 |
| 意图背离信号 | 危险函数（sink）成死代码 → 追问"为何没删/是否会被回退启用" | 发现安全控制退化 |
| 修复完整性核查 | 漏洞修复后，旧危险代码是否成死代码 → 若仍可达则修复不完整 | 验证修复有效性 |

**协同编排**：死代码候选 ∩ `EntryPoints` = "框架活路径上的死代码"（高危）；∩ `boundary.LowerBoundCaveat` = 动态派发目标（死判断不可信）；∩ `zeroedge.ZeroEdgePossibleExtractionGap` = 提取缺失（不删）。

---

## 9. 实现步骤

按依赖顺序分阶段实现，每阶段配套测试。

### 阶段 1：骨架（engine.go + options.go + walk.go + subgraph.go）

| 步骤 | 内容 | 验收 |
|---|---|---|
| 1.1 | 实现 `Engine` 结构体、`New`/`NewFromSQLite`/`WithReader`/`Reader`/`Store`/`Close` | 构造内存图与 SQLite 双后端通过 |
| 1.2 | 实现能力探测（7 个可选接口断言） | 断言结果与后端实际能力一致 |
| 1.3 | 定义 `WalkOptions`/`AuditOptions`/`TaintOptions`/`Direction` | 编译通过 |
| 1.4 | 实现 `WalkBudgeted` BFS 骨架（优先 FrontierExpander，降级逐节点） | 内存图 BFS 基础用例通过 |
| 1.5 | 实现 `SubGraph` + `ToDot`/`ToMermaid`/`FilterByMinTier`/`FilterSpeculative` | DOT/Mermaid 输出格式正确 |

### 阶段 2：代码流（codeflow.go）

| 步骤 | 内容 | 验收 |
|---|---|---|
| 2.1 | `Callees`（1 跳 GetOutEdges） | 直接调用方返回正确 |
| 2.2 | `Callers`（反向 BFS） | 反向调用链正确 |
| 2.3 | `CallChain`（正向 BFS） | 正向调用链正确 |
| 2.4 | `FindUsages`（多边类型反向 BFS） | 使用方含 References/Instantiates 等 |
| 2.5 | `CallChainBidirectional` | 双向合并正确 |

### 阶段 3：数据流（dataflow.go）—— SAST 核心

| 步骤 | 内容 | 验收 |
|---|---|---|
| 3.1 | `ValueFlow`（EdgeValueFlow 双向 BFS） | 函数内值流追踪正确 |
| 3.2 | `ArgFlow`（EdgeArgOf 正向 BFS） | 实参→被调参数追踪正确 |
| 3.3 | `ReturnFlow`（EdgeReturnsTo 正向 BFS） | 返回值→调用方追踪正确 |
| 3.4 | `ReadsWrites`（EdgeReads/EdgeWrites 双向） | 变量读写审计正确 |
| 3.5 | `TaintPath`（source→sink 正向 BFS 命中） | **跨函数污染传播路径正确** |
| 3.6 | `FullDataContext`（邻域 BFS） | 函数完整数据上下文正确 |

### 阶段 4：类型层级（hierarchy.go）

| 步骤 | 内容 | 验收 |
|---|---|---|
| 4.1 | `Ancestors`/`Descendants`（EdgeExtends+EdgeImplements） | 继承链正确 |
| 4.2 | `Implementations`（优先 ClassHierarchyTraverse） | 接口实现集正确 |
| 4.3 | `Overrides`/`OverriddenBy`（EdgeOverrides） | 重写链正确 |
| 4.4 | `VirtualCallTargets`（EdgeCalls+类型层级联合） | **虚调用目标集正确** |

### 阶段 5：依赖闭包（closure.go）

| 步骤 | 内容 | 验收 |
|---|---|---|
| 5.1 | `ImportClosure`（EdgeImports+Calls+DependsOnModule） | 传递依赖闭包正确 |
| 5.2 | `Dependents`（反向闭包） | 反向依赖正确 |
| 5.3 | `ModuleClosure`（EdgeDependsOnModule） | 模块闭包正确 |

### 阶段 6：审计专用（audit.go）

| 步骤 | 内容 | 验收 |
|---|---|---|
| 6.1 | `DeadCode`（优先 DeadCodeCandidator，降级 Go 层） | 死代码候选正确 |
| 6.2 | `Hotspots`（优先 PageRanker，降级度数） | 热点排序正确 |
| 6.3 | `OrphanNodes`（NodeDegreeAggregator） | 零度节点正确 |
| 6.4 | `EntryPoints`（Meta["entry_point_kind"] 非空） | 入口点正确 |
| 6.5 | `UnresolvedTargets`（前缀扫描） | 未解析目标报告正确 |
| 6.6 | `ConnectivityReport` | 连通性健康报告正确 |

### 阶段 6b：调用流审计规则（rules.go）

| 步骤 | 内容 | 验收 |
|---|---|---|
| 6b.1 | `CallFlowRule`/`RuleResult`/`AuditReport` 类型定义 | 编译通过 |
| 6b.2 | `MatchCallFlow`（Seed/Target 解析 + 复用 WalkBudgeted） | 三个典型场景（入口调用面/危险函数被调/可达路径）通过 |
| 6b.3 | `MatchCallFlows`（批量聚合） | 多规则聚合到 AuditReport 正确 |
| 6b.4 | `LoadRulesFromYAML`（yaml.v3 反序列化） | YAML 加载与字段映射正确 |

### 阶段 6c：audit 接口适配层（auditAdapter.go，依赖 §15 接口包先行落地）

| 步骤 | 内容 | 验收 |
|---|---|---|
| 6c.1 | 落地 `internal/audit` 包：types.go（NodeRef/Path/Finding/FindOptions）+ interfaces.go（Auditor + 9 可选接口） | 编译通过、零下游依赖（`go list -deps ./internal/audit/` 不含 graph_store/query） |
| 6c.2 | `AuditAdapter` 结构体 + `NewAuditAdapter` + `toNodeRef` 映射函数 | 编译通过 |
| 6c.3 | 实现 `Auditor.ResolveNode`（三级解析） | 节点解析正确 |
| 6c.4 | 实现 9 个可选接口方法（映射表 §15.4） | 每方法结果与底层 Engine 一致（Node→NodeRef 映射正确） |
| 6c.5 | 能力探测测试：`AuditAdapter` 满足全部接口类型断言 | `_, ok := a.(audit.TaintPathFinder)` 等全 true |

### 阶段 7：符号搜索（search.go）

| 步骤 | 内容 | 验收 |
|---|---|---|
| 7.1 | `FindExact`（FindNodesByName） | 精确名查询正确 |
| 7.2 | `SearchByName`（优先 SymbolSearcher，降级子串） | FTS 与降级路径均正确 |
| 7.3 | `SearchSymbolsRanked`（+ PageRank 重排） | 重排结果正确 |

### 阶段 8：enhance 可选集成

| 步骤 | 内容 | 验收 |
|---|---|---|
| 8.1 | `EnableBoundary` + WalkBudgeted 集成 | 边界标记与 LowerBound 正确 |
| 8.2 | `EnableZeroEdge` + 空结果集成 | Caveat 分类正确 |
| 8.3 | `EnableConcurrency` + Callers 集成 | 并发注解正确 |

### 阶段 9：集成测试与文档

| 步骤 | 内容 | 验收 |
|---|---|---|
| 9.1 | 双后端集成测试（内存图 + SQLite） | 双后端结果一致 |
| 9.2 | overlay 感知测试（WithReader + OverlaidView） | overlay 查询正确 |
| 9.3 | 端到端审计场景测试（source→sink 完整流程） | TaintPath 端到端通过 |

---

## 10. 测试策略

### 10.1 后端选择

| 测试类型 | 后端 | 理由 |
|---|---|---|
| BFS/遍历单元测试 | **内存图** | 毫秒级、无 IO、可构造精确图结构 |
| 符号搜索测试 | **SQLite** | FTS5 需 SQLite 后端 |
| 死代码/热点测试 | **双后端** | 验证接口路径与降级路径一致 |
| overlay 感知测试 | **内存图 + OverlaidView** | 验证 WithReader 切换 |
| 端到端审计测试 | **SQLite** | 模拟真实审计场景 |

### 10.2 测试图构造

每个测试文件构造**最小可复现图**：
- `codeflow_test.go`：A→B→C 调用链 + D 独立节点
- `dataflow_test.go`：source→param→func→return→sink 污染路径
- `hierarchy_test.go`：Interface←Impl1/Impl2 + Base←Derived + override 链
- `closure_test.go`：file→import→import 传递依赖
- `audit_test.go`：含死代码节点 + 高入度热点 + entry_point_kind 标记节点

### 10.3 验收准则

| 准则 | 要求 |
|---|---|
| 编译 | `go build ./internal/query/...` 零错误 |
| vet | `go vet ./internal/query/...` 零警告 |
| 测试 | `go test ./internal/query/ -count=1` 全绿 |
| 依赖 | `go list -deps ./internal/query/` 不含 `search/`、`search/rerank`、`search/embedding`、`database/sql` |
| 文件行数 | 每文件 ≤400 行（AGENTS.md 规则 1） |
| 公开注释 | 公开函数中文注释（AGENTS.md 规则 3） |

---

## 11. 与参考代码 query 包的关系

| 参考代码 query 包 | 本包处置 |
|---|---|
| `cosine_refine.go`（向量精排） | **不复制**。向量搜索对审计弱相关，主仓库已删 embedding 产出 |
| `engine.go` 的 SearchProvider/searchProvider/rerank 字段 | **不复制**。不引入 search/rerank |
| `engine.go` 的 SearchSymbols*/gatherBackendCandidates | **重写为经 SymbolSearcher 接口**，不依赖 search 包 |
| `subgraph.go` 的 QueryOptions 7 个 search 字段 | **不复制**。全是 `json:"-"`，删掉不影响 JSON 契约 |
| `walk.go` BFS 骨架 | **参考结构，新写**。去 community/search 字段，加 FrontierExpander 批量优化 |
| `closure.go` ImportClosure | **参考结构，新写** |
| `class_hierarchy.go` | **参考结构，新写**，优先用 ClassHierarchyTraverse 接口 |
| `cross_repo.go` | **参考结构，新写** |
| `engine.go` 的 boundary 集成 | **参考，改为可选**（EnableBoundary 开关） |

**本包是全新编写，不是裁剪复制**。参考代码 query 包作结构参照，但全部代码新写，贴合 SAST 审计场景与当前主仓库的 graph_store 接口面。

---

## 12. SAST 审计场景到方法速查

| SAST 审计场景 | 调用方法 | 数据来源 |
|---|---|---|
| 污点分析（source→sink） | `TaintPath(source, sink)` | EdgeValueFlow+EdgeArgOf+EdgeReturnsTo+EdgeCalls |
| 调用链回溯（谁调用了危险函数） | `Callers(sink)` | EdgeCalls 反向 |
| 影响面评估（改动波及谁） | `CallChain(change)` | EdgeCalls 正向 |
| 虚调用目标集（动态派发风险） | `VirtualCallTargets(call)` | EdgeCalls+EdgeImplements |
| 死代码攻击面收敛 | `DeadCode()` | DeadCodeCandidator |
| 热点识别（核心模块） | `Hotspots()` | PageRanker |
| 入口点审计 | `EntryPoints()` | Meta["entry_point_kind"] 非空 |
| 未解析目标报告 | `UnresolvedTargets()` | 前缀扫描 |
| 模块依赖审计 | `ImportClosure(files)` | EdgeImports+Calls |
| 孤立节点检测 | `OrphanNodes()` | NodeDegreeAggregator |
| 类型逃逸面 | `Implementations(iface)` | EdgeImplements |
| 审计报告输出 | `SubGraph.ToMermaid()` | 可视化 |
| 符号定位 | `SearchByName(query)` | SymbolSearcher FTS |
| 参数来源追踪 | `ArgFlow(param)` | EdgeArgOf |
| 返回值去向 | `ReturnFlow(call)` | EdgeReturnsTo |
| 函数数据上下文 | `FullDataContext(func)` | 邻域 BFS |
| 批量调用流审计（规则集驱动） | `MatchCallFlows(rules)` | `CallFlowRule` → WalkBudgeted BFS |

---

## 13. 难度与工作量评估

| 模块 | 难度 | 工作量 | 说明 |
|---|---|---|---|
| engine.go 核心 | 低 | 0.5 天 | 构造+能力探测+WithReader |
| walk.go BFS 骨架 | 中 | 1 天 | 优先 FrontierExpander，降级逐节点 |
| codeflow.go | 低 | 0.5 天 | 5 方法，WalkBudgeted 薄包装 |
| dataflow.go | 中 | 1 天 | 6 方法，TaintPath 需双向 BFS 交集 |
| hierarchy.go | 低 | 0.5 天 | 6 方法，复用 ClassHierarchyTraverse |
| closure.go | 低 | 0.5 天 | 3 方法 |
| audit.go | 中 | 1 天 | 6 方法，有 graph 层接口兜底 |
| rules.go | 低 | 0.5 天 | `CallFlowRule` 参数化外壳，复用 WalkBudgeted + yaml 反序列化 |
| internal/audit 包 | 低 | 0.5 天 | 4 抽象类型 + 1 核心接口 + 9 可选接口，纯声明零实现 |
| auditAdapter.go | 低 | 1 天 | 包装 Engine + toNodeRef 映射 + 9 接口方法（多为薄包装） |
| search.go | 低 | 0.5 天 | 3 方法，纯接口编排 |
| subgraph.go | 低 | 0.5 天 | ToDot/ToMermaid |
| options.go | 低 | 0.5 天 | 纯类型定义 |
| enhance 集成 | 低 | 0.5 天 | 3 个 Enable 方法 |
| 测试 | 中 | 2.5 天 | 每模块配套 + 适配层能力探测测试 |
| **合计** | **中** | **~11.5 天** | 多数是编排 graph 层接口 |

---

## 14. 关键设计决策

1. **双入口但单一抽象**：`NewFromSQLite` 是便利，`New(Store)` 是本质。所有查询经 `graph_store` 接口，SQLite/内存图/OverlaidView 一套逻辑通用。
2. **能力探测一次制**：构造时探测 7 个可选接口，存进字段。热路径查 nil，零类型断言开销。
3. **数据流一等公民**：EdgeValueFlow/EdgeArgOf/EdgeReturnsTo 已在图里，`TaintPath` 专门做 source→sink 追踪——SAST 招牌能力。
4. **enhance 可选不硬依赖**：boundary/zeroedge/concurrency 默认不 import，`Enable*()` 开启时才集成。核心零 enhance 依赖。
5. **搜索零重依赖**：用 graph 层原生 `SymbolSearcher`，不引入 search/rerank。后端不支持时降级子串匹配。
6. **零向量搜索**：主仓库已删 embedding 产出，图里无预存向量。不实现 `SearchByVector`，未来恢复 embedding 时可经 `VectorSearcher` 接口补充。
7. **可视化内置**：ToDot/ToMermaid 让审计结果直接进报告。
8. **零 SQL**：所有数据访问经接口。SQL 性能收益通过后端实现可选接口获得，query 层一行 SQL 都不写。
9. **审计规则外部化但不引擎化**：`CallFlowRule` 是查询参数的容器（5 字段：Name/Seed/Direction/Target/MaxDepth），执行仍走 Engine 的 BFS。规则可从 YAML 加载让审计规则集脱离代码修改/共享，但不引入 AuditRule 接口/PatternRule/RunAudit 编排——query 主要实现查询功能，不当规则引擎。
10. **接口包 port + adapter 解耦后端**：`internal/audit` 是漏洞查找能力的接口契约包（port），只含抽象类型 `NodeRef`/`Path`/`Finding` 与核心 `Auditor` + 9 可选能力接口，零下游依赖。query 经 `auditAdapter.go` 作为首个 adapter 实现，把图结果映射成抽象类型；其他工具未来实现同套接口即可被审计上层复用。query 原 API 不受影响，适配是独立一层。

---

## 15. 接口包 internal/audit 与 query 适配层

### 15.1 包定位

`internal/audit` 是漏洞查找能力的**接口契约包**（port），只含抽象类型与接口，不含实现。query 是其首个实现（adapter）；其他工具（如外部扫描器 JSON 输出、自研规则引擎结果）未来实现同一套接口即可被审计上层复用。

**依赖边界**：
- `internal/audit` **不依赖** graph_store/parser/query 任何包，零下游耦合
- `query/auditAdapter.go` 依赖 `internal/audit`（实现接口）+ `query.Engine`（底层能力）
- 其他工具的 adapter 只依赖 `internal/audit`

**包结构**：
```
internal/audit/
├── types.go       // 抽象结果类型：NodeRef/Path/Finding/FindOptions
└── interfaces.go  // 核心 Auditor + 可选能力接口
```

### 15.2 抽象结果类型（audit/types.go）

```go
package audit

// NodeRef 是对审计节点的轻量引用，不依赖 graph_store。
// 其他工具把自己的节点映射成 NodeRef 即可参与审计。
type NodeRef struct {
    ID       string  // 节点 ID（工具内部唯一）
    Name     string  // 显示名（方法名/符号名）
    Kind     string  // 节点类型：function/method/class/file/module...
    Location string  // 位置：file:line 或工具自定义格式
}

// Path 是审计路径：一串 NodeRef 表示从起点到终点的链。
type Path struct {
    Nodes []NodeRef  // 有序节点序列
    Kinds []string   // 边类型标签序列（可选，描述每跳性质）
}

// Finding 是单条审计发现。
type Finding struct {
    Rule     string   // 触发规则名
    Severity string   // info/low/medium/high/critical
    Category string   // taint/deadcode/virtual-call/reachability/...
    Subject  NodeRef  // 主体节点
    Path     *Path    // 关联路径（可空，如死代码无路径）
    Message  string   // 人读描述
}

// FindOptions 是查询通用参数。
type FindOptions struct {
    MaxDepth int  // 0=默认上限
    MaxNodes int  // 0=无限制
}
```

### 15.3 接口契约（audit/interfaces.go）

核心 `Auditor` + 可选能力接口，沿用 graph_store 的"实现哪些声明哪些、调用方类型断言取用"模式。

```go
package audit

// Auditor 是漏洞查找工具的核心契约。
// 每个实现至少能解析节点引用；具体查找能力经可选接口扩展，
// 调用方类型断言取用（同 graph_store 模式）。
type Auditor interface {
    // ResolveNode 按名称或 ID 解析为 NodeRef。
    // 找不到返回错误，不返回空 NodeRef。
    ResolveNode(nameOrID string) (NodeRef, error)
}

// TaintPathFinder 做污点传播路径查找（source→sink）。
type TaintPathFinder interface {
    FindTaintPath(source, sink string, opts FindOptions) ([]Path, error)
}

// ReachabilityChecker 检查 source 是否可达 target，返回可达路径。
type ReachabilityChecker interface {
    CheckReachability(source, target string, opts FindOptions) ([]Path, error)
}

// CallerFinder 查找谁调用了指定符号（反向调用链）。
type CallerFinder interface {
    FindCallers(symbol string, opts FindOptions) ([]NodeRef, error)
}

// CalleeFinder 查找指定符号调用了谁（正向调用链）。
type CalleeFinder interface {
    FindCallees(symbol string, opts FindOptions) ([]NodeRef, error)
}

// DeadCodeFinder 查找死代码候选。
type DeadCodeFinder interface {
    FindDeadCode(opts FindOptions) ([]NodeRef, error)
}

// VirtualCallResolver 解析虚调用的可能目标集。
type VirtualCallResolver interface {
    ResolveVirtualCallTargets(callSite string, opts FindOptions) ([]NodeRef, error)
}

// EntryPointFinder 查找入口点。
type EntryPointFinder interface {
    FindEntryPoints(opts FindOptions) ([]NodeRef, error)
}

// HotspotFinder 查找热点节点（高影响）。
type HotspotFinder interface {
    FindHotspots(opts FindOptions) ([]NodeRef, error)
}

// ImplementationFinder 查找接口/类型的所有实现（类型逃逸面）。
type ImplementationFinder interface {
    FindImplementations(iface string, opts FindOptions) ([]NodeRef, error)
}
```

### 15.4 query 适配层（query/auditAdapter.go）

```go
package query

import "internal/audit"

// AuditAdapter 把 Engine 包装为 internal/audit.Auditor 实现。
// 它实现核心 Auditor 接口与 Engine 支持的全部可选能力接口；
// 后端不支持的能力（如无 FTS 导致 SearchByName 降级）方法照常返回，仅精度下降。
type AuditAdapter struct {
    e *Engine
}

// NewAuditAdapter 基于 Engine 构造审计适配器。
func NewAuditAdapter(e *Engine) *AuditAdapter

// ResolveNode 实现 audit.Auditor：精确名→子串→GetNode 三级解析。
func (a *AuditAdapter) ResolveNode(nameOrID string) (audit.NodeRef, error)
```

**接口实现映射表**（adapter 方法 → 底层 Engine 能力 → 结果映射）：

| audit 接口 | adapter 方法 | 底层 Engine 调用 | 结果映射 |
|---|---|---|---|
| Auditor | ResolveNode | FindNodesByName/Containing + GetNode | Node→NodeRef |
| TaintPathFinder | FindTaintPath | `TaintPath(source,sink)` | SubGraph 路径→[]Path |
| ReachabilityChecker | CheckReachability | `MatchCallFlow({source,forward,target})` | SubGraph→[]Path |
| CallerFinder | FindCallers | `Callers(symbol)` | []Node→[]NodeRef |
| CalleeFinder | FindCallees | `Callees(symbol)` | []Node→[]NodeRef |
| DeadCodeFinder | FindDeadCode | `DeadCode()` | []Node→[]NodeRef |
| VirtualCallResolver | ResolveVirtualCallTargets | `VirtualCallTargets(call)` | []Node→[]NodeRef |
| EntryPointFinder | FindEntryPoints | `EntryPoints()` | []Node→[]NodeRef |
| HotspotFinder | FindHotspots | `Hotspots()` | []Node→[]NodeRef |
| ImplementationFinder | FindImplementations | `Implementations(iface)` | []Node→[]NodeRef |

**Node→NodeRef 映射**（单一映射函数，所有接口复用）：

```go
func toNodeRef(n *basetypes.Node) audit.NodeRef {
    return audit.NodeRef{
        ID:       n.ID,
        Name:     n.Name,
        Kind:     string(n.Kind),
        Location: n.Location,
    }
}
```

**协同 §4.5.2 规则驱动**：`ReachabilityChecker.CheckReachability` 可直接复用 `MatchCallFlow`，审计规则与接口契约两层设计互补——规则是数据参数化，接口是能力契约。

### 15.5 其他工具适配示意

其他工具只需实现 `internal/audit` 的接口，即可被审计上层复用，无需依赖 query 或 graph_store：

```go
// 示例：某外部扫描器输出 JSON，适配为 CallerFinder。
type JSONScanAdapter struct{ data *ScanData }

func (a *JSONScanAdapter) ResolveNode(name string) (audit.NodeRef, error) { /* 从 JSON 查 */ }
func (a *JSONScanAdapter) FindCallers(symbol string, opts audit.FindOptions) ([]audit.NodeRef, error) { /* 从 JSON 反查调用方 */ }
```

**调用方按能力探测使用**（同 graph_store 模式）：

```go
func auditAll(a audit.Auditor, sinks []string) {
    if cf, ok := a.(audit.CallerFinder); ok {
        for _, s := range sinks {
            callers, _ := cf.FindCallers(s, audit.FindOptions{})
            // 处理 callers
        }
    }
    if tp, ok := a.(audit.TaintPathFinder); ok {
        // 跑污点路径
    }
}
```

**为何抽接口包**：query 的 `Callers`/`TaintPath` 等方法签名绑定 graph 类型，外部工具无法直接实现。`internal/audit` 用抽象 `NodeRef`/`Path` 解耦：query 把图结果映射成抽象类型，其他工具把自有数据映射成同一抽象类型，审计上层只面向接口编程，后端可换。
