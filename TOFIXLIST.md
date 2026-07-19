# codeindex TOFIXLIST

本清单基于 `testdata-indexer` 当前分析结果整理。当前重点已经从“是否 unresolved”升级为“resolved 目标是否真实、可信度是否准确、external fallback 是否掩盖本地关系”。优先处理“已解析但目标错误/质量失真”的问题，其次处理 unsupported 语言覆盖和查询侧可信度消费。

## 当前真实状态

### testdata-indexer 覆盖状态

- supported 语言当前报告均为 `unresolved=0`：`c`、`cpp`、`cs`、`go`、`java`、`js`、`kotlin`、`php`、`python`、`rust`、`ts`。
- unsupported 语言已显式标记：`dart`、`groovy`、`ruby`、`scala`。
- 已修复高风险错误边：Java/Kotlin Runtime 自解析、PHP new receiver 误绑、Go interface dispatch 误绑、TS/PHP/Python 继承/实现 unresolved 重复边。
- 已新增 Java/Kotlin/PHP/TypeScript/Python parser/resolver diff 快照测试。

### 当前仍存在的核心问题

虽然 supported 语言 `unresolved=0`，但存在大量 synthetic external 兜底边，且部分边当前以较高 confidence / `ast_resolved` 表示，容易造成“已可靠解析”的假象。最新报告中 synthetic external 大致分布：

| 语言 | synthetic external 数量 | 主要来源 |
| --- | ---: | --- |
| c | 19 | quoted include、动态 reads、arg_of |
| cpp | 21 | header include、arg_of |
| cs | 26 | System imports、generated obj 文件 imports、arg_of |
| go | 5 | stdlib imports、arg_of、composes |
| java | 29 | imports、annotation、arg_of、部分继承/实现 external fallback |
| js | 11 | relative imports、arg_of |
| kotlin | 15 | reads、arg_of、imports |
| php | 14 | require/include fallback |
| python | 4 | stdlib imports、arg_of |
| rust | 20 | crate/use imports、reads、arg_of |
| ts | 18 | relative imports、arg_of |

## 已完成

| ID | 状态 | 内容 | 验收 |
| --- | --- | --- | --- |
| F1 | done | 修复 Java 诊断测试把 `UNRS::` 误判为 resolved，以及 From/调用点匹配不准的问题 | Java 诊断不再输出虚假的 100% resolved |
| F2 | done | 修复 Java/Kotlin `Runtime.getRuntime().exec(...)` 误解析到本地 `VulnParent.exec` | `TestIndexer_RuntimeExecDoesNotSelfResolve` 通过 |
| F3 | done | 实现 receiver-aware resolver：带 `receiver_type` 的方法调用不回退到本地同名方法 | `go test ./resolver3 -count=1` 通过 |
| F4 | done | 补 Java/Kotlin `Runtime.exec` 等标准库 builtin 映射 | Runtime 调用解析为 builtin 节点 |
| F5 | done | 修复 PHP `(new VulnChild())->run($cmd)` 误解析到 `InterfaceImpl.run` | `TestIndexer_PHPNewReceiverDoesNotResolveToSiblingOverride` 通过 |
| F6 | done | all-language 测试矩阵显式区分 supported / unsupported | Dart/Groovy/Ruby/Scala 不再以 0 节点混入正常覆盖统计 |
| F7 | done | 增加已知错误边 regression hard assertions | Java/Kotlin/PHP/Go/TS/PHP/Python 相关断言通过 |
| F8 | done | receiver-aware resolver 支持继承父类方法匹配 | 子类 receiver 可命中父类方法，无关 receiver 不回退 |
| F9 | done | 修复 Go interface dispatch concrete assignment | `RunByInterface` 解析到 `InterfaceImpl.Run`，不再到 `VulnChild.Run` |
| F10 | done | TS/PHP/Python 继承/实现边 resolved 后清理 unresolved 重复项 | `InterfaceImpl extends/implements` 只保留 resolved 边 |
| F11 | done | 扩展部分多语言 builtin/sink 映射 | `system`、`execSync`、`Process.Start`、Runtime、Rust 链式调用等不再 unresolved |
| F12 | done | 为 Java/Kotlin/PHP/TS/Python 补 parser/resolver diff artifacts | 生成 parser-only、resolved、diff、summary 快照 |
| F13 | done | 新增《低可信边生成设计方案.md》 | 文档已落地，尚未实现其中分层策略 |

## 未修复问题与优先级

### P0-3 防止本地关系被 external fallback 吞掉

- 问题：部分本地 import/include/use 被解析成 `Ecosys:external` module，而不是本地 `KindFile` 节点。
- 典型场景：
  - TS/JS `./common/VulnChild`、`./cmd_exec/InterfaceImpl`。
  - PHP `require_once __DIR__ . '/cmd_exec/InterfaceImpl.php'` 或以 `/xxx.php` 形式出现的本地路径。
  - Rust `crate::common::vuln_child::VulnChild`。
  - C/C++ quoted include，如 `common/vuln_child.h`、`../iface/vuln_runner.h`、basename include。
- 影响：报告虽然 `unresolved=0`，但本地文件关系被错误归类为 external，属于 resolved 质量失真。
- 建议：
  - 在 resolver 阶段建立 `fileByPath`、`filesByBase`、`filesByStem` 索引。
  - external fallback 必须放在本地候选匹配之后。
  - relative/local-looking import 解析失败时，优先标记 `local_miss` 低可信，不直接当真实 external package。
- 验收：
  - TS/JS relative import 解析到对应本地 `.ts/.js` 文件。
  - PHP require/include 解析到本地 `.php` 文件。
  - Rust crate path 解析到本地 `.rs` 或 `mod.rs`。
  - C/C++ quoted include 解析到本地 header；basename 多候选不强绑。

### P0-4 实现低可信 synthetic external 分层

- 问题：动态/不确定 synthetic external 目前部分使用较高 confidence 和 `ast_resolved`，与真实可靠解析混淆。
- 影响：调用链、安全链路和报告会误以为这些关系已被可靠解析。
- 建议：
  - 实现《低可信边生成设计方案.md》第一阶段。
  - dynamic/local_miss/ambiguous/annotation fallback 使用低 confidence。
  - 设置 `MetaSpeculative=true`、`resolver_reason`、`synthetic=true`、`external=true`。
- 验收：
  - dynamic/local_miss synthetic 边 `Confidence <= 0.4`。
  - `Origin = ast_inferred`。
  - 必带 `speculative=true` 和 `resolver_reason`。
  - builtin/stdlib/精确本地解析不降级。

### P1-4 清理 contains/imports 语义重复

- 问题：当前存在 `contains -> external module` 和 `imports -> external module` 同时出现的情况。
- 影响：`contains` 与 `imports` 语义混淆，影响图遍历和报告解释。
- 建议：
  - `contains` 仅表示 file contains import node / declaration node。
  - `imports` 表示 import node/file 指向 target file/module。
  - resolver 重写 import target 时避免把 `contains` 也同步指向 external module。
- 验收：
  - 不再出现 file `contains` external module。
  - import node 与 target file/module 的关系清晰可追踪。

### P1-5 多候选关系记录 candidates

- 问题：basename include、全局同名符号、动态 receiver 等场景存在多候选时，目前缺少统一 candidates 表达。
- 影响：要么不解析，要么误绑，要么 external fallback，无法向查询侧展示候选集。
- 建议：
  - 在边 Meta 中记录候选节点 ID、候选数量、候选来源。
  - 多候选边默认 speculative 低可信。
  - 暂不强制生成多条边，先记录 candidates meta。
- 验收：
  - 多候选不再默认选择第一个。
  - 报告可显示 candidates 数量和候选摘要。

### P1-6 generated/build 输出目录过滤

- 问题：C# 报告中出现 `obj/Debug/...` 生成文件 import，并被 external fallback。
- 影响：测试数据统计和真实项目索引会被 build artifacts 污染。
- 建议：
  - indexer/test config 增加默认排除：`obj/`、`bin/`、`target/`、`node_modules/`、`.gradle/`、`dist/`、`build/` 等。
  - 或在 testdata-indexer 中明确哪些生成目录纳入/排除。
- 验收：
  - C# `obj/Debug/...` 不进入 testdata-indexer 正常覆盖统计。

### P2-3 查询侧支持 confidence / speculative 过滤

- 问题：confidence 当前主要用于写入、去重、测试和报告，查询侧尚未形成统一过滤能力。
- 影响：低可信边即使被正确标记，也可能在调用链和影响分析中与高可信边混用。
- 建议：
  - 查询 API 支持 `min_confidence`、`include_speculative`、`only_precise`。
  - 调用链默认优先高可信边，低可信边按需展开。
- 验收：
  - 默认查询可排除 speculative。
  - 用户可显式包含低可信边。

### P2-4 完善 unsupported 语言策略

- 问题：`dart`、`groovy`、`ruby`、`scala` 当前仍为 unsupported。
- 影响：全语言覆盖仍不完整。
- 建议：
  - 若短期不支持，保留显式 unsupported 并从覆盖率统计中分离。
  - 若支持，先补最小 extractor 注册与 file/type/function/calls 基础节点。
- 验收：
  - unsupported 状态文档化。
  - 或新增 extractor 后能生成基础图。

## 当前推荐顺序

1. P0-3：防止本地 import/include/use 被 external fallback 吞掉。
2. P0-4：实现低可信 synthetic external 分层，避免 resolved 质量失真。
3. P1-4：清理 contains/imports 语义重复。
4. P1-5：多候选关系记录 candidates。
5. P1-6：过滤 generated/build 输出目录。
6. P2-3：查询侧支持 confidence / speculative 过滤。
7. P2-4：完善 Dart/Groovy/Ruby/Scala unsupported 或 extractor 支持。
