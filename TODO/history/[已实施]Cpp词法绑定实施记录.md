# C++ 词法绑定实施记录

日期：2026-10-24。状态：C++ 独立批次及六语言最终工作区验收完成。

最终门禁：`script/go-test-workspace.ps1 -CountOne` 第四次运行通过，未使用 `-Short` 或跳过参数，退出码 0，`WORKSPACE_TEST_RESULT=PASS`，总耗时 1401.50s。四 module 编译、全部测试、vet、架构/诊断/覆盖率契约及语言覆盖率均通过；parser/semantic/codeindex/mgsast 分别有 102/25/109/186 个测试包通过。最终根包覆盖率 C++ 1755/1949（90.04617753%）；最新 indexer 完整测试 291.348s，扩展验收包 50.738s。最终身份 parser 44、resolver 47、C++ extractor 22、lexical wire 8；旧索引需重建。下文保留各次验证与修复过程，早期失败不作通过证据。

## 基线及边界设计

- C++ 语言包完整测试基线通过 6.285s，覆盖率 90.2%。原实现同时存在函数级名字类型 map、最近声明扫描、参数扫描与全文件 using namespace 集合，需要迁移到唯一共享声明查询。
- `cpp/lexical` 独立解释 C++ AST，不复用 C 查找结果；根包负责精确 token 对应的类型语法及图投影。ordinary 默认类别承载函数、变量、typedef、class 的共同遮蔽，显式 type-only 和 elaborated tag 查询有各自语法证据。
- namespace、类、块、参数、lambda explicit/init capture、using 和 namespace alias 产生明确作用域或名字重定向事实；重载保留精确声明集合，适用性由已有签名/arity 能力判断。
- 调用 metadata 保留实际根槽位与类别；显式限定路径使用 `MetaLookupQualifiedName`，不能以最终目标名字倒推源查找。结构调用、参数及返回投影共享相同声明身份。
- ADL、模板依赖、实例化、继承歧义、宏和无法证明的 callable/fp 情况保留候选或 unknown。按职责审查包结构，不设置文件数量硬上限。

规则入口：[声明点](https://eel.is/c++draft/basic.scope.pdecl)、[名字查找](https://eel.is/c++draft/basic.lookup)、[模板依赖名字](https://eel.is/c++draft/temp.res.general)。使用实际 grammar 形状和独立预期固定当前支持边界。

## 契约及验收门禁

本批 parser contract 43、resolver rule 46、C++ extractor 22；lexical wire 8 和 import semantics 9 保持不变。前一身份必须被失效测试拒绝。

需要完成生产器、所有声明消费者迁移、精确节点与调用身份、双存储完整生命周期、独立 codec/源码契约、覆盖率/race/vet、扩大索引回归，最后执行四 module 全工作区完整测试。

## 实施进度

resolver 初版独立实现 C++ certainty gate、精确普通声明/重载身份、namespace alias 限定路径及已解析 include unit 的源码证据；新增两文件覆盖 80/82（97.56%），calltarget 整包 81.8%。跨语言 certainty gate 汇总到唯一 dispatcher，参数/返回投影启用 C++ 的结构调用身份。两条旧合成测试改为直接检验 callsite 投影与 member_of 接收者推导各自职责，缺失快照不能再成为整个调用确认的依据；新增独立未知快照撤回测试保留该约束。

七文件 fixture 位于 `vulndemo/others/builtin-binding/cpp/lifecycle`；真实消费者及双存储完整图生命周期已通过。上述初版覆盖率保留为历史证据，最终指标见下文。

调用点的普通声明与限定路径均必须在该位置可见，禁止用后续声明补证；namespace alias 的原始查找槽位跨重复解析保留。字段源码确认复用独立 C++ 声明证明，要求实际接收者、成员精确 token 和可见 include unit，未知字段不进入普通名字兜底。独立 pipeline 契约已固定参数名称位置 2:16、ordinary/type/tag 隔离及 codec 往返。

生命周期 fixture 扩展为 20 个调用与两处字段读，覆盖外层/内层接收者、初始化捕获、namespace/using/重载，以及 ADL、继承歧义、函数模板实例化、依赖成员、函数指针、可调用对象和宏的分别未知反例。共享测试入口统一 C/C++ 的编辑、恢复、重复解析、删除、clone/reopen 协议，完整图比较保留全部节点、边及 metadata。

## 最终回归及扩大验证

- C++ 完整语言测试通过 7.630s；根包 1755/1949（90.046%）、producer 476/526（90.494%）、新增五个声明消费适配文件 238/257（92.607%）。完整 race 通过 9.957s，producer race 通过，vet 通过。
- 根包 27 个生产文件、当前最大 379 行，lexical 五文件、最大 313 行。根包保留图投影及 AST 类型解释；producer 仅依赖公共事实，不反向依赖根包。超过 20 的数量经过职责评审，无硬拆包。存量超过五参数的四处入口通过移除冗余参数或聚合投影上下文收口。
- 完整 pipeline 测试通过 4.425s；独立名称 token、类别、codec 断言和完整双存储图比较通过后，C++ 语义摘要更新为 `e062e84816a106c8fb502ca0c5c3dee34d486114851ba451ee0e79da2872067f`。
- 独立 calltarget 完整 race 通过，覆盖率 82.2%；五个 C++ resolver 适配文件覆盖 154/157（98.09%），vet 通过。
- C#、Rust、PHP、C、C++ 五组完整生命周期及其他语言跨文件 truth 联合 race 通过 90.199s。C++ 核心正确性生命周期保留在短模式；race 下耗时 26.54s，不以提速为由跳过。
- 共享 tsemitter 与 Java、JavaScript、C、PHP、C++ 实际消费者完整测试通过，精确语句覆盖 88/104（84.62%）。C/PHP 发射边界调整的完整 race 通过 2.800s/8.345s。
- 扩大回归修复无换行头文件结束位置越界查询、嵌套接收者逐字段证据、全限定类成员归属。显式 unknown 跨重复解析保留，不能通过 ordinary 再查提升 ADL、模板或间接调用。
- indexer 整包完整测试通过 347.144s，四项扩大回归失败均已修复；未使用 `-short`。

四 module 完整工作区门禁正在执行；通过前不将总方案标为已实施。

第一次最终工作区运行已通过四 module 编译及静态检查，但 parser 跨语言契约中的两组旧 C++ 预期失败：未声明或未初始化接收者仍期待名字或未证实类型。生产行为已由独立 C++ 反例固定；将这两组期望更新为 `*`/unknown，并增加原始 `lexical_name=p`、`lexical_state=unknown`、`receiver_evidence=none` 的严格断言，保留完整位置、所属调用者及读写关系。定向复验通过 0.719s，未改生产代码；完整工作区已重新运行，失败的第一次不作为通过证据。

第二次完整门禁中 parser、semantic 完整测试及 vet 通过；codeindex 的额外 `testdata-indexer` 暴露旧断言：PHP 类型身份已规范为小写，Kotlin 精确目标应通过有效分类接口读取，三个 Gradle 脚本调用现在正确保留，Java 继承未知环境中的 `Class.forName` 不能凭名字认作内建类型反射。分别补充独立边界断言后更新指标，不删除调用或放宽未知状态。

PHP 还修复了真正的误判：共享 system 调用分类统一识别不可被 include 遮蔽的裸 `isset`/`empty`，包括大小写及限定/成员反例。两个 resolver 内建阶段复用同一规则。PHP Web 用例保持 90% 门槛并将最低已解析边数提高至 165，独立验证九个内建结构和十三个未知 include 调用。扩展验收包完整 race 通过 128.352s，相关 vet 通过；最终共享 system race 覆盖率 89.2%，calltarget 82.2%。第三次四 module 完整门禁已启动；前两次失败均不作为最终通过证据。

第三次完整门禁在并行 C# 修复尚未完成时编译到中间状态，因此失败，不计作通过证据。提前执行的 mgsast 全量测试实际定位到 C# namespace using 与 Rust factory/fluent 表达式接收者证据缺失，均已修复并通过真实安全规则及图审计回归。C# 完整 race 6.491s、根包 90.3%、producer 91.9%、新适配 100%；Rust 最终完整 race 4.573s、根包 90.2%、producer 95.2%、新适配 94.44%。共享 namespace catalog 证明只有一个权威实现，完整 system 覆盖率 90.3%，该证明 21/21（100%），lexical 97.9%，相关 vet 通过；C#/Rust 双存储生命周期 race 通过 24.602s，pipeline 完整通过 4.226s。最终契约为 parser 44、resolver 47、C# extractor 36、Rust extractor 43；C++ extractor 22、lexical wire 8 不变。生产代码稳定后已启动第四次完整工作区门禁。

实际命令（先加载 `script/go-workspace-environment.ps1` 并初始化固定缓存；均为完整模式）：

```powershell
go test ./parser/pipeline -count=1
go test ./codeindex/resolver/calltarget -race -coverprofile=cpp-calltarget-final.cover -count=1
go vet ./codeindex/resolver/calltarget
go test ./codeindex/indexer -count=1 -timeout=20m
go test ./codeindex/indexer -race -json -run '^Test(CSharp|Rust|PHP|C|Cpp)LexicalLifecycle$|^TestOtherLanguagesCrossFileTruth$' -count=1 -timeout=20m
go test ./parser/languages/c_lang ./parser/languages/php -race -count=1
go vet ./parser/tsemitter ./parser/languages/c_lang ./parser/languages/php ./codeindex/indexer
./script/go-test-workspace.ps1 -CountOne
```

ADL、模板实例化、宏展开、用户定义转换和无法证明的 callable dispatch 不在本批实现编译器级求解；相应调用保留结构关系及 unknown，不凭同名目标确认。using declaration/directive 的可见性、类内完整环境、lambda 捕获和构造表达式边界分别由真实 grammar 正反例固定。
