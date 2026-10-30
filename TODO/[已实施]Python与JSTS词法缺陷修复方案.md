# Python 与 JS/TS 词法缺陷修复方案

日期：2026-10-23。状态：S0—S5 全部完成。原七个复现、扩展矩阵、双存储/真实编辑、相关完整 race 和短模式均通过；最终完整工作区退出码 0，1214.47 秒，411 个测试包通过。详见 [修复验收记录]([已实施]Python与JSTS词法缺陷修复验收记录.md)。未提交。

依据：《Python与JSTS词法作用域实施复查记录》中已复现的 4 类缺陷、7 个失败场景。目标是修复共同语义根因，并通过正式回归重新确认收口。此前完整工作区通过是历史证据，不能代替本轮验收。

## 1. 交付目标与边界

1. JS/TS 对没有源码声明的全局名字发生写入后，不能继续证明原内置可见。
2. 计算属性方法名、参数默认表达式、方法体分别使用正确的查找环境。
3. 实例字段初始值、静态字段/静态块、计算字段名分别使用正确的执行时机。
4. Python global/nonlocal 校验依据真实名字读取/绑定角色，避免属性名等非名字引用使整文件失效。
5. 同一结论必须贯穿 parser 消费者、resolver、重复解析、Memory/SQLite 与增量重建。

本轮保持文件内分析边界。未知闭包执行顺序、外部脚本对全局对象的修改，以及通用跨文件执行时序没有证明时保持 unknown，不实现运行时解释器或新增调用时序推断器。强编译器/LSP 证据继续保留。未知状态不能确认源码或内置目标，也不能清除合理候选。

## 2. 架构与代码组织

依赖保持单向：语言适配器 → basetypes 事实/接口与 modelutils/lexical 查询；resolver → 持久化事实查询。共享查询不读取 AST，也不导入语言适配器或内置目录。

| 位置 | 责任与拟修改内容 |
| --- | --- |
| `parser/basetypes/lexical_facts.go` | 增加外部名字写入事实与说明，更新格式版本；名字写入不冒充源码声明 |
| `parser/modelutils/lexical` | 校验、复制、编码和查询写入事实；复用现有范围/区域查询，不增加第二套名字查询 API |
| `parser/languages/langutils/jsts` | JS/TS 唯一语法适配入口；补写入、方法求值环境、类元素求值环境 |
| `parser/languages/python/lexical` | 当前代码块的名字角色识别与 directive 校验 |
| JS/TS/Python 根包 | 继续消费统一查询；检查计算名和字段中的真实调用边位置、归属和导入选择 |
| `codeindex/resolver/calltarget` | 通过现有查询消费 unknown/absent，原则上不新增语言语法分支 |
| `codeindex/indexer` | 复用现有双存储和真实编辑测试工具，扩展回归矩阵 |

JSTS 目前 6 个生产文件，可按职责增加 `lexical_name_writes.go`、`lexical_class_elements.go`；Python lexical 目前 5 个，可增加 `name_roles.go`。共享查询目前 5 个，可增加 `name_writes.go`。是否增加文件按现有职责和 400/500 行限制决定，不新建模糊 helper/util 包。语言根包历史文件数量债务不得扩大。

公共查询接口仍为 `LexicalQuery.Lookup`。新增 DTO 归属 basetypes，查询实现持有深复制数据，语言适配器仅生产事实。新增函数使用英文注释，参数不超过 5 个、嵌套不超过 3 层，语言代码文件不超过 400 行、函数不超过 100 行。

## 3. F1：外部/全局名字写入（P1）

### 3.1 数据表达

采用独立 `LexicalNameWriteFact` 列表，至少记录 Name、产生写入的 ScopeID、写入完成位置 At、是否延迟执行 Deferred。它描述对源码词法槽位之外名字的写入风险，不带导入路径、候选目标或伪造声明身份。条件、循环、短路表达式仍使用现有控制流证据，不能把一次可能写入当作确定赋值。

写入事实与已有绑定事件互斥：能选中源码槽位时，继续更新该槽位及 DeferredWrite；只有沿实际查找父链确实找不到源码槽位时才记录外部名字写入。查找必须遵守 LookupParentID，不直接使用语法父链代替。

校验包括空名、未知 ScopeID、非法坐标、范围归属；编码、解码、索引和查询结果必须保持深复制与确定顺序。重复事实采用稳定规则处理，不依赖 map 遍历顺序。

### 3.2 查询规则

1. 先查找真实参数、局部、导入和类自绑定；外部写入不能遮蔽这些槽位，也不能覆盖真实 TDZ。
2. 原查询即将返回 absent 时，再检查当前名字是否受外部写入影响。存在适用证据则返回 unknown，Binding 为空，并保留适用的 Deferred/Dynamic 信息；没有证据才返回 absent。
3. 同一直接执行序列中，写入完成前的读取不受该写入影响；写入完成后的读取为 unknown。赋值右侧求值先于写入，例如 `parseInt = (parseInt('1'), replacement)`，右侧调用不能被自己的后续写入污染。
4. 条件或零次循环中的写入，离开控制语句后仍为 unknown，不能恢复为 absent。另一名字的写入不得污染当前名字。
5. 延迟函数、实例字段中的外部写入不按源码行号判断执行时间；没有调用顺序证据时，对可能受影响的外部读取保持 unknown。直接 IIFE 沿用已有立即执行判断，async/generator 保留现有不确定性。
6. strict/module 模式不能简单跳过此处理：已有内置全局绑定可以被赋值。对真正不存在的名字，异常是否发生未知时仍不能据此确认后续内置目标。

外部写入没有独立值流证明时，不将箭头函数赋值直接确认为源码目标。resolver 不增加 parseInt 特判，也不在适配器查询内置目录。

### 3.3 写入覆盖

覆盖普通赋值、增量/复合赋值、逻辑赋值、解构目标及无声明 for-in/of 目标；成员写入不能误判为同名裸变量写入。

对 `globalThis.parseInt`、`globalThis['parseInt']` 这类明确全局对象修改，识别前先确认 globalThis 没有被局部槽位遮蔽；可静态确定属性名时生成同一名字写入证据。任意 `obj.parseInt`、不明对象别名不直接等同于全局对象。动态属性名沿现有动态环境策略保守处理，不能宣称某一具体内置仍安全。

实施补充：脚本级 var/function 属于全局对象绑定，明确属性写入还须复用源码槽位写入入口；动态属性写入保守更新这些槽位。模块绑定和 let/const 等词法绑定不受此属性写入影响。该属性别名关系与普通裸名字写入有不同身份语义，不套用“只生成外部写入”的互斥规则。

## 4. F2：方法计算名与参数环境（P1）

在 `callable` 中按语法角色拆分求值，不能让整个 method_definition 成为参数可见范围。

| 部分 | 名字环境 | 时机 |
| --- | --- | --- |
| 对象方法计算属性名 | 对象创建所在外层环境 | 创建对象时 |
| 类方法计算属性名 | 类定义的计算名环境，保留类名自身的 TDZ 约束 | 创建类时 |
| 参数默认值 | 本方法参数环境，前后参数初始化顺序保持 | 调用时 |
| 方法体 | 参数环境之内的函数体环境 | 调用时 |

优先将方法参数范围收窄到参数列表至方法结束，把计算名交给外层遍历。计算名中的嵌套函数、赋值及 eval 仍必须正常建立自己的范围和事实，不能只修复最终调用位置。

若 grammar 使收窄范围不可直接表示，则复用 LexicalRegionFact 映射求值环境；必须同时解决区域与其内部更深函数范围的优先级，不能让整段区域覆盖嵌套闭包的参数查找。两种表达不得并行维护相同语义，最终选定的适配方式记入 implementation-notes。

同时检查 getter/setter、async/generator、静态方法、类表达式和 TS 修饰符。普通方法名不是变量读取；方法参数不能反向占用计算名。调用边位置来自真实调用 AST，名字查询不得依赖错误的图归属来选择环境。

## 5. F3：类元素执行时机（P2）

将当前 class 的统一子节点遍历改为按元素职责适配：

| 元素 | 求值环境与要求 |
| --- | --- |
| extends 表达式 | 类创建时求值；命名类的自绑定仍处于 TDZ |
| 方法/字段计算名 | 类创建时求值；不能看到方法参数，也不能套用实例字段的延迟标志 |
| 实例字段初始值 | 独立延迟求值环境；捕获外层可变槽位时为 unknown，不按字段源码行判定 TDZ |
| 静态字段初始值 | 类创建阶段执行；保留直接执行的 TDZ 和写入证据 |
| 静态块 | 类创建阶段的独立环境；块内 var 不得泄漏到外层函数或文件 |
| 方法体 | 沿用延迟 callable 环境 |
| TS 无初始值/纯类型成员 | 不凭类型文本新增运行时执行或写入 |

类自绑定需要区分计算名阶段与初始值/方法阶段：不能统一在 class body 起点初始化。保留类声明的外部槽位和类表达式内部名字的可见性差别。

**执行阶段与源码位置分离**：类计算名先求值，静态字段/静态块随后按元素顺序执行。禁止仅按物理源码位置排列事件来推断跨阶段先后。复用明确求值范围/区域表示阶段；跨阶段写入不能由当前事件模型准确证明时，合并为 unknown，禁止生成错误的 bound/uninitialized。没有冲突的已知静态 TDZ、已知局部参数和稳定导入仍须保留精度。

实例初始值中的写入必须触发已有外层 DeferredWrite 或 F1 的外部写入规则；只修读取而漏掉写入不能验收。字段计算名中的嵌套闭包仍单独处理。

## 6. F4：Python directive 的名字角色（P2）

将 `validateDirective` 的“同文本 identifier”判断改为当前代码块的名字读取/绑定角色判断。复用现有 boundNames、patternNames、importSlots 等能力，新增角色分类只负责现有能力未表达的读取位置，不复制完整符号分类器。

| 角色 | directive 前是否计为当前名字使用/绑定 |
| --- | --- |
| `len(...)`、表达式 `len`、赋值/删除目标 `len` | 是 |
| `len.value` 中作为对象的 len | 是 |
| `obj.len` 的属性部分 len | 否 |
| `f(len=value)` 的关键字标签 len | 否；value 内的真实名字读取仍计入 |
| 字符串内容、注释、普通声明指令文本 | 否 |
| 同块函数/类定义的绑定名 | 是 |
| 嵌套函数/类体中的名字 | 按独立代码块边界处理，不能误计入外层 |
| 嵌套定义的默认值、装饰器、基类表达式 | 实际在外层求值的读取必须计入 |
| 推导式首个 iterable、walrus | 复用既有外层求值及绑定归属规则 |

保留真正非法场景的 incomplete 与诊断：声明前读取/绑定、参数冲突、无有效 nonlocal 目标、冲突指令。不能为修复属性误报而关闭合法性检查。注解、类型参数等版本敏感语法沿现有边界保持保守；测试须明确 Python 版本和 grammar，不将所有 identifier 当作运行时读取。

## 7. 正式回归矩阵

先将 7 个已复现场景固化为正式测试，再扩展以下对照。孤立查询测试使用内联源码；完整、可复用、跨文件案例统一加入 `vulndemo/others/builtin-binding` 现有三语言 fixture，不复制到 parser/codeindex。

| 分组 | 必测场景 | 关键预期 |
| --- | --- | --- |
| F1 基础 | 写入前/后、右侧自调用、写其他名字 | 前/右侧可 absent；写后 unknown；无关名字不变 |
| F1 控制流 | if、短路/逻辑赋值、循环零次、解构、for-in/of | 可能写入后禁止确认内置 |
| F1 范围 | 局部参数/let 遮蔽、兄弟范围、嵌套函数、IIFE、async/generator | 真实槽位优先；延迟证据不套源码时序 |
| F1 全局对象 | globalThis 明确/动态属性、同名局部对象、普通 obj 成员 | 精确名字与动态影响分开，局部对象不误伤全局 |
| F2 方法名 | 对象/类、静态、getter/setter、嵌套闭包 | 外层名字与方法参数分别选中 |
| F2 参数 | 同名参数、自默认值、后续参数、函数体 var | 保留原有默认参数 TDZ 与环境隔离 |
| F3 字段 | 实例/静态、字段计算名、类表达式、继承、静态块 var | 实例捕获 unknown；静态确定 TDZ 保留；块变量不外泄 |
| F3 阶段 | 静态写入与计算名交错、类自名用于键/初始值/方法 | 不按错误行序确认，类自名阶段正确 |
| F4 合法 | 属性、关键字标签、字符串、嵌套块 | complete=true；正确名字查找不被整文件降级 |
| F4 非法 | 真正读取/赋值/删除在先、参数/指令冲突 | complete=false 且精确诊断 |
| F4 外层求值 | 默认值、装饰器、基类、推导式首 iterable | 真实外层读取不漏报 |
| 消费链 | 同名内置、唯一源码、导入调用、框架/config 入口 | 统一名字查询，不被后续回退重新绑定 |

JS/TS 测试成对执行，并覆盖 JS、JSX、TS、TSX 对应 grammar 入口；纯类型成员作为反例。每个查询断言完整 State、Kind、声明位置及 Deferred/Dynamic，不只比较数量。完整性和诊断同样断言。

Resolver/indexer 断言目标 ID、Origin、ResolutionState、词法与 catalog 证据、候选及排除原因；unknown 不确认目标，合法 absent 不误抑制内置。强 LSP/编译器结果不被弱词法推测覆盖。

双存储至少复用以下编辑链：无写入→增加全局写入→恢复；方法参数改名/计算名移动；实例字段↔静态字段；Python 属性读取↔真实名字读取。每阶段均比较增量与全新索引的完整持久化 JSON，并执行重复 ResolveAll、Memory clone、SQLite reopen、文件删除恢复。

## 8. 执行顺序与完成标准

| 阶段 | 工作 | 完成条件 |
| --- | --- | --- |
| S0 | 固化复查基线、7 个回归及现有图身份 | 记录当前失败原因；历史通过与本轮结果分开 |
| S1 | 写入事实、校验/codec/深复制与查询；JS/TS F1 | 位置相关、延迟和真实槽位规则全部实现 |
| S2 | 方法/类元素求值范围与 F2/F3 | 计算名、参数、字段、静态块及交互均接通 |
| S3 | Python F4 与各消费者检查 | 合法名字角色不误报，真实非法场景不漏报 |
| S4 | 版本、fixture、双存储及真实编辑回归补齐 | 三语言和全部修复接通后进入最终验收 |
| S5 | 相关测试/race、短模式 JSON、完整工作区、文档收口 | 本轮全部门禁通过，才重新归档 |

实施过程中可执行必要的定向测试；完整工作区测试仍在全部修复完成后统一执行。遇到失败修复根因后重跑受影响相关测试和最终门禁，不用历史通过替代最终固定代码结果。

## 9. 版本与持久化

当前基线：lexical=2，ParserContract=34，ResolverRule=36，Python=48，JavaScript=12，TypeScript=99，Go=57，ImportSemantics=7。

- 新增写入事实改变 wire 格式，lexical 递增到 3，ParserContract 至少递增到 35；所有事实生产者和 codec/快照测试同步使用新版本。
- Python、JS、TS extractor 至少递增到 49、13、100；Go 仅格式变化时核对其 revision 失效策略，按实际影响递增，不能让旧缓存复用新契约。
- 名字查询改变 resolver 决策，ResolverRule 至少递增到 37。
- ImportSemantics 仅在导入事实产生/身份契约实际变化时递增。例如 F1 导致 CommonJS require 事实集合改变，应递增；仅消费者阻止错误绑定不得盲目改号。
- 版本以实施时最新 HEAD 为准，防止覆盖并行变更。文件事实继续写入已有不可变元数据，不增加数据库列、不做旧格式兼容或迁移。通过当前分析版本重建。
- pipeline 摘要只能在独立断言确认新增事实和预期行为后更新；不能只重录摘要使测试变绿。

## 10. 测试命令与验收门禁

所有 shell 命令遵循 RTK。先在 parser/codeindex 对应模块加载：

```powershell
rtk proxy powershell -NoProfile -Command '. ../script/go-workspace-environment.ps1; Initialize-WorkspaceGoEnvironment -WorkspaceRoot ''C:\ISEC\Deving\mgcodesec''; go env GOCACHE GOMODCACHE'
```

后续 Go 调用在同一初始化环境执行，固定缓存、CGO=1、MinGW PATH、根 go.work；不依赖子进程已退出前设置的环境。

1. parser：完整执行 `modelutils/lexical`、Go/Python lexical、JSTS、Go/Python/JS/TS 语言包、`languages` 和 `pipeline`；相关包加 `-race -timeout 30m -p 2 -count=1`。
2. codeindex：完整执行 calltarget、crossrepo、indexer、analysiscontract、Memory/SQLite；race 使用 30 分钟上限，避免再次使用默认 10 分钟导致 indexer 超时。
3. 短模式：对新增及既有核心词法/双存储测试执行 `-short -json`，逐项确认结果与跳过原因；必要正确性测试不因超过 10 秒被跳过。
4. 固定代码后在根执行 `rtk proxy powershell -NoProfile -File script/go-test-workspace.ps1 -CountOne`，包含前端、四模块编译/完整非 short 测试/vet、架构及脚本契约检查、12 项语言覆盖率门禁。
5. 语言及共享语言能力遵守 parser 90% 规范，其余相关修改包至少 80%；记录整数语句分子/分母，不用一位小数判断门禁。calltarget 历史独立单测 71.0623% 与组合 84.3799% 分开报告，组合值不能冒充独立单测达标；若本轮修改该包生产逻辑，补齐独立单测覆盖率缺口。
6. 查旧入口、重复规则、依赖方向、包文件数量、文件/函数长度、英文注释、位置转换；执行 `git diff --check`。全量结束后只修改文档不再要求重复同一全量测试；生产代码变化则重跑对应门禁。

失败预期必须来自语言语义和独立 fixture 标记，不从实际输出反推。Node/Python 编译器可用于开发时验证 oracle，正式 Go 测试不新增必须依赖外部运行时的条件。

## 11. 文档和归档

实施开始时在历史验收记录和既有 `[已实施]` 方案开头增加“复查发现缺口，当前以本方案为准”的状态说明，保留历史通过数据。必要时撤回旧方案的完成前缀，不能在已知缺陷未修复时继续声称完整收口；同步更新引用。

更新 parser/codeindex implementation-notes、共享/语言 README、图谱开发规范中的事实契约。单独形成本轮修复验收记录，包含实际版本、完整命令、失败及修复过程、最终日志、覆盖率口径、短模式跳过评估和剩余保守边界。

只有 7 个原复现及扩展矩阵全部通过、双存储/真实编辑一致、最终完整工作区通过且结构检查完成后，本方案才添加 `[已实施]` 前缀并同步引用。未达到条件保留“待实施/实施中”，不自动提交代码。

## 12. 语义依据

方法计算名、类元素初始化的环境与执行阶段依据 [ECMAScript 2024：函数与类](https://tc39.es/ecma262/2024/multipage/ecmascript-language-functions-and-classes.html#sec-runtime-semantics-classdefinitionevaluation) 中的 MethodDefinitionEvaluation、FieldDefinitionEvaluation、ClassDefinitionEvaluation；实现结合当前 tree-sitter grammar 适配，不引入新语法支持承诺。

Python 指令遵守 [Python 3.12：global](https://docs.python.org/3.12/reference/simple_stmts.html#the-global-statement) 与 [nonlocal](https://docs.python.org/3.12/reference/simple_stmts.html#the-nonlocal-statement) 的代码块约束。语法角色的细分沿用已有符号分类与外层求值边界。
