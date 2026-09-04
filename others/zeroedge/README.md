# zeroedge

## 作用

`zeroedge` 解释代码图中“某个符号查询不到使用边”的原因。空结果可能代表真正未使用，也可能是索引提取缺失；如果直接把两者都当成死代码，容易误删仍被使用的代码。

## 工作原理

包先确认符号存在，再读取入边和出边：

1. 入边中存在调用、引用、实例化、实现、继承、读、写或测试关系时，返回 `ZeroEdgeNone`；
2. 没有这些使用入边，但仍有结构性或出边时，返回 `ZeroEdgeLikelyUnused`；
3. 完全没有任何边、符号不存在或图为空时，返回 `ZeroEdgePossibleExtractionGap`。

`UsageInboundEdgeKinds` 暴露统一的使用入边白名单，供上层查询过滤和本包分类保持一致。`CaveatForZeroEdge`
将分类转换成可展示的结构化说明；有正常使用入边时返回 `nil`。

## 基本用法

```go
class := zeroedge.ClassifyZeroEdge(store, symbolID)
switch class {
case zeroedge.ZeroEdgeLikelyUnused:
	// Candidate for review, not an automatic deletion.
case zeroedge.ZeroEdgePossibleExtractionGap:
	// Verify the symbol ID and extractor coverage first.
}

if caveat := zeroedge.CaveatForZeroEdge(store, symbolID); caveat != nil {
	fmt.Printf("%s: %s\n", caveat.Class, caveat.Message)
}
```

如果上层需要构造“使用边”过滤条件：

```go
kinds := zeroedge.UsageInboundEdgeKinds()
```

## 分类含义

| 分类                        | 含义             | 建议                |
|---------------------------|----------------|-------------------|
| `none`                    | 存在有效使用入边       | 不生成零边警告           |
| `likely_unused`           | 没有使用入边，但符号仍被索引 | 作为死代码候选，人工确认      |
| `possible_extraction_gap` | 完全没有边或符号不存在    | 先核对 ID、仓库前缀和提取器覆盖 |

## 注意事项

- `ZeroEdgeLikelyUnused` 不是删除许可，动态调用、反射和外部入口仍需人工核查。
- 符号 ID 不存在时返回提取缺失类，不应解读为“没有引用”。
- 本包只解释图数据，不会重新扫描源码或修复索引。
