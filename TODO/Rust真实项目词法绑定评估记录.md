# Rust 真实项目词法绑定评估记录

日期：2026-10-24。范围：六语言真实项目评估 Q2，建立 anyhow 的首批独立真值和 Memory 基线。状态：Q2 已完成，最终完整门禁通过；不代表 Rust 完整语义验收。

## 1. 输入与真值边界

- 冻结输入：`vulndemo/others/lexical-real-projects/anyhow`，版本 1.0.95，commit `48be1caa24fa65467aaa8071eb698542e4fa1d43`。复用既有快照、许可证和逐树 SHA256，不修改上游源码。
- 真值：`vulndemo/others/lexical-real-projects/rust_truth.json`，版本 1，沿用 Java/C# 的八字段格式。首次索引对比前固定 34 个调用位置及目标，路径相对 anyhow 根目录。人工抄写的行号在首次对比前经源码锚点校正，34/34 调用锚点与目标声明名字行均校验通过。
- 复用 `testdata-indexer/real_project_truth_test.go` 的位置、完整声明 ID、调用者及候选校验；新语言入口为 `TestIndexer_RustRealProjectTruth`。没有新增生产包、解析框架或另一套词法规则。
- 配置沿用 `newTestdataIndexerConfig`：Memory、单 worker、ExcludeTests=true、无 semantic/LSP/SCIP。从 anyhow 根目录索引，实际 12 个 Rust 文件（11 个 src 文件及 build.rs）；上游独立 tests 目录不纳入。文件内 `#[cfg(test)]` 模块没有按编译配置裁剪，不能把整图统计解释为纯生产二进制。
- 真值覆盖 Error 的关联函数、同文件调用、跨文件 impl、Self、crate 路径、use/重导出的类型入口、字段接收者、泛型方法及 Chain。由源码声明和接收者关系审阅目标，未用首次索引输出倒推真值。

这是定向样本，不是随机样本。未编译上游项目；本机存在 cargo/rustc 命令，不将工具存在记录为编译通过。未安装依赖或执行网络补采。

条件编译按“该源码分支存在时的调用关系”审阅，不宣称所有分支能同时执行。例如 backtrace 的调用/声明受 std_backtrace 或 backtrace feature 约束；本批没有配置级 cfg 求值、宏展开或编译器确认。条件分支目标纳入的是源码静态关系，不是特定二进制的活跃调用数。

宏及派发边界单列：context.rs:27 的 `backtrace_if_absent!`、error.rs:85 的 `backtrace!` 以及 fmt.rs 的格式宏，没有把展开后的隐式调用伪装为已核对；chain.rs:42 的 `error.source()` 和 context.rs:54、65 的 `error.ext_context(...)` 涉及 trait 派发，不当作唯一静态实现。泛型转换、函数指针/vtable、复杂 trait、别名遮蔽、feature 组合与随机样本仍需后续扩大评估。

## 2. 发现与修复

首次对比：14 个正确确认、19 个包含真值的候选集合、1 个 Calls 缺失，0 错误确认。缺失位置为 error.rs:497 的 `self.downcast_ref::<E>()`，parser 原始结果也没有该调用，因此不是 resolver 丢边。

根因：Rust 调用查询只匹配 identifier、scoped_identifier、field_expression；显式 turbofish 类型参数把 callable 包裹为 generic_function，因而三种调用形式都可能遗漏。已有 `rustCallFromNode` 还把 generic_function 当路径文本分类，不能正确区分泛型方法和自由函数。

修复仅落在 Rust 现有职责文件：

1. `queries.go` 增加 generic_function 调用形状，`handler.go` 将其交给现有 `rustCallFromNode`。
2. `call_bindings.go` 的 `rustCallFunction` 统一解包显式类型参数，保留真实 callable AST、接收者、词法根 token、调用位置及参数数量；调用分类、词法选择、成员接收者和动态调用检查复用该入口。
3. `generic_call_emission_test.go` 用独立常量覆盖泛型方法、关联函数和自由函数，检查调用名、文件、1-based 行列和参数数量。三种情况修复前均缺边，修复后通过；另覆盖 nil 边界。没有按项目名字或具体方法打补丁。

没有增加生产文件或包。当前 Rust 根包仍按既有语言提取职责组织；本批只补充既有查询及调用适配，未按文件数量拆包。其他语言 producer、resolver 规则与存储语义未修改。

分析身份更新为 parser contract 47、Rust extractor 44；C# 37、Java 34、resolver 47、lexical wire 8、import semantics 9 保持既有值。旧索引需重建，不做迁移；独立测试拒绝上一版 parser 46 或 Rust 43 的图及运行时缓存。

## 3. 修复后基线

| 指标 | 结果 |
| --- | ---: |
| 审阅的静态唯一目标调用 | 34 |
| parser 原始 Calls 保留 | 34/34 |
| 正确唯一确认 | 14 |
| 包含真值的候选集合 | 20/20 |
| 无正确目标的 unknown / 错误唯一确认 / Calls 缺失 | 0 / 0 / 0 |
| 额外候选 | 5 |
| 唯一确认准确率（本组） | 14/14 = 100% |
| 静态唯一目标召回（本组） | 14/34 = 41.18% |
| 正确目标可达（确认或候选） | 34/34 = 100% |
| 文件成功 / 失败 / 跳过 | 12 / 0 / 0 |

候选命中不计唯一确认。上述 100% 仅描述这 34 个定向源码位置，不能推广为 Rust 项目总体、条件编译、宏展开或安全规则召回。

三语言联合回归中的单次 anyhow 索引耗时 1.7217998 秒；整个联合测试包 22.653 秒。该时间只作本机 Memory 观察，尚未测量 SQLite、峰值内存、冷启动和多次分布。

修复后的整图 Calls 指标：524 条边，113 条带候选证据，242 个候选，最大集合 6；候选 metadata 121511 字节，单边最大 2407 字节；1 条候选截断边，0 候选冲突。显式状态统计为 resolved 50、ambiguous 57、unresolved 321，另外 96 条未显式设置状态。统计器不按完整 canonical 端点回填有效状态，不以这些总数推导准确率或全项目召回。

## 4. 剩余缺口

20 个候选集合仍未唯一确认，主要观察包括：Error 的 crate/use/重导出入口、跨文件 ErrorImpl impl 及接收者类型证据。候选包含正确目标说明目标可达，不证明系统已经完成唯一词法绑定。

五个额外候选分别位于 error.rs:482、506、579、599，以及 context.rs:37；后续逐一审阅候选身份与 receiver/trait 约束。不能仅凭同名或“本项目只有一个常见实现”直接升级确认。

全图仍有 1 条候选截断边，未核对位置可能存在漏边；34/34 不代表整图完整。宏展开、cfg 配置、动态 trait/vtable、复杂泛型、禁止目标和安全链仍属 Q6/Q7 扩大评估范围。不能将这些边界记为已验收或全部属于合理 unknown。

基线门禁：零错误确认、零 Calls 缺失；至少 14 个正确确认，全部候选包含真值，34 个正确目标均可达，额外候选不超过 5。阈值用于防止退化，不替代完整语言能力验收。

## 5. 验证与状态

已通过：Rust 整包测试；Rust 整包 race 4.218 秒；analysiscontract 整包 race 1.282 秒；三语言真实项目与快照联合回归 22.653 秒。Java 保持 31 个正确确认和 5 个正确候选，C# 保持 6 个正确确认、26 个正确候选和 3 个 unknown。快照完整性验证通过。

初始化根仓库统一 Go 环境后，在相应 module 复现：

```powershell
# parser
go test -race ./languages/rust -count=1
# codeindex
go test -race ./analysiscontract -count=1
go test ./testdata-indexer -run RealProject -count=1 -json -timeout=15m
```

真实项目评估仅在 short 模式跳过；核心泛型调用回归不跳过。本批最终完整 `script/go-test-workspace.ps1 -CountOne` 已通过，退出码 0，`WORKSPACE_TEST_RESULT=PASS`，耗时 1345.34 秒，未使用 Short 或跳过参数。前端构建、四模块编译、完整测试及 vet、架构/诊断/覆盖率契约和实际语言覆盖率门禁全部通过。

| 模块 | 通过的测试包数 |
| --- | ---: |
| parser | 103 |
| semantic | 25 |
| codeindex | 110 |
| mgsast | 187 |
| 合计 | 425 |

实际六语言根包覆盖率：Rust 1857/2057（90.28%）、Java 1495/1641（91.10%）、C# 1721/1906（90.29%）、PHP 2144/2379（90.12%）、C 912/1008（90.48%）、C++ 1755/1949（90.05%）；其他语言门禁同样通过。这些是代码覆盖率，不是绑定准确率。

本机测试日志目录：`C:/Users/windows/AppData/Local/Temp/mgcodesec-dfd5b3318a2d4de89b5068c34d857895`；编译日志目录：`C:/Users/windows/AppData/Local/Temp/mgcodesec-57f17c20cde041d7bed062ff313e5e8d`；覆盖率原始文件：`C:/Users/windows/AppData/Local/Temp/mgcodesec-coverage-85b0bd5485ee46499087003bad47e8d6.out`。包数按去除 UTF-16 BOM 后的日志统计，避免遗漏首行。

辅助日志位于系统 Temp：`rust-real-project-first.jsonl`、`rust-generic-before.log`、`rust-generic-after.log`、`rust-real-project-fixed.jsonl`、`rust-q2-three-language.jsonl`、`rust-q2-race.log`、`rust-q2-contract-race.log`。持久复现依据是固定快照、真值和测试，不依赖临时日志长期存在。

Q2 的独立真值、初始基线、泛型调用修复和最终验收已完成；下一项是 PHP psr-log 的 Q3。第 4 节能力缺口继续保留，六语言整体质量评估尚未完成，Java 依赖类型专项继续暂缓。
