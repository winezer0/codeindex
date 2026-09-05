# graphquery

`graphquery` 是只读图查询能力的契约与组合层。查询读取
`graph_store.ContextQueryReader`，不会修改或回写图数据库；查询时投影边只存在于当前查询视图。

## 包职责

| 包 | 职责 |
|---|---|
| `graphquery` | 基础 DTO、能力接口、`QueryEngine` 组合对象 |
| `graphquery/policy` | Profile、边类型、投影开关、置信度和 Budget 默认策略 |
| `graphquery/traverse` | 通用路径、关系和有界子图遍历，以及查询时投影视图 |
| `graphquery/callpath` | 调用路径、多目标路径和动态候选分支 |
| `graphquery/seed` | Seed 解析及正向、反向、区间查询 |
| `graphquery/chain` | 路径水合与漏洞链查询 |
| `graphquery/compose` | 装配标准 `QueryEngine` |
| `graphquery/source` | 有界源码片段读取 |
| `graphquery/chainrender` | Text、Markdown、JSON 渲染 |

依赖方向保持单向：

```text
compose -> seed/callpath/traverse -> graphquery -> policy
             |         |
             v         v
           chain ----> traverse
```

根包不提供旧 facade 转发方法。调用方必须明确选择 `Traverse`、`CallPath` 或 `Seed` 能力。

## 标准装配

```go
engine, err := compose.NewEngine(ctx, reader)
if err != nil {
    return err
}
result, err := engine.Traverse.QueryContext(ctx, graphquery.QueryRequest{
    Starts:    []string{sourceID},
    Targets:   []string{sinkID},
    Direction: querypolicy.DirectionBidirectional,
    Policy: querypolicy.Policy{
        Budget:     querypolicy.Budget{MaxDepth: 16},
        ReturnMode: querypolicy.ReturnBestPairs,
    },
})
```

标准装配会安装 route-handler 和 method-dispatch 投影器。是否使用投影由
`policy.Policy` 决定；`ProjectionPersistedOnly` 可显式限制为持久化边。

## Seed 查询

```go
result, err := engine.Seed.QueryBetween(
    ctx,
    []graphquery.SeedQuery{{QualName: "handlers.Handle"}},
    []graphquery.SeedQuery{{QualName: "os/exec.Command"}},
    querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 16}},
)
```

对应入口为 `QueryForward`、`QueryReverse` 和 `QueryBetween`。Seed 解析策略与遍历策略使用同一个
`policy.Policy`，不会在适配层维护第二套默认值。

## 独立有界 BFS

不需要完整查询引擎时，直接使用 `traverse.TraverseContext`：

```go
result, err := traverse.TraverseContext(ctx, reader, traverse.Request{
    Starts:     []string{sourceID},
    Direction:  traverse.DirectionOutgoing,
    Budget:     querypolicy.Budget{MaxDepth: 4, MaxNodes: 1000},
    Projection: querypolicy.ProjectionAuto,
})
```

它支持持久化边或标准查询投影边，并通过 `graphquery.Truncation` 报告深度、节点、边和扇出预算截断。

## 数据库边界

- 所有查询能力只依赖 Reader 接口，不调用写接口。
- 持久化边由 Memory 或 SQLite Reader 提供。
- 投影边由 `traverse.GraphView` 在查询时生成，不写回数据库。
- SQLite read session 保证同一次组合查询共享一致快照。
- 调用方必须检查结构化 `Truncation`，截断结果不能解释为完整闭包。

## 扩展原则

- 新默认策略放入 `policy`。
- 通用图遍历放入 `traverse`。
- 调用语义和候选分支放入 `callpath`。
- Seed 解析放入 `seed`。
- 根包只增加跨能力共享的稳定 DTO 或接口，不增加实现和转发方法。
