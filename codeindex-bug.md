# codeindex 问题清单

> 复核日期：2026-08-13
> 说明：本文只保留当前仍需处理的问题。已经修复或已建立质量门的问题移入文末历史记录，避免与当前待办混淆。
> 相关记录：`implementation-notes.md`、`testdata-indexer/implementation-notes.md`

## 当前仍存在的问题

### A6. Contract 注册表重建开销

**状态**：设计取舍，尚未优化

Phase 3 的契约匹配会根据当前正确性优先策略重建 `resolver/contracts` 注册表，并遍历图中的 `KindContract`
节点。对于百万级节点图，这会产生额外的全图扫描和注册开销。

**影响**：大仓库重复索引或重复执行契约匹配时，Phase 3 的耗时和内存占用可能增加。

**后续方向**：在不改变契约匹配结果的前提下，引入增量注册、按仓库或版本缓存，或者仅对受影响的契约节点重建。优化前需要补充大图基准，避免用缓存换来跨仓库状态污染。

### F5. 未支持语言

**优先级**：P2

`dart`、`groovy`、`ruby`、`scala` 当前仍标记为 unsupported，尚未提供完整的包名提取、导入解析和关系构建能力。

**影响**：这些语言的本地导入和类型关系无法获得与已支持语言相同的解析质量，相关边可能缺失或只能保留为低置信度的 external
fallback。

**后续方向**：分别补充语言 extractor、包/模块索引和本地导入解析，并为每种语言增加硬编码测试夹具和跨文件关系测试。完成前应继续在测试报告中明确标记
unsupported，不应将其当作已修复问题。

## 已确认不是当前 Bug

### B1. Python 包名检测分支

Python 不使用 Go 风格的 `package` 声明。`__init__.py` 和普通 `.py` 文件当前统一通过目录推导包名，是当前索引模型的设计行为；原报告中“普通
Python 文件应读取 package 声明”的预期不成立。

后续如果需要支持 Python 的 namespace package、运行时模块搜索路径或别名导入，应作为独立能力需求设计，不能继续以 B1
作为现有逻辑缺陷追踪。

## 已修复问题历史

| 编号      | 修复内容                                                                                            | 当前证据                                          |
|---------|-------------------------------------------------------------------------------------------------|-----------------------------------------------|
| B2      | `shouldSkipDir` 对根目录使用 `rel == "."` 保护，隐藏根目录不会被误跳过。                                             | `precontext/projectindex` 实现与扫描测试             |
| B3      | 删除带隐式锁约定的 `rebuildOrderLocked`，排序重建留在 `ScanRepo` 的持锁范围内。                                        | `precontext/projectindex` 实现                  |
| B4      | 删除 `dependencies` 未使用的 `root` 参数。                                                               | `precontext/parserctx` 实现                     |
| B5      | `callerWorkspace` 缺少 `WorkspaceID` 和 `RepoPrefix` 时返回空值，不再把 `PkgName` 当作 workspace ID。          | `resolver/crossrepo` 实现与 implementation notes |
| B6      | `Indexer.Close` 增加幂等关闭、关闭状态和索引/关闭互斥保护。                                                          | `indexer/close_test.go` 与 indexer 实现          |
| B7      | `NodeResolver` 优先按 `WorkspaceID` 建立索引，缺失时才回退到 `RepoPrefix`。                                     | `separser/endpointresolve` 实现                 |
| B8      | 删除 `UnresolvedName` 的生产 stderr 调试输出。                                                            | `graph/repoutils` 实现                          |
| A1      | `PackageIndex` 增加 Rust、PHP、Kotlin、C# 以及 C/C++ include 风格路径索引；未支持语言仍由 F5 管理。                     | `testdata-indexer/implementation-notes.md`    |
| A2 / F1 | 本地文件解析先于 external fallback；C/C++ 本地 include 回归测试防止 external 覆盖本地结果。                             | `testdata-indexer` 质量门                        |
| A3 / F2 | 不确定的 synthetic external 边使用低置信度和 `ast_inferred`，并携带 `speculative`、`resolver_reason` 等元数据。       | resolver 质量测试                                 |
| A4      | 建立质量门，禁止把 `contains` 误用为指向 external module 的关系。                                                 | `testdata-indexer` 质量门                        |
| A5      | module link 使用按路径段回退的匹配器，避免每个 import 扫描全部候选模块。                                                  | `enrich/modulelink` 实现与测试                     |
| F3      | ambiguous fallback 记录 `candidate_count`、`candidate_ids`、`candidate_source` 和 `resolver_reason`。 | resolver、crossrepo、importlink 测试              |
| F4      | 查询侧使用 `states` 选择目标形态、使用 `origins` 选择证据来源；`OriginScore` 只用于展示和排序，未知选择器返回诊断。                     | `graph/graphquery`、`tools/query` 测试           |

## 复核边界

- 本次清理依据当前实现、已有回归测试和 `implementation-notes.md`，没有把“已建立质量门”继续列为待修复 Bug。
- `go test ./indexer` 曾出现长时间无输出的情况，因此不能用它作为完整测试通过的依据；需要验证时应优先运行针对性的测试。
- F5 是能力缺口，不代表所有语言的解析链路都存在同一个实现 Bug。
