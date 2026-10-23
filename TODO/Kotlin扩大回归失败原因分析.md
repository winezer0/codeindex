# Kotlin 扩大回归失败原因分析

日期：2026-10-23。本文保留原因分析时的证据；后续修复已实施，结果见 [修复验收记录](Kotlin扩大回归修复验收记录.md)。

## 结论

四组失败归于两条不同链路：单行类成员触发 grammar 缺失分号，导致 producer 整份文件退出；导入别名已正确绑定，但 resolver 将缺少调用边路径元数据的 import 错误拦截。Memory 和 SQLite 同时失败，前一条在进入存储之前即可复现。

这不是四个独立存储问题，也没有证据表明由 Java 返回值流修复引起。当前工作区包含此前未提交的 Kotlin 接入，缺少接入前的干净基线；本次能够定位当前失败机制，不能据此断言是哪一次历史修改首次引入。

## 复现

加载固定 Go 环境后执行完整模式：

```powershell
go test ./codeindex/indexer -run 'TestBuiltinBindingSurvivesIncremental/kotlin-member|TestOtherLanguagesCrossFileTruth/kotlin_import_alias|TestKotlinReceiverJoinPersistsThroughIndexing|TestReceiverFlowBackendAndSemanticParity/kotlin' -count=1 -timeout=3m
```

1.667 秒后四组均复现失败。另用临时 Go 诊断程序直接调用真实 grammar 与 Kotlin extractor，对比解析树、快照、查询及索引之前的调用元数据。诊断只在内存中改变源码格式，未写回 fixture；临时程序已清理。

## 原因一：grammar 错误使整份文件的词法事实丢失

涉及：

- `TestBuiltinBindingSurvivesIncremental/kotlin-member`，Memory/SQLite。
- `TestKotlinReceiverJoinPersistsThroughIndexing`。
- `TestReceiverFlowBackendAndSemanticParity/kotlin`，Memory/SQLite。

`Caller.kt` 的 `class Alpha { fun let() {} }` 解析树包含 `(MISSING _automatic_semicolon)`。`Flow.kt` 的单行 interface/class 成员末尾也出现相同缺失节点。两份文件的根节点 `HasError()` 为 true。

[`lexical.Build`](../../parser/languages/kotlin/lexical/build.go:39) 遇到 `root.HasError()` 后记录 `incomplete Kotlin syntax` 并立即返回，尚未遍历声明。因此无导入的这两份文件都得到 `Complete=false`、`Bindings=0`。

[`kotlinReceiverTypeForCall`](../../parser/languages/kotlin/helpers.go:57) 查询不到选中的声明，返回空类型：

```text
grammar MISSING _automatic_semicolon
→ Build 提前返回，Bindings=0
→ worker/p 查询 unknown、无声明类型
→ 调用边缺少 receiver_type
→ worker.let 无法选中 Alpha.let
→ p.sink 无法选中预期的 B.sink 或 A.sink
→ 图查询路径和接收者证据断言失败
```

只给类成员末尾增加换行，保留所有声明、表达式和分支，在内存中重新提取：

| 样例 | 原结果 | 加换行后 |
| --- | --- | --- |
| kotlin-member/Caller.kt | 不完整、0 个绑定 | 完整、5 个绑定；worker 接收者类型 Alpha |
| receiver-flow/kotlin/Flow.kt | 不完整、0 个绑定 | 完整、21 个绑定 |
| conflict 的不同分支 A/B | 无类型证据 | 仍无确定类型，保守行为正确 |
| same 的两个分支 B/B | 无类型证据 | 接收者类型 B |
| wrapped 的 `(p).sink` | 无类型证据 | 接收者类型 A |

这证明主要故障发生在词法事实构建之前；分支合流和括号接收者算法并非这组失败的直接原因。`missing receiver facts` 是调用边缺少 `receiver_type`，不是某张独立事实表损坏。

修复建议：先将这些核心 fixture 的成员结束位置规范为当前 grammar 能无错误解析的形式，并增加 grammar 无错断言。若要求兼容这种单行形式，另行修 grammar 或精确处理该缺失节点；不能直接忽略所有语法错误、将 unknown 改成 absent，或恢复旧名字猜测。

## 原因二：import 占用被误判为需要阻断的调用

涉及 `TestOtherLanguagesCrossFileTruth/kotlin_import_alias_selects_exact_function`。

输入 `import alpha.execute as runService`：

- grammar 无错误，快照完整。
- `runService` 查询为 `bound/import`，不是 unknown。
- 持久化 ImportBinding 已包含 `LocalName=runService`、`ImportedName=execute`、`ImportPath=alpha` 及正确的目标 namespace unit。
- [`emitDeferredCalls`](../../parser/languages/kotlin/edges.go:91) 发射裸调用时不把导入路径重复写到调用边；该边为未解析 `runService`，缺少 `MetaImportPath`。

[`lexicalBuiltinShadow`](../resolver/calltarget/builtin_shadowing.go:27) 对 `bound/import` 仅检查调用边 `MetaImportPath`；为空便返回 true，没有利用已经存在的权威 ImportBinding。

[`resolution_run.go`](../resolver/calltarget/resolution_run.go:107) 首轮进入该分支后 `continue`，后续导入解析轮又在相同检查处跳过。因此正确的 ImportBinding 没有机会选中 `alpha.execute`。实际边被写成 `builtin_shadowed=true`、`lexical_state=bound`、候选数 0，最终仍是未解析 `runService`。阻断条件作用于所有已接入词法语言的裸调用，即使这个名字不是 builtin。

此外，[`lexicalCandidateVisible`](../resolver/calltarget/lexical_facts.go:164) 对无调用边路径的 `bound/import` 仅为 Java 特判放行，Kotlin 会落入“必须是本地 function”的拒绝分支。这是修复第一道拦截时必须一并覆盖的后续风险；本轮没有修改代码来验证其最终目标结果。

修复建议：复用既有 `importedSymbolForEdge` / ImportBinding 选择入口，让合法导入走精确目标 unit 和 imported name 解析；将“禁止 builtin 回退”与“禁止权威导入解析”分开。不能简单放行所有 `bound/import`，仍需覆盖缺失导入、冲突导入、同名局部遮蔽及跨 scope 隔离。

## 覆盖率结果的性质

basetypes 的 69.3% 是附加整包覆盖率不足，不是测试执行错误；该包测试与 race 通过。它需要独立的未覆盖分支审计，不能用来解释上述 Kotlin 运行结果，也不能报告为 80% 覆盖率门禁通过。

## 建议修复顺序

1. 修复 grammar 与 fixture 的适配，并补无错解析前置断言，重新验证成员、分支合流、括号接收者和双存储路径。
2. 修复权威导入与词法阻断的顺序及候选过滤，补别名的精确目标和相邻反例。
3. 先重跑本页四组，再执行 indexer 完整包；保持全部失败断言，不以 skip 或改预期替代修复。
