# Node 物化与 UNRS 边界修复方案

> 状态：待实施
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

| 对象 | 允许的 ID | 说明 |
|---|---|---|
| `Node.ID` | `NODE::...` | 真实源码节点或明确的 synthetic 节点 |
| `Edge.From` | 已存在的 `NODE::...` | 边的来源必须是实际节点 |
| `Edge.To` | `NODE::...` 或 `UNRS::...` | unresolved 目标只允许出现在边目标 |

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

`Node.InitID` 和 `Node.NodeID` 都复制了 Node 到 ToNode 的投影逻辑；`ToNode.ToNodeID` 在已有 canonical ID 时可能直接返回原 ID。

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
4. scoped graph 中 `Edge.From = UNRS::...` 必须被拒绝或在统一 mutation 边界明确禁止。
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
