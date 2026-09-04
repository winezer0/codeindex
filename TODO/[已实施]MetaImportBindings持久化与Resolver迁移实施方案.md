# MetaImportBindings 持久化与 Resolver 迁移实施方案

状态：方案已确定，待实施  
日期：2026-08-21

## 1. 目标

将解析阶段产生的多导入绑定信息稳定地展开为 `ImportBinding` 记录并持久化，使 Resolver 可以按文件、本地名称和导入路径查询，同时明确
`Edge.Alias`、`MetaImportBindings` 和 `import_bindings` 的职责边界。

开发阶段不考虑历史数据库兼容，数据库直接重建，不保留旧格式迁移和回退逻辑。

## 2. 当前状态

`MetaImportBindings` 已在生产路径中实际使用：

- TypeScript、JavaScript、Python 解析器写入 `MetaImportBindings`；
- `codeindex/indexer/import_bindings.go` 将其展开为 `graph_store.ImportBinding`；
- `codeindex/graph/graph_sqlite/store_import_bindings.go` 写入 SQLite 的 `import_bindings` 表；
- `codeindex/resolver/lookup_indexes.go` 直接读取 `MetaImportBindings`；
- `codeindex/resolver/import_bindings.go` 和 Seed Resolver 查询持久化后的绑定记录。

当前主要问题：

1. `Edge.Alias` 与 `MetaImportBindings` 可能同时表达同一导入语句中的不同绑定，缺少统一合并规则。
2. 同一导入语句包含多个绑定时，记录可能共享相同的 `StartLine` 和 `StartCol`，与现有主键冲突。
3. `bindingKey` 未包含完整源位置，可能错误合并不同位置的重复导入。
4. 图边写入和导入绑定写入不是同一原子操作，可能出现边已写入但绑定缺失。
5. Resolver 仍同时依赖 Edge Meta 和 `import_bindings`，暂时不能直接删除 `MetaImportBindings`。

## 3. 数据职责

| 数据                           | 职责                     | 权威性         |
|------------------------------|------------------------|-------------|
| `Edge.Alias`                 | 单条导入或重导出边的本地绑定别名       | 单条边唯一权威     |
| `MetaImportBindings`         | 一条导入语句中多个本地名到原始名称的聚合映射 | 解析阶段中间数据    |
| `ImportBinding.LocalName`    | Resolver 查询使用的最终本地名称   | 持久化查询投影     |
| `ImportBinding.ImportedName` | 原始导入符号名称               | 持久化查询投影     |
| `ImportBinding.ImportPath`   | 原始模块或包路径               | 持久化查询投影     |
| `Node.MetaAlias`             | 不再保存导入别名               | 删除导入别名用途    |
| `MetaTypeAlias`              | 类型别名标记                 | Node 语言扩展信息 |

`ImportBinding` 是由解析事实派生的 Resolver 投影，不能反向覆盖 `Edge.Alias`。

## 4. 规范化持久化规则

### 4.1 多绑定展开

`MetaImportBindings` 的结构为：

```text
MetaImportBindings[localName] = importedName
```

每个映射项生成一条记录：

```go
ImportBinding{
    ImportPath:   importPath,
    LocalName:    localName,
    ImportedName: importedName,
}
```

原始 Map 不作为 JSON 列写入 `import_bindings`。

### 4.2 Edge.Alias 与聚合绑定合并

`Edge.Alias` 和 `MetaImportBindings` 不是互斥输入。一个导入语句可以同时包含默认导入和多个 named import。

处理顺序：

1. 从 `MetaImportBindings` 展开所有映射项。
2. 从单条导入边生成 `Edge.Alias` 对应的绑定。
3. 按完整绑定身份去重。
4. 检测同名冲突。

冲突规则：

| 情况                                                | 处理          |
|---------------------------------------------------|-------------|
| 相同 `LocalName` 指向相同 `ImportedName` 和 `ImportPath` | 判定为重复，仅保留一条 |
| 相同 `LocalName` 指向不同 `ImportedName`                | 报绑定冲突       |
| 相同 `LocalName` 指向不同 `ImportPath`                  | 报绑定冲突       |
| 不同 `LocalName`                                    | 分别持久化       |
| Map key 或 value 为空                                | 报解析数据错误     |

不得采用“Map 多项且 `Edge.Alias` 非空即冲突”的简单判断。

### 4.3 默认本地名称

当不存在显式 Alias 和聚合绑定时，按语言规则推导 `LocalName`：

1. 优先使用原始导入名称；
2. 原始名称为空时使用导入路径末段；
3. Go 的 `_` 和 `.` 必须作为显式别名保留，不参与默认名称推导。

## 5. ImportBinding 结构调整

保留现有核心字段，不新增与 `Edge.Alias` 重复的 `Alias string`。

新增：

```go
BindingOrdinal int
```

用途：

- 区分同一导入语句、同一行列上的多个绑定；
- 保留真实 `StartCol`，不使用伪造列号解决主键冲突；
- 为 Map 展开结果提供确定性顺序。

不新增 `TargetNodeID`：目标节点属于解析或 Resolver 结果，可能在后续阶段被重写；聚合导入边的 `To`
也不一定是具体符号节点。将其写入语法绑定表会引入陈旧引用。

## 6. SQLite 调整

### 6.1 Schema

向 `import_bindings` 增加：

```sql
binding_ordinal INTEGER NOT NULL DEFAULT 0
```

主键调整为：

```sql
PRIMARY KEY (
    scope_id,
    project_id,
    file_path,
    start_line,
    start_col,
    binding_ordinal
)
```

同步更新：

- schema contract；
- `importBindingColumns`；
- Insert、Upsert、Scan；
- Memory Graph 的排序和身份规则；
- Shadow、Drain、Replace、Delete 路径；
- 所有构造 `ImportBinding` 的代码。

### 6.2 索引

保留按本地名称和导入路径查询的索引，并增加适合文件级顺序读取的索引：

```sql
CREATE INDEX import_bindings_by_file
ON import_bindings(
    scope_id,
    project_id,
    file_path,
    start_line,
    start_col,
    binding_ordinal
);
```

### 6.3 数据库策略

不迁移旧数据库。Schema contract/version 变更后直接要求重建数据库。

## 7. 去重和顺序规则

Map 遍历前必须按 `LocalName` 排序，确保 `BindingOrdinal` 稳定。

完整绑定身份至少包括：

```text
ScopeID
ProjectID
FilePath
ImportPath
LocalName
ImportedName
StartLine
StartCol
BindingOrdinal
```

修改 `bindingKey`，不得只使用：

```text
ImportPath + LocalName + ImportedName
```

否则不同位置的合法重复导入会被提前合并。

## 8. 写入一致性

当前流程是：

```text
AddBatch
  → ReplaceImportBindingsInScopeContext
```

短期要求：

- 绑定持久化失败时，将当前文件标记为索引失败；
- 不增加 `FileCount` 成功计数；
- 错误信息包含文件、Scope 和绑定阶段；
- 增量索引不能继续使用旧绑定记录。

长期应提供文件级原子写入接口，使节点、边和绑定在同一事务中提交或回滚。Memory 和 SQLite 后端必须保持相同行为。

## 9. Resolver 迁移

### 第一阶段：双路径校验

- 保留 `resolver/lookup_indexes.go` 对 `MetaImportBindings` 的读取；
- Resolver 路径重写继续使用 `import_bindings`；
- 增加测试，对比 Edge Meta 路径和数据库路径生成的绑定集合；
- 不允许两个路径产生不同的 `LocalName → ImportedName/ImportPath` 结果。

### 第二阶段：结构化解析事实

在 `basetypes.ExtractionResult` 中引入专用的结构化导入绑定事实，例如：

```go
type ImportBindingFact struct {
    ImportPath   string
    LocalName    string
    ImportedName string
    StartLine    int
    StartCol     int
    Ordinal      int
}
```

解析器可以先从现有 Edge 信息构建该结果，Indexer 再转换为 `graph_store.ImportBinding`。Parser 包不能直接依赖 `graph_store`。

### 第三阶段：移除持久化 Meta

只有满足以下条件后才能删除 `MetaImportBindings`：

1. 所有语言均能生成结构化绑定事实；
2. Resolver 不再读取 Edge Meta 中的绑定 Map；
3. Memory 和 SQLite Resolver 输出一致；
4. 多绑定、默认导入、命名导入、别名导入测试全部通过。

完成后：

- 删除解析器向 Edge.Meta 写入 `MetaImportBindings` 的逻辑；
- 删除 Resolver 的 Map 反序列化兼容代码；
- 删除 `MetaImportBindings` 常量；
- 不保留旧 Meta 回退。

## 10. 实施顺序

```text
统一绑定合并与冲突规则
  → 增加 BindingOrdinal
  → 修改 SQLite Schema、SQL 和索引
  → 修复 bindingKey 和确定性排序
  → 修复绑定写入失败语义
  → 补齐 Memory/SQLite/Resolver 测试
  → 引入 ImportBindingFact
  → Resolver 切换到结构化绑定
  → 删除 MetaImportBindings 持久化和旧读取
  → 重建数据库并全量验证
```

## 11. 测试方案

### Parser 和 Indexer

- 单一默认导入；
- 单一显式别名；
- 默认导入与多个 named import 同时存在；
- 同一语句多个绑定共享行列位置；
- Map 与 `Edge.Alias` 重复时正确去重；
- 同一 `LocalName` 指向不同目标时报冲突；
- 空 key/value 被拒绝；
- Map 顺序变化不影响持久化结果。

### SQLite

- 多绑定写入无主键冲突；
- 关闭并重新打开数据库后绑定完整；
- Replace 删除当前文件旧绑定；
- Upsert 保持用户配置优先级；
- Shadow 和增量索引保留 `BindingOrdinal`；
- 查询计划使用本地名称、路径和文件索引。

### Resolver

- `LocalName` 正确映射到 `ImportPath` 和 `ImportedName`；
- TypeScript、JavaScript、Python 多绑定解析正确；
- Go 默认包名、显式别名、`_` 和 `.` 正确；
- Memory 和 SQLite 结果一致；
- 移除 Meta 读取后解析结果不降级。

## 12. 验收标准

1. `MetaImportBindings` 和 `Edge.Alias` 可以组合生成完整且无重复的绑定集合。
2. 同一导入语句的多个绑定可稳定写入 SQLite。
3. `bindingKey`、Memory 身份和 SQLite 主键规则一致。
4. 绑定持久化失败不会被计为文件索引成功。
5. Resolver 使用持久化绑定后结果与现有路径一致。
6. 最终 Edge.Meta 不再持久化 `MetaImportBindings`。
7. `Edge.Alias` 仍是单条边别名的唯一权威字段。
8. 不存在旧 Meta 或旧数据库回退逻辑。
9. Parser、Indexer、Memory、SQLite 和 Resolver 相关测试通过。

## 13. 相关代码位置

- `parser/basetypes/extractor_iface.go`
- `parser/basetypes/const_meta_context.go`
- `parser/languages/typescript/imports.go`
- `parser/languages/javascript/imports.go`
- `parser/languages/python/imports.go`
- `codeindex/indexer/import_bindings.go`
- `codeindex/indexer/phase1.go`
- `codeindex/graph/graph_store/import_bindings.go`
- `codeindex/graph/graph_memory/graph_methods_import_bindings.go`
- `codeindex/graph/graph_sqlite/schema.go`
- `codeindex/graph/graph_sqlite/store_import_bindings.go`
- `codeindex/resolver/import_bindings.go`
- `codeindex/resolver/lookup_indexes.go`
- `codeindex/graph/graphquery/seed_resolver_context.go`
