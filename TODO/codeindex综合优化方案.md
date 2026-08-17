# codeindex 综合优化方案

## 1. 目标与边界

本方案统一整合三类优化：

1. Gap 与 unresolved / speculative 链路证据，避免不确定性被误判为“无链路”。
2. 索引质量、新鲜度与覆盖率诊断，避免基于不完整图谱得出错误结论。
3. 风险热点排序，优先关注高影响、高不确定性和高风险边界。

本文件是新的实施入口；`TODO/vaelor优化参考方案.md` 与 `TODO/双向 BFS 调用路径与 Gap 证据实施方案.md` 保留原样，不在本方案中重复展开已确定的细节。

## 2. 当前能力基线

codeindex 已具备以下基础，不应重复建设：

- `graph_store.ContextReadPort`、Memory/SQLite 存储和 `graphquery` 查询层。
- 调用、引用、数据流、影响分析、风险热点等 MCP 查询。
- 边的 `Origin`、`Tier`、`Confidence`、`Via` 等证据字段。
- `repo_index_state`、文件 mtime、workspace fingerprint、Git SHA 和 extractor version 等索引状态信息。
- `TraceCallPath`、`QueryBetween` 及图遍历基础能力。

因此新增重点应放在：统一查询语义、补足证据表达、诊断指标和结果解释，而不是重新设计 Provider、存储或完整解析器。

## 3. 统一结果模型

所有需要表达“没有得到确定结论”的查询，统一返回以下可选信息：

```text
gaps[]:
  kind
  breakpoint_node_id
  target_node_id
  edge_kind
  origin
  tier
  dispatch_reason
  evidence_edges[]
  candidate_node_ids[]
  truncated
  lower_bound
```

实现要求：

- `kind`、`edge_kind` 使用 parser `basetypes` 预定义常量，不硬编码边类型字符串。
- 关联边目标统一通过 `basetypes.ToNode` 生成。
- `candidate_node_ids` 只表达候选，不把候选误标成已解析调用。
- `evidence_edges` / `EdgeReferences` / `EdgeMatches` 只作为证据，不混入正常调用路径。
- Gap 表示“当前边界内未获得确定连接”，不等价于“代码不存在”或“链路不可达”。

建议统一原因枚举：

`source_not_found`、`target_not_found`、`source_no_out_edges`、`target_no_in_edges`、`ambiguous_candidates`、`unresolved_target`、`dynamic_dispatch_boundary`、`external_boundary`、`low_confidence_filtered`、`no_path_within_bounds`、`max_depth`、`scan_budget`、`result_limit`。

这些原因在代码中应定义为常量或枚举；文档中的名称仅是协议示例。

## 4. Gap 与双向 BFS

### 4.1 查询策略

- 将双向 BFS 放在 `graph/graphquery` 共享层，由 MCP 查询复用。
- 仅在 source 和 target 均明确时使用双向 BFS；单端扩展、候选搜索仍使用现有查询路径。
- 两侧共享节点、边、深度和结果预算，并保持稳定排序。
- 到达最短距离后继续完成同层节点处理，保留等长候选路径。
- 超过深度、预算或结果上限时返回 Gap，并标记 `truncated=true`，禁止返回空结果制造“不可达”假象。

### 4.2 unresolved / speculative 处理

- 已解析边进入正常路径。
- speculative 边默认作为可选路径，并携带来源、置信度、候选和推断原因。
- unresolved 目标作为链路断点；若存在候选或引用证据，必须保留在 Gap 中。
- 动态分派、外部依赖、低置信度过滤都返回可解释的 Gap，而不是静默丢弃。
- 对多个候选只返回证据和候选集合，除非解析规则已足够确定，否则不强行选边。

### 4.3 统一遍历输出

调用路径、审计上下文、影响分析和后续链路查询共享：

```text
paths[]
gaps[]
truncated
truncation_reason
scanned_nodes
scanned_edges
```

这能让调用方区分“确实没有路径”和“图谱或预算不足”。

## 5. 索引质量、新鲜度与覆盖率诊断

### 5.1 建议采集的指标

在解析、解析绑定和写入阶段累计指标：

- 文件：发现、成功解析、跳过、解析失败、未支持语言。
- 节点：发现数、写入数、按语言/类型覆盖率。
- 边：发现数、写入数、resolved、speculative、unresolved、external 数量。
- 质量：解析失败率、未解析目标率、speculative 比例、低置信度比例、孤立节点比例。
- 覆盖率：文件覆盖、语言覆盖、入口点覆盖、目标仓库/模块覆盖。

指标应附带 `scan_id`、仓库、commit/fingerprint、extractor versions 和统计时间，避免跨扫描混算。

### 5.2 扫描生命周期

增加可查询的扫描状态：

`running`、`succeeded`、`partial`、`failed`、`cancelled`。

至少记录开始/结束时间、阶段、处理文件数、错误数、是否增量、失败原因。现有 `repo_index_state` 继续作为最终索引状态，不另造一套互相冲突的“真相”；扫描记录用于解释状态如何产生。

### 5.3 新鲜度判定

统一输出：

`fresh`、`dirty`、`stale`、`partial`、`unknown`。

判定依据：工作区 fingerprint、Git SHA、文件 mtime、索引时间、extractor version 以及最近一次扫描是否完整。查询结果应在质量摘要中携带警告，例如“存在未提交变更”“上次扫描不完整”“解析器版本不一致”。

### 5.4 诊断接口

扩展 `codeindex_status` 或新增内部诊断接口，返回：

```text
quality:
  parse_failure_ratio
  unresolved_ratio
  speculative_ratio
  coverage_by_language
  coverage_by_module
freshness:
  state
  indexed_sha
  workspace_fingerprint
  indexed_at
  extractor_versions
warnings[]
```

诊断不能只给总体比例，应支持按仓库、语言、模块和扫描阶段定位问题。

## 6. 风险热点统一增强

保留现有 `risk_hotspots` 的 fan-in、fan-out、入口点可达性等基础评分，新增因素作为可解释的加权项：

- 跨模块或跨仓库边界。
- unresolved / speculative 链路集中度。
- 低置信度边比例。
- 到敏感 sink 的可达性（仅复用现有数据流证据）。
- 图谱质量和新鲜度惩罚项。

建议输出：

```text
score
score_version
factors[]: name, value, weight, evidence
quality_warnings[]
```

热点只是排查优先级，不直接等同于漏洞。评分必须保持稳定排序（分数相同时按节点 ID），并明确哪些因素是实际代码证据、哪些只是图谱不确定性提示。暂不引入 PageRank、社区发现、K-core 等与当前目标无直接收益的复杂指标。

## 7. 实施顺序

### P0：契约与共享遍历

1. 定义 Gap、原因、质量摘要和截断字段。
2. 在 `graphquery` 实现共享双向 BFS、预算和稳定排序。
3. 改造 `trace_call_path`，再复用到审计上下文和影响分析。
4. 补充 unresolved、speculative、动态分派、外部边界和截断测试。

### P1：质量与新鲜度诊断

1. 贯通扫描生命周期和阶段统计。
2. 汇总解析、绑定、写入质量指标。
3. 扩展 `codeindex_status`，输出 freshness、coverage、warnings。
4. 验证 Memory/SQLite 结果一致，并覆盖增量索引、失败扫描和版本变化。

### P2：风险热点增强

1. 保持现有评分兼容，增加可配置因素和 `score_version`。
2. 关联 Gap 与质量证据，区分代码风险和图谱风险。
3. 增加稳定性、解释性和回归样本评估。

## 8. 验收标准

- unresolved 目标不会因拒绝绑定而从链路结果中静默消失。
- 多候选、动态分派、外部边界和低置信度过滤均能返回候选/证据/Gap。
- 截断结果明确可见，不能被解释为不可达。
- 能回答索引是否新鲜、哪些文件/语言/模块未覆盖、质量问题发生在哪个阶段。
- 风险热点能解释每个分数因素，并区分真实证据与图谱不确定性。
- 旧 API 的确定性结果保持兼容；语义发生变化时升级 `MCP_QUERY_CONTRACT` 版本。

## 9. 非目标

- 不重复实现 Provider 抽象层、基础存储或已有 GraphQuery 查询。
- 不新增 `find_related_tests` 等未提出的需求。
- 不在本阶段重写解析器、引入完整语义索引或大规模 embedding 能力。
- 不把候选、Gap 或质量告警伪装成确定调用边。
