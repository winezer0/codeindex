# `codeindex/analysiscontract` 分析契约

## 作用

`analysiscontract` 用于定义代码关系图的分析契约，包括影响图解释结果的版本身份，以及跨解析、解析增强和查询共同使用的语义类别。它供索引、查询和投影缓存判断结果是否仍然有效。

该包描述分析结果的身份和语义契约，不负责构建或修改图数据。

## 核心能力

- 汇总当前进程使用的全部分析版本和目录指纹。
- 为图实例的投影版本与分析契约生成统一的 `Revision`。
- 将 `Revision` 编码为稳定的 SHA-256 缓存键。
- 持久化与恢复不依赖具体图实例的契约快照。
- 检测已保存的契约是否过期；契约缺失、格式错误、包含未知字段或版本不一致时均视为过期。
- 统一请求来源语义类别及带身份的返回边判定，供图生产和消费层复用。

## 主要类型与函数

### `Revision`

表示完整的图分析身份，包括：

- `ProjectionRevision`：图投影或实例状态的版本。
- `ParserContractRevision`：解析器节点和边的身份语义、持久化源码坐标契约版本。
- `ExtractorRevisions`：各编程语言提取器的版本。
- `ImportSemanticsRevision`：导入和重新导出语义版本。
- `ResolverRuleRevision`：解析候选决策规则版本。
- 标准库、外部 API 目录的版本及指纹。
- 解析规则指纹。

### `Current(projection)`

读取当前进程中的分析契约信息，并结合传入的投影版本返回 `Revision`。

### `Revision.CacheKey()` 与 `Revision.Equal(other)`

`CacheKey` 对完整版本信息计算 SHA-256，适合作为查询和投影缓存的统一键。`Equal` 用于判断两个分析身份是否完全一致。

### `ContractSnapshot()` 与 `ContractStale(stored)`

`ContractSnapshot` 返回可持久化的 JSON 契约元数据，不包含图实例状态。应用启动或加载索引时，可使用 `ContractStale`
检查已保存的快照；返回 `true` 时应执行全量重建。

## 使用示例

```go
import "github.com/winezer0/codeindex/codeindex/analysiscontract"

revision := analysiscontract.Current(projectionRevision)
cacheKey := revision.CacheKey()

snapshot := analysiscontract.ContractSnapshot()
if analysiscontract.ContractStale(savedSnapshot) {
	// 保存的索引与当前分析契约不一致，需要全量重建。
}
```

契约版本发生变化意味着已有图数据可能无法被当前代码正确解释。修改解析器、提取器、解析规则或目录内容时，应同步评估对应版本或指纹是否需要更新。
