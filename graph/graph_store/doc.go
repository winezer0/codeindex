// Package graph_store 定义代码图的产品级存储契约。
//
// 接口按消费者分为四组：
//   - 核心存储与读取：Store、ContextReader。
//   - 索引写入：ContextConstantValueWriter、RefFactsWriter、RepoIndexStateWriter、ContextFileMtimeReplacer。
//   - 查询聚合：ContextSymbolSearcher、ContextSymbolBundleSearcher、ContextDeadCodeCandidator、ContextNodeFanAggregator、ContextFileSubGraphReader。
//   - 状态读取：ContextConstantValueReader、RefFactsReader、RepoIndexStateReader、DBStatReporter、ShadowLoadCapable；
//     持久化重建使用 ScopedShadowLoadCapable、ScopedShadowMetadataWriter。
//
// churn、coverage、release 和 blame 使用独立 enrichment sidecar 契约，不属于核心图存储。
// PageRank、社区发现、连通分量、K-Core、跨仓遍历及通用扫描接口没有生产消费者，
// 不再作为稳定契约；未来实验能力必须放在实验包，并在形成产品消费者后再评估提升。
package graph_store
