# codeindex 活跃任务清单

> 最后评审：2026-07-26

本文件只记录 codeindex 自身任务。mgsast 由其他开发者维护，其后续审计规则任务记录在 `TODOLIST-mgsast.md`，当前不得修改 mgsast 代码。MCP 尚在开发，不要求保持现有工具兼容性。

## 职责边界

codeindex 负责：源码索引、语义图存储、符号查询、规则无关的调用路径和数据流路径、预算及截断证据。

mgsast 负责：规则加载、source/sink/sanitizer、漏洞分类、严重度、finding、SARIF 和审计结论。

依赖方向必须保持 `mgsast -> codeindex`，禁止 codeindex 依赖 mgsast，也不抽取需要双方同步修改的共享包。

## 优先级

| 任务 ID | 优先级 | 功能 | 作用 | 决策 | 代码量 |
|---|---|---|---|---|---|
| SCALE-P1-003 | P1 | 查询预算与截断协议统一 | 保证大仓库查询有界且结果可解释 | 查询协议稳定后实现 | 中 |
| OPS-P2-004 | P2 | 查询性能观测 | 定位 SQLite 快路径和 fallback 成本 | 基础功能完成后实现 | 中 |
| INDEX-P2-005 | P2 可选 | 索引实时新鲜度判断 | 仅长期服务或跨提交复用时需要 | 后续评估 | 中 |
| INDEX-P2-006 | P2 可选 | 生产级增量索引 | 仅改善重复索引效率 | 后续评估 | 大 |
| OPS-P2-007 | P2 可选 | 异步 `codeindex_refresh` | 长期服务的索引维护入口 | 增量索引可靠后评估 | 大 |

## P1 规模任务

### SCALE-P1-003 查询预算与截断协议统一

- 统一 `limit`、`max_depth`、`scan_budget` 的默认值和参数归一化。
- 接入 callers、callees、call paths、file summary 和 dataflow paths。
- 统一返回扫描节点/边数量、`truncated` 和截断原因。
- SQLite 快路径和通用回退必须遵守等价预算。

## P2 后置任务

### OPS-P2-004 查询性能观测

- 在 `toolapi.Registry` 统一记录工具、耗时、backend、快路径、fallback、扫描量和截断原因。
- 不记录敏感参数和源码；仅保留有界聚合窗口与 P50/P95。

### INDEX-P2-005 索引实时新鲜度判断（可选）

- 当前采用审计前全量索引、审计期间源码只读的模式，不实现实时扫描。
- 仅在长期 MCP 服务、IDE 修改或跨提交缓存复用出现后重新评估。

### INDEX-P2-006 生产级增量索引（可选）

- 当前优先保证全量索引与查询正确，不补生产增量入口。
- 启动条件是基础任务完成且全量索引耗时成为实际瓶颈。

### OPS-P2-007 异步 `codeindex_refresh`（可选）

- 不实现同步阻塞式伪 refresh。
- 仅在增量索引可靠后考虑任务状态机、授权、取消、超时与原子切换。

## 明确延期

- 新 graph-store 接口：先使用现有只读接口和通用回退，性能证据证明缺少底层原语后再新增。
- PageRank、社区发现、K-Core、clone search 和 vector search：已移出产品范围。
- Dart、Groovy、Ruby、Scala extractor：按 `LANGUAGE_SUPPORT.md` 长期延期。
