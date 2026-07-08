# `internal/indexer` 与 `参考代码/indexer` 文件级对照报告

> 结论先行：当前版 `internal/indexer` 的定位是**只负责基于 graph 数据的索引、解析与持久化**。查询/检索不再由 indexer 提供，而是由用户直接对 SQLite 数据库进行操作完成。因而参考版中的 `search` / `query` / `trigram` / `vector` 等模块，在新定位下属于**刻意删除**，不应视为缺失实现。

## 对照原则

- “当前版文件 → 原版对应文件” 只列出当前版仍存在的文件。
- “保留/缺失/降级” 以**新定位**为准：只要不影响 graph 索引与持久化，就是合理裁剪。
- “运行影响” 只描述对索引流程、图数据落库、语义解析、契约提取等实际行为的影响。
- 查询能力不在 indexer 职责内；如需查询，应直接使用 SQLite / graph\_sqlite 的数据库能力。

## 文件级对照表

| 当前版文件                                           | 原版对应文件                                                                                                                                                      | 状态     | 对运行行为的实际影响                                                                                                                                          |
| ----------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `internal/indexer/indexer.go`                   | `参考代码/indexer/indexer.go`、`indexer_new.go`、`indexer_concurrency.go`、`indexer_passes.go`、`indexer_reindex.go`、`indexer_semantic.go`、`indexer_contract.go` 等  | 降级     | 保留全量索引主流程、并发解析、后置 pass、契约提取和图写入；缺失原版的全文检索构建、增量重索引总控、复杂全局调度与多阶段索引编排。实际结果是索引流程更短、更聚焦，输出直接落到 graph store / SQLite。                                     |
| `internal/indexer/config.go`                    | `参考代码/indexer/indexer_flags.go`、`indexer_Constants.go`、`indexer_types.go`、`indexer_vector.go`、`indexer_search.go`、`indexer_embedding.go` 等配置相关文件            | 降级     | 保留并发、文件大小/耗时限制、coverage 域、LSP/SCIP、contracts、crash 隔离等核心开关；缺失搜索、向量、Embedding、clones、workspace membership 等大量配置项。运行上意味着 indexer 不再关心检索索引参数，只关心图构建参数。 |
| `internal/indexer/result.go`                    | `参考代码/indexer/indexer_types.go`、`parse_errors.go`、`indexer_count.go`、`indexer_state.go`、`incremental_*` 相关结果类型                                              | 保留/降级  | 保留一次索引的统计结果、失败文件、跳过文件、耗时等字段；缺失原版更复杂的增量/检索相关结果。运行上仍可准确反映“索引了什么、跳过了什么、失败了什么”，但不再报告搜索构建状态。                                                             |
| `internal/indexer/doc.go`                       | `参考代码/indexer/indexer_docs.go`、`indexer.go`、`indexer_search.go`、`indexer_vector.go` 的能力说明                                                                   | 保留/降级  | 文档已经明确新定位是 graph 索引 + SQLite 持久化，并显式移除了 search/query/vector/trigram。运行行为不受影响，但它是当前模块职责边界的权威说明。                                                      |
| `internal/indexer/transform.go`                 | `参考代码/indexer/indexer_transform.go`                                                                                                                         | 保留     | 保留预处理流水线、BOM 剥离、外部命令变换、语言重映射和 shebang 探测。运行上仍会影响源码进入 parser 之前的字节内容，但不涉及检索能力。                                                                       |
| `internal/indexer/walk.go`                      | `参考代码/indexer/indexer_file.go`、`indexer_exclude.go`、`indexer_path.go`、`indexer_filter` 相关                                                                   | 保留/降级  | 保留文件遍历、语言识别、排除、大小限制、路径标准化等基础能力；缺失原版更复杂的增量目录状态、watcher 驱动的路径变更管线。运行上意味着当前版以“全量扫描”为主。                                                                 |
| `internal/indexer/coverage.go`                  | `参考代码/indexer/indexer_coverage.go`、`indexer_codeown.go`、`indexer_todo.go`、`indexer_check.go`、`indexer_commit.go` 等                                          | 降级     | 保留函数形状、类型形状、常量、并发、pubsub 等图域过滤；缺失 TODO、license、ownership 等域。运行上会减少图中的附加元数据，但不会影响主索引路径。                                                              |
| `internal/indexer/contracts.go`                 | `参考代码/indexer/indexer_contract.go`、`indexer_contract_modules.go`、`contract_import_resolve.go`、`contract_bridge.go`、`di_contracts.go` 等                      | 降级     | 当前版保留 HTTP/gRPC 合约提取和注册，但明显弱于原版的跨文件 handler、路由前缀、模块契约、DI 绑定、Spring 配置、bare type 消歧等能力。运行上意味着契约节点仍会落图，但复杂框架场景的精准度下降。                                 |
| `internal/indexer/dataflow.go`                  | `参考代码/indexer/dataflow.go`、`internal/others/dataflow/refine.go` 等                                                                                           | 保留/降级  | 保留数据流参数物化、arg/returns 边重写等图修正逻辑；缺失原版更广泛的跨模块数据流增强与更复杂的全局协调。运行上仍能把部分占位边转成可查询的 graph 关系。                                                               |
| `internal/indexer/prefixer.go`                  | `参考代码/indexer/indexer_repo_prefix.go`、`indexer_project_id.go`、`indexer_workspace.go`、`indexer_workspace_membership.go`、`multi_indexer_workspace_resolve.go` | 保留/降级  | 保留 repo 前缀、路径前缀和 workspace/project 元数据注入；缺失原版多仓库工作区成员解析、跨工作区依赖路由与更细的 repo 边界协调。运行上足以支撑共享 graph 中的命名隔离，但不提供原版完整的 workspace 语义。                       |
| `internal/indexer/shadow.go`                    | `参考代码/indexer/indexer_shadows` / `indexer_concurrency.go` / `indexer_buildsearchindex.go` 相关冷启动优化                                                           | 保留/降级  | 保留冷启动时的内存影子图交换和 bulk load 落盘优化；但当前版不再承载搜索索引和向量 sink。运行上仍会加速大仓库首次索引到 SQLite 的写入，但只优化 graph 数据，不优化检索构建。                                               |
| `internal/indexer/tsalias_resolve.go`           | `参考代码/indexer/multi_indexer_npmalias.go`、`indexer_resolvenpmalias.go`、`contract_import_resolve.go` 中的 TS 解析链路                                               | 降级     | 保留 TypeScript 路径别名解析框架，但当前实现仍有占位式行为：导入提取是空实现，引用边创建依赖文件级匹配。运行上表示“有接入点，但还没达到原版那种可用的精确消歧”。                                                             |
| `internal/indexer/tsaliasutil/resolver.go`      | `参考代码/indexer/multi_indexer_npmalias.go`、`indexer_resolvenpmalias.go`、`indexer_contract_import_resolve.go` 中的别名/模块解析                                        | 保留/降级  | 保留 tsconfig/jsconfig 别名收集与 module path 解析；缺失原版围绕合约消歧、re-export 跟踪、跨仓库多路复用的完整调用链。运行上对 TS/JS 项目的路径归一化仍有帮助，但不会自动补齐全部符号歧义。                              |
| `internal/indexer/example_sqlite_test.go`       | `参考代码/indexer/indexer_test.go`、`store_factory_e2e_test.go`、`vector_persist_test.go`、`should_index_for_search_test.go` 等示例/集成测试                              | 保留/降级  | 示例直接演示 SQLite 打开、索引、再用 SQL/DB API 查询图数据；这正符合当前定位。缺失原版围绕搜索、向量和检索回归的示例测试。运行上强调“数据库即查询入口”。                                                             |
| `internal/indexer/semantic_incremental_test.go` | `参考代码/indexer/semantic_incremental_test.go`、`incremental_resolve_test.go`、`multi_global_passes_test.go` 等                                                   | 保留/降级  | 保留语义增强相关回归测试，但当前测试重点已从“多阶段增量索引 + 检索索引”转向“语义增强后图数据是否正确入库”。运行上证明当前版仍关心图质量，不关心搜索质量。                                                                    |
| `internal/indexer/tsaliasutil/README.md`        | 参考版没有同名目录文档；更接近 `indexer_resolvenpmalias.go` / `contract_import_resolve.go` 的能力说明                                                                           | 保留     | 这是当前版新增的工具包说明，描述的是 TypeScript 别名解析辅助能力。运行上不产生逻辑影响，但能帮助维护者理解当前版的降级边界。                                                                                |
| <br />                                          | <br />                                                                                                                                                      | <br /> | <br />                                                                                                                                              |
| `internal/indexer/tsalias-集成方案.md`              | 参考版没有对应方案文档                                                                                                                                                 | 保留     | 属于迁移设计文档，说明 tsalias 接入思路；当前更像方案记录，不是运行时逻辑。                                                                                                          |

## 当前版已删除、原版存在但不再属于 indexer 职责的文件组

这些不是“当前版漏实现”，而是**按新定位刻意移除**：

| 原版文件组                                                                                                                                                    | 当前状态    | 对运行行为的实际影响                                                                                            |
| -------------------------------------------------------------------------------------------------------------------------------------------------------- | ------- | ----------------------------------------------------------------------------------------------------- |
| `indexer_search.go`、`indexer_buildsearchindex.go`、`indexer_bleve.go`、`indexer_vector.go`、`indexer_embedding.go`、`grep.go`、`search.go`、`internal/search/` | 刻意删除    | indexer 不再构建 BM25 / Bleve / 向量 / trigram 检索索引；运行上减少内存、CPU、磁盘写入，索引流程更专注 graph 落库。查询由 SQLite/DB API 完成。 |
| `clones.go`、`clone_incremental.go`、`clones_*` 测试                                                                                                         | 刻意删除    | 不再进行代码克隆检测与相似片段维护；运行上减少大规模比对成本，图中也不再有 clone 相关边。                                                      |
| `multi_indexer*.go`、`multi_watcher.go`、`watcher.go`、`poller.go`、`git_watcher.go`                                                                         | 刻意删除    | 不再提供多仓库实时监控、文件变更监听和全局协调索引；当前版主要面向一次性索引到 SQLite/graph。                                                 |
| `incremental_*`、`warm_restart_*`、`merkle_reindex.go`、`worktree*.go`                                                                                      | 刻意删除或弱化 | 不再维护原版那套复杂的增量状态、mtime 驱动重索引和工作树跟踪；当前版可更简单地按全量 graph 索引使用。                                             |
| `workspace_membership*`、`multi_indexer_workspace_resolve.go`、`indexer_workspace*.go`                                                                     | 刻意删除或弱化 | 不再承担完整 workspace 边界协调与跨工作区依赖解析；当前版仅保留必要的 repo 前缀/元数据注入。                                               |
| `indexer_codeown.go`、`indexer_todo.go`、`licenses`、`codegen`、`event_bus_synthesis.go`、`external_call_synthesis.go` 等增强模块                                  | 刻意删除或降级 | 图上的附加维度减少，索引更轻量；但主干代码关系、函数/类型/调用/契约仍可落图。                                                              |

## 运行行为总结

- 当前版 `indexer` 的职责已经收敛到：**扫描文件 → 解析 AST → 语义增强 → 关系边修正 → 图写入 SQLite/graph**。
- 参考版中的查询/搜索/向量/克隆/增量/监听等能力，已经从 `indexer` 职责中移出，不应在该模块里继续追求对齐。
- 对用户来说，最重要的变化是：**图构建在 indexer 完成，图查询在 SQLite 完成**；因此只要 graph 落库正确，查询就应交由数据库工具链处理。
- 当前版最明显的功能降级点集中在 `tsalias_resolve.go`、`contracts.go`、`coverage.go`，它们都保留了核心入口，但比原版少了更深的跨文件/跨仓库/跨语言消歧能力。

## 结论

- 如果目标是“构建并持久化可查询的 graph”，当前版已经覆盖主链路。
- 如果目标是“复刻参考版完整平台”，那会偏离当前定位，因为 search/query/vector/clones/watcher/incremental 已经不再属于 `indexer`。
- 所以这份对照表的判定标准是：**只要不影响 graph 索引与 SQLite 存储，就应视为合理裁剪，而不是缺陷。**

