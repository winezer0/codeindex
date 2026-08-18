package passes

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RunFileAttributionPasses orchestrates post-resolution file attribution passes.
// Returns the total number of edges rewritten.
func RunFileAttributionPasses(ctx context.Context, g graph_store.Store) int {
	total := 0
	total += ResolveMethodCallRebind(ctx, g)
	total += BindBareNameScopeRefs(ctx, g)
	total += ResolveBuiltins(ctx, g)
	total += SynthesizeExternalCalls(ctx, g)
	return total
}

// WalkFileUnresolvedEdges iterates each unresolved outgoing edge in a file.
func WalkFileUnresolvedEdges(ctx context.Context, g graph_store.Store, filePath string, fn func(e *basetypes.Edge, oldTo string) bool) {
	for _, n := range graph_store.ReadFileNodesOrZero(ctx, g, filePath) {
		for _, e := range graph_store.ReadOutEdgesOrZero(ctx, g, n.ID) {
			if e == nil || !isUnresolvedTarget(e.To) {
				continue
			}
			oldTo := e.To
			fn(e, oldTo)
		}
	}
}

func isUnresolvedTarget(to string) bool {
	targetNode := basetypes.ParseToNode(to)
	return !targetNode.IsResolved && targetNode.Name != ""
}

// Ensure basetypes is used.
var _ = basetypes.EdgeCalls
