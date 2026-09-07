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

### 4.1 复用的持久化基础边

继续复用现有规范化数据边：

- `value_flow`
- `arg_of`
- `returns_to`
- `reads` / `writes`
- `captures`
- `sends` / `recvs`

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
- 实参到形参：要求 `CallSiteID`、目标和 slot 匹配，然后压入调用上下文。
- 返回值到调用结果：要求返回绑定与栈顶调用点匹配，然后弹出上下文。
- Receiver：按独立 slot 处理，禁止与普通参数互换。
- 路由入口：只有路由参数、请求对象、body/query/path/header 等明确绑定才产生 Source value。
- Sink：只有到达规则声明的危险参数 slot 才设置 `SinkBound`。
- 执行投影边：可以约束候选目标，但不能单独改变 carrier 或增加 `DataSteps`。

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

### 阶段一：事实盘点与契约

1. 逐语言统计 value、argument、parameter、return、receiver、capture 和异步事实覆盖率。
2. 定义 `CallSiteID`、slot、binding 元数据及能力报告。
3. 建立缺失事实诊断，不改变现有 `FlowTaint` 结果。

### 阶段二：普通跨过程传播

1. 实现实参到形参、receiver 和返回值绑定。
2. 在 `QueryContext` 增加独立 `TaintState` 转换器。
3. 以 `verified/candidate/execution_only` 替换 `pathHasDataFlow` 布尔判断。

### 阶段三：框架与动态能力

1. 实现 route Source binding 和 Sink slot binding。
2. 接入方法分派、闭包、goroutine/async、channel/message 绑定。
3. 按语言能力分级启用 verified 结果。

### 阶段四：收敛旧逻辑

1. 删除 `pathHasDataFlow` 报告门槛及其他重复污点判断。
2. scanengine、调用流和 WebUI 只调用统一查询能力。
3. 更新基线、性能预算和实现说明。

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

### 后端与预算

- Memory/SQLite 路径、状态、gap、顺序完全一致。
- 正反向查询保留原始边端点。
- 深度、状态、边、候选预算分别产生稳定截断原因。
- 递归、宽分派和容器 summary 能够确定终止。

完整 fixture 放入 `vulndemo/easy/<language>` 或 `vulndemo/others`，模块内仅保留孤立常量测试。

## 13. 验收标准

1. `FlowTaint` 的确定路径均能输出 Source binding、每次跨过程 binding 和 Sink binding。
2. 任意删除一条关键 binding 后，确定路径消失并产生可解释 gap。
3. `FlowGraph` 仍能返回相同场景的执行/混合候选路径。
4. 所有语言通过能力矩阵声明真实支持范围，不支持的机制不输出 verified。
5. 查询器、scanengine 和 WebUI 不存在第二套传播或 fallback 实现。
6. Memory 与 SQLite 契约测试一致，相关包覆盖率及文件规模满足项目规范。

## 14. 关键决策

- 保留 `FlowTaint` 名称，但将其确定结果定义为连续值传播证明。
- 当前“至少一条数据边”的结果在迁移期标记为 candidate，不能继续表示 verified。
- 优先补齐标准绑定事实，再强化查询；否则会因提取器能力不足造成不可控漏报。
- 执行关系与值关系保持正交：执行投影选择上下文，binding 事实证明值跨越上下文。
