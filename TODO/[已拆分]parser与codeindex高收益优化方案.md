# Parser 与 codeindex 高收益优化方案

> 本文件保留总体结论和历史汇总。按功能拆分后的可独立实施文档见下表；新实施以拆分文档为准。

| 功能 | 文档 | 优先级 |
|---|---|---|
| 总体路线与依赖 | [parser 与 codeindex 方案总览](00-parser与codeindex方案总览.md) | - |
| 结果节点/边去重 | [ExtractionResult 去重索引](./01-ExtractionResult去重索引.md) | P0 |
| 共享 AST 事实索引 | [FileFactIndex](./02-共享FileFactIndex.md) | P1 |
| 解析质量与预算 | [解析质量报告](./03-解析质量报告.md) | P1 |
| 关系事实与证据分层 | [关系事实与证据分层](./04-关系事实与证据分层.md) | P1 |
| 动态/反射调用链路 | [动态反射调用链路](./05-动态反射调用链路.md) | P0/P1 |
| 增量索引 | [生产级增量索引](./06-生产级增量索引.md) | P2 |
| 暂不优先方案 | [低优先级方案](./07-低优先级方案.md) | - |

## 1. 目标与结论

本方案针对 `parser` 和 `codeindex` 当前的性能、可诊断性以及关系可信度问题，优先选择收益明确、风险可控的修改。

本方案不以引入声明式 `langSpec` 或全面重写现有语言提取器为目标。当前 parser 已经包含 value-flow、closure、framework、contract 等复杂能力，统一 generic extractor 的维护成本可能高于收益。

建议实施顺序：

1. 为单文件结果的节点和边去重增加哈希索引。
2. 建立共享的 `FileFactIndex`，减少各 P2 阶段重复遍历 AST。
3. 统一记录各解析阶段的质量与预算指标。
4. 分离 confirmed edge、unresolved reference、ambiguous candidate 和 unsupported construct。
5. 只有 codeindex 转成长驻 MCP 服务后，才实施生产级增量索引和 read-repair。

## 2. 当前基线与边界

当前已有以下基础能力，不在本方案中重复设计：

- parser 已有 `Extractor`、`ExtractionResult`、`NodeEmitter` 和 `HandlerCtx`。
- parser 已有可选 P2 阶段，包括 calls、dataflow、closure、framework 和 value-flow。
- parser 已有 `FuncRangeIndex`、`FileAnalysisIndex` 和 FullValueFlow budget。
- codeindex 已有并行 Phase 1、Phase 2/3 resolver、confidence、Gap、查询预算以及 SQLite freshness 元数据。
- codeindex 当前主要用于离线完整审计，生产级增量索引和异步 refresh 仍属于条件性 P2 能力。

本方案只补充上述能力之间的高收益缺口，不替换已有 graph、resolver 或语言专用提取器。

## 3. P0：ExtractionResult 去重索引

### 3.1 问题

`ExtractionResult.AddEdge` 当前需要遍历已有边来查找重复边。设单文件边数为 `E`，重复检查的最坏复杂度为 `O(E²)`。`AddNode` 对 local/param 节点也存在线性查找。

复杂 value-flow、闭包和框架抽取会产生较多边，重复检查可能成为大文件解析的热点，并增加 GC 压力。

### 3.2 设计

在 `basetypes.ExtractionResult` 中增加私有索引，不改变对外 API：

```go
type ExtractionResult struct {
    Nodes []*Node
    Edges []*Edge

    nodeIndex map[string]*Node
    edgeIndex map[string]*Edge
}
```

具体规则：

1. `AddNode` 保留现有去重语义，只对当前已经去重的节点类别启用 `nodeIndex`。
2. `AddEdge` 先执行 `NormalizeEdge`，再使用 `StableEdgeSignature` 作为 key。
3. 重复边继续调用现有 `mergeDuplicateEdge`，不能简单丢弃后写入的 provenance 或 metadata。
4. 索引采用惰性初始化，空文件和无边文件不产生额外 map 分配。
5. `DeduplicateEdges` 保留作为兼容入口，但改为复用 `edgeIndex` 或一次性重建索引。
6. 任何直接修改 `Nodes`、`Edges` 的内部路径都必须明确是否需要重建索引。

### 3.3 实施步骤

1. 新增私有 `ensureNodeIndex` 和 `ensureEdgeIndex`。
2. 改造 `AddNode`、`AddEdge` 和 `DeduplicateEdges`。
3. 补充重复边合并、空结果、边属性冲突和索引重建测试。
4. 增加不同规模的 benchmark：100、1,000、10,000 条边。
5. 对比优化前后的 wall time、allocs/op 和 bytes/op。

### 3.4 验收标准

- 现有 parser 测试全部通过。
- 重复边的最终数量、confidence、origin、via 和 metadata 与优化前一致。
- 10,000 条边的去重不再呈现明显二次增长。
- 不改变 `ExtractionResult`、`Extractor` 和语言 handler 的公开接口。

## 4. P1：共享 FileFactIndex

### 4.1 问题

各 P2 阶段通常都需要查询函数范围、作用域、import、调用、标识符和赋值关系。如果每个阶段独立遍历 AST，会产生重复遍历、重复文本读取和不一致的局部判断。

现有 `FuncRangeIndex` 和 `FileAnalysisIndex` 已经提供了部分基础，但仍主要索引最终节点和结果，尚未形成统一的 AST 事实层。

### 4.2 设计目标

新增文件级只读事实索引，先覆盖高复用、低争议的信息：

```text
FileFactIndex
├── declarations
├── function/method ranges
├── lexical scopes
├── imports and aliases
├── call sites
├── identifiers and literals
├── assignments
└── annotations/comments
```

索引只保存 AST 节点位置、名称、范围和必要的轻量字段，不持有跨文件 graph 对象，也不负责 resolver。

### 4.3 与现有 pipeline 的衔接

建议流程：

```text
parse AST
    ↓
ExtractNodes
    ↓
Build FileFactIndex
    ↓
P2 stages consume the same read-only facts
    ↓
local endpoint materialization and finalization
```

实施原则：

1. 先把现有 `FuncRangeIndex` 和 `FileAnalysisIndex` 挂入统一结构，不立即复制全部字段。
2. 优先迁移重复最多的 calls、base value-flow 和 structural facts 阶段。
3. `FileFactIndex` 构建失败时返回明确错误，不静默退回空索引。
4. 阶段只读访问索引，禁止在 P2 阶段修改共享事实。
5. 解析完成后随 `ExtractionResult` 一起释放，避免跨文件缓存 AST 节点。

### 4.4 实施步骤

1. 定义 `FileFactIndex` 和只读查询方法。
2. 将已有函数范围、文件符号和 source offset 索引迁移到其中。
3. 迁移一个阶段并建立前后输出 parity 测试。
4. 逐阶段迁移 calls、structural facts 和 value-flow。
5. 用大型 fixture 和 benchmark 验证重复遍历是否减少。

### 4.5 验收标准

- 迁移阶段的节点、边和 metadata 与迁移前完全一致。
- 同一个 AST 事实在多个阶段的结果一致。
- 大文件解析的 AST walk 次数和总耗时下降。
- 额外内存占用有明确上限，不因保存完整 AST 子树而失控。

## 5. P1：统一解析质量报告

### 5.1 目标

最终的 unresolved 数量不足以判断问题发生在哪个阶段。需要记录“发现了什么、输出了什么、过滤了什么、为什么没有输出”。

### 5.2 建议数据

每个阶段记录：

```text
stage
visited_nodes
matched_constructs
emitted_nodes
emitted_edges
deduplicated_nodes
deduplicated_edges
budget_rejected
unsupported_constructs
warnings
elapsed
```

文件级结果增加按语言聚合的统计，indexer 结果增加按阶段聚合的统计。

### 5.3 实施原则

1. 计数器必须由阶段内部产生，不能在最终 graph 中反推。
2. `unsupported_constructs` 与 `parse failure` 分开统计。
3. `budget_rejected` 与 extractor 主动跳过分开统计。
4. 日志继续使用英文；JSON/API 字段使用稳定 snake_case。
5. 统计结构只承载诊断数据，不参与业务决策。

### 5.4 验收标准

- 能定位“未生成边”发生于 parse、extract、dedup、filter 还是 resolver。
- 每个启用的 P2 阶段都有耗时和输出统计。
- Memory 与 SQLite 后端的质量报告结构一致。
- 统计失败不会导致索引失败。

## 6. P1：关系事实与证据分层

### 6.1 问题

解析失败、目标不存在、候选多义、动态分发和不支持语法不能都表现为空结果。否则查询侧无法区分“没有关系”和“当前能力无法确认关系”。

### 6.2 统一分类

```text
confirmed_edge          已确认关系
unresolved_reference    有来源位置但目标未解析
ambiguous_candidate     存在多个候选，未强行选择
unsupported_construct   当前 extractor 未覆盖
external_boundary       目标在索引范围外
filtered_by_budget      因预算被过滤
```

### 6.3 实施方式

1. parser 继续生成真实可确认的边。
2. 对无法确认但有源码证据的关系，写入轻量 evidence/fact 记录。
3. resolver 产生候选时保留 candidate IDs、来源、confidence 和原因。
4. graph traversal 只把 `confirmed_edge` 和策略允许的 speculative edge 当作正常路径。
5. 查询响应必须返回 Gap、truncated 和 truncation_reason，禁止用空路径代替不确定性。

### 6.4 验收标准

- unresolved、ambiguous 和 unsupported 不再静默丢失。
- 候选不会被错误标记为已解析调用边。
- 低可信度过滤可以解释原因。
- 现有调用路径、审计上下文和数据流查询保持兼容。

## 7. P2：生产级增量索引的启用条件

当前 codeindex 主要服务离线完整审计，因此不立即实现 watcher 和异步 refresh。只有满足以下任一条件时再启动：

- MCP 服务需要持续运行并响应编辑后的代码。
- 同一仓库需要跨提交重复索引。
- 已有 benchmark 证明完整索引成为主要耗时瓶颈。
- 用户需要 edit-then-query 的实时一致性。

启用后建议采用：

```text
changed/removed files
    ↓
per-file snapshot replacement
    ↓
affected files re-resolve
    ↓
single-writer commit
    ↓
freshness state update
```

单文件快照至少应同时替换：

- nodes
- edges
- import bindings
- ref facts
- constant values
- file mtime/hash

任何一项写入失败，都不能更新该文件的完成状态。

## 8. 不优先实施的方案

### 8.1 全面 generic extractor

不建议替换现有语言 extractor。generic extractor 只适合作为新语言的 P0 baseline，或者用于能力较简单的标准语言。

### 8.2 立即引入 embedding/cross-encoder

当前 codeindex 已有关键词、结构化搜索、FTS 和图上下文。除非 benchmark 证明召回率不足，否则 embedding 模型会增加运行时、模型分发和索引维护成本。

### 8.3 立即实现 watcher

当前离线审计流程不需要实时新鲜度。过早引入 watcher 会增加锁、崩溃恢复、分支切换和部分提交的一致性复杂度。

## 9. 总体实施计划

### 阶段一：低风险性能优化

1. `ExtractionResult` 节点/边哈希索引。
2. 去重、属性合并和 benchmark。
3. 保持所有公开接口不变。

### 阶段二：共享事实层

1. 定义 `FileFactIndex`。
2. 迁移现有范围和文件分析索引。
3. 逐步迁移 calls、structural facts 和 value-flow。

### 阶段三：可诊断性

1. 阶段质量报告。
2. unresolved/evidence 分层。
3. 查询侧 Gap 和 truncation 一致性检查。

### 阶段四：按需增量化

仅在启用条件满足后实施 watcher、read-repair、单文件快照替换和 freshness 状态。

## 10. 总体验收指标

| 领域 | 指标 |
|---|---|
| Parser 性能 | 大文件 AddEdge allocs/op、bytes/op、耗时下降 |
| AST 复用 | 迁移阶段的重复遍历次数下降 |
| 结果一致性 | 优化前后 golden 节点、边、metadata 完全一致 |
| 诊断能力 | 每个 unresolved 结果可定位来源阶段和原因 |
| 查询可信度 | 空路径、Gap、截断和低可信过滤语义明确 |
| 增量索引 | 仅在启用后验证单文件原子替换和恢复能力 |
## 10. 动态/反射调用接入 Call 链路实施方案

### 10.1 目标与原则

代码审计场景需要发现 `Source → 反射调用 → Sink`，但不能把“可能被反射调用”伪装成确定调用。动态调用应当成为调用点上的候选扩展，并区分三类关系：

- `Confirmed`：直接调用、LSP 或 AST 明确解析的调用。
- `Speculative`：根据反射参数、接收者类型等静态证据推断出的候选调用。
- `Dynamic Boundary`：目标无法确定时记录的动态分发边界。

默认调用链只使用 `Confirmed`；审计模式通过 `include_dispatch`（或兼容的现有查询选项）展开 `Speculative`。无法解析时不能返回“没有调用链”，而应返回带位置和原因的动态边界，表示结果是不完整的下界。

### 10.2 总体数据流

```text
parser 识别动态调用
  → 输出未解析 EdgeCalls + 动态元数据
  → resolver 根据调用点、接收者类型和作用域查找候选
  → 唯一候选：生成 speculative 边
  → 多个候选：生成候选集合或受限展开
  → 无法确定：生成 dynamic_dispatch boundary
  → graph query 按查询策略选择确认边、候选边和边界
```

### 10.3 Parser 输出

第一阶段不新增全局 `DispatchNames` 表，继续复用未解析的 `EdgeCalls` 表达动态调用，并补齐统一元数据。已有字段优先复用，缺失时再新增：

| 元数据 | 含义 | 示例 |
|---|---|---|
| `MetaDynamicMechanism` | 动态调用机制 | `reflection`、`getattr`、`method_handle`、`registry` |
| `MetaDynamicExpression` | 原始动态调用表达式 | `service.getMethod("save").invoke(service)` |
| `MetaDynamicReceiverType` | 接收者静态或推断类型 | `UserService`、`IService` |
| `MetaResolutionState` | 当前解析状态 | `unresolved`、`resolved`、`ambiguous`、`truncated` |
| `MetaCandidateSource` | 候选来源 | `literal`、`receiver_type`、`inheritance`、`registry` |
| `MetaCallsite` | 动态调用位置 | 文件、行、列、caller ID |

`MetaDynamicMechanism`、`MetaResolutionState` 和 `MetaCandidateSource` 定义为常量；表达式使用字符串；`MetaCallsite` 使用结构化字段，避免拼接字符串。现有 `MetaDynKey`、`MetaDynReceiver`、`MetaCandidateIDs`、`MetaCandidateCount`、`MetaProvenance` 和 `MetaSynthesizedBy` 不重复设计。

示例：

```json
{
  "dynamic_mechanism": "reflection",
  "dynamic_expression": "service.getClass().getMethod(\"save\").invoke(service)",
  "dynamic_key": "save",
  "dynamic_receiver": "service",
  "dynamic_receiver_type": "UserService",
  "resolution_state": "unresolved",
  "candidate_source": "literal+receiver_type",
  "callsite": {"file": "Controller.java", "line": 20, "column": 9}
}
```

第一阶段只处理方法名为字符串常量的场景：

- Java：`getMethod("save")`、`getDeclaredMethod("save")`、`Method.invoke`。
- C#：`Type.GetMethod("Save")`、`MethodInfo.Invoke`。
- Python：`getattr(service, "save")()`。
- JavaScript/TypeScript：`service["save"]()`。

方法名来自变量、配置或用户输入时，只输出动态边界，不生成伪造调用边。

### 10.4 Resolver 候选解析

重点修改 `codeindex/resolver/passes/speculative.go`。当前按全局方法名匹配的逻辑需要升级为：

```text
动态方法名
  + 接收者类型
  + 所属类
  + package/import
  + 参数数量或签名
  + 继承关系
  + 可见性
  → 候选过滤、评分和限额展开
```

候选查找优先级：

1. 接收者的精确类型。
2. 接收者类型的父类和接口。
3. 当前 package/import 范围。
4. 当前模块或文件范围。
5. 全局同名方法，仅作为低可信兜底。

解析策略：

- 方法名为常量、接收者类型明确且只有一个匹配项：生成 `OriginSpeculative` 边，保留 `reflection` 机制和调用点。
- 存在多个候选：候选数量未超限时生成多条低可信边，并保存 `MetaCandidateIDs`；不得任意选择一个。
- 候选数量超过上限：不展开全部边，生成 `BoundaryDynamicDispatch`，标记候选数量和截断原因。
- 接收者和方法名均无法确定：不生成调用边，只生成 `dynamic_dispatch` 边界。

候选展开必须保留预算，建议复用当前 speculative resolver 的候选上限，并将候选上限、路径展开上限配置化。所有生成边必须去重，且不能覆盖已有的 confirmed edge。

### 10.5 Graph Query 和调用链结果

调用链查询需要保留边的来源和不确定性：

```text
Source
  → Controller.handle                 confirmed
  → UserService.save                  speculative/reflection
  → Database.execute                  confirmed
```

审计模式下，路径至少携带：

- `edge_origin`：`confirmed` 或 `speculative`。
- `mechanism`：`reflection` 等动态机制。
- `confidence`：候选置信度。
- `callsite`：反射调用位置。
- `candidate_ids`、`candidate_count`。

无法解析时返回：

```text
path_status: incomplete
boundary.kind: dynamic_dispatch
boundary.from: Controller.handle
boundary.location: Controller.java:20
boundary.candidate_count: unknown
```

这样可以区分“确实不存在调用链”和“调用链在动态分发处无法证明”。

### 10.6 存储方案

第一阶段不新增数据库表。若 Edge 已支持 metadata，直接保存动态事实和候选信息；若当前只保存固定字段，再增加 JSON 扩展字段或等价的可选列：

```text
dynamic_mechanism
dynamic_expression
resolution_state
candidate_ids
candidate_count
callsite
```

优先使用现有 metadata 序列化能力，避免数据库迁移。边界信息应随查询结果返回，不应静默丢弃。

### 10.7 实施阶段

#### P0：统一动态调用事实

- 在 parser 各语言实现中统一动态调用元数据。
- 保留原始表达式、接收者、方法名和调用点。
- 增加反射调用 fixture。

#### P0：优化 speculative resolver

- 将全局同名匹配改为接收者类型优先。
- 增加 package/import、继承和签名过滤。
- 统一候选状态、来源、数量和截断信息。
- 保证候选边去重且不覆盖 confirmed edge。

#### P0：完善查询和渲染

- 默认查询保持 confirmed-only 行为。
- 审计模式展开 speculative 边。
- 动态调用无法解析时返回 boundary/gap。
- 输出证据来源和调用位置。

#### P1：注册表和注解

支持 `registry.put("save", handler)`、`@Handler("save")` 等显式注册事实，将其作为候选来源。框架专用语义仍由手写 extractor 负责。

#### P2：跨文件和配置传播

再处理跨文件常量、配置文件方法名、工厂返回类型和插件注册机制，不纳入首个版本。

### 10.8 测试与验收标准

至少覆盖：

1. 唯一反射目标生成一条 speculative 边。
2. 同名多目标生成候选集合。
3. 动态方法名只生成 boundary。
4. 接收者类型能排除错误候选。
5. 候选超限时生成截断 boundary。
6. 默认查询不包含 speculative 边。
7. `include_dispatch` 能发现反射调用链。
8. 结果包含来源、置信度、调用位置和候选数量。
9. 反射候选不会改变 confirmed-only 结果。

### 10.9 预计修改量

复用现有动态边、候选元数据和 epistemic boundary 机制时，预计修改 8～12 个文件，约 400～800 行代码和测试，通常不需要数据库迁移。第一阶段最有价值的修改是将 `speculative.go` 从“全局方法名匹配”升级为“调用点 + 接收者类型 + 作用域 + 候选集合”解析。
