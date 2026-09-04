# INDEX-P0-008：双向 BFS 调用路径与 Gap 证据实施方案

## 1. 决策与结论

**结论：有必要实现，继续保持 P0。**

该任务同时解决查询性能和证据语义两个问题，不能只把单向 BFS 改成双向 BFS：

1. 当前 `tools/query/calls.go` 的 `TraceCallPath` 从源节点单向展开，在高扇出或目标较远时会扫描大量与目标无关的子图；双向
   BFS 可以把搜索限制在源、目标两侧的共同区域，并稳定返回最短路径。
2. 当前源节点或目标节点解析失败会直接返回 `ErrNodeNotFound`，无法告诉调用方是节点不存在、没有相关边、边被可信度过滤，还是目标位于外部边界。
3. 当前路径结果只有聚合级 `truncated`，没有断点节点、边的 `Origin`/`Tier`、动态分发原因和候选目标，审计工具无法继续追查断链原因。
4. 当前实现只接受 `EdgeCalls`，而已有 `graph/graphquery` 已经具备路由投影、接口/实现分发和双向查询基础；若 MCP
   层另写一套规则，memory 与 SQLite 以及不同查询入口容易产生语义漂移。

因此该任务应作为调用路径查询的证据合同升级实施，而不是局部算法替换。

## 2. 当前基线

### 2.1 已有能力

- `graph/graph_store.ContextQueryReader` 同时提供 `GetInEdgesContext`、`GetOutEdgesContext`，memory 和 SQLite 都实现了同一只读接口。
- `graph/graphquery` 已存在 `QueryBetween` 和双向搜索雏形，也有 `RouteHandlerProjector`、`MethodDispatchProjector`。
- `tools/contract.EdgeInfo` 已返回 `kind`、`origin`、`tier`、`via`，可以复用为 Gap 的边证据载体。
- `TraceCallPath` 已统计 `scanned_nodes`、`scanned_edges`，并支持 `limit`、`max_depth`、`scan_budget`。

### 2.2 现有缺口

- `TraceCallPath` 位于 `tools/query/calls.go:170`，使用 `findPaths` 从源节点单向枚举完整路径。
- `nextCallNode` 只接受 `basetypes.EdgeCalls`，不会纳入查询时生成的动态分发边，也不会保留被过滤的边作为证据。
- 到达 `max_depth` 时只设置 `truncated=max_depth`；没有说明具体哪个节点、哪条边仍可继续。
- `limit` 或 `scan_budget` 触发后只有总状态，没有指出最后扫描到的边和未扫描的方向。
- `docs/MCP_QUERY_CONTRACT.md` 尚未定义 Gap、`lower_bound` 以及节点缺失时的返回语义。
- `graph/graphquery` 当前的双向实现按每个会合节点保留一条父路径，不能直接满足“多条等长路径”和完整边证据的要求。

## 3. 目标与非目标

### 3.1 目标

1. 在相同边语义和预算约束下，用双向 BFS 查找最短调用路径。
2. 在最短距离相同的情况下，按稳定排序返回多条等长路径，直到 `limit`。
3. 返回结构化 `Gap`，让调用方区分节点缺失、边缺失、动态分发、外部边界、可信度过滤、深度限制和预算截断。
4. 路径和 Gap 都提供 `truncated` 与 `lower_bound`，明确“证据不完整”不能推出“不可达”或“安全”。
5. 复用同一套查询视图和遍历器，保证 memory/SQLite 结果、统计、排序和边类型一致。

### 3.2 非目标

- 不在 codeindex 中解释 source、sink、sanitizer、漏洞等级或安全结论。
- 不把 `EdgeReferences`、`EdgeMatches` 或接口候选伪造为普通 `EdgeCalls`。
- 不为尚未具备调用边证据的脚本语言伪造文件入口。
- 不新增写入接口、数据库迁移或生产增量索引。
- 不在本任务中改变 resolver/parser 产生边的事实，只消费已有边及查询时投影。

## 4. 对外结果契约建议

### 4.1 请求参数

保留现有 `source`、`target`、`max_depth`、`limit`、`scan_budget`，增加可选查询策略：

| 字段                       | 作用                                           | 默认值建议                   |
|--------------------------|----------------------------------------------|-------------------------|
| `edge_kinds`             | 指定允许进入路径的边类型                                 | `EdgeCalls` 加查询时允许的分发投影 |
| 派发投影                     | 调用路径自动包含接口/实现派发关系                            | 始终启用，不作为请求参数            |
| `min_tier`               | 过滤低可信边，但将被过滤边记录为 Gap 证据                      | 不过滤                     |
| `include_evidence_edges` | 是否在 Gap 中附带相关 `EdgeReferences`/`EdgeMatches` | `true`，仅作为解释证据          |

默认策略必须保持调用链含义：**只有 `EdgeCalls` 和明确的调用分发投影可以成为路径 hop**。`EdgeReferences`、`EdgeMatches`
默认用于解释候选关系，不得直接连接路径。

### 4.2 `Gap` 建议结构

建议在 `tools/contract` 定义统一结构，并由 `tools/query` 只负责组装：

```text
Gap {
  kind                  // gap 分类常量
  breakpoint_node_id    // 断点节点；节点缺失时可为空
  target_node_id        // 请求目标或仍需到达的目标
  edge_kind             // 造成断链或被过滤的边类型
  origin                // 边的原始来源
  tier                  // 边的解析可信层级
  dispatch_reason       // 动态分发失败/候选不完整的原因
  evidence_edges        // 相关 EdgeInfo，保留 from/to/kind/origin/tier/via
  candidate_node_ids    // 可继续查询的实现类、候选目标或接口节点
  truncated             // 该 Gap 是否因查询边界而不完整
  lower_bound           // 当前证据下仍可能存在的最短 hop 下界
}
```

`kind` 至少包含以下稳定值：

- `source_not_found`
- `target_not_found`
- `source_no_out_edges`
- `target_no_in_edges`
- `no_path_within_bounds`
- `dynamic_dispatch_boundary`
- `external_boundary`
- `low_confidence_filtered`
- `max_depth`
- `scan_budget`
- `result_limit`

节点缺失、没有相关边和完整搜索后无路径可以 `truncated=false`，但这只表示在当前节点、边类型和查询视图下证据已穷尽，*
*不表示全局确认不可达，也不表示安全**。深度、预算或结果数量边界导致的 Gap 必须为 `truncated=true`。

### 4.3 `lower_bound` 语义

为避免把“下界”误读成“完整结论”，统一按以下规则定义：

- 路径：`lower_bound` 为该路径的 hop 数；双向 BFS 在未截断时可将其视为当前策略下的最短路径长度。
- 深度 Gap：为已展开距离加上至少一条待展开边后的 hop 数，通常为 `max_depth + 1` 或更高。
- 预算/limit Gap：为两个搜索前沿当前已知距离之和；它只表示尚未返回证据的路径至少不会短于该值。
- 节点不存在或没有相关边：如果无法形成距离证据，使用 `null`，不要用 `0` 冒充源目标相等。
- `truncated=true` 时，`lower_bound` 绝不能被解释为“没有更短路径”；消费者必须同时检查 `truncated`。

若 Go 结构需要区分“真实 0”和“未知”，优先使用 `*int`，JSON 中未知值省略或为 `null`，不要约定魔法负数。

### 4.4 错误与兼容决策

空查询参数仍返回 `ErrEmptyQuery`。对于语法有效但源/目标节点不存在的请求，改为返回包含 `Gap` 的正常结果，使调用方可以消费证据；这属于现有
MCP 仍在开发阶段允许的合同语义变化。实现时同步更新 `docs/MCP_QUERY_CONTRACT.md`，并将查询合同版本升级为新的明确版本，避免旧消费者误把
`Gap` 当作“无路径”。

## 5. 遍历算法设计

### 5.1 统一查询视图

在 `graph/graphquery` 增加可复用的调用路径追踪器，MCP 只做请求/结果适配，不在 `tools/query` 重写 BFS。追踪器依赖
`graph_store.ContextQueryReader` 和一个可配置的查询视图：

1. 原始边由 `GetOutEdges`/`GetInEdges` 提供。
2. 调用路径默认允许 `EdgeCalls`。
3. `RouteHandlerProjector` 产生的路由分发边和 `MethodDispatchProjector` 产生的实现/覆盖投影只有在策略开启且类型允许时进入路径。
4. `EdgeReferences`、`EdgeMatches` 作为 Gap 的关联证据或候选发现输入，不默认作为 hop。
5. 过滤前先记录原始邻接边；过滤原因、`Origin`、`Tier`、`Via` 必须能够回填到 Gap。

不要直接复用当前 `QueryEngine.bidirectionalPair` 的单父路径结果：它适合返回一条最佳路径，无法保存等长路径的父边集合和断点证据。可以复用其视图、排序和方向约定，但要新增面向证据的追踪状态。

### 5.2 双向 BFS

1. 解析源和目标；相同节点直接返回零 hop 路径。
2. 从源建立正向 frontier，从目标建立反向 frontier；每个方向记录节点距离和所有达到最短层级的父边。
3. 每轮优先扩展 frontier 较小的一侧；两侧相同则固定先扩展正向侧，保证 memory/SQLite 顺序一致。
4. 每次扩展按完整稳定键排序：方向、from、to、kind、source file、line、origin、tier、via。
5. 发现会合节点后记录候选最短距离，不立即停止；继续完成不超过该最短距离的层，收集所有等长候选。
6. 当两侧 frontier 的理论最小距离已经不可能产生更短路径时停止；若 `limit`、`max_depth` 或 `scan_budget` 先触发，标记对应
   Gap。
7. 用父边 DAG 拼接源到会合点、会合点到目标的路径；去重键必须包含 hop 的边证据，不能只比较节点 ID。
8. 最终路径按 hop 数、节点 ID 序列、边证据序列稳定排序，再应用 `limit`。

### 5.3 预算和统计

- `scan_budget` 是两个方向共享的总预算；每检查一条原始邻接记录消耗一次预算，即使该边随后因类型或可信度被过滤。
- `scanned_nodes` 统计实际进入任一 frontier 的唯一节点；`scanned_edges` 统计检查过的邻接记录。
- `max_depth` 限制完整路径 hop 数，而不是分别限制正向和反向深度；两侧距离拼接时必须再次检查总深度。
- `limit` 只限制返回路径数量，不应提前把唯一最短路径剪掉；达到 limit 后仍需生成一个 `result_limit` Gap，说明可能存在更多等长路径。
- 截断原因沿用优先级：`scan_budget` 高于 `result_limit`，`result_limit` 高于 `max_depth`；多个 Gap 可以同时保留，聚合字段使用最高优先级原因。

## 6. Gap 生成规则

### 6.1 节点和普通边界

- 源/目标解析失败：记录对应节点查询文本和 Gap 类型，不创建 synthetic node。
- 源无可用出边：断点为源节点；保留过滤前边中的 `edge_kind`、`Origin`、`Tier` 和过滤原因。
- 目标无可用入边：断点为目标节点，处理同上。
- 两侧完整 frontier 耗尽仍未相遇：生成 `no_path_within_bounds`，`truncated=false`；其含义限定为当前策略下没有发现路径。
- 路径 hop 指向图中不存在的节点：保留该边为 `external_boundary` 或 `unresolved_boundary` 证据，不继续访问不存在节点。

### 6.2 动态分发

当调用边指向接口、抽象方法、未解析符号或存在 `EdgeReferences`/`EdgeMatches` 候选但没有可遍历的具体调用目标时：

- 生成 `dynamic_dispatch_boundary`。
- `breakpoint_node_id` 为当前调用节点或抽象目标，`target_node_id` 为请求目标。
- `candidate_node_ids` 填入已知实现类、覆盖方法、匹配契约或引用候选的节点 ID。
- `dispatch_reason` 使用稳定枚举，例如 `missing_implementation`、`ambiguous_candidates`、`abstract_target`、
  `unresolved_symbol`、`filtered_dispatch_edge`。
- `EdgeReferences` 和 `EdgeMatches` 只作为 `evidence_edges`，不能被渲染成普通调用 hop。

### 6.3 外部边界和弱可信边

- 目标节点不存在、属于依赖/外部仓库，或边带有外部来源标记时，生成 `external_boundary`；必须保留实际边的 `Source`/`Origin`/
  `Tier` 可用信息。
- `min_tier` 过滤掉边时，生成 `low_confidence_filtered`，不能静默当作没有出边。
- 弱可信边如果被策略允许，可以进入路径，但路径必须原样保留 `Origin`、`Tier`、`Via`，不能提升可信度。

## 7. 实施分阶段

### 阶段 A：先固定合同和测试夹具

- 在 `tools/contract` 增加 Gap 类型常量、`Gap` 结构及路径/结果的新字段。
- 更新 `docs/MCP_QUERY_CONTRACT.md`，明确 v2 的节点缺失、Gap、截断和下界语义。
- 建立硬编码的小图夹具，覆盖分叉、汇合、接口、外部目标、过滤边和缺失节点。
- 为 JSON 编解码、字段省略、Gap 顺序和版本值补充表驱动测试。

### 阶段 B：实现共用证据追踪器

- 在 `graph/graphquery` 拆出职责单一的追踪文件：边枚举/过滤、双向 frontier、父边 DAG、Gap 归因分别组织，单文件不超过项目约束。
- 复用现有 `GraphView`/projector 和 reader，不新增 memory/SQLite 专用分支。
- 让追踪器返回原始 `basetypes.Edge` 与 Gap 内部结构；MCP 层统一转换成 `EdgeInfo`。
- 增加等长父边保留、稳定排序、环检测、总深度和共享预算处理。

### 阶段 C：接入 MCP `TraceCallPath`

- 将 `tools/query/calls.go` 中的单向 `findPaths` 替换为追踪器适配器；必要时将调用路径逻辑拆到独立文件，避免文件超过 400 行。
- 保留现有 `FindCallers`/`FindCallees` 行为，除非测试证明它们应共享同一查询视图；本任务首先保证 `TraceCallPath` 的合同稳定。
- 更新 `audit_context` 对 Gap 和 `truncated` 的传播逻辑：不得因 `len(Paths)==0` 把结果当作安全或确认不可达。
- 更新工具 schema、注册测试、HTTP/JSON-RPC 序列化测试和指标统计。

### 阶段 D：一致性、性能和回归验证

- memory/SQLite 对同一硬编码图执行相同请求，比较完整 JSON 语义：路径、边证据、Gap、统计、截断原因和排序。
- 增加宽扇出基准，比较单向 BFS 与双向 BFS 的 `scanned_nodes`、`scanned_edges` 和耗时；性能收益必须用证据确认，不能只凭理论假设。
- 验证低预算、最大深度、路径数量上限和空 frontier 的边界，不允许出现假最短路径。
- 最后再决定是否把其他调用链入口迁移到同一追踪器；若会扩大风险，应保持本任务范围内的 `TraceCallPath`。

## 8. 验收矩阵

| 场景                         | 关键断言                                                   |
|----------------------------|--------------------------------------------------------|
| 单条最短路径                     | 返回完整节点序列和每条 hop 的边证据，`lower_bound` 等于 hop 数            |
| 多条等长路径                     | 返回稳定排序的多条路径；不同边证据不能被节点序列去重吞掉                           |
| 更长路径存在                     | 先返回最短路径，不因先发现长路径而排序错误                                  |
| 源节点不存在                     | 返回 `source_not_found` Gap，不生成 synthetic path           |
| 目标节点不存在                    | 返回 `target_not_found` Gap，不把错误改写为安全结论                  |
| 源无出边/目标无入边                 | 返回对应 Gap，`truncated=false`，保留过滤前证据（若存在）                |
| 动态分发                       | 返回 `dynamic_dispatch_boundary`、原因和候选节点；不伪造 `EdgeCalls` |
| 外部目标                       | 返回 `external_boundary`，保留外部边的来源和可信层级                   |
| 最小可信度过滤                    | 返回 `low_confidence_filtered`，且不静默丢失被过滤边                |
| 深度限制                       | 返回 `max_depth` Gap，`truncated=true`，给出下界               |
| 扫描预算                       | 返回 `scan_budget` Gap，两个方向共享预算且统计准确                     |
| 路径 limit                   | 保留已返回最短路径，并报告可能存在的额外路径                                 |
| EdgeReferences/EdgeMatches | 作为解释证据或候选，不直接变成调用 hop                                  |
| memory/SQLite              | 完整结果语义和排序一致，不只比较路径数量                                   |
| MCP/HTTP/JSON-RPC          | schema、版本发现、序列化和指标字段一致                                 |

## 9. 风险与取舍

1. **双向搜索并不天然保证少扫描。** 高度不平衡或目标不可达时，仍可能接近全图扫描，因此必须保留预算并以基准数据决定是否收益达标。
2. **等长路径会放大内存。** 只保留达到当前最短距离的父边 DAG，并受 `limit`、节点状态和扫描预算共同约束；不能无限保存所有简单路径。
3. **投影边可能与持久化边重合。** 路径去重要保留必要的 `Origin`/`Via` 区别，同时避免同一逻辑关系在持久化边和查询投影中重复返回；应在追踪器层定义证据去重键并用测试锁定。
4. **EdgeReferences/EdgeMatches 的边界容易被误用。** 默认只做解释，不参与普通调用连通性；只有将来定义明确的 traversal
   profile 后，才能作为显式策略启用。
5. **节点缺失语义改变了错误处理。** MCP 仍处于开发阶段，可以升级合同，但必须同步更新所有客户端 schema、测试和
   `audit_context` 的不确定性传播，避免旧逻辑误判。

## 10. 完成标准

- 方案中的公共字段和 Gap 分类已在合同文档中固定。
- `TraceCallPath` 由共用双向追踪器提供结果，不再维护独立单向算法。
- 所有验收矩阵场景均有硬编码单元/集成测试，覆盖率达到项目规范要求。
- memory/SQLite 结果一致，路径和 Gap 都带有明确的截断与下界语义。
- 运行记录和取舍补充到根目录 `implementation-notes.md`，并在实现完成后回写 `TODOLIST.md` 的状态。
