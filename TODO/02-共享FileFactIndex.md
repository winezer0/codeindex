# 共享 FileFactIndex

## 目标

为同一文件的 calls、structural facts、value-flow 等阶段提供统一的只读 AST 事实索引，减少重复遍历和重复文本读取。

## 索引内容

```text
FileFactIndex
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

## 接入方式

```text
parse AST
  → ExtractNodes
  → Build FileFactIndex
  → P2 stages consume read-only facts
  → materialize local nodes/edges
```

优先迁移重复最多的 calls、structural facts 和基础 value-flow 阶段。索引构建失败必须返回明确错误，不能静默退化为空索引。

## 验收标准

- 迁移前后节点、边和 metadata 完全一致。
- 同一 AST 事实在多个阶段的判断一致。
- 大文件 AST walk 次数和总耗时下降。
- 索引内存占用有明确上限，不缓存完整跨文件 AST。
