# C++ 自定义类型声明定义关联

状态：已实施，2026-10-25 最终完整工作区验收通过；本批修改尚未提交。本轮扩展[上一轮严格关联]([已实施]Cpp声明定义关联与候选截断治理方案.md)的类型证据，不实施新的继承或虚方法分派算法。

## 设计与边界

- 沿用 `parser/languages/cpp/callable_identity.go` 唯一签名入口；新增 `nominal_identity.go` 负责简单返回声明及命名类型证据。不新增生产包、公开接口或跨模块依赖，不按文件数量机械拆包。
- 保留指针层数、引用及 cv 限定；`override`、`final` 不参与声明定义身份，也不据此确定动态派发目标。
- 自定义类型仅支持简单、未限定的命名空间 class/struct 名字。解析器记录命名空间化签名及当前文件是否具备全部类型的明确声明。
- 别名、typedef、using、命名空间别名、同名宏、条件类型、嵌套或模板同名类型拒绝关联。基类完整语法必须在同一文件可检查；未知或复杂基类拒绝。
- Resolver 要求声明侧类型证据齐全、完整作用域/所属类/方法/签名一致、定义唯一，并且定义之前直接包含声明文件；现有调用位置可见性、访问权限和候选上限继续适用。
- 原始声明与定义节点均保留，仅候选表示去重；证据不足不能升级唯一确认。
- parser contract=51、C++ extractor=26、resolver rule=50；旧索引需要重建，不实施迁移。

## 验收

TinyXML2 定向测量与最终完整门禁均通过：76 文件，原有 32 处真值全部保留正确候选，额外候选 16→5，候选截断 24→0。`Visit`、`Accept` 的声明定义重复也由通用规则消除，不表示动态类型已经确定。

| 指标 | 上轮 | 本轮实测 |
| --- | ---: | ---: |
| `ShallowClone` 截断 | 2 | 0 |
| `ShallowEqual` 截断 | 4 | 0 |
| `Visit` 截断 | 4 | 0 |
| `Accept` 截断 | 14 | 0 |
| 活动候选总数 | 5492 | 5204 |
| 候选元数据字节 | 2418869 | 2338794 |

32 处真值均为包含正确目标的候选，不是唯一确认。新增精确回归覆盖 `tinyxml2.cpp:880`、`xmltest.cpp:1429/1440/1598/1709/1711`：每处完整保留 7 个身份，即 5 个实现、XMLNode 纯虚声明与 XMLDocument 内联实现；主边仍为 unresolved。此断言同步接入双存储的初次索引、重复解析、增量重建和 SQLite 重开检查，不修改冻结上游源码或原有真值清单。

相关 race 已通过：C++ 13.749s、pipeline 18.754s、calltarget 2.861s、analysiscontract 1.287s。C++ 包覆盖率预检 1978/2183=90.60925332%；最终门禁以最终代码为准。曾出现函数指针返回反例的测试入口不正确：现有提取器不产出该语法的方法节点，现改为直接验证 AST 身份入口拒绝该语法，随后相关 race 通过。

最终验收：`script/go-test-workspace.ps1 -CountOne` 退出 0，`WORKSPACE_TEST_RESULT=PASS`，耗时 2122.69 秒。完整非 short 模式共 425 个测试包通过（parser 103、semantic 25、codeindex 110、mgsast 187），四模块 vet、编译、前端构建、架构及脚本契约全部通过。各模块测试及 vet 耗时分别为 174.96/47.35/952.01/328.40 秒。六语言真实项目 Memory/SQLite 初次索引、重复解析、增量重建和重开回归通过，6 处新增完整候选身份断言同步通过。

最终 C++ 覆盖率为 1982/2186=90.66788655%；其余语言及 JavaScript routing 的覆盖率门禁全部通过，最低值仍超过 90%。覆盖率 profile：`C:/Users/windows/AppData/Local/Temp/mgcodesec-coverage-9c177cd7d72148e1abdf8724aed83869.out`。

验收主日志：`C:/Users/windows/AppData/Local/Temp/cpp-nominal-workspace.log`；模块日志目录：`C:/Users/windows/AppData/Local/Temp/mgcodesec-073fd0c2bd104751a4251491ff6dd177`。定向完整身份验收日志为 `cpp-nominal-truth2.log`，相关 race 最终日志为 `cpp-nominal-parser-race2.log`、`cpp-nominal-parser-race.log`（pipeline 通过，C++ 首次测试入口失败记录保留）、`cpp-nominal-resolver-race.log`。

本批目标已收口。复杂限定类型、别名、模板、传递包含、完整预处理及运行时虚分派仍属于明确能力边界，不因当前冻结样本截断清零宣称 C++ 全语义解析完成。
