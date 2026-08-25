# 共享 FileFactIndex

## 目标

为同一文件的 calls、structural facts、value-flow 等阶段提供统一的只读 AST 事实索引，减少重复遍历和重复文本读取。

## 当前实现状态（2026-08-25）

本方案已完成结构化、Syntax 和 Flow 三个基础阶段，并补齐轻量的 declarations、imports/aliases、lexical scopes、identifiers/literals、annotations/comments 事实。parser 现在由 `FileFactIndex` 统一承载这些事实；旧索引类型和独立语法索引入口已删除，语法节点分组仅作为 `SyntaxFacts` 的内部实现。codeindex 当前没有直接消费 parser Go 包的运行时代码，后续接入应直接使用 `FileFactIndex`。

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

`FileFactIndex` 是最终唯一的每文件只读事实索引。分阶段实施只用于控制提交和测试范围，不保留旧索引兼容层：

```text
FileFactIndex
├── structural lookups      节点、函数、字段、类型和边查询
├── SyntaxFacts             AST 级声明、范围、作用域和语法事实
└── FlowFacts               assignments、returns 和调用流事实
```

结构化节点、函数、字段和边查询能力直接归属 `FileFactIndex`，内部 map/slice 不再对外暴露，只通过拷贝或只读查询方法访问。语法分类和冻结后的流事实同样通过只读查询方法暴露；阶段期间只使用上下文私有的 `FlowFactBuilder`。

各子索引通过引用或只读接口组合，禁止复制完整 AST、源码或跨文件 graph。

## 必要性与边界

### 必要性

- 多个语言阶段已经重复消费 calls、结构声明和基础 value-flow 等 AST 事实。
- 共享事实可以减少重复 AST walk 和文本读取，并保证不同阶段对同一事实的判断一致。
- 现有流事实收集优化已显示共享事实可能带来明显 CPU 收益，因此该方向值得继续推进。

### 实施边界

- 将结构化、语法和流事实整合到 `FileFactIndex` 的内部子索引；不得保留旧类型作为兼容包装，也不得复制三套数据。
- 优先迁移重复最多的 calls、structural facts 和基础 value-flow；imports/aliases、lexical scopes、identifiers/literals、annotations/comments 按实际重复扫描情况补充。
- 不强制每个文件构建全部字段，应支持按阶段能力或需求懒加载，避免短文件和不使用相关事实的语言产生额外开销。
- 只保存轻量的范围、位置、名称和必要字段，不缓存完整 AST、源码副本、跨文件 graph 或 resolver 状态。

## 生命周期与一致性

流水线在 `ExtractNodes` 后发布 staging `FileFactIndex` 供可选阶段查询；所有阶段和最终规范化完成后重新组装并发布 final `FileFactIndex`，因此后续新增节点、边和规范化 import 不会落后于 `ExtractionResult`。发布后的 Syntax/Flow 事实只读，阶段期间的 Flow builder 由 `HandlerCtx` 私有持有。

索引构建失败必须返回明确错误，不能静默退化为空索引；消费者不得读取与当前提取结果不匹配的旧索引。

## 性能与内存验证

实现前后应在小、中、大文件及主要语言上比较：

- AST walk 次数、索引构建耗时和完整流水线耗时；
- 峰值堆内存、索引自身内存占用和并发文件数变化；
- 节点、边及 metadata 的一致性；
- 多阶段对同一事实的查询结果一致性。

只有在重复遍历节省的 CPU 成本超过索引构建和内存成本时，才继续扩展索引字段。

当前基准覆盖 Go、JavaScript、TypeScript、Python 小型语法样本，并同时测量单次构建与 staging+final 双构建。三次采样结果显示，双构建约为单次构建的 1.8～6.6 倍，额外成本必须结合实际 P2 重复遍历收益评估；该数据不是完整流水线结论，后续仍应补充大文件和峰值堆内存测试。

## 接入方式

```text
parse AST
  → ExtractNodes
  → Build staging FileFactIndex
  → P2 stages consume read-only facts
  → materialize local nodes/edges
  → rebuild and publish final FileFactIndex
```

后续实施应优先整合现有三个索引，避免再引入第四套重复缓存；先迁移重复最多的 calls、structural facts 和基础 value-flow，再补充 imports/aliases 与作用域事实。建议分阶段推进：

1. [已完成] 建立最终 `FileFactIndex` 的构建入口和测试骨架。
2. [已完成] 将结构化节点、函数、字段、类型和边查询能力迁入 `FileFactIndex`，同步迁移全部调用方并删除旧索引入口。
3. [已完成] 将 AST 语法索引和 Flow 构建/冻结流程收敛到 `FileFactIndex`，删除旧的独立访问路径。
4. [已完成] 补齐 imports/aliases、lexical scopes、identifiers/literals、annotations/comments 等轻量事实，并清理独立语法索引访问路径。
5. [已完成] 完成生命周期一致性测试、benchmark 和全量测试，不保留兼容 API。

## 验收标准

- 迁移前后节点、边和 metadata 完全一致。
- 同一 AST 事实在多个阶段的判断一致。
- 大文件 AST walk 次数和总耗时下降，且索引构建成本可量化。
- 索引内存占用有明确上限，不缓存完整跨文件 AST。
- 索引生命周期明确；构建失败可观测并向上返回。
- 最终代码不再存在旧索引类型或兼容访问 API；语法节点分组不得作为独立文件级索引入口使用。
- 至少覆盖主要语言和不同文件规模的 benchmark，避免平均值掩盖单语言回归。
