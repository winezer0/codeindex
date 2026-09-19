package graph_memory

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/edgemutation"
)

type storedMutationEdge struct {
	edge *basetypes.Edge
	key  basetypes.EdgeKey
	repo string
}

// applyEdgeMutation validates all old keys before atomically updating affected shards.
func (g *Graph) applyEdgeMutation(ctx context.Context, mutation basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error) {
	prepared, err := edgemutation.Prepare(mutation)
	if err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	if err := mutationContext(ctx); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	unlock := g.lockEdgeMutationWrite(prepared)
	defer unlock()
	if err := mutationContext(ctx); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	if err := g.validateMutationEndpointsLocked(edgemutation.NewEdges(prepared)); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	oldKeys := edgemutation.OldKeys(prepared)
	stored, err := g.prepareMutationRemovalsLocked(oldKeys)
	if err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	upsertExisting := make([]bool, len(prepared.UpsertEdges))
	for index, edge := range prepared.UpsertEdges {
		upsertExisting[index] = g.edgeExistsLocked(basetypes.EdgeKeyOf(edge))
	}
	for _, item := range stored {
		g.removeMutationEdgeLocked(item)
	}
	result := basetypes.EdgeMutationResult{Removed: len(prepared.RemoveKeys), Updated: len(prepared.Replacements)}
	for index, replacement := range prepared.Replacements {
		*stored[index].edge = *replacement.New
		g.upsertMutationEdgeLocked(stored[index].edge)
	}
	counted := make(map[basetypes.EdgeKey]struct{}, len(prepared.UpsertEdges))
	for index, edge := range prepared.UpsertEdges {
		key := basetypes.EdgeKeyOf(edge)
		if _, duplicate := counted[key]; !duplicate {
			counted[key] = struct{}{}
			if upsertExisting[index] {
				result.Updated++
			} else {
				result.Added++
			}
		}
		g.upsertMutationEdgeLocked(edge)
	}
	if len(stored)+len(prepared.UpsertEdges) > 0 {
		g.edgeMutGen.Add(1)
		g.edgeIdentityRevisions.Add(1)
	}
	return result, nil
}

func (g *Graph) validateMutationEndpointsLocked(edges []*basetypes.Edge) error {
	if !g.scopedMode() {
		return nil
	}
	nodes := make(map[string]*basetypes.Node, len(edges)*2)
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		for _, id := range []string{edge.From, edge.To} {
			if node := g.shardFor(id).nodes[id]; node != nil {
				nodes[id] = node
			}
		}
	}
	return graph_store.ValidateScopedEdgeEndpoints(nodes, edges)
}

func (g *Graph) edgeExistsLocked(key basetypes.EdgeKey) bool {
	shard := g.shardFor(key.From)
	position, exists := shard.outEdgeIdx[key.From][basetypes.HashEdgeKey(key)]
	return exists && position < len(shard.outEdges[key.From])
}

// prepareMutationRemovalsLocked resolves all old identities without changing storage.
func (g *Graph) prepareMutationRemovalsLocked(keys []basetypes.EdgeKey) ([]storedMutationEdge, error) {
	stored := make([]storedMutationEdge, 0, len(keys))
	seen := make(map[basetypes.EdgeKey]struct{}, len(keys))
	for _, key := range keys {
		if _, duplicate := seen[key]; duplicate {
			return nil, fmt.Errorf("edge mutation contains duplicate removal key for %q", key.From)
		}
		seen[key] = struct{}{}
		fromShard := g.shardFor(key.From)
		position, exists := fromShard.outEdgeIdx[key.From][basetypes.HashEdgeKey(key)]
		if !exists || position >= len(fromShard.outEdges[key.From]) {
			return nil, fmt.Errorf("edge mutation removal key not found for %q", key.From)
		}
		edge := fromShard.outEdges[key.From][position]
		stored = append(stored, storedMutationEdge{edge: edge, key: key, repo: g.nodeRepoLocked(key.From)})
	}
	return stored, nil
}

// nodeRepoLocked returns one source node repository while its shard is locked.
func (g *Graph) nodeRepoLocked(nodeID string) string {
	node := g.shardFor(nodeID).nodes[nodeID]
	if node == nil {
		return ""
	}
	return node.RepoPrefix
}

// removeMutationEdgeLocked removes one prepared edge from every index.
func (g *Graph) removeMutationEdgeLocked(item storedMutationEdge) {
	hash := basetypes.HashEdgeKey(item.key)
	fromShard := g.shardFor(item.key.From)
	toShard := g.shardFor(item.key.To)
	removeEdgeFromBucket(fromShard.outEdges, fromShard.outEdgeKeys, fromShard.outEdgeIdx, item.key.From, hash)
	removeEdgeFromBucket(toShard.inEdges, toShard.inEdgeKeys, toShard.inEdgeIdx, item.key.To, hash)
	fromShard.repoEdgeRemove(item.repo, item.edge)
}

// upsertMutationEdgeLocked writes one edge into both adjacency indexes.
func (g *Graph) upsertMutationEdgeLocked(edge *basetypes.Edge) {
	fromShard := g.shardFor(edge.From)
	toShard := g.shardFor(edge.To)
	key := basetypes.EdgeKeyOf(edge)
	existing := g.mutationEdgeLocked(key)
	if existing != nil && existing != edge {
		// Explicit mutations have last-write-wins semantics. Remove the
		// converging destination first so the ordinary AddEdge merge policy
		// cannot retain provenance from the replaced edge.
		edge.Vias = basetypes.MergeVias(existing.Vias, edge.Vias)
		repo := g.nodeRepoLocked(existing.From)
		removeEdgeFromBucket(fromShard.outEdges, fromShard.outEdgeKeys, fromShard.outEdgeIdx, existing.From, basetypes.HashEdgeKey(key))
		removeEdgeFromBucket(toShard.inEdges, toShard.inEdgeKeys, toShard.inEdgeIdx, existing.To, basetypes.HashEdgeKey(key))
		fromShard.repoEdgeRemove(repo, existing)
	}
	inserted, _ := addEdgeToBucket(fromShard.outEdges, fromShard.outEdgeKeys, fromShard.outEdgeIdx, edge.From, edge)
	addEdgeToBucket(toShard.inEdges, toShard.inEdgeKeys, toShard.inEdgeIdx, edge.To, edge)
	repo := g.nodeRepoLocked(edge.From)
	if inserted {
		fromShard.repoEdgeAdd(repo, edge)
	} else if existing != nil {
		fromShard.repoEdgeReplace(repo, existing, edge)
	}
}

func (g *Graph) mutationEdgeLocked(key basetypes.EdgeKey) *basetypes.Edge {
	return mutationEdgeFromShardLocked(g.shardFor(key.From), key)
}
