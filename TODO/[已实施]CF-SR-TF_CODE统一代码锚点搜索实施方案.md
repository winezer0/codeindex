# CF/SR/TF 与 WebUI 统一代码锚点搜索实施方案（重新设计版）

> 历史文档：其中 SR、`rule_name`、全局 matcher 和 Source-only 自动猜测 Sink 的设计已废弃。当前实施以 `TODO/[已实施]CF-TF统一方向查询最终重构实施方案.md` 与 `mgsast/docs/调用流搜索与安全审计原理.md` 为准。

## 0. 当前实施结论

截至当前代码状态：

| 能力 | 状态 | 说明 |
| --- | --- | --- |
| mgsast/codeanchor 基础包 | 已实施 | 已完成范围解析、多候选、排序、作用域、fallback 和绑定模型 |
| CODE 正则到图节点 | 已实施 | regexscan 已调用 codeanchor |
| Finding 锚点字段 | 已实施 | 已传播 Matched、Traversal、Carrier 和候选节点信息 |
| CF | 基本实施 | 多候选端点进入 PairPath 搜索 |
| SR | 基本实施 | CODE Sink 进入既有反向 Sink 搜索 |
| TF 槽位 | 基础实施 | returns_to、arg_of 和 PairPath/Neighborhood 槽位传递已接入；统一端点归一化已接入 Rule Scan 与 WebUI |
| TF 单端方向探索 | 待收口 | Source-only/Sink-only 应按给定方向探索，不再猜测另一端，也不使用全局规则 matcher |
| WebUI 规则级 discovery 上下文 | 待移除 | `rule_name` 和全局 matcher 不属于交互式调用流搜索的端点选择依据 |
| WebUI 代码范围搜索 | 待重构 | 当前 CODE 会直接把正则命中自动转换为查询根；目标方案改为统一输入框、候选节点展示和用户选点 |
| CodeSources/CodeSinks 新规则字段 | 不实施 | 后续决定保持现有 sources/sinks 规则格式 |
| 复杂 TF Carrier | 部分实施 | memory、field、container、callback、async 等依赖底层图事实或 FullValueFlow |
| 无 TraversalNode 的值节点搜索 | 已实施基础版 | TF 允许 CarrierNodeID 直接作为查询端点；CF/SR 仍要求可调用遍历节点 |

当前不能将本方案整体视为完成。下一阶段重点不是重新设计 codeanchor，而是收口候选到 TF 查询的边界和验证矩阵。

## 1. 结论

代码锚点能力暂时完整保留在 mgsast 内，作为 mgsast 内部可复用能力。不新建 codeindex/codeanchor 包，也不把规则审计逻辑下沉到 CodeIndex。

统一调用关系：

    regexscan CODE 命中
        -> mgsast/codeanchor 解析源代码范围
        -> GraphNodeProvider 获取多个候选节点
        -> CF/SR/TF 使用候选节点搜索图

    WebUI CODE 候选查询
        -> mgsast/codeanchor 解析源代码范围
        -> 展示 occurrence 和候选 Node
        -> 用户选择明确 Node ID
        -> 复用已有 CF/TF 流搜索

这样可以先快速交付四个入口，同时保留以后把 codeanchor 独立为跨项目库的可能性。当前不提前抽象跨项目公共包，避免稳定性不足的接口扩散。

## 2. 设计边界

### 2.1 codeanchor 负责

1. 文件路径归一化、相对路径和绝对路径匹配。
2. 行列范围重叠判断。
3. 文件范围内的节点候选查询。
4. 候选排序、去重、截断和作用域歧义处理。
5. 精确命中节点、遍历节点、TF 载体节点之间的绑定。
6. 返回候选状态和缺口原因。

### 2.2 codeanchor 不负责

1. 不解析规则语义，不依赖 Finding、Rule、AuditFlow。
2. 不执行 CF、SR、TF 图搜索。
3. 不直接访问 SQLite、queryserv 或具体存储实现。
4. 不决定路径是否 verified。
5. 不负责 WebUI DTO、SARIF 和报告展示。

依赖方向保持为：

    regexscan/WebUI -> mgsast/codeanchor -> mgsast/graphprov

codeanchor 只依赖 graphprov.GraphNodeProvider。GraphProvider 的 SQLite 实现、内存实现和测试替身由调用方装配。

## 3. 新增目录和文件

只增加 mgsast 内部包，不增加 mgsast/tools、mgsast/utils 等泛化目录：

    mgsast/codeanchor/
        types.go       范围、角色、候选、解析结果、绑定模型
        resolve.go     路径归一化、范围查询、可调用节点回退
        ranking.go     候选排序、去重、截断
        binding.go     Matched、Traversal、Carrier 绑定
        resolve_test.go
        binding_test.go

现有包只做接入：

    mgsast/scanengine/regexscan/
        scanner.go     调用 codeanchor，删除重复位置绑定逻辑
        code_search.go CODE 结果组装和分支去重

    mgsast/scanengine/types/
        types.go       Finding 增加锚点和证据字段

    mgsast/scanengine/rule/
        rules.go       保持现有 sources、sinks、mode、locate 规则格式

    mgsast/webui/
        flow_anchor_routes.go   CODE 候选解析 HTTP API 和 DTO
        flow_rule_search.go     复用 textsearch/codeanchor，停止直接发起流查询

    mgsast/webui/frontend/src/
        flow_endpoint_picker.tsx   Source/Sink 共用的 NODE/CODE 输入与选点组件
        pages/flow_search_page.tsx 页面状态编排和最终 Node ID 流查询

具体文件可在实施时按 400 行和单包文件数量限制调整，但必须保持：后端只有一个 CODE 候选解析入口，前端只有一个端点输入组件，不得保留第二套隐藏输入表单。

## 4. 核心模型和 API

坐标统一使用项目公共约定：1-based，未知值为 0。Tree-sitter 等原始坐标只在适配边界转换一次。

建议 API：

    type SourceRange struct {
        FilePath string
        StartLine int
        StartCol int
        EndLine int
        EndCol int
    }

    type AnchorRole string

    const (
        AnchorSource AnchorRole = "source"
        AnchorSink AnchorRole = "sink"
    )

    type Candidate struct {
        MatchedNode *graphprov.GraphNode
        CallableNode *graphprov.GraphNode
        Relation RangeRelation
        LocationSource string
        MatchScore int
        IsValueNode bool
    }

    type Binding struct {
        MatchedNodeID string
        TraversalNodeID string
        CarrierNodeID string
        Role AnchorRole
        LocationSource string
        EvidenceStatus string
        GapCodes []string
    }

    type ResolveRequest struct {
        Range SourceRange
        SourceRoot string
        WorkspaceID string
        RepoPrefix string
        ProjectID string
        ScopeID string
        MaxCandidates int
    }

    type Resolution struct {
        Candidates []Candidate
        Status string
        GapCodes []string
    }

    func Resolve(
        ctx context.Context,
        provider Provider,
        request ResolveRequest,
    ) (Resolution, error)

    type Provider interface {
        graphprov.GraphNodeProvider
        FileNodes(context.Context, string) ([]*graphprov.GraphNode, error)
    }

`RangeRelation` 至少区分 `exact`、`contained`、`enclosing` 和 `container`。MatchedNodeID 保留覆盖源代码位置的节点。TraversalNodeID 用于无人参与的 RuleScan 自动端点投影；WebUI 用户选点后不得用 TraversalNodeID 替换所选 Node。CarrierNodeID 仅用于 TF 的值流载体。

函数和方法优先的含义是：优先作为 TraversalNodeID，不是用函数节点替换精确命中的表达式、调用或变量节点。这样既保留证据精度，又能提高调用流和控制流搜索率。

## 5. 多候选命中策略

默认返回多个候选比强行选择一个节点更安全。尤其是以下情况不能只保留一个结果：

1. 一个表达式同时覆盖调用节点、参数节点和变量节点。
2. 同一行存在多个语句或多个调用。
3. 代码节点和函数节点范围嵌套。
4. 同一文件存在多个作用域或多个分析版本。
5. 解析器产生的节点范围不完全一致。

规则：

1. 先返回精确范围候选，再考虑可调用节点回退。
2. 默认最多保留 8 个候选；调用方可以降低上限，不允许无界扩展。
3. 设计目标是每个候选独立创建 CF/SR/TF 搜索分支；当前 codeanchor 会保留所有候选，但部分 regexscan 规则流入口仍要求 TraversalNodeID，因此只有精确值节点而没有可调用拥有者的候选可能只保留为证据，尚未完全进入 TF 搜索。
4. 搜索结果按完整边序列、端点和模式去重，不按文件行号简单去重。
5. 候选全部无法绑定时返回 code_only；不得随意选第一项伪造 verified。
6. 候选被截断时增加 candidate_truncated 缺口。

候选排序依次为：

1. 完整覆盖范围。
2. 与目标范围的最大交集。
3. 节点范围最小。
4. 列坐标精确优先于仅行坐标。
5. 起始位置距离最小。
6. 节点类型优先级：函数、方法、闭包、调用、参数、返回、值、字段、语句。
7. 节点 ID 字典序，保证结果稳定。

“函数、方法优先”只影响遍历绑定和候选排序；当存在精确的调用或值节点时，不能丢弃 MatchedNodeID。

## 6. 范围解析流程

### 6.1 路径和作用域

1. 统一分隔符、大小写规则和相对根目录。
2. 同时支持仓库相对路径、项目相对路径和绝对路径。
3. 使用 FileNodes 或现有等价的文件节点查询，不做全图扫描。
4. ScopeID、ProjectID、RepoPrefix 可参与过滤。
5. 同一路径跨多个作用域且请求未指定作用域时，返回 scope_ambiguous，不任意选择。

### 6.2 范围匹配

1. 行列都已知时使用矩形范围相交。
2. 列未知时退化为行范围相交，并降低分数。
3. EndLine 或 EndCol 未知时按单点或单行处理；precision_degraded 的统一缺口传播尚未完成。
4. 节点没有合法范围时不作为精确候选，只允许作为索引元数据候选。

### 6.3 可调用节点回退

只有没有精确范围候选时，才调用已有 FindEnclosingCallable。

回退结果必须标记 callable_fallback，不能当作精确命中。找不到可调用节点时返回 code_only。provider 错误、上下文取消和作用域歧义返回错误或明确缺口，不能静默吞掉。

## 7. 节点绑定规则

本节的自动绑定规则只用于没有用户参与的 RuleScan。WebUI NODE/CODE 在用户选点后以所选 Node ID 为准，不允许再用自动绑定结果替换用户选择。

### 7.1 CF

1. MatchedNodeID 作为证据节点。
2. TraversalNodeID 优先使用函数、方法或闭包。
3. 以候选的 TraversalNodeID 作为 PairPath 端点。
4. 源和汇分别展开候选组合，结果按完整路径去重。

### 7.2 SR

1. 复用现有反向污点路径实现。
2. 将 codeanchor 绑定的 TraversalNodeID 传入现有 EnrichResolvedSinkReverseFinding 或等价入口。
3. 内部搜索可以反向进行，但对外结果恢复为 source 到 sink 顺序。
4. MatchedNodeID 保留在 Finding 中，用于定位原始代码证据。

### 7.3 TF

TF 不只绑定函数节点，必须区分遍历节点和数据流载体：

1. 精确命中值、调用、参数、返回、字段、容器节点时，优先作为 CarrierNodeID。
2. 命中函数、方法、路由或语句时，先绑定 TraversalNodeID，再通过已有 Neighborhood 或值流接口展开载体。
3. 载体展开必须校验 returns_to、arg_of、value_flow、memory-field-container 等合法关系。
4. 找不到载体或槽位时返回 candidate 或 execution_only，并记录 carrier_missing、slot_missing 等缺口。
5. 不允许把 callable fallback 直接标记为 TF verified。
6. 只有完整的 source 到 sink 数据流路径才能产生 verified。

不把 TF 的载体推断复制到 codeanchor；codeanchor 只返回可复用的候选和基础绑定，值流语义仍由现有 TF 查询内核负责。

## 8. CODE 规则配置（按现有规则格式收口）

本阶段不增加 CodeSources、CodeSinks、source_bindings、sink_bindings 或 entrypoints 字段。

当前规则语义保持为：

1. sources、sinks、mode、locate 仍是唯一规则配置入口。
2. CODE 的 CF/TF 规则中，sources 和 sinks 都是代码正则，分别产生 Source/Sink 文本命中。
3. 两侧命中都先通过 codeanchor 转成节点候选，再进入与 NODE 相同的 PairPath 查询。
4. CODE 的 SR 规则只使用 sinks 代码正则，因为 SR 本身没有 Source 端点。
5. NODE 规则的 sources 和 sinks 都只按图节点端点解析，不执行代码正则扫描。
6. WebUI 的统一端点输入按 Source/Sink 位置确定角色；CODE 候选解析请求携带角色，但这属于交互请求 DTO，不改变 Rule YAML 格式。
7. 不保留 sources 图节点 + sinks 代码正则的混合模式，也不进行旧规则兼容。

因此，Rule 的两种定位模式是互斥的：

~~~text
规则 CODE：Sources/Sinks 正则 → codeanchor → NODE 查询
规则 NODE：Sources/Sinks 图节点 → NODE 查询
~~~

Rule CODE 的单端和双端行为遵循规则模式本身，不通过“猜测某一侧是图节点”实现。WebUI Source-only 则只以用户选择的 Source Node 做正向调用流或值流探索，不自动发现或猜测规则 Sink。

## 9. Finding、报告和状态传播

Finding 增加：

    LocationSource string
    MatchedNodeID string
    TraversalNodeID string
    CarrierNodeID string
    AnchorRole string
    EvidenceStatus string
    CandidateNodeIDs []string

EvidenceStatus 建议值：

1. candidate：存在候选，但尚未完成图搜索。
2. verified：存在完整且符合模式的图路径。
3. code_only：只有代码命中，没有可绑定节点。
4. execution_only：存在执行或可调用绑定，但缺少完整值流/污点证据。

必须同步检查：

1. Finding clone、rebase、合并和去重。
2. SARIF、JSON、WebUI 报告投影。
3. 现有调用方对空节点 ID 的兼容。
4. 只允许完整路径更新为 verified；anchor 本身不能直接声明 verified。
5. confidence 由完整路径评分决定，不由正则命中或函数回退单独决定。

## 10. WebUI 统一输入与用户选点方案

WebUI 属于有人参与的交互式入口。NODE 和 CODE 都必须先展示候选，再由用户明确选择 Node；后端不得在流查询阶段替换用户已经选择的节点。两种模式只在“候选从哪里搜索”上不同，选点后的调用流和数据流查询完全一致。

### 10.1 单一输入模型

页面只保留一套 Source/Sink 端点输入组件：

~~~text
Source / Caller [统一输入框 + 已选 Node]
Sink / Callee   [统一输入框 + 已选 Node]

[ ] CODE 模式
~~~

这里的“一套输入框”是指 Source 和 Sink 各保留一个端点输入框，不再同时存在 `MultiNodePicker` 与 `sourceRule/sinkRule` 文本框两套输入。CODE 复选框只决定统一输入框的候选搜索后端：

| CODE | 输入解释 | 搜索位置 | 用户最终选择 |
| --- | --- | --- | --- |
| 未勾选 | Node 名称、限定名或节点搜索文本 | 图节点数据库 | 一个或多个明确 Node |
| 已勾选 | 源代码关键字或正则 | 项目源代码，再由 codeanchor 关联节点 | 一个或多个明确 Node |

禁止根据输入框形态、内容格式或是否包含正则字符隐式猜测模式。只有 CODE 复选框决定搜索代码还是搜索 Node 数据库。

### 10.2 NODE 交互流程

NODE 模式延续现有交互：

~~~text
用户输入节点关键字
    -> 调用现有 Node/Sink 搜索 API
    -> 前端展示模糊搜索候选
    -> 用户选择 Node
    -> 保存明确 from_ids/to_ids
~~~

1. Source 使用普通节点搜索。
2. Sink 在安全搜索开启时可以使用现有 Sink 候选搜索，否则使用普通节点搜索。
3. 节点类型、包、仓库、项目和 Scope 过滤继续作用于候选搜索。
4. 流查询阶段直接使用用户选择的 Node ID，不再次执行模式匹配或候选替换。

### 10.3 CODE 交互流程

CODE 模式不再输入文件路径和行号，也不在用户点击流搜索后直接自动选择 `CallableNode`。统一输入框中的关键字或正则先进入独立的锚点解析流程：

~~~text
用户输入代码关键字/正则
    -> textsearch 搜索源码 occurrence
    -> codeanchor.Resolve 查询每个位置的候选 Node
    -> 按 occurrence 分组返回代码片段和 Node 候选
    -> 前端展示推荐信息
    -> 用户选择一个或多个 Node
    -> 保存明确 from_ids/to_ids
    -> 调用既有流搜索
~~~

例如 `/unsafe/dig` 应展示：

~~~text
pkg/router.go:21
e.GET("/unsafe/dig", unsafe.DigHost)
  [ ] Contract http::GET::/unsafe/dig       推荐
  [ ] Event /unsafe/dig
  [ ] Route Fact Event
  [ ] Function pkg.InitRouter               外围节点

pkg/handler/unsafe/exec.go:29
// /unsafe/dig?host=...
  无可查询语义节点，仅保留代码证据
~~~

推荐候选只用于排序、标记和“应用推荐节点”操作，不得绕过用户确认直接发起路径查询。File、Package 等容器节点默认不可选；只有外围 Callable 的 occurrence 必须标记为低精度 fallback。

### 10.4 CODE 候选解析 API

新增独立候选解析入口，建议为：

~~~http
POST /api/codegraph/flow/anchors/resolve
~~~

请求只描述候选搜索：

~~~json
{
  "source_patterns": ["/unsafe/dig"],
  "sink_patterns": [],
  "workspace_id": "...",
  "repo_prefix": "...",
  "project_id": "...",
  "scope_id": "...",
  "package": "..."
}
~~~

响应按 pattern、role 和源码 occurrence 分组：

~~~json
{
  "occurrences": [
    {
      "pattern_id": "source:0",
      "role": "source",
      "location": {
        "file_path": "pkg/router.go",
        "start_line": 21,
        "start_col": 9,
        "end_line": 21,
        "end_col": 20
      },
      "code": "e.GET(\"/unsafe/dig\", unsafe.DigHost)",
      "status": "matched",
      "candidates": [
        {
          "node": {},
          "relation": "exact",
          "queryable": true,
          "recommended": true,
          "reason": "http_contract_at_match"
        }
      ],
      "gaps": []
    }
  ],
  "truncated": false
}
~~~

API 约束：

1. 解析 API 只搜索代码和返回候选，不执行 PairPath、Neighborhood 或反向搜索。
2. 候选必须携带完整 Node ID、节点类型、源码位置、范围关系和推荐原因。
3. 多个源码 occurrence 必须独立返回，不能提前合并为一个 Callable。
4. 无节点命中返回 `code_only`，不伪造 Node。
5. 截断、作用域歧义和 provider 缺口必须显式返回。
6. 后端推荐规则必须复用公共候选分类，不在前端复制节点语义判断。

### 10.5 选点后的统一流查询

NODE 和 CODE 完成用户选点后，都只使用既有 Node ID 请求：

~~~json
{
  "from_ids": ["selected-source-node-id"],
  "to_ids": ["selected-sink-node-id"],
  "include_call_flow": true,
  "include_data_flow": true,
  "depth": 12,
  "max_paths": 100
}
~~~

WebUI 不再向 `/api/codegraph/flow/search` 发送 `source_patterns`、`sink_patterns` 或 `code_mode`。锚点解析结果保存在页面状态中用于展示；图查询以用户选中的 Node ID 为唯一事实来源。迁移完成后删除 WebUI 专用的“一次请求内 CODE 正则搜索并立即查询”分支，不保留旧交互兼容。

用户选择 Contract、Function 或 Value Node 后，既有端点标准化仍按查询模式工作：

1. 调用流直接使用明确节点作为调用查询根，不得替换用户选择。
2. TF Source 对普通执行节点调用 `ResolveSourceEndpoints`/`DiscoverSources`。
3. TF Sink 对普通执行节点调用 `ResolveSinkEndpoints`/`DiscoverSinks`。
4. 直接可用的 Carrier 和槽位继续使用现有 TF 约束。
5. Source-only 是正向调用流或值流探索，不猜测规则 Sink，也不产生漏洞结论。

### 10.6 切换模式和页面状态

CODE 复选框切换时遵循以下状态规则：

1. Source/Sink 输入框组件和布局保持不变，只切换搜索 provider、占位提示和候选展示模板。
2. 保留当前输入文本，方便用户以相同关键字切换搜索域比较结果。
3. 清空已选 Node、旧候选列表和旧路径结果，防止把另一搜索域的选择静默带入查询。
4. CODE 模式候选按源码 occurrence 分组；NODE 模式候选按节点搜索结果展示。
5. 用户必须重新确认选择后才能执行流搜索。
6. 请求取消、输入防抖、候选预算和过期响应丢弃逻辑在两种模式下保持一致。

### 10.7 与 RuleScan 的边界

交互式 WebUI 和无人参与的 RuleScan 只复用候选发现与端点解析能力，不复用选点策略：

~~~text
WebUI NODE：Node 数据库模糊搜索 -> 用户选 Node ID
WebUI CODE：源码搜索 + codeanchor -> 用户选 Node ID

RuleScan NODE：Node pattern -> 系统保留全部兼容候选
RuleScan CODE：源码正则 + codeanchor -> 系统按确定性规则投影候选
~~~

WebUI 的“推荐节点”不能反向成为 RuleScan 自动选择的唯一依据；RuleScan 必须继续保留同层多个有效候选及独立证据传播。

### 10.8 WebUI 单端 TF

用户完成选点后，单端 TF 复用现有端点标准化：

1. Source-only 只做正向执行流和值流探索，不使用全局 matcher、`rule_name` 或规则目录猜测 Sink。
2. Sink-only 只做反向调用流和值流探索，不猜测 Source。
3. 单端结果只能是 candidate 或 execution_only，不能标记 verified。
4. 双端 source/sink 使用 PairPath，存在完整数据流路径时才可 verified。
5. `arg_of`、`returns_to`、ArgumentIndexes 和 ReturnIndexes 必须在查询阶段生效。

## 11. CodeIndex 的职责边界

本次不把 codeanchor 放入 CodeIndex。CodeIndex 继续负责：

1. 图节点读取和现有索引查询。
2. PairPath、Neighborhood、dataflow 查询。
3. CF/SR/TF 的图遍历、边合法性和槽位约束。

如初版性能不足，只允许在现有 GraphNodeProvider 能力上增加可选 RangeNodeProvider，例如按文件和范围直接索引节点。其接口由 mgsast 使用方定义，codeanchor API 不变。先用 FileNodes 加本地范围过滤完成第一版，避免过早改动 CodeIndex 公共契约。

## 12. 性能和安全边界

1. 单次范围默认最多 8 个节点候选。
2. codeanchor 候选默认最多 8 个。
3. TF 载体、边和路径预算由现有 WebUI、PairPath、Neighborhood 和 FullValueFlow 预算共同约束；“每个候选最多 16 个载体”尚未形成统一实现契约。
4. 限制候选、载体、边和路径的总预算。
5. 达到预算时返回截断缺口，不静默丢结果。
6. 缓存键至少包含作用域、文件、范围、角色、模式、规则绑定和分析版本。
7. 优先查询单文件，不做全库节点扫描。
8. context 取消必须及时返回。
9. provider 错误、作用域歧义和超预算与普通无命中区分开。

## 13. 实施顺序

### 阶段一：锁定公共能力（已完成基础部分）

1. 复核 graphprov.GraphNodeProvider、FileNodes、FindEnclosingCallable 的现有能力。
2. 新建 mgsast/codeanchor，实现模型、路径、范围、排序和回退。
3. 编写多候选、函数/方法优先、范围退化和作用域歧义测试。

### 阶段二：接入扫描和 Finding（已完成）

1. 迁移 regexscan 的 CODE 位置绑定到 codeanchor。
2. 增加 Finding 字段及 clone、rebase、报告传播。
3. 保持现有 sources、sinks、mode、locate 字段，不增加 CodeSources、CodeSinks；CF/TF CODE 的两侧都按正则扫描。

### 阶段三：按优先级交付 CF、SR、TF（基础链路已完成，复杂 TF 待收口）

1. CF：多候选端点、PairPath、完整路径去重。
2. SR：复用反向污点入口、恢复 source 到 sink 顺序。
3. TF：CarrierNodeID、基础载体映射、槽位约束、统一端点归一化和状态传播已完成；memory、field、container、callback、async 等复杂绑定仍依赖底层图事实或 FullValueFlow。

### 阶段四：WebUI 统一输入与用户选点（已完成）

1. 增加只负责候选发现的 `/api/codegraph/flow/anchors/resolve`。
2. 把 `MultiNodePicker` 与 `sourceRule/sinkRule` 两套输入收敛为 Source/Sink 共用的统一端点输入组件。
3. CODE 未勾选时查询 Node 数据库；CODE 勾选时查询源码 occurrence 和 codeanchor 候选。
4. CODE 候选按 occurrence 分组，显示代码片段、范围关系、推荐原因、fallback 和 gap。
5. 用户明确选择 Node 后，统一通过 from_ids/to_ids 调用流搜索。
6. 删除 WebUI 在 `/flow/search` 内自动执行 CODE 正则并立即选取 Callable 的分支。
7. 删除 WebUI Source-only 的 `rule_name`、全局 matcher 和自动猜测 Sink 行为，恢复为纯方向探索。
8. 保留现有 TF 的 returns_to、arg_of、ArgumentIndexes 和 ReturnIndexes 约束。
9. 切换 CODE 时保留查询文本，但清空选择、候选和旧路径结果。

### 阶段五：验收（进行中）

1. 已运行 codeanchor、flowresolve、regexscan、pathmatch、webui 相关测试和 HTTP/SQLite 集成回归。
2. 已检查主要包依赖方向、循环依赖和文件规模。
3. 全部复杂 TF 绑定、Sink discovery 的真实图谱回归和完整报告投影仍需专项验收。
   - 已补充 `os/exec.Command` Sink-only 真实 SQLite 回归，并修复无 Source 时反向 TF 以空 roots 启动的问题。
4. implementation-notes.md 已记录当前取舍。
5. 所有实现和验收完成后，才把本文件重命名为带有 [已实施] 前缀的文件。

## 14. 测试矩阵

### codeanchor

覆盖：

1. 同一函数内多个命中。
2. 调用、参数、变量、字段、语句、函数范围嵌套。
3. 函数、方法、闭包作为 TraversalNodeID 的优先绑定。
4. 列坐标缺失、行范围退化、路径归一化。
5. 作用域歧义、候选截断、无节点 code_only。
6. provider 错误和 context 取消。

当前已覆盖的核心用例包括多候选、callable fallback、scope 歧义、code_only、Carrier 绑定、无 TraversalNode 的 TF 直查和稳定排序。

### CF/SR/TF

1. 多候选组合和完整路径去重。
2. MatchedNodeID 与 TraversalNodeID 同时保留。
3. SR 反向搜索后顺序恢复。
4. TF 值节点、函数节点、路由节点的载体绑定。
5. returns_to、arg_of、value_flow、字段容器关系。
6. 单端不产生 verified，双端完整路径可产生 verified。

当前 CF、SR、基础 TF 和槽位传播已有回归；memory、field、container、callback、async 绑定以及复杂 Carrier 展开尚未全部覆盖。

### WebUI 和回归

1. 同一 Source/Sink 输入组件在 NODE 与 CODE 间切换，不出现第二套输入框。
2. NODE 输入调用图节点数据库搜索，并由用户选择明确 Node。
3. CODE 输入调用源码搜索，按 occurrence 展示多候选，并由用户选择明确 Node。
4. `/unsafe/dig` 的 `router.go:21` 推荐 HTTP Contract；`exec.go:29` 注释只显示 code_only，不生成可查询根。
5. 用户选择 Contract 后得到 `http::GET::/unsafe/dig -> unsafe.DigHost -> os/exec.Command`，不再自动查询 `InitRouter` 的 6 条噪声路径。
6. 用户主动选择外围 Callable 时尊重其选择，不在后端替换为 Contract。
7. CODE 切换保留输入文本并清空 Node 选择、候选和旧结果。
8. CODE 候选解析取消、过期响应、截断、scope 歧义和无节点状态均可见。
9. 最终 `/flow/search` 请求只携带 from_ids/to_ids，不携带 CODE pattern。
10. 原有明确 Node ID 流搜索结果不变。
11. Memory、SQLite provider 的候选解析行为一致。
12. RuleScan CODE 不受 WebUI 用户选点状态影响，并继续保留多候选独立证据。

当前 WebUI 已覆盖统一输入、CODE 候选选择和仅以 Node ID 发起路径查询；真实 SQLite 候选解析回归已补充。SARIF 锚点字段仍需单独确认是否应纳入公开输出契约。

完整、可复用或跨文件测试统一放在 vulndemo；单元测试中的最小数据可以硬编码。遵守项目统一 GOCACHE、GOMODCACHE 和 workspace 测试脚本规范。

## 15. 关键验收标准

1. CF/SR/TF 和 WebUI 均只通过 mgsast/codeanchor 解析代码位置。
2. 不再存在 regexscan、WebUI 各自维护的范围匹配和函数回退逻辑。
3. 多候选默认安全保留，函数和方法优先用于遍历绑定。
4. 精确命中节点、遍历节点和 TF 载体节点可独立追踪。
5. code_only、candidate、execution_only、verified 状态语义清晰。
6. CodeIndex 只承担图查询和遍历，不承担规则或 WebUI 代码定位。
7. CODE 候选解析与既有 Node ID 流查询分离，不会改变明确节点查询语义。
8. 第一版不要求抽离为跨项目库；未来如有第二个项目复用，再基于稳定 API 抽取。
9. 规则格式不增加 CodeSources、CodeSinks、source_bindings、sink_bindings、entrypoints。
10. 无 TraversalNode 的精确值节点必须有明确的 TF 处理结论：进入合法 Carrier 查询，或返回可解释缺口，不能静默丢弃。
11. 复杂 TF 绑定和 FullValueFlow 失败必须保留 candidate、execution_only 或 gap，不得误报 verified。
12. WebUI 只保留一套 Source/Sink 端点输入；CODE 复选框是唯一搜索域开关。
13. WebUI NODE 和 CODE 都必须经过用户选点，最终流查询只使用明确 Node ID。
14. CODE 候选解析与路径查询必须是两个独立请求，解析候选不得产生图路径或漏洞结论。
15. 用户选择的节点是交互式查询的权威端点，不得被 Callable fallback 或推荐候选静默替换。

## 16. 当前未收口项

1. 复杂 memory、field、container、callback、async 绑定的统一证据传播。
2. precision_degraded 等范围精度缺口的统一状态。
3. 每个候选的 Carrier 数量和总预算是否需要形成 graphprov 公共契约。
4. SARIF 是否公开输出代码锚点字段。
5. `/unsafe/dig` 真实 SQLite 场景中“推荐 Contract → 用户选点 → 路径搜索”的端到端浏览器回归。
6. CODE 候选解析的过期响应、截断和 scope 歧义前端可见性回归。

## 17. 暂不实施

1. 不新建独立 codeindex/codeanchor 模块。
2. 不重构全部 CodeIndex 查询接口。
3. 不引入全库范围索引，除非 FileNodes 方案被性能测试证明不足。
4. 不把路径匹配、报告 DTO、规则解析放入 codeanchor。
5. 不用单个函数节点替换所有精确命中节点。
