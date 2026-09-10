package graph_memory

import (
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

type storedMutationEdge struct {
	edge *basetypes.Edge
	key  basetypes.EdgeKey
	repo string
}

// applyEdgeMutation validates all old keys before atomically updating affected shards.
func (g *Graph) applyEdgeMutation(mutation basetypes.EdgeMutation) error {
	upserts := cloneMutationEdges(mutation.UpsertEdges)
	unlock := g.lockEdgeMutationWrite(mutation)
	defer unlock()
	stored, err := g.prepareMutationRemovalsLocked(mutation.RemoveKeys)
	if err != nil {
		return err
	}
	for _, item := range stored {
		g.removeMutationEdgeLocked(item)
	}
	if len(stored) == len(upserts) {
		for index, item := range stored {
			*item.edge = *upserts[index]
			upserts[index] = item.edge
		}
	}
	for _, edge := range upserts {
		g.upsertMutationEdgeLocked(edge)
	}
	if len(stored)+len(mutation.UpsertEdges) > 0 {
		g.edgeMutGen.Add(1)
		g.edgeIdentityRevisions.Add(1)
	}
	return nil
}

// cloneMutationEdges isolates graph rows from caller-owned edge objects.
func cloneMutationEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	cloned := make([]*basetypes.Edge, len(edges))
	for index, edge := range edges {
		cloned[index] = basetypes.CloneEdge(edge)
	}
	return cloned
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
	inserted, _ := addEdgeToBucket(fromShard.outEdges, fromShard.outEdgeKeys, fromShard.outEdgeIdx, edge.From, edge)
	addEdgeToBucket(toShard.inEdges, toShard.inEdgeKeys, toShard.inEdgeIdx, edge.To, edge)
	if inserted {
		fromShard.repoEdgeAdd(g.nodeRepoLocked(edge.From), edge)
	}
}
