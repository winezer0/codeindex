# 持久化节点 ToNode 规范化剩余实施方案

> 状态：部分实施，按优先级收口
>
> 代码基线：2026-08-24
>
> 目标：保证生产 scoped graph 中的真实节点由现有 `ToNode` 规范化生成 `NODE::...` ID；未解析目标保留为完整 canonical `UNRS` 边目标，不物化为未知节点。

## 0. 当前结论

本方案不再重新设计第二套节点 ID 生成器，也不再进行 parser、resolver 和全仓 ID 的全量迁移。现有 `ToNode` 已是唯一 ID 编码器，剩余工作集中在持久化校验、特殊节点和测试契约三个边界。

当前已经落地：

- Parser 通过 `NodeEmitter`、`ToNodeIDWithContext` 生成节点和边目标 ID。
- Indexer 的 `applyIdentityScope` 在进入图存储前注入 scope，并重写节点、边和常量值引用。
- Resolver 的 builtin、external、receiver 和 factory synthetic 节点主要通过 `ToNode` 生成。
- Resolver 的目标替换使用 `RetargetEdge` 和 `ReindexEdgesContext`，未解析关系不会创建全局虚假节点。
- Memory、SQLite 的写入口已有 `ValidateNodeIdentity`，scoped graph 会校验 canonical ID 的解析和 ScopeID。
- 裸 `UNRS::<name>` 已不再作为合法 unresolved target；旧数据库不迁移，必须重建。

当前未完成：

- 持久化层还没有明确的 `ValidatePersistedNode` 门面。
- 现有校验只检查 `NODE/UNRS` 前缀、可解析性和 ScopeID；Node 字段与 ID 不一致仍可能通过。
- `UNRS` 前缀的 Node 尚未被明确拒绝。
- `WorkspaceRootNodeID` 仍使用 `pkgws::...` 特殊 ID，需要纳入 ToNode 规范或明确移出真实节点契约。
- 通用 Store 测试和部分内部 fixture 仍使用 opaque ID；这些 fixture 不能与生产节点契约混为一谈。

## P0：冻结现有 ToNode 契约并补齐持久化校验门面

P0 是基础阻断项，完成前不启用 scoped graph 的全量硬校验。

### P0.1 复用现有 ToNode，不新增第二套 ID 生成器

现有职责保持不变：

- `ToNode.ToNodeID()`：唯一的 ToNode 编码入口；
- `ToNodeIDWithContext()`：应用 ParserContext 后生成目标 ID；
- `Node.InitID()`：从 Node 字段重新构造 ToNode 并生成 Node ID；
- `ParseToNode()`：解析 canonical ID；
- `ValidatePersistedNode()`：新增的持久化边界校验入口。

需要明确以下语义：

1. 生产 Node 生成 ID 时，必须从当前 Node 字段重新构造 ToNode，不能仅因旧 ID 看似 canonical 就复用；
2. `Node.InitID()` 继续作为“从 Node 字段重新计算 ID”的操作；
3. `Node.NodeID()` 不得被用作持久化校验依据；如果保留其现有复用语义，必须在注释和测试中明确；
4. ToNode 中存在但 Node 没有的 `Method`、`ImportType`、`Alias`、`Version` 等字段，不得从 `Node.Meta` 猜测；
5. 如果未来要让这些字段参与真实 Node 身份，必须先扩展 Node 结构和持久化契约。

### P0.2 新增持久化校验门面

新增位置：`codeindex/graph/graph_store`。

建议接口：

```go
func ValidatePersistedNode(node *basetypes.Node) error
```

该函数不负责生成 ID，只负责在持久化边界验证当前 Node 是否符合现有 ToNode 契约：

- Node 非空且 ID 非空；
- ID 为完整 `NODE::` 格式；
- ID 可由 `ParseToNode` 完整解析；
- 使用现有 ToNode 重新编码后与 `Node.ID` 完全相等；
- 解析出的身份字段与 Node 字段一致；
- ScopeID 一致；
- Node 不得使用 `UNRS::` ID；
- scoped Node 不得使用 opaque ID。

持久化门面放在 `graph_store` 而不是 `parser/basetypes`，因为“是否允许写入图存储”是存储边界规则，不应让基础类型包依赖具体持久化语义。

### P0.3 测试

补充或调整以下测试：

- `parser/basetypes`：验证现有 ToNode、Node.InitID 和 ParseToNode 的 round-trip；
- `graph_store`：验证字段不一致、Scope 冲突、malformed ID、UNRS Node 和 opaque scoped ID；
- 验证已有 canonical ID 不会掩盖 Node 字段变化；
- 使用表驱动测试和完整字符串断言。

验收门槛：`go test ./basetypes` 与 `go test ./graph/graph_store` 通过。

## P1：接入生产 scoped graph 写入口

P0 完成后，Memory、SQLite 和 SQLite shadow/staging 的所有 Node 写入口统一调用 `ValidatePersistedNode`：

- `AddNodeContext`；
- `AddBatchContext`；
- `AddShadowBatchContext`；
- clone、incremental staging 和 repository replacement 的最终写入路径。

校验边界：

| 场景 | 规则 |
| --- | --- |
| 生产 scoped graph | 真实 Node 必须是 canonical `NODE`，字段和 Scope 完全一致 |
| canonical `UNRS` Node | 始终拒绝；未知目标只能存在于 `Edge.To` |
| 未解析 Edge.To | 必须是完整 `ToNode` 生成的 `UNRS` |
| unscoped 测试/查询临时对象 | 可继续使用 opaque ID，但不得进入生产 scoped graph |
| malformed canonical ID | 拒绝 |
| 旧数据库 | 返回 rebuild required，不做迁移和回填 |

校验失败必须发生在数据库写入前；Memory 和 SQLite 的错误分类、拒绝条件和事务行为保持一致。

验收顺序：

1. `graph_store` 单元测试；
2. Memory/SQLite parity 测试；
3. Shadow/staging 测试；
4. `go test ./graph/graph_store ./graph/graph_memory ./graph/graph_sqlite`。

## P1：收口特殊持久化节点

### P1.1 Workspace root

`codeindex/precontext/workspace.WorkspaceRootNodeID` 当前返回 `pkgws::...`，与“节点 ID 由 ToNode 生成”的规范不一致。

优先方案：

```text
KindPackage + 稳定 Name + manifest FilePath + Language/Ecosys + Scope
    -> ToNode.ToNodeID()
```

备选方案：

- 如果 workspace root 只是查询投影，则移出 Node 表并改为显式投影对象；
- 不能继续以特殊 opaque ID 作为普通持久化 Node。

### P1.2 其他 synthetic 节点

继续检查以下生产路径，但不重复迁移已经 canonical 的代码：

- module、import、builtin、external、receiver、factory 节点；
- contract、route、dispatch 和跨仓库节点；
- incremental clone/staging 和 graph replacement。

每个真实 Node 都必须先填充结构字段，再使用现有 ToNode 入口生成 ID，最后提交存储。目标重定向继续使用 `RetargetEdge + ReindexEdgesContext`。

## P2：整理 fixture 和存储测试契约

P2 不改变生产语义，只消除测试对 opaque Node ID 的隐式依赖：

- `graph_memory`、`graph_sqlite`、`graph_store` conformance fixture 增加 canonical `testNode` helper；
- 带 Scope 的 fixture 必须使用完整 canonical `NODE` ID；
- 仅验证通用字符串键、查询投影或 unscoped 临时对象的测试，可以保留 opaque ID，并在 helper 名称和注释中明确；
- 删除“带 Scope 但使用 opaque ID”的测试组合；
- 增加 Memory/SQLite 对 `UNRS Node`、字段不一致、opaque scoped ID 的 parity 测试。

## P3：边、索引和增量一致性验收

节点硬校验完成后，验证所有可能受 ID 变化影响的引用：

- `Edge.From` 必须指向真实 canonical Node；
- 已确认的 `Edge.To` 必须指向真实 canonical Node；
- unresolved `Edge.To` 必须是完整 canonical `UNRS`，不能进入 Node 表；
- candidate evidence 只能保存在边证据中；
- retarget 后入边、出边和 SQLite 唯一索引保持一致；
- 增量删除、重建和 shadow replacement 不留下旧 ID、孤立 synthetic Node 或 stale sidecar；
- `ConstValue.NodeID`、contract metadata 和其他辅助索引同步更新。

## 旧数据策略

继续执行一次性重建策略：

```text
检测到旧格式或不兼容身份
    -> 返回 rebuild required
    -> 删除旧图
    -> 按当前 parser/indexer/resolver 重新索引
```

不实现旧 ID 自动转换、历史回填、兼容解析或双格式写入。

## 不再重复实施的内容

以下内容已有当前代码或现行实施记录支撑，不再作为本方案的新增工作：

- parser 各语言节点路径的全量 ToNode 迁移；
- resolver 的 canonical unresolved 读取和 synthetic 目标生成；
- 未解析目标的全局虚假节点清理；
- `RetargetEdge`、`ReindexEdgesContext` 和 resolver 原子重定向；
- scope 注入、ProjectID/RepoPrefix 传播和旧数据库重建策略；
- Memory/SQLite 基础写入口和边索引的一致性框架。

## 验收标准

完成本方案需要同时满足：

1. 现有 ToNode、Node.InitID 和 ParseToNode 契约测试完成；
2. `ValidatePersistedNode` 完成并覆盖字段、Scope、UNRS 和 opaque ID 校验；
3. 生产 scoped graph 的全部 Node 写入口启用持久化校验；
4. `UNRS` 不存在于生产 Node 表，只存在于 unresolved Edge.To；
5. workspace root 的 `pkgws::` 例外已转换或明确移出真实 Node 契约；
6. 带 Scope 的生产 fixture 不再使用 opaque Node ID；
7. Memory 与 SQLite parity、shadow、incremental 和 retarget 测试通过；
8. `go test ./...`、`go vet ./...`、必要时 `go test -race ./...` 通过；
9. 旧数据库明确要求重建，未增加迁移或兼容分支。

最终规则：

> 现有 ToNode 是唯一的节点 ID 编码器；生产 scoped graph 通过 `ValidatePersistedNode` 拒绝不一致、虚假或未解析 Node；未解析目标只能作为完整 `UNRS` 边目标；opaque ID 仅允许存在于明确标注的 unscoped 测试或查询临时对象中。

