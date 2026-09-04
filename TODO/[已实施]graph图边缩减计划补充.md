# Graph 图边缩减计划补充

## 当前实施状态

- 派生边 `EdgeAccessesField`、`EdgeCoveredBy`、`EdgeRouteToHandler`、`EdgeMethodDispatchTo` 仅允许查询期生成，memory 与
  SQLite 的写入入口统一拒绝持久化。
- `EdgeProvides` 由 parser 事实与 codeindex 未解析绑定共同补全，并按 `From + To + Kind` 去重；resolver 只补充缺失绑定。
- 已清理路由注册产生的伪 `EdgeCalls`，保留 `EdgeEmits`、`EdgeProvides` 和查询期 `EdgeRouteToHandler`。
- 既有数据库中的历史派生边不在本次范围内迁移或删除。

本文档记录现有图边缩减方案完成后的遗留问题、修复顺序和验收标准。总体原则是：权威事实唯一保存，派生关系仅在查询期生成。

## 1. P0：统一查询投影去重

### 问题

`graph/graphquery/projection_route_handler.go` 的 `DerivedProjector.project` 直接追加派生边，没有统一的
`kind + from + to` 去重。函数同时存在 `Reads` 和 `Writes` 时，可能重复产生 `AccessesField`；合并索引来源时，`CoveredBy`
也存在重复输出风险。

### 修复

1. 在 `DerivedProjector.project` 创建 `seen` 集合。
2. 使用 `EdgeKind + From + To` 作为逻辑键，不将 `Via`、置信度、来源文件纳入去重键。
3. 所有 `derivedFactEdge` 统一经过 `appendDerivedEdge` 辅助函数。
4. 保留第一条证据；如需合并证据，使用 evidence 列表，不复制边。

### 测试

- 同一函数到字段同时存在 `Reads`、`Writes` 时只返回一条 `AccessesField`；
- 多条 Tests 证据指向同一覆盖关系时只返回一条 `CoveredBy`；
- 正向和反向查询均不重复。

## 2. P0：明确路由关联的唯一语义

### 目标模型

```text
Handler ──Provides──> RouteContract
RouteContract ──RouteToHandler──> Handler   # 查询期投影
```

### 当前问题

Laravel、ThinkPHP 等 Parser 仍可能生成：

```text
注册函数或文件 ──Calls──> Handler
注册函数或文件 ──Emits──> Route
```

该 `Calls` 不是业务实际调用，容易污染调用图；若改成 `Route ──Calls──> Handler`，又会与 `RouteToHandler` 产生语义重复。

### 修复决策

1. `EdgeProvides` 作为路由绑定的唯一持久化事实；
2. `EdgeRouteToHandler` 只由查询投影生成；
3. 路由注册位置仅保留 `EdgeEmits`，或新增明确的 `EdgeRouteRegisters` 证据边；
4. 不将路由注册证据写入普通 `EdgeCalls`；
5. 若确实需要 `Route ──Calls──> Handler`，必须关闭同一查询场景下的 `RouteToHandler` 投影。

### 验收

- 路由契约反向查询只能得到一条 handler 关联；
- 普通调用路径不会把路由注册文件误判为业务调用者；
- Parser、resolver、synthesis 多阶段重复执行后，`Handler --provides--> RouteContract` 仍只有一条。

## 3. P1：收敛 `EdgeProvides` 生产职责

Parser 框架解析器、`EnsureRouteProvides`、Codeindex 的 `handler_bind.go`、`route_bind.go` 和 contract synthesis 都可能生成
`EdgeProvides`。现有幂等检查可以避免大部分重复，但生产职责仍分散。

修复要求：

- Parser 负责路由节点、handler 元数据及直接事实；
- `EnsureRouteProvides` 作为 Parser 侧统一补全入口；
- Codeindex resolver 只补全未解析契约；
- synthesis 不无条件复制同一 `From + To + Kind`；
- 增加重复执行、增量索引和跨文件绑定的幂等测试。

## 4. P1：增加投影边持久化审计

存储层已有 `ErrProjectionEdgePersistence`，仍需防止导入、迁移或批量写入绕过校验。

修复要求：

1. memory、SQLite、批量导入和增量更新入口统一调用 `ValidatePersistedEdges`；
2. 增加全图审计测试：持久化边集合不得出现 `IsProjectionEdge`；
3. 回写、迁移和压缩不得新增投影边；
4. JSON/API 输出从查询投影生成，不直接复制旧投影边。

## 5. P2：清理未闭环的派生边定义

独立进程能力投影已移除。当前项目保留 `EdgeCalls` 作为进程 API 调用事实，不再维护没有独立生成器和 capability/sink
索引支撑的额外关系。

同时合并 `DerivedProjector` 中重复的分支逻辑，降低维护成本。

## 6. 不应执行的修复

- 不删除 `EdgeProvides`、`EdgeConsumes`、`EdgeReads`、`EdgeWrites`、`EdgeImplements`、`EdgeExtends` 等权威事实边；
- 不把 `EdgeMatches` 当作 `Provides/Consumes` 的反向边删除；
- 不为支持反向查询新增持久化反向边；
- 不通过复制不同 `Via` 的边保存证据，应使用元数据或独立 evidence 结构。

## 7. 实施顺序与完成标准

```text
DerivedProjector 去重
→ 路由 EdgeCalls 语义收口
→ Provides 生产职责收敛
→ 全存储投影边审计
→ 进程调用语义收口为 EdgeCalls
```

完成标准：

- `go test ./...` 通过（Windows 工具包权限例外需单独记录）；
- 全仓库无生产代码持久化 `IsProjectionEdge`；
- 同一逻辑关系在任一查询方向最多出现一次；
- 路由查询保持 `RouteContract → Handler → Calls → Sink` 可达；
- 增量索引和跨文件绑定结果不回归；
- 文档、查询 API 和测试明确区分权威事实边与查询期投影边。
