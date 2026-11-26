# 调用流 FlowDir 实施方案

## 1. 目标

在不向 SQLite 持久化重复派生边、不改变 parser 原始边方向的前提下，建立统一的调用流方向语义，支持：

- 普通函数调用；
- 实例化、异步任务和框架入口；
- 接口/继承派发；
- route 到 handler 的路由派发；
- WebUI 的 callers、callees 和 Flow Search。

## 2. 核心原则

```text
parser 产生基础事实边
codeindex 建立派生索引
graphquery 查询时投影调用流边
mgsast 负责适配
WebUI 展示规范化路径
```

不在每条 `parser.Edge` 上持久化 `FlowDir`，也不新增重复的反向边。

原始边始终保留：

```text
Edge.From -> Edge.To
```

调用流方向只在查询策略和查询投影中解释。

## 3. basetypes 常量

所有方向和投影关系常量统一放在 `parser/basetypes`。

建议新增 `flow_semantics.go`：

```go
type FlowDir string

const (
	FlowForward    FlowDir = "forward"
	FlowReverse    FlowDir = "reverse"
	FlowNone       FlowDir = "none"
)
```

`FlowDir` 必须结合查询 Profile 解释：

```go
func FlowDirOf(profile FlowProfile, kind EdgeKind) FlowDir
```

同一基础边在 CallFlow、DataFlow、EventFlow 中可以有不同方向；上下文差异不作为第四种方向。

查询时派生关系使用统一的 `EdgeKind` 常量：

```text
EdgeMethodDispatchTo
EdgeRouteToHandler
```

其中 `EdgeMethodDispatchTo` 和 `EdgeRouteToHandler` 是查询投影关系，不写回 SQLite。

同时提供：

```go
func IsProjectionEdge(kind EdgeKind) bool
```

存储层不得持久化查询投影边。

`RelationFamily` 继续使用现有 basetypes 定义，不在 WebUI 或 mgsast 重复定义。

## 4. 边分类

### 4.1 正向动作

```text
calls
instantiates
spawns
framework_entry
route_to_handler
method_dispatch_to
```

进程执行审计直接使用基础 `calls` 边；跨仓库调用使用基础边的 `CrossRepo` 字段过滤，不保存独立能力边或 `cross_repo_*` 边。

### 4.2 反向解析输入

```text
implements
extends
```

这些边作为派发索引输入，不直接拼接为普通调用边。方法级分发关系由它们和方法签名在查询时推导，不作为长期基础输入。

### 4.3 非调用流关系

```text
imports
references
contains
defines
member_of
typed_as
配置关系
数据库关系
分析关系
```

这些边的 `FlowDir` 为 `FlowNone`，不进入默认 Call Flow。

### 4.4 数据流关系

```text
value_flow
arg_of
returns_to
captures
sends
recvs
```

`returns` 表示函数到返回类型的类型关系，不作为默认 DataFlow。`reads`、`writes` 属于访问事实，由 DataFlow Profile
按实际传播方向投影，不直接按同一方向混入。

### 4.5 上下文关系

```text
provides
consumes
matches
bridges
emits
listens_on
produces_topic
consumes_topic
```

这些关系根据 EventFlow 或 ContractFlow Profile 具体配置，不能脱离 Profile 硬编码为正向或反向。

## 5. 查询投影

### 5.1 MethodDispatchIndex

由以下基础边和节点信息生成派发索引：

```text
implements
extends
方法 owner
方法名
规范化签名
Origin
Confidence
```

查询时生成：

```text
interface method -> method_dispatch_to -> concrete method
```

不生成伪造的 `calls` 边。

### 5.2 RouteIndex

基础关系：

```text
handler -> provides -> route
```

查询投影：

```text
route -> route_to_handler -> handler
```

仅对已确认的 HTTP、gRPC、GraphQL、WebSocket、Thrift 等可分发合约投影。

### 5.3 其他索引

按图边缩减计划逐步迁移：

```text
AccessIndex       : reads + writes -> accesses_field
CapabilityIndex   : 基础 calls + sink/能力规则
CoverageIndex     : tests <-> covered_by
```

派生结果保留 `Origin`、`Confidence`、`Via` 和 `MetaDerivedFrom`。

所有投影索引必须绑定统一 Graph Snapshot Revision，并定义缓存失效、最大 fanout、最大候选数和最低置信度策略。

## 6. Flow Profile

### 6.1 CallFlow

默认边集合：

```text
calls
instantiates
spawns
framework_entry
method_dispatch_to
route_to_handler
```

进程执行能力由 `calls + CapabilityIndex` 返回；跨仓库调用由 `calls.CrossRepo` 过滤，不使用独立边类型。

### 6.2 DataFlow

```text
value_flow
arg_of
returns_to
captures
sends
recvs
```

访问事实的传播规则：

```text
writes : writer -> value/resource
reads  : value/resource -> reader
sends  : sender -> channel/topic
recvs  : channel/topic -> receiver
```

### 6.3 EventFlow / ContractFlow

根据事件和合约的拓扑关系生成专用投影，不与默认 CallFlow 混合。

### 6.4 RelationExplorer

允许用户按任意 `EdgeKind` 查询，仅用于关系探索，不将结果称为调用流。

当请求同时提供 Profile 和显式 `AllowedKinds` 时，显式 `AllowedKinds` 优先；Profile 只提供默认集合。

## 7. 查询方向

查询方向作用于规范化后的 Flow Graph。

正向调用流：

```text
caller -> callee
interface -> concrete implementation
route -> handler
```

反向 callers 查询：

```text
从 sink 读取规范化调用流的入边
```

不直接对原始 `implements`、`provides` 边做简单 BFS，否则会出现方向语义错误。

查询必须复用现有截断、gap、状态预算和 context cancellation 机制，并对投影 fanout 单独计入预算。

## 8. WebUI 接入

以下页面统一使用 `CallFlow`：

- Sink Callers；
- Sink Callees；
- Flow Search。

Data Flow 通过独立选项查询。

路径结果只返回规范化后的边：

```json
{
  "kind": "method_dispatch_to",
  "from": "interfaceMethod",
  "to": "implMethod",
  "via": "dispatch-index"
}
```

不新增 `traversed_from`、`traversed_to`、`reversed` 等冗余字段。原始来源通过 `via`、`derived_from`、`origin` 和 `confidence`
保留。

## 9. 兼容和迁移

保留：

- 原始 `GraphEdge` 结构；
- 现有 `QueryPaths` 的 calls 行为；
- 现有 sink 规则解析；
- `/api/path` 和 `/api/dataflow` 兼容接口。

只有在所有消费者迁移到查询投影后，才删除旧的持久化派生边。

迁移期间使用影子对比：同一请求同时执行旧派生边查询和新投影查询，仅返回旧结果并记录差异；达到一致性门槛后再切换返回结果。

迁移前必须验证：

- SQLite 回读结果一致；
- JSON 输出语义一致；
- 规则扫描结果一致；
- Origin、Confidence 和派生来源不丢失；
- 不再生成重复派生边。

## 10. 测试要求

### codeindex

- `calls` 正向查询；
- `instantiates` 正向查询；
- `implements` 生成 `method_dispatch_to`；
- `extends` 和方法签名派发；
- `provides` 生成 `route_to_handler`；
- route -> handler -> calls -> sink 混合路径；
- interface -> implementation -> sink 混合路径；
- 原始边缺失时不生成错误投影；
- 派生边不写入 SQLite。
- Profile 与显式 AllowedKinds 的优先级；
- Snapshot Revision 变化后索引立即失效；
- 多实现、多 handler、循环和 fanout 截断；
- 旧查询与新投影查询影子结果一致。

### mgsast / WebUI

- callers 和 callees 方向一致；
- Flow Search 使用 CallFlow；
- DataFlow 不误混入调用边；
- Other 关系不污染默认调用流；
- 路径节点、边类型和派生来源正确展示；
- 旧 API 行为保持兼容。

## 11. 实施顺序

1. 在 `parser/basetypes` 增加 `FlowDir`、`FlowProfile`、查询投影边常量和投影边判定。
2. 扩展 `graphquery` Profile、显式边优先级和投影预算。
3. 在 codeindex 建立带 Snapshot Revision 的 MethodDispatchIndex 和 RouteIndex 查询投影。
4. 影子对比旧派生边查询与新投影查询。
5. 通过现有 graphprov 适配层接入 mgsast。
6. 更新 WebUI 三个调用流页面。
7. 一致性达标后停止生成和持久化旧派生边。
8. 完成 codeindex、mgsast、WebUI 全量回归测试。

## 12. 实施结果

已完成以下迁移：

- `FlowDir`、`FlowProfile` 和查询投影边常量统一位于 `parser/basetypes`；
- parser 和 contract synthesis 不再生成 `RouteToHandler`，只保留 `handler -> Provides -> route`；
- resolver 和 LSP enrichment 不再生成 `Overrides`，由 `MethodDispatchIndex` 查询期生成 `MethodDispatchTo`；
- `AccessesField`、`ExecutesProcess`、`CoveredBy`、`CrossRepo*` 由权威边查询期投影；
- codeindex 内存与 SQLite 写入口拒绝投影边，旧数据库中的投影边仍兼容读取并与新投影按语义去重；
- MethodDispatchIndex 绑定 projection revision，会话内只构建一次，并记录构建输入数量；
- CallFlow、DataFlow、EventFlow、ContractFlow 已实现方向归一化；
- Chain、Neighborhood、Relation 和 WebUI 调用流统一使用 Profile，调用流页面不再静默降级；
- 规则扫描、入口点解析和候选发现已迁移到权威边或标准查询接口。

旧派生边常量暂时保留，仅用于旧 SQLite 读取、JSON 兼容和显式关系展示，不允许新写入。
> RouteToHandler note: `route_to_handler` is a query-time projection derived from `provides`; it is not persisted by
> parser or codeindex.
