package seed

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// queryNodes pushes exact predicates into the current snapshot without limiting candidates.
// Readers without catalog support retain the reference full-snapshot semantics.
func (r *SeedResolver) queryNodes(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if reader, ok := r.contextReader.(graph_store.ContextNodeQueryReader); ok {
		return reader.QueryNodesContext(ctx, query)
	}
	nodes, err := r.allNodes(ctx)
	if err != nil {
		return nil, err
	}
	matches := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if graph_store.NodeMatchesQuery(node, query) {
			matches = append(matches, node)
		}
	}
	return matches, nil
}
