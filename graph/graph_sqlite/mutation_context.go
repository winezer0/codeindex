package graph_sqlite

import (
	"context"
	"fmt"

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
func (s *Store) projectionMutation(op string, err error) error {
	if err = backendErr(op, err); err != nil {
		return err
	}
	s.projectionRev.Add(1)
	return nil
}
func (s *Store) AddNodeContext(ctx context.Context, n *basetypes.Node) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := s.validateNodesForWrite([]*basetypes.Node{n}); err != nil {
		return err
	}
	if err := s.registerNodeScopeContext(ctx, n); err != nil {
		return err
	}
	return s.projectionMutation("add_node", s.addNodeContext(ctx, n))
}
func (s *Store) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := s.validateNodesForWrite(nodes); err != nil {
		return err
	}
	if err := s.validateEdgesForWrite(edges); err != nil {
		return err
	}
	if err := s.validateEdgeEndpointsContext(ctx, nodes, edges); err != nil {
		return err
	}
	edges = graphrelations.DeduplicatePersistedEdges(edges)
	for _, node := range nodes {
		if err := s.registerNodeScopeContext(ctx, node); err != nil {
			return err
		}
	}
	return s.projectionMutation("add_batch", s.addBatchContext(ctx, nodes, edges))
}
func (s *Store) registerNodeScopeContext(ctx context.Context, node *basetypes.Node) error {
	if node == nil {
		return nil
	}
	if node.ScopeID == "" {
		if s.scopedMode.Load() {
			return fmt.Errorf("node scope ID is required once scoped graph writes begin")
		}
		return nil
	}
	return s.RegisterScopeContext(ctx, scope.CodeScope{
		WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix,
		ProjectID: node.ProjectID, ScopeID: node.ScopeID,
	})
}
func (s *Store) validateNodesForWrite(nodes []*basetypes.Node) error {
	for i, node := range nodes {
		if err := graph_store.ValidateExternalNodeQualName(node); err != nil {
			return fmt.Errorf("node %d: %w", i, err)
		}
	}
	active := s.scopedMode.Load()
	if !active {
		for _, node := range nodes {
			if node != nil && node.ScopeID != "" {
				active = true
				break
			}
		}
	}
	if !active {
		return nil
	}
	for i, node := range nodes {
		if node != nil && node.ScopeID == "" {
			return fmt.Errorf("node %d: scope ID is required once scoped graph writes begin", i)
		}
		if err := graph_store.ValidatePersistedNode(node); err != nil {
			return fmt.Errorf("node %d: %w", i, err)
		}
	}
	return nil
}
func (s *Store) validateEdgesForWrite(edges []*basetypes.Edge) error {
	if s.scopedMode.Load() {
		return graph_store.ValidateScopedPersistedEdges(edges)
	}
	return graph_store.ValidatePersistedEdges(edges)
}
func (s *Store) validateEdgeEndpointsContext(ctx context.Context, batchNodes []*basetypes.Node, edges []*basetypes.Edge) error {
	active := s.scopedMode.Load()
	if !active {
		for _, node := range batchNodes {
			if node != nil && node.ScopeID != "" {
				active = true
				break
			}
		}
	}
	if !active {
		return nil
	}
	nodes := make(map[string]*basetypes.Node, len(batchNodes))
	ids := make([]string, 0, len(edges)*2)
	seen := make(map[string]struct{}, len(edges)*2)
	for _, node := range batchNodes {
		if node != nil && node.ID != "" {
			nodes[node.ID] = node
		}
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		for _, id := range []string{edge.From, edge.To} {
			if id == "" || basetypes.IsCanonicalUnresolvedTarget(id) {
				continue
			}
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	existing, err := s.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return err
	}
	for id, node := range existing {
		nodes[id] = node
	}
	return graph_store.ValidateScopedEdgeEndpoints(nodes, edges)
}
func (s *Store) AddEdgeContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := s.validateEdgesForWrite([]*basetypes.Edge{e}); err != nil {
		return err
	}
	if err := s.validateEdgeEndpointsContext(ctx, nil, []*basetypes.Edge{e}); err != nil {
		return err
	}
	edges := graphrelations.DeduplicatePersistedEdges([]*basetypes.Edge{e})
	if len(edges) == 0 {
		return nil
	}
	e = edges[0]
	return s.projectionMutation("add_edge", s.addEdgeContext(ctx, e))
}
func (s *Store) SetEdgeProvenanceContext(ctx context.Context, e *basetypes.Edge, origin string) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	if err := s.validateEdgesForWrite([]*basetypes.Edge{e}); err != nil {
		return false, err
	}
	if err := s.validateEdgeEndpointsContext(ctx, nil, []*basetypes.Edge{e}); err != nil {
		return false, err
	}
	changed, err := s.setEdgeProvenanceContext(ctx, e, origin)
	if err = backendErr("set_edge_provenance", err); err == nil && changed {
		s.projectionRev.Add(1)
	}
	return changed, err
}
func (s *Store) PersistEdgeAttributesContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := s.validateEdgesForWrite([]*basetypes.Edge{e}); err != nil {
		return err
	}
	if err := s.validateEdgeEndpointsContext(ctx, nil, []*basetypes.Edge{e}); err != nil {
		return err
	}
	return s.projectionMutation("persist_edge_attributes", s.persistEdgeAttributesContext(ctx, e))
}
func (s *Store) ReindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	if err := s.validateEdgesForWrite([]*basetypes.Edge{e}); err != nil {
		return err
	}
	if err := s.validateEdgeEndpointsContext(ctx, nil, []*basetypes.Edge{e}); err != nil {
		return err
	}
	_, err := s.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{Replacements: []basetypes.EdgeReplacement{{OldKey: oldKey, New: e}}})
	return err
}
func (s *Store) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	normalized, err := graph_store.NormalizeEdgeReindexes(batch)
	if err != nil {
		return err
	}
	if _, err := s.ApplyEdgeMutationContext(ctx, graph_store.EdgeMutationFromReindexes(normalized)); err != nil {
		return err
	}
	graph_store.CommitReindexOriginals(normalized)
	return nil
}
func (s *Store) SetEdgeProvenanceBatchContext(ctx context.Context, batch []graph_store.EdgeProvenanceUpdate) (int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, err
	}
	for _, update := range batch {
		if err := s.validateEdgesForWrite([]*basetypes.Edge{update.Edge}); err != nil {
			return 0, err
		}
	}
	edges := make([]*basetypes.Edge, 0, len(batch))
	for _, update := range batch {
		edges = append(edges, update.Edge)
	}
	if err := s.validateEdgeEndpointsContext(ctx, nil, edges); err != nil {
		return 0, err
	}
	changed, err := s.setEdgeProvenanceBatchContext(ctx, batch)
	if err = backendErr("set_edge_provenance_batch", err); err == nil && changed > 0 {
		s.projectionRev.Add(1)
	}
	return changed, err
}

// RemoveEdgeContext removes every matching endpoint-and-kind relation.
func (s *Store) RemoveEdgeContext(ctx context.Context, from, to string, kind basetypes.EdgeKind) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	removed, err := s.removeEdgeContext(ctx, from, to, kind)
	if err = backendErr("remove_edge", err); err == nil && removed {
		s.projectionRev.Add(1)
	}
	return removed, err
}

// RemoveEdgesByKeyContext removes exact edge identities in one SQLite transaction.
func (s *Store) RemoveEdgesByKeyContext(ctx context.Context, keys []basetypes.EdgeKey) (int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, err
	}
	removed, err := s.removeEdgesByKeyContext(ctx, keys)
	if err = backendErr("remove_edges_by_key", err); err == nil && removed > 0 {
		s.projectionRev.Add(1)
	}
	return removed, err
}

// ApplyEdgeMutationContext validates and atomically applies exact removals and edge upserts.
// ApplyEdgeMutationContext atomically applies replacements, removals, and upserts.
func (s *Store) ApplyEdgeMutationContext(ctx context.Context, mutation basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error) {
	if err := mutationContext(ctx); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	edges := edgemutation.NewEdges(mutation)
	if err := s.validateEdgesForWrite(edges); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.validateEdgeEndpointsContext(ctx, nil, edges); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	result, err := s.applyEdgeMutationContext(ctx, mutation)
	if err = backendErr("apply_edge_mutation", err); err == nil && result != (basetypes.EdgeMutationResult{}) {
		s.projectionRev.Add(1)
	}
	return result, err
}
func (s *Store) RemoveNodesByIDContext(ctx context.Context, ids []string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	nodes, edges, err := s.removeNodesByIDContext(ctx, ids)
	if err = backendErr("remove_nodes_by_id", err); err == nil && nodes+edges > 0 {
		s.projectionRev.Add(1)
	}
	return nodes, edges, err
}
func (s *Store) EvictFileContext(ctx context.Context, filePath string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	nodes, edges, err := s.evictFileContext(ctx, filePath)
	if err = backendErr("evict_file", err); err == nil && nodes+edges > 0 {
		s.projectionRev.Add(1)
	}
	return nodes, edges, err
}
func (s *Store) EvictRepoContext(ctx context.Context, repository scope.RepositoryScope) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	if err := scope.ValidateRepositoryScope(repository); err != nil {
		return 0, 0, err
	}
	nodes, edges, err := s.evictRepoContext(ctx, repository)
	if err = backendErr("evict_repo", err); err == nil && nodes+edges > 0 {
		s.projectionRev.Add(1)
	}
	return nodes, edges, err
}
