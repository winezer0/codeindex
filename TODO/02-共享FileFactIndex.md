# 共享 FileFactIndex

## 目标

为同一文件的 calls、structural facts、value-flow 等阶段提供统一的只读 AST 事实索引，减少重复遍历和重复文本读取。

## 当前实现状态（2026-08-25）

本方案已完成结构化、Syntax 和 Flow 三个基础阶段，并补齐轻量的 declarations、imports/aliases、lexical scopes、identifiers/literals、annotations/comments 事实。parser 现在由 `FileFactIndex` 统一承载这些事实；`FileAnalysisIndex`、`FlowFactCache` 类型和旧访问路径已删除，`SyntaxNodeIndex` 仅作为 `FileFactIndex.Syntax` 的内部 AST 子索引保留。部分语言阶段仍保留专用遍历，尚需逐一迁移并用 benchmark 验证收益。

本方案有必要，但优先级为 P1，应以 benchmark 证明收益后推进。实现重点是整合现有索引，而不是再引入第四套重复缓存。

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

`FileFactIndex` 是最终唯一的每文件只读事实索引。分阶段实施只用于控制提交和测试范围，最终不保留旧索引兼容层：

```text
FileFactIndex
├── FileAnalysisIndex       结构化节点、函数、字段、类型和边查询
├── ReadOnlySyntaxFacts     AST 级声明、范围、作用域和语法事实
└── ReadOnlyFlowFacts       assignments、returns 和调用流事实
```

结构化节点、函数、字段、类型和边查询能力最终直接归属 `FileFactIndex`，不再保留独立的 `FileAnalysisIndex` 类型。`SyntaxNodeIndex` 和 `FlowFactCache` 分别作为语法事实和流事实的构建来源；构建完成后只向消费者暴露 `FileFactIndex` 的只读视图。

`FlowFactCache` 可以保留为阶段执行期间的可变 builder，收集完成后冻结为 `ReadOnlyFlowFacts`。各子索引通过引用或只读接口组合，禁止复制 `NodeByID`、完整 AST、源码或跨文件 graph。

## 必要性与边界

### 必要性

- 多个语言阶段已经重复消费 calls、结构声明和基础 value-flow 等 AST 事实。
- 共享事实可以减少重复 AST walk 和文本读取，并保证不同阶段对同一事实的判断一致。
- 现有 `FlowFactCache` 的优化已显示共享事实可能带来明显 CPU 收益，因此该方向值得继续推进。

### 实施边界

- 将 `FileAnalysisIndex`、`SyntaxNodeIndex` 和 `FlowFactCache` 的能力整合到 `FileFactIndex` 的内部子索引；不得保留旧类型作为兼容包装，也不得复制三套数据。
- 优先迁移重复最多的 calls、structural facts 和基础 value-flow；imports/aliases、lexical scopes、identifiers/literals、annotations/comments 按实际重复扫描情况补充。
- 不强制每个文件构建全部字段，应支持按阶段能力或需求懒加载，避免短文件和不使用相关事实的语言产生额外开销。
- 只保存轻量的范围、位置、名称和必要字段，不缓存完整 AST、源码副本、跨文件 graph 或 resolver 状态。

## 生命周期与一致性

当前 `FileAnalysisIndex` 在节点提取后构建，后续可选阶段新增节点或边时不会自动更新。统一索引必须明确以下约束之一：

1. 在所有需要物化的本地事实完成后组装 `FileFactIndex`，并在消费者阶段只读；或
2. 将 AST 事实视图、结构化索引与可变的节点/边物化索引分离，为后者提供明确的增量更新机制。

索引构建失败必须返回明确错误，不能静默退化为空索引；消费者不得读取与当前提取结果不匹配的旧索引。

## 性能与内存验证

实现前后应在小、中、大文件及主要语言上比较：

- AST walk 次数、索引构建耗时和完整流水线耗时；
- 峰值堆内存、索引自身内存占用和并发文件数变化；
- 节点、边及 metadata 的一致性；
- 多阶段对同一事实的查询结果一致性。

只有在重复遍历节省的 CPU 成本超过索引构建和内存成本时，才继续扩展索引字段。

## 接入方式

```text
parse AST
  → ExtractNodes
  → Build FileFactIndex
  → P2 stages consume read-only facts
  → materialize local nodes/edges
```

后续实施应优先整合现有三个索引，避免再引入第四套重复缓存；先迁移重复最多的 calls、structural facts 和基础 value-flow，再补充 imports/aliases 与作用域事实。建议分阶段推进：

1. [已完成] 建立最终 `FileFactIndex` 的构建入口和测试骨架。
2. [已完成] 将结构化节点、函数、字段、类型和边查询能力迁入 `FileFactIndex`，同步迁移全部调用方并删除 `FileAnalysisIndex`。
3. [已完成] 将 AST 语法索引和 Flow 构建/冻结流程收敛到 `FileFactIndex`，删除旧的独立访问路径。
4. [部分完成] 补齐 imports/aliases、lexical scopes、identifiers/literals、annotations/comments 等轻量事实；继续清理已被统一索引覆盖的重复遍历。
5. 完成全量测试、benchmark 和内存验证后统一收口，不保留兼容 API。

## 验收标准

- 迁移前后节点、边和 metadata 完全一致。
- 同一 AST 事实在多个阶段的判断一致。
- 大文件 AST walk 次数和总耗时下降，且索引构建成本可量化。
- 索引内存占用有明确上限，不缓存完整跨文件 AST。
- 索引生命周期明确；构建失败可观测并向上返回。
- 最终代码不再存在 `FileAnalysisIndex`、`FlowFactCache` 类型或兼容访问 API；`SyntaxNodeIndex` 不得作为独立文件级索引入口使用。
- 至少覆盖主要语言和不同文件规模的 benchmark，避免平均值掩盖单语言回归。
