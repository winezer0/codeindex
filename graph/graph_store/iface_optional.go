package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// ShadowLoadCapable 表示后端支持接收内存 shadow graph。
type ShadowLoadCapable interface {
	BeginShadowLoadContext(context.Context) error
	FinishShadowLoadContext(context.Context) error
}

// ShadowBatchWriter keeps multiple shadow batches inside one backend transaction.
// The caller must use it between BeginShadowLoad and FinishShadowLoad.
type ShadowBatchWriter interface {
	AddShadowBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
	AbortShadowLoadContext(context.Context) error
}

// ScopedShadowLoadCapable extends shadow loading with repository replacement
// semantics. The backend must remove the target repository inside the same
// transaction that receives the shadow rows. This keeps the previous graph
// visible until the new graph is complete and committed.
type ScopedShadowLoadCapable interface {
	ShadowLoadCapable
	BeginShadowLoadForRepoContext(context.Context, string) error
}

// ScopedShadowBatchWriter allows sidecar import bindings to be committed in
// the same repository replacement transaction as nodes and edges.
type ScopedShadowBatchWriter interface {
	ScopedShadowLoadCapable
	AddShadowImportBindingsContext(context.Context, []ImportBinding) error
}

// ScopedShadowMetadataWriter stages the repository's file ledger and index
// freshness metadata in the same replacement transaction as graph rows.
type ScopedShadowMetadataWriter interface {
	ScopedShadowBatchWriter
	AddShadowMetadataContext(context.Context, map[string]int64, RepoIndexState) error
}

// SymbolHit 表示后端符号搜索结果。
type SymbolHit struct {
	NodeID string
	Score  float64
}

// SymbolSearcher 提供后端原生符号搜索能力。
type SymbolSearcher interface {
	SearchSymbols(query string, limit int) ([]SymbolHit, error)
}

// SymbolBundle 聚合符号搜索节点及其邻接边。
type SymbolBundle struct {
	Node     *basetypes.Node
	Score    float64
	InEdges  []*basetypes.Edge
	OutEdges []*basetypes.Edge
}

// SymbolBundleSearcher 提供单次往返的符号聚合搜索能力。
type SymbolBundleSearcher interface {
	SearchSymbolBundles(query string, limit int) ([]SymbolBundle, error)
}

// DeadCodeCandidator 在存储侧筛选无有效入边的候选符号。
type DeadCodeCandidator interface {
	DeadCodeCandidates(
		allowedNodeKinds []basetypes.NodeKind,
		allowedInEdgeKinds map[basetypes.NodeKind][]basetypes.EdgeKind,
	) []*basetypes.Node
}

// NodeFanRow 表示节点在指定边集合中的 fan-in 与 fan-out。
type NodeFanRow struct {
	NodeID string
	FanIn  int
	FanOut int
}

// NodeFanAggregator 批量计算节点 fan-in 与 fan-out。
type NodeFanAggregator interface {
	NodeFanCounts(
		ids []string,
		fanInKinds []basetypes.EdgeKind,
		fanOutKinds []basetypes.EdgeKind,
	) []NodeFanRow
}

// FileMtimeReplacer 原子替换仓库的文件修改时间快照。
type FileMtimeReplacer interface {
	ReplaceFileMtimes(repoPrefix string, mtimes map[string]int64) error
}

// FileSubGraphReader 一次读取文件节点、文件内符号及相关边。
type FileSubGraphReader interface {
	GetFileSubGraph(filePath string) (nodes []*basetypes.Node, edges []*basetypes.Edge)
}
