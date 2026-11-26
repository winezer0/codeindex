# C++ 声明定义关联与候选截断治理方案

后续[自定义类型关联验收]([已实施]Cpp自定义类型声明定义关联实施方案.md)已将本页保留的 24 处截断降至 0，32 处真值全部命中正确候选，425 包完整门禁通过。以下保留本批历史结果与边界。

日期：2026-10-25。状态：本批受支持成员函数的声明/定义关联、默认参数适配及截断治理已实施，最终完整工作区验收通过；其余 24 条及下列语言边界继续保留，不计作已解决。本批代码尚未提交。

## 范围与目录

- 先通过 TinyXML2 冻结样本逐调用记录超限位置、名称、接收者、候选数及同名声明来源，分类而不强求截断归零。
- parser/languages/cpp 只补充当前 AST 可证明的严格签名与声明/定义事实；跨文件裁决仍归 codeindex/resolver/calltarget 的 C++ 能力文件。不新建第二套 resolver，不按文件数量机械拆包。
- 声明和定义保留原 ID 与源码位置，通过严格签名与作用域建立关联。默认参数适用性取调用位置可见声明，不修改原声明参数数量，也不向整个项目传播默认值。
- 同名、弱类型规范化、未知模板或限定符不足均不能证明同一函数。多定义或信息不足继续保留不确定性。
- 优先复用共享 candidatepipeline、resolution 和既有 C++ 可见性规则；其他语言入口不变。预算仍在过滤后执行，不提高全局上限、不任选候选。

## 验收

两处 SetStr 包含冻结真值指定实现；覆盖重载、不同类/namespace/scope、不可见默认参数、多定义等反例。记录超限原因和前后数据，不将候选计为唯一确认。相关 race、Memory/SQLite 及增量重开一致性、完整 workspace 测试和覆盖率门禁通过后再标记已实施。实现时同步维护 implementation-notes 和分析契约版本。

## 已实施设计及边界

新增生产文件为 parser/languages/cpp/callable_identity.go 与 codeindex/resolver/calltarget/cpp_redeclarations.go。没有新生产包；共享管线只调用 C++ 适配，C# 参数适配仍走原入口。包括关系的判断复用 cpp_source_lexical.go 的唯一实现。

本批关联域是普通非模板成员函数，参数及返回值为明确 builtin 类型，保留参数指针/引用和成员 cv/ref 限定。自定义/别名/模板类型、复杂返回声明、数组、函数指针、可变参数、损坏声明、匿名 namespace、普通条件编译及多声明/多定义不声称等价。顶层空 ifndef/define 头文件保护单独识别；没有实现全量预处理或传递 include 解析。

词法快照不完整时，直接包含头文件中单独可证明的 AST 声明可支持实现候选，但 callablepolicy 强制保留 indeterminate，不能因此唯一确认。默认参数只影响当前调用的候选参数范围，持久化的声明和实现 ArgCount 均不变。显式类外定义通过同 scope/project/workspace/repo、完整类名及直接 include 证明同一类，解决跨文件单元身份导致的私有成员误拒绝；未知类归属不获得授权。

分析身份更新为 parser 50、C++ 25、resolver 49；其他语言、import 9、lexical wire 8 不变，旧索引和缓存要求重建，不做迁移。

## 定向实测

源码、上游快照及独立真值未修改。相同 76 文件配置实测：32 处真值从 30 处正确候选变为 32 处，错误确认/Calls 缺失为 0；均仍是候选，不计唯一确认。额外候选从 21 降为 16。

| 超限方法名 | 修复前 | 修复后 |
| --- | ---: | ---: |
| ToStr | 29 | 0 |
| SetText | 20 | 0 |
| PushAttribute | 15 | 0 |
| SetAttribute | 8 | 0 |
| PushText | 8 | 0 |
| Visit | 4 | 4 |
| Accept | 14 | 14 |
| ShallowClone | 2 | 2 |
| ShallowEqual | 4 | 4 |
| 合计 | 104 | 24 |

修复前 104 条均为 lexical unknown，候选数 12–16，上限 10。80 条通过受支持的声明/定义关联收敛；其余 24 条涉及尚无足够等价/接收者证据的签名，继续保留 unresolved 和超限诊断，不按输入顺序选目标、不提高预算。

全图活跃候选总数从 4791 增至 5492、候选元数据从 2,149,996 增至 2,418,869 字节：主要因为原先整组丢弃的 80 条调用现在可持久化候选，不能将此增长误解为候选精度退化或全图召回已完整。未定向复核位置不宣称全图准确率。测试稳定记录每条超限调用的位置、名称、receiver/path、词法状态、总数、上限及同名源声明签名，便于继续专项处理。

## 验证进展

- parser/cpp、resolver/calltarget、analysiscontract 整包 race 已通过，最终一轮分别 13.215/2.717/1.188 秒。
- TinyXML2 定向 32 处完整测试通过，60.039 秒；该轮在后续仅收紧签名保护与复用 include 判断前执行，最终 workspace 会重新覆盖。
- 最终完整 `script/go-test-workspace.ps1 -CountOne` 不带 short/skip，退出码 0，`WORKSPACE_TEST_RESULT=PASS`，耗时 2,030.17 秒。425 个包全部通过：parser 103（170.55 秒）、semantic 25（49.20 秒）、codeindex 110（933.69 秒）、mgsast 187（320.98 秒）。四模块 vet、编译、前端构建、架构及脚本契约检查全部通过；包含六语言真实项目、Memory/SQLite、重复解析、未改文件增量和重开后的身份一致性检查。
- 最终实际语言覆盖率门禁 `LANGUAGE_COVERAGE_RESULT=PASS`：C++ 1874/2076（90.26974952%）；C# 1740/1925、C 912/1010、Go 4302/4778、Java 1495/1641、JavaScript 1643/1823、JS routing 354/393、Kotlin 1880/2085、PHP 2146/2381、Python 2650/2943、Rust 1857/2057、TypeScript 3389/3762，全部至少 90%。原始覆盖率文件为系统临时目录的 `mgcodesec-coverage-af12f5bc735b4902b697bdaffbe7b35f.out`。
- 首轮完整门禁在 parser/pipeline 固定摘要处失败：新增 C++ callable identity/body 事实改变摘要。已更新本轮摘要，并新增“删除新事实后仍精确等于旧摘要”的断言，证明节点/边/位置没有额外变化；pipeline 整包回归 4.250 秒通过。生产代码不变，随后重新执行完整门禁；首轮日志保留在 `cpp-redeclaration-workspace.log`，最终轮使用 `cpp-redeclaration-final-workspace.log`，均位于系统临时目录。

复现定向诊断：初始化根目录 `script/go-workspace-environment.ps1` 的固定缓存环境，在 codeindex 执行 `go test ./testdata-indexer -run TestIndexer_RemainingRealProjectTruth/cpp -count=1 -v`。超限明细使用 `CPP_CANDIDATE_DIAGNOSTIC` 标记，汇总使用 `SOURCE_BASELINE_REPORT` 标记。历史修复前记录见 [导出宏修复]([已实施]Cpp导出宏与CSharp三处unknown修复方案.md)，不改写其历史测量结果。
