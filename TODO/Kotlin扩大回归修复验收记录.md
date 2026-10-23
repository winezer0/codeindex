# Kotlin 扩大回归修复验收记录

日期：2026-10-23。两条失败链路已修复，最终代码状态的 indexer 完整包通过：904 项测试及子测试通过，0 失败，1 项既有环境开关测试跳过，耗时 292.752 秒。本文不表示六语言总方案或全工作区验收完成。

## 修复内容

1. `kotlin-member/Caller.kt` 与 `receiver-flow/kotlin/Flow.kt` 的类成员结束处增加换行，避免当前 grammar 的 `MISSING _automatic_semicolon`。不放宽 producer 对错误 AST 的保守处理。新增真实 grammar 门禁，要求两个共享 fixture 无语法错误、词法快照完整且绑定非空。
2. Kotlin 的 `bound/import` 复用既有 `importedSymbolForEdge` 选择权威 ImportBinding，不再要求调用边重复存储 import_path。缺失、冲突、ambiguous、局部遮蔽、unknown 和跨 scope 均保持保守行为；同名导入即使出现在后面，也不能覆盖冲突。
3. 导入候选校验 imported name、target unit 与调用者 scope，排除其他包中的同名函数。解析别名前保存 import_local_name，重复解析使用原本地绑定身份，避免目标改名后再次被词法检查撤销。
4. `vulndemo/others/builtin-binding/kotlin-import` 保存独立跨文件 fixture；Memory/SQLite 测试比较完整目标 ID，覆盖初次解析、重复 ResolveAll 和调用文件重索引。grammar fixture 增加三行后，仅同步 receiver-flow 测试中的行号，目标身份、冲突边界及图路径断言不变。

生产修改仍在 calltarget 既有词法和别名职责文件中，没有新增生产文件、包或反向依赖。resolver 规则 40→41，旧判决缓存需重建；parser 契约 38、Java extractor 33、Kotlin extractor 19 和词法格式 5 均不变。增加版本 40 索引拒绝测试，没有数据库迁移。

## 验证

所有 Go 命令先加载固定 Go 环境；GOCACHE/gomod 固定、CGO=1，除明确标注外均为完整模式、`-count=1`。

| 范围 | 实际结果 |
| --- | --- |
| 原四组失败定向复测 | 通过，1.586 秒 |
| Kotlin 全部子包 race/cover | 通过；根包 90.2%、declarations 95.0%、lexical 94.2%、syntax 100.0% |
| Java 全部子包 race/cover | 通过；根包 91.1%、declarations 90.3%、framework 92.2%、lexical 93.8%、syntax 93.2% |
| pipeline 及 resolver 全部子包 race/cover | 除新增测试初轮断言问题外通过；calltarget 修正后单独重跑通过，80.3%；pipeline 80.5%、dataflow 80.6% |
| analysiscontract race/cover | 通过，95.8%；包含拒绝旧 resolver 规则测试 |
| 新增别名双存储 `-race -json` | Memory 0.28 秒、SQLite 0.53 秒，父测试 0.81 秒，包 2.336 秒；0 失败、0 跳过 |
| 原失败组、别名持久化、Java 生命周期集中 `-race` | 全部通过，包 25.385 秒 |
| 相关索引测试快速模式 JSON | 包 4.372 秒，通过；已有跨语言完整 truth 测试按既定规则跳过，其他核心修复测试保留执行 |
| 修改后的 indexer 首次完整包 JSON | 通过，287.440 秒；随后补充冲突检查，最终状态再执行完整包确认 |
| 最终状态 `go test ./codeindex/indexer -json -count=1 -timeout=20m` | 通过，292.752 秒；904 项测试/子测试通过，0 失败，1 项跳过 |
| vet：Kotlin、Java、resolver 全部子包、analysiscontract、indexer | 通过 |
| parser/codeindex/vulndemo `git diff --check` | 通过 |

新双存储测试是必要的目标身份门禁，在快速模式保留。没有新增 skip 或改为弱断言；完整跨语言 truth 已在非 short 模式的定向 race 回归执行。

完整包唯一跳过项为既有 `TestIndexFile_IncrementalEnrichment_Go`：未设置 `CODEINDEX_RUN_GO_TYPE_TESTS=1`。该 Go 类型分析开关测试不计为通过；此次 Kotlin 修复相关测试均实际执行。

结构检查：calltarget 仍为 20 个生产文件，新增逻辑所在文件分别为 125、122、199、383 行，未新增生产包。相关依赖经完整测试与 vet 编译验证无环。

初轮新增 `unknown` 单测错误地要求候选不可见；共享契约允许保留不确定候选，确定性解析由词法阻断拒绝。现断言同时验证“候选可保留”和“不能确认”，未放宽生产规则。该失败轮不计为通过，修正后 calltarget 完整 race 门禁通过。

## 验收边界

不完整 Kotlin AST 仍输出 unknown；没有通过忽略全部语法错误或猜测接收者恢复绿灯。此次解决扩大回归的两条具体链路，没有升级 Kotlin grammar、宣称完整编译器语义，或启动 C# 等后续语言实施。

basetypes 先前附加审计的 69.3% 整包覆盖率未在此轮修改，也不报告为已达 80%。全工作区脚本未执行；六批总方案的最终工作区门禁保持原安排。
