# 统一 Graph Snapshot Revision 剩余实施方案

## 1. 文档状态

- 状态：待实施
- 范围：仅保留当前代码仍缺失的 Graph Snapshot Revision 能力。
- 原则：不改变图查询算法、路径语义、缓存响应契约和 revision 的进程内使用定位。

## 2. P0：建立 revision 与投影输入的原子快照

### 2.1 新增统一快照模型

在 `graph_store` 定义：

```go
type GraphSnapshot struct {
    Revision uint64
    Nodes    []*basetypes.Node
    Edges    []*basetypes.Edge
}

type ContextProjectionSnapshotReader interface {
    ProjectionSnapshotContext(context.Context) (GraphSnapshot, error)
}
```

要求：

1. `Revision`、`Nodes`、`Edges` 必须来自同一个读取边界。
2. 调用方不得先独立读取 revision，再读取节点和边。
3. 保留分片/批量读取能力；接口返回前可以完成批量复制，但不得暴露底层可变容器。
4. 该接口只服务于需要完整节点、边投影的路径，局部邻接查询不强制改造。

### 2.2 Memory 实现

修改 `graph_memory`：

1. 在同一个 snapshot 读锁内读取 revision、节点和边。
2. 复制节点、边指针切片，确保返回后写入不会改变快照的集合边界。
3. revision 使用当前 `edgeMutGen`，所有影响投影输入的写入必须在数据变更完成后递增。
4. 批量写入只递增一次，空操作不递增。
5. `ReplaceFromContext` 等整图替换操作成功后只递增一次。

涉及文件：

- `codeindex/graph/graph_memory/context_reader.go`
- `codeindex/graph/graph_memory/mutation_context.go`
- `codeindex/graph/graph_memory/graph_methods.go`
- `codeindex/graph/graph_memory/snapshot.go`

### 2.3 SQLite 实现

修改 `graph_sqlite`：

1. 在同一个只读事务中读取 revision、节点和边。
2. revision 与 SQLite 读取事务必须具有明确的一致性边界，禁止继续使用“先读取内存 atomic revision、再启动节点/边查询”的顺序。
3. 优先复用现有 `WithContextReadSession`，由 read session 创建时固定 revision，并确保写事务在 revision 更新完成前不能与该读取边界交错。
4. 所有写事务必须在提交成功后更新 revision；事务回滚不得更新 revision。
5. 不引入跨进程缓存协议；revision 仍只用于当前 Store 生命周期内的缓存失效。

涉及文件：

- `codeindex/graph/graph_sqlite/context_reader.go`
- `codeindex/graph/graph_sqlite/read_session.go`
- `codeindex/graph/graph_sqlite/mutation_context.go`
- `codeindex/graph/graph_sqlite/store.go`

### 2.4 删除分离读取依赖

完成调用方迁移后：

1. `MethodDispatchProjector` 不再分别调用 `ProjectionRevisionContext` 和 `ProjectionInputsContext`。
2. `CurrentAnalysisRevision` 在需要完整投影输入的路径中改为使用 `GraphSnapshot.Revision`。
3. 删除仅为旧投影流程保留的分离接口和 strict helper；如果仍有非投影用途，必须明确保留理由并限制调用范围。

## 3. P0：修复所有投影写入路径的 revision 发布

### 3.1 SQLite Shadow 提交

修改 `FinishShadowLoadContext`：

1. Shadow 事务成功 `Commit` 后，revision 恰好递增一次。
2. 节点、边、import binding、sidecar、metadata 的分批写入阶段不得递增 revision。
3. `AbortShadowLoadContext`、写入失败和提交失败都不得递增 revision。
4. 空仓库替换也视为一次完整快照发布，成功后递增一次。
5. revision 更新必须与写事务提交顺序固定，读取方不能观察到“新 revision + 旧数据”或“旧 revision + 新数据”。

涉及文件：

- `codeindex/graph/graph_sqlite/store.go`
- `codeindex/indexer/shadow.go`

### 3.2 Memory 和普通 SQLite 写入

逐项审计以下路径，确保成功变更后递增一次，失败或 no-op 不递增：

- AddNode、AddBatch、AddEdge；
- RemoveNode、RemoveEdge、文件失效和仓库失效；
- Reindex、整图替换；
- import binding replace/upsert/delete；
- ref facts、constant values 和已纳入 projection 的 sidecar；
- Shadow commit。

禁止在底层单行循环中重复递增，批量 API 必须以一次逻辑发布为单位。

## 4. P1：让 Projector 和 Query Cache 使用同一 GraphSnapshot

### 4.1 Projector 构造

新增：

```go
func NewContextMethodDispatchProjectorFromSnapshot(
    snapshot graph_store.GraphSnapshot,
) *MethodDispatchProjector
```

改造：

1. `newContextMethodDispatchProjector` 先取得一个 `GraphSnapshot`，再从该快照构建 dispatch index。
2. projector 保存该快照的 `Revision`。
3. 构建失败时不得覆盖已有可用 projector。
4. 删除构建过程中再次读取节点、边或 revision 的路径。

涉及文件：

- `codeindex/graph/graphquery/projection_method_dispatch.go`
- `codeindex/graph/graphquery/search.go`
- `codeindex/graph/graphquery/projection_policy.go`（如涉及）

### 4.2 MCP Query Cache

修改 `codeindex/tools/query/service.go`：

1. 缓存身份使用 `GraphSnapshot.Revision` 加分析契约 revision。
2. 快照读取放在 service 缓存锁之外。
3. 快照读取完成后，在锁内执行 revision double-check。
4. 只有 revision 仍匹配时，才发布新 projector/query engine。
5. 并发请求发现同一版本缓存失效时，最终只发布一个同版本实例。
6. 构建失败时保留旧缓存，不写入失败版本。

不得继续使用“先读取 revision，随后由 projector 再独立读取图”的流程。

## 5. P1：补齐 revision 覆盖范围

建立一张投影输入变更清单，并为每一项绑定 revision 行为：

| 变更类型                  | 成功变更 | no-op | 回滚 |
|-----------------------|------|-------|----|
| 节点/边批量写入              | +1   | +0    | +0 |
| 边 provenance/evidence | +1   | +0    | +0 |
| import binding        | +1   | +0    | +0 |
| 文件/仓库失效               | +1   | +0    | +0 |
| Shadow 快照提交           | +1   | 不适用   | +0 |
| Shadow 快照回滚           | +0   | 不适用   | +0 |
| 不影响 projection 的用户配置  | +0   | +0    | +0 |

如果某类 sidecar 会作为 projector 输入，必须纳入清单；否则明确排除并增加测试防止误用。

## 6. P2：测试与验证

### 6.1 快照一致性

新增 Memory 和 SQLite 测试：

1. 快照返回的 revision、节点、边来自同一版本。
2. 并发写入期间不会出现节点和边跨版本组合。
3. 快照返回后继续写入，不改变已返回快照。
4. read session 结束后继续使用 reader 返回明确错误。

### 6.2 revision 计数

覆盖：

1. AddBatch、Reindex、失效和 import binding 变更各递增一次。
2. no-op 和失败操作不递增。
3. Shadow 成功提交递增一次。
4. Shadow 任意阶段失败或回滚不递增。
5. Memory、SQLite 的 revision 行为一致。

### 6.3 缓存失效

覆盖：

1. revision 不变时复用同一 projector。
2. revision 变化后重建 projector。
3. Shadow 提交后旧 projector 不再被复用。
4. 并发缓存重建只发布一个同版本 projector。
5. projector 构建失败不覆盖旧缓存。

### 6.4 验证命令

按项目缓存规范执行：

```powershell
$env:GOCACHE = "C:\ISEC\Deving\mgcodesec\go-build"
$env:GOMODCACHE = "C:\ISEC\Deving\mgcodesec\gomod"
go test ./graph/... ./tools/query/...
go test -race ./graph/... ./tools/query/...
```

## 7. 完成标准

以下条件全部满足后，方案才能标记为已实施：

1. `GraphSnapshot` 原子返回 revision、节点和边。
2. Memory、SQLite 和 read session 均满足同一快照语义。
3. 所有 projection 写入路径的 revision 发布次数正确。
4. Shadow 成功提交后缓存必然失效，回滚后 revision 保持不变。
5. Projector 和 Query Cache 不再分离读取 revision 与投影输入。
6. 并发快照、失败回滚、缓存重建和 race 测试全部通过。

