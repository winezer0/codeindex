package graph_memory

import (
	"context"
	"fmt"
	"slices"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// CloneContext creates an isolated graph snapshot suitable for staging an
// incremental parse. Nodes, edges, metadata, bindings, scopes, and sidecars
// are copied so resolver writes cannot mutate the published graph.
func (g *Graph) CloneContext(ctx context.Context) (*Graph, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if g == nil {
		return nil, fmt.Errorf("cannot clone a nil graph")
	}
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	nodes, edges, err := g.snapshotStructure(ctx)
	if err != nil {
		return nil, err
	}
	clone := New()
	if err := clone.AddBatchContext(ctx, nodes, edges); err != nil {
		return nil, err
	}
	clone.copyAuxiliaryStateFrom(g)
	clone.nodeOrdinals = g.nodeOrdinals.Clone()
	clone.edgeIdentityRevisions.Store(g.edgeIdentityRevisions.Load())
	clone.edgeMutGen.Store(g.edgeMutGen.Load())
	return clone, nil
}
func (g *Graph) snapshotStructure(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, nil, err
	}
	for _, shard := range g.shards {
		shard.mu.RLock()
	}
	defer func() {
		for i := len(g.shards) - 1; i >= 0; i-- {
			g.shards[i].mu.RUnlock()
		}
	}()
	nodeCount, edgeCount := 0, 0
	for _, shard := range g.shards {
		nodeCount += len(shard.nodes)
		for _, bucket := range shard.outEdges {
			edgeCount += len(bucket)
		}
	}
	nodes := make([]*basetypes.Node, 0, nodeCount)
	edges := make([]*basetypes.Edge, 0, edgeCount)
	for _, shard := range g.shards {
		if err := contextErr(ctx); err != nil {
			return nil, nil, err
		}
		for _, node := range shard.nodes {
			nodes = append(nodes, graph_store.CloneNode(node))
		}
		for _, bucket := range shard.outEdges {
			for _, edge := range bucket {
				edges = append(edges, graph_store.CloneEdge(edge))
			}
		}
	}
	return nodes, edges, contextErr(ctx)
}

// ReplaceFromContext atomically publishes an isolated graph snapshot into the
// existing graph object. Keeping the object identity lets existing readers and
// indexer owners observe the new projection without a pointer swap.
func (g *Graph) ReplaceFromContext(ctx context.Context, source *Graph) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if g == nil || source == nil {
		return fmt.Errorf("snapshot replacement requires two graphs")
	}
	if g == source {
		return nil
	}
	clone, err := source.CloneContext(ctx)
	if err != nil {
		return err
	}
	return g.publishSnapshot(ctx, clone, nil)
}

// publishSnapshot publishes a detached graph while optionally checking its source revision.
func (g *Graph) publishSnapshot(ctx context.Context, clone *Graph, expected *uint64) error {
	g.allEdgesCacheMu.Lock()
	defer g.allEdgesCacheMu.Unlock()
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	for _, shard := range g.shards {
		shard.mu.Lock()
	}
	defer func() {
		for i := len(g.shards) - 1; i >= 0; i-- {
			g.shards[i].mu.Unlock()
		}
	}()
	if err := contextErr(ctx); err != nil {
		return err
	}
	if expected != nil && g.edgeMutGen.Load() != *expected {
		return graph_store.ErrGraphRevisionConflict
	}
	var ids []string
	for _, shard := range clone.shards {
		for id := range shard.nodes {
			ids = append(ids, id)
		}
	}
	ordinals, err := g.nodeOrdinals.Reconcile(ids)
	if err != nil {
		return err
	}
	g.nodeOrdinals = ordinals
	for i, target := range g.shards {
		sourceShard := clone.shards[i]
		target.nodes = sourceShard.nodes
		target.outEdges = sourceShard.outEdges
		target.inEdges = sourceShard.inEdges
		target.byFile = sourceShard.byFile
		target.byName = sourceShard.byName
		target.byQual = sourceShard.byQual
		target.byRepo = sourceShard.byRepo
		target.byFileIdx = sourceShard.byFileIdx
		target.byNameIdx = sourceShard.byNameIdx
		target.byRepoIdx = sourceShard.byRepoIdx
		target.outEdgeIdx = sourceShard.outEdgeIdx
		target.inEdgeIdx = sourceShard.inEdgeIdx
		target.outEdgeKeys = sourceShard.outEdgeKeys
		target.inEdgeKeys = sourceShard.inEdgeKeys
		target.repoNodeBytes = sourceShard.repoNodeBytes
		target.repoNodeCount = sourceShard.repoNodeCount
		target.repoEdgeBytes = sourceShard.repoEdgeBytes
		target.repoEdgeCount = sourceShard.repoEdgeCount
	}
	g.copyAuxiliaryStateFrom(clone)
	g.edgeIdentityRevisions.Store(clone.edgeIdentityRevisions.Load())
	g.edgeMutGen.Store(max(g.edgeMutGen.Load(), clone.edgeMutGen.Load()) + 1)
	g.allEdgesCache = nil
	g.allEdgesCacheGen = 0
	return nil
}
func (g *Graph) copyAuxiliaryStateFrom(source *Graph) {
	source.constValuesMu.Lock()
	g.constValuesMu.Lock()
	g.constValues = cloneMap(source.constValues)
	g.constValuesMu.Unlock()
	source.constValuesMu.Unlock()
	g.copyBindingStateFrom(source)
}

// copyBindingStateFrom detaches import bindings and the scope registry that owns them.
func (g *Graph) copyBindingStateFrom(source *Graph) {
	source.importBindingsMu.RLock()
	g.importBindingsMu.Lock()
	g.importBindings = make(map[string][]graph_store.ImportBinding, len(source.importBindings))
	for key, rows := range source.importBindings {
		copied := slices.Clone(rows)
		for i := range copied {
			copied[i].CandidateUnitIDs = slices.Clone(copied[i].CandidateUnitIDs)
		}
		g.importBindings[key] = copied
	}
	g.importBindingsMu.Unlock()
	source.importBindingsMu.RUnlock()
	source.scopesMu.RLock()
	g.scopesMu.Lock()
	g.scopes = make(map[string]scope.CodeScope, len(source.scopes))
	for key, value := range source.scopes {
		g.scopes[key] = value
	}
	g.scopesByTuple = make(map[scopeTuple]string, len(source.scopesByTuple))
	for key, value := range source.scopesByTuple {
		g.scopesByTuple[key] = value
	}
	g.scopesMu.Unlock()
	source.scopesMu.RUnlock()
}
func cloneMap[K comparable, V any](source map[K]V) map[K]V {
	if source == nil {
		return nil
	}
	copy := make(map[K]V, len(source))
	for key, value := range source {
		copy[key] = value
	}
	return copy
}
