package graph_memory

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// cloneIndexedReadSnapshot copies an existing index for a read lease, retaining write validation.
// Writable staging still uses CloneContext and its canonical rebuild path.
func (g *Graph) cloneIndexedReadSnapshot(ctx context.Context) (*Graph, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if g == nil {
		return g.CloneContext(ctx)
	}
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	clone := New()
	if err := clone.copySnapshotIndexes(ctx, g); err != nil {
		return nil, err
	}
	clone.copyAuxiliaryStateFrom(g)
	nodes, edges := clone.allNodes(), clone.allEdges()
	if err := clone.validateNodesForWrite(nodes); err != nil {
		return nil, err
	}
	if err := clone.validateEdgesForWrite(edges); err != nil {
		return nil, err
	}
	if err := clone.validateSnapshotEdgeEndpoints(len(nodes), edges); err != nil {
		return nil, err
	}
	clone.edgeIdentityRevisions.Store(g.edgeIdentityRevisions.Load())
	clone.edgeMutGen.Store(g.edgeMutGen.Load())
	return clone, contextErr(ctx)
}

// validateSnapshotEdgeEndpoints collects primary lookup keys from an unpublished snapshot.
// Endpoint failures retain the ordinary collection and candidate-diagnostic path.
func (g *Graph) validateSnapshotEdgeEndpoints(nodeCount int, edges []*basetypes.Edge) error {
	if !g.scopedMode() || len(edges) == 0 {
		return nil
	}
	// Sparse snapshots should not allocate a full node table for a few endpoints.
	if nodeCount/2 > len(edges) {
		return g.validateEdgeEndpoints(nil, edges)
	}
	nodes := make(map[string]*basetypes.Node, nodeCount)
	for _, shard := range g.shards {
		for id, node := range shard.nodes {
			// Match getNode's primary key and shard routing even if a caller changed Node.ID.
			if id != "" && node != nil && g.shardFor(id) == shard {
				nodes[id] = node
			}
		}
	}
	err := graph_store.ValidateScopedEdgeEndpoints(nodes, edges)
	if errors.Is(err, graph_store.ErrPersistedEdgeEndpoint) {
		return g.validateEdgeEndpoints(nil, edges)
	}
	return err
}

// copySnapshotIndexes remaps an already indexed graph without normalizing or hashing its facts again.
// The caller holds source.snapshotMu exclusively; the destination is unpublished.
func (g *Graph) copySnapshotIndexes(ctx context.Context, source *Graph) error {
	nodes := make(map[*basetypes.Node]*basetypes.Node)
	edges := make(map[*basetypes.Edge]*basetypes.Edge)
	copyNode := func(node *basetypes.Node) *basetypes.Node {
		if copied, ok := nodes[node]; ok {
			return copied
		}
		copied := graph_store.CloneNode(node)
		nodes[node] = copied
		return copied
	}
	copyEdge := func(edge *basetypes.Edge) *basetypes.Edge {
		if copied, ok := edges[edge]; ok {
			return copied
		}
		copied := graph_store.CloneEdge(edge)
		edges[edge] = copied
		return copied
	}
	for i, original := range source.shards {
		if err := contextErr(ctx); err != nil {
			return err
		}
		target := g.shards[i]
		target.nodes = remapSnapshotValues(original.nodes, copyNode)
		target.byQual = remapSnapshotValues(original.byQual, copyNode)
		target.byFile = remapSnapshotBuckets(original.byFile, copyNode)
		target.byName = remapSnapshotBuckets(original.byName, copyNode)
		target.byRepo = remapSnapshotBuckets(original.byRepo, copyNode)
		target.outEdges = remapSnapshotBuckets(original.outEdges, copyEdge)
		target.inEdges = remapSnapshotBuckets(original.inEdges, copyEdge)
		target.byFileIdx = remapSnapshotValues(original.byFileIdx, cloneMap[string, int])
		target.byNameIdx = remapSnapshotValues(original.byNameIdx, cloneMap[string, int])
		target.byRepoIdx = remapSnapshotValues(original.byRepoIdx, cloneMap[string, int])
		target.outEdgeIdx = remapSnapshotValues(original.outEdgeIdx, cloneMap[basetypes.EdgeHash, int])
		target.inEdgeIdx = remapSnapshotValues(original.inEdgeIdx, cloneMap[basetypes.EdgeHash, int])
		target.outEdgeKeys = remapSnapshotBuckets(original.outEdgeKeys, snapshotIdentity[basetypes.EdgeHash])
		target.inEdgeKeys = remapSnapshotBuckets(original.inEdgeKeys, snapshotIdentity[basetypes.EdgeHash])
		target.repoNodeBytes = cloneMap(original.repoNodeBytes)
		target.repoNodeCount = cloneMap(original.repoNodeCount)
		target.repoEdgeBytes = cloneMap(original.repoEdgeBytes)
		target.repoEdgeCount = cloneMap(original.repoEdgeCount)
	}
	return contextErr(ctx)
}

// remapSnapshotValues copies a map while replacing graph-owned values.
func remapSnapshotValues[K comparable, V any](source map[K]V, copyValue func(V) V) map[K]V {
	if source == nil {
		return nil
	}
	result := make(map[K]V, len(source))
	for key, value := range source {
		result[key] = copyValue(value)
	}
	return result
}

// remapSnapshotBuckets preserves bucket order with independent slice backing arrays.
func remapSnapshotBuckets[K comparable, V any](source map[K][]V, copyValue func(V) V) map[K][]V {
	return remapSnapshotValues(source, func(values []V) []V {
		if values == nil {
			return nil
		}
		result := make([]V, len(values))
		for i, value := range values {
			result[i] = copyValue(value)
		}
		return result
	})
}

// snapshotIdentity copies immutable index keys by value.
func snapshotIdentity[T any](value T) T { return value }
