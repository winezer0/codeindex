# 持久化节点 ToNode 规范化剩余实施方案

> 状态：部分实施，按优先级收口
>
> 代码基线：2026-08-24
>
> 目标：保证生产 scoped graph 中的真实节点由 `ToNode` 规范化生成 `NODE::...` ID；未解析目标保留为完整 canonical `UNRS` 边目标，不物化为未知节点。

## 0. 当前结论

本方案不再按原文进行 parser、resolver 和全仓 ID 全量迁移。相关主路径已经完成，剩余工作集中在“严格校验、特殊节点和测试契约”三个边界。

当前已经落地：

- Parser 通过 `NodeEmitter`、`ToNodeIDWithContext` 生成节点和边目标 ID。
- Indexer 的 `applyIdentityScope` 在进入图存储前注入 scope，并重写节点、边和常量值引用。
- Resolver 的 builtin、external、receiver 和 factory synthetic 节点主要通过 `ToNode` 生成。
- Resolver 的目标替换使用 `RetargetEdge` 和 `ReindexEdgesContext`，未解析关系不会创建全局虚假节点。
- Memory、SQLite 的写入口已有 `ValidateNodeIdentity`，scoped graph 会校验 canonical ID 的解析和 ScopeID。
- 裸 `UNRS::<name>` 已不再作为合法 unresolved target；旧数据库不迁移，必须重建。

当前未完成：

- 尚无 `CanonicalNodeID` 和 `ValidateCanonicalNode` 这样的统一严格 API。
- 存储校验只在 scoped graph 生效，且只检查 `NODE/UNRS` 前缀、可解析性和 ScopeID；opaque ID 及 Node 字段不一致仍可能通过。
- `UNRS` 前缀的 Node 尚未被明确拒绝。
- `WorkspaceRootNodeID` 仍使用 `pkgws::...` 特殊 ID，需要纳入 ToNode 规范或明确移出真实节点契约。
- 通用 Store 测试和部分内部 fixture 仍使用 opaque ID；这些 fixture 不能与生产节点契约混为一谈。

## P0：统一严格身份校验

P0 是唯一的基础阻断项，完成前不启用 scoped graph 的全量硬校验。

### P0.1 明确当前 Node 身份投影

统一 API 放在 `parser/basetypes`，但必须以当前结构体为准，不虚构 `Node` 中不存在的字段：

```go
func CanonicalNodeID(node *Node) (string, error)
func ValidateCanonicalNode(node *Node) error
```

当前 Node 身份投影至少包括：

- `Kind`、`Name`、`QualName`；
- `FilePath`、`StartLine`、`StartCol`；
- `PkgName`、`TypeName`、`Language`、`Ecosys`；
- `ScopeID`、`ArgCount`。

`Node` 当前没有 `Method`、`ImportType`、`Alias`、`Version` 等字段。它们属于边目标或其他结构化模型，不能在校验函数中从 `Node.Meta` 猜测。若未来要让这些字段参与真实节点身份，必须先扩展 `Node` 结构和持久化契约。

`CanonicalNodeID` 必须清空旧 `Node.ID` 后重新构造 `ToNode` 并编码；不得因为已有 ID 看似 canonical 就直接复用。 `ValidateCanonicalNode` 至少检查：

1. Node 非空且 ID 非空；
2. ID 使用完整 `NODE::` 格式；
3. ID 可由 `ParseToNode` 完整解析；
4. 解析结果重新编码后与 `Node.ID` 完全相等；
5. 解析结果的身份字段与 Node 字段一致；
6. `ScopeID` 一致；
7. Node 不得使用 `UNRS::` ID。

### P0.2 基础测试

在 `parser/basetypes` 增加表驱动测试，覆盖：

- 相同 Node 字段生成稳定 ID；
- 任一身份字段变化都会改变 ID；
- canonical ID 被篡改后校验失败；
- malformed `NODE`、裸 `UNRS` 和未知字段失败；
- `UNRS` Node 被拒绝；
- ScopeID 缺失和 ScopeID 冲突失败；
- Node → ID → ToNode 的字段 round-trip；
- 已有 canonical ID 不会掩盖字段变化。

## P1：生产 scoped graph 写入口硬校验

P0 完成后，Memory、SQLite 和 SQLite shadow/staging 的所有 Node 写入口统一调用 `ValidateCanonicalNode`：

- `AddNodeContext`；
- `AddBatchContext`；
- `AddShadowBatchContext`；
- clone、incremental staging 和 repository replacement 的最终写入路径。

校验边界按当前代码契约划分：

| 场景 | 规则 |
| --- | --- |
| 生产 scoped graph | 真实 Node 必须是 canonical `NODE`，字段和 Scope 完全一致 |
| canonical `UNRS` Node | 始终拒绝；未知目标只能存在于 `Edge.To` |
| 未解析 Edge.To | 必须是完整 `ToNode` 生成的 `UNRS` |
| unscoped 测试/查询临时对象 | 可继续使用 opaque ID，但不得进入生产 scoped graph |
| malformed canonical ID | 拒绝 |
| 旧数据库 | 返回 rebuild required，不做迁移和回填 |

校验失败必须发生在数据库写入前；Memory 和 SQLite 的错误分类、拒绝条件和事务行为保持一致。

## P1：收口特殊持久化节点

### P1.1 Workspace root

`codeindex/precontext/workspace.WorkspaceRootNodeID` 当前返回 `pkgws::...`，与图谱规范中“节点 ID 由 ToNode 生成”不一致。优先采用以下方案：

```text
KindPackage + 稳定 Name + manifest FilePath + Language/Ecosys + Scope
    -> ToNode.ToNodeID()
```

如果 workspace root 被证明只是查询投影而非真实图节点，则应移出 Node 表并改为显式投影对象；不能继续以特殊 opaque ID 伪装成普通 Node。

### P1.2 其他 synthetic 节点

继续检查以下生产路径，但不重复迁移已经 canonical 的代码：

- module、import、builtin、external、receiver、factory 节点；
- contract、route、dispatch 和跨仓库节点；
- incremental clone/staging 和 graph replacement。

每个真实 Node 都必须先构造完整结构字段，再调用 `CanonicalNodeID`，最后提交存储。目标重定向继续使用 `RetargetEdge + ReindexEdgesContext`。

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

1. P0 API 和 round-trip/字段一致性测试完成；
2. 生产 scoped graph 的全部 Node 写入口启用严格校验；
3. `UNRS` 不存在于生产 Node 表，只存在于 unresolved Edge.To；
4. workspace root 的 `pkgws::` 例外已转换或明确移出真实 Node 契约；
5. 带 Scope 的生产 fixture 不再使用 opaque Node ID；
6. Memory 与 SQLite parity、shadow、incremental 和 retarget 测试通过；
7. `go test ./...`、`go vet ./...`、必要时 `go test -race ./...` 通过；
8. 旧数据库明确要求重建，未增加迁移或兼容分支。

最终规则：

> 生产 scoped graph 的真实节点必须由当前 Node 身份字段经过 ToNode 规范化生成 `NODE` ID；未解析目标只能作为完整 `UNRS` 边目标；opaque ID 仅允许存在于明确标注的 unscoped 测试或查询临时对象中。

