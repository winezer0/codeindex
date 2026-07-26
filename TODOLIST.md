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
| BOUNDARY-P0-001 | P0 | 移除 codeindex 内嵌审计规则能力 | 消除与 mgsast 的规则和漏洞语义重复 | 首先实现 | 中 |
| QUERY-P0-002 | P0 | 多源到多目标的规则无关数据流查询 | 为未来 mgsast 提供稳定图证据原语 | 边界清理后实现 | 中 |
| SCALE-P1-003 | P1 | 查询预算与截断协议统一 | 保证大仓库查询有界且结果可解释 | 查询协议稳定后实现 | 中 |
| OPS-P2-004 | P2 | 查询性能观测 | 定位 SQLite 快路径和 fallback 成本 | 基础功能完成后实现 | 中 |
| INDEX-P2-005 | P2 可选 | 索引实时新鲜度判断 | 仅长期服务或跨提交复用时需要 | 后续评估 | 中 |
| INDEX-P2-006 | P2 可选 | 生产级增量索引 | 仅改善重复索引效率 | 后续评估 | 大 |
| OPS-P2-007 | P2 可选 | 异步 `codeindex_refresh` | 长期服务的索引维护入口 | 增量索引可靠后评估 | 大 |

## P0 边界任务

### BOUNDARY-P0-001 移除 codeindex 内嵌审计规则能力

**处理范围**

- 删除 `mcp/rules.go` 中的内置敏感 API 规则。
- 删除 `list_audit_rules` MCP 工具及其请求、响应类型和 transport 注册。
- 删除规则驱动的 `audit_sensitive_api` 工具及其规则、finding 类型。
- 删除 pattern 驱动且输出审计 finding 的 `taint_paths` 工具；由规则无关路径查询替代。
- `flow_between`、`trace_call_path`、`find_entrypoints` 和通用图查询继续保留。
- `risk_hotspots` 移除 `sensitiveRules()` 依赖和 `sensitive_api_hits` 评分项，只保留结构性指标；同步更新稳定公式和字段说明。
- 删除无调用的规则匹配、测试和文档，不保留 deprecated 兼容层。

**验收标准**

- codeindex 生产代码不包含 source/sink/sanitizer 规则库、漏洞类别和规则严重度。
- MCP 稳定工具集合测试反映新的开发期工具集合。
- `risk_hotspots` 不再依赖任何安全规则。
- `go test -count=1 ./...` 通过。

### QUERY-P0-002 多源到多目标的规则无关数据流查询

**建议接口**

```go
type DataflowPathsRequest struct {
    SourceIDs []string `json:"source_ids"`
    TargetIDs []string `json:"target_ids"`
    MaxDepth  int      `json:"max_depth,omitempty"`
    Limit     int      `json:"limit,omitempty"`
    ScanBudget int     `json:"scan_budget,omitempty"`
    MinTier   string   `json:"min_tier,omitempty"`
}
```

实际类型应结合 `others/dataflow` 现有能力设计，不要求照搬示例。

**处理范围**

- 输入由调用方已经确定的 source node IDs 和 target node IDs，不接收漏洞规则。
- 返回节点与边路径、置信度、Origin、Tier、扫描量和截断状态。
- 支持多 source、多 target、去重、稳定排序和有界搜索。
- 优先复用现有 dataflow 引擎；只有性能数据证明必要时才新增 SQLite 聚合接口。
- MCP 工具使用规则无关名称，例如 `find_dataflow_paths`。

**验收标准**

- 覆盖单源单目标、多源多目标、无路径、重复节点、深度限制、数量限制和预算耗尽。
- 不包含 rule ID、漏洞类别、severity 或 sanitizer 判断。
- 返回部分结果时明确 `truncated` 和稳定截断原因。
- 硬编码测试数据，不依赖外部 fixture。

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
