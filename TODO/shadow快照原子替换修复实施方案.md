# Shadow 快照原子替换修复实施方案

> 状态：待实施
>
> 关联设计：`shadow快照修复设计.md`
>
> 目标：修复 Shadow 索引失败时破坏旧 SQLite 快照，以及旁路数据不完整落盘的问题。

## 1. 修复结论

现有 `import_bindings` 落盘修复只能解决数据迁移问题，不能保证快照原子性。后续实现必须把 Shadow 导入改造成“单仓库、单事务、可回滚”的快照替换协议。

不考虑旧版本数据库和旧格式兼容；当前 parser 生成的 canonical `ToNode`、现有 SQLite schema 和当前索引流程保持不变。

## 2. 必须满足的结果

1. Shadow 索引开始前不删除正式 SQLite 仓库数据。
2. 节点、边、`import_bindings` 和已接入旁路数据在同一个 SQLite 事务中替换。
3. 任意解析、导入或提交错误都保留旧快照，不产生半成品新快照。
4. 空仓库是合法快照：清理当前仓库派生数据，但保留其他仓库和用户配置绑定。
5. Shadow Source 在导入失败后仍然可读取，不破坏内存图。
6. `repo_index_state`、`file_mtimes` 只在快照提交成功后更新。
7. Shadow 首次索引计数只在成功完成后变更，失败后可以继续按首次索引策略重试。

## 3. 总体流程

```text
扫描文件
  ↓
判断是否启用 Shadow
  ↓
创建绑定 repo 的内存 Graph
  ↓
Phase 1 / Phase 2 / Phase 3 全部在 Shadow 执行
  ↓
冻结 Shadow 读取边界
  ↓
SQLite BEGIN
  ├─ 校验 repo scope
  ├─ 删除当前 repo 的派生旁路数据、边、节点、file_mtimes
  ├─ 分批写入节点
  ├─ 分批写入边
  ├─ 分批写入 import_bindings
  ├─ 分批写入其他已接入旁路数据
  ├─ 校验源计数与写入计数
  └─ COMMIT / ROLLBACK
  ↓
恢复 Indexer 正式 Store
  ↓
写入完成态元数据
```

索引阶段或快照事务失败时，必须先恢复正式 Store，再返回带阶段信息的错误。

## 4. Source/Sink 契约

新增独立包：

```text
codeindex/graph/shadowsnapshot
```

该包只定义快照传输协议，不依赖 indexer 业务，也不拥有 enrichment 实现细节。

建议接口：

```go
type Source interface {
	RepoPrefix() string
	VisitNodes(func([]*basetypes.Node) error) error
	VisitEdges(func([]*basetypes.Edge) error) error
	VisitImportBindings(func([]graph_store.ImportBinding) error) error
}

type Sink interface {
	ReplaceShadowSnapshot(context.Context, Source) error
}
```

后续新增旁路数据时，扩展聚合 Source 和 Sink 的契约，并增加对应契约测试。当前尚未生产写入的旁路类型可先传递空数据集，但不能在 indexer 中静默遗漏。

### Source 约束

- 只输出指定 `repo_prefix` 的记录；
- 使用固定批次访问，不返回完整内部 map；
- 回调返回错误后立即停止；
- 遍历顺序稳定；
- 返回记录副本，避免 SQLite 写入期间发生数据竞争；
- 导入失败前不清空节点、边或绑定。

### 启用条件

只有 Shadow Graph 实现 `Source` 且正式 Store 实现 `Sink` 时，才启用 Shadow。移除空实现的 `ShadowLoadCapable`、`BeginShadowLoad` 和 `FinishShadowLoad`，避免新旧协议并存。

## 5. 内存 Graph 改造

新增仓库限定的非破坏性遍历方法，例如：

- `VisitRepoNodes(repoPrefix, callback)`；
- `VisitRepoEdges(repoPrefix, callback)`；
- `VisitRepoImportBindings(repoPrefix, callback)`。

要求：

1. 读取阶段持有必要的读锁；
2. 不调用或复用破坏性的 `DrainNodes`、`DrainEdges`、`DrainImportBindings`；
3. 节点、边和绑定按稳定键排序后分批输出；
4. Shadow 事务提交前保留完整内存图；
5. 事务提交成功后由 Indexer 统一释放 Shadow 引用。

## 6. SQLite 原子替换

新增 `graph_sqlite.Store.ReplaceShadowSnapshot`，由一个 `*sql.Tx` 控制整个替换过程。

### 6.1 事务内步骤

```text
BEGIN
  校验 Source.RepoPrefix == 当前索引 repo
  校验节点、边和旁路记录 scope
  DELETE 派生旁路数据
  DELETE edges
  DELETE nodes
  DELETE file_mtimes
  INSERT nodes（分批，共用同一个 Tx）
  INSERT edges（分批，共用同一个 Tx）
  INSERT import_bindings（分批，共用同一个 Tx）
  INSERT 其他旁路数据（分批，共用同一个 Tx）
  校验源计数与插入计数
COMMIT
```

任何步骤失败都执行 `ROLLBACK`。删除和插入都必须带仓库范围条件，不能影响同一 SQLite 文件中的其他仓库。

### 6.2 写入函数拆分

现有 `AddBatch`、`UpsertImportBindings` 等公开方法各自创建事务，不能直接拼接为原子快照。应抽取接收 `*sql.Tx` 的内部函数，例如：

- `insertNodesTx`；
- `insertEdgesTx`；
- `insertImportBindingsTx`；
- `deleteRepoDerivedDataTx`；
- `insertFileMtimesTx`。

公开单表写入 API 保持原有行为，快照 Sink 只使用 Tx 内部函数。

### 6.3 用户配置数据

删除派生 `import_bindings` 时排除：

```sql
resolution_source = 'user_config'
```

快照中的派生绑定不能覆盖同一位置的用户配置绑定；冲突时维持用户配置优先级。

## 7. 完成态与失败恢复

### 7.1 元数据顺序

快照事务提交成功后，才允许写入：

- `repo_index_state`；
- `file_mtimes`（如果不纳入快照事务，则必须在成功提交后写入）；
- `indexed_at`；
- 节点和边计数；
- workspace fingerprint 和 extractor versions。

如果完成态写入失败，必须返回错误并记录“图快照已提交、完成态写入失败”，支持后续重试，不能报告索引成功。

### 7.2 Shadow 生命周期

- `maybeShadowSwap` 不再执行 `EvictRepo`；
- `indexCount` 不在 Shadow 创建时递增；
- 只有快照提交及完成态写入成功后，才确认本次首次索引完成；
- 失败路径恢复正式 Store，并允许下一次索引重新启用 Shadow；
- `defer restoreShadow` 不能覆盖成功后的正式 Store 状态切换。

## 8. 校验规则

提交前至少校验：

1. Source 仓库与当前 Indexer 仓库一致；
2. 节点 ID 在快照内唯一；
3. 节点、边、绑定及旁路数据均属于当前仓库；
4. `import_bindings.file_path` 非空；
5. 源记录数量与实际插入数量一致；
6. 空快照也必须完成删除和计数校验；
7. 不要求所有边端点都存在，因为外部节点和 unresolved 目标是合法图数据。

## 9. 测试计划

### 9.1 Source 测试

- 空快照；
- 稳定排序；
- repo scope 过滤；
- 分批访问；
- 回调失败立即中止；
- 遍历后内存数据仍存在。

### 9.2 SQLite Sink 测试

- 完整节点、边、绑定替换；
- 空快照清理旧派生数据；
- 替换 repo A 不影响 repo B；
- 重复替换不产生重复记录；
- `user_config` 绑定保留；
- 节点阶段失败回滚；
- 边阶段失败回滚；
- 绑定阶段失败回滚；
- 提交失败回滚；
- 仓库 scope 不匹配时无任何写入。

### 9.3 Indexer 集成测试

使用硬编码 Go/TypeScript 源码和临时 SQLite，分别验证：

- Shadow 与直接 SQLite 模式的节点、边和绑定语义一致；
- 失败后旧快照仍可查询；
- 成功后 `repo_index_state` 和 `file_mtimes` 才更新；
- 失败后下一次索引仍可启用 Shadow；
- 用户配置绑定在全量重建后仍存在。

### 9.4 验收命令

```text
go test ./graph/graph_memory ./graph/graph_sqlite ./graph/shadowsnapshot
go test ./indexer
go test -race ./graph/... ./indexer/...
```

## 10. 实施顺序

1. 新增 `shadowsnapshot` Source/Sink 契约和编译期断言。
2. 实现 Graph 的非破坏性、仓库限定、分批遍历。
3. 抽取 SQLite Tx 内部写入和删除函数。
4. 实现 `ReplaceShadowSnapshot`、scope 校验和计数校验。
5. 改造 Indexer，移除提前 `EvictRepo` 和旧 ShadowLoad 钩子。
6. 修复 `indexCount` 生命周期与完成态写入顺序。
7. 增加回滚、空快照、多仓库、用户配置和失败注入测试。
8. 通过 graph、indexer、race 测试后，再标记原设计 TODO 完成。

## 11. 不纳入本次修复

- 不修改 parser 输出和节点 ID；
- 不恢复旧 Shadow 接口；
- 不实现尚未接入生产的 enrichment 采集逻辑；
- 不通过关闭 Shadow 绕过原子替换问题；
- 不增加旧数据库迁移和旧版本兼容分支。

## 12. 最终验收标准

只有同时满足以下条件，才可关闭 `shadow快照修复设计.md`：

1. Shadow 快照导入由单个 SQLite 事务完成；
2. 任意导入失败都保留旧快照；
3. 空仓库替换正确清理当前 repo 派生数据；
4. 用户配置绑定保持不变；
5. 其他 repo 数据不受影响；
6. Shadow Source 不被破坏性消费；
7. 完成态只在成功后更新；
8. 失败后可以再次启用 Shadow；
9. 回滚、scope、计数和 race 测试全部通过。
