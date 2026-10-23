# Go 词法作用域首批实施验收记录

日期：2026-10-23。范围：词法作用域方案的批次一（B0＋P0＋P1）。

结论：首批实施及相关测试完成；Python、JS/TS 与最终完整工作区验收继续按后续批次推进。

## 1. 实施内容

- `parser/basetypes/lexical_facts.go` 定义文件内作用域、绑定、可见性、初始化与四状态查询；分析 `ScopeID` 与文件内作用域 ID 分离。
- `parser/modelutils/lexical` 负责唯一校验、查询和 codec；拒绝非法父链、重叠兄弟范围、损坏 JSON、未知字段及尾随内容。缺失、完整空事实与不完整提取分别处理。
- Go 适配包以标准库 AST 提取事实，不加载依赖或执行类型检查；保留 Tree-sitter 的既有图谱产出。语法损坏时发布不完整根快照，避免把恢复位置当作完整事实。
- 声明结束后生效，初始化右侧查询外层名字；同层短声明保留已有绑定。覆盖 if/else、for/range、switch/type switch、select、闭包、参数、返回值、局部类型/常量和泛型接收者类型参数。参数值的范围从函数体开始，不能遮蔽签名中的数组长度表达式。
- Go 裸调用、导入别名可见性、接收者类型和参数声明选择共用事实查询，移除旧声明位置猜测。类型推断特有的表达式处理继续留在语言包。
- 文件节点保存不可变 JSON 字符串，复用 Memory/SQLite、clone、projection、影子发布与增量事务通路；无数据库迁移。
- resolver 每个会话加载一次事实，按分析作用域、规范化文件及同包目录隔离。事实缺失不能证明内置可见；未知状态保留候选与排除诊断。事实变化后清理旧遮蔽标记，保留强 LSP 证据保护。
- 契约版本：Parser **33**、Resolver **35**、Go extractor **56**；ImportSemantics 保持 **6**，Kotlin 保持 **17**。

## 2. 回归矩阵

复用 fixture 仅位于 `vulndemo/others/builtin-binding/go-lexical` 和 `go-lexical-package`。前者包含 36 个逐行状态标记（17 个无绑定、19 个已绑定）；测试独立读取预期，核对位置、目标、来源、解析状态和词法证据。

Memory 和 SQLite 均覆盖：

1. 全量索引、两次重复 ResolveAll、未修改文件重索引，比较完整标准化调用边。
2. 改名、恢复、移入兄弟块、再次恢复，逐步对照重新全量索引。
3. 保持调用文件不变，修改同包声明、恢复、再次修改、删除声明文件并恢复，逐步对照重新全量索引。
4. 文件事实持久化；内存图实际克隆、SQLite 实际关闭重开后重新解析，结果保持一致。
5. 相同文件路径但不同分析作用域不互相污染；损坏事实报错；事实改变后无需重解析调用文件即可清理旧遮蔽证据。
6. 未知事实下保留兼容源码候选与 arity 排除原因，不生成确定调用；强证据与原内置候选诊断继续回归。

## 3. 测试命令与结果

运行环境：Windows PowerShell，`CGO_ENABLED=1`，PATH 包含 `C:\mingw64\bin`。稳定缓存为 `C:\Users\windows\AppData\Local\go-build` 与 `C:\Program_Base\gopath\pkg\mod`，未创建临时仓库缓存。

以下 Go 命令均通过 `rtk proxy` 执行。日志保存于 `%TEMP%`，本批最终日志统一使用 `accepted` 后缀；无 `-short` 的命令均为完整相关范围，使用 `-count=1`。

| 范围 | 命令 | 结果 |
| --- | --- | --- |
| parser 全包 | `go test ./... -count=1` | 89 个有测试包通过；日志 `mgcodesec-lexical-parser-accepted.log` |
| parser 相关包 race/覆盖率 | `go test -race -coverprofile <TEMP>/mgcodesec-lexical-accepted.cover ./modelutils/lexical ./languages/golang/lexical ./languages/golang ./pipeline -count=1` | 通过；日志 `mgcodesec-lexical-parser-race-accepted.log` |
| CodeIndex 完整相关包 | `go test ./resolver/calltarget ./indexer ./analysiscontract ./graph/graph_memory ./graph/graph_sqlite -count=1` | 5 包通过，indexer 238.546 秒；日志 `mgcodesec-lexical-codeindex-accepted.log` |
| 核心短模式 race 与耗时 | `go test -short -race -json ./resolver/calltarget ./indexer -run 'TestGoLexical\|TestUnknownLexical\|TestMissingLexical\|TestLexicalFiles\|TestChangedLexical\|TestBindingMatrix' -count=1` | 116 项测试/子测试通过，0 跳过；日志 `mgcodesec-lexical-short-race-accepted.json` |
| calltarget 全包 race/覆盖率 | `go test -race -coverprofile <TEMP>/mgcodesec-lexical-calltarget-accepted.cover ./resolver/calltarget -count=1` | 通过；日志 `mgcodesec-lexical-calltarget-race-accepted.log` |
| parser 相关 vet | `go vet ./modelutils/lexical ./languages/golang/lexical ./languages/golang ./pipeline` | 通过 |
| CodeIndex 相关 vet | `go vet ./resolver/calltarget ./indexer ./analysiscontract ./graph/graph_memory ./graph/graph_sqlite` | 通过 |
| 格式检查 | parser、codeindex、vulndemo 各执行 `git diff --check` | 通过 |

覆盖率：共享查询包 **98.1%**，Go 适配包 **95.5%**，Go 解析包 **90.0%**，pipeline **80.5%**。新增能力包均超过公共规范 80% 门槛。

calltarget 整包覆盖率 **71.2%**，仍存在历史覆盖率缺口；本批新事实文件 `lexical_facts.go` 为 **84.6%**，遮蔽决策文件为 **97.6%**。没有把关键文件覆盖率等同于整包已达标。

JSON 耗时记录中，`TestBindingMatrix` 为 34.17 秒，`TestGoLexicalBlockMutations` 为 13.57 秒；两者是必要的调用绑定门禁，因此保留在短模式，具体耗时包含当时的并行测试负载。

核心回归在短模式中保留，不因涉及增量、SQLite 或 race 而跳过；这些测试直接约束调用绑定正确性。完整四模块工作区脚本、其他语言覆盖率及前端最终门禁留给 P4，本记录不把历史验收当作本批结果。

## 4. 结构及边界

- 依赖方向为语言适配/解析入口 → 公共事实查询 → basetypes；CodeIndex 消费公共事实，无反向依赖。相关包编译与 vet 通过，未引入循环依赖。
- 新增共享查询包与 Go 适配包各 2 个生产文件，calltarget 共 19 个生产文件。本批修改的生产文件均低于 500 行；Go 语言文件最高 400 行，handler 为 385 行。
- Go 根包现有 53 个生产文件的历史超限没有扩大；calltarget 另有未修改的历史超长文件，本批不宣称已清理全部历史规模问题。
- 旧 `sourceBindingBeforeCall`、`goBindingVisibleAt`、`goDeclarationBindsName`、`goVarSpecBindsName` 生产入口已移除。保留的范围工具服务于类型/框架特有推断。
- 函数值没有足够可调用证据时保持未解析；dot import、未分类默认 import、语法不完整及未知坐标保持保守状态。动态执行与路径敏感初始化推断不在本批范围。
- P0 当前提供 Go 所需基础契约；Python 重定向、JS/TS 初始化及 TS 值/类型名字空间随 P2/P3 扩展，不提前宣称完整多语言建模。
- 方案尚未全部实施，文件名不增加 `[已实施]`；本批未执行提交。

## 5. 基线与既有改动

| 仓库 | 本批开始时 HEAD |
| --- | --- |
| root | `3c386e37433fe00689ebe6e9e1766391e69a57b3` |
| parser | `6ae2b8c6d809eb4cfd2724e73c647da8fc9f0755` |
| codeindex | `8a2776d57686ce0ba20b474bdc2e0b847928996d` |
| vulndemo | `b86a30eacf46d55f411dcc4dca077ba8b24f0863` |

上一轮 Go 分组形参、Kotlin 重载、跨语言内置绑定修复及其测试/fixture/验收文档已处于未提交状态，本批保留这些改动。根仓库 mgsast 指针差异来自外部文档提交，其内部工作区保持原状。
