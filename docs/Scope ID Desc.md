# Indexer Scope 模型

> 当前实现基线：`codeindex/scope`、`indexer/identity_context.go`、
> `indexer/prefixer.go`。本文描述已实施的身份规则；不兼容旧的字符串前缀 ID。

## 1. 身份层次

```text
WorkspaceID → RepoPrefix → ProjectID → FilePath → NodeKind + Name + Position
```

| 字段 | 含义 | 当前来源 |
|---|---|---|
| `WorkspaceID` | 工作空间硬边界 | Phase 0 仓库上下文 |
| `RepoPrefix` | 工作空间内的仓库命名空间 | Phase 0 仓库上下文 |
| `ProjectID` | 仓库内的规范化项目相对路径 | 项目探测/节点上下文 |
| `ScopeID` | 上述三元组的稳定摘要 | `scope.BuildScopeID` |
| `FilePath` | 仓库相对源文件路径 | Parser 输入 |

`ScopeID` 使用 `IdentityVersion = 3` 的确定性摘要，不能由调用方手工拼接。所有
非空 scope 字段必须相互一致；`WorkspaceID` 和 `RepoPrefix` 是构造 ScopeID 的必需值，
根项目的 `ProjectID` 使用 `.`。

## 2. Parser 与 Indexer 边界

Parser 只提取单文件事实，可生成不带最终 scope 的规范 Node/ToNode ID。目标 ID 必须
通过 `NodeEmitter`、`ToNode.ToNodeID()` 或 `ToNode.InitToNodeID()` 构造。

Indexer 在写入图前注入最终身份：

1. Phase 0 准备仓库、工作空间和项目上下文；
2. `IndexContext.Validate` 校验身份三元组与 `ScopeID`；
3. `IndexContext.ApplyNodeResolution` 写入 Node 的 `WorkspaceID`、`RepoPrefix`、
   `ProjectID`、`ScopeID`，并补充 build identity；
4. `applyIdentityScope` / `applyIdentityScopeWithResolutionsContext` 统一重建节点、
   边端点和辅助引用后才持久化。

边目标是本批次节点时使用 old-ID → new-ID 映射；规范 ToNode 目标则解析、补齐 scope
后重新编码。外部、标准库和仍未解析的目标保留其语义字段，不能被伪造成本地节点。

## 3. ToNode 规则

`ToNode` 的身份字段包括 `ID`、`IsResolved`、名称/位置、`NodeKind`、语言、包、
`WorkspaceID`、`RepoPrefix`、`ProjectID`、`ScopeID` 以及方法、别名、版本等扩展字段。

- `ToNode.ToNodeID()`：已是规范已解析 ID 时原样返回，否则重新编码；
- `ToNode.InitToNodeID()`：按当前字段生成规范 ID；
- `ToNodeFromID()`：只接受规范 ID，畸形或旧格式返回空值；
- `RescopeToNodeID(id, scopeID)`：保留扩展字段并重建 scope；
- `UnresolvedSymbolKey()`：删除位置字段，生成位置无关的未解析聚合键。

规范 ID 仍使用 `NODE::[...]` / `UNRS::[...]` 外形，但字段通过统一编码器处理；
不要依赖前缀判断或直接拼接字符串。

## 4. Scope 注入不变量

```text
1. Node.ID、Edge.From、Edge.To 和辅助 NodeID 必须是规范 ID。
2. Parser 可以省略 scope；图存储前必须补齐本地 scope。
3. RepoPrefix 不是 Node.ID 的字符串前缀，不能使用 prefix + id。
4. 不同 WorkspaceID、RepoPrefix 或 ProjectID 必须产生不同 ScopeID。
5. 外部/内置目标不得编造本地 ProjectID 或 RepoPrefix。
6. 未解析和候选关系保留 resolution state 与候选证据，不强行唯一化。
7. 旧短格式、`repo/NODE::...` 和 `repo/UNRS::...` 不属于当前契约。
```

## 5. 多仓库与测试要求

`MultiIndexer` 通过 `RegisterWorkspace`、`SetCrossWorkspaceDeps`、`IndexAll` 和
`IndexSingle` 管理共享图。`RepoConfig` 必须带 Phase 0 生成的 `Precontext`；缺少
Precontext 的 `IndexSingle`/`IndexAll` 请求会失败。

至少覆盖：同 workspace 多仓库、不同 workspace、同仓库多项目、无 FilePath 的未解析
目标、外部目标、Edge.To 重写、ToNode 往返编码和旧格式拒绝。测试应比较完整规范
字符串及 scope 字段，而不是只比较数量或前缀。
