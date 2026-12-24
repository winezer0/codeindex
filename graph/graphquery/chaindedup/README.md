# 通用链路去重与保留选择

`chaindedup` 统一提供链路身份去重、路径覆盖、入口表示去重和代表链路选择。查询、Agent 和 RuleScan 根据场景复用；包内不读取图、源码、规则库、漏洞分类或审计记录。`GroupKey` 是调用方明确提供的比较边界，算法不推断业务兼容性。

## 能力与判定契约

| 能力 | API | 比较依据与忽略项 | 保留选择 |
| --- | --- | --- | --- |
| 语义路径去重 | `RetentionSemanticDedup` | 规范化后的有序节点；提供 `Relations` 时还比较每条关系身份。没有关系事实时不区分边类型 | Priority、置信度、解析状态、稳定身份 |
| 覆盖路径去重 | `RetentionCoveredPathDedup` | 同边界内连续片段覆盖，要求关系身份兼容、证据不弱；未提供关系时可使用边类型，均未提供时比较节点 | 单向覆盖保留覆盖项，双向覆盖按稳定身份选一项 |
| 精确链路去重 | `RetentionExactChainDedup` | 原始有序节点、完整边出现身份、来源与终点位置、端点 API；不规范化递归节点 | 置信度、较短链路、稳定身份 |
| 函数调用流去重 | `RetentionFunctionFlowDedup` | 具体函数身份序列、调用／返回转换及端点 API；折叠函数体内的数据节点，不将每个调用发生位置纳入流键 | 置信度、较短链路、稳定身份 |
| 入口别名去重 | `RetainEntries` 的第一阶段 | 同一注册绑定及位置的 Event／Contract 表示，要求后续有序链一致；有出现身份时同时核对 | 保留权威 Contract 表示 |
| 入口前缀覆盖 | `RetainEntries` 的第二阶段 | 权威路由链覆盖从其 handler 开始的完整执行后缀；逐项比较节点、执行边类型及出现身份 | 明确 API 优先，其次较长链路、Canonical、置信度、稳定身份 |

四种策略的字符串为 `semantic_dedup`、`covered_path_dedup`、`exact_chain_dedup`、`function_flow_dedup`。旧 `all`／`strict`／`conservative`／`best` 名称不接受。已移除 node_edge_dedup、最高可信度压缩策略与 compact 查询方案；旧配置会被拒绝。下述查询方案是结果整理阶段的显式组合。

旧 `node_edge_dedup` 值会在通用工具、原生规则引擎和 HTTP 参数校验中被拒绝。按用途显式选择语义、覆盖或精确方案，不自动映射旧值。原生规则引擎另支持 exact_chain_dedup，用于显式有序结果计划的前置精确保留；UI 继续提供语义和覆盖选项，默认值沿用各入口的现有设置。

## 常用查询方案

`DeduplicateChains([]QueryCandidate, Options)` 复用现有算法，返回原始索引及临时替代索引，供调用方汇总短描述；不保存重复链路副本。

| 方案 | 处理顺序 | 用途 |
| --- | --- | --- |
| 空值 | 保留输入 | 默认不增加结果视图 |
| `exact` | 精确链路去重 | 原始取证，区分实际调用位置 |
| `entries` | 入口别名／前缀整理 → 精确链路去重 | 优先保留明确 API 和较长的等价执行链 |
| `covered` | 入口整理 → 连续子链覆盖 → 精确操作覆盖 | 只在调用方提供精确操作身份时覆盖无链路语法记录 |
| `function_flow` | 入口整理 → 函数流去重，保留端点 API | 浏览具体函数调用流；显式递归出现仍不同 |
| `nearby_line` | 入口、精确整理 → 附近行归并 | 同来源、同具体函数调用流、同一精确函数内，允许不同端点 API，整组 sink 行跨度不超过 5 行 |

统一入口的覆盖步骤先保留证据强度不低的完整链，再判断直接语法命中的精确操作归属。调用方须在同一比较边界内提供经过解析器核验的所属函数和完整调用范围，并设置 Candidate.DirectOperation；缺少 OperationID 或仅有不完整覆盖链时独立保留。多条独立完整链覆盖同一操作时，将直接命中的来源附到每条覆盖链，不合并分支。低层 Retain 的单策略接口仍采用唯一归属；需要多阶段来源整理时使用 DeduplicateChains。普通图查询不产生语法命中，也不额外读取源码。

`nearby_line` 是显式启用的启发式方案，同时供单查询（包括 OR／多目标匹配）和跨规则结果使用。来源身份和位置必须一致；具体函数定义及调用／返回顺序必须一致，递归出现次数不折叠。不同文件、不同函数、未知位置／归属、不同状态和不完整观察不能因附近行而归并。优先明确 API 入口，再优先较长链路、置信度与稳定身份。算法不包含 `Command`／`Output` 等 API 白名单，也不能据此证明两个调用属于同一命令对象。

函数根节点以其精确函数定义作为来源位置；第一条出边的调用位置仍保留在链路描述和精确身份中，不会把同一函数中的两次附近操作误判为不同来源。变量、路由等非函数来源继续比较自身位置。NearbyLine 复用函数流的完整性校验，不要求合成派发边必须有独立的调用坐标；缺失普通边身份、来源或 sink 位置仍不能归并。原始 Exact 身份不接受投影专用身份。

行号采用 1-based；行距比较整个组的最早与最晚 sink 起始行。例如 `10、14、18` 分为 `[10、14]`、`[18]`。结果携带 `SinkLineMin/Max` 两个整数，消费者在重新整理已归并记录时必须回传，防止较晚主项在后续处理时引起连续扩散；不保存完整重复索引历史。查询入口的默认策略保持不变；规则结果入口的默认组合见 resultdedup。

`toolscontract.FlowQueryOptions.ResultDedup` 为 pair 和 neighborhood 查询提供上述显式方案。`FlowEvidence.PathSelection` 只引用保留的原路径 ID，附带短链描述。原 `Paths`、pair/root 引用、gaps、统计和完整性全部保留；消费者展示时读取选择视图，取证时仍使用原路径。该视图本身不减少完整证据响应的传输体积，不据此宣称 Token 节省。

不完整记录不吸收其他记录，也不被其他记录吸收。未知位置、函数归属或入口绑定不能通过排序补足。公共 DTO 的入口投影统一使用 `toolscontract.EntryFromPath`，以结构化框架绑定为准。

## 按顺序执行步骤

统一入口 DeduplicateChains 接收候选和 Options。Options.Steps 按传入顺序执行，包括重复步骤，不自动排序或增加预处理。

| 步骤 | 基础能力 |
| --- | --- |
| StepEntries | 入口别名及入口前缀整理 |
| StepSemantic | 语义链路去重 |
| StepExact | 精确链路去重 |
| StepCovered | 连续子链与唯一操作覆盖 |
| StepFunctionFlow | 具体函数流归并 |
| StepNearbyLine | 附近行归并 |

例如可以传入 []chaindedup.Step{chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepCovered}。现有查询方案通过 Options.Scheme 展开为基础步骤，复用同一个执行器。Scheme 与非 nil 的 Steps 同时提供时报错，未知步骤在执行前拒绝。

查询入口的零值 Options 保留全部输入。非 nil 的空 Steps 明确表示不执行任何步骤。函数流默认比较端点 API，显式设置 IgnoreEndpointAPI 可忽略该身份。统一入口返回原始索引供来源汇总使用，不持久化重复映射。

后续步骤处理前一步保留的代表，不恢复已归并的记录。先附近行后函数流与反向顺序可能选中不同代表。附近行跨度跨阶段保留，多个附近行步骤不能持续扩大区间。不完整记录在所有步骤中独立保留。精确键和函数流投影仅在单次调用内缓存，原始输入不被修改。

## 输入、输出与组合

- `Retain([]Candidate, policy)`：返回保留项的原始输入索引；一次调用选择一种策略。
- `Deduplicate([]Candidate, policy)`：复用 `Retain`，返回 `Selection{Index, DuplicateChains}`。重复项仅保留排序后的短链路描述，不输出完整重复证据或持久映射。
- `RetainEntries([]EntryCandidate)`：统一入口表示选择，返回 `EntrySelection{Primary, Alternatives}`。这些索引仅用于调用方选择原始记录、整理入口来源；不代表新证据，也不应作为长期重复历史保存。

入口绑定是专用事实，因此使用 `EntryCandidate`，不向所有普通查询强塞路由字段。`entry_retention.go` 和 `entry_*.go` 测试属于同一 `chaindedup` 包；原独立入口去重包及调用入口已删除，没有兼容转发层。

普通策略的 `Candidate.Nodes/Edges/Relations` 与出现级策略的 `Candidate.Chain` 分别表达所需事实。函数身份投影及精确键由 `chainfuncsflow` 提供，不能通过函数名或正文哈希猜测。

`EntryCandidate` 还携带注册位置、`BindingKey`、`Canonical`、`GroupKey`、有序 `Occurrences` 和 `Incomplete`。入口前缀覆盖要求非空且相同的比较边界、完整发生身份、明确 callable 根节点及唯一 API 覆盖项。不同路由、分支、端点、递归次数、未知调用位置、数据流边和不完整路径均不因入口相同而合并；多个路由共享 handler 时保留歧义。

多阶段处理由调用方明确排序，例如：

```text
调用方确认比较边界
→ RetainEntries：入口别名、入口前缀覆盖
→ 根据保留索引选择原始记录
→ 可选 Retain／Deduplicate：一种明确的链路策略
→ 调用方整理来源元数据
```

单阶段工具的索引相对于该阶段输入，统一入口负责映射回最初记录。排序与代表偏好不建立等价关系；入口的 API／长链优先也不替换其他链路策略的选择顺序。RuleScan 与 UI 继续按各自已提供的事实调用；UI 当前只提供入口别名事实，不因包合并自动开启入口前缀覆盖。

`ruleengine/resultdedup` 消费通用能力，负责跨规则处理顺序和来源整理；规则结果只额外保留漏洞类型边界；主规则、`matched_rules` 及原始证据由业务适配器管理。sink／函数分组服务二阶段审计，独立于链路去重。

## 未知事实、预算与证据边界

语义与覆盖策略保留既有节点规范化行为；`SemanticDedup` 的相邻重复节点折叠不能用于阻止递归。精确链路和函数流策略保留显式递归出现次数；缺失必要位置、函数归属或明确转换事实时独立保留。入口前缀覆盖同样保留未知及不完整记录。

所有选择都发生在查询之后，不改变遍历次数、`max_node_occurrences`、深度、pair 状态、gap、截断原因、统计或快照身份。调用方保留原始 `FlowEvidence` 及执行完整性；不能用保留数量重建完整性，也不能把执行可达升级成污点传播证明。

`tools/queryserv.QueryChainFacts` 在原 Session 租约内读取，并可绑定原始快照身份。流身份由实际节点、调用位置、关系及所选算法决定。查询结果在同一图快照内比较，不把分类标签或规则确认要求加入身份；截断及不完整信息继续保留。不同图快照必须隔离。

```go
groups, err := chaindedup.DeduplicateChains(chains, chaindedup.Options{
    Steps: []chaindedup.Step{
        chaindedup.StepEntries,
        chaindedup.StepExact,
        chaindedup.StepCovered,
    },
})
```


公共 FlowQueryOptions 通过 result_dedup_steps 暴露同一有序计划，与非空 result_dedup 互斥。显式空列表与省略有区别，并参与查询缓存身份。Options.ResolveSteps 返回已校验的有效步骤，供调用方按需准备函数事实。Covered 步骤会保留多个不同 API 归属的公共后缀，避免后续覆盖撤销入口阶段的歧义保护。
