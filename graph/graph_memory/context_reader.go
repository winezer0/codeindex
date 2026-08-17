package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ContextQueryReader = (*Graph)(nil)
var _ graph_store.ContextNodeQueryReader = (*Graph)(nil)
var _ graph_store.ContextReadPort = (*Graph)(nil)
var _ graph_store.ContextImportBindingReader = (*Graph)(nil)

// GetNodeContext reads a node while honoring context cancellation.
func (g *Graph) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	node := g.GetNode(id)
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return node, nil
}

// GetNodesByIDsContext reads a batch of nodes while honoring context cancellation.
func (g *Graph) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	out := make(map[string]*basetypes.Node, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, exists := out[id]; exists {
			continue
		}
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		if node := g.GetNode(id); node != nil {
			out[id] = node
		}
	}
	return out, contextErr(ctx)
}

// GetOutEdgesContext reads outgoing edges while honoring context cancellation.
func (g *Graph) GetOutEdgesContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	edges := g.GetOutEdges(nodeID)
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return edges, nil
}

// GetInEdgesContext reads incoming edges while honoring context cancellation.
func (g *Graph) GetInEdgesContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	edges := g.GetInEdges(nodeID)
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return edges, nil
}

func (g *Graph) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		out[id] = g.GetOutEdges(id)
	}
	return out, nil
}

func (g *Graph) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		out[id] = g.GetInEdges(id)
	}
	return out, nil
}

// AllNodesContext returns a graph snapshot while honoring cancellation.
func (g *Graph) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.AllNodes()
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return nodes, nil
}

// AllEdgesContext returns a graph snapshot while honoring cancellation.
func (g *Graph) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	edges := g.AllEdges()
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return edges, nil
}

// StatsContext returns graph statistics while honoring cancellation at the
// snapshot boundary. The in-memory aggregation itself is synchronous.
func (g *Graph) StatsContext(ctx context.Context) (graph_store.GraphStats, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.GraphStats{}, err
	}
	stats := g.Stats()
	if err := contextErr(ctx); err != nil {
		return graph_store.GraphStats{}, err
	}
	return stats, nil
}

// RepoStatsContext returns per-repository statistics while honoring
// cancellation at the snapshot boundary.
func (g *Graph) RepoStatsContext(ctx context.Context) (map[string]graph_store.GraphStats, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	stats := g.RepoStats()
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return stats, nil
}

func (g *Graph) GetNodeByQualNameContext(ctx context.Context, name string) (*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	node := g.GetNodeByQualName(name)
	return node, contextErr(ctx)
}

func (g *Graph) FindNodesByNameContext(ctx context.Context, name string) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.FindNodesByName(name)
	return nodes, contextErr(ctx)
}

func (g *Graph) FindNodesByNameContainingContext(ctx context.Context, name string, limit int) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.FindNodesByNameContaining(name, limit)
	return nodes, contextErr(ctx)
}

func (g *Graph) GetFileNodesContext(ctx context.Context, path string) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.GetFileNodes(path)
	return nodes, contextErr(ctx)
}

func (g *Graph) GetRepoNodesContext(ctx context.Context, repo string) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.GetRepoNodes(repo)
	return nodes, contextErr(ctx)
}

func (g *Graph) RepoPrefixesContext(ctx context.Context) ([]string, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	values := g.RepoPrefixes()
	return values, contextErr(ctx)
}

func (g *Graph) GetRepoEdgesContext(ctx context.Context, repo string) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	edges := g.GetRepoEdges(repo)
	return edges, contextErr(ctx)
}

func (g *Graph) NodesByKindContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	var nodes []*basetypes.Node
	for node := range g.NodesByKind(kind) {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func (g *Graph) EdgesByKindContext(ctx context.Context, kind basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	var edges []*basetypes.Edge
	for edge := range g.EdgesByKind(kind) {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		edges = append(edges, edge)
	}
	return edges, nil
}

func (g *Graph) NodeCountContext(ctx context.Context) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	return g.NodeCount(), contextErr(ctx)
}

func (g *Graph) EdgeCountContext(ctx context.Context) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	return g.EdgeCount(), contextErr(ctx)
}

func (g *Graph) EdgeIdentityRevisionsContext(ctx context.Context) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	return g.EdgeIdentityRevisions(), contextErr(ctx)
}

func contextErr(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}
