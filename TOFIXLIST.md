# codeindex TOFIXLIST

本清单基于 `testdata-indexer` 当前分析结果整理。当前重点已经从”是否 unresolved”升级为”resolved 目标是否真实、可信度是否准确、external fallback 是否掩盖本地关系”。优先处理”已解析但目标错误/质量失真”的问题，其次处理 unsupported 语言覆盖和查询侧可信度消费。

> 最后更新：2026-07-21 — 已核查 P1-4/P1-5/P1-6/P2-3 四项已修复并迁移至已完成。

## 当前真实状态

### testdata-indexer 覆盖状态

- supported 语言当前报告均为 `unresolved=0`：`c`、`cpp`、`cs`、`go`、`java`、`js`、`kotlin`、`php`、`python`、`rust`、`ts`。
- unsupported 语言已显式标记：`dart`、`groovy`、`ruby`、`scala`。
- 已修复高风险错误边：Java/Kotlin Runtime 自解析、PHP new receiver 误绑、Go interface dispatch 误绑、TS/PHP/Python 继承/实现 unresolved 重复边。
- 已新增 Java/Kotlin/PHP/TypeScript/Python parser/resolver diff 快照测试。
- 已完成 P1-4 contains/imports 语义去重、P1-5 多候选 candidates 元数据记录、P1-6 build 输出目录默认排除、P2-3 查询侧 confidence/speculative 过滤。
- 已部分完成 P0-3（TS 别名/相对路径/crossrepo 目录匹配）、P0-4（confidence 分层定义 + speculative dispatch 质量门）、P2-4（unsupported 状态文档化）。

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
| F3 | done | 实现 receiver-aware resolver：带 `receiver_type` 的方法调用不回退到本地同名方法 | `go test ./resolver -count=1` 通过 |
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
| F14 | done | 清理 contains/imports 语义重复 | `EdgeContains` 仅指向本地 import/声明节点，不再指向 external module |
| F15 | done | 多候选关系记录 candidates | `annotateCandidateMeta` 在 resolver/crossrepo/importlink 三处记录 `candidate_ids/count/source` + `resolver_reason` |
| F16 | done | 过滤 generated/build 输出目录 | `pkg/excludes/builtin.go` 内置排除 `obj/`、`bin/`、`target/`、`node_modules/`、`dist/`、`build/`、`.gradle/` 等，测试断言 C# `obj/Debug` 不进入索引 |
| F17 | done | 查询侧支持 confidence / speculative 过滤 | `graph/edgequery` 实现 `FilterEdges` + `FilterOptions`，CLI 接入 `--min-confidence`/`--include-speculative`/`--only-precise`，默认排除 speculative |

## 未修复问题与优先级

### P0-3 防止本地关系被 external fallback 吞掉（🟡 部分修复）

- 问题：部分本地 import/include/use 被解析成 `Ecosys:external` module，而不是本地 `KindFile` 节点。
- 当前进度：
  - ✅ `enrich/tsaliaslink/resolve.go` 已处理 TS 路径别名和 `./`、`../` 相对路径，解析到本地文件节点。
  - ✅ `resolver/crossrepo/resolve.go` 已建立 `dirIdx` 目录索引，`matchByDir`/`matchByFilePrefix` 优先本地匹配。
  - ✅ basename fallback 仅在唯一候选时接受，多候选保持 unresolved（`implementation-notes.md:243`）。
- 仍未达标：
  - ❌ 未建立 `fileByPath`、`filesByBase`、`filesByStem` 索引。
  - ❌ 未实现 `local_miss` 标记 — 本地-looking import 解析失败时仍走 `resolveSyntheticUnresolved` 创建 synthetic external 节点。
  - ❌ PHP `require_once __DIR__`、Rust crate path、C/C++ quoted include 无专门本地匹配逻辑。
- 影响：报告虽然 `unresolved=0`，但部分本地文件关系仍被错误归类为 external，属于 resolved 质量失真。
- 建议：
  - 在 resolver 阶段建立 `fileByPath`、`filesByBase`、`filesByStem` 索引。
  - external fallback 必须放在本地候选匹配之后。
  - relative/local-looking import 解析失败时，优先标记 `local_miss` 低可信，不直接当真实 external package。
- 验收：
  - TS/JS relative import 解析到对应本地 `.ts/.js` 文件。
  - PHP require/include 解析到本地 `.php` 文件。
  - Rust crate path 解析到本地 `.rs` 或 `mod.rs`。
  - C/C++ quoted include 解析到本地 header；basename 多候选不强绑。

### P0-4 实现低可信 synthetic external 分层（🟡 部分修复）

- 问题：动态/不确定 synthetic external 目前部分使用较高 confidence 和 `ast_resolved`，与真实可靠解析混淆。
- 当前进度：
  - ✅ `resolver/confidence/levels.go` 已定义完整置信度分层（ExactTarget 0.95 → GlobalFallback 0.50）。
  - ✅ `resolver/passes/speculative.go` 的 dispatch 边已正确设置 `Origin=OriginSpeculative`、`MetaSpeculative=true`、`resolver_reason`。
  - ✅ `resolver/candidate_meta.go` 多候选边记录 `resolver_reason=ambiguous_fallback`。
  - ✅ `testdata-indexer/quality_budget_test.go` 已加入 speculative 元数据质量门（要求必带 `MetaSpeculative=true` + `resolver_reason`）。
- 仍未达标：
  - ❌ `resolver/synthetic_unresolved.go:39` 主路径 synthetic 仍用 `ConfidenceWorkspaceMatch = 0.60`（要求 ≤ 0.4）。
  - ❌ `syntheticNodeMeta` 只设 `MetaSynthetic` + `MetaSource`，**不设 `MetaSpeculative=true`**，也**不设 `resolver_reason`**。
  - ❌ 《低可信边生成设计方案.md》第一阶段未落地到主 synthetic 路径。
- 影响：调用链、安全链路和报告会误以为这些关系已被可靠解析。
- 建议：
  - 修改 `synthetic_unresolved.go`，dynamic/local_miss synthetic 边置信度降至 ≤ 0.4。
  - `syntheticNodeMeta` 增加 `MetaSpeculative=true` 和 `resolver_reason` 参数。
  - builtin/stdlib/精确本地解析不降级（保持现有行为）。
- 验收：
  - dynamic/local_miss synthetic 边 `Confidence <= 0.4`。
  - `Origin = ast_inferred`。
  - 必带 `speculative=true` 和 `resolver_reason`。
  - builtin/stdlib/精确本地解析不降级。

### P2-4 完善 unsupported 语言策略（🟡 部分修复）

- 问题：`dart`、`groovy`、`ruby`、`scala` 当前仍为 unsupported。
- 当前进度：
  - ✅ `testdata-indexer/indexer_all_languages_test.go` 已显式标记四语言 `Supported: false` 并说明原因（parser extractor 未注册）。
  - ✅ 测试矩阵已分离 supported/unsupported 统计。
- 仍未达标：
  - ❌ 未新增任何 extractor，四语言仍无法生成基础图。
  - ❌ Ruby 虽有 tree-sitter 语法和 SAST 规则，但未注册到 testdata-indexer。
- 影响：全语言覆盖仍不完整。
- 建议：
  - 若短期不支持，保留显式 unsupported 并从覆盖率统计中分离（已完成）。
  - 若支持，先补最小 extractor 注册与 file/type/function/calls 基础节点。
- 验收：
  - unsupported 状态文档化（✅ 已完成）。
  - 或新增 extractor 后能生成基础图（❌ 未完成）。

## 当前推荐顺序

1. **P0-3**：防止本地 import/include/use 被 external fallback 吞掉（🟡 部分修复，需补 fileByPath/filesByStem 索引 + local_miss 标记）。
2. **P0-4**：实现低可信 synthetic 分层（🟡 部分修复，需改 `synthetic_unresolved.go` 降置信度 + 加 speculative/resolver_reason）。
3. **P2-4**：完善 Dart/Groovy/Ruby/Scala unsupported 或 extractor 支持（🟡 仅文档化）。

---

## 已修复问题归档

以下问题已通过 F14-F17 完成修复，从活跃清单移除：

| ID | 内容 | 关键改动 |
| --- | --- | --- |
| F14 | 清理 contains/imports 语义重复 | parser 层 `EdgeContains` 仅指向本地 import/声明节点 |
| F15 | 多候选关系记录 candidates | `annotateCandidateMeta` 记录 candidate_ids/count/source + resolver_reason |
| F16 | 过滤 generated/build 输出目录 | `pkg/excludes/builtin.go` 内置排除 + 测试断言 |
| F17 | 查询侧支持 confidence / speculative 过滤 | `graph/edgequery.FilterEdges` + CLI 参数接入 |
