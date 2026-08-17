package query

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func readNode(ctx context.Context, store graph_store.ContextReader, id string) (*basetypes.Node, error) {
	return store.GetNodeContext(ctx, id)
}

func readNodeByQualName(ctx context.Context, store graph_store.ContextReader, name string) (*basetypes.Node, error) {
	return store.GetNodeByQualNameContext(ctx, name)
}

func readNodesByName(ctx context.Context, store graph_store.ContextReader, name string) ([]*basetypes.Node, error) {
	return store.FindNodesByNameContext(ctx, name)
}

func readNodesContaining(ctx context.Context, store graph_store.ContextReader, name string, limit int) ([]*basetypes.Node, error) {
	return store.FindNodesByNameContainingContext(ctx, name, limit)
}

func readInEdges(ctx context.Context, store graph_store.ContextReader, id string) ([]*basetypes.Edge, error) {
	return store.GetInEdgesContext(ctx, id)
}

func readOutEdges(ctx context.Context, store graph_store.ContextReader, id string) ([]*basetypes.Edge, error) {
	return store.GetOutEdgesContext(ctx, id)
}

func readAllNodes(ctx context.Context, store graph_store.ContextReader) ([]*basetypes.Node, error) {
	return store.AllNodesContext(ctx)
}

func readFileNodes(ctx context.Context, store graph_store.ContextReader, path string) ([]*basetypes.Node, error) {
	return store.GetFileNodesContext(ctx, path)
}

func readNodesByKind(ctx context.Context, store graph_store.ContextReader, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	return store.NodesByKindContext(ctx, kind)
}

func readRepoPrefixes(ctx context.Context, store graph_store.ContextReader) ([]string, error) {
	return store.RepoPrefixesContext(ctx)
}

func readStats(ctx context.Context, store graph_store.ContextReader) (graph_store.GraphStats, error) {
	return store.StatsContext(ctx)
}

func readRepoStats(ctx context.Context, store graph_store.ContextReader) (map[string]graph_store.GraphStats, error) {
	return store.RepoStatsContext(ctx)
}
