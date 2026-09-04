# Node 物化与 UNRS 边界修复方案

> 状态：P0-P11 已实施；当前按“解析完整结果、持久化边界收敛”方案进行回归验证
>
> 基线：2026-08-25

## 1. 背景与目标

当前持久化节点已经要求使用规范 `NODE::...` ID，但 parser、resolver、synthetic 节点物化和 SQLite 测试夹具之间仍存在以下问题：

1. 多处重复手写 `Node -> ToNode -> ToNodeID` 投影。
2. 部分 resolver 路径先重定向边、后创建目标节点。
3. `Node.ID` 与 `Edge.To` 对 `UNRS::...` 的职责边界需要进一步固定。
4. 已有节点复用、新 synthetic 节点物化和 unresolved 边保留没有统一入口。
5. `Node.InitID`、`Node.NodeID` 和 `ToNode.ToNodeID` 存在相近但不完全一致的生成语义。

本方案目标是建立单一、可验证、可重试的节点物化流程：

```text
已有 resolved 目标  -> 复用已有 Node -> 重定向 Edge
新的 resolved 目标  -> 创建 canonical Node -> 重定向 Edge
仍未确定目标       -> 保留 UNRS Edge -> 不创建 Node
```

本方案只修复身份生成、节点物化、边重定向和持久化边界，不改变 resolver 的候选匹配策略。

## 2. 身份边界

### 2.1 持久化对象规则

在 scoped graph 中：

| 对象          | 允许的 ID                    | 说明                                                       |
|-------------|---------------------------|----------------------------------------------------------|
| `Node.ID`   | `NODE::...`               | 真实源码节点或明确的 synthetic 节点                                  |
| `Edge.From` | 已存在的 `NODE::...`          | parser 内部可以暂存结构化 dataflow 事实，但 SQLite 持久化前必须完成 source 绑定 |
| `Edge.To`   | `NODE::...` 或 `UNRS::...` | unresolved 目标只允许出现在边目标                                   |

`UNRS::...` 是规范的 unresolved target，不是可写入 Node 表的节点身份。未解析引用不得通过创建占位 Node 来伪造解析结果。

### 2.2 unscoped 测试边界

当前仍有大量 Memory 或 unscoped unit test 使用 opaque ID。不能把 scoped SQLite 规则直接全局施加到所有测试。

规则分层如下：

- scoped SQLite/Memory 写入：执行严格 canonical 校验。
- unscoped 单元测试：保留现有轻量夹具能力，但新测试优先使用 canonical helper。
- 新增持久化契约测试：不得使用 opaque Node ID。

## 3. 当前实现与问题定位

### 3.1 已有能力

1. `graph_store.ValidatePersistedNode` 已拒绝空 ID、opaque ID 和 `UNRS` Node ID。
2. SQLite 已提供 `EdgesWithUnresolvedTargetContext`，按规范识别 `Edge.To` 中的 unresolved target。
3. `parser/pipeline/handler.go` 已在 endpoint enrichment 后调用 `CanonicalizeNodeIDs`。
4. `builtin_symbols.go` 和 `resolver/passes/external_calls.go` 已有“查询已有节点，不存在则物化”的逻辑。
5. `graph_store.RetargetEdge`、`RewriteEdgeTarget` 和 `ReindexEdgesContext` 已提供边重定向及索引更新能力。

### 3.2 重复投影

SQLite 测试 helper 当前重复手写 Node 到 ToNode 的字段映射：

- `codeindex/graph/graph_sqlite/scope_registry_test.go`
- `codeindex/graph/graph_sqlite/scope_test_helpers_test.go`

这些 helper 应直接调用 `node.InitID()`，不得再复制身份字段列表。

### 3.3 重定向顺序错误

`codeindex/resolver/passes/builtins.go` 当前先执行 `RewriteEdgeTarget`，之后才创建 builtin Node。该顺序可能造成：

- Edge 短暂或永久指向不存在的 Node；
- Node 写入失败后留下悬空边；
- 重试时出现边和节点状态不一致。

`builtin_symbols.go` 和 `passes/external_calls.go` 的顺序相对正确，但三条路径应统一到同一物化入口。

### 3.4 ID 生成语义重复

`Node.InitID` 和 `Node.NodeID` 都复制了 Node 到 ToNode 的投影逻辑；`ToNode.ToNodeID` 在已有 canonical ID 时可能直接返回原
ID。

因此，字段已经变化但 `ToNode.ID` 尚未清空时，调用方可能得到过期身份。重新生成 Node ID 必须始终以 Node 当前身份字段为准。

## 4. 目标架构

### 4.1 Node 是持久化身份唯一来源

在 `parser/basetypes` 中集中 Node 身份投影，只保留一份字段映射：

```text
Node 当前身份字段
    -> 内部 identityToNode 投影
    -> ToNode.InitID()
    -> Node.ID
```

建议新增语义明确的 `CanonicalizeID`，并保持旧 API 兼容：

```go
func (n *Node) CanonicalizeID() string
func (n *Node) InitID() string
func (n *Node) NodeID() string
```

三个入口必须使用同一实现；不得分别复制字段列表。迁移完成后，新代码只使用 `CanonicalizeID` 或 `InitID`。

### 4.2 ToNode 只作为边目标描述

`ToNode` 继续负责：

- resolved/unresolved Edge.To 编码；
- 目标解析和候选匹配；
- `Method`、`Alias`、`ImportType` 等边目标专用扩展。

`ToNode` 不能直接等价于持久化 Node。只有明确进入 synthetic Node 物化流程的 resolved `ToNode` 才能转成 Node。

### 4.3 Synthetic Node 物化

为 resolver synthetic/builtin/external 节点建立统一物化逻辑：

```text
resolved ToNode
    -> 规范化 Node 可表达字段
       Method 必要时转为 Name
       清除 Alias / ImportType / Version / PosIndex
    -> 填充 Scope、Source、Meta 等 Node 字段
    -> Node.InitID()
    -> 查询已有 Node
    -> 不存在时写入 Node
```

重新生成 canonical ID 时不得依赖 ToNode 中可能遗留的 `ID` 字段。

### 4.4 统一目标解析写入操作

建议在 `graph_store` mutation 边界增加统一语义的操作，名称可根据现有接口风格确定，例如：

```text
EnsureResolvedTargetAndRetargetEdge
```

该操作负责：

1. 校验目标 Node 身份和字段一致性。
2. 按 canonical ID 查找已有 Node。
3. 不存在时插入 Node。
4. 更新 Edge.To。
5. 更新 Edge 索引。
6. 处理目标 EdgeKey 冲突和重复边。

SQLite 实现应在同一事务中完成上述操作。Memory 实现保持相同的可观察语义。

如果暂时不能新增原子接口，最低修复要求仍是：

```text
AddNode 成功
    -> RetargetEdge
    -> ReindexEdges
```

但长期方案必须避免两次独立写操作造成部分成功状态。

## 5. 实施步骤

### P0：补齐契约测试

先增加以下测试，锁定当前目标行为：

1. scoped SQLite 写入 `Node.ID = UNRS::...` 必须返回 `ErrPersistedNodeUnresolved`。
2. scoped SQLite 写入 `Edge.To = UNRS::...` 必须成功。
3. unresolved Edge 不得在 Node 表产生记录。
4. scoped graph 中所有持久化边的 `Edge.From` 都必须是已存在的 canonical Node ID；dataflow 未绑定 source 只能保留为
   parser/indexer 内部 PendingDataflowFact，不能写入 graph。调用、结构和合同边的来源同样必须是 canonical Node ID。
5. canonical Node 写入后，`ParseToNode(Node.ID)` 与 Node 身份字段必须一致。

### P1：收敛 Node ID 生成

涉及：

- `parser/basetypes/node_id.go`
- `parser/basetypes/tonode_id.go`
- 相关 Node identity 测试

工作内容：

1. 提取唯一的 Node 身份投影。
2. 统一 `InitID` 与 `NodeID` 的重算行为。
3. 增加字段修改后 ID 必须变化的测试。
4. 清理 SQLite 测试 helper 中重复的 ToNode 构造。

### P2：统一 synthetic Node 物化

涉及：

- `codeindex/resolver/builtin_symbols.go`
- `codeindex/resolver/passes/builtins.go`
- `codeindex/resolver/passes/external_calls.go`
- `parser/languages/langutils/parser_owned_builtin.go`
- `parser/languages/langutils/parser_owned_std.go`

工作内容：

1. 抽取统一的 resolved target 到 Node 物化逻辑。
2. 统一 Method、Alias、ImportType 等字段清理规则。
3. 所有路径先查询/写入 Node，再重定向 Edge。
4. 已有 Node 只复用，不重复写入。

### P3：修复原子写入与重定向

涉及：

- `codeindex/graph/graph_store/edge_rewrite.go`
- `codeindex/graph/graph_store/iface_mutation.go`
- `codeindex/graph/graph_sqlite/mutation_context.go`
- `codeindex/graph/graph_memory/mutation_context.go`

工作内容：

1. 增加 Node 物化与 Edge 重定向的统一 mutation 操作。
2. SQLite 使用同一事务处理 Node 写入、Edge 更新和索引变更。
3. 目标 Node 已存在时执行字段一致性校验。
4. 处理两个解析结果指向同一目标时的 Edge 去重/证据合并。
5. 失败时保证 Node、Edge 和索引不会处于部分提交状态。

### P4：确认 parser 最终阶段

涉及：

- `parser/pipeline/handler.go`
- `parser/basetypes/node_endpoint.go`

工作内容：

1. 保留 `CanonicalizeNodeIDs` 作为 parser 输出前的统一重建入口。
2. 审计其后的阶段是否修改 `Name`、`QualName`、`FilePath`、Scope 等身份字段。
3. 若存在修改，将 canonicalize 移到真正的最终身份字段完成之后。
4. 写入 SQLite 前再次执行 `ValidatePersistedNode`/批量校验。

### P5：全链路回归

覆盖：

- parser Memory/SQLite
- resolver Memory/SQLite
- builtin/std/external/receiver/factory 路径
- 跨 repo 和 ambiguous candidate 路径
- 增量 resolver 和重复执行

已完成：完整 `indexer` 回归 233 项通过；关键跨文件、合同、标准库和多仓 fixture 均通过。

### P6：fixture 回归根因修复

全链路回归暴露出两个边界问题：

1. parser dataflow 曾使用 `UNRS::From` 作为 resolver 暂态占位；若在 `AddBatch` 一律拒绝，会使整文件写入失败，表现为节点和边缺失。现改为在
   indexer 持久化边界先提取 `DataflowFact`，不再依赖 SQLite 对 `UNRS::From` 的特判。
2. 合同扫描器曾把 `QualName`（例如 `api.query`）直接写入 `Edge.From`。合成阶段现在将唯一匹配的本地符号转换为 canonical
   Node.ID，避免合同边成为 opaque endpoint。

## 6. 关键验收场景

### 场景 A：解析到已有源码节点

```text
UNRS Edge
    -> 找到已有 NODE
    -> Node 数量不增加
    -> Edge.To 改为已有 Node.ID
    -> Edge 索引正确更新
```

### 场景 B：解析到新的 builtin/external 节点

```text
UNRS 或 resolved target
    -> 标准化目标字段
    -> 生成 NODE ID
    -> Node 不存在则插入
    -> Edge.To 重定向到该 NODE
```

重复运行 resolver 后，Node 和 Edge 数量都不得重复增长。

### 场景 C：目标有多个候选

```text
候选不唯一
    -> Edge.To 仍为 UNRS
    -> 保存 candidate metadata 和 resolver reason
    -> 不创建 Node
```

### 场景 D：写入中途失败

```text
Node 写入或 Edge 重定向失败
    -> 事务回滚
    -> 不留下孤立 Node
    -> 不留下悬空 Edge
```

### 场景 E：旧数据库或字段不一致

```text
Node.ID 可解析但字段不匹配
    -> 拒绝写入或物化
    -> 返回明确身份冲突错误
    -> 不静默覆盖旧节点
```

## 7. 非目标

1. 不把 unresolved target 自动升级为真实 Node。
2. 不为每个 `UNRS` 创建占位 Node。
3. 不新增第二套 Node ID 编码器。
4. 不在本方案中迁移旧数据库或兼容历史 opaque/scoped ID。
5. 不改变 resolver 的候选选择、置信度和 ambiguous 判定策略。

## 8. 完成标准

- 所有 scoped 持久化 Node 均为 canonical `NODE::...`。
- 所有 unresolved 目标只存在于 `Edge.To`，不进入 Node 表。
- 已有目标解析不会产生重复 Node。
- 新 synthetic Node 始终在 Edge 重定向前写入。
- SQLite Node 物化与 Edge 重定向具备原子性。
- resolver 重复运行、并发运行和失败重试均保持幂等。
- parser 最终输出与 SQLite 持久化校验使用同一套 Node 身份规则。

## 9. 后续完善方案（P7-P11）

> 当前状态：P0-P11 已实施或进入回归验证；本节记录最终设计与实施边界。dataflow 不再通过 `UNRS::From` 暂存。

### 9.1 最终持久化不变量（P7）

SQLite 写入层统一执行以下规则：

- `Node.ID` 必须是 canonical `NODE::...`。
- `Edge.From` 必须是非空、canonical `NODE::...`，且对应 Node 必须存在。
- `Edge.To` 必须是已存在的 canonical Node，或 canonical `UNRS::...`。
- 禁止空端点、opaque/scoped 端点、`UNRS::From`，以及指向不存在 Node 的 canonical 端点。

`AddBatch`、`AddEdge`、`Reindex`、`PersistEdgeAttributes` 使用“本批待写 Node ∪ 数据库已有
Node”校验端点；事务提交前执行一次全图审计，失败则回滚并报告具体边和端点。

### 9.2 解析事实与持久化边分离（P8）

Parser 层必须保留完整的解析事实：`NormalizeEdges` 只做边字段规范化和去重，不 detach dataflow，也不因任意 resolved `ToNode`
创建伪 Node。Indexer 在 scope、文件内补全和语义合成完成后，才在唯一持久化边界将暂态 dataflow 提取为紧凑 `DataflowFact`
；resolver 在源 Node、目标 Node 均可确认后生成最终 Edge。`DataflowFact` 只保存关系类型、源表达式指纹、目标
ID、位置、参数位置和必要证据，不复制完整 `Edge`、metadata map 或切片。

- 成功：复用已有 Node，或先物化新 Node，再重定向并写入 Edge。
- 失败或多候选：只保留 `UNRS` 作为 `Edge.To`，候选和原因写入诊断 metadata，不创建 Node。
- resolver 不能通过 `resolveByName`、import fallback 或文本匹配再次改写已具备强类型约束的边。

事实按文件或固定批次传递给 resolver，成功或失败后立即释放；Indexer 不长期保存全量 Pending facts。只有在事实规模超过内存预算时才使用临时文件
spill，读取发生在 resolver pipeline 的 pending-dataflow pass。SQLite 最终图中只允许 `UNRS` 出现在 `Edge.To`；parser
内部不因该规则改变 `NormalizeEdges` 的兼容语义。

`DataflowFact` 必须是语义完整的 typed projection，而不是无条件丢弃 metadata。当前保留源表达式/稳定指纹、目标、调用位置、参数/返回位置、
`Origin`、`Source`、`Vias`、receiver 证据，以及 `semantic_category`、`query_key`、`binding_var`、`helper`、`callee_target`、
`semantic_type`、`mode`、`dispatch`、`binding` 等已确认 dataflow 语义字段。字段使用存在性标记保留零基参数位置；整数 metadata
兼容 JSON 数字类型。无法建模的附加 metadata 进入结构化诊断。Fact→canonical Edge round-trip 测试防止字段演进造成静默信息丢失。

### 9.3 receiver 约束与 Java/Kotlin 规则（P9）

`receiver_type` 不按“字段是否非空”判断是否启用，而是携带证据来源：`explicit_annotation`、`typed_binding`、`factory_return`、
`semantic`、`weak_text`、`unavailable`。

- 前四类是强约束：候选 `TypeName` 必须等于 receiver type，或存在真实、同 scope、符合语言规则的继承/嵌入路径。
- `weak_text` 只能作为候选证据，不能过滤后回退到普通同名方法。
- `unavailable`、语言不支持或功能未启用时，不施加强 receiver 过滤，保留普通解析能力。
- Java/Kotlin 只使用真实 `extends/implements`；Go embedding 方法集推断不得跨语言复用。
- 强 receiver 候选必须存在真实所属 Type 节点和可验证的继承/嵌入路径；owner 缺失时不得使用名称关系补偿。
- 已确认的 stdlib API 依赖导入、标准库目录、工厂返回类型或语言内建证据优先；不能仅凭名称优先。
- `Runtime.getRuntime()` 只有在存在 `java.lang.Runtime` 证据时才产出该类型；随后 `Runtime.exec` 才可稳定解析到 stdlib。

新增 `receiver_type_source`、confidence/status 等可审计 metadata，并在强约束边上禁止后续弱路径改写。

### 9.4 合同源符号绑定（P10）

`canonicalContractSymbolID` 改为返回 `Resolved`、`Ambiguous`、`NotFound`、`Invalid` 四态结果。合同 Node 始终使用稳定的逻辑
ID 写入；`Provides/Consumes` 只有在源符号唯一解析为 canonical Node 后才写入。

无法唯一映射时保留原始符号、候选列表和失败原因到合同 Node 的结构化 `Meta`，不得把 opaque ID 写入 `Edge.From`
，也不得通过批量写入失败来暴露该问题。

### 9.5 完整绿线与验收（P11）

修复顺序：端点存在性与全图审计 → receiver 证据模型及 Java/Kotlin stdlib 优先级 → 持久化边界 dataflow 转换并删除
`UNRS::From` 写入特判 → 合同源绑定 → 有界 spill → 全量回归。当前实现已完成上述代码路径，正在执行全量回归。

验收必须同时满足：

1. `go test ./...` 通过。
2. `codeindex ./...` 通过，现有 6 个 `testdata-indexer` 失败全部关闭。
3. Java/Kotlin `Runtime.getRuntime().exec` 不再误解析到本地同名 `VulnParent.exec`。
4. 全量 SQLite 审计不存在 `UNRS::From`、空端点、opaque 端点或缺失的 `Edge.From` Node。
5. 未启用或不支持 `receiver_type` 的语言/路径仍可进行普通名称解析，不因新规则被整体拒绝。

### 9.6 方案收敛与最终门禁

- receiver evidence 必须由 parser 明确提供；缺失时为 `unavailable`，不能仅因 `receiver_type` 非空而升级为硬约束。
- `Runtime.getRuntime()` 必须携带 `java.lang.Runtime` 类型证据，resolver 只负责按证据优先选择标准库。
- 合同绑定失败必须保留结构化状态、原符号、候选列表和原因；不得只写日志，也不得产生 opaque `Edge.From`。
- 最终图审计必须放在 semantic enrichment、contract resolution、cross-repo rewrite 等所有后处理完成之后。
- Pending facts 的失败证据至少在本次索引结果中可查询；成功或失败处理后释放事实内存。

### 9.7 边界收敛修订（2026-08-25）

本次修订明确撤回两种会污染 parser 语义的做法：

1. `parser.NormalizeEdges` 不得 detach dataflow。直接 detach 会改变 parser、pipeline、crash-pool 和测试消费者看到的
   ExtractionResult，破坏 parser 兼容性。
2. parser 不得泛化物化所有 resolved target。`ToNode` 是边目标描述，不等价于持久化 Node；普通 resolved target
   若没有明确的物化授权，必须保持为边事实，避免制造伪节点。

### 9.8 持久化 UNRS 主边与查询候选投影（2026-08-26）

“写入 SQLite 前只允许 canonical `NODE::...` ID”收敛为以下边界：

- `Node.ID` 和 `Edge.From` 必须是已存在的 canonical `NODE::...` ID。
- `Edge.To` 可以是已存在的 canonical `NODE::...`，也可以是规范 `UNRS::...`；后者只表示目标尚未收敛，不创建 Node。
- 多候选关系在 SQLite 中只保留一条 `UNRS` 主边，候选 NodeID 和原因保存在结构化证据中。
- 查询包含 `potential` 状态时，允许展开多条临时候选投影边；投影边不得回写 SQLite、物化 Node 或参与最终图审计。
- 查询投影边使用真实 canonical NodeID，标记 `query_candidate_branch=true`，固定为 `potential` 状态，并继承主边 Origin。

该规则与“已有节点复用、新节点先物化后重定向、未确定目标保留 UNRS Edge”一致；只有将“所有 Edge.To 必须是
NODE”作为硬性要求时才会产生冲突，本方案不采用该解释。

新的唯一边界如下：

```text
parser AddEdge/NormalizeEdges
    -> 保留完整 Nodes + Edges + parser facts
indexer scope/合成完成
    -> MaterializePersistedEndpoints（仅 EdgeImports、EdgeEmits、明确 std/builtin 外部调用白名单）
    -> CanonicalizeKnownNodeEndpoints
    -> ExtractPendingDataflowFacts（仅在持久化边界）
    -> AddBatch（只接受 canonical NodeID；UNRS 只允许 Edge.To）
```

每个物化目标必须先通过 `ToNode` 生成最终 canonical ID，再复用已有 Node 或创建 Node，最后才允许写入/重定向 Edge。普通
`references`、普通 resolved call 或仅凭名称得到的目标不在白名单内，交给 resolver 的真实节点匹配流程处理。
