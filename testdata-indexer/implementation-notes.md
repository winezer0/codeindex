# implementation notes

- `codeindex/testdata-indexer` 的全语言测试原本已显式设置 `EnableLSP=false`、`EnableSCIP=false`、`CrashIsolation=false`。
- 进一步排查 `codeindex/indexer3/phase2_resolve.go` 发现：即使 `EnableLSP=false`，测试流程仍会进入 `semanticMgr.EnrichAll(...)`，只是先调用 `DisableLSP()`；这意味着仍可能经过其他语义 provider 路径。
- 按用户要求仅修改 `codeindex/testdata-indexer` 相关测试/配置文件，因此未修改生产代码来短路 `EnrichAll`。
- 测试侧新增统一 helper：集中关闭 `EnableLSP`、`EnableSCIP`、`CrashIsolation`、`EnableContracts`，并通过观测日志断言没有出现 `semantic enrichment completed`，用于回归确认测试未真正启用语义增强完成路径。
- 若后续需要“从生产逻辑上彻底不进入语义增强流程”，建议在 `indexer3` 内增加基于 `EnableLSP/EnableSCIP` 的总开关短路；该变更不在本次测试侧修复范围内。
- 2026-07-18 运行 `go test ./testdata-indexer -v -count=1` 通过，并刷新 `codeindex/testdata-indexer/reports/testdata-*-indexer-result.json`。
- 按 `codeindex/indexer测试用例分析报告编写规范.md` 生成 `reports/testdata-indexer-analysis-report.md`。当前全语言测试只保存最终图结果，未保存 parser-only 快照；因此报告中除 Go resolver diff 外，其他语言的 Parser/Resolver 前后变化只能基于最终边状态、origin 和 unresolved 残留进行人工归纳，不能逐条恢复修改前 To 值。
- 分析时将 `UNRS::` 视为未解析目标；发现 `indexer_java_analysis_test.go` 内部诊断 helper 仅判断旧式 `unresolved::` 前缀，会把 `UNRS::` 误判为 resolved。
- 根据用户指定优先方向，补充 `reports/priority-analysis-java-unrs-runtime.md`。该报告进一步确认 Java 诊断测试还存在旧式 From key 匹配问题，并将 Java/Kotlin `Runtime.getRuntime().exec(...)` 错绑本地 `VulnParent.exec` 的直接根因定位为 resolver 未将 `receiver_type` 作为方法解析硬约束。
- 本次修复不引入 semantic/LSP 返回值推断；仅使用 parser 可稳定获得的显式接收者类型、链式调用根类型和标准库 builtin 表。原因是无 semantic 时无法完整恢复多态、泛型、跨模块返回值类型，过度推断会制造新的误解析。
- Java 诊断测试改为用 `basetypes.IsUnresolvedTarget` 判断 resolved 状态，并以 `SourceFile + line` 建立调用点匹配；同一行多个调用时再按目标方法过滤，避免 `Runtime.getRuntime().exec(...)` 的 `getRuntime` 与 `exec` 互相污染诊断结论。
- Java/Kotlin `Runtime.getRuntime().exec(...)` 回归断言要求不存在本地 `VulnParent.exec` 自解析边，并要求 `Runtime.exec` 解析为 builtin。测试同时修正 resolved method ID 中 `Name=exec`、`Method` 为空导致的 self-edge 漏判。
- resolver3 增加 receiver-aware 约束：带 `receiver_type` 的方法调用必须匹配目标方法所属 `TypeName` 或标准库 builtin；即使目标带 `PkgName:*` 进入 imported-call 路径，也不允许回退到本地同名方法。
- 标准库映射接入 `parser/langmeta/builtin`：Java 补 `Runtime.getRuntime`，新增 Kotlin builtin 表覆盖 `Runtime.getRuntime`、`Runtime.exec`、`ProcessBuilder.start` 和常见 Kotlin 类型。resolver 仍在本地补充 `java.lang.Runtime` 包名，用于生成更完整的 builtin ToNode。
- 运行 testdata-indexer 时发现 Go 解析器已有编译阻塞：`emitSingleParam` 使用了不存在的局部变量 `src`。为解除测试阻塞，最小修复为读取 `ctx.src`，未改动 Go 数据流语义。
- PHP 成员方法调用边复用现有 `$var = new Class()` 类型环境，并为 `(new Class())->method()` 直接从 receiver AST 提取 `Class`，写入 ToNode.TypeName 和 `receiver_type`；未给 `$this->method()` 强行补类型，避免在 receiver-aware resolver 尚未支持继承匹配时阻断继承方法解析。
