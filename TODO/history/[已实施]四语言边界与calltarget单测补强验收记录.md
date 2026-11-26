# 四语言边界与 calltarget 单测补强验收记录

日期：2026-10-23。状态：第一批定向及全工作区验收通过，已收口；后续语言按独立批次继续实施。

关联：[总规划]([已实施]词法绑定实施分析与后续任务规划.md)、[后续语言批次]([已实施]Kotlin与其余语言词法绑定分批实施.md)。本轮未提交，保留此前工作区变更。

## 1. 实际发现与修复

| 问题 | 失败复现 | 修复及反例 |
| --- | --- | --- |
| JS/TS 括号写入遗漏 | `(parseInt)=replacement` 后错误 absent | 共享 patternTargets 识别括号、rest、解构及实际 grammar 接受的 TS 擦除包装 |
| 全局属性目标遗漏 | 括号及 rest 中的 globalThis 属性写入后错误 absent | 与普通名字复用目标形状分类；全局对象身份与槽位写入仍由既有消费者处理 |
| 默认值右侧误写入 | `({value:other=globalThis.parseInt}=source)` 后错误 unknown | 仅遍历解构 value/assignment left；右侧读取保持 absent |
| Python pattern 标签误绑定 | `case C(len=other)` 不影响完整性，但查询错误选择 len 变量 | keyword_pattern 只提取值模式；捕获 len、标签 len 和 qualified value 分别建立预期 |

TS wrapper 初轮的 `parseInt!=replacement` 实际是 binary_expression，属于测试拼接错误；改为带空格的 `parseInt! = replacement`，并断言真实 assignment_expression 后验收。未为错误语法增加生产特判。

## 2. 测试补强

- 四语言独立查询断言包含 State、Kind、名字、声明行列、Deferred、Dynamic，并核对声明处源码。Python directive 矩阵另检查完整诊断、非法输入 unknown 和 nonlocal 声明身份。
- JSTS 保留 JS/JSX/TS/TSX 配对；TS/TSX 检查 non-null/as/satisfies，TS 另检查 angle-bracket assertion，先验证 grammar 再验证查询。
- calltarget 单测覆盖快照读取批次、缺失 ID、取消、receiver typed/value-flow/return-flow/cycle、Java 返回链及继承、重载前置证据、目录精确命中、arity 拒绝、启发式回退来源、隐式导入根和词法上下文缺失。
- 复用 vulndemo review fixture 和原有双存储入口，执行真实写入替换、恢复、删除、重复 ResolveAll、Memory clone 与 SQLite reopen，比较独立状态预期和完整调用边 JSON。
- 核心增量测试超过十秒仍保留在短模式，因为其验证确定性的持久化、增量及调用绑定正确性。

## 3. 定向验收证据

所有 Go 命令先加载 `script/go-workspace-environment.ps1` 并初始化固定 workspace 环境；GOCACHE=`gobuild`、GOMODCACHE=`gomod`、CGO=1、根 go.work。

| 范围 | 实际结果 |
| --- | --- |
| calltarget 独立 race 单测 | 3058/3822，80.01046572475144%；初始独立覆盖率 2716/3822，71.06227106227106% |
| 共享 lexical race | 289/296，97.63513513513513% |
| JSTS race | 475/496，95.76612903225806% |
| Go lexical race | 148/155，95.48387096774194% |
| Python lexical race | 399/424，94.10377358490567% |
| 核心 indexer 短模式 race JSON | 11 项测试及子测试通过，0 fail、0 skip，包耗时 30.806 秒 |
| 增量与生命周期 | Persistence 27.42 秒、Lifecycle 2.16 秒，通过 |
| diff 格式检查 | parser/codeindex/vulndemo 的 `git diff --check` 退出码均为 0 |

命令范围：

```text
go test ./resolver/calltarget -race -count=1 -coverprofile <TEMP>/mgcodesec-boundary-calltarget-final2.cover
go test ./modelutils/lexical ./languages/langutils/jsts ./languages/golang/lexical ./languages/python/lexical -race -count=1 -coverprofile <TEMP>/mgcodesec-boundary-parser-final3.cover
go test ./indexer -run TestLexicalReview -race -short -count=1 -json
```

日志位于系统 TEMP：`mgcodesec-boundary-calltarget-final2.log`、`mgcodesec-boundary-parser-final3.log`、`mgcodesec-boundary-indexer-final4.json`。组合覆盖率没有替代 calltarget 独立口径。

## 4. 第一批最终验收

首轮 `script/go-test-workspace.ps1 -CountOne` 已完成四模块编译、前端、架构检查及 parser/semantic 完整测试与 vet，随后因补查确认包装全局对象 `(globalThis).parseInt` 的遗漏而主动中断，不能算最终通过。修复复用 patternTargets 识别包装后的对象，补充普通对象和局部遮蔽反例，并纳入真实增量编辑。

修复后的最终 `script/go-test-workspace.ps1 -CountOne` 退出码 0，`WORKSPACE_TEST_RESULT=PASS`，总耗时 1204.47 秒。四模块编译、前端构建、架构及诊断契约检查、完整测试与 vet、12 项语言覆盖率门禁全部通过。测试包分别为 parser 90、semantic 25、codeindex 109、mgsast 187，合计 411；完整测试与 vet 阶段分别耗时 129.37、35.02、318.94、277.59 秒。

总日志：系统 TEMP 下 `mgcodesec-boundary-workspace-final2.log`；模块日志目录 `mgcodesec-22b2f22475f04c71843304eee9d9df5a`。语言覆盖率按整数语句核验全部不低于 90%，例如 Go 4302/4778、Python 2650/2943、JavaScript 1643/1823、TypeScript 3389/3762。此结果是当前第一批代码的完整模式验收，不以短模式代替。

本批仅递增受影响 extractor revision：Python 50、JavaScript 14、TypeScript 101；共享序列化格式及 resolver 生产规则未修改。语言根包未增加生产文件，共享与适配包沿用既有依赖方向。

Kotlin 和其他语言仍待各自批次实施及验收，不能依据本记录宣称全部语言完成。
