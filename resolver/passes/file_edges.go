package passes

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RunFileAttributionPasses orchestrates post-resolution file attribution passes.
// Returns the total number of edges rewritten.
func RunFileAttributionPasses(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	total := 0
	count, err := ResolveMethodCallRebind(ctx, g)
	if err != nil {
		return total, err
	}
	total += count
	count, err = BindBareNameScopeRefs(ctx, g)
	if err != nil {
		return total, err
	}
	total += count
	count, err = ResolveBuiltins(ctx, g)
	if err != nil {
		return total, err
	}
	total += count
	count, err = SynthesizeExternalCalls(ctx, g)
	if err != nil {
		return total, err
	}
	total += count
	return total, nil
}

// WalkFileUnresolvedEdges iterates each unresolved outgoing edge in a file.
func WalkFileUnresolvedEdges(ctx context.Context, g graph_store.ContextReader, filePath string, fn func(e *basetypes.Edge, oldTo string) bool) error {
	nodes, err := graph_store.ReadFileNodesStrict(ctx, g, filePath)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		edges, err := graph_store.ReadOutEdgesStrict(ctx, g, n.ID)
		if err != nil {
			return err
		}
		for _, e := range edges {
			if e == nil || !isUnresolvedTarget(e.To) {
				continue
			}
			oldTo := e.To
			fn(e, oldTo)
		}
	}
	return nil
}

func isUnresolvedTarget(to string) bool {
	targetNode := basetypes.ParseToNode(to)
	return !targetNode.IsResolved && targetNode.Name != ""
}

// Ensure basetypes is used.
var _ = basetypes.EdgeCalls
