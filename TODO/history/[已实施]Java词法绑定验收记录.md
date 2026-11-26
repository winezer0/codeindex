# Java 词法绑定验收记录

日期：2026-10-23。Java J1–J5 专项实现及验收完成。扩大回归发现的 Kotlin 失败随后已修复，最终 indexer 整包通过，见 [修复验收记录]([已实施]Kotlin扩大回归修复验收记录.md)。六语言总方案和全工作区门禁仍未完成，总方案不增加 `[已实施]` 前缀。未开始 C#、Rust、PHP、C、C++ 的实施。

## 实现范围

- Java 根包组合 `declarations`、`framework`、`syntax`、`lexical`；`lexical.Build` 统一产生声明、名字空间、初始化和作用域事实，沿原 Prepare/codec/文件节点路径持久化。
- 接收者、字段、捕获、值流和调用按同一查询选择声明。删除文件级 `type_env.go` 和旧局部/参数 AST 选择器；继承、成员可访问性和重载适用性继续独立判断。
- resolver 按 value/type/method 查询，使用真实声明位置校验重载，静态导入身份来自 ImportBindingFact。未知区域保留不确定候选，不升级为确定内置或源码目标。
- 返回值流按原调用者和精确调用位置同步结构调用，修复同一行同名重载误选。arg_of 验证其最终参数节点所属方法，不能误把合法参数目标断言成方法节点。
- parser 契约 38、resolver 规则 40、Java extractor 33、词法格式 5。Java 快照先验证独立语义及剥离新词法元数据后的旧摘要，再更新摘要。

## 独立语义与生命周期

`vulndemo/others/builtin-binding/java/matrix.json`：10 份源码、52 个人工预期查询，默认测试执行，原红灯标签已移除。覆盖类别隔离、真实位置、初始化、循环、资源、lambda、局部类型、继承边界和模式流；codec 往返、复制隔离及重复构建确定性均通过。补充捕获发生在初始化之前/之后及冲突导入反例。

`lifecycle/` 七份跨文件源码：完整方法目标、块遮蔽恢复、静态导入、同名参数与方法、重载、内部类外层方法、继承、模式及不完整边界。Memory/SQLite 完整边 JSON 与文件快照一致；真实编辑/恢复、删除/恢复、重复 ResolveAll、Memory clone、SQLite reopen 均通过。未知区域比较完整候选身份并排除 SystemCatalog 证据。

## 测试证据

所有 Go 命令均先加载 `script/go-workspace-environment.ps1` 并调用 `Initialize-WorkspaceGoEnvironment`；固定 GOCACHE/gomod、CGO=1。除单列快速模式外均为完整模式，`-count=1`。

| 范围 | 结果 |
| --- | --- |
| `go test ./parser/languages/java/... -race -cover -count=1` | 全部通过；根包 91.1%、declarations 90.3%、framework 92.2%、lexical 93.8%、syntax 93.2%，逐包独立覆盖 |
| `go test ./parser/pipeline ./codeindex/analysiscontract ./codeindex/resolver/... -race -cover -count=1`（与 Java 同轮执行） | 全部通过；pipeline 80.5%、analysiscontract 95.8%；calltarget/dataflow 随新增回归单独重跑如下 |
| `go test ./codeindex/resolver/calltarget ./codeindex/resolver/dataflow -race -cover -count=1` | 通过；calltarget 80.2%、dataflow 80.6%，无合并平均 |
| `go test ./parser/modelutils/lexical -race -cover -count=1` | 通过，97.7% |
| `go test ./parser/basetypes -race -cover -count=1` | 通过；附加审计的整包覆盖率 69.3%，不计为 80% 门禁成功；本批新增图元数据键为常量，未据此声称整个 basetypes 达标 |
| `go vet` Java 全部子包、pipeline、analysiscontract、resolver 全部子包、indexer | 通过 |
| indexer `-run 'Java($\|[^S])' -json -count=1` | 包耗时 10.291 秒，45 个测试/子测试通过，0 失败、0 跳过 |
| 结构整理后 `go test ./parser/pipeline ./codeindex/indexer -run 'Java($\|[^S])' -race -count=1` | 全部通过，pipeline 1.168 秒、indexer 27.750 秒 |
| Java 双存储生命周期 `-race -json` | Memory 2.55 秒、SQLite 6.21 秒、父测试 10.54 秒，包耗时 12.046 秒；0 失败/跳过 |
| Java 双存储生命周期 `-short -json` | Memory 0.82 秒、SQLite 1.17 秒、父测试 2.50 秒，包耗时 2.913 秒；0 失败/跳过 |

双存储测试属于必要确定性门禁，即使 race 下超过 10 秒仍保留在快速模式；未以时长为由跳过。

## 结构及旧入口检查

Java 根包 18 个生产文件，declarations 8、framework 7、lexical 4、syntax 5；单文件最大 393 行。AST 审核函数参数不超过 5 个、控制嵌套不超过 3 层；最大函数 90 行。新增函数带英文注释，README 使用中文。

根包单向依赖职责子包，lexical 不依赖 Java 根包、resolver 或存储。测试与 vet 完成依赖无环检查。calltarget 维持 20 个生产文件，本批未继续增加生产文件；既有大文件未以机械拆分方式扩散职责。Temporal 保留根调用适配，已消费统一接收者事实。

旧声明选择器及 type_env 生产入口已删除；精确成员/继承图查询保留其独立职责。测试用的值传播映射不再充当声明选择权威。

## 边界和扩大回归

record/switch 模式、循环或三元表达式中的模式流当前输出不完整快照和诊断，查询保持 unknown；本批不表示完整 JLS 或 javac 语义支持。隐式 record 字段保留未知声明坐标，不伪造源码名字位置。

扩大执行 `go test ./codeindex/indexer -count=1 -timeout=20m`：267.827 秒后失败。报告涉及 Kotlin：`TestBuiltinBindingSurvivesIncremental/kotlin-member`、`TestOtherLanguagesCrossFileTruth/kotlin_import_alias_selects_exact_function`、`TestKotlinReceiverJoinPersistsThroughIndexing`、`TestReceiverFlowBackendAndSemanticParity/kotlin`。未修改这些断言或将其跳过，也未把该轮计为成功；失败根因尚未在本轮确认。Java 专项另行执行通过，不能替代该整包失败。

以上保留首次扩大回归的失败证据；后续 Kotlin 修复及最终整包回归已通过，904 项测试/子测试通过、0 失败、1 项既有 Go 环境开关测试跳过，292.752 秒。六语言最终工作区门禁仍按总方案在六批完成后执行。

原因与修复见 [失败原因分析](Kotlin扩大回归失败原因分析.md) 和 [修复验收记录]([已实施]Kotlin扩大回归修复验收记录.md)：grammar 缺失自动分号导致空事实，以及权威导入被词法阻断，两条链路均已修复。后续 resolver 规则升级至 41，本页 Java 批次版本 40 保留其当时状态。
