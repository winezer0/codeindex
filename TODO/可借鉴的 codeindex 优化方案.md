# Vaelor 可借鉴的 codeindex 优化方案

## 一、结论

当前 `codeindex` 已具备统一 Indexer 分析管线和统一 Graph Store，因此本方案不重复建设统一管线或图存储能力。

本方案聚焦代码审计最有价值的能力：调用链证据、数据流证据、边界表达、置信度和结果解释。

暂不纳入：增量索引、PageRank、社区发现、K-Core、`tested_by` 审计关系和完整 Embedding 基础设施。

## 二、P0：调用链与数据流证据增强

### 2.1 完善 Gap 模型

对无法继续解析的路径明确记录原因：

- `source_not_found`
- `target_not_found`
- `dynamic_dispatch_boundary`
- `external_boundary`
- `low_confidence_filtered`
- `max_depth`
- `scan_budget`
- `no_path_within_bounds`

示例：

```json
{
  "kind": "dynamic_dispatch_boundary",
  "breakpoint_node_id": "auth.Service.Run",
  "candidate_node_ids": [
    "auth.JWTService.Run",
    "auth.OAuthService.Run"
  ],
  "dispatch_reason": "ambiguous_candidates"
}
```

“未找到路径”不能直接解释为“没有影响”，必须区分路径不存在、目标未解析、动态分派和查询被截断。

### 2.2 保留完整边证据

调用链和数据流路径中的每条边应尽量保留：

```json
{
  "from": "Handler",
  "to": "ExecQuery",
  "kind": "calls",
  "origin": "AST",
  "tier": "resolved",
  "via": "resolver",
  "confidence": 0.95,
  "line": 42
}
```

低可信边被过滤时，仍应在 Gap 中保留过滤证据，例如来源、可信度和过滤原因。

### 2.3 加强动态分派表达

接口、虚方法、回调和反射等场景不能伪装成确定调用，应区分：

- 已确认目标
- 候选目标
- 未解析目标
- 外部边界

示例：

```text
Handler
└── Service.Run
    ├── JWTService.Run
    └── OAuthService.Run
```

## 三、P1：审计优先级排序

继续使用现有 `risk_hotspots` 思路，不引入 PageRank。排序可综合以下因素：

```text
风险优先级 =
  fan_in
+ fan_out
+ 敏感 API 命中
+ 入口可达性
+ 跨模块调用
+ 跨仓库调用
+ 低可信边数量
+ 是否到达敏感 sink
```

示例：

```text
SQL执行函数 ExecQuery
- sensitive_api_hits: 2
- entrypoint_reachable: true
- incoming_callers: 8
- cross_module_calls: 3
- unresolved_boundaries: 1
- risk: high
```

该分数只用于审计排序，不直接等价于漏洞结论。

## 四、P1：统一置信度和来源解释

节点、边和数据流路径统一表达：

```text
Origin
Tier
Confidence
Evidence
```

建议按来源分层：

| 来源 | 建议可信度 |
|---|---:|
| AST 精确解析 | 高 |
| LSP/SCIP 确认 | 高 |
| 类型推断 | 中高 |
| import 可达匹配 | 中 |
| 同名或文本匹配 | 中低 |
| 动态分派推测 | 低 |

审计结果应说明结论依据，例如：

```text
风险结论基于：
- 1 条 AST 确认调用边
- 1 条低可信文本匹配边
- 目标为外部 SQL sink
```

## 五、P1：增强审计结果上下文

审计结果应尽可能呈现完整证据链：

```text
入口
→ 参数来源
→ 清洗/校验点
→ 关键调用
→ 敏感操作
→ 外部边界
```

示例：

```text
HTTP parameter userID
  → LoginHandler
  → UserService.Find
  → SQLBuilder.Where
  → DB.Exec

证据：
- userID 来源：HTTP 入参
- 校验：未发现
- SQL sink：已确认
- 风险：高
```

相比单纯统计测试数量，这类输入到 sink 的证据链更适合代码审计。

## 六、P2：Golden 回归评估

建立固定样例，覆盖：

- 跨文件调用
- 接口动态分派
- 外部函数
- 循环调用
- 低可信边过滤
- 跨仓库调用
- source/target 不存在
- 深度和预算截断
- 数据流到敏感 sink

重点验证：

- 路径节点是否正确
- 边证据是否保留
- Gap 类型是否正确
- `truncated` 是否正确
- 排序是否稳定
- Memory/SQLite 结果是否一致

## 七、P2：可观测性

继续完善现有统计，重点记录：

- 解析耗时
- Resolver 各阶段耗时
- 已解析和未解析边数量
- 低可信边数量
- Gap 数量及原因
- 数据流扫描节点和边数量
- 查询截断次数

这些指标用于区分解析能力不足、resolver 未命中、低可信边过滤、查询预算不足和外部依赖缺失。

## 八、暂不投入

- PageRank、社区发现、K-Core
- `tested_by` 作为审计核心关系
- 完整 Embedding/向量数据库
- 重新设计统一 Indexer 管线
- 替换现有 Graph Store
- 增量索引能力

Embedding 如需验证，仅建议以独立实验开始：使用固定审计函数集，对比关键词搜索与语义搜索的 Top-K 召回率；验证收益前不建设完整向量基础设施。

## 九、推荐实施顺序

1. Gap 与路径证据模型
2. 动态分派和外部边界表达
3. 置信度、`Origin`、`Tier` 统一输出
4. 审计热点排序增强
5. 审计上下文与数据流证据整合
6. Golden 回归和性能指标

## 十、最终目标

让 `codeindex` 不只回答“哪些节点相关”，还要回答：

- 为什么相关
- 证据是什么
- 哪些部分不确定
- 哪些边被过滤
- 结论是否受深度、预算或外部边界限制

