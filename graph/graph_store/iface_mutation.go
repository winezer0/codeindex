package graph_store

import (
	"context"
	"sync"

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
	ReindexEdgeContext(context.Context, *basetypes.Edge, string) error
	ReindexEdgesContext(context.Context, []EdgeReindex) error
	SetEdgeProvenanceBatchContext(context.Context, []EdgeProvenanceUpdate) (int, error)
	RemoveEdgeContext(context.Context, string, string, basetypes.EdgeKind) (bool, error)
	EvictFileContext(context.Context, string) (nodesRemoved, edgesRemoved int, err error)
	EvictRepoContext(context.Context, string) (nodesRemoved, edgesRemoved int, err error)
}

// GraphMutationPort exposes the core graph mutation capabilities.
//
// Query code should depend on ContextReader instead. Store embeds this port
// for compatibility with parser and resolver flows that coordinate reads and
// writes through one backend object.
type GraphMutationPort interface {
	// AddNode adds a single node.
	AddNode(n *basetypes.Node)

	// AddBatch adds nodes and edge relations in bulk.
	AddBatch(nodes []*basetypes.Node, edges []*basetypes.Edge)

	// AddEdge adds a single edge relation.
	AddEdge(e *basetypes.Edge)

	// SetEdgeProvenance updates the resolution origin of one edge.
	SetEdgeProvenance(e *basetypes.Edge, newOrigin string) bool

	// PersistEdgeAttributes persists mutable attributes for an existing edge.
	PersistEdgeAttributes(e *basetypes.Edge)

	// ReindexEdge re-indexes one edge after its target changes.
	ReindexEdge(e *basetypes.Edge, oldTo string)

	// ReindexEdges re-indexes multiple edges after their targets change.
	ReindexEdges(batch []EdgeReindex)

	// SetEdgeProvenanceBatch updates provenance for multiple edges.
	SetEdgeProvenanceBatch(batch []EdgeProvenanceUpdate) (changed int)

	// RemoveEdge removes one edge relation.
	RemoveEdge(from, to string, kind basetypes.EdgeKind) bool

	// EvictFile removes all graph data under a file.
	EvictFile(filePath string) (nodesRemoved, edgesRemoved int)

	// EvictRepo removes all graph data under a repository.
	EvictRepo(repoPrefix string) (nodesRemoved, edgesRemoved int)

	// ResolveMutex returns the backend-owned mutation coordination mutex.
	ResolveMutex() *sync.Mutex
}
