# C++ 导出宏与 C# 三处 unknown 修复方案

2026-10-25 后续 [声明/定义关联与截断治理]([已实施]Cpp声明定义关联与候选截断治理方案.md) 已通过完整验收：两处 SetStr 均有正确实现候选，超限从 104 降至 24。本文保留前批原始测量值及当时的边界。

日期：2026-10-25。状态：本次指定修复已实施，最终完整工作区验收通过；下列保留边界不计作已解决。前置代码已提交，根仓库 `344e163`；parser `49ca4624`、codeindex `9e247152`、mgsast `a4988c08`、vulndemo `013b530`。本次修复尚未提交。根目录既有未跟踪文件 `csharp-c3` 未纳入提交。

## 范围与职责

1. C++：恢复本文件可证明为空或可见性修饰的对象宏所装饰的类和成员。复用 pipeline 单一解析/提取链路，通过可选 `SyntaxNormalizer` 获取初始 AST，按相同字节位置遮蔽注解 token 后重解析；所有图谱源码正文、token 行列和 ParseTree.Source 仍读取原文。不做任意宏展开、构建平台选择或依赖头文件宏传播。
2. C#：保留静态扩展方法的 this 参数类型，候选匹配时扣除隐式接收者；源码调用和声明的 ArgCount 不变。显式记录外层类型 defines 嵌套类型关系，沿既有 member_of/defines 证明嵌套访问；跨文件 partial 仅在明确的非泛型顶层声明、scope/project/namespace unit/完整限定名一致时承认同一类型。其他可见性边界继续使用共享 callablepolicy。
3. 代码继续归属既有 parser 的 cpp/csharp、pipeline 与 codeindex 的 calltarget。新增生产文件仅承载 C++ 注解恢复和 C# 成员候选适配，不新增生产包、第二套 resolver 或词法选名规则，不按文件数量拆包。
4. 更新分析身份：parser 49、C++ 24、C# 38、resolver 48；import 9、lexical wire 8 及其他语言 extractor 不变。旧图和缓存要求重建，不迁移兼容。

## 修复结果及保留边界

| 范围 | 修复前 | 修复后 |
| --- | --- | --- |
| C# Dapper 35 处定向真值 | 6 个正确确认、26 个正确候选、3 个 unknown | 6 个正确确认、29 个正确候选、0 个无正确目标的 unknown；错误确认/Calls 缺失均为 0 |
| C++ TinyXML2 32 处定向真值 | 15 个正确候选、15 个声明缺失、2 个 unknown | 声明缺失为 0，30 处含冻结真值；32 处均有候选，其中两处未包含冻结实现身份；错误确认/Calls 缺失均为 0 |

C# 修复的三个调用为 TableValuedParameter.cs:45 的 GetTypeName，以及 SqlMapper.TypeDeserializerCache.cs:142、151 的 GetColumnHash/GetTypeDeserializerImpl。它们现在均有精确正确候选；因原文件词法事实仍不完整，不宣称已唯一确认。

C++ tinyxml2.cpp:874、1485 的 SetStr 在头文件恢复后可保留头文件声明候选，但真值指向的实现需要跨声明合并默认参数，目前仍未命中。此项未被偷偷计作正确候选，也未改真值目标为头文件；默认参数专项不属于本次用户指定的导出宏修复。完整模板/重载/ADL、继承语义、依赖宏和复杂预处理仍保留边界。损坏或跨行恢复的空宏指令保持不处理。

## 验证要求及状态

- 独立最小回归：空注解、declspec、visibility、精确类归属及行列；未知、语义替换、函数宏、undef、定义前使用、字符串/注释均有保护。
- C#：扩展声明与普通静态调用区分、参数计数不被修改、明确不兼容的原始类型接收者、嵌套/partial 正向和跨 scope/namespace/无 partial/兄弟类型/环的反向断言。
- 真实真值与上游快照不修改。C# 35 处目标全部可达；C++ 无缺失声明，只有两处精确列举的 SetStr 实现身份候选缺口；候选不算唯一确认。
- 相关 parser、resolver、契约整包 race 已通过。C++ 最终 race/coverage 14.396 秒，1806/2003 语句（90.16475287%）；C# 最终 race 6.143 秒，calltarget/analysiscontract 最终 race 3.005/1.301 秒。接收者未能确定是值还是类型别名时保留普通静态调用的原参数范围，且不猜测参数类型对齐；独立覆盖变量、参数、类型、导入别名和缺失事实五种情况。
- 六语言真实项目非 short 专项通过，共 665.698 秒；生命周期 458.65 秒，固定随机复核 102.25 秒，快照 0.29 秒，三语言剩余基线 81.93 秒。Memory/SQLite、重复解析、未改文件增量、重开及完整候选身份一致性通过。最后的 C# 候选保护另行复测，并由最终门禁再次覆盖。
- 生产代码冻结后执行 `script/go-test-workspace.ps1 -CountOne`，不带 short/skip，退出码 0，`WORKSPACE_TEST_RESULT=PASS`，总耗时 1,988.71 秒。425 个测试包全部通过：parser 103（160.45 秒）、semantic 25（42.10 秒）、codeindex 110（889.77 秒）、mgsast 187（312.45 秒）；四模块 vet、编译、前端构建、架构与脚本契约检查均通过。
- 最终实际覆盖率门禁 `LANGUAGE_COVERAGE_RESULT=PASS`：C++ 1806/2003（90.16475287%），C# 1740/1925（90.38961039%）。其余语言同轮通过：C 912/1010、Go 4302/4778、Java 1495/1641、JavaScript 1643/1823、JS routing 354/393、Kotlin 1880/2085、PHP 2146/2381、Python 2650/2943、Rust 1857/2057、TypeScript 3389/3762，全部至少 90%。最终日志 `C:/Users/windows/AppData/Local/Temp/export-members-final-workspace.log`；覆盖率原始文件 `mgcodesec-coverage-ac75e61b6ca245339969bad88af9e920.out` 位于同一临时目录。

注：恢复 C++ 头文件成员后，全图候选池随之扩大，初步复测出现 104 条候选截断边（此前为 0）；定向 32 处没有因此丢失调用，30 处保留冻结真值。截断仍按既有预算保留 unresolved，不因新增声明直接升级为唯一目标。该指标不等于新增 104 个错误确认，未复核位置的完整性仍需后续专项评估；不能将声明恢复宣传为全图召回已完整。

历史基线见 [六语言验收]([已实施]六语言真实项目评估验收记录.md)、[C#]([已实施]CSharp真实项目词法绑定评估记录.md)、[PHP/C/C++]([已实施]PHP及CCpp真实项目词法绑定评估记录.md)。历史数值保留为修复前证据，不改写为本次结果。Java 依赖类型专项仍按用户要求暂缓。
