# C# 词法绑定实施记录

日期：2026-10-23。状态：C1–C4 批次实现及验收完成，见 [验收记录]([已实施]CSharp词法绑定验收记录.md)。后续进入 Rust；PHP、C、C++ 尚未开始。

## 当前批次进展

- 已生产属性、索引器、事件访问器及隐式 value、枚举、委托、普通记录成员、同名 namespace 类型共享、直接 out 声明，以及 if 声明模式和 && 成功路径事实。别名不跨 namespace body 共享；复杂模式、global using、位置记录及特殊头部环境保守未知。
- 已移除生产 typeEnv 及局部、参数、别名重复选择器。表达式适配器仅按查询选中的精确声明位置投影初始化语法；流状态按声明位置区分，嵌套函数和 lambda 使用独立所有者及捕获边。
- calltarget 已启用 C# 权威快照，阻断 unknown、uninitialized、dynamic 及类型参数拼写误绑定；重复解析保留原始词法槽位。Parser contract 39、resolver rule 42、C# extractor 35；共享词法格式仍为 5。
- 八文件生命周期样例覆盖字段与局部遮蔽、别名遮蔽、类型参数同名、dynamic、委托参数遮蔽、局部函数捕获及同一行两个 lambda。返回值所属调用的列和身份、同一行同名同参个数重载声明列碰撞均已修复。双后端完整节点/边 JSON、编辑/恢复、删除/恢复、重复解析、Memory clone、SQLite 重开通过。
- 新增三文件 global using 边界样例：标记只影响所在分析作用域；删除后恢复具体调用，恢复文件后重新降级。参数投影服从同一所有者、文件、行、列的结构调用；未知调用不确认具体参数。返回值保留调用者占位来源，禁止独立猜测源码被调用方法。两后端重复解析和恢复完整图一致性已通过。
- 同名源类型、字段索引冲突保留歧义；共享文件内 callable 端点提升尊重 unknown/uninitialized。C# 全套 race 通过，根包覆盖率 90.23%（1700/1884）；最后 indexer 整包通过，289.213s，共享修复后的专项 race、vet 复验通过。
- 初轮 race 覆盖：lexical 92.2%、calltarget 80.3%、analysiscontract 95.8%、pipeline 80.5%。扩大 indexer 整包通过，283.102s；这些结果早于最后的身份修复，须复跑受影响门禁后才能验收。

下文保留 C1/C2 历史基线，不代表当前最终状态。

## 文件数量约束修正

按用户确认和 `AGENTS.common.md`，20 个手写生产文件仅为职责评审预警，取消方案中的硬上限；职责合理的根包允许超过。C1 结构整理后根包 20 个、framework 4 个、declarations 2 个、syntax 1 个，总计 27 个；这是历史统计，不是验收目标。用户随后确认保留影响不大的结构、优先推进词法任务，因此不再为数量继续拆包或回退。新增 `lexical` 仅承担独立事实生产，复用公共查询和序列化，不复制图谱消费者规则。

## 已实施

- 完成 C#、pipeline、calltarget 初始基线，均通过。
- ASP.NET、Minimal API、Azure HTTP trigger、EF Core 移入 `csharp/framework`，声明归属使用根包提供的回调，避免循环依赖。
- 声明可见性与闭包发射移入 `declarations`，剪枝遍历移入 `syntax`；根包生产文件从 25 个降至 20 个。
- 框架路由发射改用参数结构体，消除该处超过 5 个参数的接口。
- 原有测试迁移到唯一权威入口；pipeline 既有 C# 全图快照摘要不变。该摘要仅覆盖其既有样例，不能代替完整框架图对比。
- 新增遍历的兄弟节点保留、子树剪枝和空树回归。

本阶段未新增词法生产器，未启用 C# resolver 词法查询，未更新分析版本。

## 已执行验证

结构拆分后的第一轮 JSON 完整模式统计：

| 包 | 通过测试及子测试 | 失败 | 跳过测试 | 包耗时 |
| --- | ---: | ---: | ---: | ---: |
| C# 根包 | 252 | 0 | 0 | 2.558s |
| pipeline | 115 | 0 | 0 | 3.974s |
| calltarget | 371 | 0 | 0 | 0.393s |

当时三个新子包没有独立测试文件，JSON 包级事件标记 skip，未算作通过。新增 syntax 测试及参数结构体调整后的验证另行记录，不能套用本表计数。

定向 indexer 完整模式通过，包耗时 9.067s，覆盖 C# 路由同一行归属、Azure trigger、接收者、别名、读写、闭包隔离、重载、数据流、配置、PubSub 和跨语言真值矩阵。不是 indexer 整包或工作区整体验收。

首次结构拆分后的相关 race 与 vet 通过。使用 coverpkg、按源码块合并多测试二进制的覆盖结果：根包 90.1%、declarations 94.4%、framework 90.9%、syntax 83.3%。syntax 当时未达到 90%，后续已补测试，需重新核验；不能用总计 90.3% 代替逐包门槛。

## 语义矩阵起点

| 类别 | 已核对的规范约束 | C2 必须验证 |
| --- | --- | --- |
| 参数、局部变量、局部函数 | 声明空间与作用域分开表达，不能共用文件级名字表 | 声明前引用、同名冲突、嵌套可调用体、局部函数前向调用与递归 |
| 初始化与捕获 | 确定赋值独立于名字可见性；局部函数确定赋值涉及调用点 | 初始化中读取、分支赋值、捕获创建与实际调用边界 |
| 导入别名 | alias 在所属编译单元或 namespace body 生效，不是该 namespace 的普通成员 | 同名 namespace 的不同 body、类型与 alias 冲突、重复别名 |
| using 声明 | 局部 using 声明形成相应的声明空间与作用域 | using 声明与 using 语句区分、资源初始化及离开作用域 |
| 现代语法 | 本轮不假定已有语法支持等价于语义完整 | file-scoped namespace、global using、out var、解构、模式流、primary constructor |

依据：[基本概念](https://learn.microsoft.com/en-us/dotnet/csharp/language-reference/language-specification/basic-concepts)、[语句](https://learn.microsoft.com/en-us/dotnet/csharp/language-reference/language-specification/statements)、[变量与确定赋值](https://learn.microsoft.com/en-us/dotnet/csharp/language-reference/language-specification/variables)、[文件级 namespace 提案](https://learn.microsoft.com/en-us/dotnet/csharp/language-reference/proposals/csharp-10.0/file-scoped-namespaces)。该表是后续独立预期与真实 AST 样例的依据，尚不是支持清单。

## 未收口

最终代码状态：C# 根包、syntax、pipeline、calltarget 的完整 race 回归通过，耗时分别为 4.852s、1.212s、16.746s、2.929s；declarations/framework 无独立测试文件，不计为独立测试通过。C# 全子包 vet 及 parser/codeindex 的 diff 检查通过。

补测后 syntax 独立包覆盖率为 100.0%（0.166s），对应覆盖率缺口已关闭；其他包仍需在 C1 收口时复核最终覆盖率。

1. 补全真实 tree-sitter 字段、独立预期样例及完整声明/查找类别矩阵。
2. 完成 C1 结构限制审计及框架完整结果对比；继续清理既有超参数、嵌套和注释问题。
3. 验证新增子包逐包覆盖率，补足直接单元测试。
4. C2 已开始；继续补全事实与边界，再完成 C3 消费迁移、C4 双后端生命周期验收，之后进入 Rust。

## C2 基础事实接入

- 新增 `parser/languages/csharp/lexical`，公开 API 为 `Build(root, source)`。依赖方向为 C# 入口 → 本包 → `basetypes`、公共 `modelutils/lexical` 与 tree-sitter；不反向依赖入口，也不另建查询或编码实现。
- 参数、局部变量、字段、方法重载、局部函数、类型、类型参数与别名保留精确声明位置。局部变量整块占位，初始化前返回 `uninitialized`，不回退外层字段；out 参数同样区分占位与初始化。
- 处理可调用体、嵌套块、for、using 语句、catch 和 foreach。foreach 的集合表达式在目标变量作用域外查询；局部函数捕获使用 deferred 边界，不把未来赋值提前认定为已初始化。
- 表达式类别与类型类别分开记录。继承和 partial 的外部成员不确定性放在自有成员之后；保留重载的附加声明位置，不选取唯一重载。
- namespace body 与编译单元别名隔离。文件级 namespace 支持外层及内层别名分层，内层同名别名选择自身声明。普通 using 的外部不确定性不遮蔽显式别名和本地声明。
- `ExtractNodes` 调用 Build 和公共 Prepare，现有 pipeline 将快照写入文件节点。空文件返回合法空快照；不完整语法和未支持语法返回诊断及 unknown。
- 直接赋值完成后初始化选定的唯一槽位，声明收集与写入选择分两步，防止声明前写入回退到外层同名变量。分支、循环、复合赋值和跨可调用体写入返回 unknown；成员写入不初始化同名局部变量。新增独立查询验证读取右侧、out 参数直接赋值和嵌套槽位隔离。
- 仍未完成：global using 的跨文件环境、属性与记录、模式与 out var、解构、switch、fixed，以及精确分支合并；构造器初始化器、默认参数、预处理和转义标识符保守诊断。此处没有声称这些语法已获得精确支持。
- 尚未迁移 `typeEnv`、接收者及别名 AST 选择器；calltarget 尚未启用 C# 权威过滤。不能将基础快照接入计作 C3 完成。
- C# extractor revision 从 34 更新为 35，增加旧身份拒绝测试；公共 parser、resolver 和词法格式未变。
- 新增图谱加法验证：移除文件节点新增的词法元数据后，C# 原有节点和边摘要仍等于旧基线。完整快照摘要仅因新增元数据更新。
- 赋值实现后的独立包完整测试覆盖率 92.0%（0.312s），最终验证见下方。C# 全子包、pipeline、公共词法查询、analysiscontract 和 calltarget 完整普通回归通过；相关 indexer 定向回归通过（9.483s），不代表 indexer 整包或全工作区验收。

### 本轮最终检查

- 完整 race 回归通过：C# 根包 4.615s、lexical 1.122s、syntax 1.261s、pipeline 15.904s、公共 lexical 1.561s、analysiscontract 1.326s、calltarget 2.772s。declarations/framework 没有独立测试文件，不计作独立测试通过。
- 新增 lexical 独立 race 覆盖率 92.0%（1.252s）；未以该数值替代其他包的覆盖率，也未据此宣布 C4 达标。
- C# 全子包、pipeline、公共 lexical、analysiscontract 的 vet 通过；parser/codeindex 的 diff 检查通过，仅有已有工作区的换行格式提示。
- 本轮均未使用 short。后续仍须补全 C2、迁移 C3，并执行 C4 双后端生命周期和完整验收；其他四语言尚未实施。
- 最后补充 pipeline 文件快照解码断言：持久化后查询仍选择第 1 行第 41 列的局部声明，且旧图谱摘要保持一致。该测试及重复提取摘要的定向 race 回归通过（1.714s）；最终相关 indexer 定向回归通过（9.250s）。
