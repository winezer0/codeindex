package queryserv

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// httpContractPath extracts the transport path from a persisted HTTP contract identity.
func httpContractPath(value string) string {
	value = strings.TrimSpace(value)
	parts := strings.SplitN(value, "::", 3)
	if len(parts) == 3 && strings.EqualFold(strings.TrimSpace(parts[0]), "http") {
		if path := strings.TrimSpace(parts[2]); path != "" {
			return path
		}
	}
	return value
}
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
	edges, err := graph_store.ReadInEdgesStrict(ctx, store, id)
	return edges, wrapBackendError("get_in_edges", err)
}
func readOutEdges(ctx context.Context, store graph_store.ContextReader, id string) ([]*basetypes.Edge, error) {
	edges, err := graph_store.ReadOutEdgesStrict(ctx, store, id)
	return edges, wrapBackendError("get_out_edges", err)
}
func readAllNodes(ctx context.Context, store graph_store.ContextReader) ([]*basetypes.Node, error) {
	nodes, err := graph_store.ReadAllNodesStrict(ctx, store)
	return nodes, wrapBackendError("all_nodes", err)
}
func readAllEdges(ctx context.Context, store graph_store.ContextReader) ([]*basetypes.Edge, error) {
	edges, err := graph_store.ReadAllEdgesStrict(ctx, store)
	return edges, wrapBackendError("all_edges", err)
}
func readFileNodes(ctx context.Context, store graph_store.ContextReader, path string) ([]*basetypes.Node, error) {
	nodes, err := graph_store.ReadFileNodesStrict(ctx, store, path)
	return nodes, wrapBackendError("get_file_nodes", err)
}
func readNodesByKind(ctx context.Context, store graph_store.ContextReader, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	seq, err := graph_store.ReadNodesByKindStrict(ctx, store, kind)
	if err != nil {
		return nil, wrapBackendError("nodes_by_kind", err)
	}
	nodes := make([]*basetypes.Node, 0)
	for node := range seq {
		nodes = append(nodes, node)
	}
	return nodes, nil
}
func readRepoPrefixValues(ctx context.Context, store graph_store.ContextReader) ([]string, error) {
	if registry, ok := store.(graph_store.ScopeRegistry); ok {
		scopes, err := registry.ListScopesContext(ctx, scope.ScopeFilter{})
		if err != nil {
			return nil, wrapBackendError("repo_prefixes", err)
		}
		seen := make(map[string]struct{}, len(scopes))
		for _, value := range scopes {
			if value.RepoPrefix != "" {
				seen[value.RepoPrefix] = struct{}{}
			}
		}
		if len(seen) > 0 {
			return sortedStrings(seen), nil
		}
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, store)
	if err != nil {
		return nil, wrapBackendError("repo_prefixes", err)
	}
	seen := make(map[string]struct{})
	for _, node := range nodes {
		if node != nil && node.RepoPrefix != "" {
			seen[node.RepoPrefix] = struct{}{}
		}
	}
	return sortedStrings(seen), nil
}
func sortedStrings(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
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
