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
