# FlowTaint 连续污点传播最终实施方案

## 1. 定位与目标

本文是对原实施方案的收敛版，采用“轻量事实 + 结构过滤 + 按需 FullValueFlow + AI 审阅”的语言无关架构。

Go 的 /unsafe/dig 仅作为回归样例，不得形成 Go 专用传播逻辑。LSP、SCIP 或类型服务不是必选依赖。

目标：

- 排除明确不可能的执行/数据路径；
- 保留结构合理但证据不足的 candidate；
- 对 candidate 按需补充 FullValueFlow；
- 让 Memory、SQLite、WebUI、扫描器和 AI 使用同一证据契约；
- 不实现首期全仓库、全语言、完全上下文敏感污点分析。

## 2. 结果语义

结果分为四类：

| 级别 | 含义 | 是否可直接作为证据 |
|---|---|---|
| verified | Source、每次值转换和 Sink slot 均有绑定证据 | 是 |
| candidate | 路径结构合理，但存在值流、内存、动态分派或框架缺口 | 否，交给 AI |
| execution_only | 只有执行可达性，没有连续值证据 | 否 |
| invalid | 违反作用域、调用点、路由或边语义 | 不作为数据流路径 |

verified 不得由“存在至少一条数据边”、到达 Sink 函数节点、置信度足够高或存在调用路径单独产生。

AI 对 candidate 的结论不得回写为图事实。结果必须区分 BaseFacts、EnrichedFacts 和 AIConclusion。

## 3. 语言无关事实契约

### 3.1 Parser 输出

各语言 parser 只输出当前文件可证明的局部事实。每个符号使用 occurrence 至少包含：

- OwnerCallable；
- OccurrenceID；
- SourceSpan；
- Role；
- CallSiteID；
- Slot；
- TargetDescriptor；
- FieldPath；
- WorkspaceID、RepoPrefix、ProjectID、ScopeID。

Role 至少包括：

- callee；
- receiver；
- argument；
- reference；
- read；
- write；
- assignment；
- return；
- callback_registration。

### 3.2 调用与引用边界

只有 parser 明确标记为调用表达式 callee occurrence 的事实，才能生成 calls、method_dispatch_to 或动态调用候选。

以下事实不能自动升级为普通 calls：

- 函数值作为参数传递；
- 函数值赋值或返回；
- callback 注册；
- 路由、消息、RPC、CLI handler 注册；
- 仅因为目标符号类型是函数。

semantic、LSP、SCIP 只负责解析或确认目标身份，不能把 reference 改成 calls。

### 3.3 分层职责

- parser：决定局部关系语义和 occurrence；
- resolver：决定目标、候选和跨文件绑定；
- framework adapter：决定 route、callback、message、request 绑定；
- graph projection：生成查询期临时执行投影；
- graphquery：执行统一状态传播；
- AI：审阅 candidate，不修改图事实。

## 4. 执行关系与框架适配

执行边包括 calls、method_dispatch_to、framework_entry、route_to_handler、callback_dispatch。执行边只表示运行上下文，不自动改变污点 carrier。

任意 register、subscribe、RPC 或 CLI 注册表达式都应拆成 registration reference handler，以及 contract/event/RPC 到 handler 的专用入口 binding。

注册函数不是 handler 的运行时调用者。若框架确实在注册期间调用回调，必须由 adapter 明确产生独立的注册期调用事实。

Framework adapter 输出统一字段：

- FrameworkKind；
- ContractID；
- HandlerID；
- InputKind；
- InputSelector；
- TargetValue；
- EvidenceOrigin。

没有具体输入字段或参数绑定时，只能输出 candidate，不能把 handler 内任意局部变量当作 Source。

## 5. FlowData 与 FlowTaint

### 5.1 FlowData

FlowData 是宽数据事实查询，保留 value_flow、arg_of、returns_to、captures、sends/recvs、reads/writes，以及字段、容器、内存和配置访问事实。

它用于数据依赖浏览、AI 上下文和 FullValueFlow 输入，不等价于污点证明。

### 5.2 FlowTaint

默认允许 framework source binding、value_flow、arg_of、returns_to、receiver binding、已确认的 capture/message binding 和 sink binding。

原始 reads/writes 默认不直接改变 carrier，也不进入 verified。

reads/writes 不删除：

1. 只有访问事实：保留为 FlowData，FlowTaint 输出 candidate 和 memory_flow_not_verified；
2. 有完整 memory binding：通过临时 memory_value 投影进入 FullValueFlow；
3. 明确证明不可能匹配：标记 invalid。

完整 memory binding 至少需要 MemoryLocation、Owner/Scope、WriteCarrier、ReadCarrier、FieldPath、Direction、AliasState 和 OccurrenceID。

## 6. 轻量 FlowTaint 状态

首期只维护 CurrentCallable、CurrentOccurrence、CurrentCarrier、CallContextSummary、SourceBindings、SinkBindings、EvidenceRefs 和 ResolutionState。

状态去重至少使用：

CurrentCallable + CurrentOccurrence + CurrentCarrier + CallContextSummary + SourceBindingIdentity + ResolutionState。

状态转换：

| 事实 | 状态变化 | 缺少证据时 |
|---|---|---|
| Source binding | 建立 Source carrier | candidate |
| value_flow | 同一 callable 内替换 carrier | candidate/gap |
| arg_of | 匹配 CallSiteID、目标和 Slot 后进入 callee | candidate |
| returns_to | 匹配调用 occurrence 和 return slot 后返回 caller | candidate |
| route_to_handler | 建立入口上下文 | 不改变 carrier |
| calls | 建立新的 callable 上下文 | 无 binding 不得 verified |
| reads/writes | 默认不改变 carrier | candidate/gap |
| Sink binding | 匹配危险参数 slot | 不得 verified |

顺序约束只用于同一 callable 内的局部事实。首期可使用 SourceSpan 或 offset 近似定义—使用顺序；遇到分支、循环、异步、宏或未知控制流时降级 candidate。不能用行号判断跨函数调用顺序。

## 7. 调用点与关系身份

CallSiteID 的逻辑输入为：

WorkspaceID + RepoPrefix + ProjectID + ScopeID + Language + normalized FilePath + OwnerCallable + Start/End Span + occurrence ordinal。

Extractor contract revision 进入索引和缓存身份，不直接改变调用点语义身份。

同一对端点存在多个调用点、参数槽或返回槽时，CallSiteID、OccurrenceID、Slot、FieldPath 和适用时的 ContainerID 必须参与关系 identity。

必须同步更新 StableEdgeSignature、Memory、SQLite、round-trip、reindex 和查询排序。

## 8. Source 与 Sink

通用端点：

- Source = contract、return、parameter:slot、receiver、framework:binding；
- Sink = parameter:slot、receiver、variadic:range。

CodeIndex 只证明值是否到达端点，不解释漏洞类别、严重性或 sanitizer。

Sink 必须绑定具体危险参数 slot。仅到达 Sink 函数节点、存在 calls 或存在任意参数边，都不能产生 verified。

## 9. 按需 FullValueFlow

### 9.1 触发条件

只有同时满足以下条件才允许升级：

- Source 已绑定；
- Sink 已绑定或 Sink 候选已确定；
- 路径未被判定为 invalid；
- 存在明确 gap，且 gap 属于 FullValueFlow 支持机制。

典型 gap：missing_value_flow、missing_memory_binding、missing_field_binding、missing_container_binding、missing_callback_binding、missing_return_binding。

以下情况不得升级：

- route 与 handler 不匹配；
- 注册函数被错误视为 handler 调用者；
- CallSiteID 或 Slot 冲突；
- scope/project 不一致；
- 目标明确不可能；
- 已知结构性 invalid。

### 9.2 局部切片与预算

FullValueFlow 只分析 Source callable、candidate 中间 callable、Sink callable 和相关字段、容器、闭包、消息端点。

必须设置 MaxDepth、MaxStates、MaxEdges、MaxCandidates、MaxFields、MaxContainerExpansion 和 MaxDuration。

### 9.3 Overlay 与语义边界

FullValueFlow 结果先写入查询期 GraphView overlay：

BaseFacts + EnrichedFacts = QueryView。

首期不得直接修改基础 Memory/SQLite 图。补充事实至少带 FlowMode、EvidenceOrigin、AnalysisRevision、Budget 和 CapabilityLevel。

FullValueFlow 不得改变：

- reference 不能升级为 calls；
- route registration 不能升级为普通调用；
- 不得绕过 slot、scope、occurrence 校验；
- 不得把置信度直接变成 verified。

### 9.4 升级后分类

- 所有 Source、value、cross-context、Sink binding 完整：verified；
- 仍有缺口：candidate；
- 预算耗尽：candidate + budget_exhausted；
- 机制不支持：candidate + unsupported_mechanism；
- 发现结构冲突：invalid。

预算耗尽或后端失败不能解释为不可达。

### 9.5 终止与缓存

同一查询在相同身份下必须稳定复现。缓存身份至少包含 graph revision、analysis contract、binding schema、query contract、FullValueFlow capability revision、upgrade policy revision 和 budget。

同一 candidate 最多自动升级一次。再次升级必须由新的 query revision 或明确用户操作触发。

## 10. 多语言能力

每种语言按机制声明能力：

- local_value_flow；
- direct_call_binding；
- return_binding；
- receiver_binding；
- field_flow；
- memory_flow；
- container_flow；
- callback_binding；
- message_binding；
- async_flow；
- dynamic_dispatch；
- framework_binding。

能力级别为 unsupported、intra_procedural、inter_procedural_partial、inter_procedural、framework_aware。

未达到能力门禁的机制只能返回 FlowData 或 candidate，不得返回 verified。

## 11. Memory、SQLite 与 WebUI

Memory 和 SQLite 只实现事实读取、写入和一致快照，不分别实现 FlowTaint 算法。

要求：

1. 查询使用统一 ContextQueryReader 和统一 GraphView；
2. FullValueFlow overlay 不直接写入任一后端；
3. 读取使用同一 graph revision/read session；
4. binding 字段 round-trip 完整；
5. 同一事实集的路径、状态、gap、证据和排序完全一致；
6. schema、lookup、Insert/Upsert、Scan、Update、Reindex 和 parity 测试同步修改。

WebUI 只展示 Verified、Candidate、Execution-only 和 Invalid/filtered diagnostics。

Candidate 必须显示 gap、缺失 binding、是否触发 FullValueFlow、预算和证据来源。不能把动态补充事实伪装成基础索引事实。

## 12. 实施顺序

### 阶段 0：基线

固化多语言 fixture 的原始 facts、paths、来源和 Memory/SQLite 结果，分类 invalid 与 candidate。

### 阶段 1：事实契约

增加 occurrence、role、slot、CallSiteID；修正 parser 的 callee/reference 边界；semantic 只确认目标。

### 阶段 2：执行和框架

实现 route、callback、message、RPC、CLI adapter；删除注册表达式生成的伪 calls。

### 阶段 3：轻量 FlowTaint

删除 pathHasDataFlow verified 门槛；建立 callable/occurrence/carrier 状态；默认屏蔽原始 reads/writes 的 verified 传播；增加 invalid/candidate/gap。

### 阶段 4：普通跨过程

实现 arg/parameter、receiver、return/result binding；完成共享外部函数串线反例。

### 阶段 5：按需 FullValueFlow

定义 gap 触发条件和预算；实现局部切片、overlay、memory/field/container/callback 能力；重新执行统一 FlowTaint。

### 阶段 6：后端、WebUI 和 AI

完成 Memory/SQLite parity、revision/cache invalidation、结果分级展示和 AI 统一 DTO。

### 阶段 7：收敛

删除旧 pathHasDataFlow 和重复 fallback，更新 query contract、analysis contract 和多语言能力门禁。

## 13. 测试与验收

必须覆盖：

- 直接调用、方法调用、间接调用；
- 函数值传递、callback 注册和执行；
- 路由、消息、RPC、CLI 入口；
- 注册表达式不产生普通 handler calls；
- parser 无 LSP 时仍能输出调用 occurrence；
- 局部赋值、重赋值、参数、receiver、返回值和多返回槽；
- 字段、全局变量、容器和别名；
- 不同调用点、slot、scope 不串线；
- reads/writes 单独存在时不产生 verified；
- candidate 正确触发 FullValueFlow；
- invalid 不触发升级；
- overlay 不改变基础图；
- 预算耗尽产生稳定 gap；
- 同 revision 重复查询结果一致；
- contract/capability 改变后缓存失效；
- Memory/SQLite 路径、证据、gap、排序一致；
- 正向/反向查询恢复同一 Source 到 Sink 顺序；
- AI 结论不回写图事实；
- 至少四种语言覆盖直接调用、函数值/callback、局部 value flow、框架入口和一个不支持机制。

最终验收：

1. 不再以“存在至少一条数据边”判定 verified；
2. 注册函数到 handler 的伪调用不会进入运行时执行图；
3. route 只能进入绑定 handler；
4. verified 路径能列出 Source、跨上下文 binding 和 Sink slot；
5. 缺失关键 binding 后 verified 消失并产生 gap；
6. reads/writes 不被删除且不单独产生 verified；
7. FullValueFlow 能在明确 memory binding 时补充事实；
8. 预算耗尽不会产生错误不可达结论；
9. FullValueFlow 不改变 calls/reference/route 语义；
10. 多语言只在 parser、resolver、framework adapter 层有差异，FlowTaint 状态机统一。

## 14. 禁止事项

- 不得在 WebUI 通过节点名称过滤修复底层路径；
- 不得按函数名猜测调用目标或参数映射；
- 不得让置信度替代 binding 证明；
- 不得让 FullValueFlow 改写基础事实语义；
- 不得将 candidate 直接升级为 verified；
- 不得为单一语言或框架增加传播特例；
- 不得删除 reads/writes 来掩盖误报；
- 不得将预算截断解释为不可达。

## 15. 物理图与逻辑流边界

不得把所有污点状态、临时 carrier 和候选路径都物化为数据库节点，否则会导致索引膨胀和路径爆炸。

首期物理节点只增加 `CallSite`（具体调用点）；表达式、变量和返回值优先复用已有节点，并通过 `ValueBinding` 元数据表示逻辑 `FlowValue`。只有关系图谱确实需要独立检索值绑定时，才将 `FlowValue` 物化为节点。

物理图保存可复用事实，查询期 `GraphView` 保存 `CurrentCarrier`、`CallContextSummary`、`SourceBinding` 和 FullValueFlow overlay。overlay 不得直接修改基础 Memory/SQLite 图。

## 16. 节点、边和关系图谱搜索闭环

### 16.1 节点类型

新增节点类型必须同时注册到节点枚举、序列化、反序列化、Memory provider、SQLite provider、查询 DTO、CLI、API 和 WebUI。

首期节点：

- `CallSite`：具体调用表达式及其 owner、callee、source span；
- `Contract`：HTTP、消息、RPC、CLI 等入口（已有类型时复用）；
- `Callable`、`Expression`、`Variable`：优先复用已有节点，不重复建立同义节点。

### 16.2 边类型

新增或规范化边：

| 边 | FlowData | FlowTaint candidate | FlowTaint verified |
|---|---:|---:|---:|
| `calls` | 是 | 是 | 仅用于调用上下文匹配 |
| `route_to_handler` | 是 | 是 | 是 |
| `callback_register` | 是 | 是 | 否 |
| `function_value` | 是 | 是 | 通常否 |
| `request_binding` | 是 | 是 | 是 |
| `value_flow` | 是 | 是 | 是 |
| `arg_of` | 是 | 是 | 是 |
| `returns_to` | 是 | 是 | 是 |
| `reads` / `writes` | 是 | 是 | 仅精确内存绑定 |
| `captures`、`sends`、`recvs` | 是 | 是 | 按能力等级决定 |

### 16.3 关系图谱查询接口

关系图谱必须支持按节点类型、边类型和绑定元数据查询：

```text
findNodes(node_kind, filter)
findEdges(edge_kind, filter)
findPaths(path_kind, edge_kinds, options)
```

过滤条件至少包括：

- `owner_callable`；
- `call_site_id`；
- `occurrence_id`；
- `slot` / `return_slot`；
- `semantic_category`；
- `source_span`；
- `state`。

必须区分结构路径、数据流路径、污点路径和候选路径。禁止将所有边合并后使用无状态 BFS 作为统一关系查询。

### 16.4 后端一致性

Memory 和 SQLite 必须使用同一 DTO、同一边投影规则和同一状态传播器。SQLite 增加节点类型、边类型、`call_site_id`、`owner_callable`、`slot`、`semantic_category` 索引；Memory 使用等价的复合键。

新增字段必须通过 insert、scan、update、reindex、round-trip 和 parity 测试。WebUI 只能消费查询结果，不能在前端通过节点名称删除错误路径。

## 17. 稳定标识和 schema 版本

标识定义：

```text
CallableID = language + normalized file identity + qualified name + signature
CallSiteID = CallableID + normalized AST path + source span
ValueID    = owner + expression span + binding kind
```

同一端点存在多个调用点、参数槽或返回槽时，`CallSiteID`、`OccurrenceID`、`Slot`、`FieldPath` 和适用时的 `ContainerID` 必须参与边 identity。

数据库增加 `schema_version`、`edge_semantic_version` 和 `analysis_contract_revision`。旧数据库缺少新字段时按 unknown 处理，不得把旧 `calls` 自动推断为 `route_to_handler` 或 verified 数据流。必要时提供全量重建索引。

## 18. 搜索性能与路径预算

FlowTaint 和 FullValueFlow 必须配置：

- `MaxDepth`；
- `MaxStates`；
- `MaxEdges`；
- `MaxCandidates`；
- `MaxFields`；
- `MaxContainerExpansion`；
- `MaxDuration`。

状态去重键至少为：

```text
owner + value + call_site + slot + context_summary + resolution_state
```

循环、重复状态和反向返回必须停止扩展。预算耗尽只产生 `candidate + budget_exhausted`，不得解释为 `no_path` 或 `invalid`。

## 19. 框架适配与多语言门禁

核心查询器不得按函数名或语言名称硬编码 Source、Sink 和 route。框架适配器统一输出：

```text
FrameworkKind
ContractID
HandlerID
InputKind
InputSelector
TargetValue
EvidenceOrigin
```

语言能力声明至少包括 `local_value_flow`、`direct_call_binding`、`return_binding`、`field_flow`、`memory_flow`、`callback_binding`、`dynamic_dispatch` 和 `framework_binding`。

能力不足时只能输出 FlowData 或 candidate，不得伪造 verified。无 LSP 时，AST parser 仍应提供直接调用、局部值流、参数槽位和返回绑定。

## 20. 可观测性与结果诊断

每条路径记录：

- 接受的边；
- 被拒绝的边；
- 拒绝原因；
- Source/Sink binding 状态；
- 能力等级；
- FullValueFlow 是否触发；
- 预算使用情况；
- 证据来源。

例如：

```text
excluded edge: route_to_handler -> InitRouter
reason: route edge is not an ordinary call
```

这类诊断必须能够从 CLI、API 和 WebUI 获取，不能只在调试日志中短暂输出。

## 21. 目标案例最终验收

对于 `http::GET::/unsafe/dig -> os/exec.Command`，期望结果为：

```text
paths = 1
verified = 1
gaps = 0
```

路径必须包含：

```text
HTTP contract
 -> route_to_handler
 -> unsafe.DigHost
 -> request_binding / GetQuery callsite
 -> returns_to host
 -> value_flow / arg_of
 -> os/exec.Command arg[2]
```

不得出现 `pkg.InitRouter`、`safe.DigHost`、`BadTemplate1/2`、`BadFileRead1/2` 或 `Ping`。

关系图谱还必须能够单独查询：

1. `CallSite` 节点；
2. `route_to_handler`、`request_binding`、`returns_to`、`arg_of` 和 `value_flow` 边；
3. 按 `CallSiteID` 和 `Slot` 过滤的路径；
4. 被排除路径及其原因；
5. Memory 与 SQLite 的相同结果。

## 22. 实施拆分与完成条件

实施顺序：

1. 固化多语言 fixture 和 Memory/SQLite 基线；
2. 增加节点/边类型、稳定标识和 schema 版本；
3. 接入 AST callsite、slot、returns_to 和 route/callback 分离；
4. 完成 Memory、SQLite、CLI、API、WebUI 的关系搜索接入；
5. 实现 Source/Sink binding 和轻量状态化 FlowTaint；
6. 增加 path-level gap、candidate/verified 和诊断；
7. 接入按需 FullValueFlow overlay；
8. 增加多语言能力门禁和完整回归测试；
9. 删除旧的无状态 verified fallback。

实施完成的判据不是“新增了边枚举”，而是每个新增节点和边都完成了：

```text
定义 -> 提取 -> 持久化 -> 索引 -> 查询 -> 展示 -> 测试
```
## 23. 当前实施状态（2026-09-20）

状态定义：已完成表示已有生产实现和定向测试；部分完成表示主链路可用但能力或反例覆盖不完整；待实施表示尚不能满足本文验收语义。

| 领域 | 状态 | 已证实结果 | 剩余问题 |
|---|---|---|---|
| 调用点身份 | 部分完成 | Go、Java、JavaScript、Python 的 `calls/arg_of/returns_to` 已统一使用调用表达式位置生成 CallSiteID 和 OccurrenceID；同函数同一行多次调用不再合并 | 其他语言尚未完成同等级 fixture；递归、高阶调用、异步回调仍缺反例 |
| Source binding | 部分完成 | 结构化普通 Source 可按 return slot 绑定；HTTP contract 不再直接污染 handler 任意局部变量 | framework input 到具体 handler 参数/局部值的 binding 仍不完整 |
| Sink binding | 已完成主链路 | 结构化 Sink 必须匹配危险参数 slot；`os/exec.Command` slot 2 已有回归 | receiver sink、variadic range、多槽 sink 尚需补齐 |
| 调用点隔离 | 部分完成 | 共享 callable 的错误 `returns_to` 会被 CallSiteID 上下文拒绝；已有 conflict/missing 测试 | 当前为轻量调用栈摘要，不是完整 context-sensitive pushdown 分析；反向查询未镜像约束 |
| FlowTaint carrier | 已完成主链路 | Source 绑定后只允许 `value_flow/arg_of/returns_to/captures/sends/recvs`；原始 `reads/writes` 不进入 verified | Source 尚未绑定前仍允许执行关系探索；非结构化 Source 仍需补统一 diagnostic |
| 路由语义 | 已完成主链路 | `route_to_handler` 与普通 `calls` 分离；`/unsafe/dig` 不再经过 `InitRouter` 或其他 handler | callback、message、RPC、CLI adapter 尚未达到 route 同等级覆盖 |
| 结果分级 | 部分完成 | classification 已改为逐路径计算；结构化 Source 和 Sink slot 证据完整才是 verified | invalid 目前主要表现为过滤；缺少统一、可展示的 filtered diagnostic |
| gap | 部分完成 | 已稳定产生 source/callsite/slot/scope/invalid-route/async/callback gap；bound carrier 遇到原始 `reads/writes` 会产生 `missing_memory_binding` | memory location 的 enriched binding、field/container 细分、upgrade budget gap 和 verified callback/async dispatch gap 尚未完整产生 |
| FullValueFlow | 部分完成 | 已有候选发现、预算、按需升级、revision 隔离、查询期 facts overlay 和升级后重新查询 | provider 重建仍保留为迁移适配器；memory/field/container/callback 补边能力不足 |
| FlowData/FlowTaint 分工 | 已完成主边界 | 共用统一查询引擎；FlowData 保留宽边，FlowTaint 使用独立 carrier 策略；旧 `pathHasDataFlow` fallback 已删除 | 继续补齐统一 gap DTO 的查询展示 |
| Memory/SQLite | 已完成主链路 | 结构化 Source/Sink、CallSiteID、OccurrenceID、FrameworkBinding 与 BaseFacts/EnrichedFacts overlay 正反向 parity 已有回归测试 | 完整路径级 conformance 和跨 revision read session 仍需独立扩展 |
| WebUI | 部分完成 | 可展示 verified/candidate/execution_only、slot、binding gap、fact origin 和 analysis revision；前端 31 个测试文件通过 | FullValueFlow 预算/升级状态和 invalid diagnostic 仍需接入统一页面模型 |
| 多语言能力门禁 | 部分完成 | 核心状态机与 FrameworkBinding 不含 Go 专用逻辑；统一 `CapabilityProvider` 与 Go/Java/JavaScript/TypeScript/Python 定向 fixture 已通过 | 其他语言的同等级事实覆盖、直接参数注入及 verified callback/async 尚未覆盖 |

已知回归结论：

1. `HTTP /unsafe/dig -> os/exec.Command` 只返回一条 candidate，`gaps=0`；路径不包含 `pkg.InitRouter`、`safe.DigHost`、`BadTemplate1/2`、`BadFileRead1/2` 或 `handler.Ping`。
2. `c.GetQuery("host") return slot 0 -> os/exec.Command argument slot 2` 返回一条 verified，Source 与 Sink 调用点证据完整。
3. Memory 与 SQLite 对上述结构化污点证据返回一致结果。
4. 四项静态架构检查、FlowTaint 定向测试和 WebUI 组件测试通过。

参数口径说明：公开的参数、Sink 参数槽位和 `TargetArgIndexes` 使用 1-based；Source return slot / `MetaReturnPosition` 仍按既有契约使用 0-based。未知值仍使用 0。

## 16. 下一步实施规划

下一阶段目标不是扩大 BFS 可达范围，而是补齐“拒绝错误路径、解释证据缺口、按能力保守降级”的闭环。

### P0：收紧 verified 语义

1. 删除非结构化 Source 使用 `pathHasDataFlow` 作为成立条件的兼容逻辑。旧规则必须显式转换为 execution-only 或 candidate，不得隐式 verified。
2. 将 Sink slot 不匹配、Source return slot 不匹配、CallSiteID 冲突、scope/project 冲突和 route binding 冲突统一转成结构化 diagnostic。
3. 补齐 `slot_conflict`、`scope_conflict`、`invalid_route_binding` 的产生位置、去重键和 Memory/SQLite parity。
4. 将反向 FlowTaint 改为与正向相同的 carrier、slot 和调用上下文校验；正反向结果必须恢复同一 Source→Sink 证据顺序。
5. 明确没有 Source/Sink binding 的规则只能返回 candidate 或 execution_only。

主要修改位置：

- `graph/graphquery/traverse/search_helpers.go`；
- `graph/graphquery/traverse/search_paths.go`；
- `tools/flowquery/projection.go`；
- `tools/toolscontract/auditflow.go`；
- `scanengine/pathmatch/executor.go`。

P0 验收：任何 verified 均可逐边说明 Source slot、carrier 转换、调用点进出和 Sink slot；删除任一关键 binding 后 verified 消失并出现确定 gap。

P0 实施结果（2026-09-19）：

- 已删除 `pathHasDataFlow` 兼容门槛；无结构化 binding 的 FlowTaint 路径按是否存在允许的 carrier 分为 candidate 或 execution_only。
- 已实现 `slot_conflict`、`scope_conflict` 和 `invalid_route_binding`；与既有 source/callsite gap 共用稳定去重和排序。
- 已将反向 FlowTaint 收敛到同一正向 binding 状态机，返回统一的 Source→Sink 顺序。
- 已保证扫描器不把 execution_only 作为 TF finding；该结果仍可供关系图谱和 AI 上下文展示。
- 已补 Source/Sink slot 冲突、scope 冲突、非法 route binding、正反向一致性、Memory/SQLite gap parity 和 execution_only 分类测试。
- 状态：P0 主任务完成；跨过程 call frame 和更细粒度 framework binding 转入 P1。

### P1：完善调用上下文与框架 binding

1. 将轻量 `[]CallSiteID` 栈改为明确的 call frame，至少包含 caller、callee、CallSiteID、argument slot、return slot 和 occurrence。
2. 定义递归深度、同一调用点重入、异常返回、异步边界和 callback dispatch 的保守规则；无法证明配对时降级 candidate。
3. 为 route、callback、message、RPC、CLI 共用统一 FrameworkBinding DTO，不生成伪 `calls`。
4. HTTP adapter 增加 query/path/body/header/cookie 到 handler parameter、receiver 或局部返回值的具体绑定；没有 TargetValue 时维持 contract candidate。
5. 增加共享外部函数、同一行多调用、嵌套调用、递归和 callback 串线反例。

P1 验收：任何 `returns_to` 只能回到同一 frame；注册者、其他 handler 和同名 callable 不会进入 verified。

P1-A 实施结果（2026-09-19）：

- 已将字符串 CallSiteID 栈替换为结构化 call frame，记录 caller carrier、callee、CallSiteID、OccurrenceID 和 argument slot。
- `returns_to` 现在同时校验 callee、CallSiteID 和 OccurrenceID；不同 occurrence 或不同 callee 不得弹出 frame。
- Go、Java、JavaScript、Python 的 BaseFlow materializer 与 FullValueFlow 直出边均携带 `caller_callable`；查询调用帧优先使用该事实，不再把值载体当作 caller 证明。
- 嵌套调用按 caller、callee、CallSiteID、occurrence、argument slot 与受约束 return slot 保持后进先出；返回边必须匹配同一调用 occurrence。调用帧栈进入遍历状态 identity，递归重入由深度和状态预算界定，不再一律拒绝。
- 异步/goroutine 调用与闭包 capture 在缺少调度上下文时分别产生 `async_context_unsupported`、`callback_context_unsupported`，只能形成 candidate，且不会触发 FullValueFlow 自动升级为 verified。
- `caller_callable` 已进入关系图谱查询 DTO，并由 Memory/SQLite 一致性测试覆盖元数据往返。
- P1-A 的同步调用核心闭环完成。异常返回以及能证明 callback dispatch/async join 的专用事实尚未建模；在这些事实落地前不得进入 verified。

P1-B 实施结果（2026-09-19）：

- 已新增跨语言 `FrameworkBinding` DTO，并由合成、RouteMap 与 Phase 3 唯一 handler 解析出口统一生成；route binding 继续使用 `Provides -> route_to_handler`，不伪装成普通 `calls`。
- FlowTaint 只接受 authoritative route binding，并要求 HTTP helper 的 `returns_to.caller_callable` 与 runtime handler 完全一致；任意 handler 局部变量不再自动成为 Source。
- Go、Java、JavaScript、Python 已为 query/path/body/header/cookie/request helper 返回值补充语义类别和调用者归属。当前证据覆盖 helper 返回 carrier；没有具体 TargetValue 的直接参数注入仍保持 candidate，而非 verified。
- Memory 与 SQLite 的重复边写入统一保留 authoritative binding；作用域重写同步规范化 framework endpoint 和早期 `caller_callable` 身份。
- callback capture、goroutine/spawn 和异步调用在缺少专用 dispatch/join 事实时稳定产生 candidate gap，不进入 verified；本阶段没有以猜测补全这些机制。
- 关系图谱、ScanEngine、WebUI DTO 已公开 framework binding 字段，但传播判定仍唯一归属 CodeIndex FlowTaint 查询。
- `go-sec-code` 真值回归中 `/unsafe/dig -> os/exec.Command` 为 1 条 candidate、`gaps=0`，且不包含 `pkg.InitRouter`、`safe.DigHost`、`BadTemplate1/2`、`BadFileRead1/2`、`Ping`。
- P1-B 当前完成的是 authoritative route 与 HTTP helper-return 闭环；callback/async 的 verified dispatch、直接 handler 参数注入和更多框架适配继续按 P2/P3 capability/gap 机制实施，不得通过放宽节点可达性补齐。

### P2：实现可解释的 FullValueFlow

1. 先定义并实现 gap capability 表：每个 gap 映射到支持语言、升级机制、预算和可能新增的边类型。
2. 优先实现 `missing_value_flow`、`missing_return_binding` 和有完整 location identity 的 `missing_memory_binding`；字段、容器和 callback 后续分批接入。
3. EnrichedFacts 必须携带 analysis revision、origin、budget、capability 和 candidate owner，且不能覆盖 BaseFacts。
4. 收敛当前“局部重建并切换 Provider”与方案 overlay 的差异：短期明确标记 rebuilt revision；最终改为不可变 BaseGraph + 查询期 EnrichedFacts overlay。
5. 预算耗尽、机制不支持、升级失败分别产生 `budget_exhausted`、`unsupported_mechanism`、`upgrade_failed`，不得解释为不可达。
6. 同一 revision/candidate 自动升级一次；并发相同升级合并，revision 改变后才允许重试。

P2 验收：升级前 candidate，补齐全部 binding 后 verified；升级失败或预算耗尽仍为 candidate，基础图 fingerprint 不变。

### P3：多语言能力门禁与产品展示

1. 建立语言×机制 capability matrix，由 parser/indexer 注册，查询层只消费，不按语言名称写分支。
2. 第一批覆盖 Go、Java、JavaScript、Python；第二批按现有解析能力补 Kotlin、C#、PHP、Rust、C/C++、TypeScript。
3. 每种语言至少覆盖直接调用、参数、返回值、同调用点身份、局部 value flow、callback/函数值和一个明确 unsupported 机制。
4. WebUI 展示 BaseFacts/EnrichedFacts、classification 原因、gap、slot、CallSiteID、upgrade 状态、预算和 revision。
5. AI DTO 只接收统一路径证据与 candidate diagnostic；AI 结论独立存储，不回写 graph edge。

P3 验收：未声明能力的机制稳定降级 candidate；不同后端和 WebUI/API 对同一查询展示相同 classification、gap 和证据来源。

## 17. 实施与测试顺序

1. 先冻结 gap、call frame、capability 和 evidence-origin 契约，并补失败测试。
2. 实施 P0，只运行 traverse、flowquery、queryserv、pathmatch 和 parity 定向测试。
3. 实施 P1，补 Parser 多语言调用点与 framework adapter fixture。
4. 实施 P2，补 upgrade、revision、并发、预算与基础图不变测试。
5. 实施 P3，补 capability matrix、WebUI 和 AI DTO 测试。
6. 各阶段完成后执行 `gofmt`、`git diff --check` 和静态架构检查。
7. 全部阶段完成后再执行 Parser、Semantic、CodeIndex、mgsast 及 WebUI 全量测试。

不得为了让测试通过而放宽 verified 条件；新增事实缺失时应返回 candidate/gap，而不是增加节点可达性 fallback。

### P2 首批实施结果（2026-09-19）

- 已冻结 gap-to-capability、升级状态、证据来源、revision 和预算 DTO。
- Switchable Provider 已记录每个 candidate/revision 的升级结果，并抑制同 revision 重复升级；成功结果明确标记 `rebuilt_revision`。
- Query evidence、WebUI API 和前端诊断已透传升级状态；升级状态不会改变 verified 判定。
- 已补 graphprov、upgrade、CodeIndexQuery、WebUI 与前端定向测试。不可变 BaseGraph + 查询期 overlay、memory/field/container/callback 补边仍是后续 P2 增量。

## 18. 可执行剩余工作包（计划中）

本节把 P2/P3 剩余内容拆成可以独立开发和验收的工作包。实施必须按 `WP0 -> WP1 -> WP2 -> WP3 -> WP4 -> WP5 -> WP6 -> WP7` 推进；前一工作包未满足退出条件时，不得用后续展示、置信度或 AI 判断掩盖事实缺口。

### WP0：定位并修复 `arg_of` 事实丢失（已完成）

当前确定事实：

1. `TestPathmatchSQLiteUpgradeRetries` 中 FullValueFlow 升级只执行一次，但没有产生 Source 到 Sink finding；
2. 升级后的 SQLite 可查询到 `input -> complex` 的 `value_flow`，但查询不到 `complex -> Sink` 的 `arg_of`；
3. Go parser 的局部数据流定向测试可以生成 `arg_of`，候选重建测试也能生成复杂 `value_flow`；
4. 进一步检查证明：该 fixture 的局部变量名 `complex` 同时是 Go 内建标识符；parser 在 `exprSourcesIdentifier` 中先执行 builtin 排除，导致 AST 阶段没有生成 `arg_of`。因此首个丢失点是 parser/事实提取，而不是 resolver、SQLite 或 WebUI。

实施任务：

1. 使用同一 `Source -> input -> complex -> Sink(complex)` fixture，在以下检查点精确断言 `From`、`To`、kind、slot、CallSiteID、OccurrenceID、caller、scope 和位置：
   - parser `ExtractionResult.Edges` 与 `PendingDataflowFacts`；
   - `indexer/phase_1_parse.go` 分离 pending dataflow 前后；
   - `resolver/calltarget.ResolvePendingDataflowFacts` 输入与输出；
   - Memory/SQLite commit 后的原子边；
   - `graphquery` 和 mgsast provider 的读取结果。
2. 只修复第一个发生事实丢失的权威层，不在后续查询层合成替代 `arg_of`。
3. 如果事实被 pending dataflow 暂存，未解析时必须保留 pending fact 和 gap；不得无诊断删除。
4. 如果 resolver 重写端点，必须通过统一 `EdgeMutation/ReindexEdgesContext` 保留调用点、slot 和 caller metadata。
5. 为 BaseValueFlow 与候选 FullValueFlow 分别增加端到端断言，避免仅验证边数量。

主要检查位置：

- `parser/languages/*/dataflow_materializer.go`；
- `parser/basetypes/flow_facts*.go`；
- `codeindex/indexer/phase_1_parse.go`；
- `codeindex/indexer/internal/dataflow/`；
- `codeindex/resolver/calltarget/`；
- `codeindex/graph/graph_memory/`、`codeindex/graph/graph_sqlite/`；
- `mgsast/graphprov/dbgen/full_value_flow_search_test.go`。

定向测试：

```text
parser:    go test ./languages/golang -run 'TestGoDataflow_(CallArgOf|BaseAndFullOwnership|FullValueFlowCandidateScope)' -count=1
codeindex: go test ./indexer ./resolver/calltarget -run 'ArgOf|PendingDataflow|FullValueFlow' -count=1
mgsast:    go test ./graphprov/dbgen -run 'TestPathmatchSQLiteUpgradeRetries|TestGenerateWithCandidatesRebuildsResolverAndContracts' -count=1
```

退出条件：升级前为带 `missing_value_flow` 的 candidate；升级后得到完整 `Source return slot -> input -> complex -> Sink argument slot` verified；删除 `arg_of` 后 verified 消失并返回确定 gap。

WP0 实施结果（2026-09-19）：

1. Go data-flow identifier lookup now returns an existing lexical binding before checking builtin/keyword exclusions, preserving valid shadowing semantics.
2. Resolver pending `arg_of` handling now supports a bare same-file local/parameter and checks `member_of`/`param_of` ownership when caller metadata is available.
3. Added parser, resolver, and SQLite upgrade regression assertions for `complex -> Sink` with public argument slot 1.
4. Targeted parser, resolver, and mgsast tests pass; at the time of this historical record, the full-workspace test had not yet run.

### WP1：建立 BaseFacts/EnrichedFacts 查询视图

目标是用不可变基础图和查询期增强事实替代 Provider 整体切换。

实施任务：

1. 在 CodeIndex 查询域定义唯一权威的 `EnrichedFactSet`，至少包含 candidate owner、base revision、analysis contract、capability、budget、origin、nodes、edges、gaps 和 truncation。
2. 定义只读 `GraphView = BaseFacts + EnrichedFacts`。overlay 只在当前查询/session 生命周期内存在，不写入 Memory/SQLite，不递增基础图 revision。
3. overlay 的边仍使用 `basetypes` 原子边类型及稳定身份；来源是独立 evidence-origin 字段，不能借用 `Confidence` 或伪造新的 EdgeKind。
4. BaseFacts 与 EnrichedFacts 相同逻辑边合并时，保留基础事实为权威，同时把增强 provenance 合并到查询证据；增强事实不能覆盖冲突的 scope、slot 或调用点身份。
5. GraphView 必须为正向、反向、pair-path、neighborhood 和关系图谱搜索提供同一读取语义，禁止每个入口自行拼接 overlay。
6. `rebuilt_revision` Provider 保留为迁移期适配器；GraphView 完成后生产查询切换到 `query_overlay`，随后删除生产路径对 Provider 替换的依赖。

推荐职责边界：

- `codeindex/graph/graphquery`：GraphView、overlay 合并和遍历；
- `codeindex/tools/toolscontract`：稳定查询 DTO；
- `mgsast/graphprov`：兼容映射，不拥有第二套合并或遍历算法；
- `mgsast/scanengine/pathmatch`：决定是否申请升级和重新查询，不解释底层边。

退出条件：相同 BaseGraph fingerprint 在升级前后不变；同一 revision/candidate 的 GraphView 可稳定复现；关闭 overlay 后查询恢复纯 BaseFacts 结果。

WP1 实施结果（2026-09-19）：

- `traverse.NewGraphViewWithFacts` 提供只读 `BaseFacts + EnrichedFacts` 视图，覆盖节点、边、正向/反向/batch/snapshot 读取。
- overlay 使用统一 `basetypes.EdgeKeyOf` 去重，基础事实优先；增强边通过 `fact_origin` 和 `analysis_revision` 元数据标识，冲突不覆盖基础边。
- Memory 定向测试证明 overlay 查询不修改基础图，新增节点可在同一 view 读取，逻辑冲突保留基础事实。
- FullValueFlow 的旧 rebuilt Provider 仍作为兼容路径存在，尚未强制替换生产入口。

### WP2：完成升级生命周期与并发隔离

实施任务：

1. 以 `analysis revision + query contract + candidate identity + capability + budget contract` 作为升级身份，禁止只按函数 ID 去重。
2. 同身份并发请求使用 single-flight 合并；等待者共享结果，但各自保留取消和 deadline。
3. 同 revision 自动升级一次；`upgrade_failed` 是否允许人工重试必须由显式策略决定，不能无限自动重试。
4. revision 变化后旧 overlay 立即失效；正在读取旧视图的 session 保持快照一致性，新查询使用新 revision。
5. 分别记录 `upgraded`、`budget_exhausted`、`unsupported_mechanism`、`upgrade_failed`、`already_attempted`；任何失败都保持 candidate，不解释为不可达。
6. 将当前全局 status snapshot 收敛为查询相关状态，避免其他 candidate 的升级状态混入当前响应。

退出条件：并发相同请求只执行一次分析；不同 revision、scope、budget 或 candidate 不串用；Memory/SQLite 基础查询与 overlay 查询均保持一致。

WP2 实施结果（2026-09-19）：

- 升级尝试身份加入当前 analysis revision、candidate capability 和归一化 budget；同 revision 重复请求不重建，revision 变化允许重新构建。
- Provider replacement 仍由 `upgradeMu` 串行化，查询通过读锁保持一个 backend snapshot；已有 GraphSession/ReadSession 并发测试继续通过。
- 状态快照按 candidate/revision 稳定排序，旧 revision 状态不覆盖新 revision。query contract 仍由上层 candidate owner/gap contract 表达，尚未独立建模为字段。

### WP3：补齐 gap-to-capability 和传播能力

第一批只实现具有稳定 AST/位置身份的机制：

| Gap | 首批处理 | verified 条件 |
|---|---|---|
| `missing_value_flow` | 补局部表达式、赋值、返回值传播 | 两端 carrier 与 owner 可证明 |
| `missing_return_binding` | 补具体调用 occurrence 的返回 slot | callee、CallSiteID、occurrence、return slot 完整匹配 |
| `missing_memory_binding` | 仅支持具有明确 allocation/location identity 的内存单元 | read/write 指向同一 location，且不存在 alias 冲突 |
| field/container gap | 先作为 candidate；具备 base object、field/key identity 后分批启用 | 不能只按字段名或容器变量名连接 |
| callback/async gap | 保持 unsupported，直到有 dispatch/join 事实 | callback target、dispatch occurrence、join/return 关系可证明 |

`reads/writes` 处理规则：

1. 原始 `reads/writes` 继续属于 FlowData，不直接进入 verified carrier；
2. FullValueFlow 可消费它们建立临时 memory binding，但只有 location identity、读写方向、owner/scope 和时序约束均成立时，才投影为查询期 `memory_value/value_flow` 证据；
3. 无唯一 location、可能别名或跨线程顺序未知时返回 gap，不得通过置信度升级；
4. 不得全局删除或永久降级 `reads/writes`，否则会造成真实字段、容器和内存传播漏报。

退出条件：每种 gap 都有 supported、unsupported、budget exhausted 和冲突反例；新增能力不会改变已有错误路径排除结果。

WP3 实施结果（2026-09-19）：

- 保留原始 `reads/writes` 为 FlowData 宽边；FlowTaint 在已有 carrier 后遇到它们时返回 `missing_memory_binding`，不把字段可达性当作 verified 污点证明。
- `CapabilityForGap` 已覆盖 value flow、return binding、memory、field、container、callback 和 async；未知 gap 不触发隐式升级。
- 真实 memory-location enriched binding、field/container alias 证明和 callback/async dispatch 仍按 unsupported/candidate 处理，未用置信度替代值语义。

### WP4：Memory/SQLite 与查询方向一致性

实施任务：

1. 建立共享 conformance suite，输入同一 BaseFacts、EnrichedFacts 和查询请求，对比完整路径、gap、classification、slot、call frame、origin、revision 和 truncation。
2. 覆盖正向、反向、双向、零路径、unresolved、candidate branch 和 overlay 开关。
3. SQLite reader session 必须在一次查询内固定 revision；升级发布不得使已开始的路径读取混合两个 revision。
4. 对 overlay 节点/边使用与基础图相同的过滤、预算、稳定排序和去重规则。
5. 增加 race 测试验证升级、关闭、读取和 revision 失效不存在数据竞争或 use-after-close。

退出条件：Memory/SQLite 对同一输入返回逐字段一致结果；正反向查询恢复同一 Source→Sink 证据顺序。

WP4 实施结果（2026-09-19）：

- 新增 Memory/SQLite 共享 `BaseFacts + EnrichedFacts` overlay parity，覆盖正向和反向邻接、节点补充、逻辑边冲突及 revision/origin 元数据。
- overlay 只读合并，不修改基础图；旧 Provider replacement 仍由读锁保证单次 session 的 backend 快照。
- 完整 conformance（路径、gap、classification、并发 race 和跨 revision session）仍待 WP7 前继续扩展。

### WP5：接入关系图谱搜索和 WebUI

实施任务：

1. 关系图谱搜索增加 `facts=base|enriched|combined` 选择，默认 `combined` 但必须逐边显示来源；安全审计 verified 仍由 FlowTaint 状态机裁决。
2. 如果 FullValueFlow 仅产生现有 `value_flow/arg_of/returns_to`，不得新增同义边类型；如确需新增 field/container/memory 节点或边，必须先在 parser `basetypes` 注册，再同步：
   - `RelationDescriptor/RelationFamily`；
   - Memory/SQLite round-trip；
   - graphquery edge filter、正反向遍历和稳定签名；
   - toolscontract/graphprov DTO；
   - WebUI 类型、筛选、图例和路径渲染。
3. WebUI 展示 classification 原因、gap、Source/Sink slot、CallSiteID、occurrence、call frame、base/enriched origin、capability、budget、revision 和升级状态。
4. invalid/filtered 路径只显示 diagnostic，不混入数据流路径数量。
5. AI 输入使用与 WebUI 相同的统一 evidence DTO；AI 结论单独保存，不回写图或改变 verified。

退出条件：用户可以区分基础事实、动态补充事实和 AI 结论；关系图谱能查询增强边，但增强边不会污染普通调用流或路由关系。

WP5 实施结果（2026-09-19）：

- 未新增同义 EdgeKind/NodeKind；增强事实继续使用现有 `value_flow`、`arg_of`、`returns_to`，以 `fact_origin` 与 `analysis_revision` 元数据标识来源。
- graphprov、FlowQuery、QueryServ 的 Edge DTO 已透传来源和 revision，现有关系图谱的边过滤、正反向遍历和 WebUI/API 路径可以检索并展示 enriched 边。
- 安全 verified 仍由 FlowTaint 分类裁决；overlay 元数据不会把 `route_to_handler` 或普通 `calls` 扩大为污点边。

### WP6：建立多语言 capability matrix

实施任务：

1. capability 由 parser/indexer 注册，查询层按机制读取，不允许 `switch language` 决定传播语义。
2. 第一批 Go、Java、JavaScript/TypeScript、Python；每种语言至少覆盖参数、返回、局部赋值、同一行多调用、嵌套调用、共享 callee 和一个 unsupported 机制。
3. 第二批 Kotlin、C#、PHP、Rust、C/C++ 只在相应 parser 已能输出所需原子事实后启用；未声明能力稳定返回 candidate。
4. 框架适配只负责生成 FrameworkBinding，FlowTaint 不为具体框架或 `go-sec-code` 增加特殊传播分支。

退出条件：删除语言名称后核心遍历仍可工作；能力差异只影响 capability/gap，不改变 verified 定义。

WP6 实施结果（2026-09-19）：

- 核心传播继续只依赖 EdgeKind、slot、CallSiteID、occurrence、owner 和 gap capability，不包含语言或具体框架分支。
- Go、Java、JavaScript/TypeScript、Python 已有参数、返回、局部赋值及 FullValueFlow 定向 fixture；未声明能力仍按 candidate/gap 处理。
- 语言 handler 通过统一 `CapabilityProvider` 暴露能力，FlowTaint 不为 `go-sec-code` 或任一语言增加特殊路径。

### WP7：最终回归、性能和文档收口

分阶段测试原则：WP0-WP6 期间只运行受影响包和已知真值 fixture；WP7 才执行全量测试。

最终测试顺序：

1. Parser 各语言 dataflow、callsite 和 framework fixture；
2. CodeIndex resolver、pending dataflow、Memory/SQLite conformance、graphquery；
3. mgsast graphprov、pathmatch、rulescan、WebUI 后端；
4. WebUI 组件测试与生产构建；
5. `/unsafe/dig`、共享外部函数、同名 handler、callback/async、field/container/memory 真值回归；
6. workspace 快速测试、完整测试、race/vet、`git diff --check`；
7. FullValueFlow 候选规模、边预算、查询延迟和峰值内存 benchmark。

文档收口要求：

- 在 parser、codeindex、mgsast 的 `implementation-notes.md` 记录最终职责边界和取舍；
- 将实施状态表逐项更新为已完成或明确延期；
- 把与本次无关的全量测试失败继续记录到根 `TODO/全量测试已知问题*.md`，不得通过放宽 FlowTaint 语义修复。

WP5/WP6 定向验证（2026-09-19）：

- `go test ./tools/toolscontract ./tools/flowquery ./tools/queryserv -run 'TestEdgeInfoJSONPreservesOriginEvidence|TestEdgeInfoExposesOriginEvidenceMetadata|Test.*Flow|Test.*Overlay' -count=1` 通过。
- `go test ./graph/graphquery/traverse -run 'TestGraphViewFactsOverlay' -count=1` 通过。
- 多语言完整能力矩阵和 WP7 最终验收尚未完成；workspace 编译与全量测试的后续复验见下文。

## 19. 任务级验收矩阵

| 工作包 | 必须通过的正例 | 必须拒绝或降级的反例 | 主要产物 |
|---|---|---|---|
| WP0 | `Source -> input -> complex -> Sink(slot 1)` | 缺 `arg_of`、slot 冲突 | 事实丢失根因修复、跨层测试 |
| WP1 | overlay 补边后 verified | BaseGraph 被修改、overlay 冲突覆盖基础事实 | GraphView/EnrichedFactSet |
| WP2 | 同 revision 并发只升级一次 | 跨 revision/scope/candidate 复用 | 生命周期与并发测试 |
| WP3 | 明确 memory location 传播 | alias、未知时序、callback 无 dispatch | capability/gap 实现 |
| WP4 | Memory/SQLite 逐字段相同 | 正反向分类或证据顺序不同 | conformance suite |
| WP5 | 图谱可检索 enriched 边并标明来源 | enriched 边进入普通 calls/route | API/WebUI/图谱搜索 |
| WP6 | 首批四类语言机制通过 | 未声明能力被误判 verified | capability matrix |
| WP7 | `/unsafe/dig` 唯一正确路径及全量绿线 | `InitRouter`、其他 handler 串线 | 完整测试与性能报告 |

## 20. 最终验收标准

1. `/unsafe/dig -> os/exec.Command` 不出现 `pkg.InitRouter`、`safe.DigHost`、`BadTemplate1/2`、`BadFileRead1/2`、`Ping`；
2. verified 的每条边都能说明 carrier、owner、scope、调用 occurrence 和 slot；
3. `route_to_handler`、callback/message/RPC/CLI binding 均不伪装成普通 `calls`；
4. 删除任一 Source binding、`value_flow`、`arg_of`、`returns_to` 或 Sink binding 后，verified 必须消失并产生确定 gap；
5. 原始 `reads/writes` 不直接证明污点，但明确 memory binding 可以通过 EnrichedFacts 参与 verified；
6. FullValueFlow 失败、超预算或不支持时保持 candidate，不能变成“无路径”；
7. BaseGraph fingerprint 在查询期升级前后保持不变；
8. Memory、SQLite、API、WebUI 和 AI evidence 对 classification、gap、origin、revision 给出一致结果；
9. 关系图谱可搜索新增节点/边，但默认调用图和路由图语义不被扩大；
10. 置信度只用于排序和展示，任何 verified 均由值语义和 binding 证明；
11. 核心传播算法只有 CodeIndex graphquery 一套，FlowData、FlowTaint、WebUI 和 AI 通过策略或 DTO 复用，不各自实现遍历；
12. 定向、全量、并发和性能门禁全部通过，且没有通过修改 fixture 真值或放宽 verified 条件规避失败。

WP7 验收结果（2026-09-19）：

- 通过：parser/semantic/codeindex/mgsast 编译回归、四项静态架构检查、semantic 全量测试、WebUI 前端 31 个测试文件/175 个测试、FlowTaint 相关定向测试。
- parser 全量在既有 `TestRepeatedExtractionPreservesNodeAndEdgeSnapshot` 的 Kotlin/Rust digest 不一致处停止；codeindex 全量在 `TestMemoryStoreConformance/ApplyEdgeMutation` 的非确定替换处失败；mgsast 全量另有 WebUI embed 缺失和 provider token 配置失败。
- 失败均已记录到根 `TODO/全量测试已知问题-2026-09-19-FlowTaint.md`，未通过放宽 FlowTaint verified 语义规避。
- 因上述非本次问题仍存在，WP7 的“全量绿线”退出条件暂不宣称完成；FlowTaint 实施本身的 WP0-WP6 退出条件已具备定向证据。
- 受影响包 race/vet 通过：CodeIndex `graphquery/traverse`、`flowquery`、`queryserv`，以及 mgsast `graphprov`、`sqlite`、`upgrade`、`dbgen`。

## 22. WP1-WP5 continuation (2026-09-19)

- WP1: Memory/SQLite parity now covers bound and unbound field writes. The
  same query must yield the same verified path or `missing_memory_binding` gap.
- WP2: QueryView scope forwarding and FlowData/FlowTaint evidence projection
  are covered by shared tests; traversal remains the sole classification
  authority.
- WP3: The `/unsafe/dig` route, explicit `GetQuery` return slot, and
  `os/exec.Command` argument slot regression remain the acceptance oracle.
- WP4: WebUI flow responses now expose path-level classification counts for
  verified, candidate, and execution-only evidence without changing query
  semantics.
- WP5: The 11-language capability matrix remains conservative. Matrix
  coverage does not imply verified support: missing call-site, FullValueFlow,
  or memory capability continues to produce candidate/gap evidence.

Targeted tests for CodeIndex queryserv, mgsast graphprov/webui, and the
frontend flow components passed. Workspace-wide, race, and performance
acceptance remain intentionally deferred until all work packages are done.

## 23. P6-P8 continuation (2026-09-19)

- Query parity now covers both forward bound `writes` and reverse bound
  `reads`, including their unbound field gaps.
- Query classification remains traversal-owned; presentation filters operate
  only on already materialized paths.
- WebUI flow search accepts explicit classification filters and recomputes
  shown-window counts after scope/filter application.

## 24. P9 continuation (2026-09-19)

- Classification filters no longer manufacture `no_path` gaps when they
  exclude otherwise reachable paths.
- Provider edge reads now bind backend and overlay facts under one read lease,
  preventing nested `RWMutex` acquisition from deadlocking concurrent overlay
  publication.
- Real parser fixtures cover Go, Java, JavaScript, and Python value-flow
  chains; the remaining languages stay capability-gated until their facts
  satisfy the same binding contract.

## 21. WP8-WP13 实施进展（2026-09-19）

| 工作包 | 本轮结果 | 状态 |
|---|---|---|
| WP8 生产 overlay 接入 | 增加 `WithQuerySessionFacts`，为请求级不可变 overlay 提供统一入口；FullValueFlow 当前仍由升级 Provider 重建后切换，生产事实生产者接入仍待完成 | 部分完成 |
| WP9 facts 查询与 WebUI | Graph DTO、查询接口和 WebUI edge endpoint 支持 `facts=base|enriched|combined`，并展示 origin/revision；当前过滤属于展示层，未改变传播语义 | 部分完成 |
| WP10 Memory/SQLite conformance | 修复 Memory 显式 mutation 在 converging replacement 时错误保留旧 provenance 的问题；与 SQLite 的 replacement、upsert、Vias 结果一致 | 已完成定向项 |
| WP11 memory/field gap | bound memory location + owner + field/container identity 才能让 reads/writes 进入 FlowTaint carrier；未绑定时稳定产生 `missing_memory_binding` | 部分完成 |
| WP12 多语言 capability matrix | 增加语言无关 capability 常量和 11 种语言矩阵测试；未声明能力仍降级为 candidate/gap | 已完成定向项 |
| WP13 清理既有全量失败 | Kotlin/Rust 快照已按有意的 callsite/dataflow 事实变化更新；既有 mgsast embed/provider 配置问题仍保留并记录 | 部分完成 |

本轮定向验证（截至 2026-09-19）：parser capability/dataflow/snapshot、CodeIndex taint/overlay/conformance、mgsast query/WebUI/graphprov 均通过；当时尚未执行最终 workspace 全量、race、性能验收。

2026-09-20 当前复验：workspace 编译、静态架构检查及 Parser、Semantic、CodeIndex、Mgsast 全量测试均通过；race/vet/fuzz、性能验收、完整多语言能力矩阵和剩余事实生产者仍未完成，因此仍不得宣称最终验收通过。
## 2026-09-19 P10 定向实施记录

- parser 新增第二梯队语言的提取边界夹具，确认 AST/节点提取可用但能力声明仍保持保守，不将不支持 FullValueFlow 的语言提升为 verified。
- switchable provider 新增 overlay revision 替换回归，确认 r2 发布后 enriched/combined 查询不返回 r1，并保留 revision 与 fact-origin 元数据。
- 本轮仅执行定向 parser、provider、WebUI、Memory/SQLite parity 测试；全量测试、race、性能验收当时继续延期，后续 workspace 全量复验结果见上文。
