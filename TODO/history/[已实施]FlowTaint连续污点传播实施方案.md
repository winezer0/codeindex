# FlowTaint 连续污点传播实施方案

## 1. 背景与问题

当前 `FlowTaint` 在统一图查询中同时允许执行流边与数据流边，并通过“路径至少包含一条数据流边”排除纯调用路径。该方案适合发现候选链，但不能证明 Source 的值连续到达 Sink：路径中的数据边可能与 Source、Sink 无关，也可能被缺少参数绑定证据的调用边错误拼接。

本文将 `FlowTaint` 提升为连续、可审计的跨过程值传播查询，并保持以下语义边界：

- `FlowCall`：执行可达性，只包含调用语义。
- `FlowGraph`：允许执行边和数据边混合展示，不要求连续污点证据。
- `FlowTaint`：Source value 必须通过连续值绑定到达 Sink argument。

## 2. 目标与非目标

### 2.1 目标

1. 防止不相关数据边通过调用关系拼接成污点链。
2. 支持函数调用、方法分派、路由入口、返回值、闭包、异步和常见容器传播。
3. 使用统一语言无关中间表示，避免查询器包含语言特判。
4. 对证据完整度分级，区分已验证链、候选链和执行链。
5. Memory 与 SQLite 使用相同查询语义和结果顺序。
6. 保留预算、置信度、动态候选和未解析边诊断能力。

### 2.2 非目标

- 不在查询时解析源码或根据文本猜测参数映射。
- 不把 `calls`、`route_to_handler` 或 `method_dispatch_to` 本身视为值传播。
- 不要求第一阶段立即覆盖反射、运行时代码生成和所有框架隐式绑定。
- 不为旧索引实现兼容分支；能力缺失通过明确诊断和重新构建索引处理。

## 3. 正确性定义

一条可报告的已验证污点链必须同时满足：

```text
Source semantic node
  -> Source value
  -> zero or more continuous value transitions
  -> Sink argument value
  -> Sink semantic node
```

并满足以下约束：

1. Source 与具体 value 节点有明确绑定。
2. 每次跨过程跳转都有调用点、参数位置或返回位置证据。
3. 方法分派候选与对应调用点保持关联。
4. Sink 与实际危险参数位置绑定，而不是仅到达 Sink 函数节点。
5. 调用上下文匹配，不能把不同调用点或不同参数的值串联。
6. 至少存在一次实际数据传播；Source 与 Sink 为同一 value 时允许零长度值链，但仍需两端绑定证明。

## 4. 统一中间表示

### 4.1 复用的持久化基础边与值语义边界

继续复用现有规范化数据事实，但必须区分“值传播”和“访问事实”：

- 值传播边：`value_flow`、`arg_of`、`returns_to`、`captures`、`sends` / `recvs`；
- 访问事实：`reads` / `writes`，表示某个节点访问了变量、字段或内存位置，不单独证明该位置中的值就是当前污点载体。

`reads` / `writes` 不是应当删除的“非污点边”。它们可以参与污点传播，但只有在同时存在稳定的内存位置、载体身份、所有者/作用域及读写方向绑定时，才能投影为可验证的值传播；否则只能作为 FlowData 的访问证据或 FlowTaint 的候选边，不能直接改变 `CarrierID`。

因此：

- `FlowData` 继续保留较宽的访问/数据关系查询能力；
- `FlowTaint` 只消费已经绑定到具体值载体的传播事实；
- 原始 `reads` / `writes` 事实必须保留，不能通过简单删除来“修复”误报。

现有执行边只提供上下文：

- `calls`
- `instantiates`
- `spawns`
- `framework_entry`
- `route_to_handler`
- `method_dispatch_to`

结构边如 `provides`、`implements`、`extends` 不能直接进入污点路径；它们只可作为查询时投影执行边的证据。

### 4.2 标准值绑定事实

各语言提取器必须输出或允许 codeindex 确定性推导以下语言无关事实：

| 绑定 | 来源 | 目标 | 必要属性 |
|---|---|---|---|
| Source binding | Source/contract | value | source 类型、位置、证据 |
| Argument binding | argument value | call site slot | 参数序号或命名参数 |
| Parameter binding | call site slot | callee parameter | call site、目标、参数位置 |
| Receiver binding | receiver value | callee receiver | call site、分派目标 |
| Return binding | callee return | call result value | call site、返回位置 |
| Sink binding | argument value | Sink |危险参数位置、规则标识 |
| Capture binding | outer value | closure capture | capture identity |
| Message binding | sent value | received value | channel/topic/queue identity |

优先使用已有边表达事实；只有现有边无法无歧义表达时才新增 `basetypes.EdgeKind`。新增边必须由 parser 定义常量，并遵守统一方向语义。

### 4.3 调用点身份

跨过程绑定必须携带稳定的 `CallSiteID`。仅使用 caller、callee 和行号不足以区分同一行多个调用。推荐身份输入：

```text
workspace + project + file + lexical scope + start/end position + expression ordinal
```

参数使用规范化 slot：

```text
receiver
positional:0..N
named:<name>
variadic:<index>
return:0..N
```

共享外部函数（例如 `fmt.Sprintf`、`GetQuery`、`Cmd.Output`）不能作为无上下文的汇聚节点。每一次调用都必须通过 `CallSiteID`、调用表达式 occurrence 和 slot 配对；否则一个调用点的返回值可能错误流入另一个调用点的局部变量。实现可以使用调用点 occurrence 节点，也可以使用有界调用上下文，但不能只依赖函数节点上的普通 BFS。

### 4.4 路由注册与执行调用边界

路由注册产生的是 HTTP contract 到 handler 的入口关系，例如：

```text
http::GET::/unsafe/dig --route_to_handler--> unsafe.DigHost
```

它不是 `pkg.InitRouter` 对所有注册 handler 的普通 `calls` 边。`pkg.InitRouter` 只负责注册时执行，不能因此把所有被注册函数串成同一条运行时调用链。若提取器先把注册表达式建模成引用/访问事实，投影层必须在识别出路由参数后生成专用的 `route_to_handler` 入口边，并保留原始事实供诊断。

## 5. 查询模型

### 5.1 污点状态

`FlowTaint` 使用产品图状态，而不是普通节点可达性：

```go
type TaintState struct {
    NodeID       string
    CarrierID    string
    SourceBound  bool
    SinkBound    bool
    DataSteps    int
    CallStack    []CallFrame
    Confidence   float64
}

type CallFrame struct {
    CallSiteID string
    TargetID   string
    Slot       string
}
```

实际实现应使用持久化/共享结构或上下文摘要控制状态规模，不能在每次扩展时复制完整调用栈。

### 5.2 状态转换

- 普通数据边：仅在边的输入等于当前 carrier 时传播。
- 原始 `reads` / `writes`：不得直接改变 `CarrierID`；只有在内存位置、载体、所有者/作用域和读写方向均已绑定时，才能转换为值传播状态，否则保留为访问证据或候选边。
- 实参到形参：要求 `CallSiteID`、目标和 slot 匹配，然后压入调用上下文。
- 返回值到调用结果：要求返回绑定与栈顶调用点匹配，然后弹出上下文。
- Receiver：按独立 slot 处理，禁止与普通参数互换。
- 路由入口：只有路由参数、请求对象、body/query/path/header 等明确绑定才产生 Source value。
- Sink：只有到达规则声明的危险参数 slot 才设置 `SinkBound`。
- 执行投影边：可以约束候选目标，但不能单独改变 carrier 或增加 `DataSteps`。

`route_to_handler` 只建立执行入口上下文，不自动把 handler 内所有局部变量视为 Source value。若没有 HTTP 适配器提供 query/path/body/header/request 到具体参数或对象字段的绑定，结果最多是执行候选，不能报告为确定污点。

### 5.3 报告条件

```text
verified:
  SourceBound && SinkBound && every cross-context transition is proven

candidate:
  SourceBound && partial value path exists && one or more required bindings are missing

execution_only:
  only FlowCall/FlowGraph reachability exists
```

`FlowTaint` 默认仅把 `verified` 放入确定路径；`candidate` 放入 `PotentialPaths/Gaps`，不得混入确定结果。

迁移期间，旧版“路径上存在至少一条数据边”只能作为 candidate 兼容结果；不得继续作为 verified 的判定条件。

## 6. 多语言提取器设计

### 6.1 统一要求

每个提取器只负责产生本语言可证明的局部事实：

1. 函数/方法参数与返回位置。
2. 调用表达式、receiver、实参及其 slot。
3. 赋值、字段读写、索引读写和解构传播。
4. 闭包捕获和异步传值。
5. 能确定的路由输入和框架参数绑定。

跨文件目标解析、接口分派候选、路由 handler 投影和跨过程绑定由 codeindex 负责。查询器只消费标准事实，不识别语言名称。

### 6.2 语言差异矩阵

| 语言族 | 重点处理 | 主要风险 |
|---|---|---|
| Go | 多返回值、receiver、接口分派、goroutine、channel、variadic | interface 候选、隐式地址/解引用 |
| Java/Kotlin | overload、virtual dispatch、constructor、lambda、getter/setter | 泛型擦除、框架注入、协程 |
| JavaScript/TypeScript | 动态属性、spread/destructure、callback、Promise、async | 动态调用目标、原型链、类型缺失 |
| Python | positional/keyword、`*args/**kwargs`、bound method、decorator、generator | monkey patch、动态属性、装饰器改写 |
| C/C++ | 指针/引用、函数指针、宏、构造析构、virtual dispatch | alias、内存模型、模板实例化 |
| C# | property、delegate/event、async/await、extension method、ref/out | LINQ、依赖注入、隐式状态机 |
| Rust | ownership/borrow、trait dispatch、closure、Result/Option、async | 生命周期抽象、宏展开、trait object |
| PHP | array、动态调用、closure use、framework request binding | 魔术方法、动态 include、弱类型 |

矩阵描述实现关注点，不代表当前提取器已经具备对应能力。每种语言必须通过能力清单和测试证明支持级别。

### 6.3 能力分级

- `unsupported`：没有稳定 value 或调用点事实，禁止输出 verified。
- `intra_procedural`：仅函数内连续值流。
- `inter_procedural_partial`：部分调用、参数或返回绑定可用，缺口输出 candidate。
- `inter_procedural`：普通调用与方法调用完整。
- `framework_aware`：路由、依赖注入、异步或消息边界具备明确绑定。

能力状态应按语言和机制分别统计，不能用单一语言布尔值掩盖局部缺失。

## 7. Source、Sink 与框架边界

Source/Sink 规则必须声明值位置，而不是只声明函数名称：

```text
source: return | receiver | parameter:<slot> | framework:<binding>
sink:   receiver | parameter:<slot> | variadic:<range>
```

HTTP 路由的 `route_to_handler` 只证明入口执行关系。请求值进入 handler 需要框架适配器产生绑定，例如：

```text
HTTP query "cmd" -> handler parameter cmd
HTTP body field "name" -> request struct field Name
request object -> handler request parameter
```

无法确定具体字段时，可以绑定请求对象整体并标记保守置信度，但结果只能按证据等级报告。

以当前 Go 场景为例，期望的值证据应能明确表示：

```text
http::GET::/unsafe/dig
  --route_to_handler--> unsafe.DigHost
  --framework binding--> c.GetQuery("host") 的返回值 host
  --value_flow--> cmd
  --sink binding--> os/exec.Command 的危险参数 slot
```

`route_to_handler` 不能替代 `GetQuery("host") -> host -> cmd` 的 Source binding；同样，Sink 规则必须声明危险参数位置。仅到达 `os/exec.Command` 函数节点，或仅存在一条执行边，都不能证明数据流已经到达 Sink。

## 8. 动态分派与未解析关系

动态候选扩展必须满足：

1. 只使用显式 resolver candidates，禁止查询器按名称猜测。
2. 每个候选形成独立状态分支并保留候选证据。
3. 参数绑定基于候选签名重新校验；参数数量或 slot 不匹配时拒绝分支。
4. 受 `MaxCandidates`、`MaxFanout`、`MaxStates` 和总边预算约束。
5. 未解析调用形成 gap，不得跨过未解析边继续构造 verified 链。

## 9. 精度、性能与终止性

状态去重键至少包含：

```text
node + carrier + context summary + source binding + resolution state
```

仅按 NodeID 去重会错误合并不同参数和调用上下文。为控制复杂度：

- 使用 bounded call-string，默认保留最近 2～3 个调用点。
- 对递归采用 SCC/context summary，而不是无限增长调用栈。
- 对字段敏感路径设置最大字段深度。
- 对数组/Map 在索引未知时降级为 summary element，并降低置信度。
- 达到预算时返回 lower bound 与明确 truncation reason，不能声明不可达。

## 10. 包职责与依赖方向

```text
parser/basetypes
  定义标准节点、边、slot、binding 和能力常量
        ↓
各语言 parser/semantic extractor
  产生语言局部事实
        ↓
codeindex resolver/projector
  解析目标并构造跨过程与框架绑定
        ↓
codeindex/graph/graphquery
  执行统一 FlowTaint 状态遍历和证据分级
        ↓
mgsast scanengine / WebUI
  转换请求、消费结果、展示证据，不复制传播算法
```

Memory 与 SQLite 只实现事实读取接口；不得分别实现污点算法。查询时投影必须由统一 GraphView 完成。

## 11. 分阶段实施

### 阶段零：问题基线与事实盘点

1. 固化 `/unsafe/dig -> os/exec.Command` 当前原始节点、边、来源位置和 Kind，区分真实值边与执行/注册投影边。
2. 单独确认 `pkg.InitRouter -> handler` 的关系来自路由注册解析、调用解析还是 WebUI 投影，禁止在修复前凭展示结果猜测层次。
3. 固化当前错误结果与期望结果：不允许 `safe.DigHost`、`BadTemplate*`、`BadFileRead*`、`Ping` 通过 `InitRouter` 串入 `/unsafe/dig` 的 verified 数据流。

### 阶段一：事实盘点与契约

1. 逐语言统计 value、argument、parameter、return、receiver、capture、异步以及内存 `reads` / `writes` 事实覆盖率。
2. 定义 `CallSiteID`、occurrence、slot、binding 元数据及能力报告。
3. 明确 FlowData、Access、Value、Taint 四类边的方向和查询契约，避免把访问事实隐式当作值传播。
4. 建立缺失事实诊断，不改变现有 `FlowTaint` 结果。

### 阶段二：普通跨过程传播

1. 实现实参到形参、receiver 和返回值绑定。
2. 在 `QueryContext` 增加独立 `TaintState` 转换器。
3. 以 `verified/candidate/execution_only` 替换 `pathHasDataFlow` 布尔判断。
4. 对共享外部函数使用 occurrence 或有界调用上下文，禁止不同调用点的返回值和局部变量交叉合并。

### 阶段三：框架与动态能力

1. 实现 route Source binding 和 Sink slot binding。
2. 接入方法分派、闭包、goroutine/async、channel/message 绑定。
3. 按语言能力分级启用 verified 结果。

### 阶段四：收敛旧逻辑

1. 删除 `pathHasDataFlow` 报告门槛及其他重复污点判断。
2. scanengine、调用流和 WebUI 只调用统一查询能力。
3. WebUI 将结果区分为 verified value/taint path、candidate/gap 和 execution-only path，并展示关键 binding。
4. 更新基线、性能预算和实现说明。

## 12. 测试与验收矩阵

每个受支持语言至少覆盖：

### 正例

- Source 参数经过局部变量进入 Sink 参数。
- caller 实参进入 callee 形参后到达 Sink。
- callee 返回值进入 caller Sink。
- route 输入经 handler 到达 Sink。
- 接口/虚方法候选中正确目标形成路径。
- value 节点与函数节点混合展示且证据顺序稳定。

### 反例

- 纯调用链没有数据绑定。
- 路径中存在一条与 Source 无关的数据边。
- caller 参数 0 错接到 callee 参数 1。
- 不同调用点的实参与返回值交叉拼接。
- Source 到达非危险参数。
- 动态候选签名不匹配。
- 未解析调用之后继续生成 verified 路径。
- 路由 handler 注册关系被错误建模为 `InitRouter` 到所有 handler 的普通调用链。
- `unsafe.DigHost` 通过 `reads` 到达 `InitRouter` 或其他无关 handler。
- 共享 `fmt.Sprintf`、`GetQuery`、`Cmd.Output` 的不同调用点发生返回值串线。
- 只有 HTTP contract、没有具体请求输入 binding 时，把任意 handler 局部变量报告为 Source。

### 后端与预算

- Memory/SQLite 路径、状态、gap、顺序完全一致。
- 正反向查询保留原始边端点。
- 深度、状态、边、候选预算分别产生稳定截断原因。
- 递归、宽分派和容器 summary 能够确定终止。

完整 fixture 放入 `vulndemo/easy/<language>` 或 `vulndemo/others`，模块内仅保留孤立常量测试。

## 16. 当前实施状态（2026-09-20）

本方案已进入“核心闭环已实施、最终验收未完成”阶段：

- 已完成结构化 Source/Sink binding、CallSiteID/OccurrenceID 调用上下文、carrier 约束、candidate/verified/execution-only 分级、gap 诊断、Memory/SQLite 主要 parity 及按需 FullValueFlow 升级链路。
- 公开源码位置和参数/Sink 槽位使用 1-based；Source return slot / `MetaReturnPosition` 保持既有 0-based 契约；未知值为 0。
- workspace 编译、静态架构检查及 Parser、Semantic、CodeIndex、Mgsast 全量测试已通过。
- 仍未完成生产查询全面切换 query-time overlay、完整 Memory/SQLite conformance、memory/field/container/callback/async 的 verified 能力、全语言能力矩阵，以及 race/vet/fuzz/性能最终门禁。

因此，当前实现可作为核心链路版本，不应标记为本方案的最终验收完成。

## 13. 验收标准

1. `FlowTaint` 的确定路径均能输出 Source binding、每次跨过程 binding 和 Sink binding。
2. 任意删除一条关键 binding 后，确定路径消失并产生可解释 gap。
3. `FlowGraph` 仍能返回相同场景的执行/混合候选路径。
4. 所有语言通过能力矩阵声明真实支持范围，不支持的机制不输出 verified。
5. 查询器、scanengine 和 WebUI 不存在第二套传播或 fallback 实现。
6. Memory 与 SQLite 契约测试一致，相关包覆盖率及文件规模满足项目规范。
7. 对 Go 场景，`/unsafe/dig` 的 verified 路径不得包含 `pkg.InitRouter`、`safe.DigHost`、`BadTemplate1`、`BadTemplate2`、`BadFileRead1`、`BadFileRead2` 或 `Ping`。
8. 若不能证明 `GetQuery("host") -> cmd -> os/exec.Command` 的 Source、value 和危险 Sink slot binding，则 verified 数量必须为零，并输出明确 gap，而不是使用 handler 或函数节点兜底。

## 14. 关键决策

- 保留 `FlowTaint` 名称，但将其确定结果定义为连续值传播证明。
- 当前“至少一条数据边”的结果在迁移期标记为 candidate，不能继续表示 verified。
- 优先补齐标准绑定事实，再强化查询；否则会因提取器能力不足造成不可控漏报。
- 执行关系与值关系保持正交：执行投影选择上下文，binding 事实证明值跨越上下文。
- `FlowData` 仍是较宽的访问/数据事实查询，不等同于 `FlowTaint`；二者不能通过删除 `reads` / `writes` 强行统一。
- 原始 `reads` / `writes` 只有在内存位置与 carrier 绑定完整时才进入 verified 污点状态。
- 路由 Source 是请求输入到参数/字段的适配绑定，不是“进入 handler 后所有局部变量自动带污点”。
- 置信度表示证据强弱，不能替代值语义正确性；高置信度执行路径仍可能不是数据流路径。

## 15. 实施契约附录

本节将前述设计收敛为实现和验收时必须遵守的契约。除非明确标记为查询投影，以下事实均指语言无关的图事实，不包含漏洞分类、严重性或审计结论。

### 15.1 Binding IR

每条值绑定至少包含以下逻辑字段：

```text
BindingKind       source | value | argument | parameter | receiver | return
                   | result | capture | message | memory | sink
FromValue         输入值载体或端点
ToValue           输出值载体或端点
Scope             WorkspaceID + RepoPrefix + ProjectID + ScopeID
CallSiteID        跨过程绑定的稳定调用点身份，可为空
OccurrenceID      同一函数内表达式/调用结果的稳定出现位置
Slot              receiver | positional:N | named:NAME | variadic:N | return:N
FieldPath         字段、索引或解构路径；未知索引使用明确的 summary 标记
ContainerID       容器或消息通道身份；无法确认时为空
Status            verified | candidate | unresolved | unsupported
EvidenceOrigin    parser | resolver | semantic | framework_adapter
SourceLocation    文件、行、列和结束位置
```

现有 `value_flow`、`arg_of`、`returns_to`、`captures`、`sends` 和 `recvs` 优先承载上述事实。只有现有边无法无歧义表达时才新增边类型。新增边必须同步更新 parser 常量、关系描述、去重、Memory/SQLite 读写和测试。

同一对端点存在多个调用点、参数槽或返回槽时，`CallSiteID`、`OccurrenceID` 和 `Slot` 必须参与逻辑关系身份，不能在 `EdgeKey` 或 `StableEdgeSignature` 中被去掉。`Origin`、`Vias`、置信度和候选统计不得制造新的逻辑边。

`RuleID`、漏洞类别和严重性不属于 `basetypes.Edge` 的值绑定事实。若上层规则需要追踪来源，应在查询请求或 mgsast 的结果投影中携带不透明的 endpoint 标识，不能让 graphquery 解释安全规则。

### 15.2 身份、作用域和版本

`CallSiteID` 至少由以下规范化输入计算：

```text
WorkspaceID + RepoPrefix + ProjectID + ScopeID + Language
+ normalized FilePath + enclosing callable ID
+ start/end line and column + expression ordinal
+ parser/extractor contract revision
```

路径统一使用 `/`，位置未知时不得用行 1 或固定字符串填充。`OccurrenceID` 必须在同一作用域内稳定区分同一行的多个调用表达式；不能只使用 caller、callee 和行号。

以下变化必须使相关索引和 FlowTaint 缓存失效并要求重建：

- binding 字段、slot 规范或边身份变化；
- parser/extractor、resolver、framework adapter 或标准 API 目录变化；
- FlowTaint 查询状态、结果 DTO 或 gap code 变化。

旧索引不提供兼容性兜底。缺少 binding schema 或 contract revision 时，查询必须返回 `unsupported`/`gap`，不得降级为 verified。

### 15.3 TaintState 和状态转换

`TaintState` 是查询态，不直接持久化完整调用栈。建议使用不可变父指针或共享上下文摘要保存调用链，避免每次扩展复制完整 `CallStack`。逻辑状态至少包含：

```text
NodeID
CarrierID
ValuePath / FieldPath
SourceBindings
SinkBindings
DataSteps
ContextSummary
EvidenceRefs
ResolutionState
```

状态去重键固定为：

```text
NodeID + CarrierID + ValuePath + ContextSummary
+ SourceBindingIdentity + ResolutionState
```

各类边的转换规则如下：

| 事实 | 允许的状态变化 | 缺少证据时 |
| --- | --- | --- |
| Source binding | 建立 SourceBinding 和初始 carrier | candidate/gap |
| `value_flow` | 输入 carrier 匹配后替换为输出 carrier，`DataSteps+1` | 拒绝该分支 |
| argument → parameter | `CallSiteID`、目标和 Slot 全部匹配，压入上下文 | candidate/gap |
| receiver → receiver | 仅匹配 `receiver` slot，并校验分派目标 | candidate/gap |
| return → result | 匹配栈顶调用点和 `return:N`，弹出上下文 | candidate/gap |
| capture | 匹配 closure/capture identity 后传播 | candidate |
| send → recv | 匹配 channel/topic/queue identity 后传播 | unknown 时不得 verified |
| `reads`/`writes` | 只有内存位置、carrier、owner/scope、方向均明确时才投影为值传播 | 仅访问证据 |
| calls/route/dispatch | 只提供执行上下文，不改变 carrier 和 `DataSteps` | 不得单独传播 |
| Sink binding | 匹配危险参数 Slot 后建立 SinkBinding | 不得报告 verified |

反向查询只能反转遍历方向，不能反转事实语义。反向命中必须使用同一套 binding 匹配规则，最终返回的边和证据仍恢复为 Source → Sink 顺序。

`verified` 的必要条件是：Source、Sink 和每个值转换均有 binding 证据，且没有 unresolved、unsupported 或未匹配的跨过程跳转。`candidate` 只能进入 `PotentialPaths/Gaps`。预算耗尽、后端失败和证据缺失都不能转换为“不可达”。

### 15.4 Source、Sink、Transform 的边界

CodeIndex 只接收通用端点和位置选择器，例如：

```text
EndpointSelector {
    NodeIDs
    Position: return | receiver | parameter:Slot | framework:Binding
    EndpointID
}
```

CodeIndex 负责证明值是否连续到达端点，不负责判断该端点是否构成漏洞。Source/Sink 的规则解释、漏洞类别和 sanitizer 语义由 mgsast 或上层规则适配器负责。

若后续需要通用 sanitizer/transform，必须先定义语言无关的 `TransformBinding`：输入 carrier、输出 carrier、调用点、参数槽、证明级别和是否阻断传播。没有明确 transform 事实时，FlowTaint 的 verified 结果只表示“值到达 Sink”，不表示“漏洞成立”。

### 15.5 持久化和索引数据库

查询器必须使用 `graph_store.ContextQueryReader` 及其批量/读会话能力，不得直接依赖 SQLite 表结构或在 mgsast 中执行 SQL。Memory 和 SQLite 必须对同一组 binding 返回相同的状态、证据、gap 和排序。

第一阶段优先复用现有 Edge 及 `Meta` JSON 保存不常用于筛选的 binding 字段；若 benchmark 证明 `CallSiteID`、Slot 或 OccurrenceID 需要索引，才能将其提升为结构化列。提升字段时必须同步修改 schema、lookup、Insert/Upsert、Scan、Update、Reindex、Memory 和 round-trip 测试。

数据库查询应在一个一致的 graph revision/read session 内完成。跨 revision 拼接的边、节点和 binding 不得生成路径。查询缓存身份必须包含 graph version、analysis contract、binding schema 和 query contract。

### 15.6 结果和诊断契约

每条 confirmed path 必须能定位：

```text
SourceBinding
每个跨过程/字段/容器/消息 BindingStep
SinkBinding
```

建议在 `FlowPathResult` 的路径或证据投影中增加：

- `EvidenceLevel`：verified、candidate、execution_only；
- `BindingSteps`：每跳的 kind、from/to carrier、CallSiteID、Slot、位置和来源；
- `GapCode`：missing_source_binding、missing_callsite、slot_mismatch、carrier_mismatch、unresolved_target、unsupported_mechanism、budget_exhausted、backend_error；
- `CapabilityLevel`：按语言和机制返回，而不是单一语言布尔值。

结果稳定排序至少使用：

```text
source ID + target ID + edge sequence
+ source file/line/column + CallSiteID + Slot + gap code
```

置信度只能作为证据强弱的派生展示值，不能改变 verified/candidate 的值语义判定。

### 15.7 首期能力和发布门禁

不以语言矩阵作为首期全部承诺。首期建议只将已完成 binding 事实和测试的机制标记为 verified：

1. 函数内局部值流；
2. 普通函数调用的 positional 参数和返回值；
3. 已有明确 receiver 证据的方法调用。

路由、闭包、异步、消息、字段敏感容器、动态分派和多语言能力按机制逐项开启。未达到能力门禁的语言/机制可以返回 FlowData 或 candidate，但不得返回 verified。

发布前必须通过：

- parser facts、resolver binding、query state 和 DTO 的单元测试；
- Memory/SQLite conformance 和完整路径 parity 测试；
- 旧数据库契约拒绝、重建和 revision 失效测试；
- 正向/反向、取消、并发、状态预算和性能回归测试；
- 同调用点串线、参数错位、返回值错位、变量重赋值、字段别名和未知容器索引反例；
- 至少一组属性或 fuzz 测试，验证 verified 路径的每一跳都存在对应 binding。

未通过任一 binding 门禁时，结果应明确为 candidate/gap；不能通过提高置信度、扩大调用图或保留旧的 `pathHasDataFlow` 判断来生成 verified。
