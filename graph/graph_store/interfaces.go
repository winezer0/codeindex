package graph_store

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ContextNodeReader provides context-aware node lookups.
type ContextNodeReader interface {
	GetNodeContext(context.Context, string) (*basetypes.Node, error)
	GetNodesByIDsContext(context.Context, []string) (map[string]*basetypes.Node, error)
}

// ContextEdgeReader provides context-aware adjacency lookups.
type ContextEdgeReader interface {
	GetOutEdgesContext(context.Context, string) ([]*basetypes.Edge, error)
	GetInEdgesContext(context.Context, string) ([]*basetypes.Edge, error)
	GetOutEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error)
	GetInEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error)
}

// ContextSnapshotReader provides context-aware full graph snapshots.
type ContextSnapshotReader interface {
	AllNodesContext(context.Context) ([]*basetypes.Node, error)
	AllEdgesContext(context.Context) ([]*basetypes.Edge, error)
}

// ContextNodeValueFlowProjectionReader reads node fields needed by graph
// projections without materializing the potentially large Value Flow diagnostic
// sidecar. Full node reads remain available through ContextReader.
type ContextNodeValueFlowProjectionReader interface {
	AllNodesWithoutValueFlowDiagnosticsContext(context.Context) ([]*basetypes.Node, error)
	NodesByKindWithoutValueFlowDiagnosticsContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error)
	QueryNodesWithoutValueFlowDiagnosticsContext(context.Context, NodeQuery) ([]*basetypes.Node, error)
	GetNodesByIDsWithoutValueFlowDiagnosticsContext(context.Context, []string) (map[string]*basetypes.Node, error)
}

// ContextStatsReader provides context-aware graph statistics.
type ContextStatsReader interface {
	StatsContext(context.Context) (GraphStats, error)
	RepoStatsContext(context.Context) (map[string]GraphStats, error)
}

// ContextGraphReader combines node, adjacency, and snapshot reads.
type ContextGraphReader interface {
	ContextNodeReader
	ContextEdgeReader
	ContextSnapshotReader
}

// ContextQueryReader is the strict graph-read contract consumed by GraphQuery.
type ContextQueryReader interface {
	ContextGraphReader
}

// ContextReader is the complete cancellation-aware read surface.
type ContextReader interface {
	ContextGraphReader
	ContextStatsReader
	ContextProjectionRevisionReader
	GetNodeByQualNameContext(context.Context, string) (*basetypes.Node, error)
	GetNodesByQualNamesContext(context.Context, []string) (map[string]*basetypes.Node, error)
	FindNodesByNameContext(context.Context, string) ([]*basetypes.Node, error)
	FindNodesByNameContainingContext(context.Context, string, int) ([]*basetypes.Node, error)
	FindNodesByNamesContext(context.Context, []string) (map[string][]*basetypes.Node, error)
	GetFileNodesContext(context.Context, string) ([]*basetypes.Node, error)
	NodesByKindContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error)
	EdgesByKindContext(context.Context, basetypes.EdgeKind) ([]*basetypes.Edge, error)
	EdgesWithUnresolvedTargetContext(context.Context) ([]*basetypes.Edge, error)
	NodeCountContext(context.Context) (int, error)
	EdgeCountContext(context.Context) (int, error)
	EdgeIdentityRevisionsContext(context.Context) (int, error)
	VerifyEdgeIdentitiesContext(context.Context) error
}

// ContextReadSessionProvider executes reads against one consistent snapshot.
type ContextReadSessionProvider interface {
	WithContextReadSession(context.Context, func(ContextReader) error) error
}

// RequireContextQueryReader validates the strict query-reader contract.
func RequireContextQueryReader(reader ContextQueryReader) (ContextQueryReader, error) {
	if reader == nil {
		return nil, ErrContextReaderUnavailable
	}
	return reader, nil
}

// CurrentAnalysisRevision combines graph mutation state with its analysis contract.
func CurrentAnalysisRevision(ctx context.Context, reader ContextProjectionRevisionReader) (analysiscontract.Revision, error) {
	if reader == nil {
		return analysiscontract.Revision{}, ErrContextReaderUnavailable
	}
	if validator, ok := reader.(ContextAnalysisContractValidator); ok {
		if err := validator.ValidateAnalysisContractContext(ctx); err != nil {
			return analysiscontract.Revision{}, err
		}
	}
	projection, err := reader.ProjectionRevisionContext(ctx)
	if err != nil {
		return analysiscontract.Revision{}, err
	}
	return analysiscontract.Current(projection), nil
}

// ContextProjectionReader provides inputs needed to build graph projections.
type ContextProjectionReader interface {
	ContextNodeReader
	ContextSnapshotReader
}

// ContextProjectionSnapshotReader provides atomic graph projection inputs.
type ContextProjectionSnapshotReader interface {
	ProjectionInputsContext(context.Context) ([]*basetypes.Node, []*basetypes.Edge, error)
}

// ContextMethodDispatchReader reads the minimal atomic snapshot required to
// derive interface and virtual-method dispatch edges.
// Inputs retain node ID, kind, name, language, type owner, package and complete
// scope identity, arity, Java parameter facts and relation endpoints/kinds.
// Parameter facts may be omitted only when the snapshot has no Java methods.
// Source locations and other evidence require the full node/edge readers.
type ContextMethodDispatchReader interface {
	MethodDispatchInputsContext(context.Context) ([]*basetypes.Node, []*basetypes.Edge, error)
}

// ContextCandidateEdgeReader reads unresolved edges that carry explicit
// candidate targets without materializing unrelated graph edges.
type ContextCandidateEdgeReader interface {
	CandidateEdgesByTargetIDsContext(context.Context, []string) ([]*basetypes.Edge, error)
}

// ContextProjectionRevisionReader exposes the projection mutation revision.
type ContextProjectionRevisionReader interface {
	ProjectionRevisionContext(context.Context) (uint64, error)
}

// ContextAnalysisContractValidator validates persisted analysis contracts.
type ContextAnalysisContractValidator interface {
	ValidateAnalysisContractContext(context.Context) error
}

// MutationWriter is the cancellation-aware graph mutation surface.
type MutationWriter interface {
	AddNodeContext(context.Context, *basetypes.Node) error
	AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
	AddEdgeContext(context.Context, *basetypes.Edge) error
	SetEdgeProvenanceContext(context.Context, *basetypes.Edge, string) (bool, error)
	PersistEdgeAttributesContext(context.Context, *basetypes.Edge) error
	ReindexEdgeByKeyContext(context.Context, basetypes.EdgeKey, *basetypes.Edge) error
	ReindexEdgesContext(context.Context, []EdgeReindex) error
	SetEdgeProvenanceBatchContext(context.Context, []EdgeProvenanceUpdate) (int, error)
	RemoveEdgeContext(context.Context, string, string, basetypes.EdgeKind) (bool, error)
	RemoveEdgesByKeyContext(context.Context, []basetypes.EdgeKey) (int, error)
	ApplyEdgeMutationContext(context.Context, basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error)
	RemoveNodesByIDContext(context.Context, []string) (nodesRemoved, edgesRemoved int, err error)
	EvictFileContext(context.Context, string) (nodesRemoved, edgesRemoved int, err error)
	EvictRepoContext(context.Context, scope.RepositoryScope) (nodesRemoved, edgesRemoved int, err error)
}

// ValueFlowDiagnosticDetailCompactor removes verbose per-node Value Flow
// diagnostic details after resolver passes have consumed them. Compact gap
// codes remain persisted so queries continue to report incomplete evidence.
type ValueFlowDiagnosticDetailCompactor interface {
	CompactValueFlowDiagnosticDetailsContext(context.Context, scope.RepositoryScope) (int, error)
}

// FileInvalidationWriter removes generated data owned by repository files.
type FileInvalidationWriter interface {
	InvalidateFilesContext(context.Context, scope.CodeScope, []string) (nodesRemoved, edgesRemoved int, err error)
}

// BackendIdentity identifies a graph backend.
type BackendIdentity interface {
	BackendName() string
}

// Store is the unified persistence interface.
type Store interface {
	ContextReader
	MutationWriter
	AcquireResolution(context.Context) (release func(), err error)
}

// ContextGraphWriter reads graph state and persists derived mutations.
type ContextGraphWriter interface {
	ContextReader
	MutationWriter
}

// ContextResolutionCoordinator serializes resolver mutations.
type ContextResolutionCoordinator interface {
	AcquireResolution(context.Context) (release func(), err error)
}

// ContextConstantValueWriter persists constant values by scope and node ID.
type ContextConstantValueWriter interface {
	ReplaceConstantValuesContext(context.Context, string, string, []ConstantValueRow) error
	BulkSetConstantValuesContext(context.Context, string, []ConstantValueRow) error
	DeleteConstantValuesByFilesContext(context.Context, string, []string) error
}

// ContextConstantValueReader reads constant values by scope and node ID.
type ContextConstantValueReader interface {
	ConstantValuesByNodeIDsContext(context.Context, string, []string) (map[string]string, error)
}

// RepoIndexStateWriter persists repository freshness state.
type RepoIndexStateWriter interface {
	SetRepoIndexStateContext(context.Context, RepoIndexState) error
}

// RepoIndexStateReader reads repository freshness state.
type RepoIndexStateReader interface {
	GetRepoIndexStateContext(context.Context, string) (RepoIndexState, bool, error)
}

// DBStatReporter reports database and WAL disk usage.
type DBStatReporter interface {
	DBStats() (dbBytes, walBytes int64)
}

// ShadowLoadCapable accepts an in-memory shadow graph.
type ShadowLoadCapable interface {
	BeginShadowLoadContext(context.Context) error
	FinishShadowLoadContext(context.Context) error
}

// ShadowBatchWriter writes batches inside a shadow transaction.
type ShadowBatchWriter interface {
	AddShadowBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
	AbortShadowLoadContext(context.Context) error
}

// ScopedShadowLoadCapable adds repository replacement semantics.
type ScopedShadowLoadCapable interface {
	ShadowLoadCapable
	BeginShadowLoadForRepoContext(context.Context, scope.RepositoryScope) error
}

// ScopedShadowBatchWriter stages import bindings with shadow graph rows.
type ScopedShadowBatchWriter interface {
	ScopedShadowLoadCapable
	AddShadowImportBindingsContext(context.Context, []ImportBinding) error
}

// ScopedShadowMetadataWriter stages freshness metadata with shadow graph rows.
type ScopedShadowMetadataWriter interface {
	ScopedShadowBatchWriter
	AddShadowMetadataContext(context.Context, map[string]int64, RepoIndexState) error
}

// ContextSidecarSnapshotReader reads auxiliary facts for snapshot staging.
type ContextSidecarSnapshotReader interface {
	SidecarSnapshotContext(context.Context) (SidecarSnapshot, error)
}

// ScopedShadowSidecarWriter stages auxiliary facts in a shadow transaction.
type ScopedShadowSidecarWriter interface {
	ScopedShadowBatchWriter
	AddShadowSidecarsContext(context.Context, SidecarSnapshot) error
}

// SymbolHit is a storage-backed symbol search result.
type SymbolHit struct {
	NodeID string
	Score  float64
}

// SymbolBundle combines a symbol node with adjacent edges.
type SymbolBundle struct {
	Node     *basetypes.Node
	Score    float64
	InEdges  []*basetypes.Edge
	OutEdges []*basetypes.Edge
}

// ContextSymbolBundleSearcher provides aggregate symbol search.
type ContextSymbolBundleSearcher interface {
	SearchSymbolBundlesContext(context.Context, string, int) ([]SymbolBundle, error)
}

// NodeFanRow contains a node's fan-in and fan-out counts.
type NodeFanRow struct {
	NodeID string
	FanIn  int
	FanOut int
}

// ContextNodeFanAggregator computes node fan-in and fan-out in bulk.
type ContextNodeFanAggregator interface {
	NodeFanCountsContext(context.Context, []string, []basetypes.EdgeKind, []basetypes.EdgeKind) ([]NodeFanRow, error)
}

// ContextFileMtimeReplacer atomically replaces a repository file-time snapshot.
type ContextFileMtimeReplacer interface {
	ReplaceFileMtimesContext(context.Context, string, map[string]int64) error
}

// ContextFileMtimeReader reads a repository file-time snapshot.
type ContextFileMtimeReader interface {
	FileMtimesContext(context.Context, string) (map[string]int64, error)
}

// ContextFileMtimeInvalidator removes stale file-time entries.
type ContextFileMtimeInvalidator interface {
	DeleteFileMtimesContext(context.Context, string, []string) error
}

// RepoIndexStateInvalidator removes a repository freshness record.
type RepoIndexStateInvalidator interface {
	InvalidateRepoIndexStateContext(context.Context, string) error
}

// ContextFileSubGraphReader reads a file node, symbols, and related edges.
type ContextFileSubGraphReader interface {
	GetFileSubGraphContext(context.Context, string) (nodes []*basetypes.Node, edges []*basetypes.Edge, err error)
}

// ContextAnalysisReader groups storage-side analysis projections.
type ContextAnalysisReader interface {
	ContextNodeFanAggregator
	ContextFileSubGraphReader
}

// RepoIndexState records repository-level index freshness provenance.
type RepoIndexState struct {
	ScopeID                  string
	WorkspaceID              string
	RepoPrefix               string
	ProjectID                string
	IndexedSHA               string
	Dirty                    bool
	IndexedAt                int64
	WorkspaceFP              string
	NodeCount                int
	EdgeCount                int
	AnalysisContractSnapshot string
}

// ErrContextReaderUnavailable identifies an unavailable strict context reader.
var ErrContextReaderUnavailable = errors.New("graph store: context reader unavailable")

// ErrContextReadSessionClosed identifies a reader used after its session ended.
var ErrContextReadSessionClosed = errors.New("graph store: context read session closed")

// ErrNilContext identifies an operation invoked without a caller context.
var ErrNilContext = errors.New("graph store: nil context")
