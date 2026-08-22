package graph_store

import (
	"context"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// MutationWriter is the cancellation-aware graph mutation surface. Context
// is checked before a mutation starts and before a backend enters a potentially
// expensive batch operation.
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
	RemoveNodesByIDContext(context.Context, []string) (nodesRemoved, edgesRemoved int, err error)
	EvictFileContext(context.Context, string) (nodesRemoved, edgesRemoved int, err error)
	EvictRepoContext(context.Context, scope.RepositoryScope) (nodesRemoved, edgesRemoved int, err error)
}

// FileInvalidationWriter atomically removes all generated data owned by a set
// of repository files while preserving user-configured import bindings.
type FileInvalidationWriter interface {
	InvalidateFilesContext(context.Context, scope.CodeScope, []string) (nodesRemoved, edgesRemoved int, err error)
}
