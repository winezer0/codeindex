package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ContextQueryReader = (*Graph)(nil)
var _ graph_store.ContextStructuredQueryReader = (*Graph)(nil)
var _ graph_store.ContextReader = (*Graph)(nil)

// GetNodeContext reads a node while honoring context cancellation.
func (g *Graph) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	node := g.getNode(id)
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
		if node := g.getNode(id); node != nil {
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
	edges := g.getOutEdges(nodeID)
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
	edges := g.getInEdges(nodeID)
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
		if id == "" {
			continue
		}
		out[id] = g.getOutEdges(id)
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
		if id == "" {
			continue
		}
		out[id] = g.getInEdges(id)
	}
	return out, nil
}

// AllNodesContext returns a graph snapshot while honoring cancellation.
func (g *Graph) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.allNodes()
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
	edges := g.allEdges()
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return edges, nil
}

// MethodDispatchInputsContext reads only method-dispatch facts from one memory snapshot.
func (g *Graph) MethodDispatchInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, nil, err
	}
	g.lockAllRead()
	defer g.unlockAllRead()
	var nodes []*basetypes.Node
	var edges []*basetypes.Edge
	for _, shard := range g.shards {
		for _, node := range shard.nodes {
			if node != nil && (node.Kind == basetypes.KindMethod || node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface) {
				nodes = append(nodes, node)
			}
		}
		for _, adjacent := range shard.outEdges {
			for _, edge := range adjacent {
				if edge != nil && (edge.Kind == basetypes.EdgeMemberOf || edge.Kind == basetypes.EdgeImplements || edge.Kind == basetypes.EdgeExtends) {
					edges = append(edges, edge)
				}
			}
		}
	}
	return nodes, edges, contextErr(ctx)
}

// CandidateEdgesByTargetIDsContext returns unresolved edges indexed by explicit candidates.
func (g *Graph) CandidateEdgesByTargetIDsContext(ctx context.Context, targetIDs []string) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	wanted := make(map[string]struct{}, len(targetIDs))
	for _, id := range targetIDs {
		if id != "" {
			wanted[id] = struct{}{}
		}
	}
	all := g.allEdges()
	result := make([]*basetypes.Edge, 0)
	for _, edge := range all {
		if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		for _, id := range candidateTargetIDs(edge.Meta) {
			if _, exists := wanted[id]; exists {
				result = append(result, edge)
				break
			}
		}
	}
	return result, contextErr(ctx)
}

func candidateTargetIDs(meta map[string]any) []string {
	result := make([]string, 0)
	if values, ok := meta[basetypes.MetaCandidateIDs].([]string); ok {
		result = append(result, values...)
	}
	switch values := meta[basetypes.MetaCandidateEvidence].(type) {
	case []basetypes.CandidateEvidence:
		for _, value := range values {
			result = append(result, value.CandidateID)
		}
	case []any:
		for _, value := range values {
			if item, ok := value.(map[string]any); ok {
				if id, ok := item["candidate_id"].(string); ok {
					result = append(result, id)
				}
			}
		}
	}
	return result
}

// StatsContext returns graph statistics while honoring cancellation at the
// snapshot boundary. The in-memory aggregation itself is synchronous.
func (g *Graph) StatsContext(ctx context.Context) (graph_store.GraphStats, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.GraphStats{}, err
	}
	stats := g.stats()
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
	stats := g.repoStats()
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return stats, nil
}
func (g *Graph) GetNodeByQualNameContext(ctx context.Context, name string) (*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	node := g.getNodeByQualName(name)
	return node, contextErr(ctx)
}
func (g *Graph) GetNodesByQualNamesContext(ctx context.Context, names []string) (map[string]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	values := g.getNodesByQualNames(names)
	return values, contextErr(ctx)
}
func (g *Graph) FindNodesByNameContext(ctx context.Context, name string) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.findNodesByName(name)
	return nodes, contextErr(ctx)
}
func (g *Graph) FindNodesByNameContainingContext(ctx context.Context, name string, limit int) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.findNodesByNameContaining(name, limit)
	return nodes, contextErr(ctx)
}
func (g *Graph) FindNodesByNamesContext(ctx context.Context, names []string) (map[string][]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	values := g.findNodesByNames(names)
	return values, contextErr(ctx)
}
func (g *Graph) GetFileNodesContext(ctx context.Context, path string) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := g.getFileNodes(path)
	return nodes, contextErr(ctx)
}
func (g *Graph) NodesByKindContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	var nodes []*basetypes.Node
	for node := range g.nodesByKind(kind) {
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
	for edge := range g.edgesByKind(kind) {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		edges = append(edges, edge)
	}
	return edges, nil
}
func (g *Graph) EdgesWithUnresolvedTargetContext(ctx context.Context) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	var edges []*basetypes.Edge
	for edge := range g.edgesWithUnresolvedTarget() {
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
	return g.nodeCount(), contextErr(ctx)
}
func (g *Graph) EdgeCountContext(ctx context.Context) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	return g.edgeCount(), contextErr(ctx)
}
func (g *Graph) EdgeIdentityRevisionsContext(ctx context.Context) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	return g.EdgeIdentityRevisions(), contextErr(ctx)
}

// ProjectionRevisionContext returns the authoritative graph projection revision.
func (g *Graph) ProjectionRevisionContext(ctx context.Context) (uint64, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	return g.edgeMutGen.Load(), contextErr(ctx)
}
func (g *Graph) VerifyEdgeIdentitiesContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if err := g.VerifyEdgeIdentities(); err != nil {
		return err
	}
	return contextErr(ctx)
}
func contextErr(ctx context.Context) error {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	return ctx.Err()
}
