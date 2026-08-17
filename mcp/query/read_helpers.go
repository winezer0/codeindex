package query

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var backgroundReadContext = context.Background()

func readNode(store graph_store.ContextReadPort, id string) *basetypes.Node {
	node, _ := store.GetNodeContext(backgroundReadContext, id)
	return node
}

func readNodeByQualName(store graph_store.ContextReadPort, name string) *basetypes.Node {
	node, _ := store.GetNodeByQualNameContext(backgroundReadContext, name)
	return node
}

func readNodesByName(store graph_store.ContextReadPort, name string) []*basetypes.Node {
	nodes, _ := store.FindNodesByNameContext(backgroundReadContext, name)
	return nodes
}

func readNodesContaining(store graph_store.ContextReadPort, name string, limit int) []*basetypes.Node {
	nodes, _ := store.FindNodesByNameContainingContext(backgroundReadContext, name, limit)
	return nodes
}

func readInEdges(store graph_store.ContextReadPort, id string) []*basetypes.Edge {
	edges, _ := store.GetInEdgesContext(backgroundReadContext, id)
	return edges
}

func readOutEdges(store graph_store.ContextReadPort, id string) []*basetypes.Edge {
	edges, _ := store.GetOutEdgesContext(backgroundReadContext, id)
	return edges
}

func readAllNodes(store graph_store.ContextReadPort) []*basetypes.Node {
	nodes, _ := store.AllNodesContext(backgroundReadContext)
	return nodes
}

func readFileNodes(store graph_store.ContextReadPort, path string) []*basetypes.Node {
	nodes, _ := store.GetFileNodesContext(backgroundReadContext, path)
	return nodes
}

func readNodesByKind(store graph_store.ContextReadPort, kind basetypes.NodeKind) []*basetypes.Node {
	nodes, _ := store.NodesByKindContext(backgroundReadContext, kind)
	return nodes
}

func readRepoPrefixes(store graph_store.ContextReadPort) []string {
	values, _ := store.RepoPrefixesContext(backgroundReadContext)
	return values
}

func readStats(store graph_store.ContextReadPort) graph_store.GraphStats {
	stats, _ := store.StatsContext(backgroundReadContext)
	return stats
}

func readRepoStats(store graph_store.ContextReadPort) map[string]graph_store.GraphStats {
	stats, _ := store.RepoStatsContext(backgroundReadContext)
	return stats
}
