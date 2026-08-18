package query

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

func readNode(ctx context.Context, store graph_store.ContextReader, id string) (*basetypes.Node, error) {
	node, err := store.GetNodeContext(ctx, id)
	return node, wrapBackendError("get_node", err)
}

func readNodeByQualName(ctx context.Context, store graph_store.ContextReader, name string) (*basetypes.Node, error) {
	node, err := store.GetNodeByQualNameContext(ctx, name)
	return node, wrapBackendError("get_node_by_qualname", err)
}

func readNodesByName(ctx context.Context, store graph_store.ContextReader, name string) ([]*basetypes.Node, error) {
	nodes, err := store.FindNodesByNameContext(ctx, name)
	return nodes, wrapBackendError("find_nodes_by_name", err)
}

func readNodesContaining(ctx context.Context, store graph_store.ContextReader, name string, limit int) ([]*basetypes.Node, error) {
	nodes, err := store.FindNodesByNameContainingContext(ctx, name, limit)
	return nodes, wrapBackendError("find_nodes_containing", err)
}

func readInEdges(ctx context.Context, store graph_store.ContextReader, id string) ([]*basetypes.Edge, error) {
	edges, err := store.GetInEdgesContext(ctx, id)
	return edges, wrapBackendError("get_in_edges", err)
}

func readOutEdges(ctx context.Context, store graph_store.ContextReader, id string) ([]*basetypes.Edge, error) {
	edges, err := store.GetOutEdgesContext(ctx, id)
	return edges, wrapBackendError("get_out_edges", err)
}

func readAllNodes(ctx context.Context, store graph_store.ContextReader) ([]*basetypes.Node, error) {
	nodes, err := store.AllNodesContext(ctx)
	return nodes, wrapBackendError("all_nodes", err)
}

func readFileNodes(ctx context.Context, store graph_store.ContextReader, path string) ([]*basetypes.Node, error) {
	nodes, err := store.GetFileNodesContext(ctx, path)
	return nodes, wrapBackendError("get_file_nodes", err)
}

func readNodesByKind(ctx context.Context, store graph_store.ContextReader, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	nodes, err := store.NodesByKindContext(ctx, kind)
	return nodes, wrapBackendError("nodes_by_kind", err)
}

func readRepoPrefixes(ctx context.Context, store graph_store.ContextReader) ([]string, error) {
	repos, err := store.RepoPrefixesContext(ctx)
	return repos, wrapBackendError("repo_prefixes", err)
}

func readStats(ctx context.Context, store graph_store.ContextReader) (graph_store.GraphStats, error) {
	stats, err := store.StatsContext(ctx)
	return stats, wrapBackendError("stats", err)
}

func readRepoStats(ctx context.Context, store graph_store.ContextReader) (map[string]graph_store.GraphStats, error) {
	stats, err := store.RepoStatsContext(ctx)
	return stats, wrapBackendError("repo_stats", err)
}

func wrapBackendError(op string, err error) error {
	return toolscontract.WrapBackendError(op, err)
}
