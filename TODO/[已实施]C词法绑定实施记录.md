# C 词法绑定实施记录

日期：2026-10-23。状态：C 批次实现及验收完成。

## 基线及边界设计

- `parser/languages/c_lang` 完整测试通过 0.767s，覆盖率 90.1%；根包 16 个手写生产 Go 文件。现有 `cTypeEnv` 按 callable、名字和源码范围选择声明，字段及数据流消费同一旧环境。
- 新增 `c_lang/lexical` 仅生产共享词法事实，根包通过精确声明位置关联现有 AST 类型信息；删除旧 `byOwner` 名字选择，保留声明类型解释、函数指针和字段派发的专属职责。依赖为根包 → lexical → basetypes/共享查询及语法工具，不反向依赖根包。
- 普通标识符包括 typedef、枚举常量、函数和变量，使用同一默认类别；tag、函数内 label、各结构体成员类别隔离。共享显式类别的增加必须同步 validator、builder、codec、复制和版本失效测试。
- 声明可见点在完整 declarator 之后、initializer 之前；tag 与枚举常量有各自声明点。原型参数与函数定义参数作用域分开，不能泄漏到后续声明。
- 已有 include/目标 unit 证据继续由导入链负责；宏展开、条件编译、无法证明的间接调用保持未知，不能凭同名选择源码函数或内置符号。

规则核对入口：[WG14 作用域和名字空间条款](https://open-std.org/jtc1/sc22/wg14/www/docs/n843.htm)。具体 grammar 形状、当前语法支持及消费者迁移在编码时逐项固化为独立预期测试。

## 验收清单

当前共享契约：lexical wire 8、parser contract 42、resolver rule 45、C extractor 5；import semantics 9 不变。公共类别、持久化编解码和旧版本失效测试已通过。新增 C resolver 初版覆盖 32/33（96.97%），calltarget 整包 81.4%；尚不代表批次验收。

阶段证据：C Memory/SQLite 完整生命周期通过 2.461s，独立验证六个结构调用、两个头文件字段及参数/返回投影。头文件原型保持自己的声明身份，不凭同名升级为实现文件中的定义。新增字段解析入口要求接收者共享查询、相同分析作用域、已解析 include unit 及精确 member 声明事实。

C/C#/Rust/PHP 生命周期与 C adapter 专项 race 通过（indexer 47.485s），相关 vet 通过。重开比较发现 typed `type_slots` 与 JSON map 的键顺序差异；测试通过 canonical JSON 和 `UseNumber` 比较全部字段，没有删除元数据或降低图一致性要求。扩大 indexer 完整回归及生产器最终覆盖率仍在进行。

扩大 indexer 完整包通过 310.883s；最终精确节点位置下的 C/C#/Rust/PHP 生命周期及跨语言 truth 联合通过 12.864s。pipeline 整包通过 4.058s；独立契约断言 function/token `2:5`、parameter/token `2:14`、ordinary/tag/label 各自声明及 codec 回读，重复提取完整图稳定后才更新 C semantic digest 为 `a78b0bb45a8c10de5fd15aae0a0afdd71f32cade987e51199953f826c44d0d69`。其他语言 digest 未改。

最终 C resolver 两文件覆盖 67/68（98.53%），calltarget 整包 81.6%。新增 member 解析禁止跨分析作用域，并拒绝缺失快照、未知接收者、非解析 include unit、同名成员歧义和不匹配声明 token。语言 producer/consumer 最终 race、覆盖率和结构复核仍待收口。

结构复核：根包 17 个生产文件，最长 386 行；lexical 3 个生产文件，最长 173 行。按词法事实生产与图投影职责分离，保留声明语法解释和函数指针专属投影，不按数量拆包。JSON 耗时检查为 Memory 1.08s、SQLite 1.32s、生命周期整体 2.94s；该测试属于核心索引正确性门禁，在 short 模式仍执行。

## 最终收口

- C 主包完整 race 通过 2.346s，覆盖 913/1009（90.5%）；producer race 通过 1.227s，覆盖 218/238（91.6%）；新增/迁移 adapter 覆盖 156/165（94.55%）。相关 vet、diff 检查通过。
- 删除 `cTypeEnv`、`byOwner`、`declaredAt`/scope 最近声明选择、名字参数回退和函数指针命名启发式；声明查询唯一权威为共享 lexical。参数和字段、函数/prototype/type 均在生成 ID 前使用真实名字 token，完整 AST 范围另供归属查询。
- 函数返回函数指针的参数投影有独立测试；无法证明的 K&R 参数、预处理和间接调用保持 unknown。prototype 与 definition 保持各自真实源声明，未实现链接器式跨文件定义替换。
- README、implementation notes、共享契约与依赖/规模检查已维护。以上阶段记录中的“待收口”均已完成；C++ 与最终全工作区测试继续执行，不属于本批已通过范围。

- 普通/tag/label/member 隔离，多 declarator 顺序、初始化遮蔽、嵌套块、prototype 参数、typedef、枚举、for 初始化及预处理边界。
- 直接声明与函数指针变量反例，结构调用和参数/返回流使用相同声明身份；复用 `vulndemo/others` 的多文件生命周期 fixture。
- Memory/SQLite 编辑、删除、恢复、重复解析、重开及完整图一致性；语言包、新增 adapter 覆盖率、race/vet、索引扩大回归和文档收口。
