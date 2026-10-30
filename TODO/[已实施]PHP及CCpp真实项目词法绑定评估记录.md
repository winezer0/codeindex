# PHP、C、C++ 真实项目词法绑定评估记录

2026-10-25 最新结果见 [C++ 自定义类型关联验收]([已实施]Cpp自定义类型声明定义关联实施方案.md)：32 处真值全部命中正确候选，额外候选 5，截断 24→0，6 处 clone/equality 完整候选身份与双存储生命周期通过，425 包完整门禁通过。下文保留历史记录；虚方法调用仍可为 unresolved 多候选。

2026-10-25 最新结果见 [C++ 声明/定义关联验收]([已实施]Cpp声明定义关联与候选截断治理方案.md)：32 处冻结真值全部命中正确候选，截断从 104 降至 24，425 包完整门禁通过。以下保留历史基线。

2026-10-25 后续修复见 [C++ 导出宏与 C# 三处 unknown 验收记录]([已实施]Cpp导出宏与CSharp三处unknown修复方案.md)。下文保留修复前基线；导出注解恢复后，15 处目标声明缺口已消除，两处默认参数的实现身份缺口继续单列，最终完整门禁已通过，详情以新记录为准。

日期：2026-10-24。Q3–Q5 基线已形成；最终 workspace 验收结果另见汇总记录。上游源码保持冻结，来源、许可、commit 和文件哈希以 `vulndemo/others/lexical-real-projects/samples.json` 为准；未运行上游编译器，未安装项目依赖。

## 独立真值与范围

| 语言 | 样本 | 位置数 | 正确确认 | 包含真值的候选 | 声明缺失 | unknown | 错误确认 / Calls 缺失 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| PHP | psr-log 3.0.2 | 8 | 0 | 8 | 0 | 0 | 0 / 0 |
| C | TinyCThread v1.1 | 34 | 0 | 34 | 0 | 0 | 0 / 0 |
| C++ | TinyXML2 10.0.0 | 32 | 0 | 15 | 15 | 2 | 0 / 0 |

真值分别保存于 `php_truth.json`、`c_truth.json`、`cpp_truth.json`，记录调用源码锚点、调用者和目标声明。逐位置核对 parser 原始 Calls 与索引后的主边；候选命中不算确定绑定。以上是定向样本，不能用于推算项目总体准确率。没有确定确认结果的三个样本，其确定绑定准确率为 N/A，不能报告 100%。

PHP 的 8 处是全部生产调用，均为 `LoggerTrait` 的 `$this->log` 虚调用。比较的是 trait 抽象声明槽位，不是唯一运行时实现；静态唯一实现召回率的分母为空。每处另有接口和 NullLogger 身份，共 16 个额外身份；这些不直接等同于错误运行时目标。小项目不足 30 处已全量披露，不重复抽样。

C 的 34 处由 32 处上游测试调用及 2 处生产内部调用组成，测试文件显式纳入。34 个额外候选分别是头文件原型与实现的另一声明身份，属于同一逻辑符号的多声明，不能直接按 34 个错误实现计算。预处理器的平台分支没有被编译配置裁剪，Windows/POSIX 事实同时保留；本次不评估函数指针运行时目标的完整召回。

C++ 的 32 个静态源码目标均保留。15 处头文件目标因 `class TINYXML2_LIB ...` 导出宏未展开而进入语法恢复，成员被错误地恢复为顶层函数或未提取，按 `declaration_missing` 单列，仍占静态目标召回分母；不能替换成系统产生的顶层函数。另 2 处为 tinyxml2.cpp:874 和 :1485 的 `StrPair::SetStr` 调用：源码调用一个参数，默认 flags 来自头文件，而实现声明需要两个参数；恢复后的头文件不能提供完整默认参数和成员证据，未保留正确候选。这些是静态召回缺口，不归为合理动态调用。可静态唯一调用的确定召回为 0/32；候选包含真值为 15/32。宏预处理、完整重载、模板实例化、继承及 ADL 不是本轮承诺的新增语义，保留为明确能力缺口。

初始使用短类型名，随后修正为 PHP 的 canonical namespace 类型名和 C++ 的 `tinyxml2::...` 类型名；只修正序列化身份，不改变源码目标、位置或样本数量。

## 已修复的实现缺陷

| 问题 | 真实触发 | 根因与修复 | 核心回归 |
| --- | --- | --- | --- |
| PHP trait 方法及调用者丢失 | LoggerTrait.php 的 8 处 log 调用 | trait 只产生类型；复用既有成员提取入口 | `TestTraitMembersRetainExactOwnership` |
| C thrd_create 的 9 处调用无候选 | test/test.c 的创建线程调用 | `void *arg` 被当成裸 void，实参数量从 3 错算为 2；仅无 declarator 的 void 才表示空参数列表 | `TestVoidPointerParametersCountAsArguments` |
| C++ 头文件触发 panic | tinyxml2.h 的匿名 enum 与导出类宏 | 语法恢复产生空的 missing name；拒绝缺失 token，保留真实枚举项 | `TestRecoveredEnumDeclaratorRejectsMissingNames` |
| C++ 局部类方法的 local 有两个 owner | xmltest.cpp:2603 的 acceptResult | 外层 main 流遍历进入嵌套方法；按 callable 边界停止，方法自行生成事实 | `TestLocalClassMethodOwnsItsLocals` |
| C++ 返回指针/引用的定义未提取 | tinyxml2.cpp:212 ParseText 等 | 查询只覆盖直接 function_declarator；补齐 pointer/reference 包装 | `TestPointerReturnDefinitions` |

不通过排除 xmltest.cpp 隐藏归属错误。实际 C++ 索引处理 76 个文件，包括上游测试和资源文件；`ExcludeTests=true` 并不识别所有上游自定义测试文件名。PHP 处理 8 个文件，C 处理 4 个文件，均无失败文件。

## 候选成本及验证

| 语言 | 全图 Calls | 候选总数 | 候选 metadata 字节 | 单边候选上限 | 本次索引秒 |
| --- | ---: | ---: | ---: | ---: | ---: |
| PHP | 8 | 24 | 11240 | 3 | 约 0.15–0.24 |
| C | 121 | 76 | 33808 | 2 | 约 0.28–0.30 |
| C++ | 5848 | 4550 | 1923963 | 8 | 约 52–56 |

全图指标涵盖定向真值之外的边，不能当准确率。三组候选冲突和截断均为 0。耗时为开发环境实测，非冷 OS 缓存基准；持久化与峰值内存见成本记录。

复现：先在 workspace 根加载 `script/go-workspace-environment.ps1` 并调用 `Initialize-WorkspaceGoEnvironment`，然后在 codeindex 运行 `go test ./testdata-indexer -run TestIndexer_RemainingRealProjectTruth -count=1 -json`。固定使用根目录 gobuild/gomod 缓存。

parser 的 C、C++、C++ lexical、PHP 整包 race 已通过；六语言核心词法生命周期测试通过。parser contract 48、C 6、C++ 23、PHP 37，resolver 保持 47。旧分析契约拒绝回归已补充，已有图需重建，不迁移。
