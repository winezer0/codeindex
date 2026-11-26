# Kotlin 词法绑定验收记录

日期：2026-10-24。状态：Kotlin 相关回归及六语言最终四 module 完整工作区验收均已通过。

最终收口：`script/go-test-workspace.ps1 -CountOne` 完整模式通过，退出码 0，`WORKSPACE_TEST_RESULT=PASS`，总耗时 1401.50s；四 module 全量测试、vet 及语言覆盖率门禁通过。Kotlin 根包覆盖率 1880/2085（90.16786571%）。扩展回归独立验证三个 Gradle 脚本调用的 file owner、位置、参数个数和 unknown 目标；同文件私有函数继续要求精确源码身份，通过有效分类接口读取解析状态。下文保留早期中止和逐批实施的历史，不影响本次最终结论。

## 实施范围

- 共享格式 4：有序可见性、重载声明位置集合、真实隐式名字；查询以 `BoundaryKind` 区分动态名字环境，保持语言无关。
- Kotlin AST → 文件快照 → 共享查询 → parser 消费者 → 持久化 → resolver 已接通。覆盖普通文件和脚本、默认参数、局部函数、解构、循环、catch、when、主次构造、getter/setter、匿名对象、泛型及别名。
- 构造、receiver、字段、分支赋值和闭包捕获统一按声明身份选择。类型与值流汇合保留各自职责，移除旧局部/控制作用域选择与硬编码内置捕获过滤。
- 不确定继承、扩展及上下文 lambda receiver 设置查询边界；局部函数/参数在 receiver 之前，包与导入在之后。lambda 投影保留真实声明位置，不创建虚假源码身份。
- Kotlin 同包聚合跨目录，按语言、分析 scope 与包名隔离，按固定文件顺序构建。重载候选匹配真实文件及声明位置；星号导入不能抢占同包声明。
- 无效弱源码目标被排除后，恢复裸调用身份，避免残留包限定信息阻止内置目录回退。
- 文件级初始化保留 calls；文件不在现有 instantiates 起点契约内，因此不为其创建 instantiates 边。
- Kotlin 根包由 24 降到 20 个生产文件；声明与语法职责分别归属 `kotlin/declarations`、`kotlin/syntax`，均有独立单测。

## 当前证据

完整相关测试和 race 均已通过，未使用 `-short`。固定缓存采用仓库 `gobuild`、`gomod`，CGO 开启。

| 包 | 命中/总语句 | 精确覆盖率 |
| --- | --- | --- |
| Kotlin 根包 | 1880/2085 | 90.16786570743405% |
| Kotlin declarations | 115/121 | 95.04132231404958% |
| Kotlin lexical | 294/312 | 94.23076923076923% |
| Kotlin syntax | 36/36 | 100% |
| 共享 lexical | 297/304 | 97.69736842105263% |
| pipeline | 356/442 | 80.54298642533936% |
| 独立 calltarget | 3105/3875 | 80.12903225806451% |

对应临时文件：`mgcodesec-kotlin-parser-final5.cover`、`mgcodesec-kotlin-calltarget2.cover`。根包 20 个生产文件、单文件最多 368 行；declarations/lexical/syntax 分别为 4/7/1 个生产文件。最终 parser 相关 race 含 pipeline 包，全部通过。

复用 review 生命周期入口，fixture 位于 `vulndemo/others/builtin-binding/kotlin-lexical-review`。独立源码标记验证状态，完整边 JSON 比较 Memory/SQLite、真实修改与恢复、删除与恢复、重复 ResolveAll、内存 clone、SQLite reopen。最终 race 测试总耗时 8.507 秒，5 个测试及子测试通过、无跳过；日志为 `mgcodesec-kotlin-review-final.json`。另有跨目录同包重载的双存储 race 回归，按独立声明行和参数个数断言源码目标，3 个测试及子测试通过，耗时 2.694 秒，日志为 `mgcodesec-kotlin-package-race.json`。这些确定性核心语义测试保留在快速模式。

`parser`、`codeindex`、`vulndemo` 的 `git diff --check` 通过。首次全量运行在 pipeline 的旧摘要预期失败（572.30 秒），不能作为通过证据。独立契约回归验证四种已有语言只改变词法元数据；Kotlin 额外明确断言调用/arg_of 同步成为 builtin function，保留真实绑定位置与状态。更新预期后 pipeline 完整 race 通过。完整工作区门禁 `script/go-test-workspace.ps1 -CountOne` 已重启，当前日志 `mgcodesec-kotlin-workspace2.log`；parser 完整测试及 vet 通过（137.30 秒），其余最终结果尚未收集。

## 边界与后续

本地无 Kotlin 编译器。语义预期依据官方规范和当前实际 grammar；解析成功不代表编译语义有效。无足够类型或依赖证据的隐式 receiver 保持未知，词法占用不替代重载适用性判断。语法恢复与缺失导入事实保持不完整快照，不能回退到旧 AST 作用域选择。

按用户最新要求停止第二次完整工作区运行，已确认没有遗留 Go 测试进程。该次运行不作为完整通过证据。后续采用关键 bug 最小复现、相邻反例、相关包、语言批次双存储回归的顺序；每次修改先运行命中的测试，不默认启用 race 和覆盖率统计。批次稳定后集中检查 race 与覆盖率，全部语言推进完成后再运行完整工作区门禁。

本轮按新顺序实际执行，均使用 `-count=1`，未使用 `-short`、race 或覆盖率参数，全部通过：

- 关键边界及快照契约：lexical 0.194 秒、Kotlin 根包 0.433 秒、pipeline 0.402 秒。覆盖 receiver 边界、混合声明顺序、初始化状态、对象成员隔离、类型环境、文件初始化调用、闭包捕获及构造调用身份。
- 双存储回归：`TestKotlinPackageOverloadPersistence`、`TestLexicalReviewPersistence`、`TestLexicalReviewLifecycle`，indexer 包 17.084 秒，包含四种已有语言及 Kotlin 的持久化、增量与生命周期验证。
- 独立 calltarget 整包：0.487 秒。
- 扩大至相关包：Kotlin 根包 6.981 秒、declarations 0.222 秒、lexical 0.155 秒、syntax 0.211 秒、共享 lexical 0.222 秒、pipeline 3.892 秒。

上述时间为早期分批验证的 Go 包执行时间，不包含工具启动与编译等待。当时全量验收尚待六语言完成；现已完成六批及最终完整工作区门禁，总方案已按规范增加 `[已实施]` 前缀，最终证据见本文顶部。未提交代码。
