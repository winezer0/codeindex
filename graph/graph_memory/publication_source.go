package graph_memory

import (
	"context"
	"iter"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// SnapshotNodes streams detached nodes without consuming the frozen publication source.
// Callers must finish graph construction before publication begins.
func (g *Graph) SnapshotNodes() iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		g.snapshotMu.RLock()
		defer g.snapshotMu.RUnlock()
		for _, shard := range g.shards {
			shard.mu.RLock()
			for _, node := range shard.nodes {
				if !yield(graph_store.CloneNode(node)) {
					shard.mu.RUnlock()
					return
				}
			}
			shard.mu.RUnlock()
		}
	}
}

// SnapshotEdges streams detached edges so normalization cannot mutate source identities.
func (g *Graph) SnapshotEdges() iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		g.snapshotMu.RLock()
		defer g.snapshotMu.RUnlock()
		for _, shard := range g.shards {
			if !snapshotShardEdges(shard, yield) {
				return
			}
		}
	}
}

// snapshotShardEdges keeps bounded edge streaming within one shard's read lock.
func snapshotShardEdges(source *shard, yield func(*basetypes.Edge) bool) bool {
	source.mu.RLock()
	defer source.mu.RUnlock()
	for _, bucket := range source.outEdges {
		for _, edge := range bucket {
			if !yield(graph_store.CloneEdge(edge)) {
				return false
			}
		}
	}
	return true
}

// SnapshotImportBindings returns detached bindings without releasing their source storage.
func (g *Graph) SnapshotImportBindings() []graph_store.ImportBinding {
	result := g.snapshotImportBindingRows()
	slices.SortFunc(result, func(a, b graph_store.ImportBinding) int {
		for _, pair := range [][2]string{{a.WorkspaceID, b.WorkspaceID}, {a.RepoPrefix, b.RepoPrefix}, {a.ScopeID, b.ScopeID}, {a.FilePath, b.FilePath}} {
			if comparison := strings.Compare(pair[0], pair[1]); comparison != 0 {
				return comparison
			}
		}
		if importBindingLess(a, b) {
			return -1
		}
		if importBindingLess(b, a) {
			return 1
		}
		return 0
	})
	return result
}

// snapshotImportBindingRows releases source locks before detached rows are sorted.
func (g *Graph) snapshotImportBindingRows() []graph_store.ImportBinding {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	g.importBindingsMu.RLock()
	defer g.importBindingsMu.RUnlock()
	var result []graph_store.ImportBinding
	for _, rows := range g.importBindings {
		for _, row := range rows {
			row.CandidateUnitIDs = slices.Clone(row.CandidateUnitIDs)
			result = append(result, row)
		}
	}
	return result
}

// ReleaseSnapshot releases all graph storage after a successful publication.
func (g *Graph) ReleaseSnapshot() {
	// A background context and no revision guard make this replacement infallible.
	if err := g.publishSnapshot(context.Background(), New(), nil); err != nil {
		panic(err)
	}
}
