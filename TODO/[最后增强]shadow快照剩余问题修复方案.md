# Shadow 快照剩余问题修复方案

## 1. 文档状态

- 状态：待实施
- 范围：Shadow 快照原子替换的剩余缺口
- 说明：原有设计和实施方案已合并；当前代码已经完成大部分主体实现，本方案只保留尚未闭环的问题。

## 2. 当前已完成内容

当前实现已经具备以下能力：

1. Shadow 阶段生成的节点、边和 `import_bindings` 可以写入 SQLite。
2. SQLite 使用仓库级 Shadow 事务完成删除、批量写入、提交和回滚。
3. `constant_values`、`ref_facts` 以及已有 enrichment sidecar 通过统一快照结构迁移。
4. `file_mtimes` 和 `repo_index_state` 在快照事务内写入，提交失败时回滚。
5. 用户配置型 import binding 不被全量替换删除。
6. 仓库清理按 workspace、repo 和 scope 隔离，不影响其他仓库。
7. 已有导入绑定持久化、事务回滚、图与绑定共同提交测试。

相关实现入口：

- `codeindex/indexer/shadow.go`
- `codeindex/graph/graph_sqlite/store.go`
- `codeindex/graph/graph_sqlite/shadow_sidecars.go`
- `codeindex/indexer/shadow_import_bindings_test.go`
- `codeindex/graph/graph_sqlite/store_evict_repo_test.go`

## 3. 剩余问题

### 3.1 首次索引计数提交时机错误

`maybeShadowSwap` 创建 Shadow 后立即递增 `indexCount`。如果解析、增强、解析元数据或快照提交失败，当前 Indexer
实例仍会被视为已经完成过首次索引。

影响：

- 同一 Indexer 重试时可能不再启用 Shadow；
- 旧快照虽然因事务回滚而保留，但后续重试可能改走增量写入路径；
- 违反“失败后可以继续按首次索引策略重试”的要求。

修复要求：

1. Shadow 创建阶段不递增 `indexCount`。
2. 仅在快照事务成功提交且 Indexer 完成后递增。
3. 所有失败路径保持首次索引状态不变。
4. 为失败后重试增加回归测试。

### 3.2 Shadow 源数据被破坏性消费

当前 `DrainNodes`、`DrainEdges` 和 `DrainImportBindings` 会清空内存图中的对应数据。节点或边已经写入若干批次后，如果后续写入、旁路数据处理或提交失败，SQLite
可以回滚，但 Shadow 源数据无法恢复。

影响：

- 失败后不能从同一个 Shadow 源重试；
- 错误恢复依赖重新执行完整解析，无法满足快照源可读要求；
- 回滚语义只覆盖 SQLite，未覆盖内存快照。

修复要求：

1. 引入可重复读取的 Shadow 快照源或只读批量迭代器。
2. 在 SQLite 提交成功前不得释放源数据。
3. 提交成功后再释放节点、边、绑定和 sidecar 的内存。
4. 保持分批处理，避免复制完整图造成额外峰值内存。
5. 失败后允许使用同一 Shadow 源再次执行导入。

### 3.3 原子能力存在非原子回退路径

`drainShadow` 在缺少 scoped import-binding writer 时，会先提交图快照，再通过普通 writer 写入绑定。该回退路径不满足严格的“单仓库全有或全无”语义。

修复选择：

1. 推荐：Shadow 快照发布强制要求 scoped batch、scoped binding、sidecar 和 metadata 能力，缺失时直接返回错误。
2. 仅当明确继续支持旧后端时，才保留回退路径，并将其语义标记为非原子，不得宣称满足本方案。

SQLite 后端当前已经具备 scoped 能力，因此该问题主要影响接口契约和其他后端实现。

### 3.4 失败场景测试覆盖不足

需要补充以下测试：

1. 节点批量写入失败时旧快照保持不变。
2. 边批量写入失败时旧快照保持不变。
3. import binding、sidecar 或 metadata 写入失败时旧快照保持不变。
4. 提交失败时旧快照、用户配置和其他仓库数据保持不变。
5. 空仓库提交后仅清理当前仓库派生数据。
6. 失败后同一 Indexer 再次执行仍进入 Shadow。
7. 失败后 Shadow 源数据仍可完整读取并重试。
8. race 测试覆盖索引失败、回滚和并发读取。

## 4. 实施顺序

### 阶段一：修复提交状态

1. 调整 `indexCount` 的递增时机。
2. 梳理 `restoreShadow`、`drainShadow` 和事务 abort 的状态转换。
3. 增加首次索引失败后重试测试。

### 阶段二：修复 Shadow 源生命周期

1. 定义可重复读取的 Shadow snapshot source 接口。
2. 将节点、边和 import binding 的 destructive drain 改为提交后释放。
3. 保持批量读取和写入，不创建不必要的完整图副本。
4. 增加中途失败后重复导入测试。

### 阶段三：收紧原子能力契约

1. 明确 Shadow 发布所需的完整能力集合。
2. 删除或隔离提交后的普通 binding 写入回退。
3. 增加能力缺失时的明确错误测试。

### 阶段四：回归验证

1. 运行 graph、indexer、MCP 相关测试。
2. 运行 race 测试。
3. 验证空仓库、用户配置、多仓库和 sidecar 场景。
4. 检查索引成功后 `repo_index_state`、`file_mtimes` 与图内容一致。

## 5. 验收标准

同时满足以下条件后，本方案才能标记为已实施：

1. Shadow 事务成功前，旧 SQLite 快照始终可读且不被破坏。
2. 任意阶段失败都能回滚节点、边、绑定、sidecar 和元数据。
3. 失败后同一 Indexer 仍可按首次索引策略重试。
4. 失败后 Shadow 源数据仍完整可读。
5. 成功提交后才递增首次索引计数并释放 Shadow 源数据。
6. 空仓库、用户配置和其他仓库数据行为正确。
7. 不存在绕过原子事务的默认生产回退路径。
8. 相关单元测试、集成测试和 race 测试全部通过。

