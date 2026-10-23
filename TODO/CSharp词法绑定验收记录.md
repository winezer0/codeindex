# C# 词法绑定验收记录

日期：2026-10-24。状态：C1–C4 及六语言最终完整工作区验收完成。

最终 `script/go-test-workspace.ps1 -CountOne` 通过，退出码 0，完整四 module 测试/vet/覆盖率门禁通过。C# 根包精确覆盖率 1715/1899（90.31068984%）；生产文件按职责增至 25，不设置数量硬上限。以下保留独立批次及扩大回归证据，文中早期门禁状态为历史记录。

2026-10-24 扩大审计回归补充：保留 `Process` 普通词法槽位的 unknown，通过显式、唯一、可见的 namespace using 和精确 catalog 方法另行证明 `Process.Start`。parser/resolver 共用 `system.ResolveNamespaceReceiver`；不伪造类型声明，拒绝其他导入、局部遮蔽、泛型、继承、global using、不完整快照和同 scope 源类型，catalog 证明不能授予源码兜底。实际 mgsast 规则、SQLite 图审计焦点分别通过 0.975s/10.526s。完整语言 race 6.491s，根包 90.3%、producer 91.9%、新增适配器 100%；calltarget 完整 race 2.931s、新证明层 25/26（96.15%）；相关 vet 通过。C#/Rust 双存储完整生命周期 race 另通过 24.602s。最终 C# extractor 36、parser contract 44、resolver rule 47，lexical wire 8；旧索引需重建，最终工作区门禁运行中。

## 实现范围

- 共用词法事实、查询、编码及持久化；移除 C# typeEnv 和局部、参数、别名重复名字选择器。初始化表达式和流状态使用精确声明位置。
- 参数、局部、成员、别名、类型和方法名字空间；访问器隐式 value；同名 namespace 类型共享；直接 out 声明和简单 if 模式成功路径；嵌套函数和闭包所有者及捕获。
- 保留重载的全部声明位置，同一行同名同参个数声明可区分。同名源类型和字段索引冲突保留歧义，不按覆盖顺序选择。
- 接收者、源码候选、内建遮蔽及文件内端点提升遵守未知边界。参数和返回值投影按结构调用的所有者、文件、行、列对齐。未知调用不能独立确认具体参数或源码结果来源。
- global using 文件持久化作用域边界；删除、恢复时使所在分析作用域重新判断。其他分析作用域不受影响。

## 验证证据

- 最后 indexer 整包通过，**289.213s**。最终共享修复后的 C# 专项 race 另行复验通过，不以较早失败运行替代最终结果。

- C# 全套 race 通过；根包覆盖率 **90.23%（1700/1884）**。
- 最后共享修复后 C# / callable 专项 race：calltarget、共享 endpoints、indexer 通过；indexer 39.423s。对应 vet 通过。
- 合并专项覆盖：C# 词法解析适配 **91.30%（42/46）**，调用投影 **97.78%（44/45）**；按覆盖块合并多包执行记录，避免重复统计。
- pipeline、calltarget、dataflow、共享 endpoints 整包通过。lexical 独立覆盖率 92.2%，analysiscontract 95.8%，pipeline 80.5%；覆盖不足的已有综合包不以专项文件覆盖率替代。
- 八文件生命周期样例验证完整节点/边图、编辑/恢复、删除/恢复、重复解析、Memory clone、SQLite 重开，以及两个存储后端一致性。
- 三文件全局边界样例验证未知调用、参数和结果来源、边界文件删除/恢复及重复解析；恢复图与初始完整图一致。
- parser、codeindex、vulndemo 的 `git diff --check` 通过。

## 边界与布局

global using 编译环境、位置记录及主构造器、复杂模式、解构、switch 语句、fixed、构造器初始化器和默认参数特殊环境尚未完整建模；相应输入保守诊断并返回未知，不升级为确定源码或内建目标。宏观语义扩展不纳入本批的确定性承诺。

C# 根包 24 个生产文件，declarations 1、framework 4、syntax 1、lexical 8；生产文件最长 366 行。按职责和依赖组织，不为文件数机械拆分。共享解析适配属于现有 calltarget 层，不另设第二套词法查询。

本批身份：C# extractor 35、parser contract 39、resolver rule 42、lexical wire 5。旧提取器和旧契约身份的缓存失效由修订测试验证。
