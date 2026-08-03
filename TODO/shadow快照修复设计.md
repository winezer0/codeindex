# Shadow 快照修复设计

## 1. 背景

`codeindex` 在首次全量索引 SQLite 仓库时，会临时使用内存图完成解析、图增强和引用消解，再将结果批量写回 SQLite。该 Shadow 模式用于减少 SQLite 小事务、索引维护和随机查询成本。

当前 `drainShadow` 只迁移 `nodes` 和 `edges`。索引期间写入内存图的 `import_bindings` 没有落盘，导致小型仓库完成索引后图数据存在，但导入绑定表为空。其他旁路数据一旦在 Shadow 阶段产生，也存在同类风险。

本设计将 Shadow 从“节点和边搬运优化”重构为“仓库索引快照的完整、原子替换协议”。

## 2. 目标

1. 完整迁移 Shadow 阶段生成的仓库图数据和旁路数据。
2. SQLite 导入对外呈现全有或全无的原子结果。
3. 新增旁路数据时，通过编译约束或契约测试暴露遗漏。
4. 保留用户配置数据，不被全量重建覆盖或删除。
5. 保持内存图、SQLite 和 enrichment 的所有权边界清晰。
6. 支持分批读取和写入，避免额外复制完整图。

## 3. 非目标

1. 不改变解析器输出、节点身份和增量索引算法。
2. 不把索引完成状态混入图内容快照。
3. 不为尚未接入生产的 enrichment 功能实现采集器。
4. 不通过关闭 Shadow 模式规避问题。

## 4. 当前缺陷

当前流程：

```text
SQLite Store
    -> maybeShadowSwap
Memory Graph
    -> parse / resolve / write sidecars
    -> drain nodes
    -> drain edges
SQLite Store
```

由此产生四类问题：

1. `import_bindings` 留在被丢弃的内存图中。
2. 常量、引用事实和 enrichment 将来接入后也可能丢失。
3. 节点和边分批独立提交，失败时可能留下部分索引。
4. Shadow 建立前清理旧仓库，后续失败时旧索引无法恢复。

`BeginShadowLoad` 和 `FinishShadowLoad` 当前只是空标记，不能证明后端支持完整、原子的快照导入。

## 5. 数据边界

### 5.1 图内容快照

| 数据 | 当前生产写入 | 快照要求 |
|---|---|---|
| `nodes` | 是 | 必须 |
| `edges` | 是 | 必须 |
| `import_bindings` | 是 | 必须 |
| `constant_values` | 否 | 预留并纳入契约 |
| `ref_facts` | 否 | 预留并纳入契约 |
| `churn_enrichment` | 否 | 预留并纳入契约 |
| `coverage_enrichment` | 否 | 预留并纳入契约 |
| `release_enrichment` | 否 | 预留并纳入契约 |
| `blame_enrichment` | 否 | 预留并纳入契约 |

尚未生产写入的数据以空数据集传递。这样功能接入后不需要再次修改 Shadow 主流程。

### 5.2 索引完成态

以下数据不进入快照，只能在快照提交成功后写入：

- `repo_index_state`
- `file_mtimes`
- `indexed_at`
- workspace fingerprint
- 节点和边计数基线
- extractor versions

这样 `repo_index_state` 始终代表一份已完成、可查询的图。

### 5.3 外部持久数据

`import_bindings.resolution_source = user_config` 属于用户输入，不是派生数据。仓库快照替换必须保留此类记录。未来的人工标注和抑制规则也应按相同原则分类。

## 6. 包与依赖

新增独立包：

```text
codeindex/graph/shadowsnapshot
```

不把完整快照放回 `graph_store`，避免 `graph_store` 重新拥有 enrichment 类型。

```text
graph_store <--- shadowsnapshot ---> enrichment
      ^               ^                  ^
      |               |                  |
graph_memory       indexer          graph_sqlite
```

`shadowsnapshot` 只定义传输协议，不实现索引业务。

## 7. 快照契约

### 7.1 Source

Source 由内存图实现，使用批次访问而不是一次返回完整切片：

```go
type Source interface {
	RepoPrefix() string
	VisitNodes(func([]*basetypes.Node) error) error
	VisitEdges(func([]*basetypes.Edge) error) error
	VisitImportBindings(func([]graph_store.ImportBinding) error) error
	VisitConstantValues(func([]graph_store.ConstantValueRow) error) error
	VisitRefFacts(func([]graph_store.RefFact) error) error
	VisitChurn(func([]enrichment.Churn) error) error
	VisitCoverage(func([]enrichment.Coverage) error) error
	VisitReleases(func([]enrichment.Release) error) error
	VisitBlame(func([]enrichment.Blame) error) error
}
```

正式代码可拆成多个嵌入式小接口，但必须由一个顶层 `Source` 聚合，确保新增数据类型时出现编译提示。

Source 约束：

1. 仅输出指定 `repo_prefix` 的数据。
2. 回调返回错误后立即停止。
3. 数据顺序稳定，便于测试和复现。
4. 不暴露内部 map 或可变切片。
5. 遍历完成前不破坏内存图，以支持失败诊断。

### 7.2 Sink

Sink 由持久化后端实现：

```go
type Sink interface {
	ReplaceShadowSnapshot(ctx context.Context, source Source) error
}
```

Indexer 只发起一次替换，不再知道各旁路表的写入细节。

### 7.3 能力检测

只有临时图实现 `Source` 且目标图实现 `Sink` 时才启用 Shadow。旧 `ShadowLoadCapable` 空钩子在迁移完成后删除，避免两套协议并存。

## 8. SQLite 原子替换

`ReplaceShadowSnapshot` 使用一个 SQLite 写事务：

```text
BEGIN
  validate repository identity
  delete old derived sidecars for repo
  delete old edges for repo
  delete old nodes for repo
  insert nodes in chunks
  insert edges in chunks
  insert import bindings in chunks
  insert remaining sidecars in chunks
  validate inserted counts
COMMIT
```

任一步失败均执行 `ROLLBACK`，提交前旧索引保持可用。

### 8.1 批处理

单事务不代表单条超大 SQL。各类数据继续按 SQLite 参数上限分块写入，但所有分块共享同一个 `*sql.Tx`。现有批量写入函数应抽取为可接受 `*sql.DB` 或 `*sql.Tx` 的内部执行器，避免复制 SQL。

### 8.2 删除与插入顺序

删除时先删除旁路数据和边，再删除节点；插入时先节点、后边和旁路数据。所有条件必须包含仓库范围。

派生导入绑定的删除条件排除用户配置：

```sql
DELETE FROM import_bindings
WHERE repo_prefix = ?
  AND resolution_source <> 'user_config';
```

若用户配置与派生绑定占用相同主键，继续保持用户配置优先级。

### 8.3 提交前校验

至少校验：

1. Source 仓库与 Indexer 当前仓库一致。
2. 节点 ID 在快照内唯一。
3. Source 输出计数与实际插入计数一致。
4. `import_bindings.file_path` 非空。
5. 所有旁路记录属于同一仓库。

不增加全量边端点存在性校验，因为当前图允许外部和未解析目标。

## 9. Indexer 流程

目标流程：

```text
1. 扫描文件并选择 Shadow
2. 创建绑定 repo scope 的内存图
3. 在内存图完成 Phase 1/2/3
4. 将内存图作为 Source 交给 SQLite Sink
5. SQLite 原子替换仓库快照
6. 恢复 Indexer 正式 Store
7. 写入 file_mtimes
8. 写入 repo_index_state
```

必须调整：

- 删除 `maybeShadowSwap` 中提前执行的 `EvictRepo`；
- 删除 `drainShadow` 对 `AddBatch` 的逐项调用；
- 以一次 `ReplaceShadowSnapshot` 替代旧钩子；
- 导入失败时恢复正式 Store，并保留原 SQLite 快照；
- 仅在成功提交后更新完成态元数据。

## 10. 内存 Source

`graph_memory.Graph` 提供仓库限定的稳定遍历：

1. Shadow 创建时显式绑定 `repo_prefix`。
2. 节点、边和各旁路表分别分批遍历。
3. 持有必要读锁，不暴露内部集合。
4. 返回记录副本，避免导入期间的数据竞争。
5. SQLite 提交成功前不清空内存图。

不继续使用破坏性的 `DrainNodes` / `DrainEdges` 作为事务 Source。导入失败后保留内存快照更利于诊断，也避免数据被消费后无法重试。

## 11. 向后兼容

1. 现有 SQLite schema 无需新增表或修改列。
2. 旧数据库首次被新版本索引时执行仓库级原子替换。
3. 不支持 Sink 的自定义后端退回直接写入模式。
4. 删除旧 `ShadowLoadCapable`，不保留隐式兼容路径。
5. 用户配置绑定跨版本和全量重建保留。

## 12. 错误与日志

日志文本只使用英文。建议事件：

```text
indexer: shadow snapshot selected
indexer: shadow snapshot import started
indexer: shadow snapshot import committed
indexer: shadow snapshot import rolled back
```

字段至少包含 `repo`、节点/边/旁路计数、耗时和失败阶段。错误必须带上下文，例如：

```text
replace shadow snapshot: import bindings: <cause>
```

任何旁路写入错误都必须导致索引失败，禁止静默忽略。

## 13. 测试矩阵

### 13.1 Source/Sink 契约测试

| 场景 | 完整断言 |
|---|---|
| 空快照 | 目标仓库派生数据为空 |
| 完整快照 | 所有表所有字段一致 |
| 多仓库 | 替换 A 不影响 B |
| 重复替换 | 无重复，旧派生数据被清理 |
| 用户配置 | `user_config` 记录保留 |
| 中途失败 | 旧快照完整保留 |
| 仓库不匹配 | 返回错误且无写入 |

### 13.2 Indexer 集成测试

使用硬编码 Go 源码创建临时仓库，覆盖标准库、第三方包、内部包、显式别名、blank import 和 dot import。执行真实 SQLite + Shadow 索引，完整断言绑定的仓库、项目、文件、路径、本地名、导入名、位置、来源和置信度。

`go-sec-code` 回归只证明真实仓库不再为空，不作为字段语义的唯一测试，避免单元测试依赖外部夹具。

### 13.3 失败注入

在节点后、边后、导入绑定期间和提交前注入错误。每个场景都断言：

- 旧快照未变化；
- 没有部分新数据；
- `repo_index_state.indexed_at` 未更新。

## 14. 实施阶段

### 阶段一：契约

1. 新增 `graph/shadowsnapshot` 包。
2. 定义 Source、Sink 和批次访问小接口。
3. 添加编译期断言和表驱动契约测试。

### 阶段二：内存实现

1. 添加非破坏性、仓库限定遍历。
2. 覆盖节点、边、导入绑定及所有现有旁路类型。
3. 测试稳定顺序和错误中止。

### 阶段三：SQLite 实现

1. 抽取事务内批量插入函数。
2. 实现仓库级删除、插入和校验。
3. 保留用户配置绑定。
4. 测试回滚和多仓库隔离。

### 阶段四：Indexer 接入

1. 替换能力检测。
2. 删除提前清理。
3. 将 `drainShadow` 简化为一次 Sink 调用。
4. 保证完成态元数据在提交后写入。

### 阶段五：回归

1. 删除旧钩子和破坏性搬运代码。
2. 运行 graph、indexer、MCP 和 race 测试。
3. 重新生成 `go-sec-code` 数据库并验证绑定非空。
4. 记录性能和数据库大小变化。

## 15. 验收标准

1. `go-sec-code` 全量索引后 `import_bindings` 非空。
2. Shadow 与直接 SQLite 模式的节点、边和旁路语义一致。
3. 任意导入阶段失败时，旧仓库快照保持可查询。
4. 全量重建后用户配置绑定仍存在。
5. 替换一个仓库不影响同库其他仓库。
6. `repo_index_state` 只在提交成功后更新。
7. 新增旁路类型时必须更新聚合 Source 和共享测试。
8. 相关包覆盖率达到项目要求，race 测试无数据竞争。

## 16. 风险与权衡

### 长事务

单个写事务会延长 SQLite 写锁，但 Shadow 用于全量索引，原子可见性优先于分批提交。WAL 模式下既有读者仍可读取旧快照。

### 内存峰值

非破坏性 Source 让内存图保留至提交结束，但批次访问避免为各表复制完整切片，额外内存保持固定上限。

### 接口扩展成本

新增旁路数据时需要修改聚合 Source。这是刻意约束：编译失败比运行后静默丢表更安全。

### 尚未生产写入的旁路表

提前纳入常量、引用事实和 enrichment 会增加少量样板代码，但能封闭 Shadow 数据完整性的类别问题。

## 17. 最终决策

采用独立 `shadowsnapshot` Source/Sink 协议。内存图导出完整仓库快照，SQLite 在单事务内替换全部派生数据；完成态元数据在提交后单独写入，用户配置数据不参与派生快照清理。

不采用关闭 Shadow、逐表散落迁移或从落盘边反向重建旁路数据的临时方案。
