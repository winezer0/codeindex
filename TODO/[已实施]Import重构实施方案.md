# Import 重构实施方案

状态：主体重构及完成后复审修复 1–7 全部完成（2026-09-13）

最新验收：本轮修复后的 Parser、Semantic、Codeindex、mgsast 完整测试、workspace 编译回归、WebUI 构建、静态边检查、四模块 `go vet ./...` 和各工作树 `git diff --check` 全部通过。

## 1. 决策摘要

本次重构采用以下最终边界：

- `ImportBinding` 是导入绑定、目标单元和解析状态的唯一权威；
- 删除普通导入的持久化 `Import` 节点及对应 `contains` 边；
- 导入与重导出关系只由查询层从 binding 临时投影，不写入持久化图；
- `depends_on_module` 只表示 manifest 或模块级聚合依赖，不替代源码 binding；
- Resolver 只读取 binding 和统一解析索引，不扫描 Import Node/Edge；
- unresolved 目标继续使用规范 `ToNode` ID，并只在查询层投影为虚拟节点；
- 开发阶段直接重建数据库，不增加旧格式兼容分支。

最终模型：

```text
ImportBinding
  └─ local name、alias、imported/exported name、目标单元、候选和解析状态

Package/Module --depends_on_module-> Module
Query --ProjectRelations---------> imports/re_exports view
```

## 2. 问题与目标

> 本节至第 11 节保留重构前的问题快照和迁移过程；当前有效契约以第 1、14、15 节及代码契约为准。

当前一次导入同时产生：

1. `ImportBinding` 记录；
2. `KindImport` 节点；
3. `File -> contains -> Import`；
4. `File -> imports -> Import ToNode`；
5. 部分场景再产生 `Import -> depends_on_module -> Module`。

其中 Import Node 通常没有参与真实目标解析，形成大量仅有 `contains` 入边的叶子节点。与此同时，Resolver、importlink、modulelink 和查询层对 binding、Import Node、`EdgeImports` 的依赖交叉，存在重复事实和职责不清。

现状抽样验证仍能复现该问题：

| 数据库 | Import Node | `imports` 边 | 零度 Import Node | 仅 `contains` 的 Import Node |
| --- | ---: | ---: | ---: | ---: |
| `vulndemo/easy/go` | 11 | 6 | 5 | 6 |
| `go-sec-code` | 126 | 92 | 34 | 69 |

代码复核结果：

- Parser 仍普遍生成 `KindImport`、`contains` 和原始 `EdgeImports`；
- modulelink 仍通过 `collectImportNodes` 生成模块依赖；
- calltarget、crossrepo、resolver passes 和 tsaliaslink 仍有 `EdgeImports` 读取；
- importlink 仍以改写 Parser 边目标为主要工作方式；
- `graphquery/importbinding`、GraphProvider 和 WebUI 已具备 binding 分页、分组和目标单元查询能力；
- 增量依赖已优先读取 binding，但仍使用 `EdgeImports`/`EdgeReExports` 补充 side-effect 和 re-export。

因此问题仍然存在，但文档必须复用已经落地的 binding 查询设施，并把“特殊导入 binding 覆盖完整”设为删除边回退和 Import Node 的前置门槛。

重构目标：

- 消除普通 Import Node 和无效中间关系；
- 保留显式导入与泛化依赖之间的语义差异；
- 保证 alias、named/default/namespace import、re-export、wildcard、dynamic import 和 include 语义不丢失；
- 统一本地文件、外部模块、跨仓库和路径别名解析；
- 保证全量索引与增量索引结果一致；
- 降低默认图查询噪声，同时保留导入来源的可解释性。

非目标：

- 保留旧数据库和旧 Import Node/Edge 输入兼容；开发阶段数据库直接重建。
- 不改变调用、类型和数据流关系的既有语义；
- 不新增第二套导入绑定表或平行解析状态；
- 不将 manifest 依赖误写成源码显式导入。

## 3. 权威数据与关系语义

### 3.1 ImportBinding

继续使用现有 `graph_store.ImportBinding` 作为唯一权威，并在 WP0 增加语句身份字段。完整权威字段包括：

- `WorkspaceID`、`ScopeID`、`RepoPrefix`、`ProjectID`；
- `FilePath`、`Language`、`StartLine`、`StartCol`、`BindingOrdinal`；
- `ImportSiteID`：同一导入语句产生的全部 binding 共享的稳定语句身份；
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

### 3.2 查询层导入关系

`imports` 与 `re_exports` 仅是 `graphquery/importbinding.ProjectRelations` 从权威 binding 生成的只读视图，不属于 `EdgeKind`，不得写入 Memory 或 SQLite 图。普通导入按完整 scope、文件、`ImportSiteID` 和路径合并；re-export 按 imported/exported name 保留符号粒度。

### 3.3 EdgeDependsOnModule

`depends_on_module` 表示模块级依赖，不表示单条源码 import：

- manifest 声明是主要事实来源；
- 可按 Package/Module 聚合源码导入作为补充证据；
- 不以 Import Node 为 From；
- 同一作用域和目标 Module 只保留一条聚合关系；
- 具体导入位置只由 `ImportBinding` 提供。

### 3.4 Re-export

Re-export 的 local/imported/exported name、目标、候选和解析状态全部保存在 binding；Resolver 及查询消费者不得从图边恢复这些信息。

## 4. 统一解析投影

不新增与现有查询层重复的公共 `ImportResolution` 模型。复用并扩展 `graphquery/importbinding` 已有能力：

- `ListForFile`、`ListForFileInScope`；
- `ListImportedUnitsForFile`；
- `GroupBindingsByFile`；
- `FindSymbolsInUnit`；
- `ImportedFile`、`ImportedUnit` 查询投影。

缺失能力以窄接口补入该包，或作为 importlink 内部投影类型实现，不形成第二套持久化或公共权威：

- 根据 `ScopeID + ProjectID + FilePath` 定位源 File；
- 根据 `TargetUnitID` 定位 canonical code-unit owner；
- 根据 manifest、workspace、语言路径规则和 Module index 定位 Module；
- 输出唯一目标、候选或 unresolved 状态；
- 按 `ImportSiteID + import path` 合并同一语句的多个 binding，供 import 关系投影使用。

Resolver 直接消费 binding 及其目标单元，不依赖图关系投影；modulelink 和 importlink 共享规范化结果，但不共享一个职责过宽的 DTO。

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
2. Read the current scoped binding snapshot
3. Normalize binding paths and apply TS/workspace/language aliases
4. Resolve binding TargetUnitID/CandidateUnitIDs
5. Persist all binding updates through the indexer writer
6. Freeze the resolved binding snapshot
7. Project EdgeImports and EdgeReExports
8. Project depends_on_module
9. Publish projection revision
```

要求：

- modulelink 的“模块节点物化”和“导入依赖投影”拆开执行；
- indexer 是 binding 更新和事务提交的唯一编排者；
- tsaliaslink、importlink 和语言路径解析只返回规范化/解析结果，不直接各自写 binding 或改写旧边；
- TS alias 和语言路径规范化必须先形成 binding update，再解析目标；
- `persistImportBindingTargetUnits` 与路径规范化结果合并后，由同一 writer 在最终关系投影前写入；
- 关系投影只能读取写入后冻结的 binding snapshot；
- Phase 3 Resolver 只消费已经冻结的 binding snapshot 和关系投影；
- semantic 更新 binding 后必须重新执行受影响 binding 的目标解析和关系投影。

## 6. 分阶段实施

### 阶段 0：基线和消费者清单

进度：已完成。消费者与样本问题已复核；`ImportSiteID` 已统一包含来源、文件和语句行列并启用生产写入校验，特殊导入覆盖及可重复质量统计、全量/增量一致性测试均已落地。

保存可重复生成的基线：

- binding、Import Node、`EdgeImports` 和 `depends_on_module` 数量；
- resolved、ambiguous、unresolved 分布；
- alias 和 imported symbol 调用解析结果；
- 本地文件、外部模块、跨仓库和 TS alias 结果；
- 全量与增量索引输出差异；
- 默认图查询中的孤立 Import Node 数量。
- 各语言 side-effect、re-export、dynamic、wildcard 和 include 是否都有完整 binding；

分类所有生产消费者：

- modulelink；
- importlink 和 tsaliaslink；
- calltarget、crossrepo 和 resolver passes；
- incremental dependency、file invalidation、shadow store 和 projection revision；
- query service、GraphProvider 和 WebUI；
- graph audit、edge contract 和质量统计。

### 阶段 1：binding 驱动的统一读取

进度：已完成。存储、分页、目标单元和符号查询沿用现有实现；source/canonical owner 批量选择和 `ImportSiteID` 语句分组已补入 `graphquery/importbinding`，未建立平行权威。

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
- canonical owner 选择与批量关系投影查询；
- resolved/ambiguous/unresolved 的统一状态转换。

迁移期间可以读取 `EdgeImports` 做结果对比，但不得作为 binding 回退来源。

切换门槛：side-effect、re-export、dynamic、wildcard 和 include binding 覆盖矩阵已通过，Python 相对导入等已知缺口已补齐。增量依赖中的边回退仍按阶段边界保留到 WP5，在投影与 Resolver 消费者完成切换后统一删除。

### 阶段 2：modulelink 脱离 Import Node

进度：已完成。module/workspace 上下文物化与 binding 模块依赖投影已经拆分；生产代码已删除 `collectImportNodes`，模块依赖固定从 canonical File owner 发出。

改造：

- 将 `modulelink.Materialize` 拆分为上下文物化和依赖投影；
- 删除 `collectImportNodes` 的生产调用；
- 依赖投影读取 binding snapshot；
- source 固定使用 canonical File owner；
- Module 匹配继续复用 manifest index 和最长路径匹配；
- `depends_on_module` 从 Package/Module 或明确选定的 File 发出，不再从 Import Node 发出。

必须先明确聚合层级：

- 文件级依赖用于文件详情；
- Package/Module 级依赖用于架构图；
- 同一持久化边不得同时表达两个层级。

建议持久化 Package/Module 级关系，文件级模块依赖由 `EdgeImports` 查询投影获得。

### 阶段 3：binding 驱动的导入关系投影

进度：已完成。importlink 从冻结 binding snapshot 构造并对账 `EdgeImports`/`EdgeReExports` 投影，不读取 Parser 原始导入边。

替换当前通过重写 `EdgeImports.To` 完成解析的流程：

- importlink 根据 binding 生成最终 `EdgeImports`；
- 本地唯一目标指向 File/Package；
- 外部唯一目标指向 Module；
- ambiguous/unresolved 指向规范 UNRS；
- re-export 由同一解析结果生成 `EdgeReExports`；
- Parser 产生的旧边只用于迁移期对比，不再作为最终结果。

完成后，`ResolveFileImports`、`ResolveExternalImports` 等入口应收敛为统一 binding 解析流程的内部步骤，避免两套路径解析规则并存。

### 阶段 4：Resolver 脱离 Import Node 和 EdgeImports

进度：已完成。调用解析、可达性、跨仓库及 passes 均以 binding 和目标单元为语义输入，静态守卫禁止回退读取投影边。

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

进度：已完成。反向依赖仅读取 binding，旧边回退已删除，binding 与投影纳入 shadow/commit 和 revision 原子边界。

这是切换前的强制阶段，必须迁移：

- `incremental_dependencies.go` 的反向依赖读取；
- 文件重建时 binding 和投影边删除；
- shadow binding 的提交、回滚和快照隔离；
- binding 变化触发 projection revision；
- Scope/Repo 删除时的 binding、候选和投影清理；
- analysis contract/CacheKey；
- semantic 更新 binding 后的局部重投影。
- 特殊导入 binding 覆盖完成后删除 `incrementalImportEdges` 的 `EdgeImports`/`EdgeReExports` 回退。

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

进度：已完成。GraphProvider 和 WebUI 使用 binding 分页/分组；未解析端点按 view-only 节点展示，不再存在 Import Node 入口。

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

进度：已完成。11 种语言直接生成 `ImportBindingFact`，不再生成临时或持久化 Import Node、contains 导入边或 Parser `EdgeImports`/`EdgeReExports`。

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

进度：已完成。`KindImport` 及历史兼容分支已删除；项目处于开发阶段，旧数据库不迁移并要求重新构建。

更新：

- `EdgeImports` 和 `EdgeReExports` 的端点契约；
- 导入关系的稳定身份和去重规则，并明确 `EdgeImports.Alias` 为空；
- relation family 和 graph audit；
- parser P0 交付规范；
- Memory/SQLite backend parity；
- analysis contract 和图缓存版本；
- WebUI 图契约。
- 根规范中 Parser P0 必须输出 Import Node/`EdgeImports` 的要求；
- 根规范中导入 alias 的权威定义，同时保持通用 `Edge.Alias` 身份规则不变；
- 根规范中 ImportBinding、导入边端点和投影阶段顺序的定义。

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
- `ImportSiteID` 同语句一致、跨语句唯一且全量/增量稳定；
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

## 10. 实施工作包

### WP0：固化基线与特殊 binding 覆盖

进度：已完成。`ImportSiteID` 已贯通 Parser、Memory、SQLite 和 indexer；特殊导入覆盖矩阵、可重复导入基线及全量/增量一致性测试均已落地。边回退按计划保留到 WP5 切换。

前置依赖：无。

主要文件：

- `parser/languages/import_binding_contract_test.go`；
- `parser/languages/*/imports*.go` 及对应测试；
- `parser/basetypes/import_binding.go` 及导入语句身份常量/测试；
- `codeindex/graph/graph_store/import_bindings.go`；
- `codeindex/graph/graph_memory` 的 binding 实现与测试；
- `codeindex/graph/graph_sqlite/schema.go`、`store_import_bindings.go`、`import_bindings_snapshot.go` 及测试；
- `codeindex/indexer/incremental_dependencies.go`；
- `codeindex/indexer/fixture_test.go`、`shadow_import_bindings_test.go` 和跨文件解析测试。
- `codeindex/qualitybaseline/import_baseline.go` 及测试。

实施步骤：

1. 在 `ImportBindingFact`、`graph_store.ImportBinding`、Memory 和 SQLite 中增加 `ImportSiteID`；
2. 建立语言 × side-effect/re-export/dynamic/wildcard/include 覆盖矩阵；
3. 为每类语法断言 binding 完整字段、site identity、ordinal、位置和 resolution 初态；
4. 补齐缺失的 `ImportBindingFact`，优先处理 `parser/languages/python/imports_relative.go` 的相对 side-effect import；
5. 建立可重复基线统计：Import Node、导入边、孤立节点、解析状态、调用解析率；
6. 增加全量与增量结果对比测试，但暂不删除边回退。

完成记录：`qualitybaseline.SummarizeImports` 固化 binding 派生的导入/re-export 投影边、module 依赖边、binding kind 和 resolution state 分布；Import Node 拓扑统计已随旧数据库兼容删除。`TestReindexFilesContextPreservesImportBaseline` 对普通导入与 re-export 场景执行全量/增量严格对比。

测试命令范围：`go test ./languages/...`（parser）和 `go test ./indexer/...`（codeindex，使用项目规定的固定缓存）。

退出条件：`ImportSiteID` 在 Parser、Memory、SQLite 中一致，且特殊语义不再只能从 `EdgeImports`/`EdgeReExports` 恢复。

### WP1：扩展现有 binding 查询与 owner 选择

进度：已完成。现有 `NodeQuery` 已支持完整 Scope、文件路径和 UnitID 的批量过滤，因此未新增 graph-store 接口或 backend 实现；`graphquery/importbinding` 已提供 source owner、canonical owner 和语句级 binding 分组，并通过完整 Scope 校验、错误传播及 Memory/SQLite parity 测试。生产接入属于 WP2 的 modulelink 切换边界。

前置依赖：WP0 覆盖矩阵和缺口清单完成。

主要文件：

- `codeindex/graph/graphquery/importbinding/query.go`、`query_test.go`、`README.md`；
- `codeindex/graph/graphquery/importbinding/owner.go`、`site_group.go` 及测试；
- `codeindex/enrich/importlink/file_index.go`、`snapshot.go`、`id_helpers.go`；
- graph store 的 scoped node/binding reader 接口及 Memory/SQLite 实现。

实施步骤：

1. 复用 `ListForFile*`、`ListImportedUnitsForFile`、`GroupBindingsByFile` 和 `FindSymbolsInUnit`；
2. 增加按 `ScopeID + ProjectID + FilePath` 批量定位 source owner 的窄查询；
3. 增加 `UnitID -> canonical owner` 选择，明确 File/Package/Module 优先级；
4. 使用 WP0 已持久化的 `ImportSiteID`，按它和 import path 进行语句级 binding 分组；
5. 对 owner 缺失、多候选、跨 Scope 和稳定排序建立单元测试；
6. 更新 README，声明该包是读取与投影辅助，不是新的写入权威。

完成记录：source owner 查询固定返回 File；canonical owner 按 File、Package、Module 选择，同优先级多候选返回 ambiguous；批量输入和候选均稳定排序并严格隔离 Scope。语句分组以完整 Scope、规范文件路径、`ImportSiteID` 和 import path 为键，缺少 site identity 时直接报错。既有 `ContextNodeQueryReader`/`NodeQuery` 已覆盖所需窄查询，避免增加重复存储接口。

测试命令范围：`go test ./graph/graphquery/importbinding ./enrich/importlink`。

退出条件：不新增平行 `ImportResolution` 权威，投影所需信息均可批量取得。

### WP2：重排 Phase 2 并拆分 modulelink

进度：已完成（含 WP2.1 收尾）。Phase 2 现在先物化 module/workspace 上下文，运行迁移期路径/导入解析，持久化 binding target unit，再从一致读取边界生成期望模块依赖并在边界外统一对账。modulelink 不再读取 Import Node。

前置依赖：WP1 owner 查询可用。

主要文件：

- `codeindex/indexer/phase2_resolve.go`、`phase2_resolve_test.go`；
- `codeindex/enrich/run.go`；
- `codeindex/enrich/modulelink/materialize.go`、`imports.go`、`imports_test.go`；
- `codeindex/enrich/tsaliaslink/resolve.go`；
- `codeindex/indexer/import_binding_units.go`。

实施步骤：

1. 将 `modulelink.Materialize` 拆为模块/workspace 上下文物化和依赖关系投影；
2. 明确 Phase 2 调度：上下文 → 读取 binding → 计算规范化与目标更新 → indexer 统一写入 → 冻结 snapshot → 导入关系 → 模块依赖；
3. modulelink 改读 scoped binding snapshot 和 canonical source owner；
4. 保留现有 manifest index、最长模块路径匹配与 Scope 隔离；
5. 删除 `collectImportNodes` 及旧 Import Node 投影入口；现有回归测试直接对比 binding 投影结果，无需保留不可达旧实现；
6. 增加无 Import Node、同模块聚合、多 Scope 和目标歧义测试。

完成记录：`MaterializeContext` 仅负责 manifest Module 与 workspace 上下文；模块投影按 Scope 批量读取 source owner，按 binding language 限定 manifest ecosystem 后使用最长模块路径匹配，并对同一 File/Module 关系保留最早 import site。唯一目标生成 resolved 边，同路径多版本、多目标和缺失目标保留规范 unresolved 端点与候选证据。所有该投影生成的边携带专属 provenance，持久化阶段按完整 `EdgeKey` 对账，能够删除 import、版本或位置变化遗留的旧边。SQLite 在 `WithContextReadSession` 事务内读取 binding、节点和旧边；内存后端在 Phase 2 resolution coordinator 临界区读取；两者均在读取完成后应用原子 mutation。项目不迁移旧图，升级后通过完整重建建立 provenance 所有权边界。

测试命令范围：`go test ./enrich/modulelink ./enrich/tsaliaslink ./indexer`。

退出条件：无 Import Node 时仍能稳定生成聚合模块依赖；重复投影零变更，删除或修改 import 后不残留旧的 modulelink-owned 边，Memory/SQLite 输出一致。

### WP3：binding 驱动 imports/re_exports 投影

实施状态：已完成。Phase 2 从冻结 binding snapshot 构造并对账投影，目标采用 canonical owner，边身份包含 `ImportSiteID`。

前置依赖：WP1、WP2 完成。

主要文件：

- `codeindex/enrich/importlink/files.go`、`relative.go`、`snapshot.go`、`file_index.go`；
- `codeindex/enrich/importlink/*_test.go`；
- `codeindex/enrich/tsaliaslink/resolve.go`、`resolve_path.go`；
- `codeindex/indexer/phase2_resolve.go`。

实施步骤：

1. importlink 从冻结的 binding snapshot 构造语句级投影，不再遍历 Parser 原始导入边；
2. 将本地相对路径、workspace、Go module、TS alias、外部模块和 include 解析收敛到同一状态规则；
3. resolved 指向 canonical owner，ambiguous/unresolved 指向规范 `ToNode`；
4. 同一 `ImportSiteID + import path` 只产生一条 `EdgeImports`；re-export 按 imported/exported symbol 独立投影，不按语句折叠；
5. 投影边保存来源位置、`ImportSiteID`、resolution state 和候选证据，但不保存 alias 权威；
6. 为 `EdgeImports` 增加包含 `ImportSiteID` 的 relation-specific 身份测试，不改动其他边类型；
7. 迁移期对比新旧投影结果，差异必须分类并固化为测试。

测试命令范围：`go test ./enrich/importlink ./enrich/tsaliaslink ./indexer`。

退出条件：Parser 原始导入边不再是 Phase 2 输入，重复 binding 不产生重复边。

### WP4：Resolver 与 crossrepo 完全 binding 化

实施状态：已完成。调用解析、可达性和跨仓库流程不再以 `EdgeImports` 为语义输入，并增加静态守卫。

前置依赖：WP1 目标单元查询稳定；WP3 可提供仅用于图展示的最终关系。

主要文件：

- `codeindex/resolver/calltarget/edge_resolution.go`、`resolution_run.go`、`candidate_filtering.go`；
- `codeindex/resolver/calltarget/import_*_resolution.go`、`scope_binding_resolution.go`；
- `codeindex/resolver/crossrepo/resolve.go`、`workspace.go`、`graph_path.go`；
- resolver passes 中所有 `EdgeImports` 消费点；
- `codeindex/enrich/tsaliaslink/resolve.go`。

实施步骤：

1. 按 alias、reachable unit、imported symbol、receiver、re-export、crossrepo 顺序迁移；
2. 统一读取 `TargetUnitID/CandidateUnitIDs`，禁止从边 Meta 恢复路径或 alias；
3. ambiguous 只进入候选证据，不升级 confirmed；
4. 保留 semantic 不可用时 AST binding 驱动的 unresolved/potential 结果；
5. 增加无 `KindImport`、无 `EdgeImports` 输入的 Resolver 集成测试；
6. 增加静态守卫测试，扫描 Resolver 生产代码中的禁用依赖。

测试命令范围：`go test ./resolver/calltarget ./resolver/crossrepo ./resolver/...`。

退出条件：移除导入节点和导入边输入后，调用/类型解析结果不退化。

### WP5：增量、shadow 与 revision 原子化

实施状态：已完成。增量依赖已删除导入边回退，binding 与投影继续纳入既有 shadow/commit 和 revision 边界。

前置依赖：WP0 特殊 binding 覆盖通过，WP3 投影稳定，WP4 不再依赖导入边。

主要文件：

- `codeindex/indexer/incremental_dependencies.go`；
- `codeindex/indexer/shadow.go`、`shadow_import_bindings_test.go`、`shadow_test.go`；
- `codeindex/indexer/phase2_resolve.go`；
- scoped writer、删除清理、analysis contract 和 revision 相关文件。

实施步骤：

1. 仅以 binding 的目标和候选构建反向依赖；
2. 删除 `incrementalImportEdges` 对 `EdgeImports`/`EdgeReExports` 的语义回退；
3. changed file 更新按“替换 binding → 解析 → 删除旧投影 → 写新投影 → 重算聚合 → revision”执行；
4. 将全过程纳入同一 shadow/commit 边界；
5. 校验文件、Scope、Repo 删除时 binding、候选、投影和聚合关系同步清理；
6. 增加失败注入、回滚、快照隔离和全量/增量 parity 测试。

测试命令范围：`go test ./indexer -run 'Incremental|Shadow|Import|Projection'`，随后运行 `go test ./indexer`。

退出条件：全量与增量输出一致，失败提交不暴露混合快照。

### WP6：Parser 与查询切换

实施状态：已完成。Parser 直接生成 `ImportBindingFact`，不再产生临时 Import 图事实；indexer 直接持久化 Parser 最终结果，无 Import Node 过滤补救层。

前置依赖：WP0–WP5 全部退出条件通过。

主要文件：

- `parser/languages/*/imports*.go`、各语言 extractor/handler 和对应测试；
- `parser/languages/import_binding_contract_test.go`；
- `mgsast/graphprov/models.go`、`provider.go`、`sqlite/provider_batch.go`；
- `mgsast/webui/import_routes.go`、图过滤路由与前端默认过滤配置。

实施步骤：

1. 逐语言删除普通 `KindImport`、`File -> contains -> Import` 和 Parser 最终导入边生成；
2. 保留 binding、调用候选、动态标记和 re-export 语法事实；
3. 更新 Parser 契约测试，显式断言持久化 Import Node 为零；
4. 保持现有 binding 分页/分组 API，补齐虚拟 Import 视图的 `ViewOnly` 契约（仅在确有 UI 需求时实现）；
5. 默认图隐藏低价值 `imports`，但允许显式查询；
6. 运行代表性多语言数据库重建并比较解析质量。

测试命令范围：parser 全量测试、`go test ./graphprov/... ./webui/...`，以及代表性 fixture 集成测试。

退出条件：持久化图中普通 Import Node 为零，导入详情功能保持完整。

### WP7：规范、契约和存量清理

实施状态：已完成。`EdgeImports`/`EdgeReExports` 已从持久化图契约和 Phase 2 删除，导入关系仅作为 binding 派生的查询视图存在。

前置依赖：WP6 切换完成且质量基线无退化。

主要文件：

- `代码解析图谱开发规范.md`（各 WP 行为切换时同步更新，WP7 只做最终核对）；
- `parser/basetypes/edge_semantic_contract.go`、`edge_key.go`、`relation_descriptor.go`；
- `parser/basetypes/const_import.go` 和相关契约测试；
- graph audit、Memory/SQLite backend 和 analysis contract；
- modulelink/importlink/Resolver 中保留的迁移对照代码；
- 仅服务普通 Import Node 的测试和文档。

实施步骤：

1. 核对各 WP 已同步更新 Parser P0、ImportBinding 权威、导入边端点和 Phase 2 顺序；
2. 明确 Import alias 只属于 binding；通用 `Edge.Alias` 仅保留为其他关系的证据字段，不参与边身份；
3. 删除 `collectImportNodes`、旧 importlink 边重写入口和 Resolver 旧读取路径；
4. 更新 graph audit、relation family、缓存/analysis contract 版本；
5. 验证 Memory/SQLite 节点、边、候选和排序一致；
6. 运行全量测试、`go vet`、`git diff --check`，最后统一重建开发数据库。

测试命令范围：各子仓库完整测试与静态检查；按仓库分别执行，避免跨 module 混跑。

退出条件：不存在双重权威或旧格式兼容分支，所有验收标准通过。

依赖顺序：`WP0 -> WP1 -> WP2 -> WP3 -> WP4 -> WP5 -> WP6 -> WP7`。每个工作包可拆成独立提交，但必须在退出条件满足后才进入下一切换点。

### 10.1 建议提交拆分

1. `test(parser): lock import binding coverage matrix`；
2. `fix(parser): complete special import binding facts`；
3. `feat(graphquery): add canonical import owner projections`；
4. `refactor(modulelink): project dependencies from bindings`；
5. `refactor(importlink): project import relations from bindings`；
6. `refactor(resolver): remove import edge context recovery`；
7. `refactor(indexer): make import reprojection atomic`；
8. `refactor(parser): stop persisting ordinary import nodes`；
9. `refactor(webui): consume binding import views`；
10. `docs(graph): finalize import binding authority contract`。

### 10.2 每个工作包的共同检查

- 先运行受影响包的定向测试，再运行所属 module 的完整测试；
- 对比 resolved/ambiguous/unresolved、calls 解析率及边数量，不以“测试通过”替代质量对比；
- 检查 Scope/Project/Repo 隔离和稳定排序；
- 执行 `git diff --check`，确认未混入无关子仓库改动；
- 只有退出条件通过后，才删除上一阶段的迁移对照路径。
- 每个 WP 在行为切换的同一提交中更新对应规范和契约测试，WP7 不承接延迟的语义决策。

## 11. 文档一致性检查

- 权威唯一：binding 保存名称和解析状态，关系只表达图语义；
- 顺序闭合：先上下文和 binding 解析，后关系与模块依赖投影；
- 删除门槛明确：特殊 binding 覆盖、Resolver 脱边、增量原子性均先于 Parser 删节点；
- 复用现状：沿用 `graphquery/importbinding`、GraphProvider 和 WebUI 已有能力；
- 规范冲突可追踪：Parser P0、导入 Alias、端点和身份规则随对应 WP 同步切换，WP7 最终核对；
- 回滚边界明确：开发阶段以提交和数据库重建回退，不引入运行时双写兼容。

## 12. 收尾问题与逐项修复台账

> 规则：每完成一项立即更新状态、修改记录和验证结果，不在最后集中补记。

| 编号 | 问题 | 解决方案 | 状态 |
|---|---|---|---|
| F1 | Scope 与 Unit owner 索引使用局部字符串键，存在跨 workspace/repo/project 碰撞 | 统一使用完整 `CodeScope + UnitID` 复合身份，并增加隔离测试 | 已完成 |
| F2 | Parser 仍以 Import Node/Edge 作为内部后处理输入 | 以 `ImportBindingFact` 及只读索引作为唯一导入事实，迁移内部消费者后停止生成普通 Import 图实体 | 已完成 |
| F3 | 旧 `ResolveImports`、importlink 和 tsaliaslink 边解析入口仍可调用 | 删除旧入口、边扫描实现和旧契约测试，只保留 binding 投影与路径解析 | 已完成 |
| F4 | Resolver 能力降级、增量路径猜测和边式测试仍未完全退出 | 显式传递 binding reader；目标/候选 Unit 优先；测试改用 binding；加强静态守卫 | 已完成 |
| F5 | shadow/revision、删除清理、parity 和全量验收不足 | 增加失败回滚与隔离测试，完成四模块测试、vet、diff 检查 | 已完成 |

### F1 修复记录

- 验收：不同 workspace/repo/project 即使复用相同 ScopeID 或 UnitID，也不得互相覆盖或建立可达关系。
- 完成：scope snapshot 去重改用完整 `CodeScope`；文件 owner 改用 workspace、repo、project、scope、unit 复合键。
- 验证：`go test ./graph/graphquery/importbinding ./resolver/crossrepo ./resolver/passes -count=1` 通过；隔离测试覆盖同 ScopeID、同 UnitID、不同 repo。

### F2 修复记录

- 验收：Parser 最终 `ExtractionResult.Nodes/Edges` 中普通 Import Node、对应 contains 和 `EdgeImports` 均为零；C/C++ 标准库调用分类保持不变。
- 2026-09-12 审计：最终边界切换的契约测试通过，但 Parser 全量测试确认 11 个语言包及 testdata-parser 仍有旧 Import Node/Edge 断言。为保持工作树绿色，未保留半完成切换；后续顺序调整为“迁移内部消费者与旧测试 → 切换 Parser 输出边界 → 删除 indexer 过滤器”。
- 2026-09-12 进展：共享 framework 后处理已停止扫描和删除 `EdgeImports`；框架自动导入不再通过修改导入图表达，未解析调用/引用抑制逻辑保持不变。
- 2026-09-12 进展：C 与 C++ include 测试已从 Import Node/Edge 契约迁移为完整 `ImportBindingFact` 路径与类型断言。
- 2026-09-12 进展：Go 普通导入、alias 和 workspace 分类测试已迁移到 `ImportBindingFact`。
- 2026-09-13 进展：JavaScript、TypeScript 的 default、named、namespace、require alias 测试已迁移到 binding；普通 ESM binding 补齐 `ModuleClass`。
- 2026-09-13 复核：11 种语言中 C、C++、C#、Go、Java、JavaScript、Kotlin、TypeScript 共 8 种已完成旧正向 Import Node/Edge 测试迁移；PHP、Python、Rust 共 3 种尚待迁移。所有语言当前仍保留解析期临时 Import 图发射，因此 F2 尚未达到最终输出零 Import 实体的退出条件。
- 2026-09-12 修复：Go binding 现直接保存 ParserContext 归类后的 `ModuleClass`，不再只有临时 Import Edge 携带 workspace/dependency 分类。
- 2026-09-13 进展：Java、Kotlin、C# 的普通导入、alias 与模块分类测试已迁移到 binding；三种语言的 binding 补齐 `ModuleClass`，C# 同时补齐 provenance。
- 2026-09-13 完成：PHP、Python、Rust 的正向 Import Node/Edge 测试和 testdata-parser 契约已迁移到 binding；三种语言 binding 补齐模块分类与 provenance。
- 2026-09-13 完成：Parser finalize 统一剥离普通 Import Node、`EdgeImports` 及其 contains 边；11 种语言契约验证最终结果零普通 Import 图实体。Indexer 临时持久化过滤器已删除，图写入直接使用 Parser 最终结果。

### F3 修复记录

- 验收：生产代码不存在从 Parser 导入边重新解析路径、alias 或目标的入口。
- 2026-09-13 进展：删除 `enrich.ResolveImports`、旧 importlink 路径/文件/外部依赖边解析器及 tsaliaslink 边重写器；保留 binding 投影、协调逻辑与 `ResolveBindingLogicalPath` 纯路径能力。
- 2026-09-13 完成：静态检索仅剩 binding 目标映射 `graphquery/importbinding.ResolveFileImports`，不存在旧边解析入口；enrich、importlink、modulelink、tsaliaslink、calltarget 与 passes 测试通过。

### F4 修复记录

- 验收：删除全部投影导入边后，Resolver 与增量结果保持一致；缺失 binding reader 必须显式失败或由组合根正确适配。
- 2026-09-13 进展：跨包调用守卫缺少 binding snapshot 能力时改为显式返回能力错误，不再静默退化成本地目录闭包。
- 2026-09-13 修复：`scopedWriter` 显式转发 binding snapshot reader，避免组合根包装后丢失能力；底层确实不支持时仍返回明确错误。
- 2026-09-13 进展：增量依赖优先使用 `TargetUnitID/CandidateUnitIDs -> FilePath` 权威映射；仅 binding 尚无目标 Unit 时保留解析前的精确路径回退。
- 2026-09-13 进展：删除 calltarget 中对 `EdgeImports` 的特殊跳过及废弃 Import 端点解析函数；静态守卫改用 Go AST 检查 Resolver 对 Import 边的查询调用，避免字符串格式变化绕过检查。
- 2026-09-13 完成：Resolver 全包测试通过；增量真实 TS 链路测试验证 binding Unit/路径依赖可传递扩展，scoped writer 不再丢失 snapshot 能力。Resolver 生产代码不存在 Import 边查询，保留的 Import 边测试仅覆盖 binding 派生投影展示，不构成语义依赖。

### F5 修复记录

- 验收：失败提交不暴露混合快照；全量/增量和 Memory/SQLite 输出一致；四模块门禁完成。
- 2026-09-13 修复：移除 indexer 边界测试中“普通导入必须物化 Module Node”的旧假设，改为直接验证被保留源文件的 binding，排除的测试文件不得产生图或 binding 污染。
- 2026-09-13 完成：现有 shadow binding 提交/回滚、删除清理、projection revision、Memory/SQLite parity 与增量原子性测试全部纳入 codeindex 全量并通过；无需再新增重复测试。
- 2026-09-13 验收：workspace 四模块编译回归和完整测试全部通过，WebUI 构建、edge emitter/graph edge read 静态检查、四模块 `go vet ./...`、各工作树 `git diff --check` 均通过。

## 13. 完成后复审任务

| 编号 | 任务 | 状态 |
|---|---|---|
| R1 | 恢复 TS alias Phase 0 cache 覆盖，并核对旧路径解析场景是否已有 binding 等价测试 | 已完成 |
| R2 | 删除 11 种语言 Parser 内部临时 Import Node/Edge 生成及 finalize 补救层 | 已完成 |
| R3 | 明确并收紧 `EdgeImports` 派生投影契约，验证删除投影不影响 Resolver | 已完成 |
| R4 | 清理 Import 图遗留基础设施与无效分支 | 已完成 |
| R5 | 执行覆盖率、规模、差异和 workspace 完整门禁 | 已完成 |

### R1 修复记录

- 2026-09-13 完成：恢复 Phase 0 预加载与 cache 复用测试，不再构造或重写 Import 边。
- 等价覆盖：TS/JS 目录 index 与相对路径由 `code_unit_test.go` 覆盖；C/C++ header identity、候选 Unit 和 ambiguous binding 由 code unit、graphquery/importbinding 及 Memory/SQLite binding 测试覆盖。已删除的旧 importlink 测试属于被移除边解析实现，不恢复其旧 API 契约。

### R2 修复记录

- 2026-09-13 完成：C、C++、C#、Go、Java、JavaScript、Kotlin、PHP、Python、Rust、TypeScript 共 11 种语言均直接生成 `ImportBindingFact`，不再生成普通导入或重导出的 Import Node/Edge。
- 2026-09-13 完成：删除 `ExtractionResult.RemoveOrdinaryImportGraph` 及 Pipeline finalize 调用，Parser 边界从“生成后过滤”收紧为“源头禁止生成”；11 个语言包测试通过。

### R3 修复记录

- 2026-09-13 最终修正：`EdgeImports`/`EdgeReExports` 不再进入 Phase 2 或持久化图；展示/导航关系由 `graphquery/importbinding.ProjectRelations` 即时派生。
- 2026-09-13 完成：Resolver 静态守卫继续禁止查询 `EdgeImports`；本地与外部别名解析测试移除投影边后仍仅依赖持久化 binding 完成解析。
- 2026-09-13 补充完成：re-export 递归也已迁移到 `BindingKind=re_export`；命名、通配、扩展名歧义、多源歧义与循环测试不再构造 Import/ReExport 投影边，静态守卫同时禁止 Resolver 查询 `EdgeImports` 和 `EdgeReExports`。

### R4 修复记录

- 2026-09-13 完成：删除 Parser 的临时 import classification metadata 包及 NodeEmitter 桥接；从语法声明、通用符号端点和关系契约中移除 Import Node。
- 2026-09-13 补充完成：项目处于开发阶段，不保留 Import Node 或 Import Edge 存量数据库支持。已删除 `KindImport`、`EdgeImports`、`EdgeReExports` 常量及相关端点、关系描述、Phase 2 投影与调和代码；旧数据库须重建。
- 2026-09-13 补充完成：清理 mgsast WebUI 未解析目标标签和集成测试中的最后两个 `KindImport` 消费点；模块依赖源改为 File，节点类型统计不再声明 `import` 为有效类型。
- 2026-09-13 验证：活跃 Go 源码 `KindImport` 引用为零；Parser、Codeindex、Semantic、mgsast 四模块全量测试和 `go vet ./...` 通过，WebUI 生产构建通过，`git diff --check` 无格式错误。Semantic 测试需以 `GOWORK=off` 运行以隔离当前工作区配置；`codeindex/_references` 为外部参考快照，不属于生产构建与清理范围。

### R5 验收记录

- 2026-09-13 完成：workspace 四模块编译回归、Parser/Semantic/Codeindex/Mgsast 全量测试、WebUI 构建、edge emitter 与 graph edge read 静态检查全部通过。
- 2026-09-13 完成：四模块 `go vet ./...` 和各工作树 `git diff --check` 通过；测试产生的 `go-tmp` 临时目录已清理。
- 2026-09-13 覆盖率：11 个语言包为 64.5%–75.6%，`languages/langutils/imports` 为 86.8%，Parser Pipeline 为 81.3%，ImportLink 为 73.1%，Resolver CallTarget 为 79.5%，Indexer 为 78.2%。
- 2026-09-13 规模检查：本阶段新增的 Phase0 测试及导入投影实现均未形成超大生产文件；超过 400 行的已修改文件均为既有综合测试或历史 implementation notes，未因本阶段继续扩张职责。

## 14. Import Edge 最终移除（阶段 1–7）

| 阶段 | 实施结果 | 状态 |
|---|---|---|
| 1 | 修复 modulelink binding 分组的完整 CodeScope 身份；Import alias 不再作为持久化边身份 | 已完成 |
| 2 | 新增 `graphquery/importbinding.Relation` 与 `ProjectRelations` 非持久化视图 | 已完成 |
| 3 | 文件摘要和 Go 审计能力改读 binding；WebUI 图边默认过滤移除 imports | 已完成 |
| 4 | 索引集成回归断言持久化图无 `imports/re_exports`，binding 查询仍可用 | 已完成 |
| 5 | 删除 Phase 2 Import/ReExport 投影、查询和 reconciliation | 已完成 |
| 6 | 删除持久化边常量、语义契约、关系描述、端点白名单及存储导向测试 | 已完成 |
| 7 | 查询层保留 relation kind；旧数据库要求重建；执行编译、测试、vet、格式门禁 | 已完成 |

### 阶段实施记录

- 阶段 1：`modulelink` 分组键由单独 ScopeID 改为 workspace/repo/project/scope 复合键，并增加碰撞回归。
- 阶段 2：普通 import 按完整 scope + file + site + path 去重；re-export 保留 imported/exported name 粒度和稳定排序。
- 阶段 3：`FileSummaryResult.Imports` 改为 binding 派生 DTO；`GoCapability.ExtractRelations` 改用 `ListImportBindings`。导入详情页原本已直接使用 binding，无需二次迁移。
- 阶段 4：Parser 11 种语言继续输出 binding，索引集成测试同时验证 binding 非空和旧 Import/ReExport 边为零。
- 阶段 5：删除 `enrich/importlink` 的投影与 reconciliation 文件，并从 `phase2_resolve.go` 删除相关读写。
- 阶段 6：删除 `EdgeImports`、`EdgeReExports` 及其 dedup、flow、descriptor、endpoint、SQLite 专用身份测试；Resolver 静态守卫保留字符串检查以防旧依赖回流。
- 阶段 7：workspace 编译、WebUI 构建、Parser/Semantic 完整测试通过；Codeindex 与 mgsast 完整测试各发现一个已修复的测试迁移遗漏，并完成失败包定向复测。四模块 `go vet` 与各工作树 `git diff --check` 通过。

## 15. 2026-09-13 完成后复审修复（1–7）

| 编号 | 修复 | 状态 |
|---|---|---|
| 1 | 恢复被误覆盖的 `implementation-notes.md` 历史并追加本次决策 | 已完成 |
| 2 | FileSummary 按过滤后的全部完整 scope 查询 binding，再统一投影 | 已完成 |
| 3 | Go Audit 根据 SymbolID 所属文件/scope 或显式 FilePath 限定 binding 查询，并区分 re-export | 已完成 |
| 4 | 质量基线通过 `ProjectRelations` 统计 relation，同时保留原始 binding 数 | 已完成 |
| 5 | 删除用 Call Edge 冒充 Import Edge 的 Alias 存储测试；非 Import Edge 的既有身份语义不变 | 已完成 |
| 6 | 更新 Parser、Indexer 与管线文档中的现行旧 Import Edge 契约 | 已完成 |
| 7 | 增加多 scope、SymbolID/FilePath 过滤、re-export 和 relation/binding 计数回归；执行最终门禁 | 已完成 |

验收记录：完整 workspace 测试（非 short、`-count=1`）通过；WebUI 生产构建、编译回归、静态边检查和四模块 `go vet ./...` 通过；生产 Go 代码不存在 `KindImport`、`EdgeImports`、`EdgeReExports`、`BuildBindingEdges` 或 `ReconcileBindingEdges` 引用。

## 16. 查询关系语义收敛（问题 1–6）

| 编号 | 修复 | 状态 |
|---|---|---|
| 1 | 在 `parser/basetypes/importrelation` 建立存储中立的唯一投影规则，Codeindex、Audit 和质量基线复用 | 已完成 |
| 2 | 普通 import 采用 site 级 relation，清空单 binding 名称并确定性合并目标、候选和解析状态 | 已完成 |
| 3 | re-export 保持符号 binding 粒度；冲突目标汇总为 ambiguous，禁止 first-wins | 已完成 |
| 4 | FileSummary 对未限定且匹配多个 scope 的同路径请求返回 `ErrAmbiguousScope` | 已完成 |
| 5 | Audit 输入增加完整 scope；SymbolID 使用所属 scope；Import Relation 的 From 使用 File Node ID | 已完成 |
| 6 | Import Relation 纳入 FileSummary 扫描预算和截断统计 | 已完成 |

最终门禁状态：完整 workspace 测试（非 short、`-count=1`）、四模块 `go vet ./...`、旧边符号静态扫描、文件与包规模检查、差异检查均已通过。

## 17. 提交后完整性复审修复

| 编号 | 修复 | 状态 |
|---|---|---|
| 1 | 所有持久化 ImportBinding 强制提供 `ResolutionSource` 和 `ImportSiteID`，不保留旧数据兼容入口 | 已完成 |
| 2 | 共享 relation 投影的分组与排序身份加入 `Language`，禁止跨语言聚合 | 已完成 |
| 3 | Go Audit 未通过 SymbolID 锁定范围时统一拒绝跨 scope 查询 | 已完成 |
| 4 | 删除生产代码中的 `ProjectBindingDependencies` 全图替换入口，仅保留显式 Build/Reconcile 流程 | 已完成 |
| 5 | Go Audit 检测相同完整 scope/path 对应多个 File Node ID 的一致性错误 | 已完成 |

门禁状态：Parser、Semantic 在完整 workspace 门禁中通过；Codeindex 全量 2995 项、mgsast 全量 3749 项测试通过；四模块 `go vet ./...`、静态检查和差异检查通过。

## 18. 旧数据库与作用域兼容清理

| 编号 | 修复 | 状态 |
|---|---|---|
| 1 | SQLite Schema 最终升至 11：版本 10 建立 ImportBinding 精确契约，版本 11 固化 scoped 模式与事务写入边界；旧版本统一返回 `rebuild required` | 已完成 |
| 2 | `import_bindings` Schema 契约覆盖全部权威列，缺少 `import_site_id` 等字段时启动即失败 | 已完成 |
| 3 | `import_site_id`、`resolution_source` 移除空字符串默认值，完整性检查拒绝存量空值 | 已完成 |
| 4 | SQLite 当前 Schema 保留纯无作用域通用 Store 模式；一旦存在 Scope 注册或非空 Scope 引用，拒绝混入无作用域数据 | 已完成 |
| 5 | 删除未使用且会放行无作用域旧图的 `ValidateScopedGraphSnapshot` | 已完成 |
| 6 | Seed 与 method-dispatch 的 workspace/repo/project/scope 匹配改为严格相等；未知 Language 仍保留独立兼容语义 | 已完成 |
| 7 | `ImportSiteID` 在 parser 创建后保持稳定，authority enrichment 只更新 `ResolutionSource`，禁止按当前来源重算身份 | 已确认，无需改码 |
| 8 | 将 `import_binding_unit_candidates` 表、全部列和复合主键纳入启动 Schema 契约 | 已完成 |
| 9 | ImportBinding 身份完整性检查与写入校验统一使用去空白语义，拒绝纯空白值 | 已完成 |
| 10 | 启动时验证每条 `code_scopes` 身份，并核对 Node、ImportBinding 与候选旁表的完整 Scope 元组 | 已完成 |
| 11 | 将 file mtimes、repo index state、constant values 和 ref facts 纳入 Scope 引用完整性检查 | 已完成 |
| 12 | 增加候选旁表缺列、错误复合主键及 ASCII/Unicode 空白身份回归 | 已完成 |
| 13 | 禁止已有无作用域持久化事实的 SQLite Store 隐式切换为 scoped 模式；Memory 工作图仍允许暂存混合事实，最终发布边界保持严格 | 已完成 |
| 14 | SQLite 节点批量写入、ImportBinding 替换和 RepoIndexState 写入将 Scope 注册纳入同一事务，提交后再发布内存模式 | 已完成 |
| 15 | 普通 `Open` 仅执行固定成本的 Schema、版本和模式探测；Scope 身份及候选旁表完整性检查改由 `OpenValidated` / `OpenReadOnlyValidated` 或 `ValidateScopeIntegrityContext` 显式触发 | 已完成 |
| 16 | 增加普通打开与全量验证打开的 5000 节点对比基准及损坏数据库显式验证回归 | 已完成 |
| 17 | 原子重定向与 Shadow Load 的节点、ImportBinding、Metadata 写入全部接入 scoped 模式检查 | 已完成 |
| 18 | Shadow 事务跟踪待提交模式，只有成功提交后才发布 `scopedMode` / `unscopedMode`，失败或中止统一清理 | 已完成 |
| 19 | Shadow 边写入补齐持久化边及 scoped endpoint 校验，禁止绕过普通批量写入契约 | 已完成 |
| 20 | Shadow 成功提交后只推进一次 projection revision；失败或中止不推进，并增加回归测试 | 已完成 |
| 21 | 收窄显式验证 API 的文档表述：它校验 Scope 身份与 JSON 候选旁表，不宣称覆盖全部节点/边语义 | 已完成 |
| 22 | 增加单节点事务写入基准；100 次观测约为无作用域 24.06 μs/op、scoped 90.82 μs/op，当前无需引入双写入路径优化 | 已完成 |
| 23 | Shadow Sidecar 写入要求 Scope 已在同一事务中注册，校验 workspace/repo 元组并纳入 scoped 模式跟踪，拒绝无作用域或混合模式旁表 | 已完成 |
| 24 | Shadow 成功、暂存失败、提交失败和主动中止统一清理事务、语句及 pending mode 状态 | 已完成 |
| 25 | Shadow Sidecar 与普通旁表写入统一规范化文件路径，非法路径触发整笔 Shadow 回滚 | 已完成 |
| 26 | 补齐本轮新增生产函数的英文职责注释，并将超限 Scope/Shadow 测试按职责拆分 | 已完成 |
| 27 | 将超限 `store.go` 机械拆分为打开生命周期、Schema 契约、编解码、写入、边更新、清理、统计和 Shadow 生命周期文件，不改变包 API 与依赖方向 | 已完成 |
| 28 | 删除 SQLite Meta JSON 中无生产者/消费者的旧指标、覆盖率、响应结构和时间戳类型适配；提升列清单仅保留 signature、visibility、doc | 已完成 |

边界说明：无作用域图是 Memory/SQLite Store 的当前通用模式，不是旧 Schema 兼容入口，因此当前版本数据库可以稳定重开。空 SQLite Store 可以选择 scoped 模式；一旦持久化无作用域事实，则禁止再切换，避免产生当前进程可用但无法重开的数据库。Memory Graph 是非持久化工作图，可暂存混合事实，但最终发布校验仍执行严格 scoped 契约。生产 scoped 数据库必须保持完整身份一致且不得混入无作用域记录。普通打开信任当前 Schema 的事务写入契约，只做低成本模式探测；运维诊断、异常来源数据库和完整性门禁显式校验 Scope 身份与候选旁表。该入口不是全部节点/边业务语义的通用审计器。

最终验收：workspace 快速与完整测试（均禁用测试缓存）通过，编译回归、静态边检查、WebUI 生产构建、Codeindex `go vet ./...` 和 `git diff --check` 通过。
