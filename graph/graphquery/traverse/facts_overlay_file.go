package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// GetFileSubGraphContext preserves file queries on the same enriched read lease.
func (r *factsOverlayReader) GetFileSubGraphContext(ctx context.Context, path string) ([]*basetypes.Node, []*basetypes.Edge, error) {
	nodes, err := r.GetFileNodesContext(ctx, path)
	if err != nil {
		return nil, nil, err
	}
	ids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node != nil {
			ids = append(ids, node.ID)
		}
	}
	outgoing, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, r, ids)
	if err != nil {
		return nil, nil, err
	}
	incoming, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, r, ids)
	if err != nil {
		return nil, nil, err
	}
	var adjacent []*basetypes.Edge
	for _, id := range ids {
		adjacent = append(adjacent, outgoing[id]...)
		adjacent = append(adjacent, incoming[id]...)
	}
	return nodes, mergeOverlayEdges(nil, adjacent), ctx.Err()
}

// ListImportBindingsInScopeContext delegates authoritative imports without losing snapshot scope.
func (r *factsOverlayReader) ListImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, path string) ([]graph_store.ImportBinding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, ok := r.base.(interface {
		ListImportBindingsInScopeContext(context.Context, scope.CodeScope, string) ([]graph_store.ImportBinding, error)
	})
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return reader.ListImportBindingsInScopeContext(ctx, codeScope, path)
}

var _ graph_store.ContextFileSubGraphReader = (*factsOverlayReader)(nil)
