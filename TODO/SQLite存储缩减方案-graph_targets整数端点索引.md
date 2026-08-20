# codeindex graph_targets 整数端点索引实施方案

## 1. 背景与结论

当前 SQLite 图存储在 `nodes`、`edges` 及多个 sidecar 中重复保存 canonical string ID。边数量通常远大于节点数量，因此边表和边索引中的长字符串是主要的空间开销之一。

原“`nodes.node_key` + `unresolved_targets`”方案要求边的端点必须二选一地指向真实节点或未解析目标，但现有 GraphStore 允许写入悬空边：边的 source 或 target 可以暂时没有对应的 `nodes` 记录，也不一定带有 `UNRS::` 前缀。该约束不适合当前代码语义。

本方案改用统一的 `graph_targets` 端点字典：所有边端点，无论是真实节点、未解析目标还是普通悬空 ID，都先映射为数据库内部的整数 `target_key`。parser、resolver、GraphStore 公共接口和外部协议继续使用 canonical string ID。

```text
parser / resolver / query / MCP: canonical string ID
                         ↓
              SQLite storage adapter
                         ↓
       graph_targets: canonical ID ↔ target_key
                         ↓
             nodes / edges / indexes: integer key
```

核心结论：

1. parser 不生成、不接收 `target_key`。
2. `target_key` 只在存储层第一次持久化某个 canonical ID 时分配。
3. `graph_targets.canonical_id` 是 canonical ID 在数据库内的唯一存储源，避免真实节点在 `nodes` 和端点字典中重复保存。
4. `nodes` 是否存在表示该端点是否有真实节点；没有 `nodes` 记录的端点不自动伪装成节点。
5. `UNRS::...` 目标仍保持未解析语义，不因进入 `graph_targets` 就变成真实节点。
6. 第一阶段只改 SQLite 主链；sidecar 和内存图另行评估。

## 2. 目标与非目标

### 2.1 目标

- 将 `edges` 端点及其索引从长字符串改为整数 key。
- 保留 parser、resolver、GraphStore 和 MCP/CLI 的 canonical string ID 契约。
- 兼容真实节点、`UNRS::...` 目标、普通悬空边和跨仓库 ID。
- 保持节点、边、增量索引、resolver 和 Shadow 的现有可观察语义。
- 降低真实数据库中 `edges` 表和边索引的占用。

### 2.2 非目标

- 不修改 parser 的 unified ID 编码规则。
- 不让 parser 或 resolver 依赖数据库整数 key。
- 不把 hash 直接当作节点或端点主键。
- 不将 `target_key` 暴露给 MCP、CLI、mgsast、JSON 或长期缓存。
- 第一阶段不改造内存图的字符串索引。
- 第一阶段不强制迁移所有 sidecar 的 string ID。

## 3. 身份模型

### 3.1 统一端点字典

建议使用如下模型：

```sql
CREATE TABLE graph_targets (
    target_key    INTEGER PRIMARY KEY,
    canonical_id  TEXT NOT NULL UNIQUE,
    is_unresolved INTEGER NOT NULL DEFAULT 0
);
```

`target_key` 是单个数据库实例内的本地实现细节，不能跨数据库、跨快照或跨事务持久化使用。`canonical_id` 是业务身份，必须保留。

`is_unresolved` 用于保存现有 `EdgesWithUnresolvedTarget` 的分类结果。分类必须复用现有语义，至少覆盖：

- `UNRS::...`；
- `<repoPrefix>::UNRS::...`；
- 现有 unified unresolved ID。

普通悬空 ID 不应仅因为暂时没有 `nodes` 记录就被标记为 unresolved。

### 3.2 节点表

节点表使用 `target_key` 作为真实节点的内部主键，不再重复保存 `canonical_id`：

```sql
CREATE TABLE nodes (
    target_key    INTEGER PRIMARY KEY,
    kind          TEXT NOT NULL,
    name          TEXT NOT NULL,
    qual_name     TEXT NOT NULL DEFAULT '',
    file_path     TEXT NOT NULL,
    start_line    INTEGER NOT NULL DEFAULT 0,
    start_col     INTEGER NOT NULL DEFAULT 0,
    end_line      INTEGER NOT NULL DEFAULT 0,
    end_col       INTEGER NOT NULL DEFAULT 0,
    language      TEXT NOT NULL DEFAULT '',
    source        TEXT NOT NULL DEFAULT '',
    repo_prefix   TEXT NOT NULL DEFAULT '',
    pkg_name      TEXT NOT NULL DEFAULT '',
    workspace_id  TEXT NOT NULL DEFAULT '',
    project_id    TEXT NOT NULL DEFAULT '.',
    type_name     TEXT NOT NULL DEFAULT '',
    ecosys        TEXT NOT NULL DEFAULT '',
    arg_count     INTEGER,
    signature     TEXT,
    visibility    TEXT,
    doc           TEXT,
    meta          BLOB,
    FOREIGN KEY (target_key) REFERENCES graph_targets(target_key)
);
```

真实节点的 canonical ID 通过 `nodes.target_key JOIN graph_targets.target_key` 还原。只有 `graph_targets` 有记录、但 `nodes` 没有记录的端点，才是悬空或未解析端点。

### 3.3 边表

```sql
CREATE TABLE edges (
    id               INTEGER PRIMARY KEY,
    from_target_key  INTEGER NOT NULL,
    to_target_key    INTEGER NOT NULL,
    kind             TEXT NOT NULL,
    source           TEXT NOT NULL DEFAULT 'unknown',
    file_path        TEXT NOT NULL DEFAULT '',
    line             INTEGER NOT NULL DEFAULT 0,
    confidence       REAL NOT NULL DEFAULT 1.0,
    confidence_label TEXT NOT NULL DEFAULT '',
    origin           TEXT NOT NULL DEFAULT '',
    cross_repo       INTEGER NOT NULL DEFAULT 0,
    via              TEXT NOT NULL DEFAULT '',
    meta             BLOB,
    FOREIGN KEY (from_target_key) REFERENCES graph_targets(target_key),
    FOREIGN KEY (to_target_key) REFERENCES graph_targets(target_key)
);

CREATE UNIQUE INDEX edges_unique
ON edges(from_target_key, to_target_key, kind, file_path, line);

CREATE INDEX edges_by_from
ON edges(from_target_key, kind);

CREATE INDEX edges_by_to
ON edges(to_target_key, kind);

CREATE INDEX edges_by_kind
ON edges(kind);
```

所有边端点都能引用 `graph_targets`，因此不需要可空的 `to_node_key/to_target_key` 双字段，也不会因为 target 尚未成为真实节点而违反外键。

## 4. key 的分配与写入

### 4.1 单条边写入

parser 只产生：

```text
From = file.go::A
To   = UNRS::B
```

调用 `AddEdgeContext` 后，SQLite Store 在同一事务中执行：

```sql
INSERT INTO graph_targets(canonical_id, is_unresolved)
VALUES (?, ?)
ON CONFLICT(canonical_id) DO NOTHING;

SELECT target_key
FROM graph_targets
WHERE canonical_id = ?;
```

取得两个 key 后写入：

```sql
INSERT INTO edges(
    from_target_key, to_target_key, kind, source, file_path, line,
    confidence, confidence_label, origin, cross_repo, via, meta
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(from_target_key, to_target_key, kind, file_path, line)
DO NOTHING;
```

如果后续事务失败，`graph_targets` 和 `edges` 一起回滚。parser 和 resolver 不会看到这些内部 key。

### 4.2 节点写入

节点写入需要先确保端点字典存在，再写入真实节点：

```text
canonical_id
    ↓ ensureTargetKey
target_key
    ↓ upsert
nodes(target_key, ...)
```

节点 upsert 必须以 `target_key` 为冲突键，不得使用会删除并重插记录的 `INSERT OR REPLACE`：

```sql
INSERT INTO nodes(target_key, kind, name, ...)
VALUES (?, ?, ?, ...)
ON CONFLICT(target_key) DO UPDATE SET
    kind = excluded.kind,
    name = excluded.name,
    ...;
```

普通节点更新不得改变已有 `target_key`。删除真实节点后，若该端点仍被边引用，则保留 `graph_targets`；仅在没有节点、没有边引用时才允许清理字典记录。

### 4.3 批量写入

`AddBatchContext` 和 Shadow 写回不能对每条边执行两次独立查询。建议：

1. 收集本批次所有节点 ID、边 From/To ID；
2. 在事务中批量 upsert `graph_targets`；
3. 批量建立 `canonical_id → target_key` 临时映射；
4. 写入 nodes 和 edges；
5. 提交事务。

映射实现可按基准选择：

- 分批 Go map；
- SQLite 临时表；
- `INSERT ... RETURNING`；
- 事务内批量 join。

映射只允许存在于当前写入事务或当前调用栈中，禁止写入 resolver 的长期状态。

## 5. unresolved 与 resolver 语义

### 5.1 未解析边

未解析边仍保存原始 canonical ID：

```text
graph_targets:
    target_key=102
    canonical_id='UNRS::B'
    is_unresolved=1

edges:
    from_target_key=10
    to_target_key=102
```

`EdgesWithUnresolvedTarget` 改为通过 `graph_targets.is_unresolved = 1` 查询，不再依赖 `edges.to_id` 的字符串前缀范围扫描。

### 5.2 unresolved 转 resolved

resolver 仍然处理 string ID，并产生：

```text
旧 To = UNRS::B
新 To = file.go::B
```

Store 在一个原子操作中：

1. 获取旧边的 `from_target_key` 和旧 `to_target_key`；
2. 获取或创建 `file.go::B` 的 `target_key`；
3. 检查新逻辑边是否已存在；
4. 若不存在，插入新边；
5. 若已存在，按明确的 provenance 规则合并；
6. 删除旧 unresolved edge；
7. 清理无节点、无边引用的旧 target 字典记录。

不能全局把 `UNRS::B` 的字典记录改名为 `file.go::B`，因为同一个 unresolved ID 可能在不同上下文中解析到不同真实目标。

`resolve-and-merge` 必须覆盖：

- `origin`；
- `confidence`；
- `confidence_label`；
- `via`；
- `meta`；
- `cross_repo`；
- 边逻辑唯一键冲突。

对外返回的 Edge 仍然只包含 canonical string ID，不返回 `target_key`。

## 6. 查询与解码

### 6.1 节点查询

按 canonical ID 查询时，先通过 `graph_targets` 定位 key，再读取节点：

```sql
SELECT g.canonical_id, n.kind, n.name, ...
FROM graph_targets g
JOIN nodes n ON n.target_key = g.target_key
WHERE g.canonical_id = ?;
```

节点不存在时返回 nil，而不是把 `graph_targets` 行伪装成节点。

### 6.2 边查询

典型出边查询：

```sql
SELECT src.canonical_id,
       dst.canonical_id,
       e.kind, e.source, e.file_path, e.line,
       e.confidence, e.confidence_label, e.origin,
       e.cross_repo, e.via, e.meta
FROM edges e
JOIN graph_targets src ON src.target_key = e.from_target_key
JOIN graph_targets dst ON dst.target_key = e.to_target_key
WHERE e.from_target_key = ?;
```

公共 API 接收 string ID 时，必须批量将输入 ID 转换为 key。禁止每条边分别查询端点字典，避免 N+1。

### 6.3 unresolved 查询

```sql
SELECT ...
FROM edges e
JOIN graph_targets dst ON dst.target_key = e.to_target_key
WHERE dst.is_unresolved = 1;
```

返回 Edge 时仍还原为 `dst.canonical_id`。

### 6.4 FTS 搜索

FTS 的 `node_id` 必须继续保存 canonical string ID，不能保存 `target_key`。触发器和重建逻辑应从 `graph_targets` 读取 canonical ID，保证 `SearchSymbolsContext` 返回的 `SymbolHit.NodeID` 仍可直接传给 `GetNodeContext`。

## 7. 增量、删除与 Shadow

### 7.1 文件和仓库驱逐

驱逐时不能只删除 `nodes`：

1. 获取待驱逐节点的 `target_key` 集合；
2. 删除以这些 key 为起点或终点的边；
3. 删除相关 node sidecar；
4. 删除 `nodes` 记录；
5. 删除没有任何边、节点引用的 `graph_targets`。

普通悬空端点只要仍被其他边引用，就必须保留。

### 7.2 Shadow 写回

Shadow 仍使用 canonical string ID。SQLite 写回时：

1. 开启目标仓库事务并清理旧数据；
2. 分批 upsert 所有 `graph_targets`；
3. 写入 nodes；
4. 写入 edges；
5. 写入 sidecar 和索引状态；
6. 校验所有 edge 端点均存在于 `graph_targets`；
7. 原子提交。

即使边批次先于真实节点批次出现，也可以先创建 `graph_targets`，不会触发节点外键错误。任一批次失败都必须回滚整个 Shadow 事务。

### 7.3 长期状态

以下长期状态继续保存 canonical string ID：

- ref facts；
- 受影响文件闭包；
- resolver 候选列表；
- repo index state；
- MCP/CLI JSON；
- mgsast 接口和审计证据；
- 跨事务缓存和磁盘快照。

`target_key` 不得进入这些数据结构。

## 8. Sidecar 范围

第一阶段建议保持以下 sidecar 的 string ID 接口和存储格式不变：

- `ref_facts.from_id/to_id`；
- `constant_values.node_id`；
- `churn_enrichment.node_id`；
- `coverage_enrichment.node_id`；
- `release_enrichment.node_id`；
- `blame_enrichment.node_id`。

这样可以先验证 edges 主链收益，避免同时改变多个增量和审计协议。

后续若基准证明 sidecar 也值得改造，可将其 `node_id` 转为 `target_key`，但必须保留 string ID 的公共读写接口，并通过 `graph_targets` 完成编解码。

`import_bindings`、`file_mtimes`、`repo_index_state` 等不以节点身份为主键的表不需要改造。

## 9. Schema 重建

项目当前使用 `CREATE TABLE IF NOT EXISTS`，不能仅修改 DDL 就自动替换旧的 `nodes` 和 `edges` 表。新方案必须增加独立 graph schema version：

1. 打开数据库时检查 schema version；
2. 发现旧的 `nodes.id TEXT PRIMARY KEY WITHOUT ROWID` 时拒绝按新代码读取；
3. 按项目开发阶段策略重建整库，而不是执行不完整的在线迁移；
4. 同时重建 FTS、边索引、`graph_targets` 和所有受影响 sidecar；
5. 只读打开时验证新表、列、索引和版本。

不要求兼容旧数据库文件，但必须避免新代码误打开旧 schema。

## 10. 实施阶段

### 阶段 0：现状基线

统计至少两个真实规模数据库和一个压力 fixture：

- 节点、边、端点总数；
- distinct canonical endpoint 数量；
- unresolved endpoint 数量；
- source/target 悬空边数量；
- `nodes`、`edges`、各索引、WAL 和 FTS 占用；
- 节点查询、出边、入边、按 kind、文件驱逐、Shadow 写回耗时。

### 阶段 1：端点字典

- 新增 `graph_targets`；
- 实现 `canonical ID ↔ target_key` 编解码；
- 实现 unresolved 分类；
- 新建版本化 schema；
- 编写单元测试和数据库完整性检查。

### 阶段 2：nodes/edges 主链

- 改造节点 upsert 和节点查询；
- 改造 AddEdge/AddBatch；
- 改造出边、入边、全图、按 kind 查询；
- 改造边去重、属性更新、删除和驱逐；
- 实现 resolve-and-merge；
- 修正 FTS 触发器和重建逻辑。

### 阶段 3：增量与 Shadow

- 改造文件和仓库驱逐；
- 改造 Shadow 分批写回；
- 增加事务回滚和重复写入测试；
- 验证普通增量和全量重建结果一致。

### 阶段 4：Sidecar 评估

- 先保留 sidecar string ID；
- 根据实际 `dbstat` 和查询基准决定是否迁移；
- 每迁移一张表都单独验证公共接口和增量清理。

### 阶段 5：内存图评估

- 不自动复制 SQLite 的 `target_key` 到内存图；
- 使用独立的低内存基准评估整数邻接表；
- 只有 RSS 和吞吐均有明确收益时才改造内存图。

## 11. 测试计划

### 11.1 端点字典

- 同一 canonical ID 重复写入返回同一 `target_key`；
- 两个数据库的 `target_key` 可以不同；
- 事务回滚不留下端点字典记录；
- 真实节点、unresolved 目标和普通悬空 ID 均可建立映射；
- 节点删除后仍被边引用的 target 不被误删。

### 11.2 节点与边

- AddNode 后 canonical ID 查询结果不变；
- AddEdge 不要求 source/target 已有 nodes 记录；
- 重复边保持现有唯一性；
- 不同 line 的边仍可共存；
- Edge.From/Edge.To 对外完整还原为字符串；
- 所有边端点均存在于 `graph_targets`。

### 11.3 unresolved 与 resolver

- `UNRS::B` 和 `<repo>::UNRS::B` 均能被识别；
- unresolved 边能被完整查询；
- unresolved 转 resolved 后旧边消失、新边存在；
- resolved 目标边已存在时正确合并 provenance；
- 一个 unresolved ID 在不同上下文解析到不同目标时不会全局误改名。

### 11.4 增量与 Shadow

- 单文件修改、删除、重加；
- 仓库驱逐不影响其他仓库；
- 边先于真实节点批次写入时仍可提交；
- 任一 Shadow 批次失败后旧图完整保留；
- 重复 Shadow 写入结果幂等。

### 11.5 公共查询与搜索

- GetNode/GetNodesByIDs；
- GetOutEdges/GetInEdges；
- EdgesByKind/EdgesWithUnresolvedTarget；
- GraphQuery 调用路径和 Gap；
- resolver、ref facts 和候选结果；
- RepoStats、文件图和全图快照；
- SearchSymbols 返回的 NodeID 仍为 canonical string ID。

## 12. 性能与验收

验收阈值必须由阶段 0 基线确定。初始建议：

- 完整数据库体积明显下降；
- `edges` 表和边索引占用显著下降；
- 关键点查 P95 不退化超过 10%；
- resolver 全流程不退化超过 10%；
- Shadow 峰值 RSS 不高于基线；
- Shadow 写回时间不退化超过 15%；
- 节点、边、unresolved 结果和 resolver 结果完全一致；
- 普通测试、race test 和重复基准稳定通过。

不能只根据数据库文件大小判断收益，必须同时比较：

- `graph_targets` 自身及其唯一索引占用；
- nodes、edges 和各边索引占用；
- FTS 占用；
- WAL 峰值；
- 典型查询执行计划和 P95。

## 13. 风险与控制措施

| 风险 | 控制措施 |
|---|---|
| target_key 泄漏到外部 | 内部类型、接口审计、JSON 回归测试 |
| 普通悬空边被误判为 unresolved | 复用现有 unresolved 分类，仅按 canonical ID 语义标记 |
| resolver 重绑定产生唯一键冲突 | Store 内部实现 resolve-and-merge 事务 |
| 同一 unresolved ID 被错误全局改名 | 只重写具体边，不修改旧 target 的 canonical_id |
| graph_targets 字典膨胀 | 仅保留仍被节点或边引用的记录，定期清理无引用项 |
| 查询 JOIN 抵消整数索引收益 | 批量映射、覆盖索引、真实数据 P95 验收 |
| 旧数据库被新代码误打开 | 独立 schema version 和只读 schema 校验 |
| Shadow 写入端点不存在 | 先写 graph_targets，再写 nodes/edges，并保持单事务 |

## 14. 最终建议

不建议直接实施原“`nodes.node_key` + `unresolved_targets`”双模型，因为它要求边端点严格分类，无法自然兼容当前 GraphStore 的悬空边语义。

建议先实施本方案的窄化版本：

1. `graph_targets` 统一保存 canonical ID；
2. `nodes` 使用 `target_key` 作为真实节点主键；
3. `edges` 使用 `from_target_key/to_target_key`；
4. parser/resolver 公共模型保持不变；
5. sidecar 暂时继续使用 canonical string ID；
6. 完成真实数据库基准后，再决定是否继续迁移 sidecar 和内存图。

该方案仍然需要修改 SQLite 存储主链，但能同时满足空间优化、悬空边兼容、unresolved 语义保留和 parser/resolver 边界稳定四个条件，整体可行性高于原方案。
