package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// SnapshotUnresolvedCallsContext validates the same source facts as a read
// session, but detaches only the unresolved calls needed by the consumer.
func (g *Graph) SnapshotUnresolvedCallsContext(ctx context.Context) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if g == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()

	// The exclusive snapshot lock freezes existing fact pointers. Do not use
	// allEdges here: its cache lock precedes snapshotMu during publication.
	// Walk primary buckets directly; allNodes would reacquire snapshotMu.
	nodeCount := 0
	for _, shard := range g.shards {
		nodeCount += len(shard.nodes)
	}
	scoped := g.scopedMode()
	var byID map[string]*basetypes.Node
	if scoped {
		byID = make(map[string]*basetypes.Node, nodeCount)
	}
	for _, shard := range g.shards {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		for _, node := range shard.nodes {
			if node == nil {
				continue
			}
			// Access-scope normalization copies the access facts before
			// writing Node fields. Metadata and arity are read-only here.
			copy := *node
			if err := g.validateNodesForWrite([]*basetypes.Node{&copy}); err != nil {
				return nil, err
			}
			if scoped {
				byID[node.ID] = node
			}
		}
	}
	total := 0
	for _, shard := range g.shards {
		for _, bucket := range shard.outEdges {
			total += len(bucket)
		}
	}
	// Gather read-only pointers for endpoint/origin checks. No index buckets
	// are duplicated and source objects never escape.
	edges := make([]*basetypes.Edge, 0, total)
	for _, shard := range g.shards {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		for _, bucket := range shard.outEdges {
			edges = append(edges, bucket...)
		}
	}
	if scoped {
		if err := graph_store.ValidateScopedEdgeEndpoints(byID, edges); err != nil {
			return nil, err
		}
	} else if err := graph_store.ValidatePersistedEdges(edges); err != nil {
		return nil, err
	}
	if err := graph_store.ValidateEdgeOrigins(edges); err != nil {
		return nil, err
	}
	var result []*basetypes.Edge
	for i, edge := range edges {
		if i%1024 == 0 {
			if err := contextErr(ctx); err != nil {
				return nil, err
			}
		}
		if graph_store.IsUnresolvedCallFact(edge) {
			result = append(result, graph_store.CloneEdge(edge))
		}
	}
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return result, nil
}
