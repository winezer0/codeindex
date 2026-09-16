# graphboundary

## 职责

负责图写入边界：Scoped Writer、节点/边 Scope 规范化、写入前校验、Scope 注册，以及 Candidate Metadata ID 与节点 ID 的同步重写。

## 不负责

不定义新的 Scope 规则，不计算 CodeUnit，不执行解析、Resolver 或候选评价。

## API、输入与输出

主要 API 为 `NewScopedWriter`、`NormalizeScopedNode`、`NormalizeScopedEdge`、`ValidateBeforeAddBatch`、`RegisterScopes` 和 `RewriteCandidateMetadataIDs`。输入是图写入器、节点/边、Parser Context 及已有 Scope；输出是规范化后的图变更或校验错误。

## 依赖与数据流

`indexer` 在 Phase 1～3 组装并调用本包；本包依赖 `graph_store`、`scope` 和 Parser basetypes，不依赖 `indexer` 根包。数据流为：解析/增强结果 → 校验与规范化 → Graph Writer → Memory/SQLite 后端。

## 测试

```text
go test ./indexer/internal/graphboundary -count=1
```

## 限制

节点 Scope 来自调用方上下文；外部目标 Scope 不会被强制改写。缺少必要 Scope 或 canonical ID 时返回错误；本包不改变既有 Scope 语义。
