# GraphQuery 上下文查询验收矩阵

本文记录 codeindex GraphQuery 与 scanengine 对接后的运行时边界。生产查询必须在一个 Reader lease 内完成；兼容 API 保留给旧调用方，不得从新的业务入口调用。

| 能力 | 生产实现 | 验收标准 | 状态 |
| --- | --- | --- | --- |
| 路径/链路查询 | `NewContextQueryEngineWithContext` | 仅使用 `ContextQueryReader`，后端错误和取消可返回 | 已完成 |
| Dispatch projection | `NewContextDispatchProjector` | 一个 `QuerySession` 内只构造一次，不能跨 Reader lease 缓存 | 已完成 |
| GraphView 并发 | `GraphView` 只保存不可变 ContextQueryReader/Projector | 同一 QueryEngine 可并发查询，无共享错误状态 | 已完成 |
| SQLite projection 快照 | `ProjectionInputsContext` | 节点与边在同一个只读事务中读取 | 已完成 |
| SQLite 批量边查询 | `Get*EdgesByNodeIDsContext` | 每个 chunk 一条 `IN` 查询，缺失节点返回空切片 | 已完成 |
| 兼容同步入口 | `NewQueryEngine`、`NewCallPathTracer`、同步过滤器等 | 仅兼容/测试使用，标记 Deprecated，不进入 scanengine 生产链 | 保留边界 |
| MCP 旧 API | `mcp/query` 的无 context 方法 | 维持 API 兼容；迁移到 v2 前不得宣称完整取消/错误传播 | 明确范围 |

## Reader 隔离边界

`ContextQueryReader` 是 GraphQuery 的最小读接口，不继承旧的 `Reader`。`ContextReaderV2` 仅作为后端迁移和兼容入口保留；deprecated 构造函数、旧 MCP API 和非查询辅助能力可以继续使用 `Reader`。新的 GraphQuery、GraphView、QuerySession 不应新增 `Reader` 字段或参数。

## 生命周期约束

`scanengine/codeindexquery.Engine.WithQuerySession` 是请求级组合入口。它在 `WithContextGraphReader` 回调中创建 `QuerySession`，允许同一次请求复用已构造的 route/dispatch projection；回调结束后 session 不得保存或复用。组合后的 `GraphQuery` 通过 `GraphSessionProvider.WithGraphSession` 暴露同一生命周期，路径、关系和链查询共享该 session。

SQLite 的原子快照目前覆盖 GraphQuery 的 dispatch projection 输入。普通单次查询由 SQLite 的单条语句快照保证；需要跨多次读取保持一致时，必须通过 session/快照能力扩展，不能自行连续调用两个 Reader 方法并假设它们属于同一快照。

## 验收命令

```text
go test ./... -count=1
go test -race ./graph/graphquery -count=1
```

代码索引构建缓存异常时，将 `GOCACHE` 指向仓库内可写目录后执行上述命令。
