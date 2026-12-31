package graph_memory

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
	"github.com/winezer0/parser/modelutils/edgemutation"
)

func mutationContext(ctx context.Context) error {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	return ctx.Err()
}
func (g *Graph) AddNodeContext(ctx context.Context, n *basetypes.Node) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := g.validateNodesForWrite([]*basetypes.Node{n}); err != nil {
		return err
	}
	if err := registerNodeScope(g, ctx, n); err != nil {
		return err
	}
	if err := g.addNode(n); err != nil {
		return err
	}
	return mutationContext(ctx)
}
func (g *Graph) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := g.validateNodesForWrite(nodes); err != nil {
		return err
	}
	if err := g.validateEdgesForWrite(edges); err != nil {
		return err
	}
	if err := g.validateEdgeEndpoints(nodes, edges); err != nil {
		return err
	}
	edges = graphrelations.DeduplicatePersistedEdges(edges)
	for _, node := range nodes {
		if err := registerNodeScope(g, ctx, node); err != nil {
			return err
		}
	}
	if err := g.addBatch(nodes, edges); err != nil {
		return err
	}
	return mutationContext(ctx)
}

func (g *Graph) validateEdgesForWrite(edges []*basetypes.Edge) error {
	if g.scopedMode() {
		return graph_store.ValidateScopedPersistedEdges(edges)
	}
	return graph_store.ValidatePersistedEdges(edges)
}
func (g *Graph) validateEdgeEndpoints(batchNodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if !g.scopedMode() {
		for _, node := range batchNodes {
			if node != nil && node.ScopeID != "" {
				goto scoped
			}
		}
		return nil
	}
scoped:
	ids := make([]string, 0, len(edges)*2)
	seen := make(map[string]struct{}, len(edges)*2)
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		for _, id := range []string{edge.From, edge.To} {
			if id == "" {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			if basetypes.IsCanonicalUnresolvedTarget(id) {
				continue
			}
			ids = append(ids, id)
		}
	}
	existingNodes := g.getNodesByIDs(ids)
	// Size the node table from actual lookup hits rather than repeated edge endpoints.
	nodes := make(map[string]*basetypes.Node, len(batchNodes)+len(existingNodes))
	for _, node := range batchNodes {
		if node != nil && node.ID != "" {
			nodes[node.ID] = node
		}
	}
	for id, node := range existingNodes {
		nodes[id] = node
	}
	if err := graph_store.ValidateScopedEdgeEndpoints(nodes, edges); err != nil {
		if !errors.Is(err, graph_store.ErrPersistedEdgeEndpoint) {
			return err
		}
		// The full graph is needed only to retain candidate suggestions for an
		// invalid resolved endpoint. The valid write path must not rebuild it.
		allNodes := g.allNodes()
		nodes = make(map[string]*basetypes.Node, len(allNodes)+len(batchNodes))
		for _, node := range allNodes {
			if node != nil {
				nodes[node.ID] = node
			}
		}
		for _, node := range batchNodes {
			if node != nil && node.ID != "" {
				nodes[node.ID] = node
			}
		}
		return graph_store.ValidateScopedEdgeEndpoints(nodes, edges)
	}
	return nil
}
func (g *Graph) AddEdgeContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := g.validateEdgesForWrite([]*basetypes.Edge{e}); err != nil {
		return err
	}
	if err := g.validateEdgeEndpoints(nil, []*basetypes.Edge{e}); err != nil {
		return err
	}
	edges := graphrelations.DeduplicatePersistedEdges([]*basetypes.Edge{e})
	if len(edges) == 0 {
		return nil
	}
	e = edges[0]
	g.addEdge(e)
	return mutationContext(ctx)
}
func (g *Graph) SetEdgeProvenanceContext(ctx context.Context, e *basetypes.Edge, origin string) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	if err := g.validateEdgesForWrite([]*basetypes.Edge{e}); err != nil {
		return false, err
	}
	if err := g.validateEdgeEndpoints(nil, []*basetypes.Edge{e}); err != nil {
		return false, err
	}
	changed := g.setEdgeProvenance(e, origin)
	return changed, mutationContext(ctx)
}
func (g *Graph) PersistEdgeAttributesContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := g.validateEdgesForWrite([]*basetypes.Edge{e}); err != nil {
		return err
	}
	if err := g.validateEdgeEndpoints(nil, []*basetypes.Edge{e}); err != nil {
		return err
	}
	g.persistEdgeAttributes(e)
	return mutationContext(ctx)
}
func (g *Graph) ReindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := g.validateEdgesForWrite([]*basetypes.Edge{e}); err != nil {
		return err
	}
	if err := g.validateEdgeEndpoints(nil, []*basetypes.Edge{e}); err != nil {
		return err
	}
	_, err := g.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{Replacements: []basetypes.EdgeReplacement{{OldKey: oldKey, New: e}}})
	return err
}
func (g *Graph) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	normalized, err := graph_store.NormalizeEdgeReindexes(batch)
	if err != nil {
		return err
	}
	if _, err := g.ApplyEdgeMutationContext(ctx, graph_store.EdgeMutationFromReindexes(normalized)); err != nil {
		return err
	}
	graph_store.CommitReindexOriginals(normalized)
	return nil
}
func (g *Graph) SetEdgeProvenanceBatchContext(ctx context.Context, batch []graph_store.EdgeProvenanceUpdate) (int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, err
	}
	for _, update := range batch {
		if err := g.validateEdgesForWrite([]*basetypes.Edge{update.Edge}); err != nil {
			return 0, err
		}
	}
	changed := g.setEdgeProvenanceBatch(batch)
	return changed, mutationContext(ctx)
}

// RemoveEdgeContext removes every matching endpoint-and-kind relation.
func (g *Graph) RemoveEdgeContext(ctx context.Context, from, to string, kind basetypes.EdgeKind) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	removed := g.removeEdge(from, to, kind)
	return removed, mutationContext(ctx)
}

// RemoveEdgesByKeyContext removes exact edge identities from the in-memory graph.
func (g *Graph) RemoveEdgesByKeyContext(ctx context.Context, keys []basetypes.EdgeKey) (int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, err
	}
	removed := 0
	seen := make(map[basetypes.EdgeKey]struct{}, len(keys))
	for _, key := range keys {
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		if g.removeEdgeByKey(key) {
			removed++
		}
	}
	return removed, mutationContext(ctx)
}

// ApplyEdgeMutationContext validates and atomically applies exact removals and edge upserts.
// ApplyEdgeMutationContext atomically applies replacements, removals, and upserts.
func (g *Graph) ApplyEdgeMutationContext(ctx context.Context, mutation basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error) {
	if err := mutationContext(ctx); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	edges := edgemutation.NewEdges(mutation)
	if err := g.validateEdgesForWrite(edges); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	result, err := g.applyEdgeMutation(ctx, mutation)
	if err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	return result, nil
}
func (g *Graph) EvictFileContext(ctx context.Context, filePath string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	nodes, edges := g.evictFile(filePath)
	return nodes, edges, mutationContext(ctx)
}
func (g *Graph) EvictRepoContext(ctx context.Context, repository scope.RepositoryScope) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	if err := scope.ValidateRepositoryScope(repository); err != nil {
		return 0, 0, err
	}
	nodes, edges := g.evictRepo(repository)
	return nodes, edges, mutationContext(ctx)
}
