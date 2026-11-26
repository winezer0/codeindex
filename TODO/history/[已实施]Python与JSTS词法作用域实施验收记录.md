# Python 与 JS/TS 词法作用域实施验收记录

复查收口：本记录保存上一轮历史证据。后续发现的四类语义缺口已修复并重新通过完整工作区，当前契约及最终结果见 [修复验收记录]([已实施]Python与JSTS词法缺陷修复验收记录.md) 和 [已实施修复方案]([已实施]Python与JSTS词法缺陷修复方案.md)。

日期：2026-10-23。状态：Python、JavaScript、TypeScript 实施及最终工作区验收全部通过。

## 范围与基线

按用户要求将 Python、JavaScript、TypeScript 合为一个实施批次，三种适配器和 resolver 接通后才开始执行测试。保留此前未提交的 Go、Kotlin、内置符号修复与测试。

基线：root `3c386e37433fe00689ebe6e9e1766391e69a57b3`；parser `6ae2b8c6d809eb4cfd2724e73c647da8fc9f0755`；codeindex `8a2776d57686ce0ba20b474bdc2e0b847928996d`；vulndemo `b86a30eacf46d55f411dcc4dca077ba8b24f0863`。mgsast 保留外部文档提交 `bb6ab5f96d656fec1788b59a5f977d8463b11064`，内部代码无本批修改。本批不执行提交。

## 实施结果

| 层次 | 实施内容 |
| --- | --- |
| 共享契约 | lexical 格式 2：查找父链、名字重定向、求值区域、状态事件、延迟/动态范围、捕获写入；不可变 JSON 继续复用文件节点持久化 |
| Python | 整块名字分类、global/nonlocal、类体跳过、参数/默认值、赋值/删除/异常清理、模式捕获、推导式/首个 iterable/walrus、条件汇合、动态名字空间降级 |
| JS/TS | 同一适配器处理绑定模式、参数与函数体环境、TDZ、var/函数提升、同名声明、循环写入、类/闭包、strict/module/sloppy、eval/with；TS 纯类型声明不占用运行时名字 |
| 消费入口 | 裸调用、导入可见性、声明选择、JS 类型环境、TS 接收者类型与 Python 局部类型选择统一查询；专属值流和写入分析保留 |
| Resolver | 四语言文件事实加载，Go 独有同包聚合；弱预绑定纠正、强 LSP 保护；候选缓存含调用位置，后续导入/接收者/跨仓库回退遵守词法判定 |

版本：ParserContractRevision=34，ResolverRuleRevision=36；Go=57，Python=48，JavaScript=12，TypeScript=99。ImportSemanticsRevision=7：CommonJS 导入事实现在必须先通过 require 名字绑定检查；导入身份格式保持不变。

## 回归矩阵

复用 fixture：`vulndemo/others/builtin-binding/python-lexical`、`javascript-lexical`、`typescript-lexical`；原有 Go 和跨语言矩阵继续执行。源码中的 `lexical:` 标记提供独立状态预期。

| 边界 | 断言与结果 |
| --- | --- |
| 源码/内置/局部占用 | 对照完整目标 ID、Origin、ResolutionState、词法证据、候选和排除诊断；允许内置与禁止内置分开断言 |
| 共享查询 | 父链、重定向、循环/非法事实、区域、事件、深复制与缺失事实保持确定错误或 unknown |
| Memory/SQLite | 两种后端逐条比较完整持久化调用边 JSON，重复 ResolveAll 不漂移 |
| 真实编辑 | 修改→恢复→再修改；声明移动、global/nonlocal、let/var、绑定删除恢复均逐阶段与新建全量索引比较 |
| 存储生命周期 | Memory 真正 CloneContext；SQLite 真正 Close/Open；文件删除清空旧边，恢复后重现原图 |
| 导入声明修改 | 继续使用既有 binding_mutation 测试，在调用文件不变时编辑被导入声明并检查增量与全量一致 |
| 短模式 | 核心语义、双存储、编辑及生命周期测试保留执行，不因耗时跳过 |

## 验收中修复的问题

1. 相同起止位置的文件/函数范围需要按语法深度排序，否则默认参数会选错槽位。
2. JS require 查询原先误把任意 `identifier(string)` 当作 require；现在先校验函数名。
3. Python 模块调用与默认表达式需要文件/外层归属；路由装饰器只清除已证实的最外层注册调用。
4. 条件分支与推导式零次迭代不能证明赋值；闭包捕获写入不能按定义行序覆盖直接状态。
5. JS/TS var 与函数提升、参数 var 重声明和 for-in/of 对已有名字的写入统一处理。
6. 跨仓库回退原先会清除先前的策略诊断计数，使第二次 ResolveAll 的 JSON 改变；现在保留已有词法裁决。
7. TypeScript 类型导入不再冒充运行时全局名字；JavaScript 局部 require 不再生成 CommonJS 导入事实。async/generator 直接调用仍保留延迟执行的不确定性。Python 捕获变量上的显式类型注解保留为独立声明证据。

旧断言调整有明确语义依据：Python 延迟读取重复模块导入保持 unknown，不能按函数定义位置选择 first/second 导入；JS/TS 声明前 TDZ 不再确认同名源码调用。没有放宽完整 JSON、候选或目标身份比较。

四个 pipeline 摘要已更新。新增 `TestLexicalSnapshotContractMigration` 证明：Go 仅将快照 version 从 1 改为 2，Python/JS/TS 仅增加 lexical_snapshot 元数据；去除这一差异可精确复现旧摘要，其他节点和边未改变。

## 测试证据

固定环境由 `script/go-workspace-environment.ps1` 初始化：CGO=1，MinGW 位于 PATH；GOCACHE=`mgcodesec/gobuild`，GOMODCACHE=`mgcodesec/gomod`，GOWORK=`mgcodesec/go.work`。

| 门禁 | 当前结果 |
| --- | --- |
| 相关 parser 完整测试与覆盖率 | 完整相关测试和 race 已通过；共享查询 94.7761%，Go lexical 95.4839%，Python lexical 93.6508%，JSTS 95.3608%；Go 90.0377%，Python 90.0442%，JS 90.1045%，TS 90.0719%，pipeline 80.5430% |
| calltarget/crossrepo/indexer/analysiscontract/双存储完整 race 与合并覆盖率 | 全部通过，indexer 816.237 秒；整包合并覆盖率见下文 |
| 短模式 JSON | 固定代码后的最终 race 重跑完成：284 个测试/子测试通过，0 跳过；indexer 核心组合 100.528 秒 |
| 四模块完整工作区 | 通过，退出码 0；npm ci/build、编译回归、架构门禁、完整测试、vet、12 项语言覆盖率全部通过；总耗时 1317.58 秒 |

完整工作区命令：`rtk proxy powershell -NoProfile -File script/go-test-workspace.ps1 -CountOne`。最终日志位于当前用户临时目录：`mgcodesec-python-jsts-accepted.log`、`mgcodesec-last-accepted.log`、`mgcodesec-language-final.log`、`mgcodesec-lexical-indexer-final.log`、`mgcodesec-lexical-short-accepted.json`。

最终工作区输出 `WORKSPACE_TEST_RESULT=PASS`。完整非 short 测试使用 `-timeout 30m -p 2 -count=1 ./...`，四模块共 411 个测试包通过，无失败包；各模块均通过 vet。下表耗时包含对应模块的测试与 vet：

| 模块 | 通过测试包 | 耗时（秒） |
| --- | --- | --- |
| parser | 90 | 131.13 |
| semantic | 25 | 39.14 |
| codeindex | 109 | 331.70 |
| mgsast | 187 | 292.89 |

编译回归耗时 423.84 秒，四模块全部通过；统一查询架构静态检查通过。完整测试日志目录为 `%TEMP%/mgcodesec-86e6419810d841378fb0150c5bcf0d69`，编译日志目录为 `%TEMP%/mgcodesec-2310e459bbf74d5a8c9f8adf0c345d45`。

最终覆盖率门禁依据实际语句数比较，避免将低于 90% 的值四舍五入为通过：

| 语言包 | 已覆盖/全部语句 | 覆盖率 |
| --- | --- | --- |
| C | 856/950 | 90.10526316% |
| C++ | 1712/1898 | 90.20021075% |
| C# | 1990/2204 | 90.29038113% |
| Go | 4302/4778 | 90.03767267% |
| Java | 2602/2888 | 90.09695291% |
| JavaScript | 1639/1819 | 90.10445300% |
| JavaScript/routing | 354/393 | 90.07633588% |
| Kotlin | 2116/2346 | 90.19607843% |
| PHP | 2273/2524 | 90.05546751% |
| Python | 2650/2943 | 90.04417261% |
| Rust | 1637/1815 | 90.19283747% |
| TypeScript | 3384/3757 | 90.07186585% |

覆盖率 profile 为 `%TEMP%/mgcodesec-coverage-6717183052424242ac06445ed04e44e6.out`；覆盖率与诊断脚本自身契约测试也全部通过。

此前完整轮次发现并修复：JSTS 字段/方法重名导致编译失败、Python 捕获字段显式注解丢失、延迟保存 prequery 借用结果导致 require 捕获失效。require 延迟记录现在只按值保存所需捕获，遵守查询池生命周期。此前 indexer race 使用 Go 默认 10 分钟上限超时，未报告断言失败；最终改为仓库规定的 30 分钟上限。失败轮次日志保留在 `mgcodesec-python-jsts-full*.log` 和 `mgcodesec-lexical-indexer-race.log`，通过结论只采用最终重跑。

calltarget 覆盖率使用 `-coverpkg github.com/winezer0/codeindex/resolver/calltarget`，合并完整 calltarget 单测、crossrepo、indexer、analysiscontract 及双存储测试；统计全部生产语句，不以新增文件覆盖率代替整包指标。独立 calltarget 单测为 71.0623%，完整组合覆盖为 84.3799%（3225/3822）；两种口径分别保留。命令包含 `-timeout 30m -race -p 2 -count=1`，profile 为 `mgcodesec-calltarget-final.cover`。

短模式 JSON 中的真实双存储修改与生命周期父测试超过 10 秒，按项目规范评估后保留执行：它们验证增量/全量、重复解析和持久化一致性，属于必要正确性门禁。未给这些核心测试添加 short 跳过条件。完整仓库的大型 fixture 与外部环境测试仍沿用各自既有策略。

## 结构与边界

新增能力放入 `python/lexical`；JS/TS 复用已有 `langutils/jsts`。共享查询 5 个生产文件，Python lexical 5 个，JSTS 6 个；均无新增超限文件。Python/TS/Go 根包的历史文件数量债务保持独立记录。旧 Python 导入遮蔽/声明选择入口及 TS 通用范围类型查找入口已删除，无生产调用残留。

保留的类型/值流遍历用于专属值、写入及闭包调用证据，不再独立决定一般名字占用。TypeScript 普通 require 表达式没有既有 ImportBindingFact 时作为值绑定保守处理；不新增第二套导入身份。sloppy block function、动态 exec/eval/with、运行时名字空间修改、版本相关注解和未知闭包执行时间继续输出 unknown，不能据此宣称运行时目标已确认。
