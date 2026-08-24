package graph_store

import (
	"context"

	"github.com/winezer0/codeindex/scope"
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
	BeginShadowLoadForRepoContext(context.Context, scope.RepositoryScope) error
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

// ContextSidecarSnapshotReader reads all auxiliary facts for snapshot staging.
type ContextSidecarSnapshotReader interface {
	SidecarSnapshotContext(context.Context) (SidecarSnapshot, error)
}

// ScopedShadowSidecarWriter stages auxiliary facts in the replacement transaction.
type ScopedShadowSidecarWriter interface {
	ScopedShadowBatchWriter
	AddShadowSidecarsContext(context.Context, SidecarSnapshot) error
}

// SymbolHit 表示后端符号搜索结果。
type SymbolHit struct {
	NodeID string
	Score  float64
}

// SymbolBundle 聚合符号搜索节点及其邻接边。
type SymbolBundle struct {
	Node     *basetypes.Node
	Score    float64
	InEdges  []*basetypes.Edge
	OutEdges []*basetypes.Edge
}

// SymbolBundleSearcher 提供单次往返的符号聚合搜索能力。
type ContextSymbolBundleSearcher interface {
	SearchSymbolBundlesContext(context.Context, string, int) ([]SymbolBundle, error)
}

// ContextDeadCodeCandidator 在存储侧筛选无有效入边的候选符号。
type ContextDeadCodeCandidator interface {
	DeadCodeCandidatesContext(
		ctx context.Context,
		allowedNodeKinds []basetypes.NodeKind,
		allowedInEdgeKinds map[basetypes.NodeKind][]basetypes.EdgeKind,
	) ([]*basetypes.Node, error)
}

// NodeFanRow 表示节点在指定边集合中的 fan-in 与 fan-out。
type NodeFanRow struct {
	NodeID string
	FanIn  int
	FanOut int
}

// ContextNodeFanAggregator 批量计算节点 fan-in 与 fan-out。
type ContextNodeFanAggregator interface {
	NodeFanCountsContext(
		ctx context.Context,
		ids []string,
		fanInKinds []basetypes.EdgeKind,
		fanOutKinds []basetypes.EdgeKind,
	) ([]NodeFanRow, error)
}

// ContextFileMtimeReplacer 原子替换仓库的文件修改时间快照。
type ContextFileMtimeReplacer interface {
	ReplaceFileMtimesContext(context.Context, string, map[string]int64) error
}

// ContextFileMtimeReader reads the persisted repository file-time snapshot.
type ContextFileMtimeReader interface {
	FileMtimesContext(context.Context, string) (map[string]int64, error)
}

// ContextFileMtimeInvalidator removes freshness entries for files that are no
// longer represented by the current graph snapshot.
type ContextFileMtimeInvalidator interface {
	DeleteFileMtimesContext(context.Context, string, []string) error
}

// RepoIndexStateInvalidator removes the repository freshness record after a
// partial graph mutation. A later completed index must publish a new record.
type RepoIndexStateInvalidator interface {
	InvalidateRepoIndexStateContext(context.Context, string) error
}

// ContextFileSubGraphReader 一次读取文件节点、文件内符号及相关边。
type ContextFileSubGraphReader interface {
	GetFileSubGraphContext(context.Context, string) (nodes []*basetypes.Node, edges []*basetypes.Edge, err error)
}

// ContextAnalysisReader groups the storage-side analysis projections used by
// the query service. Keeping this as one medium-sized capability avoids a
// growing set of independent type assertions for the same backend feature set.
type ContextAnalysisReader interface {
	ContextDeadCodeCandidator
	ContextNodeFanAggregator
	ContextFileSubGraphReader
}
