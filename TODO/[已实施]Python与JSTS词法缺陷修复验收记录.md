# Python 与 JS/TS 词法缺陷修复验收记录

日期：2026-10-23。状态：全部修复及验收完成，相关方案已归档，未提交。最终完整工作区退出码 0，WORKSPACE_TEST_RESULT=PASS，用时 1214.47 秒，四模块共 411 个测试包通过。

归档方案：[本轮修复方案]([已实施]Python与JSTS词法缺陷修复方案.md)、[词法作用域完善方案]([已实施]词法作用域与内置符号遮蔽完善方案.md)。

## 1. 范围与版本

修复《Python与JSTS词法作用域实施复查记录》的四类缺陷和原七个失败复现，并扩展其共同根因。保留此前未提交的 Go、Kotlin、Python、JS/TS 修改。此前 1317.58 秒工作区通过属于上一轮历史结果，不作为本轮验收。

| 契约 | 本轮最终值 |
| --- | --- |
| LexicalVersion | 3 |
| ParserContractRevision | 35 |
| ResolverRuleRevision | 37 |
| ImportSemanticsRevision | 8 |
| Go / Python extractor | 58 / 49 |
| JavaScript / TypeScript extractor | 13 / 100 |
| Kotlin extractor | 17，保留既有值 |

NameWrites 改变快照格式，所有生产者和持久化摘要同步更新；CommonJS require 的可见性改变真实导入事实集合，因此递增导入语义版本。使用现有文件节点不可变 JSON，不增加数据库列、不提供旧格式兼容或迁移。

## 2. 实施结果

| 缺陷 | 权威实现与结果 |
| --- | --- |
| 外部名字写入被忽略 | basetypes 增加独立写入事实；modelutils/lexical 统一校验、复制、编码和查询。仅在普通查找即将返回 absent 时，将适用写入降为 unknown；不伪造声明，不覆盖真实 TDZ 或局部槽位 |
| 方法计算名进入参数环境 | JSTS 在外层遍历方法名，将参数范围起点收窄至参数列表；默认值及函数体保留自己的环境。共享 CallableOwnsEvaluation 同时约束调用边归属 |
| 实例字段误作立即执行 | JSTS 分别处理计算名、延迟实例初始值、立即静态初始值及独立静态块。类自名计算阶段保持 TDZ，初始化阶段使用已初始化的内部稳定绑定 |
| Python 属性名误作使用 | lexical/name_roles 区分真实名字、属性/关键字标签、导入路径以及嵌套定义与推导式的外层求值。复用现有绑定分类，不关闭非法 directive 检查 |

同时修复端到端测试暴露的消费链遗漏：JS/TS 查询捕获计算方法定义；JS 参数默认调用归属正确；TS 无 callable 父节点的顶层调用归属文件；后置 language builtin pass 尊重非 absent 的词法证据，避免将无源码绑定的 unknown 再次提升为内置。

明确且未被遮蔽的 globalThis 属性写入支持静态名字与动态通配。脚本 var/function 与全局对象存在别名关系，复用 bindingWrite 更新真实槽位；模块和 let/const 等词法绑定保持独立。普通 obj 成员不污染裸名字。跨类阶段写入采用保守激活位置，避免物理源码顺序冒充执行顺序。

## 3. 正式回归与独立预期

- JSTS：51 个语义场景在 JS、JSX、TS、TSX 四个 grammar 入口成对执行。包括普通/复合/逻辑/更新/解构/循环写入、写入前及 RHS、延迟写入、globalThis 属性和脚本绑定、computed getter/setter/async/generator/static、默认参数 TDZ、实例/静态字段、类自名和静态块隔离。
- Python：global/nonlocal 正反例覆盖属性、关键字标签、模式关键字、字符串、导入、嵌套函数体与参数、真实读取/赋值/删除、默认值、基类、装饰器、推导式 iterable 和 walrus。
- 共享事实：非法范围/名字/位置、通配与延迟、激活位置、局部屏蔽、深复制和 codec 往返。
- CommonJS：全局 require / globalThis.require 写入阻止错误导入事实；写入前的调用仍保留事实。
- 后置 catalog：absent 可继续解析；bound、uninitialized、unknown 必须阻断弱内置回退。

完整 fixture 位于 vulndemo/others/builtin-binding 的三种 `*-lexical-review` 目录；查询使用内联孤立数据，未复制完整 fixture。独立 `lexical:` 标记驱动真实调用边断言，不由实际输出反推预期。

TestLexicalReviewPersistence 比较相同路径下 Memory/SQLite 的完整持久化调用边 JSON；逐项真实修改并恢复全局写入、计算名与默认参数、实例/静态字段、Python 属性与绑定，比较增量、重新 ResolveAll 及新建全量图。随后实际删除文件并恢复。TestLexicalReviewLifecycle 执行 Memory clone 和 SQLite close/reopen，再次 ResolveAll 并比较完整 JSON 与持久化文件事实。

## 4. 相关 parser race 与精确覆盖率

先在 parser 模块加载固定测试环境，再执行：

```powershell
rtk proxy powershell -NoProfile -Command '. ../script/go-workspace-environment.ps1; Initialize-WorkspaceGoEnvironment -WorkspaceRoot ''C:\ISEC\Deving\mgcodesec''; go test -timeout 30m -race -p 2 ./modelutils/lexical ./languages/golang/lexical ./languages/langutils/jsts ./languages/python/lexical ./languages/golang ./languages/python ./languages/javascript ./languages/typescript ./langmeta/system ./languages ./pipeline -count=1 -coverprofile $env:TEMP/mgcodesec-repair-final.cover'
```

固定 GOCACHE=gobuild、GOMODCACHE=gomod、根 go.work、CGO=1 和 MinGW PATH；每个进程独立初始化。

| 包 | 命中 / 总语句 | 精确覆盖率 |
| --- | --- | --- |
| modelutils/lexical | 281 / 296 | 94.93243243% |
| golang/lexical | 148 / 155 | 95.48387097% |
| langutils/jsts | 472 / 493 | 95.74036511% |
| python/lexical | 396 / 420 | 94.28571429% |
| golang | 4302 / 4778 | 90.03767267% |
| python | 2650 / 2943 | 90.04417261% |
| javascript | 1643 / 1823 | 90.12616566% |
| typescript | 3389 / 3762 | 90.08506114% |
| langmeta/system | 151 / 171 | 88.30409357% |
| pipeline | 356 / 442 | 80.54298643% |

语言及共享语言适配器按精确整数比例达到 90%；通用契约包达到 80%。languages 包无生产语句。calltarget 本轮未改生产逻辑；上一轮独立单测 71.0623% 与组合 84.3799% 仍为历史不同口径，不能冒充本轮新增独立覆盖。

## 5. CodeIndex race、短模式与最终工作区

CodeIndex 模块加载相同环境后完整执行：

```powershell
go test -timeout 30m -race -p 2 ./resolver/calltarget ./resolver/crossrepo ./resolver/passes ./resolver/pipeline ./indexer ./analysiscontract ./graph/graph_memory ./graph/graph_sqlite -count=1
go test -timeout 30m -race -short -json -p 2 ./indexer -run 'TestLexicalReview|TestDynamicLexical|TestGoLexical' -count=1
```

以上 Go 命令均经 rtk proxy powershell 在初始化环境中运行。短模式最终运行 111.075 秒，79 项测试/子测试通过，0 失败、0 跳过。新的持久化测试用时 16.61 秒，但承担核心语义、双存储、增量一致性门禁，故保留在短模式；生命周期测试用时 2.65 秒，也属于必要正确性验证。

去重前的 CodeIndex 相关完整 race 退出码 0，七个包全部通过（indexer 706.387 秒）。最终运行额外纳入 resolver/pipeline，共八个包全部通过，退出码 0，没有使用 short：calltarget 3.870 秒、crossrepo 1.533 秒、passes 1.812 秒、pipeline 1.207 秒、indexer 688.946 秒、analysiscontract 1.271 秒、graph_memory 1.440 秒、graph_sqlite 38.426 秒。

完整工作区在最终生产修复完成后重新启动：

```powershell
rtk proxy powershell -NoProfile -File script/go-test-workspace.ps1 -CountOne
```

最终结果：退出码 0，WORKSPACE_TEST_RESULT=PASS，用时 1214.47 秒。前端 npm ci/build、四模块编译、完整非 short 测试及 vet、架构检查、覆盖率/诊断脚本契约、12 项语言覆盖门禁（包含 JavaScript routing 子包）全部通过。独立覆盖门禁也通过，日志为 `mgcodesec-repair-language-coverage.log`。

| 模块 | 通过的测试包 | 测试及 vet 阶段用时 |
| --- | --- | --- |
| parser | 90 | 125.98 秒 |
| semantic | 25 | 37.79 秒 |
| codeindex | 109 | 320.55 秒 |
| mgsast | 187 | 270.03 秒 |
| 合计 | 411 | 工作区总时长另含前端、编译及专项门禁 |

模块日志目录：`C:\Users\windows\AppData\Local\Temp\mgcodesec-bc119ab1c56248688beb5baf6ef87f3d`。编译日志目录：`C:\Users\windows\AppData\Local\Temp\mgcodesec-9d6b2204f1454bd4888fac6340c0041e`。包级结果未发现失败；短模式核心门禁的零跳过结论来自独立 JSON，不将该结论扩展到全部环境相关测试。

## 6. 失败过程与预期校正

1. 最初的独立图谱断言发现 JS unknown 被后置 builtin pass 再次解析；修复共享 catalog 入口，不削弱图谱断言。
2. TS 顶层调用、JS/TS 计算名调用及方法默认值调用缺失；修复查询捕获及归属，而不是删除独立标记。
3. Python pattern keyword 的 grammar 没有预期 key 字段；按实际首个 named child 识别标签，真实 value 读取继续校验。
4. 命名类表达式内部 self 是不可变绑定，旧测试的 unknown 改为 bound/type；外部可变类声明槽位规则不变，计算名阶段 TDZ 仍有独立回归。
5. pipeline 摘要仅在独立事实与调用图断言通过后更新；Go 仅 wire 版本变化，保留归一化旧快照断言。
6. globalThis 与脚本 var/function 的别名边界在最终验收前补齐；中断此前未完成的工作区/CodeIndex race，基于最终生产代码重新启动，未将中断运行计为通过。
7. 一次覆盖率命令因 PowerShell 将 `-coverprofile=$env:TEMP/...` 作为字面路径而未启动测试；改为独立参数后重跑。该命令错误不作为测试通过证据。
8. 第一轮最终工作区在 901.24 秒时因 resolver/pipeline 的旧过滤单测失败：该人工图既没有词法事实，也没有有效调用列号，却要求删除未经确认的内置调用。保留生产保护规则，将单测改为完整/缺失/不完整事实三组对照，明确只有证明 absent 才允许过滤；缺失或不完整事实保留 unknown 与未解析边。pipeline 定向 race 通过（1.285 秒），随后重新执行完整工作区。
9. 最终结构复核将 Python 分类和 directive 校验中相同的 walrus 边界遍历收敛为 patterns.go 的 outerWalrus；两个调用方各自处理分类或校验，不重复维护跳过嵌套定义的规则。第二轮未完成的工作区中断，最终使用第三轮日志；相关 parser、CodeIndex race 和短模式也重新运行。

## 7. 结构检查及保守边界

共享查询 6 个生产文件、JSTS 8 个、Python lexical 6 个；最长分别为 186、292、216 行。未增加 JS/TS/Python 语言根包生产文件。新增函数有英文注释，参数不超过 5 个；复用 Lookup、bindingWrite、CallableOwnsEvaluation 与既有独立图谱比较入口，没有第二套 AST 查询器、名字表或复制 fixture。

共享查询只依赖 basetypes；语言适配器单向依赖事实/查询；resolver 只读快照，不解释语言 AST。完整工作区架构门禁及各模块 git diff --check 均通过。Python 分类和 directive 校验共用 outerWalrus，源码写入复用 bindingWrite，旧调用入口已检索并按职责保留。

保留文件内静态分析边界：未知闭包调用顺序、无法识别的全局对象别名、外部脚本与跨文件执行顺序不作运行时推断；已有 unknown/动态证据不能确认弱目标。Python 注解和类型参数等版本相关扩展沿既有 grammar 边界，不扩大语言支持承诺。强编译器/provider 证据保持既有保护。

## 8. 日志位置

最终日志均位于 `C:\Users\windows\AppData\Local\Temp`：

- `mgcodesec-repair-final-parser.log` 与 `mgcodesec-repair-final.cover`：完整相关 parser race 及精确语句覆盖。
- `mgcodesec-lexical-repair-final-codeindex-race.log`：完整相关 CodeIndex race。
- `mgcodesec-repair-final-indexer-short.json`：最终短模式逐项事件和耗时。
- `mgcodesec-lexical-repair-final-workspace.log`：保留第一轮工作区失败及分模块日志路径。
- `mgcodesec-lexical-repair-final2-workspace.log`：重复规则收敛前中断的工作区，保留过程证据。
- `mgcodesec-lexical-repair-final3-workspace.log`：最终固定代码工作区总日志，包含分模块详细日志路径。
- `mgcodesec-lexical-repair-final3-codeindex-race.log` 与 `mgcodesec-repair-final3-indexer-short.json`：重复规则收敛后的最终相关 race / 短模式证据。

未执行提交。全部最终门禁通过后，两个相关方案均已添加 `[已实施]` 前缀，并同步历史验收、复查和当前记录的引用。
