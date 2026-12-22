package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ContextAdjacencyQueryReader = (*Store)(nil)
var _ graph_store.ContextAdjacencyQueryReader = (*readSessionReader)(nil)

// QueryAdjacencyContext filters exact kinds through the existing endpoint indexes and full edge decoder.
// Catalog queries have endpoint joins, sorting and scope semantics unsuitable for raw traversal inputs.
func (s *Store) QueryAdjacencyContext(ctx context.Context, query graph_store.AdjacencyQuery) (map[string][]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	ids := uniqueIDs(query.NodeIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	column := "from_id"
	if query.Incoming {
		column = "to_id"
	}
	result := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		result[id] = nil
	}
	for start := 0; start < len(ids); start += lookupChunkSize {
		chunk := ids[start:min(start+lookupChunkSize, len(ids))]
		sql := `SELECT ` + lookupEdgeCols + ` FROM edges WHERE ` + column + ` IN (` + placeholders(len(chunk)) + `)`
		args := stringArgs(chunk)
		if len(query.Kinds) > 0 {
			sql += ` AND kind IN (` + placeholders(len(query.Kinds)) + `)`
			for _, kind := range query.Kinds {
				args = append(args, string(kind))
			}
		}
		edges, err := queryEdgesRowsContext(ctx, s.readQueryer(ctx), sql, args...)
		if err != nil {
			return nil, err
		}
		for _, edge := range edges {
			id := edge.From
			if query.Incoming {
				id = edge.To
			}
			result[id] = append(result[id], edge)
		}
	}
	return result, contextErr(ctx)
}

// QueryAdjacencyContext keeps filtered reads bound to the live transaction and lease context.
func (r *readSessionReader) QueryAdjacencyContext(ctx context.Context, query graph_store.AdjacencyQuery) (map[string][]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.QueryAdjacencyContext(ctx, query)
}
