# Import 重构实施方案

状态：计划中

## 1. 背景

当前导入信息同时以三种形式存在：

1. `ImportBinding` 表：保存 local name、alias、imported name、目标单元和解析状态；
2. `KindImport` 节点：保存导入语句位置和路径；
3. `EdgeImports`：表示文件到导入目标的关系。

实际图谱中，大多数 `Import` 节点只有 `File -> contains -> Import` 入边，缺少有效的后续关系。原因是 `EdgeImports` 通常直接从 File 指向导入目标，Import Node 并不是导入边的中间节点。

本方案将 `ImportBinding` 收敛为导入解析的唯一权威数据源，将有效依赖关系投影为普通图关系，并逐步移除普通 Import Node 和 `EdgeImports` 的持久化。

## 2. 目标

最终模型如下：

```text
Parser
  └─ ImportBindingFact

Phase 1
  └─ import_bindings：唯一权威导入事实

Phase 2
  ├─ File/Package --depends_on--------> File/Package
  ├─ File/Package --depends_on_module-> Module
  └─ File/Package --re_exports--------> Target

Resolver
  └─ 只通过 ImportBinding 和 ImportResolutionIndex 解析调用
```

目标：

- 删除普通导入的重复节点和中间边；
- 保留 alias、named import、re-export、wildcard、dynamic import 等语义；
- 保证本地文件解析、外部模块解析和调用解析结果不下降；
- 默认图查询不再出现孤立 Import Node；
- 内存图和 SQLite 图保持一致。

非目标：

- 不在本次重构中删除动态调用占位所需的 `KindImport`；
- 不改变调用边、数据流边或其他非导入关系的语义；
- 不为旧图数据库增加兼容读取分支。

## 3. 数据职责

### 3.1 ImportBinding

继续使用现有 `graph_store.ImportBinding`，不新增第二套导入事实表。其权威字段包括：

- `ScopeID`、`ProjectID`、`FilePath`、`Language`；
- `RawImportPath`、`ImportPath`；
- `LocalName`、`ImportedName`、`ExportedName`；
- `BindingKind`；
- `UnitHint`、`TargetUnitID`、`CandidateUnitIDs`；
- `ResolutionState`、`Origin`、源码位置。

解析规则：

- 唯一目标才写入 `TargetUnitID`；
- 多个目标只写入 `CandidateUnitIDs` 和 ambiguous 状态；
- 无法确认时保留 unresolved binding，不生成 confirmed 图关系；
- alias 只能来自绑定表，不从 Node/Edge Meta 反向推导。

### 3.2 ImportResolutionIndex

增加一个内存投影，用于连接绑定事实和图节点，不作为新的持久化权威：

```go
type ImportResolution struct {
    Binding      graph_store.ImportBinding
    SourceNodeID string
    TargetNodeID string
    Candidates   []string
    State        basetypes.ResolutionState
}
```

该投影负责：

- 将 `FilePath + ScopeID` 映射为源 File/Package 节点；
- 将 `TargetUnitID` 映射为目标节点；
- 提供稳定的候选和 unresolved 信息；
- 供 modulelink、Resolver、查询层复用。

## 4. 关系投影规则

| 导入事实 | 持久化关系 |
| --- | --- |
| 本地文件唯一解析 | `depends_on` |
| 外部 manifest Module 唯一解析 | `depends_on_module` |
| 外部 Module 多候选 | unresolved 主关系和候选证据 |
| named/default import | 绑定表驱动 `calls`/类型关系解析 |
| re-export | `re_exports` |
| wildcard import | 只保留 binding，禁止无依据展开 |
| dynamic import 静态路径 | 生成依赖关系 |
| dynamic import 非静态路径 | 只保留 unresolved binding |
| side-effect import | 路径确定时生成依赖关系 |
| include/import 路径无法确认 | 保留 binding，不生成 confirmed 关系 |

依赖关系在投影层按以下键去重：

```text
ScopeID + SourceNodeID + RelationKind + TargetNodeID
```

绑定表仍保留每一条语法绑定和源码位置，因此依赖边去重不会丢失 alias 或导入位置。

## 5. 分阶段实施

### 阶段 0：建立基线

统计现有索引结果：

- ImportBinding 数量；
- Import Node 数量；
- `EdgeImports` 数量及解析状态；
- 本地文件依赖数量；
- 外部 Module 依赖数量；
- alias 调用解析结果；
- 跨仓库和 TypeScript alias 解析结果。

同时梳理所有 `EdgeImports` 和 `KindImport` 生产、读取位置，形成迁移清单。

验收：基线结果写入测试或可重复生成的报告，后续阶段可比较。

### 阶段 1：统一导入读取接口

基于现有接口：

- `ScopedImportBindingReader`；
- `ScopedImportBindingSnapshotReader`；
- `persistImportBindingTargetUnits`；
- 内存图和 SQLite 的 binding reader。

新增统一读取逻辑，要求：

- 优先读取 `ImportBinding`；
- 迁移期间允许 `EdgeImports` 作为兼容输入；
- 禁止从 Import Node 的 Meta 恢复绑定；
- 统一处理 Scope、Project、Language 和路径规范化。

建议在 `codeindex` 导入解析职责包中实现，不让 modulelink、Resolver、WebUI 各自解释 binding 字段。

### 阶段 2：modulelink 脱离 Import Node

改造文件：

- `codeindex/enrich/modulelink/materialize.go`；
- `codeindex/enrich/modulelink/imports.go`。

改造内容：

- 删除 `collectImportNodes` 的生产调用；
- 改为读取指定 Scope 的 ImportBinding；
- 根据 `FilePath + ScopeID` 找到源 File/Package 节点；
- `moduleDependencyEdge` 的 From 改为源 File/Package；
- 源位置改用 binding 的 `StartLine/StartCol`；
- 保留 manifest 匹配、Module 候选和 Origin 逻辑。

目标输出：

```text
File/Package --depends_on_module--> Module
```

必须覆盖：

- 一个文件多次导入同一 Module；
- 多个 alias 指向同一 Module；
- manifest 未命中；
- 同作用域多个 Module 候选；
- 不同 Scope 的同名 Module；
- 没有 Import Node 时 modulelink 正常工作。

### 阶段 3：统一本地依赖投影

现有 `persistImportBindingTargetUnits` 已负责写入目标单元和候选单元。其后新增关系投影：

```text
resolved binding
  ├─ File/Package target -> depends_on
  ├─ Module target       -> depends_on_module
  └─ symbol target       -> 只提供 Resolver 上下文
```

迁移期间保留 `importlink` 作为旧路径解析实现，但不得再通过修改 `EdgeImports.To` 表达最终解析结果。

唯一解析成功才生成确定关系；ambiguous 和 unresolved 只保留 binding 状态及候选信息。

### 阶段 4：迁移 Resolver

按以下顺序迁移：

1. `calltarget` 的 import alias；
2. reachable directory；
3. imported symbol；
4. receiver import path；
5. cross-repository resolver；
6. TypeScript alias resolver。

Resolver 统一读取 `ImportBindingReader` 和 `ImportResolutionIndex`，不再扫描 `EdgeImports`。

必须保证：

- alias 调用结果不下降；
- named/default/namespace import 正确；
- 同名不同路径不会误绑定；
- ambiguous 不升级为 confirmed；
- 无 Import Node 和 `EdgeImports` 时调用解析仍然成立；
- unresolved 调用边仍然保留。

### 阶段 5：迁移查询和 WebUI

导入详情改为直接查询 binding：

- import path；
- local name；
- imported/exported name；
- alias；
- binding kind；
- 源码位置；
- resolution state 和 candidates。

默认图查询只展示：

- File、Package、Module；
- `depends_on`、`depends_on_module`、`re_exports`；
- calls、types、dataflow 等有效关系；
- unresolved/potential 虚拟目标。

如果 UI 需要展示“导入语句节点”，由 binding 查询结果生成临时投影，不写回图数据库。

### 阶段 6：Parser 停止生成旧节点和边

确认所有消费者迁移后，修改各语言 Parser：

保留：

- `ImportBindingFact`；
- 导入上下文；
- 调用候选信息；
- re-export 所需事实。

删除普通导入的：

- `KindImport` 节点；
- `File -> contains -> Import`；
- `EdgeImports`。

以下场景仍必须生成 binding：

- side-effect import；
- wildcard import；
- dynamic import；
- C/C++ include；
- re-export。

### 阶段 7：删除旧契约

全仓确认无生产引用后，清理：

- 普通 `EdgeImports` 生产代码；
- `collectImportNodes`；
- Import Node 生成逻辑；
- 旧的 `moduleDependencyEdge` 签名；
- `EdgeImports` 的 relation family 和契约测试；
- 仅服务旧边的 Meta 字段。

`KindImport` 暂不随本方案删除，待确认动态调用占位、跨语言外部目标等逻辑不再依赖后单独清理。

## 6. 主要代码影响面

### Parser

- `parser/languages/*/imports.go`；
- `parser/languages/*/reexport.go`；
- `parser/basetypes/edge_semantic_contract.go`；
- 各语言 import、alias、re-export 测试。

### CodeIndex

- `codeindex/enrich/modulelink`；
- `codeindex/enrich/importlink`；
- `codeindex/enrich/tsaliaslink`；
- `codeindex/indexer/import_binding_units.go`；
- `codeindex/resolver/calltarget`；
- `codeindex/resolver/crossrepo`；
- `codeindex/graph/graph_store`；
- 内存图、SQLite 和 parity 测试。

### mgsast

- GraphProvider 的导入查询；
- WebUI 文件详情和图查询；
- unresolved/potential 图投影；
- import binding API 测试。

## 7. 测试计划

### Parser 测试

覆盖：

- 默认导入；
- 显式 alias；
- named/default/namespace import；
- wildcard；
- side-effect；
- dynamic import；
- include；
- re-export；
- 相同位置多绑定；
- 不再生成普通 Import Node 和 `EdgeImports`。

### CodeIndex 测试

覆盖：

- binding 唯一解析；
- ambiguous candidate；
- 本地 File 依赖；
- 外部 Module 依赖；
- manifest 未命中；
- 跨 Scope 同名目标；
- 重复导入去重；
- modulelink 无 Import Node；
- resolver 无 `EdgeImports`。

### Backend parity

内存图和 SQLite 必须验证：

- binding CRUD；
- target/candidate 更新；
- dependency projection；
- unresolved 状态；
- 相同查询结果和排序。

### 集成验收

对代表性 Go、Python、TypeScript、Java、C/C++、Rust fixture 比较重构前后：

- ImportBinding 数量和字段；
- 本地依赖数量；
- 外部 Module 依赖数量；
- calls 解析数量和目标；
- unresolved/potential 结果；
- 图查询节点和边数量。

## 8. 数据库和文档迁移

这是图谱契约变化，按开发规范处理：

- 不增加旧数据库兼容读取分支；
- 更新 `代码解析图谱开发规范.md`；
- 在根目录 `implementation-notes.md` 记录最终取舍；
- 更新 `EdgeImports`、Import Node 和关系投影说明；
- 完成后统一重建 SQLite 数据库。

## 9. 最终验收标准

- 普通 Import Node 不再写入持久化图；
- 普通 `EdgeImports` 不再作为最终图关系；
- `ImportBinding` 是导入解析的唯一权威来源；
- `modulelink`、Resolver、跨仓库解析不依赖 Import Node；
- 本地和外部依赖关系仍可查询；
- alias、re-export、dynamic、wildcard 场景行为正确；
- 图查询不再出现孤立 Import Node；
- 内存图和 SQLite 结果一致；
- 旧数据库完成重建；
- 受影响模块的完整测试、`go vet` 和 `git diff --check` 通过。

## 10. 推荐提交顺序

```text
1. 导入读取接口和基线测试
2. modulelink 脱离 Import Node
3. 本地/外部依赖统一投影
4. Resolver 脱离 EdgeImports
5. 查询和 WebUI 迁移
6. Parser 停止生成旧节点和边
7. 删除旧契约并重建数据库
8. 更新规范和 implementation-notes.md
```
