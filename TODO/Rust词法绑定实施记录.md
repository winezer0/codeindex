# Rust 词法绑定实施记录

日期：2026-10-24。状态：Rust 独立批次及六语言最终完整工作区验收完成。

最终 `script/go-test-workspace.ps1 -CountOne` 完整模式通过，退出码 0，四 module 全量测试、vet 及语言覆盖率门禁通过。Rust 根包精确覆盖率 1850/2050（90.24390244%）；以下保留逐批实施及扩大回归过程。

2026-10-24 最终扩大验收补充：实际 mgsast 安全规则发现 `Command::new(...).arg(...).spawn()` 的表达式接收者证据丢失。现沿 AST 调用链保留实际查找根，仅依据选中声明和 catalog 明示返回类型恢复链式接收者；为 `arg`/`args` 补充返回 `Command` 的真实元数据，检查显式参数个数，其他包、局部遮蔽及未知返回仍拒绝。parser 和实际安全规则、图审计定向回归通过；最终完整 Rust race 4.573s，根包 90.2%、producer 95.2%，新增适配 17/18（94.44%），vet 通过。根包按职责从 27 增至 28 个生产文件，不机械拆分。最终 Rust extractor 43、parser contract 44、resolver rule 47，lexical wire 8；旧索引需重建。最终工作区门禁已在代码稳定后重新运行。

## 本批顺序

1. 生产类型、值、宏名字空间事实，区分模块/块 item 与顺序 let 遮蔽，识别模式绑定、参数、闭包、模块及 use 别名。
2. 将路径、调用、接收者及捕获的声明选择迁移到共享查询；trait/关联项派发保持专属语义。宏卫生、未知展开和无法证明的导入保守未知。
3. 增加 Memory/SQLite 完整图、增量编辑/删除/恢复、重复解析、重开验证及版本失效测试；通过专项和扩大回归后再进入 PHP。

## 已验证基线与契约

- Rust 原有整包测试通过，1.833s。
- Rust 宏、类型和值属于不同名字空间，不能通过共用拼写槽位互相遮蔽。新增共享 macro 名字空间，将词法 wire 从 5 升至 6；parser contract 40、resolver rule 43、Rust extractor 42。本批仍需补齐回归证据。
- 规则依据：[Rust 名字空间](https://doc.rust-lang.org/reference/names/namespaces.html)、[Rust 作用域](https://doc.rust-lang.org/reference/names/scopes.html)。字段标签、生命周期及标签不作为值绑定；use 依赖被引入项可能进入多个名字空间。
- 文件数量按职责评审，不设硬上限，不进行机械拆包。

## 当前进展

- 新增共享 macro 名字空间隔离、编码回读及旧 wire 5 拒绝测试；历史提取快照仅将 wire 版本投影回 5，再与原语义基线比对，保留实际完整图重复提取的确定性检查。共享词法、pipeline、analysiscontract 整包通过；共享词法、calltarget、analysiscontract race 通过。
- calltarget 已接入 Rust 权威文件快照、精确 item 声明位置、宏与值隔离、未知/未初始化/泛型接收者门禁及同名源类型歧义保护。Rust 接收者类型不再被导入模块路径覆盖。trait、关联项和方法派发保留原有专用策略。
- 已建立七文件双存储生命周期样例与完整图测试。修复 selector arity/self 参数偏移、模块导入覆盖类型、闭包所有者和捕获；Memory/SQLite 的编辑、恢复、删除、重开和重复解析完整图一致性已通过。
- 新增 `CallableDeclaration`，仅稳定直接闭包初始化保存精确位置；producer、consumer 和 resolver 均验证同一绑定及初始化位置。普通变量、条件赋值和重新赋值不能凭名字升级为函数。
- 共享 symbol/callable endpoint 提升均遵守 unknown/uninitialized；Rust `impl` 是显式关系，`InferImplements` 不再根据方法同名生成 trait 实现。修复了这类错误关系在第二次解析中污染候选排除记录的问题。
- 修复独立根目录 crate 导入被固定映射为 `src` 的模块匹配问题；按持久化 import binding 与目标 unit 验证接收者，拒绝其他模块同名方法。
- 最终生产器覆盖率 95.2%，新增消费者 91.05%，根包总覆盖补齐至 90.2%；新增 resolver Rust 层 87/91=95.60%，calltarget 独立整包覆盖率 80.7%。Rust 全部索引专项通过 18.048s；共享 pipeline、词法、basetypes、endpoint、passes 和 analysiscontract 整包通过。Rust 源码 race/vet、共享和索引专项 race 已通过。
- indexer 扩大回归曾揭示模块限定函数调用被当作接收者方法的遗漏；修复后两个旧失败用例与生命周期均通过 3.099s，最终 indexer 完整整包通过 296.133s，专项 race 通过 60.795s。独立验证 Rust 声明位置和 codec 回读后更新 Rust 语义快照；其余语言仅投影 wire 版本，历史语义摘要保持。
- 结构复核：根包 27 个生产文件，lexical 4 个；最长生产文件 388 行。根包保留提取装配与图投影，lexical 仅依赖共享事实与语法工具，不反向依赖根包；未按数量机械拆分。

## 明确保守边界

- 宏展开/卫生、glob 导入、let chain、or-pattern，以及无法证明是常量还是 constructor 的模式保持 unknown。
- 泛型/未定类型、同名源类型或字段歧义不确认具体 impl；保留 trait/关联项的专用解析职责。
- 行列和参数位置均为公共 1-based，selector 显式实参对应形参位置跳过 self；返回流按 caller、列和调用边定位。
