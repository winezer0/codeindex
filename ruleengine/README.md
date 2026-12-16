# Rule 公共能力

## 当前可用

- `rule`：规则定义、严格 YAML/JSON 解码、校验、文件加载及目录管理。
- `plan`：调用方冻结目标的规范化、规则内容摘要及确定性扫描计划。
- `engine`：完整规则扫描门面、冻结计划执行、结构化失败、路径保留、去重、排序和源码摘录。
- `finding`：原生候选及文本/图证据映射，保留 occurrence、root 和查询形态。
- `extractor`、`sarif`、`scanconfig`、`rulecheck`：源码摘录、SARIF 输出、扫描配置及规则库检查。
- `codematch`：在一次有界源码扫描中执行多条 CODE 规则，保留逐规则匹配、source/sink 身份、失败与扫描计量。
- `endpoint`：基于原生符号身份及有界节点目录解析规则端点；区分可验证候选、诊断建议和查询不完整。
- `entrypoint`：通过公共目录关联 HTTP／其他契约、配置键及实现节点，保留原始关系、反向前缀、快照与不完整诊断。
- `graphmatch`：统一 NODE 规则的身份选择、外部入口关联、端点过滤与 TF 槽位准备；保留同一外部 source 的全部 handler 上下文及失败前证据。
- `codeanchor`：通过同一原生目录与范围查询解析 CODE 锚点；保留精确证据、callable、carrier、目录快照及截断前候选数量。
- `codegraph`：按文本 occurrence 准备锚点和槽位，独立查询每个 occurrence pair，保留未处理、被规则过滤和无法绑定的解释。
- `pathmatch`：把规则、已准备端点和预算编译为原生成对/单端流查询，保留槽位、部分结果及选择缺口；不另建图遍历或查询运行时。
- `valueendpoint`：在当前查询快照内完成 TF 参数/返回槽位发现与端点规范化，保留 source/sink 和根节点归属；不实现第二套图遍历。
- `evidencekind`、`severity`：中立确认契约和严重程度枚举。

`builtin` 嵌入默认规则，`catalog` 将其与调用方指定的用户目录及启停策略合并，`rulehttp` 提供共享管理与规则测试接口。MGSAST 保留自己的用户规则配置和审计适配；本模块无需依赖 MGSAST。规则前端位于 `cmd/codeindexui/frontend/src/rules`，仅属于 CodeIndexUI，不提供跨应用前端包。

## 独立扫描入口

完整应用扫描优先使用 [engine](engine/README.md)：提供 `RunWithContext`、`RunWithDiagnostics`、模式选择和冻结计划执行，返回原生 `finding.Finding`。下述根入口供需要直接处理逐规则文本/图执行结果的调用方使用；两者共用同一匹配与增强权威实现。

`ruleengine.Scan(ctx, request)` 接受调用方提供的规则和已有 `queryserv.Session`。CODE 模式共用一次有界文本扫描，所有图规则借用同一快照租约，依次执行准备、公共流查询及原生候选构建。规则独立保留错误与部分结果；无 Session 的 direct/CODE 规则仍可执行，图规则明确报告能力缺失。

```go
result := ruleengine.Scan(ctx, ruleengine.Request{
    Code: codematch.Request{Root: sourceRoot, Rules: selectedRules},
    Session: session,
    Options: toolscontract.FlowQueryOptions{MaxDepth: 16, Limit: 100},
})
for index, item := range result.Rules {
    // Always inspect both partial evidence and completeness/error fields.
    consume(selectedRules[index], item)
}
```

`selectedRules` 使用 `rule.Rule.Validate` 的完整契约，可由 `rule.NewLoader(paths...).Load()` 提供；根入口不会绕过规则元数据、格式或模式校验。冻结输入清单通过 `Code.Files` 与 `Code.Frozen` 传入。`RuleResult.Text`、`Node`、`Code` 分别保存文本证据及两种定位模式的图执行结果，位置与输入规则一致。

该入口不生成基础索引、不关闭调用方 Session，也不调用 Provider。传入可选的 `Enhancement` 时，在首轮扫描释放全部读租约后，按有界候选执行一次增强及重试；新快照重新准备端点。增强生产者及发布资源由组合根装配，不在读取回调中执行写入。未注入增强能力时，仅保留首次原生查询证据。Graphprov DTO 的剩余应用消费者仍在迁移，不能据此宣称 Graphprov 已移除。

模型复核、审计编排和最终报告继续属于调用方。匹配候选不表示漏洞已确认；未知、截断和查询失败必须保留。

## 原生图候选

`pathmatch.MaterializePair` / `MaterializeNeighborhood` 复用原生路径节点，仅对缺失 ID 发起一次固定快照的批量补读。跨快照证据拒绝进入候选；同快照补读失败保留已有节点、缺失 ID 和原始错误。每个候选的节点、前缀边、Meta 和 gap 独立复制，不共享可变证据。

候选保存 source/sink 输入序号和 root，避免同 ID 的槽位或外部入口上下文被覆盖。显式边界槽位冲突时不绑定该上下文；缺少槽位事实仍为未知，不推定冲突。gap 按原生 pair/root 引用关联，全局未分配 gap 留在完整查询结果。`AnnotatePath` 统一来源评分、状态及 sanitizer/gadget 匹配；来源缺失的弱证据不会被后续强证据掩盖。根节点单独命中不伪造路径。

`Candidates.Incomplete`、原生 pair/root 状态、gap、截断和执行错误需要同时检查。`found` / `no_path` 之外的查询状态不会因已有候选而标为完整。候选不包含模型裁决；单侧搜索不声称未知另一端已被规则证明。

## 批量源码匹配

```go
result := codematch.Execute(ctx, codematch.Request{
    Root: sourceRoot,
    Rules: []*rule.Rule{{Name: "example", Mode: rule.ModeNone, Sinks: []string{"dangerous_call"}, Languages: []string{"go"}}},
})
```

`Matches`、`Errors` 和 `ScannedFiles` 与输入规则逐项对应；`Diagnostics` 是共享扫描计量。读取 `Errors` 后仍应保留该规则已有的部分匹配，不能把截断解释为未发现。`IncompleteScanError.Issues` 同时保留原生问题代码、文件和受影响模式，不要求调用方解析显示消息。

传入冻结文件清单时设置 `Frozen: true`；即使清单为空也不会重新枚举源码目录。非空清单继续校验计划中的内容摘要。底层文件策略和匹配由现有 `pkg/textsearch` 唯一实现；文本与 CODE 图执行的结果映射统一由 `finding` 负责，MGSAST 的旧 regexscan 已删除。

## 图端点准备

`endpoint.Resolve` 和 `valueendpoint.ResolveSourceEndpoints` / `ResolveSinkEndpoints` 接受已有公共查询能力；`queryserv.Service` 直接满足这些接口。调用方在一次 `Session.WithService` 回调中依次解析端点、准备槽位并执行流查询；不得把借用的 Service 保存到回调之外。

`graphmatch.Prepare(ctx, service, request)` 组合上述能力，供 NODE call/taint 规则共用。`Scope`、`EndpointLimit` 与 `Discovery` 分别约束身份查询及值端点发现；缺省发现策略沿用规则深度。`Prepared` 保留 source、handler、前缀、显式槽位、原生身份诊断和外部目录证据。完整无匹配与不完整占位端点不同；`PreparationError` 保留失败前的部分结果及原始错误。一个 source 对应多个 handler 时，每个解释单独保留，不按 source ID 覆盖。

CF sink-only 使用 `endpoint.Discover`，按规则表达式枚举所有可用探索根，允许同名 API 的多个命中；双端和 source 身份解析继续使用 `endpoint.Resolve`。两者共用有界目录、过滤和快照检查，不按语言或 API 名称添加例外。枚举结果仍须执行流查询和模型复核，不能视为漏洞确认。显式 kind 过滤可以覆盖默认 callable 范围，包过滤同时约束实际节点。

准备结果包含 `snapshot_identity`；缺失身份时拒绝解析。值上下文失败保留原生请求、部分结果、截断及错误链，JSON 证据不序列化 error 对象。MGSAST 的计划失败与审计报告使用 `rule_preparation_incomplete` 保存该证据；即使部分候选仍可分析，也不能将剩余选择缺口当作完整无匹配。

已有 `queryserv.Session` 的调用方可以在一次租约中组合双端规则：

```go
var matched pathmatch.PairResult
err := session.WithService(ctx, func(service *queryserv.Service) error {
    prepared, err := graphmatch.Prepare(ctx, service, graphmatch.Request{Rule: currentRule})
    if err != nil {
        return err // PreparationError retains partial preparation evidence.
    }
    matched, err = pathmatch.QueryPair(ctx, service, pathmatch.PairRequest{
        Rule: currentRule, Sources: prepared.Sources, Sinks: prepared.Sinks,
        Options: toolscontract.FlowQueryOptions{MaxDepth: 16, Limit: 100},
    })
    return err
})
```

调用方同时读取 `err`、`matched.EndpointsIncomplete` 及原生流结果的 pair 状态、gap 和截断；不能用 `len(Paths)` 判断是否完整。单端规则改用 `QueryNeighborhood`，不构造缺失端点。需要完整规则执行时调用 `ruleengine.Scan`，已经持有读租约时可以直接调用 `graphmatch.Execute`。

身份受约束的候选可以进入后续路径验证，普通模糊建议不会自动变成规则端点。发现槽位只接受相应 `returns_to` / `arg_of` 事实和显式槽位标记；不从名称或源码顺序猜测。工作量丢失和深层发现截断返回 `IncompleteContextError`，保留原生结果及快照身份，不能当作完整空集合。直接槽位只依赖根节点的相邻边：当原生 BFS 已完整读取第一层、唯一边界为 `max_depth` 时，后续节点未展开不影响该直接槽位集合；其他预算原因、未知深度或未知原因继续失败。可选查询能力不可用时仍按调用方的 `KeepUnbound` 策略保留未绑定根节点。

MGSAST 的整个旧 `scanengine` 与 `graphprov` 已移除，调用方直接使用上述原生包。WebUI、Rule 与模型补证共用 CodeIndex 公共查询服务；HTTP 适配层只转换请求和展示字段，不创建另一套查询或遍历入口。模型复核、审计编排与报告继续由 MGSAST 管理。

## CODE 范围锚点

`codegraph.Prepare` 组合范围锚点、角色过滤和已有槽位发现；`Prepared.Occurrences` 与输入文本匹配位置一一对应，`Processed` 区分完整无图绑定与未处理。被规则过滤的绑定以 `ExcludedBindings` 保留，不能作为可分析候选；同 ID 的不同文本命中仍分别绑定。`codegraph.Execute` 使用同一快照，对每个文本 occurrence pair 独立查询，防止槽位约束互相污染；仅有一侧可绑定时使用原生单侧搜索。失败保留 `PreparationError`、部分绑定与原始值上下文，MGSAST 报告使用 `rule_code_preparation_incomplete` 保存这些证据。

`FlowExecution.SourceIndex` / `SinkIndex` 引用 `Prepared.Sources` / `Sinks`；其中 `MatchIndex` 再关联原始文本匹配，`BindingIndex` 关联该 occurrence 的绑定解释。内层 `Candidate` 的端点序号属于本次 flow 请求，单个 pair 为局部序号，未知一侧为 `-1`；不能把它直接当作全文 occurrence 序号。

`codeanchor.Resolve(ctx, service, request)` 接受当前读回调的 `queryserv.Service`。节点目录续页固定 `ExpectedSnapshotIdentity`；失败时保留既有页面和原始错误，拒绝接纳其他快照的页面。`MaxNodes` 限制目录读取，`MaxCandidates` 只限制实际有效候选，二者不能混用。`Resolution.Catalog` 与 `EligibleCandidates` 用于消费截断信息。

`codeanchor.Bind` 分离精确范围证据、可遍历 callable 和 TF carrier，不猜测参数槽或返回槽。没有图节点保留 `code_only`；目录不完整返回 `ErrIncompleteCatalog` 或原始后端错误，不能当作完整空结果。调用方需在同一读回调内继续查询流，跨升级重试必须重新解析锚点。

## 外部规则入口

### sink-only 的调用来源调查

CF sink-only 规则通过 `CompileNeighborhood` 打开 `StopAtEntrypoints`，复用公共入口解析器与反向遍历。查询在已识别入口停止，优先返回入口路径，并在剩余路径预算中保留未知来源、递归及预算边界。显式双端、source-only、TF 和通用 neighborhood 默认不使用该策略。独立调用路径与槽位身份不合并为同一个漏洞结论。

`entrypoint_discovery` 记录当前前沿识别到的节点数、分类节点数、入口类型计数和遍历截断；`coverage_unknown=true` 不代表所有入口均已发现。仅分类本次状态预算已接纳的前沿节点，不另行全图扫描；元数据读取不冒充路径边预算内的完整 I/O 计量。`effective_options.boundary_node_ids` 保存本次识别或显式指定的停止节点。路由、执行型契约、程序/模块启动、框架约定和 runtime 回调复用入口 Resolver 的权威规则；公开函数和消息发布者不因此自动成为执行入口。查询契约 v56 区分此前的默认语义，不要求重建未变化的 Parser/索引契约。

`entrypoint_unknown` 是来源未闭合的调查边界，不能推断安全或攻击者可控；循环及预算停止同时保留具体原因。无调用者的操作仍可生成局部记录；已完整执行的空路径查询不因未知来源自动变成执行失败。各规则的确认条件与审计覆盖条件继续独立适用。

### 显式外部 selector

`entrypoint.Resolve(ctx, service, request)` 接受同一读回调中的公共目录服务，批量读取 source、持久化入边及 handler，不复制路由提取或图遍历。`Limit` 同时限制一次 source 与关系目录读取（默认 1000，上限为公共目录上限）；达到限制保留实际结果与 `IncompleteResolutionError`，不把这一有界页面声明为完整覆盖。

精确外部身份在文本目录过滤后再次校验；配置键保留生态与键身份，路径使用 parser 的规范化。三次读取使用同一快照，跨快照结果不会进入关联。原始关系仍为 handler → contract，分析前缀为 contract → handler，并标记原生 `FlowDirectionReverse`；该方向仅属于查询 DTO，不写入数据库。错误对象携带原生部分结果，以便仍使用 Finding 列表的调用方保留来源。
