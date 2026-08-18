# 统一 Graph Snapshot Revision 设计方案

## 1. 文档状态

- 状态：待实施
- 目的：统一图查询快照的版本标识，并保证版本号与节点、边数据来自同一读取快照。
- 本文只描述设计和实施范围，不包含本次代码修改。
- 实施时直接切换到新接口，不保留旧的兼容层。

## 2. 背景与现状问题

当前 MCP 调用路径服务通过 `EdgeIdentityRevisionsContext` 判断 `DispatchProjector` 是否需要重建。该 revision 主要反映边 identity/provenance 变化，不能覆盖所有投影输入变化。

可能导致缓存陈旧的变化包括：

- 节点新增、删除、类型、方法名或作用域变化；
- 接口、父类、成员关系等影响 dispatch projection 的关系变化；
- 边新增、删除、方向、属性或 provenance 变化；
- 节点快照和边快照分开读取时，读取期间发生写入，导致二者不属于同一图版本。

因此，仅增加一个独立的 revision 查询接口仍然不够。如果 revision 读取与节点、边读取不是同一个快照，缓存仍可能出现“版本号与数据不匹配”。

## 3. 设计目标

### 3.1 必须满足

1. 所有影响 graph projection 的节点、边和关系变化，都能使 graph snapshot revision 递增。
2. revision 与节点、边输入在同一个一致性快照中返回。
3. Memory 和 SQLite 后端使用一致的接口与缓存失效语义。
4. `DispatchProjector` 可直接使用已读取的 snapshot 构建，避免重复扫描。
5. MCP 服务按统一 snapshot revision 管理 projector 缓存。
6. 通过并发、缓存失效和跨后端 parity 测试验证行为。

### 3.2 非目标

- 不改变双向 BFS 的路径搜索算法和 Gap 证据语义。
- 不把 revision 当作持久化数据校验和；revision 只用于版本识别和缓存失效。
- 不引入跨进程分布式缓存协议。
- 不保留旧 revision 接口作为兼容层。

## 4. 核心数据结构

建议在 `graph_store` 中定义统一快照：

```go
type GraphSnapshot struct {
    Revision uint64
    Nodes    []*basetypes.Node
    Edges    []*basetypes.Edge
}
```

字段约束：

- `Revision` 是单调递增的图版本号；
- `Nodes` 和 `Edges` 必须来自与 `Revision` 对应的同一读取边界；
- 快照构建失败时不得返回可被缓存的部分结果；
- 调用方不得修改快照中的数据并将其重新写回 graph store。

## 5. 接口调整

在 `graph_store` 的 projection reader 中增加原子读取接口：

```go
type ContextProjectionSnapshotReader interface {
    ProjectionSnapshotContext(context.Context) (GraphSnapshot, error)
}
```

建议将现有依赖全图节点、边的 projection 构建路径切换为该接口：

```go
func NewContextDispatchProjectorFromSnapshot(
    snapshot graph_store.GraphSnapshot,
) *DispatchProjector
```

现有 `NewContextDispatchProjector(ctx, reader)` 在完成迁移后删除，不保留旧兼容入口。其他只需要局部邻接的查询逻辑继续使用邻接 reader，不强制加载全图快照。

## 6. Revision 递增规则

所有影响 projection 输入或 graph snapshot 内容的写操作都必须递增统一 revision。

| 变化类型 | 是否递增 | 说明 |
|---|---:|---|
| 新增/删除节点 | 是 | 改变全图节点快照 |
| 节点类型、方法名、作用域变化 | 是 | 影响 dispatch projection |
| 新增/删除边 | 是 | 改变拓扑和 projection 输入 |
| 边方向、kind、file、line 变化 | 是 | 改变边 identity 或证据 |
| 边 provenance/origin 变化 | 是 | 改变证据与 dispatch 输入 |
| 仅查询、统计读取 | 否 | 不改变图内容 |
| 与 graph projection 无关的外部元数据 | 否 | 不纳入本 revision |

建议将所有写入口集中经过统一的 revision bump 逻辑，避免某个后端写路径遗漏版本更新。批量写入建议整个批次只递增一次，而不是每条记录递增一次。

## 7. Memory 后端方案

在 `graph_memory.Graph` 中新增统一 revision，例如：

```go
snapshotRevision atomic.Uint64
```

实现要求：

1. 节点和边写入在现有写锁边界内完成。
2. 一个批量写操作完成后统一 bump 一次。
3. `ProjectionSnapshotContext` 在一致的读锁/快照边界内复制节点和边引用，并读取同一 revision。
4. 不复用只记录 edge provenance 的 `edgeIdentityRevisions` 作为统一 revision。
5. 如果 Memory 的节点对象通过指针原地修改，必须改为受控更新入口，确保 revision 可观测。

需要特别检查现有 reindex、批量导入、边 provenance 更新和节点更新路径，确保所有路径都经过统一 bump。

## 8. SQLite 后端方案

SQLite 必须在同一个 read transaction 中获取 revision、nodes 和 edges：

```text
BEGIN (read transaction)
  read graph snapshot revision
  read nodes
  read edges
COMMIT
```

revision 可以存储在 graph metadata 表中，或使用当前 store 生命周期内的受控版本记录。选择时需要明确：

- 如果 revision 只用于进程内缓存失效，可使用 store 生命周期内的版本号；
- 如果需要跨进程或重启后保持版本语义，应将 revision 持久化到 metadata 表。

本项目当前建议先采用 store 生命周期内的统一版本号，除非后续明确需要跨进程缓存复用。无论采用哪种存储方式，读 revision 与节点、边必须位于同一个读取事务内。

## 9. DispatchProjector 与 MCP 缓存

`DispatchProjector` 应从已经读取的 `GraphSnapshot` 构建：

```go
snapshot, err := s.store.ProjectionSnapshotContext(ctx)
if err != nil {
    return nil, err
}

s.callPathMu.Lock()
defer s.callPathMu.Unlock()

if !s.dispatchReady || s.dispatchRevision != snapshot.Revision {
    s.dispatchProjector = graphquery.NewContextDispatchProjectorFromSnapshot(snapshot)
    s.dispatchRevision = snapshot.Revision
    s.dispatchReady = true
}
```

注意：

- 需要避免在锁内执行慢速 SQLite 全图读取；
- 可以先读取 snapshot，再在锁内进行 revision double-check；
- 若多个请求同时发现缓存过期，只允许最终提交一个同版本 projector；
- projector 构建失败时不能覆盖当前有效缓存。

推荐后续将 projector 缓存封装为独立的小型 cache 类型，避免 `Service` 直接管理构建、锁和失效逻辑。

## 10. 预计修改范围

| 区域 | 主要工作 | 估计代码量 |
|---|---|---:|
| `graph_store` 接口 | 快照类型、原子读取接口、旧接口迁移 | 30–60 行 |
| Memory backend | revision、写入口 bump、快照读取 | 100–180 行 |
| SQLite backend | revision、事务内快照读取 | 120–220 行 |
| `graphquery` | snapshot projector 构造路径 | 40–80 行 |
| `tools/query` | projector 缓存改造 | 30–60 行 |
| 现有测试和 mock | 接口适配、构造路径调整 | 80–150 行 |
| 新增测试 | 并发、失效、parity、批量写 | 150–250 行 |
| 文档 | 契约和实现说明 | 30–60 行 |

预计总量：

- 生产代码：约 `350–600` 行；
- 测试：约 `230–400` 行；
- 文档：约 `30–60` 行；
- 涉及文件：约 `12–20` 个。

实际数量会受现有 mock、写入口数量以及是否持久化 SQLite revision 影响。

## 11. 分阶段实施顺序

### 阶段一：接口与快照模型

- 定义 `GraphSnapshot`；
- 增加 `ProjectionSnapshotContext`；
- 梳理所有 projection reader 和 mock；
- 暂不修改 MCP 缓存逻辑。

### 阶段二：Memory 后端

- 增加统一 revision；
- 接入节点、边、批量导入、reindex 和 provenance 写路径；
- 实现一致性快照读取；
- 增加 revision 递增测试。

### 阶段三：SQLite 后端

- 增加 revision 管理；
- 在单个 read transaction 中返回 revision、节点、边；
- 增加并发写入期间的快照一致性测试。

### 阶段四：Projection 与 MCP 缓存迁移

- 改造 `DispatchProjector` 从 snapshot 构建；
- 将 `Service` 缓存 key 改为统一 revision；
- 删除旧的 edge-only cache 判断和旧 projector 构造入口；
- 保持调用路径响应契约不变。

### 阶段五：验证与收尾

- Memory/SQLite parity；
- 节点变化触发重建；
- 边拓扑和 provenance 变化触发重建；
- 同版本请求只构建一次 projector；
- 并发读写下不返回混合版本的节点/边；
- `go test ./...`、`git diff --check` 和必要 benchmark。

## 12. 验收标准

1. 任意影响 dispatch projection 的写操作完成后，下一次查询能观察到新的 snapshot revision。
2. 节点变化即使不改变 edge identity revision，也会使 projector 缓存失效。
3. SQLite 并发写入期间，单次 snapshot 不会混合两个图版本的数据。
4. 同一 revision 的多个 MCP 请求不会重复构建 `DispatchProjector`。
5. Memory 和 SQLite 对相同输入产生一致的 revision 触发与 projection 结果。
6. 旧的 edge-only revision 缓存入口和兼容构造函数均被删除。
7. 全量测试通过，且不改变现有双向 BFS、Gap 证据和 HTTP/JSON-RPC 契约。

## 13. 主要风险与取舍

- 写入口较多：遗漏任一入口都会造成缓存陈旧，需要通过统一写辅助函数和覆盖测试降低风险。
- 指针原地修改：Memory 中如果允许调用方直接修改节点/边，revision 无法自动感知，必须限制为受控更新。
- SQLite 事务成本：全图 projection 读取需要一次事务，但只在 projector 重建时发生，不应放入每次 BFS 邻接读取路径。
- revision 持久化选择：进程内版本实现简单；持久化版本语义更完整，但会增加 schema、迁移和写事务复杂度。
- snapshot 内存占用：DispatchProjector 构建阶段需要全图节点和边，已有 projection 机制仍需保留清晰的生命周期边界，不能将快照无限期缓存。

## 14. 当前结论

该设计值得作为后续独立改造实施。建议优先采用“统一 snapshot revision + 原子 snapshot 返回 + projector 按 revision 缓存”的完整方案，不建议只添加一个 revision 查询方法。后续实施前需要单独决定 SQLite revision 是否跨进程持久化；若无此需求，先采用 store 生命周期内 revision 可显著减少改动量。
