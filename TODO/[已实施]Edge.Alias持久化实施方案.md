# Edge.Alias 持久化实施方案

状态：已实施

日期：2026-08-21

## 1. 背景

`Edge.Alias` 表示导入或再导出绑定中的本地名称、重命名名称或特殊导入别名，例如：

- Go 的 `_`、`.` 或显式包别名；
- JavaScript/TypeScript 的 named import、namespace import 别名；
- Python、Kotlin、PHP、Rust 的导入别名；
- `export { x as alias } from ...` 中的导出别名。

当前字段在 parser、resolver 和 CLI 输出中都有实际用途，但 SQLite `edges` 表没有对应列，导致：

1. 内存图中 Alias 存在，写入 SQLite 后丢失；
2. SQLite 重新读取后，导入绑定解析结果与内存后端不一致；
3. `Edge.Alias` 与 `MetaAlias`、`MetaImportBindings` 的职责边界不清晰；
4. 当前 `StableEdgeSignature` 包含 Alias，但 `EdgeKey` 和 SQLite 唯一键不包含 Alias，各层身份规则不一致。

## 2. 目标

### 2.1 目标

1. SQLite 完整保存和恢复 `Edge.Alias`。
2. Memory、SQLite、Batch、Reindex、Shadow、重新打开数据库后的行为一致。
3. 明确 `Edge.Alias` 是边级绑定事实，不迁移到 `Edge.Meta`。
4. 统一 Alias 的身份、去重和持久化规则。
5. 保证 resolver/import binding 在 SQLite 场景下不会因 Alias 丢失而降级。

### 2.2 非目标

- 不把 `Edge.Alias` 与 `MetaAlias` 合并。
- 不把 Alias 复制到多个 Meta 键作为兼容格式。
- 不保留旧 SQLite schema 的迁移或历史数据兼容逻辑；开发阶段数据库直接重建。
- 不改变各语言解析器对别名文本的识别规则。

## 3. 字段职责边界

| 数据位置                            | 权威内容                           | 是否替代 `Edge.Alias`      |
|---------------------------------|--------------------------------|------------------------|
| `Edge.Alias`                    | 单条导入/再导出边的绑定别名                 | 唯一权威字段                 |
| `Node.Meta[MetaAlias]`          | Import 节点、typedef 或合同对象的附加别名信息 | 否                      |
| `Edge.Meta[MetaImportBindings]` | 一条聚合导入边下的多个绑定映射                | 否                      |
| `Edge.Meta[MetaImportedName]`   | Alias 对应的原始导入名称                | 否                      |
| `ToNode.Alias`                  | 构造未解析目标 ID 时携带的临时输入            | 构造完成后由 `Edge.Alias` 保存 |

约束：

- 读取单条导入边的别名必须优先使用 `Edge.Alias`；
- 不从 `MetaAlias` 反向填充 `Edge.Alias`；
- `MetaImportBindings` 只表示聚合边的批量映射，不能替代单条绑定边的 Alias；
- Alias 保留源语言原始大小写和特殊值，不做小写化；空值使用空字符串表示“未重命名”。

## 4. 当前身份不一致问题

当前规则存在三套差异：

1. `StableEdgeSignature` 已经把 `Alias` 纳入 parser 去重签名；
2. `EdgeKey` 当前只包含 `From/To/Kind/FilePath/Line/ArgCount`；
3. SQLite `UNIQUE` 当前也只包含 `from_id/to_id/kind/file_path/line/arg_count`。

这会导致同一批输入在 parser 阶段被视为不同边，但进入 graphrelations 或 SQLite 后又可能被合并，最终只保留其中一个 Alias。

### 推荐身份策略

将 Alias 纳入导入关系的存储身份：

```text
EdgeImports / EdgeReExports:
From + To + Kind + SourceFile + Line + ArgCount + Alias
```

对于其他 EdgeKind，Alias 按规范应为空，不参与身份；如果发现非空值，应在规范化或校验阶段清理/报错，避免无意义地拆分普通关系。

### 不推荐的替代策略

保持 Alias 不参与身份，遇到冲突时选择非空或字典序较小的 Alias。该方案改动较小，但会丢失真实的多别名绑定信息，并继续保留
`StableEdgeSignature`、`EdgeKey` 与 SQLite 规则不一致的问题。

## 5. 实施范围

### 5.1 basetypes

1. 扩展 `EdgeKey` 增加规范化后的 Alias 维度。
2. 增加统一的 Alias 规范化/参与身份判断函数，例如：

   ```text
   CanonicalEdgeAlias(edge)
   ```

3. 让 `EdgeKeyOf`、`StableEdgeSignature` 使用同一套 Alias 规则。
4. 更新 `Edge` 和 `EdgeKey` 注释，明确：导入/再导出边的 Alias 属于存储身份。
5. 保持 `MetaAlias` 不参与 Edge 身份。

### 5.2 parser/graphrelations

1. `DeduplicatePersistedEdges` 使用包含 Alias 的 `EdgeKey`。
2. `DedupEdgesByLogicalIdentity` 对导入/再导出边同时比较 Alias，或直接排除这两类边，避免不同 Alias 被合并。
3. 同一 Alias 的重复边继续合并 Via、Origin、Confidence 等证据。
4. 不同 Alias 的边不得通过“优先非空”策略合并。
5. 增加以下测试：
    - 相同 Alias 合并为一条边；
    - 不同 Alias 保留为两条边；
    - 空 Alias 与特殊 Alias（`_`、`.`）不被错误归一；
    - parser 去重与持久化去重结果一致。

### 5.3 SQLite schema

在 `edges` 表增加：

```sql
alias TEXT NOT NULL DEFAULT ''
```

并将唯一约束调整为：

```sql
UNIQUE(from_id, to_id, kind, file_path, line, arg_count, alias)
```

需要同步修改：

- `lookupEdgeCols`；
- `edgeCols`；
- `scanEdge`；
- Insert/Upsert SQL；
- `stmtSelectEdgeOrigin`；
- `stmtUpdateEdgeOrigin`；
- `stmtUpdateEdgeAttrs`；
- `stmtDeleteEdgeByKey`；
- Reindex 和 Shadow 写入路径；
- 所有参数顺序和占位符数量。

数据库策略：不迁移旧库。schema contract/version 变更后，旧数据库直接要求删除并重建。

### 5.4 SQLite 写入和更新策略

#### 新增/批量写入

- Insert 时直接写入 `e.Alias`；
- Query/RETURNING 后验证或回写存储后的 Alias；
- 相同完整身份的重复写入保持幂等；
- 不同 Alias 产生不同存储行。

#### 普通属性更新

Alias 是身份维度，不能通过普通 `PersistEdgeAttributes` 原地修改。

如果 Alias 发生变化，必须使用：

```text
删除旧 EdgeKey → 按新 Alias 生成新 EdgeKey → 插入新边
```

这样可以避免索引桶、SQLite 唯一键和身份哈希不一致。

#### Via 冲突

同一完整 Alias 身份下，继续使用现有确定性 Via 冲突策略；Alias 不参与 Via 合并决策。

## 5.5 Node Alias 的边界与处理

当前 `Node.MetaAlias` 实际混用了两种不同语义：

| 场景                          | 当前值    | 实际含义   |
|-----------------------------|--------|--------|
| `import x as y`             | 字符串    | 导入绑定别名 |
| `type User = ...`、`typedef` | `true` | 类型别名标记 |

两种值共用同一个 Meta 键，导致类型不稳定，也容易把 Node 上的声明信息误认为 Edge 上的绑定信息。

### 导入别名

导入或重导出别名统一由 `Edge.Alias` 承担，Node 不再保存 Alias 镜像：

- 删除导入节点写入 `MetaAlias` 字符串的逻辑。
- 导入解析、绑定解析和展示统一读取 `Edge.Alias`。
- 导入 Node 仅保留 `MetaPath`、导入类型等声明信息。
- 如果一个导入节点对应多个绑定，展示层从关联边派生别名列表，不能使用单个 Node 字段覆盖。
- `Edge.Meta` 和 `Node.Meta` 均不得作为 `Edge.Alias` 的回退来源。

### 类型别名

类型别名不是导入绑定关系，不应写入 `Edge.Alias`。将现有布尔型 `MetaAlias` 重命名为独立键，例如：

```go
MetaTypeAlias = "type_alias"
```

各语言解析器使用 `MetaTypeAlias` 标记类型别名。当前该信息属于语言或语义扩展属性，暂时保留在
Node.Meta；如果未来成为跨语言核心查询维度，再单独增加明确的 `Node.IsTypeAlias` 字段，不重新使用通用 `MetaAlias`。

### 其他 Alias

TypeScript 路径别名、包依赖别名和 HTTP 客户端别名属于解析上下文或配置数据，继续由各自的上下文结构承载，不写入
Node.MetaAlias，也不映射到 Edge.Alias。

### Node Alias 迁移要求

本项目开发阶段不考虑历史数据，数据库直接重建，因此不增加旧 `MetaAlias` 字符串的回退读取或兼容迁移逻辑。需要同步更新：

- 所有导入节点解析器及其测试；
- TypeScript、Go、C/C++ 类型别名标记读取逻辑；
- `MetaAlias` 常量及其生产引用；
- 导入节点输出和查询测试，使其从 Edge.Alias 获取绑定别名。

## 6. 各模块调整

### parser

- 保持各语言解析器写入 `Edge.Alias` 的行为；
- 不额外写入 `MetaAlias` 作为 Edge.Alias 备份；
- 保持 Alias 大小写和特殊别名值；
- 补充 Go、JavaScript、Python、Kotlin、PHP、Rust 的跨后端测试。

### codeindex

- resolver/import binding 继续读取 `Edge.Alias`；
- memory graph 的 hash、桶索引和 Reindex 使用新的 EdgeKey；
- SQLite 与 memory 的 EdgeKey 规则保持一致；
- CLI 输出继续读取持久化后的 `e.Alias`；
- 聚合导入边仍可使用 `MetaImportBindings`，但不能覆盖单条边 Alias。

### mgsast

- SQLite reader 映射 `alias` 到 `GraphEdge.Via` 之外的专用 Alias 字段或对应 DTO；
- 路径、审计和 Web UI 需要展示导入别名时，读取该字段；
- 不从 `MetaAlias` 猜测边别名；
- 增加 SQLite 读取后的 Alias 保真测试。

## 7. 测试方案

### 7.1 basetypes/graphrelations

- `EdgeKeyOf` 对导入/再导出边区分不同 Alias；
- 非导入边的 Alias 不造成无意义身份分裂；
- `StableEdgeSignature` 与 `EdgeKeyOf` 的 Alias 规则一致；
- 同 Alias 合并、异 Alias 保留；
- Reindex 修改 Alias 后旧键消失、新键存在。

### 7.2 SQLite

- 单条 AddEdge 写入并读取 Alias；
- AddBatch 保留多个不同 Alias；
- Reindex、ReindexEdges、Shadow 保留 Alias；
- 关闭并重新打开数据库后 Alias 不丢失；
- `PersistEdgeAttributes` 不允许绕过身份修改 Alias；
- 相同完整 key 幂等，不同 Alias 不冲突；
- schema 中存在 `alias` 列且唯一约束包含 Alias。

### 7.3 resolver/import binding

- Alias 经 SQLite round-trip 后仍能生成正确的 `local_name`；
- Go 特殊别名 `_`、`.` 保留；
- JS/TS named import 别名保留；
- Python/Kotlin/PHP/Rust 导入别名保留；
- Alias 丢失不会导致 resolver 回退到错误的默认包名。

### 7.4 存储后端一致性

对同一组节点和边分别使用 memory、SQLite：

- 输出边数量一致；
- `From/To/Kind/SourceFile/Line/ArgCount/Alias` 一致；
- 通过查询、反向查询和批量读取获得的 Alias 一致；
- Reindex 后两种后端结果一致。

## 8. 风险与控制

### 风险一：Alias 加入身份后边数量增加

这是预期行为，表示原先被错误合并的不同绑定被恢复。通过导入/再导出限定范围，避免普通边因脏数据 Alias 被拆分。

### 风险二：同一导入存在空 Alias 与非空 Alias

不静默选择其中一个。先通过解析器规范化明确语义；无法判断时保留两条并记录冲突测试，避免静默丢失绑定信息。

### 风险三：旧数据库无法打开

符合当前开发策略。提升 schema contract/version，并在打开时明确提示重建数据库。

### 风险四：MetaAlias 被误当成 Edge.Alias

所有读取路径明确区分：单条边读取 `Edge.Alias`，聚合映射读取 `MetaImportBindings`，节点或合同对象才读取 `MetaAlias`。

## 9. 实施顺序

```text
明确 Alias 语义和身份规则
        ↓
统一 EdgeKey / StableEdgeSignature
        ↓
更新 graphrelations 和 memory graph
        ↓
新增 SQLite alias 列与唯一键
        ↓
同步所有 SQL、扫描、更新、Reindex、Shadow 路径
        ↓
补齐多语言和 resolver round-trip 测试
        ↓
重建数据库并执行全量验证
```

## 10. 验收标准

1. SQLite 写入、读取、重开数据库后 `Edge.Alias` 完整一致。
2. `EdgeKey`、`StableEdgeSignature`、memory graph、SQLite 唯一键的 Alias 规则一致。
3. 不同导入 Alias 不再被错误合并。
4. `MetaAlias` 和 `MetaImportBindings` 不承担 `Edge.Alias` 的持久化职责。
5. `PersistEdgeAttributes` 不允许绕过 EdgeKey 修改 Alias。
6. Memory 与 SQLite 的导入绑定查询结果一致。
7. 无旧格式兼容代码，无历史数据库迁移逻辑。
8. Parser、Codeindex、Mgsast 相关测试通过。
