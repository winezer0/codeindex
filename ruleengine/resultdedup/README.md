# 多规则结果归并

`resultdedup.DeduplicateRuleResults` 接收调用方校验后的结果，不读取图、规则库或审计状态。依赖方向为业务适配器 → 本包 → `chaindedup`／`chainfuncsflow`，基础链路工具不认识规则。

零值 Options 执行默认顺序：精确链路去重 → 不含端点 API 的具体函数调用流归并。前者复用 `RetentionExactChainDedup`；后者复用纯函数流投影及 `PreferRepresentative` 组内代表排序，保持置信度、长度、稳定身份排序。两阶段均返回原始输入中的代表，不拼接证据。

`DeduplicateRuleResults(candidates, Options{Scheme: scheme})` 新增显式方案：

| 方案 | 行为 |
| --- | --- |
| `exact` | 精确链路身份去重，忽略规则 ID 和命中范围；保留实际链路发生位置 |
| `entries` | 入口别名／前缀整理后精确去重；优先真实 API 链 |
| `covered` | 先按连续节点和完整有序发生关系覆盖子链，再将直接语法命中归入唯一兼容且拥有同一精确操作的保留链 |
| `function_flow` | 入口及精确整理后，按不含端点 API 的具体函数调用流归并；显式宽松选项 |
| `nearby_line` | 复用 `chaindedup.QueryNearbyLine`，在相同来源和具体函数流下归并同一精确函数内、整组跨度不超过 5 行的 sink，允许端点 API 不同 |

调用方可通过 Options{Steps: []chaindedup.Step{chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepNearbyLine}} 指定原始步骤。规则层只构造分类、确认合同与上下文边界，并汇总规则来源，全部链路决策复用 chaindedup.DeduplicateChains。函数流步骤在规则结果入口忽略端点 API。

步骤列表与预设同时提供会报错。非 nil 的空 Steps 保留所有记录，零值 Options 使用默认精确及函数流步骤。默认精确阶段保留 ExactContext 匹配范围边界，显式方案与步骤将规则命中范围作为来源元数据。默认与显式方案均隔离 Incomplete 和 Entry.Incomplete。

所有步骤持续保留原始代表、matched_rules、短链描述和已记录的附近行区间。后续精确或入口步骤不能重置此前区间，后续附近行步骤不能拆开已选择的组。顺序改变可能改变代表。

附近行方案同时处理同一规则的 OR 匹配结果和不同规则的结果，仍要求分类、确认合同及证据上下文兼容。`SinkLineMin/Max` 是两个整数的历史跨度，不是证据；必须随保留记录回传，以免重复处理后跨越 5 行限制。它不覆盖没有完整函数流的语法记录，不改变 sink／函数审计分组。附近行不保证同一对象或漏洞，默认不开启。

`Entry` 提供权威入口事实；`Incomplete` 隔离不完整记录。`Chain.OperationID` 必须是调用方通过原生语法事实验证的精确操作身份，不能使用文件加行号。`Chain.DirectOperation` 只表示没有完整链的直接操作观察。多个真实分支拥有同一操作时，不任意把直接记录分配给其中一支；无操作事实、未知合同及不同确认要求均独立保留。

显式方案区分查询根与实际入口：规则查询根、命中范围属于来源元数据；实际来源、调用位置及目标属于链身份。业务适配器仍必须通过 `Category/Contract/Context` 隔离污点证明、仅执行路径和其他确认义务。完整证据只属于选中的原记录，不从被归并记录转移证明。

`Candidate` 输入包含：

- `Chain`：原查询链路、置信度、长度、稳定身份和显式查询边界。
- `Category`、`Contract`、`Context`：分类、确认合同和上下文，必须兼容才参与比较。分类或合同未知时独立保留。
- `ExactContext`：只限制精确阶段的原位置范围，允许随后经过显式函数流归并。
- `Matches`、`DuplicateChains`：已有规则来源与短链路描述，便于重复处理或重新选择代表时保留来源。

`Selection` 只提供保留项的原始索引、链路身份、排序后的规则来源和短链路描述。没有重复索引表，也没有其他候选的完整证据副本。调用方决定主记录字段与报告格式。

具体函数身份、所属函数位置、显式调用／返回关系不足时，只允许事实充分的精确去重；否则独立保留。递归、重入、不同闭包、不同分支函数和不同合同不相互覆盖。缺少完整链路的语法命中不会被函数流推断覆盖，可由 covered 方案执行上述精确操作覆盖。这里不提供 sink 分组或函数邻近分组。

```go
results, err := resultdedup.DeduplicateRuleResults(candidates, resultdedup.Options{
    Steps: []chaindedup.Step{
        chaindedup.StepEntries,
        chaindedup.StepExact,
        chaindedup.StepNearbyLine,
    },
})
```


Options.ResolveSteps 提供有效计划检查，包含历史默认。MGSAST scanner 通过 result_dedup_steps 接入，显式方案使用原生 exact_chain_dedup 前置保留调用位置；证据增强后仅执行指定的链路步骤。默认配置保持原行为，显式空列表关闭该阶段归并。相关名称、边界及例子见 MGSAST docs/查询与RuleScan去重方案说明.md。
