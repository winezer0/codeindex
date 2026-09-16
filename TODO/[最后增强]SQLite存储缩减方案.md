# SQLite 表整合与存储缩减方案（待实施版）

## 1. 目标与范围

本方案在不削弱图查询、Resolver、增量索引、Shadow 原子发布和多仓库隔离的前提下，合并生命周期一致的简单状态表，删除确定重复的索引，补齐常量旁路和数据规范化，并建立可重复的空间与性能基线。

项目处于开发阶段，不实现数据库迁移或旧版本兼容。Schema 变更后提升版本并要求重建索引。

当前曾观察到约 1.01 GB 的 SQLite 数据库，但该文件来自中断的半成品索引，不能作为完整索引的体积基线。后续所有空间结论都必须基于完整索引、固定配置和可重复的测试输入。

## 2. 优先级 P0：完成完整索引并建立基线入口

### 2.1 实施目标

生成一份完整、可复核的工作区索引，确认数据库体积、数据规模和索引结果不是由中断或部分发布造成的。

### 2.2 实施步骤

1. 使用当前生产索引配置执行一次完整工作区索引。
2. 记录仓库、提交版本、工作区状态、配置摘要、开始/结束时间和错误统计。
3. 只有索引流程明确完成且状态为 ready 后，才将数据库纳入基线。
4. 记录节点数、边数、文件数以及未解析边数量；若同一输入重复运行，结果应保持一致。
5. 保留本次运行的数据库文件和元数据清单，作为后续 `dbstat` 与性能测试的固定样本。

### 2.3 验收标准

- 索引流程完整结束，没有半成品或部分发布状态。
- 节点、核心边、文件和未解析边数量可重复。
- 完整索引失败时不产生可被误认为成功基线的数据库。
- 增量索引、文件删除和跨仓库索引的现有回归测试继续通过。

## 3. 优先级 P0：实现统一的 SQLite 空间基线统计

### 3.1 实施目标

将当前仅有的主库/WAL 文件大小观测扩展为可重复、可保存、可比较的 SQLite 空间基线。

### 3.2 实施内容

建议在 `graph/graph_sqlite` 增加统一的只读统计接口，例如 `StorageStats` 和 `CollectStorageStats`，至少输出：

- 主库文件大小和 WAL 文件大小。
- `page_size`、`page_count`、`freelist_count`。
- 节点、边、文件和各 sidecar 的行数。
- 数据库 schema 版本、索引名称和索引数量。
- 索引过程峰值内存及关键阶段耗时。

统计结果应支持 JSON 输出，并带有数据库路径、代码版本、索引配置和采集时间，避免不同运行结果无法比较。统计失败必须显式报告，不能用零值代替。

### 3.3 验收标准

- 同一数据库重复采集结果一致。
- 空数据库、内存数据库、缺失 WAL 和统计失败均有明确行为。
- 主库/WAL 大小、页数、空闲页数和行数可以在一次采集中获得。
- 有单元测试覆盖正常、空库和文件不存在场景。

## 4. 优先级 P1：增加 `dbstat` 表和索引占用明细

### 4.1 实施目标

确认完整数据库中真正占用空间的表、索引和对象，避免根据半成品数据或单个文件大小进行 schema 改造。

### 4.2 实施内容

在空间基线统计中增加 `dbstat` 查询，按对象聚合并输出：

- 对象名称、对象类型（表或索引）。
- 页数、总字节数和占数据库大小比例。
- 对象所属表以及主库/WAL采集时点。

建议输出按占用从高到低排序，并单独标记唯一约束自动生成的索引。若运行环境不支持 `dbstat`，应报告“不支持”，不能把缺失统计当作没有占用。

### 4.3 验收标准

- 能列出完整库中所有主要表和索引的占用。
- 对象占用总和与 `page_count * page_size` 的差异有明确解释。
- 统计结果可保存并用于不同完整索引之间的对比。
- 使用固定 fixture 增加回归测试，验证表/索引名称和占用聚合逻辑。

## 5. 优先级 P1：建立关键查询和 resolver 性能基线

### 5.1 实施目标

在任何候选索引评估前，建立空间变化与查询性能之间的可比较关系。

### 5.2 实施内容

使用第 2 节生成的固定数据库，测量至少以下场景：

- 出边查询、入边查询和按关系类型查询。
- 节点名称、文件和作用域查询。
- resolver 的关键解析阶段。
- 增量索引、文件删除和跨仓库查询。

每个场景至少记录冷启动和热启动耗时、P50/P95、错误数和峰值内存。测试应固定输入、并发度和超时设置，结果输出为可比较的 JSON/CSV。

### 5.3 验收标准

- 同一数据库重复测试结果在约定波动范围内。
- 每个关键查询都有明确的性能基线和超时阈值。
- 测试结果能够关联到对应的空间统计和索引版本。
- 现有 resolver 结果、未解析边数量和查询结果保持一致。

## 6. 优先级 P2：基于证据评估可裁剪对象

### 6.1 实施前提

只有第 2～5 节完成，并确认某个表或索引占用显著、同时存在明确替代查询路径时，才进入本节。当前不预设任何索引一定可以删除。

### 6.2 实施步骤

1. 从 `dbstat` 结果中选择一个候选对象，并记录选择理由。
2. 使用查询计划和实际性能数据确认该对象的所有读写用途。
3. 在独立数据库副本中移除或重建候选对象，不修改生产数据库。
4. 运行完整的图查询、resolver、增量、文件删除和跨仓库回归测试。
5. 对比空间、P50/P95、峰值内存、错误数和结果集合。
6. 只有空间收益明确且性能、正确性均达标时，才形成单独的迁移变更；否则撤销该候选方案。

### 6.3 验收标准

- 节点、核心边和 resolver 结果无非预期变化。
- 出边、入边、按类型查询结果一致。
- 查询性能不超过既定阈值。
- 有可恢复的迁移和回滚方案。
- 空间收益能够在相同完整索引输入上重复测量。

## 7. 基线阶段验收清单

- 完整索引数据库已经生成并可复核。
- 空间基线包含文件、页、空闲页、行数和 `dbstat` 明细。
- 关键查询和 resolver 性能有固定输入下的 P50/P95 基线。
- 空间变化、性能变化和代码/schema 版本可以相互关联。
- 未经第 6 节验证，不进行任何索引裁剪或 schema 级缩减。

## 8. 当前 `go-sec-code` 数据基线

检查对象：`vulndemo/others/go-sec-code/codeindex.sqlite`。

| 指标 | 当前值 |
| --- | ---: |
| 数据库大小 | 4,009,984 bytes |
| Page | 979 × 4,096 bytes |
| Nodes | 494 |
| Edges | 1,230 |
| Import bindings | 92 |
| File mtimes | 24 |
| Constant values | 0 |
| Edge candidate targets | 171 |
| Import binding candidates | 9 |

数据检查结论：

- SQLite `quick_check` 和 `integrity_check` 通过；
- 核心表不存在严格重复记录；
- FTS、边候选旁路表和导入候选旁路表与来源数据一致；
- 存在 23 组、46 个同位置路由 `event` 节点；
- 83 条导入绑定将空候选保存为 JSON 文本 `null`，而不是 `[]`；
- `constant_values` 为空，同时索引器和 crashpool 尚未完整传递 Parser 已生成的 `ConstValues`；
- 72 条边指向 30 个未物化的 `UNRS::` 目标，均为设计允许的 unresolved 端点，不属于脏数据。

当前主要空间来自 `edges`、`nodes` 及其索引。合并简单表不会显著缩小该小型样本，主要收益是减少重复状态、消除不一致入口并降低维护复杂度。

## 9. 表级整合决策

| 当前对象 | 决策 | 原因 |
| --- | --- | --- |
| `code_scopes` | 保留并吸收索引状态字段 | Scope 注册与索引状态均以 `scope_id` 一对一归属 |
| `repo_index_state` | 合并后删除 | 与 `code_scopes` 生命周期和身份字段重复 |
| `codeindex_meta` | 保留 | 数据库全局版本，不应复制到每个 Scope |
| `constant_values` | 保留并完成接入 | 可查询常量旁路，避免解码所有节点 Meta |
| `file_mtimes` | 保留 | 每文件多行状态，不能并入 Scope 单行 |
| `edge_candidate_targets` | 保留 | 为 JSON 候选提供反向查询索引 |
| `import_binding_unit_candidates` | 保留 | 为候选 Unit 提供稳定索引和级联更新 |
| `node_search_fts*` | 保留 | FTS5 必需的虚表及内部对象 |
| `nodes`、`edges`、`import_bindings` | 保留 | 核心事实表，生命周期不同 |
| `sqlite_sequence` | 条件删除 | `edges.id` 若不需要永不复用，可移除 `AUTOINCREMENT` |

禁止把两个候选旁路表合并为通用候选表。二者的父身份、生命周期和查询键不同，合并只会引入类型分支、可空列和弱约束。

## 10. 核心合并：`code_scopes + repo_index_state`

### 10.1 目标结构

保留表名 `code_scopes`，避免创建新的 Scope 权威实现。将索引状态字段并入该表：

```sql
CREATE TABLE code_scopes (
    scope_id                   TEXT PRIMARY KEY,
    workspace_id               TEXT NOT NULL DEFAULT '',
    repo_prefix                TEXT NOT NULL DEFAULT '',
    project_id                 TEXT NOT NULL DEFAULT '.',
    indexed_sha                TEXT,
    dirty                      INTEGER,
    indexed_at                 INTEGER,
    workspace_fp               TEXT,
    node_count                 INTEGER,
    edge_count                 INTEGER,
    analysis_contract_snapshot TEXT,
    UNIQUE (workspace_id, repo_prefix, project_id),
    CHECK (
        (indexed_at IS NULL AND indexed_sha IS NULL AND dirty IS NULL
         AND workspace_fp IS NULL AND node_count IS NULL AND edge_count IS NULL
         AND analysis_contract_snapshot IS NULL)
        OR
        (indexed_at > 0 AND indexed_sha IS NOT NULL AND dirty IN (0, 1)
         AND workspace_fp IS NOT NULL AND node_count >= 0 AND edge_count >= 0
         AND analysis_contract_snapshot <> '')
    )
) WITHOUT ROWID;
```

状态语义：

- 所有索引状态字段为 `NULL`：Scope 已注册，但没有可用的完整索引状态；
- 所有索引状态字段已填充：存在完整索引状态；
- 禁止部分填充，避免把半成品索引识别为 ready；
- `indexed_sha` 和 `workspace_fp` 在有效状态中允许为空字符串，以支持无 Git 或未启用指纹的输入，但不能为 `NULL`。

### 10.2 读写和生命周期

- `SetRepoIndexStateContext`：先注册 Scope，再对同一 `code_scopes` 行执行 `UPDATE`；禁止 `INSERT OR REPLACE`，避免替换 Scope 身份。
- `GetRepoIndexStateContext`：仅当 `indexed_at IS NOT NULL` 时返回 `found=true`。
- `InvalidateRepoIndexStateContext`：把状态字段统一设为 `NULL`，不能删除 Scope 行。
- `ValidateAnalysisContractContext`：检查所有持有图数据的 Scope；存在数据但状态为空或契约过期时要求重建。
- Shadow 发布：Scope、文件时间戳、统计和分析契约继续在同一事务提交。
- 文件失效：保留 Scope 身份并清空状态字段。
- 仓库驱逐：删除生成数据；若仍有用户配置 ImportBinding，则保留 Scope 行但清空状态，否则删除 Scope 行。

### 10.3 受影响代码

- `graph/graph_sqlite/schema.go`
- `graph/graph_sqlite/identity_version.go`
- `graph/graph_sqlite/schema_contract.go`
- `graph/graph_sqlite/store_index_state.go`
- `graph/graph_sqlite/analysis_contract.go`
- `graph/graph_sqlite/scope_registry.go`
- `graph/graph_sqlite/scope_integrity.go`
- `graph/graph_sqlite/file_invalidation.go`
- `graph/graph_sqlite/store_evict.go`
- `graph/graph_sqlite/shadow_load.go`

`graph_store.RepoIndexState` 和现有读写接口保持业务语义不变，SQLite 物理存储变化不向上层泄漏。

## 11. 删除确定重复的索引和简单对象

### 11.1 删除 `code_scopes_by_repository`

`code_scopes` 的 `UNIQUE(workspace_id, repo_prefix, project_id)` 已生成相同列顺序的唯一索引。显式的 `code_scopes_by_repository` 完全重复，应删除，并用 `EXPLAIN QUERY PLAN` 确认查询继续使用唯一索引。

### 11.2 删除 `import_bindings_by_file`

`import_bindings` 是 `WITHOUT ROWID` 表，其主键：

```text
(scope_id, project_id, file_path, start_line, start_col, binding_ordinal)
```

已经覆盖 `import_bindings_by_file` 的全部列和顺序。显式索引重复，应删除。

### 11.3 条件移除 `AUTOINCREMENT`

将 `edges.id INTEGER PRIMARY KEY AUTOINCREMENT` 改为 `INTEGER PRIMARY KEY` 可以消除 `sqlite_sequence`。实施前必须确认 `edges.id` 只用于数据库内部连接 `edge_candidate_targets`，不作为外部持久身份。删除和更新触发器必须保证候选旁路记录先清理或同步；行号复用不得影响查询结果。

若发现任何外部持久引用，则保留 `AUTOINCREMENT`，不执行本项。

## 12. `constant_values` 完整整合

### 12.1 权威边界

`constant_values` 是本地 `KindConstant` 字面量或可确定常量别名的唯一可查询旁路。外部标准库或依赖常量没有本地源码和值时不写记录，因此 `go-sec-code` 当前保持 0 行可以是正确结果。

不把值并入 `nodes.meta`，避免每次节点读取都加载并解码常量值；Resolver 继续优先查询旁路表。

### 12.2 补齐数据流

```text
Parser ExtractionResult.ConstValues
    -> crashpool IPC
    -> indexer Scope/NodeID 重写
    -> 按文件原子替换 Memory Sidecar
    -> Shadow Snapshot
    -> SQLite constant_values
    -> Resolver batch lookup
```

实施内容：

1. crashpool 的 `extractResponse`、`Result` 和 worker 复制 `ConstValues`；同时补齐同样缺失的 `ImportBindingFacts`，保证隔离解析与直连解析等价。
2. `phase1.go` 重建 `ExtractionResult` 时保留上述字段。
3. 在 `indexer` 新增明确职责文件 `persist_constvalues.go`，不新增模糊 helper。
4. 常量持久化前校验 Node 存在、Kind 为 `basetypes.KindConstant`、Scope 和文件路径一致。
5. 同一 `(scope_id, node_id)` 出现不同值时返回错误，不采用最后写入覆盖。
6. 采用按文件 Replace 语义；文件从“有常量”变为“无常量”时必须删除旧值。
7. Memory、SQLite、Shadow 和增量索引使用相同的规范化与去重规则。

建议把现有分离的 BulkSet/Delete 入口收敛为一个权威接口：

```go
ReplaceConstantValuesInScopeContext(
    context.Context,
    scope.CodeScope,
    string,
    []ConstantValueRow,
) error
```

SQLite 在一个事务内完成删除和插入；Memory 在同一锁区间完成替换。Shadow 快照仍保留批量装载接口。

### 12.3 精简旁路字段

`constant_values.workspace_id` 和 `repo_prefix` 可以通过 `scope_id -> code_scopes` 唯一获得，且 Memory 实现内部本就只按 Scope 保存。新 Schema 可精简为：

```sql
CREATE TABLE constant_values (
    scope_id  TEXT NOT NULL,
    node_id   TEXT NOT NULL,
    file_path TEXT NOT NULL,
    value     TEXT NOT NULL,
    PRIMARY KEY (scope_id, node_id)
) WITHOUT ROWID;

CREATE INDEX constant_values_by_file
ON constant_values(scope_id, file_path);
```

完整性检查负责验证 Scope 存在、Node 存在且为 `KindConstant`。由于 SQLite 连接当前关闭外键约束，不能只依赖 `FOREIGN KEY` 声明。

## 13. ImportBinding 空集合规范化

`CandidateUnitIDs == nil` 和空切片必须统一持久化为 `[]`：

- 写入前复制、去空、去重并保持确定性顺序；
- `nil` 强制转换为空切片后再 JSON 编码；
- Schema 增加 `CHECK(json_valid(candidate_unit_ids) AND json_type(candidate_unit_ids)='array')`；
- 读取时拒绝 `null`、对象和标量，要求重建数据库；
- `import_binding_unit_candidates` 继续由触发器维护，并由完整性检查验证与 JSON 来源一致。

不得因为当前只有 9 条候选而删除候选旁路表；它承担按 Unit 反向检索，不等价于直接扫描 JSON。

## 14. 路由节点重复收敛

当前 23 个路由注册点各存在两个同位置 `event` 节点，查询层通过 `canonicalRouteNodes` 临时合并。目标是把去重前移到持久化边界，同时保留查询层的防御性去重。

规范路由身份：

```text
scope_id + project_id + language + normalized_file_path
+ start_line + normalized_http_method + normalized_route_path
```

处理规则：

1. Parser 路由事件和 RouteMap/Contract 投影进入同一个规范化入口；
2. 同一身份只保留一个节点；
3. 优先保留带权威 Handler 绑定、`contract_id`、HTTP Method 和源码位置的节点；
4. 合并互补 Meta，冲突字段必须形成诊断，不能静默覆盖；
5. 将重复节点的入边和出边重写到规范节点后运行统一边去重；
6. QueryRoutes 继续使用同一规范身份做边界防御，不能维护第二套不同规则。

该能力应归属现有 RouteMap/Contract 业务边界；查询层只消费规范结果，不新增独立的路由规则实现。

## 15. 不执行的合并

- `codeindex_meta` 并入 `code_scopes`：会把数据库全局版本复制到每个 Scope；
- `file_mtimes` 并入 `code_scopes` JSON：破坏按文件更新和索引；
- `constant_values` 并入 `nodes`：增加主表稀疏列和热路径读取成本；
- 候选旁路表并入来源 JSON：失去反向索引；
- 两个候选旁路表相互合并：父键和生命周期不一致；
- FTS 内部表手工合并或删除：会破坏 FTS5。

## 16. 实施顺序

### 阶段 A：基线和契约

1. 固定 `go-sec-code` 完整索引输入与配置；
2. 保存行数、`dbstat`、查询计划和 Resolver 结果；
3. 将 `databaseSchemaVersion` 从 14 提升到 15；
4. 旧数据库必须明确报错并要求重建。

### 阶段 B：Scope 状态合并

1. 修改 Schema 和契约；
2. 改写 RepoIndexState 读写、失效和契约校验；
3. 修改 Shadow、文件失效和仓库驱逐事务；
4. 删除 `repo_index_state` 及全部 SQL 引用；
5. 全仓检索确认没有遗留第二套状态来源。

### 阶段 C：索引与内部对象缩减

1. 删除两个确定重复索引；
2. 使用查询计划和基准验证；
3. 完成 `edges.id` 外部引用审计后决定是否移除 `AUTOINCREMENT`。

### 阶段 D：常量与 ImportBinding 整合

1. 补齐 crashpool 传输；
2. 接入按文件常量替换；
3. 精简常量旁路字段；
4. 统一候选空数组和完整性约束；
5. 验证 Memory/SQLite/Shadow/增量一致性。

### 阶段 E：路由规范化

1. 建立唯一规范身份实现；
2. 在持久化前合并重复节点并重写边；
3. 复用相同身份规则更新查询层防御逻辑；
4. 重建 `go-sec-code` 并确认 23 组重复归零。

### 阶段 F：文档与验收

1. 更新 `codeindex/implementation-notes.md`；
2. 更新 Schema、Scope、常量和路由相关测试；
3. 重建 fixture 数据库，不提供迁移脚本；
4. 执行定向、快速和完整测试。

## 17. 新增验收矩阵

### 17.1 Schema 和状态

- 新库 Schema、版本和必需列；
- v14 数据库拒绝打开并要求重建；
- Scope 注册但未索引时 `found=false`；
- Set/Get/Invalidate 完整往返；
- 禁止部分状态；
- 多 Scope 分离；
- 用户配置 ImportBinding 导致 Scope 保留时状态必须清空；
- Shadow 提交失败时 Scope、节点、边、时间戳、常量和状态一起回滚。

### 17.2 常量

- Go、Java、Kotlin、Rust、C 字面量；
- 常量别名链；
- 无常量文件；
- 常量修改、删除和文件删除；
- crashpool 与直连解析结果完全一致；
- Resolver 通过旁路表解析动态目标；
- 非 `KindConstant`、孤儿 Node、Scope/路径冲突必须失败。

### 17.3 ImportBinding

- nil 和空候选均保存为 `[]`；
- 候选去重和顺序稳定；
- 触发器插入、更新和删除一致；
- JSON 与候选旁路的双向差集为空；
- 删除重复索引后关键查询计划和结果不变。

### 17.4 路由

- Parser 与 Contract 双来源生成一个规范节点；
- 不同 HTTP Method 不合并；
- 不同源码位置和不同 Scope 不合并；
- Meta 冲突产生确定性诊断；
- Handler、Middleware 和查询投影结果不变；
- `go-sec-code` 仍返回 23 条完整路由且无重复。

### 17.5 性能与空间

- 记录数据库、WAL、Page 和 `dbstat`；
- 比较出边、入边、按 Kind、路由、常量和 ImportBinding 查询；
- 比较全量索引、增量索引和文件删除；
- 固定输入下结果集合必须完全一致；
- P50/P95 不得出现超过 10% 的持续回退，否则单独评审。

## 18. 最终验收标准

- `repo_index_state` 不再存在，Scope 和索引状态只有一个权威表；
- `code_scopes_by_repository`、`import_bindings_by_file` 不再存在；
- 是否移除 `sqlite_sequence` 有明确审计结论；
- `candidate_unit_ids` 不再出现 JSON `null`；
- Parser 常量可以经过 crashpool、Memory、Shadow 到达 SQLite；
- `constant_values` 无孤儿、错误 Kind 或 Scope 冲突；
- `go-sec-code` 的 23 组持久化路由重复归零；
- FTS 和两个候选旁路与来源数据保持一致；
- SQLite 完整性、Scope 完整性、Memory/SQLite parity 全部通过；
- 快速测试与完整测试通过，并记录跳过类别和耗时；
- 新数据库由当前源码重建，不存在迁移和旧 Schema 兼容分支。

## 19. 预期收益

当前 `go-sec-code` 样本中，删除 `repo_index_state`、两个重复索引和可选的 `sqlite_sequence` 预计只节省约数十 KB，不能把它描述为主要空间优化。

主要收益是：

- Scope 身份和索引状态原子一致；
- 文件失效、仓库驱逐和 Shadow 发布减少跨表状态转换；
- 消除两个确定重复索引；
- 常量旁路从“已有结构但未完整接入”变为可验证能力；
- ImportBinding 空集合语义统一；
- 路由重复从查询期修补前移到持久化边界；
- 后续针对 `edges`、Meta 和主索引的空间优化拥有可信基线。
