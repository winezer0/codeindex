# Import 重构实施方案

状态：计划中

## 1. 决策摘要

本次重构采用以下最终边界：

- `ImportBinding` 是导入绑定、目标单元和解析状态的唯一权威；
- 删除普通导入的持久化 `Import` 节点及对应 `contains` 边；
- 保留 `EdgeImports`，统一表示源码中明确发生的导入关系；
- `depends_on_module` 只表示 manifest 或模块级聚合依赖，不替代 `imports`；
- Resolver 只读取 binding 和统一解析索引，不扫描 `Import` 节点，也不依赖 `EdgeImports` 恢复 alias；
- unresolved 目标继续使用规范 `ToNode` ID，并只在查询层投影为虚拟节点；
- 开发阶段直接重建数据库，不增加旧格式兼容分支。

最终模型：

```text
ImportBinding
  └─ local name、alias、imported/exported name、目标单元、候选和解析状态

File/Package --imports-----------> File/Package/Module/UNRS
Package/Module --depends_on_module-> Module
File/Package --re_exports--------> File/Package/Module/Symbol/UNRS

Import Node
  └─ 不再持久化；需要展示时由 ImportBinding 查询结果临时投影
```

## 2. 问题与目标

当前一次导入同时产生：

1. `ImportBinding` 记录；
2. `KindImport` 节点；
3. `File -> contains -> Import`；
4. `File -> imports -> Import ToNode`；
5. 部分场景再产生 `Import -> depends_on_module -> Module`。

其中 Import Node 通常没有参与真实目标解析，形成大量仅有 `contains` 入边的叶子节点。与此同时，Resolver、importlink、modulelink 和查询层对 binding、Import Node、`EdgeImports` 的依赖交叉，存在重复事实和职责不清。

重构目标：

- 消除普通 Import Node 和无效中间关系；
- 保留显式导入与泛化依赖之间的语义差异；
- 保证 alias、named/default/namespace import、re-export、wildcard、dynamic import 和 include 语义不丢失；
- 统一本地文件、外部模块、跨仓库和路径别名解析；
- 保证全量索引与增量索引结果一致；
- 降低默认图查询噪声，同时保留导入来源的可解释性。

非目标：

- 不删除动态调用占位等其他路径仍可能使用的 `KindImport` 常量；
- 不改变调用、类型和数据流关系的既有语义；
- 不新增第二套导入绑定表或平行解析状态；
- 不将 manifest 依赖误写成源码显式导入。

## 3. 权威数据与关系语义

### 3.1 ImportBinding

继续使用现有 `graph_store.ImportBinding`，其权威字段包括：

- `WorkspaceID`、`ScopeID`、`RepoPrefix`、`ProjectID`；
- `FilePath`、`Language`、`StartLine`、`StartCol`、`BindingOrdinal`；
- `RawImportPath`、`ImportPath`；
- `LocalName`、`ImportedName`、`ExportedName`、`BindingKind`；
- `UnitHint`、`TargetUnitID`、`CandidateUnitIDs`；
- `ResolutionSource`、`Origin`、`ModuleClass`、`ResolutionState`。

约束：

- alias、local name 和 imported name 只能从 binding 读取；
- 唯一目标才写入 `TargetUnitID`；
- ambiguous 必须保留稳定排序的候选集合；
- unresolved 不得任选候选或生成 confirmed 关系；
- 不从 Node/Edge Meta 反向恢复 binding；
- Parser、semantic 和用户配置产生的 binding 通过同一规范化和校验入口写入。

### 3.2 EdgeImports

`EdgeImports` 保留为源码级原子关系，回答“哪个文件显式导入了哪个目标”。它不得承担 alias 权威或 manifest 依赖语义。

端点：

```text
From: File 或 Package
To:   File、Package、Module，或相同语义的规范 UNRS ToNode
```

一条导入语句对同一路径只投影一条 `EdgeImports`。同一语句中的多个 named binding 不重复生成模块/文件导入边；绑定差异保留在 `import_bindings`。

关系身份至少包含：

```text
From + To + EdgeImports + SourceFile + Line + SourceCol
```

`EdgeImports.Alias` 在新模型中不再作为 alias 权威。迁移切换时必须同步更新现有 Alias 契约、去重和 SQLite 唯一约束，避免同时维护 binding alias 与 edge alias。

### 3.3 EdgeDependsOnModule

`depends_on_module` 表示模块级依赖，不表示单条源码 import：

- manifest 声明是主要事实来源；
- 可按 Package/Module 聚合源码导入作为补充证据；
- 不以 Import Node 为 From；
- 同一作用域和目标 Module 只保留一条聚合关系；
- 具体导入位置仍由 `ImportBinding` 和 `EdgeImports` 提供。

### 3.4 EdgeReExports

re-export 同时具有绑定和图传播语义：

- binding 保存 local/imported/exported name；
- `EdgeReExports` 保存 File/Package 到真实目标或规范 UNRS 的关系；
- ambiguous 只保留 unresolved 主边及候选证据；
- Resolver 根据 binding 完成符号传播，不从边 Meta 恢复 alias。

## 4. 统一解析投影

在现有 importlink 职责内建立统一解析投影，避免新增模糊的公共包：

```go
type ImportResolution struct {
    Binding      graph_store.ImportBinding
    SourceNodeID string
    TargetNodeID string
    Candidates   []string
    State        basetypes.ResolutionState
}
```

该类型是运行时投影，不新增持久化权威。其职责为：

- 根据 `ScopeID + ProjectID + FilePath` 定位源 File/Package；
- 根据 `TargetUnitID` 定位 canonical code-unit owner；
- 根据 manifest、workspace、语言路径规则和 Module index 定位 Module；
- 输出唯一目标、候选或 unresolved 状态；
- 为 modulelink、Resolver、增量依赖和查询层提供统一结果。

### 4.1 UnitID 到 NodeID 的映射

`TargetUnitID` 不是 `Node.ID`，不得直接写入边端点。建立以下只读索引：

```text
UnitID -> canonical owner node
```

选择规则：

1. 优先 File/Package/Module 等 code-unit owner；
2. 普通 Function/Type 等成员节点不能作为文件依赖目标；
3. 只有一个 canonical owner 时才产生 resolved 关系；
4. 无 owner 保持 unresolved；
5. 多 owner 保持 ambiguous，并记录稳定候选；
6. named import 的精确符号解析由 Resolver 使用 binding 完成。

### 4.2 未解析目标

- 本地文件路径使用 `KindFile` 或 `KindPackage` 的 unresolved `ToNode`；
- 包或模块路径使用 `KindModule` 的 unresolved `ToNode`；
- imported symbol 调用使用 Function/Method/Type 等真实目标种类；
- 普通导入不再使用持久化 `KindImport` 节点承载未知目标；
- unresolved 节点只在查询输出中虚拟生成，不写入 nodes 表。

## 5. Phase 2 目标顺序

当前 Phase 2 的执行顺序需要调整为：

```text
1. Materialize module/workspace context
2. Normalize binding paths and apply TS/workspace/language aliases
3. Resolve and persist binding TargetUnitID/CandidateUnitIDs
4. Project EdgeImports and EdgeReExports
5. Project depends_on_module
6. Publish projection revision
```

要求：

- modulelink 的“模块节点物化”和“导入依赖投影”拆开执行；
- TS alias 和语言路径规范化必须先更新 binding，再解析目标；
- `persistImportBindingTargetUnits` 必须在最终关系投影之前执行；
- Phase 3 Resolver 只消费已经冻结的 binding snapshot 和关系投影；
- semantic 更新 binding 后必须重新执行受影响 binding 的目标解析和关系投影。

## 6. 分阶段实施

### 阶段 0：基线和消费者清单

保存可重复生成的基线：

- binding、Import Node、`EdgeImports` 和 `depends_on_module` 数量；
- resolved、ambiguous、unresolved 分布；
- alias 和 imported symbol 调用解析结果；
- 本地文件、外部模块、跨仓库和 TS alias 结果；
- 全量与增量索引输出差异；
- 默认图查询中的孤立 Import Node 数量。

分类所有生产消费者：

- modulelink；
- importlink 和 tsaliaslink；
- calltarget、crossrepo 和 resolver passes；
- incremental dependency、file invalidation、shadow store 和 projection revision；
- query service、GraphProvider 和 WebUI；
- graph audit、edge contract 和质量统计。

### 阶段 1：binding 驱动的统一读取

复用现有：

- `ScopedImportBindingReader`；
- `ScopedImportBindingSnapshotReader`；
- `ScopedImportBindingPageReader`；
- Memory/SQLite binding store；
- `persistImportBindingTargetUnits` 和现有 code-unit index。

新增或调整：

- source owner index；
- UnitID owner index；
- binding 路径规范化入口；
- `ImportResolution` 构造与批量查询；
- resolved/ambiguous/unresolved 的统一状态转换。

迁移期间可以读取 `EdgeImports` 做结果对比，但不得作为 binding 回退来源。

### 阶段 2：modulelink 脱离 Import Node

改造：

- 将 `modulelink.Materialize` 拆分为上下文物化和依赖投影；
- 删除 `collectImportNodes` 的生产调用；
- 依赖投影读取 binding snapshot；
- source 使用 canonical File/Package owner；
- Module 匹配继续复用 manifest index 和最长路径匹配；
- `depends_on_module` 从 Package/Module 或明确选定的 File 发出，不再从 Import Node 发出。

必须先明确聚合层级：

- 文件级依赖用于文件详情；
- Package/Module 级依赖用于架构图；
- 同一持久化边不得同时表达两个层级。

建议持久化 Package/Module 级关系，文件级模块依赖由 `EdgeImports` 查询投影获得。

### 阶段 3：binding 驱动的导入关系投影

替换当前通过重写 `EdgeImports.To` 完成解析的流程：

- importlink 根据 binding 生成最终 `EdgeImports`；
- 本地唯一目标指向 File/Package；
- 外部唯一目标指向 Module；
- ambiguous/unresolved 指向规范 UNRS；
- re-export 由同一解析结果生成 `EdgeReExports`；
- Parser 产生的旧边只用于迁移期对比，不再作为最终结果。

完成后，`ResolveFileImports`、`ResolveExternalImports` 等入口应收敛为统一 binding 解析流程的内部步骤，避免两套路径解析规则并存。

### 阶段 4：Resolver 脱离 Import Node 和 EdgeImports

按以下顺序迁移：

1. import alias；
2. reachable unit/directory；
3. imported symbol；
4. receiver import path；
5. re-export symbol propagation；
6. cross-repository resolver；
7. TypeScript alias resolver。

规则：

- alias、imported name 和路径只读取 binding；
- 可达性优先使用 `TargetUnitID/CandidateUnitIDs`，不扫描导入边恢复上下文；
- ambiguous 不升级为 confirmed；
- semantic 不可用时仍保留 AST binding 和 unresolved 调用边；
- 完成迁移后增加静态检查，禁止 Resolver 生产代码读取 `EdgeImports`。

### 阶段 5：增量索引和快照一致性

这是切换前的强制阶段，必须迁移：

- `incremental_dependencies.go` 的反向依赖读取；
- 文件重建时 binding 和投影边删除；
- shadow binding 的提交、回滚和快照隔离；
- binding 变化触发 projection revision；
- Scope/Repo 删除时的 binding、候选和投影清理；
- analysis contract/CacheKey；
- semantic 更新 binding 后的局部重投影。

增量更新流程：

```text
Replace bindings for changed file
  -> resolve changed bindings
  -> delete old projected import/re-export edges by source file
  -> add new projected edges
  -> recalculate affected aggregated module dependencies
  -> bump projection revision
```

以上操作必须在同一 shadow/commit 边界完成，避免查询看到新 binding 与旧投影边的混合状态。

### 阶段 6：查询和 WebUI 迁移

导入详情直接查询 binding，返回：

- import path；
- local/imported/exported name；
- binding kind；
- 源码位置；
- target unit、candidates 和 resolution state。

图查询展示：

- File、Package、Module；
- `imports`、`depends_on_module`、`re_exports`；
- calls、type、dataflow 等业务关系；
- unresolved/potential 虚拟目标。

默认图可以隐藏 `imports`，但查询协议仍允许显式选择。若 UI 需要导入语句节点，只能由 binding 临时投影，并标记 `ViewOnly`。

### 阶段 7：Parser 停止生成普通 Import Node

各语言 Parser 保留：

- `ImportBindingFact`；
- 导入上下文和调用候选；
- re-export binding；
- dynamic、side-effect、wildcard 和 include binding。

删除普通导入的：

- `KindImport` Node；
- `File -> contains -> Import`；
- Parser 直接生成的最终 `EdgeImports`。

Phase 2 根据 binding 统一生成 `EdgeImports` 和 `EdgeReExports`。Parser 仍只负责当前文件能够证明的语法事实。

### 阶段 8：契约清理和数据库重建

更新：

- `EdgeImports` 和 `EdgeReExports` 的端点契约；
- Edge Alias、稳定身份和去重规则；
- relation family 和 graph audit；
- parser P0 交付规范；
- Memory/SQLite backend parity；
- analysis contract 和图缓存版本；
- WebUI 图契约。

删除：

- `collectImportNodes`；
- 普通 Import Node 生成逻辑；
- Resolver 对 `EdgeImports` 的读取；
- 旧 importlink 重写边目标的入口；
- 仅服务旧 Import Node 的 Meta 和测试。

完成后统一重建数据库，不保留旧格式兼容分支。

## 7. 特殊场景规则

| 场景 | Binding | EdgeImports | 其他关系 |
| --- | --- | --- | --- |
| 默认/命名/命名空间导入 | 每个绑定一条 | 每个语句路径一条 | 调用解析后生成 calls/type edge |
| 同一路径多个 alias | 分别保留 | 不重复 | 模块依赖聚合 |
| side-effect import | 一条 | 路径静态时生成 | 可聚合模块依赖 |
| wildcard import | 一条 | 生成 | 不提前展开符号 |
| dynamic 静态字符串 | 一条 | 生成，保留 dynamic 事实 | 按规则聚合依赖 |
| dynamic 非静态表达式 | unresolved | 规范 UNRS | 不生成 confirmed 依赖 |
| C/C++ include | 一条 | 指向 File/Module/UNRS | 不任选 basename 候选 |
| re-export | 每个绑定一条 | 仅在语法同时属于 import 时生成 | 必须生成 re_exports |
| ambiguous | 候选集合 | UNRS 主边 | 不生成 confirmed 聚合依赖 |
| external stdlib | 一条 | 指向 canonical Module 或 UNRS | 不要求 manifest 依赖 |

## 8. 测试计划

### 8.1 Parser

- 所有语言继续完整生成 binding；
- 普通 import 不生成持久化 Import Node；
- alias、named/default/namespace、wildcard、side-effect、dynamic、include、re-export 精确断言；
- 多绑定按完整字段和 ordinal 断言，不只检查数量。

### 8.2 Import resolution

- source owner 唯一、缺失和歧义；
- UnitID owner 唯一、缺失和歧义；
- 本地相对路径、workspace、Go module、TS alias、C/C++ include；
- 外部 Module、stdlib、manifest 未命中；
- unresolved ToNode 种类、身份和候选证据；
- 同一语句多 binding 只生成一条导入边。

### 8.3 Resolver

- 无 Import Node 时调用解析正常；
- Resolver 不读取 `EdgeImports` 仍可解析 alias 和 imported symbol；
- 同名不同路径不误绑定；
- ambiguous 不升级；
- re-export 链可传播；
- semantic 失败时保留 AST 结果。

### 8.4 modulelink

- 无 Import Node 时正常生成模块依赖；
- 同一模块多次导入稳定聚合；
- 不同 Scope 不串联；
- manifest 精确匹配、未命中和多候选；
- 文件级 import 与模块级 dependency 语义不混淆。

### 8.5 增量与 backend parity

- 新增、修改、删除 import；
- alias/path/target 状态变化；
- shadow 提交失败不暴露半成品；
- reverse dependency 正确触发；
- projection revision 精确变化；
- Memory 和 SQLite 的 binding、边、排序和候选完全一致。

### 8.6 集成验收

使用代表性 Go、Python、TypeScript、Java、C/C++、Rust fixture，对比重构前后：

- binding 完整性；
- import/re-export 关系；
- 本地和外部目标解析；
- calls 解析率；
- unresolved/potential 结果；
- 全量与增量索引一致性；
- 默认图节点、边数量和孤立节点比例。

## 9. 验收标准

- `ImportBinding` 是导入绑定和解析状态的唯一权威；
- 普通 Import Node 不再进入持久化图；
- `EdgeImports` 只表达源码显式导入，不保存绑定权威；
- `depends_on_module` 只表达模块级聚合依赖；
- modulelink、Resolver、跨仓库解析不依赖 Import Node；
- Resolver 不扫描 `EdgeImports` 恢复 alias 或可达上下文；
- resolved、ambiguous、unresolved 规则在 Memory/SQLite 一致；
- 全量和增量索引结果一致；
- WebUI 默认不显示孤立 Import Node；
- graph audit、完整测试、`go vet` 和 `git diff --check` 通过；
- 图数据库、analysis contract 和缓存版本完成重建或更新。

## 10. 推荐提交顺序

```text
1. 基线、消费者清单和契约测试
2. source owner / UnitID owner / ImportResolution 索引
3. modulelink 上下文物化与依赖投影拆分
4. binding 路径规范化和目标解析顺序调整
5. binding 驱动的 imports/re_exports 投影
6. Resolver 和 crossrepo 脱离 EdgeImports
7. 增量索引、shadow、revision 和缓存契约迁移
8. 查询与 WebUI 迁移
9. Parser 停止生成普通 Import Node 和最终导入边
10. 删除旧入口、更新规范并重建数据库
```

每个提交必须保持可测试、可回退，并且不得同时保留两套长期权威实现。
