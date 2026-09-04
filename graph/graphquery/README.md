# graphquery

`graphquery` 提供基于 `graph_store.ContextQueryReader` 的通用代码图查询能力。它不修改图数据库，负责在查询过程中完成：

- 按 source、sink 或 source/sink 对搜索调用关系；
- 通过 `QueryRelations` 对调用边执行正向或反向有界遍历；
- 按策略过滤边、限制搜索规模和选择返回路径；
- 在需要时投影路由处理器和接口/继承方法分派关系；
- 将 `db.QueryContext` 等源码表达式解析为候选函数；
- 将查询得到的节点 ID 扩展为函数元信息和源码片段；
- 以 Text、Markdown 或 JSON 形式输出漏洞链。

## 一、查询原理

查询分为四层：

```text
graph_store.ContextQueryReader
        |
        v
GraphView = 持久化边 + 查询时派生边 + Policy 过滤
        |
        v
QueryEngine = 正向 / 反向 / 双向有界遍历
        |
        v
QueryResult / SeedQueryResult
        |
        v
PathHydrator = 节点元信息 + 源码片段
        |
        v
VulnerabilityChain -> Text / Markdown / JSON
```

### 1. GraphView

`GraphView` 是只读查询视图。每次取出节点的出边或入边时，它会依次执行：

1. 从 `graph_store.ContextQueryReader` 读取持久化边；
2. 根据目标状态和 Origin 白名单过滤边；
3. 根据策略启用查询时投影；
4. 按 `From + To + Kind` 去重。

默认的 `NewContextQueryEngine` 安装全部标准投影器，但投影是否参与查询仍由策略控制：

| 投影器                       | 开关                      | 关系来源                              | 查询时生成的关系                           |
|---------------------------|-------------------------|-----------------------------------|------------------------------------|
| `RouteHandlerProjector`   | `IncludeRouteHandlers`  | `handler -Provides-> route`       | `route -RouteToHandler-> handler`  |
| `MethodDispatchProjector` | `IncludeMethodDispatch` | `Implements`、`Extends`、`MemberOf` | 抽象/父类方法到动态分派目标的 `MethodDispatchTo` |

这些关系只存在于当前查询视图中，不会写回数据库。因此可以在不改变原始图的情况下支持路由反向查找和接口多实现查找。

### 2. 三种遍历方向

#### 正向查询

```text
source -> ... -> reachable node
```

调用 `QueryForward`，从 source 节点沿出边搜索。指定 `Targets` 时只保留到达目标的路径；不指定目标时，保留到达叶节点的路径。

#### 反向查询

```text
source -> ... -> sink
```

调用 `QueryReverse`，从 sink 节点沿入边反向搜索。内部从 sink 向前遍历，返回结果时会恢复为 source 到 sink 的顺序，因此
`Path.Nodes` 和 `Path.Edges` 始终表示正向链条。

#### 正反向查询

```text
source -> ... <- sink
```

调用 `QueryBetween`。对每个 source/sink 组合分别进行正向和反向有界搜索，在相遇节点处合并路径。适合已知漏洞 source 和
sink、需要确认二者之间是否存在调用链的场景。

### 3. 有界搜索和路径选择

`Policy` 默认值如下：

| 参数           |               默认值 | 作用                       |
|--------------|------------------:|--------------------------|
| `MaxDepth`   |                32 | 单条路径最大边数                 |
| `MaxPaths`   |               100 | 最多返回的路径数                 |
| `MaxFanout`  |               100 | 单节点最多展开的边数               |
| `MaxStates`  |             10000 | 最多访问的遍历状态                |
| `ReturnMode` | `ReturnBestPairs` | 每个 source/sink 对保留一条最佳路径 |

返回模式：

- `ReturnBestPairs`：每个 source/sink 对返回一条确定性的最佳路径；通常优先较短路径，再比较路径置信度，最后按节点 ID 稳定排序。
- `ReturnShortestPair`：每个 source/sink 对只返回最短路径；长度相同按节点 ID 稳定排序。
- `ReturnTopPaths`：返回同一 source/sink 对的多条路径，数量受 `MaxPaths`、`MaxDepth`、`MaxFanout` 和 `MaxStates` 共同限制。

必须检查 `QueryResult.Truncated`。它为 `true` 时表示搜索触及了深度、状态、分支或结果数量限制，结果不能被当作完整闭包。

路径置信度取路径上各边 `OriginScore(edge.Origin)` 的最小值。图边不保存显式置信度；使用 Seed 查询时，还会将 source/sink
候选证据纳入路径置信度。

## 二、按节点 ID 查询

### 1. 初始化查询引擎

```go
import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graph_store"
)

func query(reader graph_store.ContextQueryReader, sourceID, sinkID string) graphquery.QueryResult {
	engine, err := graphquery.NewContextQueryEngine(context.Background(), reader)
	if err != nil {
		return graphquery.QueryResult{Gaps: []graphquery.QueryGap{{Code: "context_reader_unavailable"}}}
	}
	policy := graphquery.Policy{
		IncludeRouteHandlers:  true,
		IncludeMethodDispatch: true,
		Budget: graphquery.Budget{MaxDepth: 16},
		ReturnMode:     graphquery.ReturnBestPairs,
	}

	return engine.QueryBetween(
		context.Background(),
		[]string{sourceID},
		[]string{sinkID},
		policy,
	)
}
```

生产查询必须使用 `NewContextQueryEngine`。它要求底层实现
`graph_store.ContextQueryReader`，并在构造 route-handler/method-dispatch 投影时传播调用方上下文，确保取消、超时和 SQLite
后端错误能够贯穿查询链路。

`ContextQueryReader` 由节点、邻接和全图快照端口组成，是 graphquery 的唯一查询读边界。graphquery
的不同组件只依赖所需的窄接口：遍历使用邻接端口，SeedResolver 使用图快照端口，MethodDispatchProjector 使用节点与快照端口。

调用方不能省略标准投影器或注入自定义投影器。包内测试需要隔离投影行为时使用私有构造器。

### 3. Public API boundary

正式构造器如下：

| 用途                  | 构造器                                           |
|---------------------|-----------------------------------------------|
| 默认 context-aware 查询 | `NewContextQueryEngine`                       |
| 图视图                 | `NewContextGraphView`                         |
| 路由投影                | `NewContextRouteHandlerProjector`             |
| 调用路径                | `NewCallPathTracer(NewContextGraphView(...))` |
| 路径水合                | `NewPathHydrator`                             |
| Seed 解析             | `NewSeedResolver`                             |

旧 Reader、旧 session 和上述构造器别名均不再提供。新增调用应直接使用表中的正式入口。

### 2. 三种 API

```go
forward := engine.QueryForward(ctx, []string{sourceID}, policy)
reverse := engine.QueryReverse(ctx, []string{sinkID}, policy)
between := engine.QueryBetween(ctx, []string{sourceID}, []string{sinkID}, policy)
```

`QueryResult` 包含：

- `Paths`：有序路径，`Path.Nodes` 是节点 ID，`Path.Edges` 是相邻节点之间的边；
- `Reachable`：达到的终点节点；
- `Visited`：访问过的节点/状态数量；
- `Truncated`：是否因预算限制截断；
- `Path.Confidence`：路径有效置信度。

典型路径结构如下：

```text
Path.Nodes: [source, handler, sink]
Path.Edges: [source -Calls-> handler, handler -Calls-> sink]
```

## 三、按源码表达式查询

当规则中只有 `db.QueryContext`、`Runtime.exec` 或其他源码表达式，而没有稳定节点 ID 时，使用 `SeedQuery`。

### 1. SeedQuery 字段

常用字段：

| 字段                                                | 用途                                       |
|---------------------------------------------------|------------------------------------------|
| `NodeID`                                          | 已知节点 ID，优先精确匹配                           |
| `QualName`                                        | 已知限定函数/方法名                               |
| `Text`                                            | 源码表达式，如 `db.QueryContext`、`Runtime.exec` |
| `ContextNodeID`                                   | 表达式所在的调用函数，用于读取调用边和局部上下文                 |
| `FilePath`、`Line`                                 | 提供源码位置和 import/receiver 上下文              |
| `ExactFilePath`、`ExactLine`                       | 严格限定调用点或函数定义位置                           |
| `ExactEndLine`、`ExactSymbol`                      | 严格限定函数定义结束行或目标符号                         |
| `Language`、`RepoPrefix`、`WorkspaceID`、`ProjectID` | 限定搜索范围                                   |
| `Package`、`TypeName`、`Receiver`                   | 限定包、类型或接收者                               |

`FilePath` 和 `Line` 继续用于 import、receiver 和调用上下文推导，不会改变原有语义。需要严格定位时使用 `Exact*` 字段：

```go
sinks := []graphquery.SeedQuery{{
	Text:          "db.QueryContext",
	ContextNodeID: "handler",
	FilePath:      "handler.go",
	Line:          31,
	ExactFilePath: "handler.go",
	ExactLine:     31,
	Language:      "go",
}}
```

有 `ContextNodeID` 时，`ExactFilePath` 和 `ExactLine` 匹配 `caller -> target` 的 `EdgeCalls` 调用边；没有 `ContextNodeID`
时，匹配候选节点的定义位置。`ExactEndLine` 只用于函数定义，`ExactSymbol` 匹配节点短名称或限定名称。精确字段为空时不参与过滤。

解析优先级是：

1. 节点 ID 或限定名精确匹配；
2. 在 `ContextNodeID` 的调用边中匹配方法；
3. 结合 import alias、接收者类型、返回值关系和作用域匹配；
4. 仅当 `AllowFuzzySeeds` 为 `true` 时使用方法名或类型名模糊匹配。

常见候选分数大致为：精确节点 `1.0`、接收者类型 `0.95`、import alias `0.90`、类型匹配 `0.70`、方法名兜底 `0.35`。可通过
`MinSeedConfidence` 和 `MaxSeedCandidates` 控制结果。

### 2. Seed 查询示例

以下片段复用上一节已经初始化的 `engine` 和 `ctx`，并需要引入
`github.com/winezer0/parser/basetypes`。

```go
policy := graphquery.Policy{
	AllowedKinds:      []basetypes.EdgeKind{basetypes.EdgeCalls},
	AllowFuzzySeeds:   true,
	MinSeedConfidence: 0.70,
	MaxSeedCandidates: 10,
	Budget:            graphquery.Budget{MaxDepth: 16, MaxPaths: 50},
	ReturnMode:        graphquery.ReturnTopPaths,
}

sources := []graphquery.SeedQuery{{
	Text:          "request.FormValue",
	ContextNodeID: "handler",
	FilePath:      "handler.go",
	Line:          24,
	Language:      "go",
}}
sinks := []graphquery.SeedQuery{{
	Text:          "db.QueryContext",
	ContextNodeID: "handler",
	FilePath:      "handler.go",
	Line:          31,
	Language:      "go",
}}

result, err := engine.QueryBetweenSeeds(ctx, sources, sinks, policy)
if err != nil {
	return err
}

for _, candidate := range result.Sources {
	// candidate.Node is the resolved source function or method.
	// candidate.Reason and candidate.Evidence explain the match.
	_ = candidate
}
for _, path := range result.Paths {
	_ = path
}
```

对应 API：

```go
forward, err := engine.QueryForwardSeeds(ctx, sources, policy)
reverse, err := engine.QueryReverseSeeds(ctx, sinks, policy)
between, err := engine.QueryBetweenSeeds(ctx, sources, sinks, policy)
```

Seed 结果除了 `QueryResult` 外，还包含：

- `Sources`：source 候选及分数、匹配原因、歧义标记和证据；
- `Targets`：sink 候选及其证据；
- `Nodes`：查询时捕获的原始节点快照，便于后续脱离当前 Reader 继续水合。

## 四、从原始结果获取函数信息和源码

查询和展示是两个独立阶段。建议先保留原始结果，再按调用方需要生成链条视图。

### 1. 转换为原始漏洞结果

Seed 查询可以直接调用 `Raw()`：

```go
seedResult, err := engine.QueryBetweenSeeds(ctx, sources, sinks, policy)
if err != nil {
	return err
}
raw := RawVulnerabilityResult{
	QueryResult: seedResult.QueryResult,
	Sources: seedResult.Sources,
	Targets: seedResult.Targets,
	Nodes: seedResult.Nodes,
}
```

普通节点 ID 查询如需保存路径涉及的原始节点，使用带 context 的 `RawContext`：

```go
queryResult := engine.QueryBetween(ctx, sourceIDs, sinkIDs, policy)
raw, err := queryResult.RawContext(ctx, reader)
if err != nil {
    return err
}
```

`Raw()` 只包装查询结果；如果后续需要在没有 reader 的环境中恢复函数元信息，应使用 `RawContext` 或 Seed 查询生成的 `Nodes`。

### 2. 水合节点元信息

```go
hydrator := graphquery.NewPathHydrator(reader, nil)
chains, err := hydrator.HydrateResult(ctx, raw)
if err != nil {
	return err
}

for _, chain := range chains {
	// chain.Source.Node and chain.Sink.Node contain function metadata.
	for _, hop := range chain.Hops {
		from := hop.From.QualName
		to := hop.To.QualName
		_ = from
		_ = to
	}
}
```

`NodeSnapshot` 包含节点 ID、Kind、Name、QualName、包名、类型名、方法名、文件位置、语言、项目作用域、参数数量和 `Meta`。如果 Reader
中找不到节点，水合器会尝试解析规范化节点 ID；例如 `UNRS` 节点会保留为 `Resolved=false`，不会被丢弃。

### 3. 读取源码片段

```go
source, err := graphquery.NewFileSourceProvider(
	projectRoot,
	graphquery.FileSourceOptions{
		ContextLines: 2,
		MaxLines:     40,
	},
)
if err != nil {
	return err
}

hydrator := graphquery.NewPathHydrator(reader, source)
chains, err := hydrator.HydrateResult(ctx, raw)
if err != nil {
	return err
}
```

默认 `NewPathHydrator(reader, source)` 会加载：

- `NodeSnapshot.Definition`：函数/方法定义源码；
- `ChainHop.CallSite`：边上的调用位置源码。

需要只返回节点元信息时：

```go
hydrator := graphquery.NewPathHydrator(reader, nil, graphquery.HydrateOptions{})
```

`FileSourceProvider` 只允许读取配置根目录下的文件，并限制上下文行数和总行数。文件不存在、路径越界等普通源码读取错误会记录在
`SourceSnippet.Available=false` 和 `SourceSnippet.Error` 中，不会丢弃已经找到的图路径；context 取消或超时会直接返回错误。

## 五、渲染链条

```go
text, err := graphquery.RenderChains(chains, graphquery.RenderText)
if err != nil {
	return err
}

markdown, err := graphquery.RenderChains(chains, graphquery.RenderMarkdown)
if err != nil {
	return err
}

jsonText, err := graphquery.RenderChains(chains, graphquery.RenderJSON)
if err != nil {
	return err
}
```

支持的格式：

- `RenderText`：适合命令行和日志，显示置信度、节点、边位置和编号源码；
- `RenderMarkdown`：适合审计报告，包含代码块；
- `RenderJSON`：适合 API 返回，保留原始 `Path`、节点快照、边、证据和源码片段。

默认渲染包含源码和边的位置信息。需要元数据模式时显式传入：

```go
output, err := graphquery.RenderChains(
	chains,
	graphquery.RenderText,
	graphquery.RenderOptions{
		IncludeSource:      false,
		IncludeEdgeDetails: false,
	},
)
```

一个文本链条大致如下：

```text
Confidence: 0.900
Source: handler.UserInput (handler.go:12)
handler.UserInput (handler.go:12) -[calls @ handler.go:18]-> db.QueryContext (database.go:31)
Sink: db.QueryContext (database.go:31)
```

## 六、推荐查询流程

```text
规则 source/sink
      |
      v
SeedQuery 或节点 ID
      |
      v
QueryForward / QueryReverse / QueryBetween
      |
      v
检查候选证据、Confidence、Visited、Truncated
      |
      v
Raw() / RawContext()
      |
      v
PathHydrator
      |
      v
RenderText / RenderMarkdown / RenderJSON
```

推荐实践：

1. 规则能提供规范节点 ID 时优先使用节点 ID；
2. 只有表达式时提供 `ContextNodeID`、`FilePath` 和 `Line`，再启用模糊 Seed；
3. 生产环境设置 `MaxDepth`、`MaxPaths`、`MaxFanout` 和 `MaxStates`；
4. 处理结果前检查 `Truncated` 和 Seed 候选的 `Ambiguous`；
5. 需要多实现或路由入口时分别启用 `IncludeMethodDispatch`、`IncludeRouteHandlers`；
6. 对外返回建议使用 `RawContext` 或 Seed 结果的 `Nodes`，避免后续 reader 状态变化导致节点信息缺失。

## 七、边界和限制

- `graphquery` 查询的是已有图关系及少量查询时派生关系，不执行完整的数据流或污点分析。
- `AllowedKinds` 非空时，只会沿指定边类型搜索；配置过窄会导致路径缺失。
- `ReturnBestPairs` 和 `ReturnShortestPair` 会合并同一 source/sink 对的多条线路；需要保留分支时使用 `ReturnTopPaths`。
- 模糊 Seed 可能产生多个候选或误匹配，应结合 import、调用上下文、包名、类型名和最低分数约束。
- 源码展示依赖节点的文件路径和行号；没有位置信息时只能返回节点元信息。
- 路由处理器和接口方法分派是查询时关系，不代表数据库中存在对应的持久化 `EdgeRouteToHandler` 边。

## 八、状态与证据来源过滤

- `ConfidenceFilter.States` 只选择目标形态：`resolved`、`candidate`、`unresolved`。
- `ConfidenceFilter.Origins` 只选择 parser 定义的证据来源；空列表表示不过滤。
- `OriginScore` 由 Origin 派生，只用于路径排序和结果展示，不能作为查询过滤参数。
- 未知 State 或 Origin 会产生 `unknown_resolution_state` 或 `unknown_origin` 诊断，不会被静默忽略。
# 查询预算与存储下推

图查询统一使用 `Budget` 表达节点、边、深度、路径、状态、扇出和候选限制，并通过 `Truncation` 返回稳定原因及实际扫描量。查询策略不再保留独立的旧预算字段。

结构化节点、文件和持久化边过滤优先通过 `ContextNodeQueryReader` 与 `ContextEdgeQueryReader` 下推到后端；Memory 提供参考语义，SQLite 使用索引查询，二者由 `storetest` 契约测试保证排序、过滤和分页一致。
