# Graph Edge Reduction Plan

## 1. 目标

减少 SQLite 图中由其他关系重复推导出的边，建立“原始事实边 + 查询期投影”的分层模型。

本方案只针对图关系建模和查询，不改变 parser 的源码事实提取，也不改变现有节点 ID、`ToNode` 格式和 UNRS 解析规则。

核心原则：

```text
源码或外部事实直接产生的关系 = 权威边
可以由权威边稳定推导的关系 = 派生索引或查询投影
为了方便展示而复制方向的关系 = 不默认持久化
```

## 2. 当前关系分类

### 2.1 保留为基础事实边

以下关系承担 parser、resolver 和数据流查询的基础语义，默认保留：

```text
EdgeImports
EdgeReExports
EdgeContains
EdgeDefines
EdgeCalls
EdgeInstantiates
EdgeImplements
EdgeExtends
EdgeReferences
EdgeMemberOf
EdgeProvides
EdgeConsumes
EdgeAnnotated
EdgeReads
EdgeWrites
EdgeThrows
EdgeParamOf
EdgeReturns
EdgeTypedAs
EdgeCaptures
EdgeSpawns
EdgeSends
EdgeRecvs
EdgeValueFlow
EdgeArgOf
EdgeReturnsTo
```

特别是 `EdgeValueFlow`、`EdgeArgOf` 和 `EdgeReturnsTo` 是 Source → Sink 数据流的基础，不能用 `EdgeCalls` 或 capability 边替代。

`EdgeExtends` 和 `EdgeImplements` 是类型分发的权威关系。方法级 override 应从这两类关系和方法签名推导，不应成为 parser 的直接输出。

### 2.2 优先改为查询期派生的关系

| 边 | 当前来源 | 处理方案 | 优先级 |
|---|---|---|---|
| `EdgeOverrides` | `EdgeExtends`/`EdgeImplements` + 方法匹配 | 建立 `DispatchIndex`，查询时动态展开 | P0 |
| `EdgeAccessesField` | `EdgeReads` + `EdgeWrites` | 查询时合并读写关系 | P0 |
| `EdgeExecutesProcess` | 已知进程 API 的 `EdgeCalls` | 使用 sink/capability 索引判断 | P0 |
| `EdgeCrossRepoCalls` | `EdgeCalls` + `CrossRepo` 标记 | 使用基础边的 `CrossRepo` 字段过滤 | P0 |
| `EdgeCrossRepoImplements` | `EdgeImplements` + `CrossRepo` 标记 | 同上 | P0 |
| `EdgeCrossRepoExtends` | `EdgeExtends` + `CrossRepo` 标记 | 同上 | P0 |
| `EdgeRouteDispatches` | 路由型 `EdgeProvides` 的反向投影 | 默认不落盘，查询时生成 route → handler 结果 | P1 |
| `EdgeCoveredBy` | `EdgeTests` 的反向关系 | 使用反向索引查询 | P1 |
| `EdgeTests` | 测试识别 + `EdgeCalls` 的启发式关系 | 可选缓存；非安全调用图基础边 | P1 |
| `EdgeSemanticallyRelated` | `EdgeSimilarTo` 的图扩散 | 移至可选相似度索引 | P2 |
| `EdgeBridges` | 契约匹配后的分组关系 | 使用契约分组索引；需要展示时再投影 | P2 |

## 3. 重点关系的目标语义

### 3.1 方法分发

只持久化：

```text
ShellRunner ──Implements──> Runner
```

查询 `Runner.Run` 的实现时，使用：

```text
ConcreteType ──Implements──> InterfaceType
ConcreteType.Run
InterfaceType.Run
```

推导出临时结果：

```text
ShellRunner.Run ──DispatchesTo──> Runner.Run
```

不要生成伪造的 `EdgeCalls`。真实源码没有调用时，仍然不能把接口分发候选标记为普通调用。

### 3.2 路由分发

基础关系保留：

```text
handler ──Provides──> http::GET::/users
```

查询输出可以投影为：

```text
http::GET::/users ──RouteDispatches──> handler
```

路由投影必须满足：

- 只接受 HTTP/gRPC/GraphQL/WebSocket/Thrift 等可分发契约；
- 不把路由注册函数错误当作 handler；
- UNRS handler 只能作为待解析目标，不能生成错误的真实 provider；
- 查询结果保留 `Origin`、`Confidence` 和 `MetaDerivedFrom`。

### 3.3 外部能力

不再默认存储：

```text
handler ──ExecutesProcess──> process::exec
```

改为使用：

```text
handler ──Calls──> os/exec.Command
```

配合标准库/框架 sink 规则判断其是否属于进程执行能力。若某类能力查询频繁，可建立独立的 `CapabilityIndex`，但不把它混入核心调用图。

## 4. 查询索引设计

### 4.1 类型分发索引

```text
DispatchIndex[interface/type method key] -> concrete method candidates
```

索引输入：

- `EdgeExtends`；
- `EdgeImplements`；
- 方法 owner；
- 方法名和规范化签名；
- `Origin`、`Confidence`、`OriginTier`。

查询时支持：

- 最大分发扇出；
- 最低置信度；
- 是否包含 AST 推断关系；
- 是否包含 LSP 分发关系。

### 4.2 路由索引

```text
RouteIndex[route contract] -> provider handlers
HandlerIndex[handler] -> provided routes
```

它取代持久化的双向 `Provides`/`RouteDispatches` 复制关系。

### 4.3 通用反向索引

SQLite 存储层应支持按：

```text
(To, EdgeKind) -> From
(From, EdgeKind) -> To
```

这样反向 sink 查询不需要额外生成反向边。

## 5. 分阶段实施

### 阶段一：清点消费者

- 检查 MCP 查询、规则扫描、SQLite 导出、统计、测试中对派生边的直接依赖；
- 区分“按边类型查询”和“依赖边实际持久化”；
- 为每一类关系记录替代查询入口。

### 阶段二：增加查询投影接口

建议提供独立投影接口：

```text
ResolveDispatchCandidates
ProjectRouteDispatches
QueryFieldAccesses
QueryProcessCapabilities
QueryTestCoverage
```

投影结果使用统一的边结构，保留派生来源和置信度，但不写回主图。

### 阶段三：停止生成重复边

优先停止生成：

1. `EdgeOverrides`；
2. `EdgeAccessesField`；
3. `EdgeExecutesProcess`；
4. `EdgeCrossRepo*`；
5. `EdgeRouteDispatches`。

每一步都必须先保证对应查询仍能得到相同语义结果，再删除生成逻辑。

### 阶段四：清理边类型

只有在以下条件同时满足后，才删除常量和相关测试：

- 全仓库没有持久化写入；
- 查询已经迁移到投影接口；
- SQLite 回读和 JSON 输出不再依赖该边；
- 规则扫描结果保持一致；
- 相关文档和示例已更新。

## 6. 不建议合并或删除的关系

以下关系虽然部分场景由框架或 resolver 推断，但语义不能被普通边替代：

- `EdgeProvides` / `EdgeConsumes`：契约供给与消费事实；
- `EdgeValueFlow` / `EdgeArgOf` / `EdgeReturnsTo`：跨函数数据流；
- `EdgeReads` / `EdgeWrites`：字段访问方向；
- `EdgeImplements` / `EdgeExtends`：类型层级和接口关系；
- `EdgeFrameworkEntry`：框架运行时入口语义；
- `EdgeMatches`：跨服务契约匹配结果，在需要跨仓查询时可以保留。

## 7. 测试要求

每类被移除的派生边至少需要覆盖：

- 原始边存在时的投影结果；
- 原始边缺失时不产生错误派生关系；
- 多实现、多 handler 和同名方法歧义；
- UNRS 目标在 resolver 前后的结果；
- 正向、反向和双向 Source/Sink 查询；
- SQLite 写入、回读和 JSON 输出；
- 置信度、Origin 和派生来源元数据；
- 增量索引后不存在旧派生边。

安全规则查询必须验证：

```text
route → handler → calls → value_flow/arg_of/returns_to → sink
```

不能仅因为 `route_dispatches` 或 `executes_process` 投影边不存在，就判定链路不可达。

## 8. 最终目标

主图只保存可解释的基础事实：

```text
route handler ──Provides──> route
caller ──Calls──> callee
source ──ValueFlow/ArgOf/ReturnsTo──> sink argument
concrete ──Implements──> interface
child ──Extends──> parent
```

派生关系由查询引擎根据场景生成：

```text
route ──RouteDispatches──> handler
interface method ──Dispatches──> concrete method
function ──AccessesField──> field
function ──ExecutesProcess──> process capability
```

这样可以降低图规模，避免重复关系和错误路径，同时保留代码审计所需的调用、类型和数据流证据。

## 9. 当前实施状态

P0/P1 派生边迁移已经完成：`Overrides`、`AccessesField`、`ExecutesProcess`、`CrossRepo*`、`RouteDispatches` 和 `CoveredBy` 均改为查询期投影或基础边过滤。parser、resolver、semantic、规则扫描与 WebUI 消费者已经迁移。存储层禁止新增这些投影边，但继续兼容读取旧数据库。

`EdgeTests`、`EdgeMatches` 和 `EdgeBridges` 仍作为独立权威分析结果保留：它们包含测试识别、跨服务匹配和契约分组信息，不能仅由邻接方向无损恢复。`EdgeSemanticallyRelated` 当前没有生产生成器，因此无需执行数据迁移。
> RouteDispatches note: `route_dispatches` is a query-time projection derived from `provides`; it is not persisted by parser or codeindex.
