# 共享 FileFactIndex

## 目标

为同一文件的 calls、structural facts、value-flow 等阶段提供统一的只读 AST 事实索引，减少重复遍历和重复文本读取。

## 当前实现状态（2026-08-25）

本方案已完成结构化、Syntax 和 Flow 三个基础阶段，并补齐轻量的 declarations、imports/aliases、lexical
scopes、identifiers/literals、annotations/comments 事实。parser 现在由 `FileFactIndex` 统一承载这些事实；旧索引类型和独立语法索引入口已删除，语法节点分组仅作为
`SyntaxFacts` 的内部实现。staging/final 重复构建优化、大文件验证、真实完整流水线峰值验证和全部解析器入口审计已实施。codeindex
当前没有直接消费 parser Go 包的运行时代码，后续接入应直接使用 `FileFactIndex`。

本方案有必要，但优先级为 P1，应以 benchmark 证明收益后推进。实现重点是整合现有索引，而不是再引入第四套重复缓存。

## 语言覆盖审计（2026-08-25）

| 语言/解析器      | 入口                                            | 索引构建路径                                   | 审计结论                                     |
|-------------|-----------------------------------------------|------------------------------------------|------------------------------------------|
| C           | `languages/c_lang.NewCExtractor`              | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| C++         | `languages/cpp.NewCppExtractor`               | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| C#          | `languages/csharp.NewCSharpExtractor`         | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| Go          | `languages/golang.NewGoExtractor`             | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| Java        | `languages/java.NewJavaExtractor`             | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| JavaScript  | `languages/javascript.NewJavaScriptExtractor` | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| Kotlin      | `languages/kotlin.NewKotlinExtractor`         | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| PHP         | `languages/php.NewPHPExtractor`               | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| Python      | `languages/python.NewPythonExtractor`         | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| Rust        | `languages/rust.NewRustExtractor`             | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| TypeScript  | `languages/typescript.NewTypeScriptExtractor` | `pipeline.ExtractPipeline`               | 已统一接入                                    |
| MyBatis XML | `direct/mybatis.NewMyBatisExtractor`          | 独立 `Extract` 实现 + `FileFactIndexBuilder` | 已发布文件级结构索引；无 tree-sitter AST，因此不提供语法分类事实 |

`languages/langutils`、`gosqlutils` 等目录是语言支持库，不是独立解析器入口。生产代码中未发现其他绕过 `FileFactIndexBuilder`
的构建路径；PHP 的若干直接构建调用仅存在于测试辅助代码中。统一入口回归已覆盖 11 个 tree-sitter 语言和 MyBatis
的基础、空文件、异常输入及扩大样本。

## 索引内容

```text
FileFactIndex（按需组合的只读视图）
├── declarations
├── function/method ranges
├── lexical scopes
├── imports and aliases
├── call sites
├── identifiers and literals
├── assignments
└── annotations/comments
```

索引只保存节点位置、名称、作用域和必要的轻量字段，不持有跨文件 graph，也不承担 resolver 职责。

## 推荐架构

`FileFactIndex` 是最终唯一的每文件只读事实索引。分阶段实施只用于控制提交和测试范围，不保留旧索引兼容层：

```text
FileFactIndex
├── structural lookups      节点、函数、字段、类型和边查询
├── SyntaxFacts             AST 级声明、范围、作用域和语法事实
└── FlowFacts               assignments、returns 和调用流事实
```

结构化节点、函数、字段和边查询能力直接归属 `FileFactIndex`，内部 map/slice
不再对外暴露，只通过拷贝或只读查询方法访问。语法分类和冻结后的流事实同样通过只读查询方法暴露；阶段期间只使用上下文私有的
`FlowFactBuilder`。

各子索引通过引用或只读接口组合，禁止复制完整 AST、源码或跨文件 graph。

## 必要性与边界

### 必要性

- 多个语言阶段已经重复消费 calls、结构声明和基础 value-flow 等 AST 事实。
- 共享事实可以减少重复 AST walk 和文本读取，并保证不同阶段对同一事实的判断一致。
- 现有流事实收集优化已显示共享事实可能带来明显 CPU 收益，因此该方向值得继续推进。

### 实施边界

- 将结构化、语法和流事实整合到 `FileFactIndex` 的内部子索引；不得保留旧类型作为兼容包装，也不得复制三套数据。
- 优先迁移重复最多的 calls、structural facts 和基础 value-flow；imports/aliases、lexical
  scopes、identifiers/literals、annotations/comments 按实际重复扫描情况补充。
- 不强制每个文件构建全部字段，应支持按阶段能力或需求懒加载，避免短文件和不使用相关事实的语言产生额外开销。
- 只保存轻量的范围、位置、名称和必要字段，不缓存完整 AST、源码副本、跨文件 graph 或 resolver 状态。

## 生命周期与一致性

优化后的生命周期采用 `FileFactIndexBuilder → Freeze()`：

```text
ExtractNodes
  → 创建 Builder
  → 构建一次不可变 SyntaxFacts
  → 阶段期间维护可变 structural facts
  → 完成规范化、去重和 ID canonicalize
  → 重置/重建 Builder 的 structural facts
  → Freeze FlowFacts、imports 和 declarations
  → 发布只读 FileFactIndex
```

约束如下：

- `SyntaxFacts` 依赖的 AST root 和 source 在单文件流水线内不变，因此只构建一次并在最终快照中复用。
- final 阶段不得直接修改已发布的 `FileFactIndex`；只有 Builder 可以变更，`Freeze()` 后对象不可变。
- structural facts 必须以最终的 `Nodes/Edges` 为准，覆盖可选阶段新增内容、边去重、ID 规范化和 resolver endpoint 重写。
- declarations/imports 必须在最终规范化后刷新；Flow builder 必须在发布前生成独立快照。
- 构建失败必须返回明确错误，不能静默退化为空索引；消费者不得读取与当前提取结果不匹配的旧索引。

parser 不实现跨文件、跨版本或节点级 delta 增量索引。每个文件都是独立的原子解析单元；需要重新索引时，以该文件的完整
`ExtractionResult` 整体重建并原子替换文件快照。单次文件解析内部只复用不变的 `SyntaxFacts`，最终 structural facts
仍按该文件的完整节点和边集合重建，不维护复杂的 mutation revision 或失效协议。

## 性能与内存验证

实现前后应在小、中、大文件及主要语言上比较：

- AST walk 次数、索引构建耗时和完整流水线耗时；
- 峰值堆内存、索引自身内存占用和并发文件数变化；
- 节点、边及 metadata 的一致性；
- 多阶段对同一事实的查询结果一致性。

只有在重复遍历节省的 CPU 成本超过索引构建和内存成本时，才继续扩展索引字段。

优化前基准覆盖 Go、JavaScript、TypeScript、Python 小型语法样本时，staging+final 双构建约为单次构建的 1.8～6.6 倍。复用
`SyntaxFacts` 并原地重建 structural facts 后，三次采样的 `B/op` 和 `allocs/op` 约为单次构建的 1.02～1.04
倍；耗时受小样本和采样次数影响较大。5,000 个 Go 函数和 5,001 条调用边的大文件 benchmark 观测到 staging 约 17.4 MB、final 约
20.0 MB 活跃堆。真实 Go parser 全链路在隔离 Windows 子进程中执行 2,000 个函数样本时，进程级 `PeakWorkingSetSize` 为 63.6
MB，完成时 `HeapAlloc` 为 24.6 MB。

## 接入方式

```text
parse AST
  → ExtractNodes
  → Build FileFactIndexBuilder + SyntaxFacts once
  → P2 stages consume builder read-only view
  → materialize local nodes/edges
  → rebuild structural facts in builder
  → Freeze and publish FileFactIndex
```

后续实施应优先整合现有三个索引，避免再引入第四套重复缓存；先迁移重复最多的 calls、structural facts 和基础 value-flow，再补充
imports/aliases 与作用域事实。建议分阶段推进：

1. [已完成] 建立最终 `FileFactIndex` 的构建入口和测试骨架。
2. [已完成] 将结构化节点、函数、字段、类型和边查询能力迁入 `FileFactIndex`，同步迁移全部调用方并删除旧索引入口。
3. [已完成] 将 AST 语法索引和 Flow 构建/冻结流程收敛到 `FileFactIndex`，删除旧的独立访问路径。
4. [已完成] 补齐 imports/aliases、lexical scopes、identifiers/literals、annotations/comments 等轻量事实，并清理独立语法索引访问路径。
5. [已完成] 完成基础生命周期测试、benchmark 和全量测试，不保留兼容 API。
6. [已完成] 引入文件内 `FileFactIndexBuilder` 生命周期，复用单次构建的 `SyntaxFacts`，将 final 阶段改为该文件 structural
   facts 的整体重建。
7. [已完成] 增加文件级原子快照测试，确认 late nodes/edges、canonicalize、dedup 和 imports 均进入最终文件索引。
8. [已完成] 已完成主要语言的小样本、5,000 函数大文件、真实 Go parser 全链路耗时、allocs/op、索引内存和 Windows 进程峰值工作集验证。
9. [已完成] 完成全部解析器入口审计及统一 `FileFactIndex` 发布回归；MyBatis 作为无 tree-sitter AST 的特殊解析器，仅发布结构化文件事实。
10. [已完成] 补充 Builder 冻结后拒绝重建的边界测试，并修复统一 pipeline 后续阶段失败时的 ParseTree 资源释放路径。

## 验收标准

- 迁移前后节点、边和 metadata 完全一致。
- 同一 AST 事实在多个阶段的判断一致。
- 大文件 AST walk 次数和总耗时下降，且索引构建成本可量化。
- 索引内存占用有明确上限，不缓存完整跨文件 AST。
- 索引生命周期明确；构建失败可观测并向上返回。
- 最终代码不再存在旧索引类型或兼容访问 API；语法节点分组不得作为独立文件级索引入口使用。
- 至少覆盖主要语言和不同文件规模的 benchmark，避免平均值掩盖单语言回归。
- `SyntaxFacts` 不重复构建，final 阶段不产生第二份完整 AST 事实索引。
- Builder 未 `Freeze()` 前仅服务于当前文件，`FileFactIndex` 发布后不可变；文件重解析通过完整快照原子替换，不修改旧快照。
