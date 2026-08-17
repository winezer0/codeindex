package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ContextReaderV2 = (*Graph)(nil)
var _ graph_store.ContextQueryReader = (*Graph)(nil)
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

func contextErr(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}
