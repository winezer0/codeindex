# codeindex 整数内部节点索引实施方案

## 1. 背景与结论

当前图模型使用 parser 生成的 canonical Node ID 作为节点主键，并在边表、边唯一索引、出边索引、入边索引及多个 sidecar 中重复保存长文本。边数量通常显著多于节点数量，因此长 ID 的重复存储是 SQLite 体积和索引页增长的重要来源。内存图也以字符串作为邻接表和索引键，存在额外的字符串头、哈希和映射开销。

本方案引入 codeindex 存储内部的整数 `NodeKey`，但不改变 parser、resolver、GraphStore 公共接口及外部查询协议使用的 canonical string ID：

```text
parser / resolver / query / MCP: canonical Node ID string
                         ↓ storage adapter
codeindex SQLite / optimized memory indexes: NodeKey uint64/int64
```

核心结论：

1. canonical ID 是跨事务、跨快照、跨数据库的稳定语义身份，必须保留。
2. `NodeKey` 是单个存储实例内的实现细节，不保证重建后数值不变。
3. 不把 hash 直接作为唯一节点主键，不向 parser 的 Node/Edge 增加持久化整数 ID。
4. 不新增稳定 Edge ID。边的逻辑身份继续是 `(from, to, kind, file_path, line)`。
5. 第一阶段只优化 SQLite；是否改造内存图必须由独立基准证明收益。

## 2. 目标与非目标

### 2.1 目标

- 减少 `edges` 表和边索引中重复长文本 ID 的占用。
- 保持节点、边、resolver、增量索引和 Shadow 原子替换语义不变。
- 保持所有公共接口继续接收和返回 canonical string ID。
- 保持未解析目标的完整信息和查询可读性。
- 建立可重复的数据库体积、查询性能及峰值内存基线。

### 2.2 非目标

- 不改变 parser 的 unified ID 编码规则。
- 不以截断 hash 替换 canonical ID。
- 不兼容或迁移旧 schema；项目处于开发阶段，直接提升 schema 版本并重建索引库。
- 不删除低可信边、推测边、sidecar 或现有查询索引。
- 不将数据库自增整数暴露给 MCP、CLI、mgsast 或缓存文件。

## 3. 身份模型与不变量

定义存储内部类型：

```go
type NodeKey int64
```

必须满足以下不变量：

1. 同一数据库内，任意 canonical ID 至多对应一个 `NodeKey`。
2. 节点普通更新不得改变已有 `NodeKey`。
3. 删除后重新创建、全库重建或不同数据库之间，`NodeKey` 可以不同。
4. 所有跨事务长期状态使用 canonical ID 或作用域稳定业务键，禁止保存 `NodeKey`。
5. 对外返回 Edge 时，存储层必须把 `from_key`、`to_key` 还原为 canonical ID。
6. Resolver 只处理 canonical ID；整数转换集中在具体存储实现内部。
7. 未解析目标也必须拥有可逆的 canonical ID，不能只保存不可解释的 hash。

## 4. SQLite 数据模型

### 4.1 节点表

建议 schema：

```sql
CREATE TABLE nodes (
    node_key      INTEGER PRIMARY KEY,
    canonical_id  TEXT NOT NULL UNIQUE,
    kind          TEXT NOT NULL,
    name          TEXT NOT NULL,
    -- existing node columns remain unchanged
    meta          BLOB
);
```

`INTEGER PRIMARY KEY` 直接复用 SQLite rowid，避免当前 `TEXT PRIMARY KEY ... WITHOUT ROWID` 的长主键传播。`canonical_id` 保留唯一索引，用于增量定位、公共查询和碰撞无关的精确身份确认。

节点 upsert 必须保持整数键稳定：

```sql
INSERT INTO nodes(canonical_id, ...)
VALUES (?, ...)
ON CONFLICT(canonical_id) DO UPDATE SET
    kind = excluded.kind,
    name = excluded.name,
    ...;
```

禁止使用会删除后重插记录的 `INSERT OR REPLACE`，否则可能重新分配 `node_key`，并破坏外键引用。

### 4.2 未解析目标表

未解析 `ToNode` 不一定对应真实 `nodes` 记录。为避免制造伪节点，使用独立字典：

```sql
CREATE TABLE unresolved_targets (
    target_key    INTEGER PRIMARY KEY,
    canonical_id  TEXT NOT NULL UNIQUE
);
```

边目标采用带类型的引用：

```sql
CREATE TABLE edges (
    id               INTEGER PRIMARY KEY,
    from_key         INTEGER NOT NULL,
    to_node_key      INTEGER,
    to_target_key    INTEGER,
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
    CHECK ((to_node_key IS NULL) <> (to_target_key IS NULL)),
    FOREIGN KEY (from_key) REFERENCES nodes(node_key),
    FOREIGN KEY (to_node_key) REFERENCES nodes(node_key),
    FOREIGN KEY (to_target_key) REFERENCES unresolved_targets(target_key)
);
```

该设计保持“已解析节点”和“未解析描述”语义分离。若基准证明双可空列和索引复杂度不可接受，备选方案是统一 `graph_targets(target_key, canonical_id, resolved, node_key)`；不得直接把未解析目标插入 `nodes` 并伪装成真实节点。

### 4.3 边唯一性和索引

SQLite 不适合直接用包含可空列的普通 UNIQUE 表达两类目标，因为多个 NULL 不冲突。应建立两个部分唯一索引：

```sql
CREATE UNIQUE INDEX edges_unique_resolved
ON edges(from_key, to_node_key, kind, file_path, line)
WHERE to_node_key IS NOT NULL;

CREATE UNIQUE INDEX edges_unique_unresolved
ON edges(from_key, to_target_key, kind, file_path, line)
WHERE to_target_key IS NOT NULL;

CREATE INDEX edges_by_from ON edges(from_key, kind);
CREATE INDEX edges_by_to_node ON edges(to_node_key, kind)
WHERE to_node_key IS NOT NULL;
CREATE INDEX edges_by_to_target ON edges(to_target_key, kind)
WHERE to_target_key IS NOT NULL;
CREATE INDEX edges_by_kind ON edges(kind);
```

是否保留独立未解析入边索引应通过查询调用点和 `dbstat` 决定；初始实现先保留功能等价索引。

### 4.4 Sidecar 改造范围

按用途区分：

- 仅在同库内部关联节点的表改用 `node_key`，例如 constant、churn、coverage、release、blame、clone sidecar。
- 需要表达 unresolved target 的 `ref_facts` 应采用与 edges 相同的 resolved/unresolved 目标模型，或暂时保留 canonical target ID，分阶段改造。
- `repo_index_state`、文件账本、import binding 等不以节点身份为核心的表保持不变。
- 任何可能被导出、缓存或跨数据库搬运的数据必须继续保存 canonical ID。

Sidecar 不应与 edges 同时一次性重写。先完成 nodes/edges 主链，再逐表基准和迁移，以便定位回归。

## 5. Resolver 更新语义

### 5.1 未解析边写入

输入：

```text
From = NODE::...create...
To   = UNRS::...save...
```

存储步骤必须在同一事务内完成：

1. 通过 `nodes.canonical_id` 获取 `from_key`。
2. upsert `unresolved_targets.canonical_id`，获取 `target_key`。
3. 写入 `(from_key, NULL, target_key, ...)`。

### 5.2 解析成功后的边更新

Resolver 仍产生字符串形式的新 Edge 或重索引结果，不直接提交整数。存储层执行：

1. 通过目标 canonical ID 获取或确认 `to_node_key`。
2. 检查目标 resolved edge 是否已经存在。
3. 若不存在，插入 resolved edge 并复制/合并 provenance。
4. 若已存在，按照现有 provenance 优先级合并属性。
5. 删除旧 unresolved edge。
6. 若 `unresolved_targets` 已无引用，允许事务内或后台清理。

不推荐直接执行 `UPDATE edges SET to_node_key=?, to_target_key=NULL`，因为它可能触发唯一键冲突，且无法正确合并已存在边的 origin、confidence、via 和 meta。应提供存储内部的“resolve-and-merge”原子操作，或者继续沿用 resolver 的删除旧边、添加新边语义，由 Store 在事务内完成。

### 5.3 Resolver 边界

以下接口继续使用 `*basetypes.Node`、`*basetypes.Edge` 和 string ID：

- AddNode / AddEdge
- GetNodesByIDs
- GetOutEdgesByNodeIDs / GetInEdgesByNodeIDs
- EdgesWithUnresolvedTarget
- resolver 与 graphquery 使用的全部 GraphStore 端口

具体 SQLite Store 负责批量编码和解码。禁止为减少一次查表而让 resolver 缓存 `NodeKey`。

## 6. 增量索引与删除

### 6.1 普通节点更新

以 canonical ID 执行 UPSERT，因此节点属性变化但身份不变时保留原 `node_key`。增量索引无需知道整数值。

### 6.2 节点语义身份变化

当文件位置、kind 或作用域变化导致 canonical ID 改变时，行为与当前系统一致：旧节点被驱逐，新节点获得新身份。其整数是否变化不构成额外语义变化。

### 6.3 文件和仓库驱逐

驱逐顺序必须在事务内明确执行，或启用经过测试的外键级联：

1. 查出目标文件/仓库的 `node_key` 集合。
2. 删除以这些 key 为起点或已解析终点的边。
3. 删除相关 sidecar。
4. 删除节点。
5. 清理无引用 unresolved target。

不允许仅通过 canonical ID 字符串前缀推断整数范围。

### 6.4 长期增量状态

以下位置必须审计，确保不持久化 `NodeKey`：

- ref facts 和候选列表；
- 受影响文件闭包与重解析队列；
- repo index state；
- MCP/CLI JSON；
- mgsast 接口和审计证据；
- 任何跨事务缓存或磁盘快照。

## 7. Shadow 图与原子替换

Shadow 内存图继续使用 canonical ID，不复制任何 Shadow 内部整数到 SQLite。写回流程：

1. `BeginShadowLoadForRepoContext` 开启目标 SQLite 事务并清理目标仓库旧数据。
2. 分批 upsert Shadow nodes，使用 `RETURNING node_key, canonical_id` 或批量回查建立当前事务映射。
3. 将 Shadow edges 的 `From`、resolved `To` 批量转换成 SQLite `NodeKey`。
4. 将 unresolved `To` 批量写入目标字典并转换成 `target_key`。
5. 写入边和 sidecar。
6. 校验所有 resolved edge 端点可映射、数量与唯一性符合预期。
7. `FinishShadowLoadContext` 原子提交；任一步失败则完整回滚。

映射必须分批或使用事务内临时表，避免全量 `map[string]NodeKey` 抵消内存收益。候选实现应基准比较：

- Go 分批 map；
- SQLite 临时映射表；
- prepared statement 单条查找；
- 批量 INSERT ... RETURNING。

## 8. 查询与解码

### 8.1 点查和邻接查询

公共 API 接收 canonical IDs 时：

1. 一条批量 SQL 将输入 ID 转成 keys。
2. 使用整数索引读取 nodes/edges。
3. JOIN nodes 或 unresolved_targets 还原 Edge.From/To。

禁止每条边分别查询两次节点表，避免 N+1 查询。典型查询应在一条 SQL 中 JOIN：

```sql
SELECT src.canonical_id,
       COALESCE(dst.canonical_id, unresolved.canonical_id),
       e.kind, e.file_path, e.line
FROM edges e
JOIN nodes src ON src.node_key = e.from_key
LEFT JOIN nodes dst ON dst.node_key = e.to_node_key
LEFT JOIN unresolved_targets unresolved
       ON unresolved.target_key = e.to_target_key
WHERE e.from_key IN (...);
```

### 8.2 全图遍历

全图遍历可在查询内部使用整数 keys，最终构造 `basetypes.Edge` 时再解码 canonical ID。路径结果、Gap 证据和 NodeSnapshot 不得返回整数 key。

## 9. 内存图后续优化

SQLite 改造稳定后，再独立评估内存图。可选结构：

```go
type NodeKey uint64

nodes    map[NodeKey]*basetypes.Node
idToKey  map[string]NodeKey
outEdges map[NodeKey][]*internalEdge
inEdges  map[NodeKey][]*internalEdge
```

`internalEdge` 使用整数端点，但公共读取时还原为 `basetypes.Edge`。需要特别评估：

- 当前 out/in 邻接表共享 `*basetypes.Edge` 的特性是否保留；
- 转换产生的对象分配是否抵消内存收益；
- resolver 对 Edge 指针原地修改及现有 edge hash 索引如何适配；
- unresolved target 字典和字符串驻留策略；
- `byFile`、`byName`、`byQual`、`byRepo` 是否改存 NodeKey，避免重复节点指针切片。

不采用 64 位 hash 直接替代 canonical ID。内存 `NodeKey` 可使用单实例顺序分配；若使用 hash 加速，必须保留 canonical ID 并做完整相等校验。

## 10. 实施阶段

### 阶段 0：建立基线

记录至少两个真实规模仓库及一个压力 fixture：

- 节点数、边数、resolved/unresolved 边数；
- canonical ID 平均值、P50、P95、最大长度；
- 主库、WAL、nodes、edges 和各索引的 `dbstat` 占用；
- 冷启动索引时间、Shadow 写回时间、峰值 RSS；
- 出边、入边、按 kind、文件驱逐、仓库驱逐和全图 resolver 查询耗时。

### 阶段 1：存储内部身份组件

- 新增 SQLite 内部 `NodeKey` 类型和批量 ID/key 编解码器。
- 明确 resolved/unresolved target 模型。
- 编写 schema 和 SQL 单元测试。
- 公共 GraphStore 接口保持不变。

### 阶段 2：nodes 与 edges 主链

- 重写节点 upsert，保证冲突更新不改变 key。
- 重写边插入、去重、删除、属性更新和邻接查询。
- 实现 resolved/unresolved 两类唯一约束。
- 实现 resolver resolve-and-merge 事务语义。

### 阶段 3：增量与 Shadow

- 改造文件/仓库驱逐。
- 改造 Shadow 分批写回和回滚。
- 验证数据库重建后 key 改变不影响增量行为。
- 增加中断、回滚和重复写入测试。

### 阶段 4：Sidecar

- 按占用从高到低逐个转换内部节点引用。
- 每转换一张表都记录数据库收益和查询回归。
- ref facts 单独设计，避免破坏 unresolved 语义和受影响文件查询。

### 阶段 5：内存图评估

- 使用现有 low-memory benchmark 加入整数邻接原型。
- 只有峰值 RSS 和吞吐均达到约定阈值时才合入。
- 若收益主要来自 SQLite，则保留内存图字符串模型，避免扩大复杂度。

## 11. 测试计划

### 11.1 身份与节点测试

- 重复 AddNode 保持同一 `node_key`。
- 更新 Meta、名称等非身份字段不改变 key。
- 删除后重新创建允许获得不同 key，但 canonical 查询结果一致。
- 两个数据库对同一 canonical ID 分配不同 key，公共结果仍一致。

### 11.2 边与 resolver 测试

- resolved 和 unresolved 边分别正确去重。
- unresolved 转 resolved 后旧边消失、新边存在。
- resolved 目标边已存在时正确合并 provenance，不触发唯一约束错误。
- Edge.From/To 对外完整还原，逐字符串比较。
- origin、confidence、via、meta、cross_repo 等属性更新不改变边身份。

### 11.3 增量与驱逐测试

- 单文件修改、删除、重加。
- canonical ID 改变后的旧节点和旧边清理。
- 仓库级驱逐不影响其他 repo/workspace/project。
- sidecar 不残留悬挂整数引用。
- 长期增量状态不包含 `NodeKey`。

### 11.4 Shadow 与事务测试

- 多批次节点和边写入。
- 边先于其端点批次出现时由 staging 正确处理或明确拒绝。
- 任一批次失败后旧仓库图完整保留。
- 完成提交后节点、边、sidecar 和索引状态原子可见。
- 重复 Shadow 写入结果幂等。

### 11.5 查询一致性测试

对改造前后结果进行完整序列化比较：

- GetNode/GetNodesByIDs；
- GetOutEdges/GetInEdges；
- EdgesByKind/EdgesWithUnresolvedTarget；
- GraphQuery 调用路径和 Gap；
- resolver 结果、ref facts 和候选；
- RepoStats、文件图和全图快照。

## 12. 性能与验收标准

在实施前确定硬阈值，建议初始门槛：

- 完整数据库主库体积至少下降 30%；
- edges 表加唯一、from、to 索引合计体积至少下降 40%；
- 关键点查 P95 不退化超过 10%；
- resolver 全流程耗时不退化超过 10%；
- Shadow 峰值 RSS 不高于基线，写回时间不退化超过 15%；
- 节点数、逻辑边集合和 resolver 结果与基线完全一致；
- 所有增量、删除、跨仓库和原子回滚测试通过；
- 普通全量测试、相关 race test 和基准重复运行结果稳定。

阈值应由阶段 0 数据确认后写入最终验收记录，不能仅凭数据库文件大小决定是否合入。

## 13. 风险与控制措施

| 风险 | 控制措施 |
|---|---|
| `INSERT OR REPLACE` 改变整数键 | 使用 `ON CONFLICT DO UPDATE` 并增加 key 稳定性测试 |
| Resolver 更新触发边唯一冲突 | 使用 resolve-and-merge 事务，不直接盲目 UPDATE 目标 |
| 未解析目标被错误当成真实节点 | 使用独立 target 字典和显式 CHECK 约束 |
| 查询出现 N+1 解码 | 批量映射或 JOIN 一次性还原 canonical ID |
| Shadow 映射占用过多内存 | 分批 map 或事务内临时表，并进行峰值 RSS 基准 |
| `NodeKey` 泄漏到外部或长期缓存 | 类型限制、接口审计、JSON/API 回归测试 |
| Sidecar 悬挂引用 | 外键、事务删除顺序及完整性检查 |
| SQLite JOIN 抵消整数索引收益 | 对真实查询执行计划和 P95 基准验收 |

## 14. 最终建议

先实施 SQLite 的“canonical ID + 内部整数 NodeKey”双身份模型，不修改 parser 和 resolver 公共模型。第一版必须完整支持 unresolved target、增量驱逐、resolver 边合并和 Shadow 原子替换，不能只替换表字段类型。完成真实数据库基准后，再决定 sidecar 和内存图的进一步整数化范围。
