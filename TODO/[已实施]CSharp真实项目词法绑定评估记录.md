# C# 真实项目词法绑定评估记录

2026-10-25 后续修复见 [C++ 导出宏与 C# 三处 unknown 验收记录]([已实施]Cpp导出宏与CSharp三处unknown修复方案.md)。下文保留本批历史基线；新修复已使三处调用保留正确目标候选，最终完整门禁已通过，详情以新记录为准。

日期：2026-10-24。范围：后续清单 Q1，Dapper 独立真值、初始基线及评估暴露的有限生产缺陷修复。六语言完整质量评估尚未完成，Java 依赖类型方案继续暂缓。

关联：[任务清单]([已实施]六语言真实项目词法绑定质量评估方案.md#8-后续任务清单2026-10-24-整理)、[前批记录]([已实施]六语言真实项目评估首批记录.md)。本批修改尚未提交。

## 1. 输入、配置和真值

固定 Dapper 2.1.66，commit `bd4f75b512de3e00f2c2631d5309961a1ecfea23`，Apache-2.0。复用原始完整快照及许可证，不修改上游字节或哈希；本批索引入口为快照中的 `Dapper/`，包含 51 个 C# 源文件，不索引上游测试、benchmark 或其他项目。

[csharp_truth.json](../../vulndemo/others/lexical-real-projects/csharp_truth.json) 在首次索引对比前固定 35 个源码位置，独立指定调用者、表达式锚点及目标声明的文件/行/类型/方法。覆盖 DefaultTypeMap、StructuredHelper、TableValuedParameter、DataTableHandler、SqlDataRecordListTVPParameter、CommandDefinition、TypeDeserializerCache 和 SqlMapper；包含构造函数内调用、跨文件静态调用、扩展方法、泛型及重载区分。

这是一组定向内部调用样本，不是随机样本，不能外推为整个 Dapper 或 C# 的准确率。using 别名、同名遮蔽的独立对照、反射、平台条件分支、运行时接口实现和真实 source-to-sink 链未在本组得到全面评估，后续由 Q6/Q7 补齐。

例如 `SqlMapper.TypeHandlerCache.cs` 第 23、31 行经 `ITypeHandler` 调用 Parse/SetValue，运行时实现未静态唯一确定，不混入这 35 个静态唯一目标。StructuredHelper 返回的委托调用也与 GetUDT/GetTVP 本身的静态方法调用区分。没有将接口声明或任一实现当成唯一运行时目标。

复用 `newTestdataIndexerConfig`、`indexerRunWithConfig` 和 `resolver.SummarizeResolutionMetrics`：Memory、单 worker、ExcludeTests=true，关闭 LSP/SCIP/semantic。共享位置/目标/候选校验从 Java 测试移至 `real_project_truth_test.go`，按语言注入 extractor，没有新增生产包或第二套评估规则。原始 Calls 同时核对源码位置和方法名，避免嵌套调用位置重合掩盖漏边；目标采用完整节点 ID，声明行优先使用已有精确名字位置，支持属性标记先于方法声明的情况。

CodeGraph explore 报告无可用索引，使用 rg，未初始化索引。已确认本机 SDK 8.0.422、10.0.301；上游要求 SDK 9.0.101 并允许 latestMajor，C# 13，目标 net461/netstandard2.0/net8.0。本批未还原 NuGet 或编译完整上游项目；真值来自源码独立审阅，不能将 SDK 存在描述成项目编译通过。

## 2. 发现和修复

### 2.1 接口继承导致整文件失败

首次评估 failed=3：`SqlMapper.IParameterCallbacks.cs`、`SqlMapper.IParameterLookup.cs`、`WrappedDataReader.cs` 的接口继承被输出为 `implements`，共享语义契约拒绝 interface 作为 implements 起点。

修复在现有 C# container relation producer：接口基类型全部生成 `extends`，目标种类为 interface；类的既有关系处理不在本项扩大修改。没有放宽共享契约接受错误的 implements。独立常量回归覆盖单接口、多接口和嵌套接口；修复前均失败，修复后通过。

### 2.2 构造函数中的调用遗漏

接口修复后，35 个位置中仍有 3 个 Calls 缺失：DefaultTypeMap 第 25、26 行及 CommandDefinition 第 93 行。根因是构造函数节点缺少精确声明标记，现有函数体索引无法为其选择 owner。

在既有 constructor producer 调用统一 `stampCSharpDeclaration`，复用原有函数体和归属选择，不新增名称回退。独立常量回归核对同一行两个构造重载及静态构造函数的完整 owner/目标 ID；修复前失败，修复后通过。三个真实位置的原始及索引 Calls 均恢复，保守候选不冒充唯一确认。

### 2.3 语法恢复产生错误实参数量

`SqlMapper.cs:309` 只有一个实参，但语法恢复将 `Dictionary<Type, TypeMapEntry>` 的泛型逗号解释成两个实参，曾只保留第 3228 行两参 SetTypeMap，遗漏第 312 行正确的一参目标。

在现有 C# function_shape 中新增唯一的 `csharpArgumentArity` 适配：实参子树有语法错误时返回未知数量，完整语法继续委托共享 arity 计数。调用发射、返回类型推断及数据流调用目标的五个入口统一使用该适配；未修改其他语言的计数规则。没有从原始字符串重新切分参数，也没有针对 Dictionary 或 SetTypeMap 特判。

独立常量回归验证普通一参调用与泛型初始化器均不能凭恢复语法产生精确两参数量。真实位置现在同时保留正确目标及一个额外候选；它仍是候选，不是确认结果。语法支持问题本身未修复。

parser contract 45→46，C# extractor 36→37；Java extractor 34、resolver 47、lexical wire 8、import semantics 9 不变。旧索引需重建，不提供迁移或兼容；新增立即前版拒绝测试。

## 3. 修复后的初始基线

| 指标 | 结果 |
| --- | ---: |
| 固定源码位置 | 35 |
| 原始 Calls 保留 | 35/35 |
| 正确唯一绑定 | 6 |
| 候选集合 | 26 |
| 候选包含正确目标 | 26/26 |
| 额外候选总数 | 3 |
| 未获得正确目标的 unknown | 3 |
| 错误唯一绑定 / 缺失 Calls | 0 / 0 |
| 本组唯一绑定准确率 | 6/6 = 100% |
| 本组静态唯一目标召回率 | 6/35 = 17.14% |
| 正确目标可达（确认或候选） | 32/35 = 91.43% |

候选可达率不能代替唯一绑定召回率。准确率分母只有 6，样本较小且定向选择，不能据此宣称整体高准确率。

本次单次索引 11.456s，51 个文件，failed=0、skipped=0。仍有 NRT.cs 和 SqlMapper.cs 两个文件的语法解析诊断，文件未被丢弃；failed=0 不表示全部语法被正确解析。SqlMapper 包含条件编译及上面的泛型初始化器恢复现象；诊断项应后续逐项确认，不自动归类为可忽略。

复用全图指标：1904 条 Calls，842 条候选边、1570 个候选，最大单边 10；候选 metadata 共 840664 字节、单边最大 4036 字节，候选截断边 6、冲突边 0。这些分母不是上面 35 个源码 Calls。现有摘要只统计显式状态，漏列 15 条 unspecified，没有使用已有 `EffectiveEdgeResolutionState` 的 canonical 端点回退，因此不据其分项和计算全图准确率或召回率。后续统计完善应复用该摘要入口及公共状态解释函数。本组确认统计按完整主目标 ID 对照独立声明，不能直接套用摘要的 resolved 数。

这里是 Memory 基线，尚无 SQLite 成本、冷启动峰值内存或安全规则召回结果。冻结代码后的完整验收与覆盖率以第 5 节为准。

## 4. 剩余缺口和优先级

| 优先级 | 位置/问题 | 当前判断与后续动作 |
| --- | --- | --- |
| P1 | TableValuedParameter.cs:45 `table.GetTypeName()` | 源码唯一目标是 SqlMapper.cs:4044 的扩展方法，当前 unknown，无正确候选；后续补充接收者及扩展方法证据，不按名字确认 |
| P1 | SqlMapper.TypeDeserializerCache.cs:142、151 | 目标分别为外层部分类型 SqlMapper.cs:36、3309 的私有静态方法；当前 unknown，需复核嵌套类型访问及跨 partial 声明身份，不能泛化放宽 private 可见性 |
| P2 | 大量 partial/导入/继承相关 unknown | 已量化本组 26 个正确候选；后续按源码和已有事实区分可证明缺口与真正信息不足，不把保守结果全部判成实现正确 |
| P2 | 三个额外候选 | TableValuedParameter.cs:34、DataTableHandler.cs:14 的同名 Set 及 SqlMapper.cs:309 的 SetTypeMap 重载；需进一步类型证据，候选保留不计误确认 |
| P2 | 两个语法诊断文件、6 条全图候选截断边 | 属于后续语法完整性和候选成本评估项；本组未核对的源码仍可能有漏边，不使用 35/35 推断全项目完整 |

这些剩余能力缺口不在本次基线测试中伪装为已修复。回归门禁要求零错误确认、零 Calls 缺失、至少 6 个正确确认、全部候选包含真值、至少 32 个正确目标可达、额外候选不超过 3；阈值用于防止既有基线退化，不是完整语义能力验收。

## 5. 验证与状态

已完成：三个核心修复相关独立回归通过；C# 整包 race 5.747s、analysiscontract 整包 race 1.249s 通过；Java 复用共享测试后仍为 31 个正确确认和 5 个正确候选。旧版本拒绝测试通过。

初始化根仓库规定的 Go 环境后，在对应 module 执行：

```powershell
# parser
go test -race ./languages/csharp -count=1
# codeindex
go test -race ./analysiscontract -count=1
go test ./testdata-indexer -run 'TestIndexer_(CSharp|Java)RealProjectTruth|TestRealProjectSnapshots' -count=1 -json -timeout=15m
```

真实项目评估属于非必要长集成测试，short 模式明确跳过；三个核心生产修复回归不因耗时而跳过。完整模式下测试必须实际执行。

本批最终完整门禁 `script/go-test-workspace.ps1 -CountOne` 已通过：退出码 0，`WORKSPACE_TEST_RESULT=PASS`，耗时 1435.38 秒，未使用 Short 或跳过参数。前端构建、四模块编译、完整测试及 vet、架构/诊断/覆盖率契约检查和实际语言覆盖率门禁全部通过。

| 模块 | 通过的测试包数 |
| --- | ---: |
| parser | 103 |
| semantic | 25 |
| codeindex | 110 |
| mgsast | 187 |
| 合计 | 425 |

六语言根包覆盖率：Java 1495/1641（91.10%）、C# 1721/1906（90.29%）、Rust 1850/2050（90.24%）、PHP 2144/2379（90.12%）、C 912/1008（90.48%）、C++ 1755/1949（90.05%）；其余语言门禁同样通过。覆盖率用于回归检查，不代表真实项目绑定准确率。

本机测试日志目录：`C:/Users/windows/AppData/Local/Temp/mgcodesec-031a4a9b0a49498da2ddf154df495e31`；编译日志目录：`C:/Users/windows/AppData/Local/Temp/mgcodesec-24eae45bf05a48269b399fcfa1a2a325`；覆盖率原始文件：`C:/Users/windows/AppData/Local/Temp/mgcodesec-coverage-e809740fdcca40b594249f276f861ab7.out`。包数按去除 BOM 后的日志统计，避免遗漏首行。

临时辅助日志：`csharp-real-project-first.jsonl`（失败复现）、`csharp-real-project-fixed.jsonl`（仅接口修复）、`csharp-real-project-baseline.jsonl`（恢复构造调用）、`csharp-real-project-final.jsonl`（三项修复后）；均位于系统 Temp。本记录及固定快照/真值是持久复现依据，不依赖临时日志长期存在。

Q1 的独立真值、初始基线、三项修复及最终验收已完成；下一项是 Rust 的 Q2。第 4 节能力缺口仍然保留，六语言整体质量评估尚未完成，Java 依赖类型专项仍按要求暂缓。
