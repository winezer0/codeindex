# 多规则结果去重

`resultdedup.DeduplicateRuleResults` 在同一图快照的结果批次内复用 `chaindedup.DeduplicateChains` 比较流，只额外按统一漏洞类型 `Category` 隔离规则结果。不读取图、规则库或审计状态，不把规则 ID、级别、CWE、确认要求、查询根、命中范围或 source 匹配标记加入链路身份。

零值 Options 执行 `Entries → Exact → FunctionFlow → Covered → NearbyLine`，默认启用附近行归并。显式预设保持各自步骤，不隐式追加 NearbyLine：

| 方案 | 步骤 |
| --- | --- |
| `conservative`（保守） | Entries（入口表示去重）→ Exact（精确链路去重） |
| `balanced`（均衡） | Entries（入口表示去重）→ Exact（精确链路去重）→ Covered（覆盖子链去重） |
| `aggressive`（激进，默认） | Entries（入口表示去重）→ Exact（精确链路去重）→ FunctionFlow（函数调用流归并）→ Covered（覆盖子链去重）→ NearbyLine（同函数附近行归并） |
| `exact` | Exact |
| `entries` | Entries → Exact |
| `covered` | Entries → Covered |
| `function_flow` | Entries → Exact → FunctionFlow → Covered |
| `nearby_line` | Entries → Exact → NearbyLine |

入口归并要求权威绑定及完整相同执行后缀，优先 API 链。Exact 比较实际来源、顺序节点、完整调用位置和操作身份。Covered 比较连续路径及精确操作覆盖关系。规则结果的 FunctionFlow 忽略端点 API，属于较宽的函数流归并；它可能把不同规则或证据标签下的相同函数流归为一项。NearbyLine 保留实际来源约束，要求具体函数流相同、sink 同属精确函数且整组跨度不超过 5 行，允许不同 API。

Options.Steps 按调用者填写的顺序执行，允许重复；不能同时填写预设。非 nil 空列表关闭此阶段去重，不隐式插入步骤。多个阶段不保证可交换，后续步骤不能拆开已经归并的组。

`Candidate` 提供：

- `Chain`：原始流及代表选择信息；规则入口不采用其中的查询 GroupKey 作为额外边界。
- `Category`：统一漏洞类型；未知类型独立保留。
- `Entry`、`Incomplete`：权威入口事实及不完整标记。
- `Matches`、`DuplicateChains`：规则来源和简短链路描述。
- `SinkLineMin/Max`：附近行组的历史跨度，重复处理时必须回传。

`Selection` 返回原始主项索引、链身份、规则来源、短描述和历史跨度。主项保留自己的级别、证据、证明标记和确认要求，不接收其他记录的证明，不拼接路径；归并本身不证明漏洞成立。调用流与污点流依实际流比较，不按证据标签隔离。不同精确函数、调用位置和关系是否可合并由选择的链路算法决定。

不完整记录保持独立，去重不修改查询预算、原始路径和截断诊断。未知函数事实禁止函数流推断，但位置完整时仍可精确去重。Covered 归并无链路语法记录时，要求原生语法验证的完整操作身份，不能使用文件加行号；多个独立链精确覆盖同一操作时移除直接记录，将其来源同时附到所有覆盖链，完整分支仍分别保留。

已删除 `Contract`、`Context`、`ExactContext` 输入字段。调用方需直接迁移到按流和漏洞类型构造输入，不保留旧字段适配。

```go
results, err := resultdedup.DeduplicateRuleResults(candidates, resultdedup.Options{
    Steps: []chaindedup.Step{
        chaindedup.StepEntries,
        chaindedup.StepExact,
        chaindedup.StepCovered,
        chaindedup.StepNearbyLine,
    },
})
```

Options.ResolveSteps 提供有效计划检查。MGSAST scanner 通过 result_dedup_steps 接入；具体配置和真实样例见 MGSAST docs/查询与RuleScan去重方案说明.md。
