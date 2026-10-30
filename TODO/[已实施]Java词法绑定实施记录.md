# Java 词法绑定实施记录

日期：2026-10-23。状态：Java J1–J5 专项实现及验收完成；扩大回归的 Kotlin 问题随后已修复，indexer 整包通过，见 [Java 验收记录]([已实施]Java词法绑定验收记录.md) 与 [Kotlin 修复验收记录]([已实施]Kotlin扩大回归修复验收记录.md)。下文早期阶段记录保留其当时状态；六语言总方案仍在实施中。

## J3–J5 收口

- `java/lexical.Build` 成为唯一声明事实入口，复用共享 Prepare/codec 和文件节点 JSON；52 个独立查询已移入默认测试。
- 接收者、字段、捕获、值流和调用均按共享查询选择声明；删除 `type_env.go` 及旧 AST 局部/参数选择器。显式成员、继承及重载适用性保持原职责。
- resolver 区分 Java value/type/method 类别，校验重载的真实声明身份；静态导入复用 ImportBindingFact，未知边界不升级为确定内置目标。
- 双存储覆盖完整调用目标、arg_of 参数所属方法、returns_to 精确调用身份，以及编辑、恢复、删除、重复解析、clone/reopen。修复返回值流误选同名重载：使用保存的 caller_callable 和精确调用位置匹配。
- parser 契约最终为 38、resolver 规则 40、Java extractor 33、词法格式 5。Java 摘要先由独立语义及旧图投影证明后更新。
- Temporal 保留在根包作为调用适配，已去除扁平类型环境依赖；根包为 18 个生产文件，无新增反向包依赖。

## 共享名字空间契约

- `LexicalBindingFact`、`LexicalRedirectFact`、`LexicalNameWriteFact` 增加显式 `Namespace`；目前支持 value、type、method，空类别保持已有五语言的默认行为。
- builder 槽位、索引、重定向、外部写入与查询统一使用类别；不按声明 Kind 猜测类别。非法类别校验失败，非法查询返回 unknown。
- `LookupNamespace` 保留初始化状态、真实声明位置与重载位置；重载适用性继续由消费者决定。`LexicalNamespaceQuery` 是原只读查询接口的扩展，不强制已有消费者修改调用签名。
- 词法格式 4→5；parser 契约 36→37，resolver 规则 38→39；已有快照 producer revision 同步更新：Go 59、Python 51、JavaScript 15、TypeScript 102、Kotlin 19。Java producer 尚未变化，仍为 32。
- 独立五语言迁移测试证明快照摘要只因 wire version 改变；先验证旧版投影一致，再更新当前摘要。没有兼容旧快照或数据库迁移。

规则依据：[JLS 25 第 6 章](https://docs.oracle.com/javase/specs/jls/se25/html/jls-6.html)，重点为 6.3、6.4、6.5。仓库使用 tree-sitter-java v0.23.5；后续 producer 必须逐项以实际 grammar 验证语法支持，不能把 JLS 25 全部语法视为已支持。

## Java 结构准备

实施前根包为 33 个生产文件。第一步将声明语法读取、类型名规范化、修饰符、注解、文档与导入拼写抽至 `parser/languages/java/syntax`，根包降为 32 个生产文件；syntax 为 2 个生产文件，各文件未超过 400 行。

依赖方向为 Java 根包 → syntax → basetypes/tsitter，syntax 不依赖根包或图存储。所有生产调用已切换至同一个语法读取入口，未增加旧入口包装。此次结构准备保持已有解析输出，尚未解决根包 20 文件限制。

下一结构步骤：按稳定职责分离声明发射及框架语义；根包保留装配。完成并回归结构整理后，再建立 Java lexical producer。

## 已定位的消费者迁移表

| 当前入口 | 当前职责 | 迁移要求 |
| --- | --- | --- |
| `helpers.go` / `resolveJavaCallReceiverType` | 选择局部、参数、字段并推导接收者 | 共享查询选择声明；保留链式类型推导 |
| `field_scope.go` | 局部、循环、lambda、资源、参数和类字段查找 | 按声明身份逐项替换；继承与访问控制保持消费者职责 |
| `type_env.go` | 文件级变量类型映射 | 类型证据绑定到选中声明，避免同名局部串扰 |
| `fields.go` | 字段接收者和字段目标 | 与调用、值流消费同一声明身份 |
| `closures.go` | 捕获声明选择 | 改用共享事实；保留闭包归属 |
| `dataflow_handlers.go` / `dataflow_expr.go` | 值流局部和字段目标 | 使用共享声明身份，再执行原类型及控制流推导 |
| `calls_processor.go` | 调用接收者和 Temporal 类型判断 | 接入统一声明选择；裸方法查找使用 method 类别 |
| `codeindex/resolver/calltarget` | 持久化查询及调用候选 | Java 启用前完成方法类别、候选身份及未知边界测试 |

旧选择入口仅在所有生产调用方完成迁移、反例通过后删除。当前不宣称旧权威入口已清理。

## 已执行验证

所有 Go 命令均先加载 `script/go-workspace-environment.ps1`，调用 `Initialize-WorkspaceGoEnvironment` 并打印固定缓存路径及 CGO 配置；使用完整模式，未使用 `-short`。

| 范围 | 实际结果 |
| --- | --- |
| `go test ./parser/modelutils/lexical -run Namespace -count=1` | 通过 |
| `go test ./parser/modelutils/lexical ./codeindex/analysiscontract -count=1` | 通过 |
| `go test ./parser/modelutils/lexical ./codeindex/analysiscontract -race -cover -count=1` | 通过；lexical 97.7%。analysiscontract 初始为 68.8%，补充运行策略身份、旧契约拒绝、错误输入和快照隔离回归后，独立 race 覆盖率为 95.8% |
| `go vet ./parser/modelutils/lexical ./codeindex/analysiscontract` | 通过 |
| Go/Python/Kotlin lexical 及 `languages/langutils/jsts` 完整包测试 | 通过，覆盖已有五语言的事实构建 |
| Go/Python/JavaScript/TypeScript/Kotlin 五个语言根包完整测试 | 全部通过；Go 包时间依次为 5.044s、5.936s、4.063s、24.241s、9.629s |
| `go test ./parser/pipeline -run NamespaceWireVersionMigration -count=1` | 通过，独立证明已有图输出只变化版本字段 |
| `go test ./parser/pipeline -run Snapshot -count=1` | 初次暴露五语言版本摘要差异；归因并更新预期后通过 |
| `go test ./codeindex/resolver/calltarget -count=1` | 通过，Go 包时间 0.457s |
| `go test ./codeindex/indexer -run LexicalReview -count=1 -timeout=10m` | 通过，Go 包时间 16.731s；包含双存储持久化、编辑、恢复、删除、clone/reopen 生命周期 |
| Java 根包结构抽取前后完整测试 | 均通过，Go 包时间 1.347s / 1.462s |
| `go test ./parser/languages/java/syntax -cover -count=1` | 通过，实际 grammar 的公开入口测试覆盖率 95.4% |
| `go test ./parser/languages/java/... -race -cover -count=1` | 通过；ImportMap 降低嵌套后最新 Java 90.4%、syntax 95.3%；Go 包时间 4.781s / 1.319s |
| `go vet ./parser/languages/java/...` | 通过 |
| parser/codeindex `git diff --check` | 共享契约及 syntax 抽取后均通过；Git 提示既有工作区 LF/CRLF 转换警告 |

早期曾误把 JS/TS 事实包指定为不存在的 `languages/javascript/lexical`、`languages/typescript/lexical`，命令失败；随后改为实际共用的 `languages/langutils/jsts` 并通过。该失败不计为测试通过。

## 2026-10-23：J1 结构整理结果

- `java/declarations` 已迁入 7 个原生产文件，新增每文件 `Context`；纯 AST 读取统一迁入 syntax，类完成回调由根包接到 ORM。
- `java/framework` 已迁入 HTTP 分类、PubSub、Spring 路由与配置、环境变量、ORM、React Native 共 7 个原生产文件。归属证据由根包传入，无反向依赖。
- Temporal 暂留根包，随 J4 一起消除旧 `typeEnv` 和延迟调用 DTO 依赖，避免过渡模型重复。
- 当前生产文件数：根包 **18**、declarations **8**、framework **7**、syntax **5**；新增包单文件不超过 400 行、单函数不超过 100 行、参数不超过 5 个、控制嵌套不超过 3 层，AST 检查通过。
- Java 四包完整测试、race、vet、pipeline Snapshot 和 diff 检查通过；语义快照与版本未因结构迁移更新。
- 四个测试包共同插桩，按各生产包独立合并语句块计数：Java **1564/1728=90.51%**、declarations **410/453=90.51%**、framework **464/501=92.61%**、syntax **224/235=95.32%**，未跨包平均。仅运行各自测试包时分别为 89.6%、82.6%、92.2%、93.2%；最终批次验收仍须重新执行完整门禁。
- 声明、框架的已有黑盒测试迁至所属子包，仍调用生产 Java pipeline；增加 Context 回调、去重和 syntax 公开 API 的直接测试。测试函数拆分曾误识别 Java 原始字符串中的括号，修复边界后重新回归通过。

补充构造器签名、Bean 提供关系、文档常量和 handler 生命周期测试；调用归属装配的同一行方法测试保留在根包。删除无调用方的 `findEnclosingFunc` 与 handler 冗余 `funcRanges`。最终分别运行各包自己的完整 race 测试，覆盖率为 **Java 90.4%、declarations 90.3%、framework 92.2%、syntax 93.2%**，四包均独立达到 90%，不依赖联合插桩数字满足门槛。

J2 已完成，结果见下节；下一步 J3 实现 Java producer。Java 尚未完成；其余五语言仍未开始。

## 2026-10-23：J2 反例矩阵结果

- 新增 [Java fixture 与执行说明](../../vulndemo/others/builtin-binding/java/README.md)：10 份源码、52 个独立查询预期，包含状态、类别、名字空间、真实行列和声明身份；另列 2 个完整方法目标与 1 个显式字段目标。
- 覆盖同名类别隔离、重载、类型参数/局部类型、声明点与初始化、多声明符、两种 for、lambda、catch/资源、内部类、静态上下文、导入/继承，以及模式分支/短路/提前退出。不完整 record pattern 案例要求 unknown 和诊断。
- 已核对 [JLS §6.3–6.5](https://docs.oracle.com/javase/specs/jls/se25/html/jls-6.html) 与 [v0.23.5 节点定义](https://raw.githubusercontent.com/tree-sitter/tree-sitter-java/v0.23.5/src/node-types.json)。11 个内联 grammar 用例固定 catch、三种 lambda、instanceof、type/record pattern、guard 等实际字段差异。
- 默认测试校验 grammar、坐标、预期身份和源码目标；生产语义由 `java_lexical_acceptance` 标签下的指定测试验证。实跑 10 个文件均因缺少 Java LexicalSnapshot 失败，语义查询尚未执行；这是 J3 的红灯门禁，不计为通过。J3 完成须移除标签并纳入默认测试。
- 实际图目标、结构调用/值流一致性和 resolver 仍属于 J4/J5。本次没有修改生产代码、语义版本或快照摘要，没有执行完整工作区门禁。
- Java 四包完整 race/cover 与 vet（含验收标签下编译检查）通过，独立覆盖率维持 Java 90.4%、declarations 90.3%、framework 92.2%、syntax 93.2%。最后一次完整运行的 Go 包时间分别 3.855s、1.567s、1.910s、1.220s；包含构建和 vet 的命令总时间未独立采样。红灯验收的 Go 包测试主体约 0.06s，仍为预期失败。parser/codeindex/vulndemo 的 diff 检查及新增文件空白检查通过。

## 尚未完成的验收

- Java 根包已降至规模限制内；Temporal 随消费者迁移继续整理。
- Java producer、初始化与资源环境、模式变量流作用域、导入及继承不确定性。
- parser 调用、字段、捕获、值流消费者与 resolver 的完整迁移，旧入口删除。
- Java 专属双存储 fixture、增量回归、版本更新、精确覆盖率及独立批次验收。
- Java 尚未验收，后续 C#、Rust、PHP、C、C++ 未开始；未运行最终完整工作区门禁。

## 下一步任务计划

本节保留分阶段计划；J1 的实际结果见上文，当前根包为 18 个生产文件。下一实施里程碑为 **完成 Java 词法反例矩阵和 producer**；Java 独立验收前不进入 C#。

### J1：完成 Java 职责拆分

先形成符号级迁移清单，记录公开 API、输入 DTO、依赖方向、原调用方和删除条件，再分两次迁移并分别回归。

| 目标职责包 | 候选迁移文件 | API 与边界 |
| --- | --- | --- |
| `java/declarations` | `nodes.go`、`nodes_types.go`、`nodes_anonymous.go`、`function_shape.go`、`implements.go`、`edges.go`、`flat_methods.go` | 负责声明节点、签名、注解、继承及实现关系发射；公开入口接收提取上下文与声明输入，避免长参数列表。共享 AST 读取继续归属 syntax。 |
| `java/framework` | `java_http_semantics.go`、`java_pubsub.go`、`java_routes.go`、`java_ws_config.go`、`orm.go`、`react_native.go`、`spring_config.go`、`temporal.go` | 负责框架分类与原始关系发射；接收调用、类型及归属证据，不自行恢复另一套词法查找。外部配置由根包传入。 |
| Java 根包 | handler、查询与阶段装配，以及尚待词法迁移的调用/字段/捕获/值流入口 | 组合声明、框架及后续 lexical 能力，不让子包反向依赖 JavaHandler。 |

上述 15 个文件全部迁出且不新增根包包装文件时，根包预计降到 17 个生产文件；这是结构预算，不是当前完成状态。实际拆分若需要额外入口文件，仍须保持每包不超过 20 个生产文件，并为后续适配留余量。不得仅通过合并无关文件满足数量限制。

拆分中的交叉依赖重点：

- 声明发射中的 ORM 处理由根包显式串接，不让 declarations 与 framework 循环依赖。
- 框架消费已有 callable owner、接收者类型和导入事实；必须传入的能力使用最小接口或明确 DTO，由根包装配。
- 参数、返回类型、父类及注解语法读取只保留一个权威入口；避免 syntax 与 declarations 各维护一份。
- Temporal 的调用 DTO 和配置不能迫使 framework 依赖根包内部类型；明确所需字段后在装配边界转换。
- 对迁出的超长函数、超过 5 个参数或超过 3 层嵌套的逻辑同步按职责整理；每文件不超过 400 行，每函数不超过 100 行。

完成条件：原有 Java 完整测试和 pipeline 快照测试通过；图节点、边、位置及调用目标保持一致；新增包各有独立测试，Java 及适配包精确语句覆盖率不低于 90%；依赖无环、旧语法读取入口无重复。纯结构整理不更新语义快照摘要，也不以改摘要掩盖行为变化。

### J2：建立真实 grammar 的 Java 词法反例矩阵

逐项核对 JLS 与 tree-sitter-java v0.23.5 的实际 AST 字段；先固定正常场景、相邻反例和证据不足场景，再编写 producer。

1. value/type/method 同名隔离、参数遮蔽字段、局部遮蔽外层、方法重载位置集合、类型参数与局部类型。
2. 局部初始化表达式中的占用及未初始化状态、多声明符先后顺序；普通 for、增强 for 的 iterable 和循环目标环境。
3. lambda 参数与捕获、catch；try-with-resources 的前后资源、try 主体及 catch/finally 环境。
4. 内部类、静态上下文、继承、静态导入和显式接收者；名字占用不能代替成员可访问性或重载适用性。
5. 模式变量的真/假分支、短路表达式和提前退出后的范围；无法表达的区域保留 unknown 或明确诊断，不能证明内置符号可见。

完成条件：独立列出预期状态、类别、名字空间、真实行列、声明身份和完整调用目标；未实现能力对应的指定测试应先暴露问题。不要用生产查询结果生成预期。孤立源码内联；可复用、完整或跨文件样例统一放入 `vulndemo/others/builtin-binding/java` 并优先复用既有 fixture。

### J3：实现并持久化 Java lexical producer

新增 `java/lexical` 职责包，复用 basetypes、syntax 与 modelutils/lexical；不依赖 Java 根包、resolver 或存储。以 `Build` 为事实入口，按实际必需输入确定签名，避免把整个 handler 或 result 容器传入。

先实现声明、名字空间及初始化事实，再补循环、资源、lambda 和模式作用域。沿现有 `Prepare`、文件节点不可变 JSON 路径接通，不增加第二种持久化格式。名字身份和导入绑定身份仍分工明确。逐区域记录缺失证据，不能用猜测把 unknown 改为 absent。

完成条件：J2 的事实查询测试通过；独立验证完整性、诊断、隐式声明、重载位置、复制隔离及 codec 往返。共享契约如再次扩展，必须同时覆盖 builder、索引、查询、校验、复制、codec 和已有五语言回归。

### J4：分组迁移消费者和 resolver

按以下顺序完成，每组通过相应用例后进入下一组：

1. 接收者、参数和字段查找：迁移 `helpers.go`、`field_scope.go`、`type_env.go`、`fields.go` 的声明选择，保留既有类型及继承分析职责。
2. 捕获与值流：迁移 `closures.go`、`dataflow_handlers.go`、`dataflow_expr.go`，验证结构调用、arg_of、构造调用等消费同一声明身份。
3. 调用与 resolver：接通 `calls_processor.go` 及 `calltarget`，裸方法调用使用 method 类别，值和类型查找分别选择各自类别；不得让同名局部变量直接排除方法候选。

每组都覆盖 bound、absent、uninitialized、unknown 和快照不完整。未知结果不得经导入、接收者、跨文件或内置回退重新升级为确定目标。强语义证据仍按既有规则独立裁决。

calltarget 当前接近规模上限；优先迁移现有词法职责文件。若确需新增业务子包，先明确接口和单向依赖，不能通过第 21 个生产文件或复制查找逻辑接入。

完成条件：相关生产调用方全部迁移后再删除旧声明选择函数；再次检索确认无第二套名字选择权威入口，不能仅以“新入口已接通”视为完成。

### J5：Java 批次验收

- 复用现有双存储生命周期测试框架，补 Java 专属独立断言，完整 JSON 比较 Memory/SQLite。
- 覆盖真实编辑/恢复、删除/恢复、重复 ResolveAll、Memory clone、SQLite reopen，以及源码候选身份和未知边界。
- 执行受影响包完整测试、相关 race、vet、结构和依赖检查；Java 及适配包覆盖率至少 90%，其他改动包及独立 calltarget 至少 80%。不能用合并覆盖率掩盖单包不足。
- 按实际语义变化更新 Java extractor、parser/resolver 契约及 README、implementation-notes、独立验收记录；不为纯移动代码重复升级版本。
- 集成测试记录 JSON 耗时、命中数量、失败/跳过及总耗时；核心确定性回归保留在快速模式，不能仅因超过 10 秒而跳过。

Java 全部完成后才转入 C#，后续保持 Rust → PHP → C → C++ 顺序。每批独立验收。六批完成后再执行一次 `script/go-test-workspace.ps1 -CountOne` 最终门禁；通过并收口后才给总方案增加 `[已实施]` 前缀。

### 执行和反馈节奏

J1–J5 已完成 Java 专项验收；后续批次按总方案顺序执行。扩大回归中的 Kotlin 失败另列于验收记录，未通过的测试不计为成功。

所有测试先加载固定 Go 环境。修改反馈先跑指定测试，能力完成再跑受影响包；race 和精确覆盖率在结构或能力里程碑集中执行。实际执行结果以上文分阶段记录为准。

Java 专项证据以独立验收记录为准；本文不表示六语言方案或全工作区已完成。
