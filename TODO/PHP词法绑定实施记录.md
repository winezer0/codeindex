# PHP 词法绑定实施记录

日期：2026-10-23。状态：本批实现及验收完成；继续 C、C++。

## 设计与基线

- PHP 原完整语言测试通过 3.358s，覆盖率 90.1%。仅添加 lexical 职责包，Build 生产事实，根包消费共享查询并投影图谱，不按文件数量机械拆包。
- 变量、函数、类型和常量是独立名字类别；共享增加 function、constant 命名空间，wire 7，parser contract 41、PHP extractor 36、resolver rule 44、import semantics 9。函数及类型 canonical 大小写处理由 PHP 适配器完成，共享查询不加入语言规则。
- 替换 typeEnv、裸名字 flow map 和独立捕获选择；统一普通函数/变量调用、命名空间及 use 分类、精确类型别名、闭包与箭头函数捕获。属性和方法专用派发保留独立职责，接入选中的参数/变量类型。
- 七文件生命周期 fixture 已完成双存储、增量编辑/恢复/删除、重复解析与重开验收，检查完整图及精确结构调用/参数/返回流身份。

规则依据：[命名空间回退](https://www.php.net/manual/en/language.namespaces.fallback.php)、[变量作用域](https://www.php.net/manual/en/language.variables.scope.php)、[匿名函数](https://www.php.net/manual/en/functions.anonymous.php)、[箭头函数](https://www.php.net/manual/en/functions.arrow.php)。

## 当前验证

- resolver 新增 PHP 专项文件覆盖 116/119 条语句，97.48%；calltarget 整包完整测试通过，覆盖率 81.3%。覆盖命名空间优先、全局回退、显式限定、函数导入别名、条件声明、同名歧义、失效目标、闭包、未知接收者和缺失快照的内置撤销边界。
- pipeline 独立契约验证源码名 `RUN` 保持原大小写、限定名规范化为 `demo\run`，变量 `$RUN` 和函数 `run` 的声明身份与持久化查询相互独立；analysiscontract 完整测试通过。
- 七文件 fixture 的 10 个调用目标身份已通过检查；修复同文件不同 namespace 同名函数被旧名字键去重，以及 P0 最终 canonical ID 与 flow metadata 旧调用者身份不一致。加强 flow 断言后发现导入别名 `pick` 的参数目标未跟随结构调用 `choose`，现改为按精确调用者和列对齐，并保留已正确归属的参数端点；双存储完整生命周期及重开通过 3.503s，C#/Rust/PHP 联合生命周期回归通过 7.894s。
- PHP 索引专项、现有接收者双后端语义回归通过 7.392s；新增 contracts 适配完整限定类名与方法名的 PHP 大小写规则，拒绝其他 namespace 同名控制器。专项 race 通过 35.986s，相关 vet 通过。indexer 整包首次仅旧 PHP truth 类型名断言失败，迁移 canonical 身份后跨语言 truth 通过 3.045s，完整整包通过 340.815s；语言侧最终覆盖率和属性查询修正仍待验收。
- 共享闭包校验及重开测试重构后，Rust 完整生命周期回归通过 2.650s。
- 最终 PHP 生产修改后，pipeline、basetypes、共享词法、analysiscontract、calltarget、contracts 完整测试通过，PHP/跨语言 truth/C#/Rust 生命周期联合索引回归通过 14.511s。工作区四 module 编译检查通过 516.61s；编译检查不替代最终全工作区测试。

## 最终语言验收

- PHP 根包完整 race 通过 6.859s，覆盖率 90.1%；词法生产器 race 通过 1.260s，覆盖率 93.9%。vet、diff 检查通过。
- 删除旧 typeEnv、属性构造参数名字表、名字加序号的参数选择、裸变量名 flow key、重复 capture 扫描和原始接收者 fallback。属性构造赋值查询精确参数声明，属性 owner 使用 AST 身份，覆盖同一行多个类与参数重新赋值。
- 静态方法、静态 closure 和静态 arrow 不提供 `$this`；嵌套 arrow 的参数不误捕获外层变量。条件/嵌套命名声明的运行时注册、动态名称及证据不足的 include 保持不确定，不能回退为确定源码或内置目标。
- 根包 28 个生产文件，词法包 6 个，最长分别 350、211 行。词法包仅依赖 basetypes、共享 lexical、tsitter 及标准库；根包保留图投影与属性/框架派发，不因文件数机械拆分。
