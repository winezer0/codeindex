package traverse

import (
	"context"
	"iter"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func (r *factsOverlayReader) fullReader() (graph_store.ContextReader, error) {
	if r == nil || r.fullBase == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return r.fullBase, nil
}

func (r *factsOverlayReader) StatsContext(ctx context.Context) (graph_store.GraphStats, error) {
	base, err := r.fullReader()
	if err != nil {
		return graph_store.GraphStats{}, err
	}
	return base.StatsContext(ctx)
}

func (r *factsOverlayReader) RepoStatsContext(ctx context.Context) (map[string]graph_store.GraphStats, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	return base.RepoStatsContext(ctx)
}

func (r *factsOverlayReader) ProjectionRevisionContext(ctx context.Context) (uint64, error) {
	base, err := r.fullReader()
	if err != nil {
		return 0, err
	}
	return base.ProjectionRevisionContext(ctx)
}

const overlaySnapshotSeparator = ":"

// SnapshotIdentityContext keeps the base revision and overlay content in one cache identity.
func (r *factsOverlayReader) SnapshotIdentityContext(ctx context.Context) (string, error) {
	base, err := r.fullReader()
	if err != nil {
		return "", err
	}
	identity, err := graph_store.CurrentSnapshotIdentity(ctx, base)
	if err != nil {
		return "", err
	}
	return identity + overlaySnapshotSeparator + r.snapshotIdentity, nil
}

func (r *factsOverlayReader) GetNodeByQualNameContext(ctx context.Context, qualName string) (*basetypes.Node, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	node, err := base.GetNodeByQualNameContext(ctx, qualName)
	if err != nil {
		return nil, err
	}
	if node != nil {
		return mergeOverlayNode(node, r.byID[node.ID])
	}
	for _, candidate := range r.allNodes {
		if candidate != nil && candidate.QualName == qualName {
			return candidate, nil
		}
	}
	return node, err
}

func (r *factsOverlayReader) GetNodesByQualNamesContext(ctx context.Context, names []string) (map[string]*basetypes.Node, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	result, err := base.GetNodesByQualNamesContext(ctx, names)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = make(map[string]*basetypes.Node)
	}
	for _, node := range r.allNodes {
		if node == nil || node.QualName == "" {
			continue
		}
		for _, name := range names {
			if node.QualName == name {
				if existing := result[name]; existing != nil && existing.ID != node.ID {
					continue
				}
				merged, err := mergeOverlayNode(result[name], node)
				if err != nil {
					return nil, err
				}
				result[name] = merged
			}
		}
	}
	return result, nil
}

func (r *factsOverlayReader) FindNodesByNameContext(ctx context.Context, name string) ([]*basetypes.Node, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	result, err := base.FindNodesByNameContext(ctx, name)
	if err != nil {
		return nil, err
	}
	return mergeOverlayNodes(result, matchingOverlayNodes(r.allNodes, func(node *basetypes.Node) bool { return node.Name == name }))
}

func (r *factsOverlayReader) FindNodesByNameContainingContext(ctx context.Context, name string, limit int) ([]*basetypes.Node, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	result, err := base.FindNodesByNameContainingContext(ctx, name, limit)
	if err != nil {
		return nil, err
	}
	return mergeOverlayNodes(result, matchingOverlayNodes(r.allNodes, func(node *basetypes.Node) bool {
		return strings.Contains(strings.ToLower(node.Name), strings.ToLower(name))
	}))
}

func (r *factsOverlayReader) FindNodesByNamesContext(ctx context.Context, names []string) (map[string][]*basetypes.Node, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	result, err := base.FindNodesByNamesContext(ctx, names)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = make(map[string][]*basetypes.Node)
	}
	for _, name := range names {
		merged, err := mergeOverlayNodes(result[name], matchingOverlayNodes(r.allNodes, func(node *basetypes.Node) bool { return node.Name == name }))
		if err != nil {
			return nil, err
		}
		result[name] = merged
	}
	return result, nil
}

func (r *factsOverlayReader) GetFileNodesContext(ctx context.Context, filePath string) ([]*basetypes.Node, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	result, err := base.GetFileNodesContext(ctx, filePath)
	if err != nil {
		return nil, err
	}
	return mergeOverlayNodes(result, matchingOverlayNodes(r.allNodes, func(node *basetypes.Node) bool { return node.FilePath == filePath }))
}

func (r *factsOverlayReader) NodesByKindContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	result, err := base.NodesByKindContext(ctx, kind)
	if err != nil {
		return nil, err
	}
	return mergeOverlayNodes(result, matchingOverlayNodes(r.allNodes, func(node *basetypes.Node) bool { return node.Kind == kind }))
}

func (r *factsOverlayReader) EdgesByKindContext(ctx context.Context, kind basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	baseSeq, err := graph_store.ReadEdgesByKindStrict(ctx, base, kind)
	if err != nil {
		return nil, err
	}
	return mergeOverlayEdges(collectEdges(baseSeq), r.allEdgesByKind(kind)), nil
}

func (r *factsOverlayReader) EdgesWithUnresolvedTargetContext(ctx context.Context) ([]*basetypes.Edge, error) {
	base, err := r.fullReader()
	if err != nil {
		return nil, err
	}
	baseSeq, err := graph_store.ReadEdgesWithUnresolvedTargetStrict(ctx, base)
	if err != nil {
		return nil, err
	}
	return mergeOverlayEdges(collectEdges(baseSeq), matchingOverlayEdges(r.allEdges, func(edge *basetypes.Edge) bool { return basetypes.IsUnresolvedTarget(edge.To) })), nil
}

func collectEdges(values iter.Seq[*basetypes.Edge]) []*basetypes.Edge {
	result := make([]*basetypes.Edge, 0)
	for edge := range values {
		result = append(result, edge)
	}
	return result
}

func (r *factsOverlayReader) NodeCountContext(ctx context.Context) (int, error) {
	nodes, err := r.AllNodesContext(ctx)
	return len(nodes), err
}

func (r *factsOverlayReader) EdgeCountContext(ctx context.Context) (int, error) {
	base, err := r.fullReader()
	if err != nil {
		return 0, err
	}
	baseEdges, err := graph_store.ReadAllEdgesStrict(ctx, base)
	if err != nil {
		return 0, err
	}
	return len(mergeOverlayEdges(baseEdges, r.allEdges)), nil
}

func (r *factsOverlayReader) EdgeIdentityRevisionsContext(ctx context.Context) (int, error) {
	base, err := r.fullReader()
	if err != nil {
		return 0, err
	}
	return base.EdgeIdentityRevisionsContext(ctx)
}

func (r *factsOverlayReader) VerifyEdgeIdentitiesContext(ctx context.Context) error {
	base, err := r.fullReader()
	if err != nil {
		return err
	}
	return base.VerifyEdgeIdentitiesContext(ctx)
}

func matchingOverlayNodes(nodes []*basetypes.Node, match func(*basetypes.Node) bool) []*basetypes.Node {
	result := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if node != nil && match(node) {
			result = append(result, node)
		}
	}
	return result
}

func matchingOverlayEdges(edges []*basetypes.Edge, match func(*basetypes.Edge) bool) []*basetypes.Edge {
	result := make([]*basetypes.Edge, 0)
	for _, edge := range edges {
		if edge != nil && match(edge) {
			result = append(result, edge)
		}
	}
	return result
}

func (r *factsOverlayReader) allEdgesByKind(kind basetypes.EdgeKind) []*basetypes.Edge {
	return matchingOverlayEdges(r.allEdges, func(edge *basetypes.Edge) bool { return edge.Kind == kind })
}
