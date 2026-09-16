package incremental

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// PackageNodes queries package nodes without forcing a full graph scan when
// the backend provides a context-aware node query.
func PackageNodes(ctx context.Context, reader graph_store.ContextReader, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if queryReader, ok := reader.(graph_store.ContextNodeQueryReader); ok {
		return queryReader.QueryNodesContext(ctx, query)
	}
	return graph_store.ReadAllNodesStrict(ctx, reader)
}

// UnitFiles groups persisted file nodes by code-unit identity.
func UnitFiles(ctx context.Context, reader graph_store.ContextReader) (map[string]map[string]struct{}, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, reader, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	result := make(map[string]map[string]struct{})
	for node := range nodes {
		if node == nil || node.UnitID == "" || node.FilePath == "" {
			continue
		}
		paths := result[node.UnitID]
		if paths == nil {
			paths = make(map[string]struct{})
			result[node.UnitID] = paths
		}
		paths[node.FilePath] = struct{}{}
	}
	return result, nil
}
