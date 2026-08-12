# boundary

## 作用

`boundary` 用于标记代码图遍历无法完整表达的认知边界。它不新增节点或边，也不声称找到了全部调用关系，而是告诉上层：当前 callers/callees 统计可能只是下限。

典型边界包括动态派发、接口派发、外部代码和标准库/内置存根。把这些信息附加到分析结果后，调用方可以避免把“不完整统计”误解为精确全集。

## 工作原理

`ClassifyDroppedTarget` 根据目标 ID、边来源和边类型分类被丢弃的目标，优先判断外部来源，再判断未解析目标，最后判断已知外部生态系统节点。

- `dynamic_dispatch`：目标是 `UNRS::*` 等未解析符号；
- `interface_dispatch`：节点通过接口实现或覆写关系参与潜在派发；
- `external_boundary`：边已经离开当前索引代码库；
- `stub`：标准库、内置函数或模块存根，仅用于展示。

`CalleeBoundaries` 扫描给定节点的 `calls`/`references` 出边；`CallerBoundaries` 扫描 `implements`/`overrides` 出边。结果去重、稳定排序，并限制在指定数量以内。`LowerBoundCaveat` 只会对动态派发和接口派发返回 `true`，因为这两类意味着库内可能还存在未枚举关系。

## 基本用法

```go
boundaries := boundary.CalleeBoundaries(store,
	[]string{"repo/pkg/service.go::Handle"}, 20)
if boundary.LowerBoundCaveat(boundaries) {
	// The caller should label aggregate counts as lower bounds.
}
for _, item := range boundaries {
	fmt.Printf("%s -> %s (%s)\n", item.SeedID, item.Target, item.Reason)
}
```

如果只需要判断单条边：

```go
reason, isBoundary := boundary.ClassifyDroppedTarget(
	"UNRS::Handler", "repo/pkg/service.go", basetypes.EdgeCalls,
)
```

`limit <= 0` 时使用包内默认上限；传入 `nil` 图存储时两个扫描函数返回 `nil`。

## 结果字段

`EpistemicBoundary` 包含种子节点 ID/名称、边界目标、边类型、`BoundaryReason` 和方向（`callers` 或 `callees`）。目标为未解析符号时，展示名会尽量提取原始符号名。

## 注意事项

- 边界是“不确定性说明”，不是漏洞或错误报告。
- `stub`、`external_boundary` 主要用于展示，不会触发 `LowerBoundCaveat`。
- 结果上限是保护措施，不能据此推断不存在更多边界。
