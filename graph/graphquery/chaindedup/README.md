# 查询链路去重

`chaindedup` 接替原 `pathdedup`，复用同一保留引擎。包内不认识规则 ID、漏洞分类、审计候选或审计状态；`GroupKey` 仅是调用方显式指定的比较边界。

| 策略 | 行为 |
| --- | --- |
| `RetentionSemanticDedup` / `semantic_dedup` | 原 `all`；同边界、同语义路径选择代表，提供完整 Relations 时纳入关系身份 |
| `RetentionNodeEdgeDedup` / `node_edge_dedup` | 原 `strict`；比较有序节点与边类型 |
| `RetentionCoveredPathDedup` / `covered_path_dedup` | 原 `conservative`；只删除具有兼容关系及不弱证据的连续被覆盖路径 |
| `RetentionHighestConfidence` / `highest_confidence` | 原 `best`；同边界、同端点先按置信度、再按短路径和稳定身份选择 |
| `RetentionExactChainDedup` / `exact_chain_dedup` | 新工具策略；通过 `Candidate.Chain` 比较完整出现级身份，保留重复节点与不同调用位置 |
| `RetentionFunctionFlowDedup` / `function_flow_dedup` | 新工具策略；比较有序具体函数调用流和端点 API，折叠函数体内的数据节点差异 |

前四种策略保持原有行为；不再接受旧名称。既有 Rule 引擎及 WebUI 只开放改名后的四种策略。新增两种策略通过工具 API 显式使用，不修改 Agent 查询默认值。`tools/queryserv.QueryChainFacts` 可从原始 `GraphPath` 补充具体函数归属；未知位置或歧义归属保留结果。

`Retain` 返回保留项的原始输入索引。`Deduplicate` 共用相同选择逻辑，返回 `Selection{Index, DuplicateChains}`：代表仍是原链路，重复项只记录去重、排序后的短链路描述，不输出重复索引表，也不拼接或升级证据。和主链路相同的描述省略；无真实位置时不编造描述。两种新策略按置信度、长度、稳定身份选择代表；事实不足时原样保留。

`Candidate.Nodes/Edges/Relations` 为前四种策略的原始输入；`Candidate.Chain` 为新策略的显式事实输入，不能通过节点名字猜测函数归属。函数调用流投影由同层 `chainfuncsflow` 提供，数据只在一次调用内使用，不改写图、缓存或原始结果。

入口标准化仍复用 `entrydedup`。跨规则结果归并由独立的 `ruleengine/resultdedup` 消费本包；主规则与 `matched_rules` 由业务适配器处理，sink／函数分组属于独立审计流程。每次调用只选择一种保留策略；需要多阶段处理时由调用方明确排序并保存原结果。

去重发生在查询完成后。它既不参与遍历，也不改变 `max_node_occurrences`、深度、统计、pair 状态、gap、截断原因或快照身份。`SemanticDedup` 的既有相邻节点规范化不等于递归预算控制；`ExactChainDedup` 和 `FunctionFlowDedup` 均保留显式递归的函数出现次数。

调用方应将原查询结果作为权威对象，仅通过保留索引选择展示链路，并保留原始 `FlowEvidence` 和 pair 状态。不可根据保留条数重建完整性。不同 profile、分类、解析状态或其他证据语义不能直接混为一组，应通过 `GroupKey` 明确隔离；算法不推断这些业务边界。`QueryChainFacts` 在 Session 的 `WithService` 租约内调用并传入原查询的 `SnapshotIdentity`，避免将不同快照的节点归属拼在一起。缺少 scope、位置、函数归属或明确调用／返回事实时，两种新增策略保留独立结果。
