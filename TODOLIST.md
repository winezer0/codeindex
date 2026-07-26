# codeindex 任务清单

> 最后评审：2026-07-26

本文件只记录 codeindex 自身任务。mgsast 由其他开发者维护，其后续审计规则任务记录在 `TODOLIST-mgsast.md`，当前不得修改 mgsast 代码。MCP 尚在开发，不要求保持现有工具兼容性。

## 职责边界

codeindex 负责：源码索引、语义图存储、符号查询、规则无关的调用路径和数据流路径、预算及截断证据。

mgsast 负责：规则加载、source/sink/sanitizer、漏洞分类、严重度、finding、SARIF 和审计结论。

依赖方向必须保持 `mgsast -> codeindex`，禁止 codeindex 依赖 mgsast，也不抽取需要双方同步修改的共享包。

## 当前状态

当前激活以下数据流证据质量任务。后续修复必须由特性隔离矩阵的端点证据驱动。

| 任务 ID | 优先级 | 功能 | 作用 | 代码量 |
|---|---|---|---|---|

## 条件式延期

| 任务 ID | 优先级 | 功能 | 作用 | 决策 | 代码量 |
|---|---|---|---|---|---|
| INDEX-P2-005 | P2 可选 | 索引实时新鲜度判断 | 仅长期服务或跨提交复用时需要 | 未激活 | 中 |
| INDEX-P2-006 | P2 可选 | 生产级增量索引 | 仅改善重复索引效率 | 未激活 | 大 |
| OPS-P2-007 | P2 可选 | 异步 `codeindex_refresh` | 长期服务的索引维护入口 | 未激活 | 大 |

## 激活条件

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

- 脚本语言执行根：`ENTRY-P1-016` 已完成评估但不在 codeindex 中伪造入口。JavaScript、TypeScript 和 Python parser 尚未输出文件节点到顶层调用目标的 `calls` 边；统一补齐 parser 证据后，再实现文件入口播种和 SQLite/MCP 可达性集成测试。PHP 单独具备该边不足以建立跨语言稳定合同。

- 新 graph-store 接口：先使用现有只读接口和通用回退，性能证据证明缺少底层原语后再新增。
- PageRank、社区发现、K-Core、clone search 和 vector search：已移出产品范围。
- Dart、Groovy、Ruby、Scala extractor：按 `LANGUAGE_SUPPORT.md` 长期延期。
