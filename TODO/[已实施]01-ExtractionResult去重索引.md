# ExtractionResult 去重索引

## 目标

将 `ExtractionResult.AddNode`、`AddEdge` 的线性去重改为哈希索引，避免大文件解析时出现 O(N²) 增长。

## 当前实现状态（2026-08-24）

核心方案尚未实施。当前 `AddNode` 和 `AddEdge` 仍对已有 slice 线性扫描；`DeduplicateEdges` 虽然使用一次性局部 Map，但每次调用都会重建，不能降低增量添加阶段的成本。现有重复边合并和 `StableEdgeSignature` 测试可复用。

本方案仍有必要，优先级为 P0。完成前不得宣称大文件去重已解决。

## 设计

在 `ExtractionResult` 内部增加惰性初始化的索引：

```go
nodeIndex map[string]*Node
edgeIndex map[string]*Edge
```

`AddNode` 使用稳定节点 ID；`AddEdge` 先执行现有 `NormalizeEdge`，再使用 `StableEdgeSignature` 作为 key。重复边继续执行现有 provenance、confidence 和 metadata 合并逻辑，不能简单丢弃后续证据。

直接修改 `Nodes`、`Edges` 的内部路径必须明确是否需要重建索引。`DeduplicateEdges` 保留兼容入口，但改为复用索引或一次性重建。

## 实施步骤

1. 增加 `ensureNodeIndex`、`ensureEdgeIndex`。
2. 修改 `AddNode`、`AddEdge` 和 `DeduplicateEdges`。
3. 增加重复边合并、空结果、属性冲突和索引重建测试。
4. 增加 100、1,000、10,000 条边的 benchmark。

实现时需额外保证：直接修改 `Nodes`、`Edges` 后索引能够失效或重建；索引只作为内部缓存，不改变公开 slice 和重复边合并顺序。

## 验收标准

- 现有 parser 测试全部通过。
- 去重后的节点、边、confidence、origin、via 和 metadata 与修改前一致。
- 大规模边去重不再出现明显二次增长。
- 不改变 `ExtractionResult`、`Extractor` 和语言 handler 的公开接口。
